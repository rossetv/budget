package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func mustB(t *testing.T, s string) []byte {
	t.Helper()
	b, err := b64.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// decrypt is the browser's side of RFC 8291.
func decrypt(t *testing.T, body []byte, ua *ecdh.PrivateKey, auth []byte) []byte {
	t.Helper()
	salt, idlen := body[:16], int(body[20])
	asPublic, ct := body[21:21+idlen], body[21+idlen:]
	as, err := ecdh.P256().NewPublicKey(asPublic)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := ua.ECDH(as)
	if err != nil {
		t.Fatal(err)
	}
	info := append(append([]byte("WebPush: info\x00"), ua.PublicKey().Bytes()...), asPublic...)
	ikm, _ := hkdf.Key(sha256.New, shared, auth, string(info), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	p, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p[len(p)-1] != 0x02 {
		t.Fatal("bad delimiter")
	}
	return p[:len(p)-1]
}

func TestEncryptMatchesRFC8291Vector(t *testing.T) {
	asKey, err := ecdh.P256().NewPrivateKey(mustB(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	uaPub := mustB(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4")
	auth := mustB(t, "BTBZMqHH6r4Tts7J_aSIgg")
	salt := mustB(t, "DGv6ra1nlYgDCS1FRnbzlw")
	want := mustB(t, "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN")
	got, err := encryptWith([]byte("When I grow up, I want to be a watermelon"), uaPub, auth, asKey, salt)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("ciphertext differs from the RFC:\n got %x\nwant %x", got, want)
	}
}

func TestEncryptRefusesAPayloadThatOverflowsTheRecord(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	if _, err := encrypt(make([]byte, 5000), ua.PublicKey().Bytes(), make([]byte, 16)); err == nil {
		t.Fatal("want an error")
	}
	body, err := encrypt(make([]byte, maxPayload), ua.PublicKey().Bytes(), make([]byte, 16))
	if err != nil {
		t.Fatalf("largest payload refused: %v", err)
	}
	if len(body) > 4096 {
		t.Fatalf("body is %d bytes, over the 4096 a push service takes", len(body))
	}
	if _, err := encrypt(make([]byte, maxPayload+1), ua.PublicKey().Bytes(), make([]byte, 16)); err == nil {
		t.Fatal("one byte over the largest payload was accepted")
	}
}

func newKey(t *testing.T) *Key {
	t.Helper()
	k, err := LoadOrCreateKey(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSendDeliversAnEncryptedSignedMessage(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	rand.Read(auth)
	key := newKey(t)

	var got *http.Request
	var body []byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	s := NewSender(key, "https://budget.example.test")
	s.HTTP = srv.Client()
	s.check = func(string) error { return nil }
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	sub := Subscription{Endpoint: srv.URL + "/send/abc", P256dh: b64.EncodeToString(ua.PublicKey().Bytes()), Auth: b64.EncodeToString(auth)}
	msg := []byte(`{"title":"Over budget"}`)
	if err := s.Send(context.Background(), sub, msg, Options{TTL: 60, Topic: "abc_-123"}); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(decrypt(t, body, ua, auth), msg) {
		t.Fatal("the browser cannot read the message")
	}
	h := got.Header
	if h.Get("Content-Encoding") != "aes128gcm" || h.Get("TTL") != "60" || h.Get("Urgency") != "normal" || h.Get("Topic") != "abc_-123" {
		t.Fatalf("headers: %v", h)
	}

	authz := h.Get("Authorization")
	rest, ok := strings.CutPrefix(authz, "vapid t=")
	tok, k, ok2 := strings.Cut(rest, ", k=")
	if !ok || !ok2 || k != key.PublicKey() {
		t.Fatalf("authorization: %q", authz)
	}
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(tok, claims, func(*jwt.Token) (any, error) { return &key.priv.PublicKey, nil },
		jwt.WithValidMethods([]string{"ES256"}), jwt.WithTimeFunc(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	if claims["aud"] != srv.URL || claims["sub"] != "https://budget.example.test" || claims["exp"] != float64(now.Add(12*time.Hour).Unix()) {
		t.Fatalf("claims: %v", claims)
	}
}

func TestSendMapsStatuses(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	for _, c := range []struct {
		status int
		check  func(error) bool
	}{
		{200, func(e error) bool { return e == nil }},
		{202, func(e error) bool { return e == nil }},
		{404, func(e error) bool { return errors.Is(e, ErrGone) }},
		{410, func(e error) bool { return errors.Is(e, ErrGone) }},
		{400, func(e error) bool { return e != nil && !errors.Is(e, ErrGone) && strings.Contains(e.Error(), "400") }},
		{403, func(e error) bool { return e != nil && !errors.Is(e, ErrGone) && strings.Contains(e.Error(), "403") }},
		{413, func(e error) bool { return e != nil && !errors.Is(e, ErrGone) && strings.Contains(e.Error(), "413") }},
		{500, func(e error) bool { return e != nil && !errors.Is(e, ErrGone) }},
		{429, func(e error) bool { return e != nil && !errors.Is(e, ErrGone) && strings.Contains(e.Error(), "429") }},
	} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(c.status) }))
		s := NewSender(newKey(t), "https://budget.example.test")
		s.HTTP = srv.Client()
		s.check = func(string) error { return nil }
		sub := Subscription{Endpoint: srv.URL, P256dh: b64.EncodeToString(ua.PublicKey().Bytes()), Auth: b64.EncodeToString(make([]byte, 16))}
		err := s.Send(context.Background(), sub, []byte("x"), Options{})
		srv.Close()
		if !c.check(err) {
			t.Errorf("status %d gave %v", c.status, err)
		}
	}
}

func TestSendRefusesAnEndpointOffTheAllowList(t *testing.T) {
	s := NewSender(newKey(t), "https://budget.example.test")
	s.HTTP = &http.Client{Transport: failTransport{t}}
	err := s.Send(context.Background(), Subscription{Endpoint: "https://evil.example/x"}, []byte("x"), Options{})
	if err == nil {
		t.Fatal("want an error")
	}
}

type failTransport struct{ t *testing.T }

func (f failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.t.Error("a request was made")
	return nil, errors.New("no")
}

func TestSendRefusesABadTopic(t *testing.T) {
	s := NewSender(newKey(t), "https://budget.example.test")
	s.check = func(string) error { return nil }
	for _, topic := range []string{strings.Repeat("a", 33), "a b", "a\r\nX: y"} {
		if err := s.Send(context.Background(), Subscription{}, nil, Options{Topic: topic}); err == nil {
			t.Errorf("topic %q accepted", topic)
		}
	}
}

func TestCheckEndpoint(t *testing.T) {
	for _, u := range []string{
		"https://web.push.apple.com/abc",
		"https://push.apple.com/abc",
		"https://fcm.googleapis.com/fcm/send/abc",
		"https://updates.push.services.mozilla.com/wpush/v2/abc",
		"https://par02p.notify.windows.com/w/?token=abc",
	} {
		if err := CheckEndpoint(u); err != nil {
			t.Errorf("%s refused: %v", u, err)
		}
	}
	for _, u := range []string{
		"http://fcm.googleapis.com/x",
		"https://example.com/x",
		"https://push.apple.com.evil.example/x",
		"https://evilpush.apple.com.example/x",
		"https://notpush.apple.com/x",
		"https://notify.windows.com/x",
		"https://user:pw@fcm.googleapis.com/x",
		"https://fcm.googleapis.com:8443/x",
		"https://fcm.googleapis.com:/x",
		"https://127.0.0.1/x",
		"https://[::1]/x",
		"https://8.8.8.8/x",
		"//fcm.googleapis.com/x",
		"fcm.googleapis.com/x",
		"",
	} {
		if err := CheckEndpoint(u); err == nil {
			t.Errorf("%s allowed", u)
		}
	}
}

func TestKeyIsCreatedPrivateAndReloadedIdentical(t *testing.T) {
	dir := t.TempDir()
	a, err := LoadOrCreateKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "push.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v %v", info, err)
	}
	b, err := LoadOrCreateKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	if a.PublicKey() != b.PublicKey() || !a.priv.Equal(b.priv) {
		t.Fatal("the key changed on reload")
	}
	pub := mustB(t, a.PublicKey())
	if len(pub) != 65 || pub[0] != 4 {
		t.Fatal("public key is not an uncompressed point")
	}
}

func TestLoadRefusesACorruptKeyFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "push.json"), []byte(`{"private":"AAAA"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreateKey(dir); err == nil {
		t.Fatal("want an error")
	}
}

func TestSendDoesNotFollowARedirect(t *testing.T) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	hit := false
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true }))
	defer other.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	s := NewSender(newKey(t), "https://budget.example.test")
	s.HTTP = srv.Client()
	s.check = func(string) error { return nil }
	sub := Subscription{Endpoint: srv.URL, P256dh: b64.EncodeToString(ua.PublicKey().Bytes()), Auth: b64.EncodeToString(make([]byte, 16))}
	err := s.Send(context.Background(), sub, []byte("x"), Options{})
	if err == nil || !strings.Contains(err.Error(), "307") {
		t.Fatalf("want an error naming 307, got %v", err)
	}
	if hit {
		t.Fatal("the redirect was followed")
	}
}

func TestLoadReplacesAnEmptyKeyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "push.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := LoadOrCreateKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadOrCreateKey(dir)
	if err != nil || !a.priv.Equal(b.priv) {
		t.Fatalf("the new key was not kept: %v", err)
	}
}

func TestLoadNarrowsAWideKeyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "push.json")
	if _, err := LoadOrCreateKey(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreateKey(dir); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode is %v", info.Mode().Perm())
	}
}

func TestConcurrentStartsShareOneKeyAndLeaveNoTempFile(t *testing.T) {
	dir := t.TempDir()
	keys := make([]*Key, 8)
	var wg sync.WaitGroup
	for i := range keys {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k, err := LoadOrCreateKey(dir)
			if err != nil {
				t.Error(err)
			}
			keys[i] = k
		}()
	}
	wg.Wait()
	for _, k := range keys {
		if k == nil || !k.priv.Equal(keys[0].priv) {
			t.Fatal("starts ended with different keys")
		}
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 {
		t.Fatalf("folder holds %d files, want only push.json", len(files))
	}
}
