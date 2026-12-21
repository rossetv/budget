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
// its owner can read.
func LoadOrCreateKey(dataFolder string) (*Key, error) {
	path := filepath.Join(dataFolder, "push.json")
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
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return readKey(path)
	}
	if err != nil {
		return nil, err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return &Key{priv: priv}, nil
}

func readKey(path string) (*Key, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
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
