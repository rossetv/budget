// Package push sends phone notifications as standard Web Push: end-to-end encrypted, signed with
// VAPID, and only to the push services of Apple, Google, Mozilla and Microsoft.
package push

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrGone says the push service no longer knows the subscription, or refuses it for good, so it should be dropped.
var ErrGone = errors.New("push subscription is gone")

// Subscription is what the browser hands over when it subscribes.
type Subscription struct {
	Endpoint string
	P256dh   string // base64url
	Auth     string // base64url
}

// Urgency is the Urgency header of RFC 8030.
type Urgency string

const (
	VeryLow Urgency = "very-low"
	Low     Urgency = "low"
	Normal  Urgency = "normal"
	High    Urgency = "high"
)

// Options shape one message. A zero TTL is a message that is dropped if the phone is not reachable
// at once; an empty Urgency is normal; an empty Topic lets messages queue instead of replacing each other.
type Options struct {
	TTL     int
	Topic   string // at most 32 characters of base64url; pass a hash
	Urgency Urgency
}

// Sender signs and sends messages.
type Sender struct {
	key  *Key
	site string
	// HTTP is replaceable for tests.
	HTTP  *http.Client
	check func(string) error
	now   func() time.Time
}

// NewSender makes a Sender that names site (the app's address) as the VAPID contact.
func NewSender(key *Key, site string) *Sender {
	return &Sender{
		key:  key,
		site: site,
		HTTP: &http.Client{
			Timeout:   10 * time.Second,
			Transport: &http.Transport{Proxy: http.ProxyFromEnvironment},
		},
		check: CheckEndpoint,
		now:   time.Now,
	}
}

// CheckEndpoint refuses any endpoint that is not an https address on a known push service.
func CheckEndpoint(endpoint string) error {
	u, err := url.Parse(endpoint)
	if err != nil {
		return errors.New("push endpoint is not a URL")
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Host != u.Hostname() {
		return errors.New("push endpoint must be plain https on the default port")
	}
	switch {
	case host == "push.apple.com", strings.HasSuffix(host, ".push.apple.com"),
		host == "fcm.googleapis.com",
		host == "updates.push.services.mozilla.com",
		strings.HasSuffix(host, ".notify.windows.com"):
		return nil
	}
	return errors.New("push endpoint is not on a known push service")
}

func topicOK(s string) bool {
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

// Send encrypts payload for the subscription and posts it. A subscription the service has dropped, or refuses
// for good, gives ErrGone.
func (s *Sender) Send(ctx context.Context, sub Subscription, payload []byte, opts Options) error {
	if err := s.check(sub.Endpoint); err != nil {
		return err
	}
	if len(opts.Topic) > 32 || !topicOK(opts.Topic) {
		return errors.New("push topic must be at most 32 characters of base64url")
	}
	uaPublic, err := b64.DecodeString(strings.TrimRight(sub.P256dh, "="))
	if err != nil {
		return errors.New("push subscription key is not base64url")
	}
	auth, err := b64.DecodeString(strings.TrimRight(sub.Auth, "="))
	if err != nil {
		return errors.New("push subscription secret is not base64url")
	}
	body, err := encrypt(payload, uaPublic, auth)
	if err != nil {
		return err
	}
	authz, err := s.authorization(sub.Endpoint)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	urgency := opts.Urgency
	if urgency == "" {
		urgency = Normal
	}
	req.Header.Set("Authorization", authz)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(max(opts.TTL, 0)))
	req.Header.Set("Urgency", string(urgency))
	if opts.Topic != "" {
		req.Header.Set("Topic", opts.Topic)
	}
	// An allowed host must not hand the message on to another address.
	client := *s.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("push request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusAccepted:
		return nil
	case http.StatusBadRequest, http.StatusForbidden, http.StatusNotFound, http.StatusGone, http.StatusRequestEntityTooLarge:
		// None of these can come right by being tried again. A 403 is the service refusing the server's key, and the
		// app subscribes again with the current one when it is next opened.
		return ErrGone
	}
	return fmt.Errorf("push service answered %d", resp.StatusCode)
}

// authorization is the VAPID header of RFC 8292 for the service the endpoint names.
func (s *Sender) authorization(endpoint string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"aud": u.Scheme + "://" + u.Host,
		"exp": s.now().Add(12 * time.Hour).Unix(),
		"sub": s.site,
	}).SignedString(s.key.priv)
	if err != nil {
		return "", err
	}
	return "vapid t=" + tok + ", k=" + s.key.PublicKey(), nil
}
