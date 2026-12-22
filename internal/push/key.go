package push

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

var b64 = base64.RawURLEncoding

// Key is the app's VAPID identity. Its private half never leaves this package.
type Key struct {
	priv *ecdsa.PrivateKey
}

type keyFile struct {
	Private string `json:"private"`
}

// LoadOrCreateKey reads push.json in the data folder, or makes it with a new P-256 key that only
// its owner can read. The file appears whole or not at all, so a crash or a second start never
// sees half a key.
func LoadOrCreateKey(dataFolder string) (*Key, error) {
	path := filepath.Join(dataFolder, "push.json")
	if k, err := readKey(path); err == nil || !errors.Is(err, errNoKey) {
		return k, err
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	raw, err := priv.Bytes()
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(keyFile{Private: b64.EncodeToString(raw)})
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(dataFolder, "push-*.tmp")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	// Link fails if the file exists, so a concurrent start's complete file wins.
	if err := os.Link(tmp.Name(), path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return readKey(path)
		}
		return nil, err
	}
	return &Key{priv: priv}, nil
}

// errNoKey says the file is missing or empty, so a key can be made.
var errNoKey = errors.New("no push key")

func readKey(path string) (*Key, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errNoKey
	}
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return nil, errNoKey
	}
	if info, err := os.Stat(path); err == nil && info.Mode().Perm()&^0o600 != 0 {
		if err := os.Chmod(path, 0o600); err != nil {
			return nil, err
		}
	}
	var kf keyFile
	if err := json.Unmarshal(data, &kf); err != nil {
		return nil, fmt.Errorf("push key file: %w", err)
	}
	raw, err := b64.DecodeString(kf.Private)
	if err != nil {
		return nil, errors.New("push key file: the key is not base64url")
	}
	priv, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, errors.New("push key file: the key is not a P-256 key")
	}
	return &Key{priv: priv}, nil
}

// PublicKey is the uncompressed point in base64url, as the browser's applicationServerKey wants it.
func (k *Key) PublicKey() string {
	pub, err := k.priv.PublicKey.Bytes()
	if err != nil {
		return ""
	}
	return b64.EncodeToString(pub)
}
