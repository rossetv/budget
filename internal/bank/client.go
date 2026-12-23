// Package bank reads from Enable Banking. It can only read: the few addresses it can call are listed
// in allowed, and none of them moves money.
package bank

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/rossetv/budget/internal/model"
)

const (
	apiAddress   = "https://api.enablebanking.com"
	audience     = "api.enablebanking.com"
	issuer       = "enablebanking.com"
	tokenLife    = 5 * time.Minute
	timeout      = 30 * time.Second
	answerLimit  = 8 << 20
	callbackPath = "/connect/callback"
)

// allowed is every route the client may call. do refuses anything else.
var allowed = map[string]*regexp.Regexp{
	http.MethodGet:  regexp.MustCompile(`^/(aspsps|accounts/[^/]+/(balances|transactions))$`),
	http.MethodPost: regexp.MustCompile(`^/(auth|sessions)$`),
}

// Client is the bank, read only. It implements model.Bank.
type Client struct {
	application string
	key         *rsa.PrivateKey
	redirect    string
	base        string
	http        *http.Client
	now         func() time.Time
}

var _ model.Bank = (*Client)(nil)

// Option changes what only a test or the development program needs.
type Option func(*Client)

// WithBaseURL replaces the bank's address.
func WithBaseURL(u string) Option { return func(c *Client) { c.base = u } }

// WithClock replaces the clock.
func WithClock(now func() time.Time) Option { return func(c *Client) { c.now = now } }

// New makes a client for an application id and its key. site is the app's own address, to which
// the bank returns the person.
func New(application string, key *rsa.PrivateKey, site string, opts ...Option) *Client {
	c := &Client{
		application: application,
		key:         key,
		redirect:    site + callbackPath,
		base:        apiAddress,
		now:         time.Now,
		http: &http.Client{
			Timeout:   timeout,
			Transport: &http.Transport{Proxy: http.ProxyFromEnvironment},
			// The signed request must never follow an answer to another address.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

func (c *Client) token() (string, error) {
	now := c.now()
	// The bank wants "aud" as a plain string, which jwt.RegisteredClaims would write as a list.
	t := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": issuer,
		"aud": audience,
		"iat": now.Unix(),
		"exp": now.Add(tokenLife).Unix(),
	})
	t.Header["kid"] = c.application
	s, err := t.SignedString(c.key)
	if err != nil {
		return "", errors.New("the request could not be signed with the bank key")
	}
	return s, nil
}

// do makes one signed call and decodes the answer into out. The errors it gives hold nothing of the
// request or the answer: the address and the body can name an account, a session or a person.
func (c *Client) do(ctx context.Context, method, route string, query map[string]string, body, out any, v *model.Visitor) error {
	if re := allowed[method]; re == nil || !re.MatchString(route) {
		return errors.New("this address is not one the app may call")
	}
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return errors.New("the request could not be written")
		}
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+route, payload)
	if err != nil {
		return errors.New("the request could not be made")
	}
	q := req.URL.Query()
	for k, val := range query {
		q.Set(k, val)
	}
	req.URL.RawQuery = q.Encode()
	tok, err := c.token()
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if v != nil {
		if v.IP != "" {
			req.Header.Set("Psu-Ip-Address", v.IP)
		}
		if v.UserAgent != "" {
			req.Header.Set("Psu-User-Agent", v.UserAgent)
		}
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("the bank service did not answer: %w", model.ErrUnavailable)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, answerLimit+1))
	if err != nil || len(raw) > answerLimit {
		return fmt.Errorf("the bank service's answer could not be read in full: %w", model.ErrUnavailable)
	}
	if resp.StatusCode/100 != 2 {
		err := c.failure(resp, raw)
		// A bank that wants more visitor headers than the app has refuses the ones it gets. Enable Banking
		// takes all the headers a bank lists, or none, so it is asked again without any.
		if v != nil && errors.Is(err, errHeaders) {
			return c.do(ctx, method, route, query, body, out, nil)
		}
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("the bank service's answer was not what was expected: %w", model.ErrUnavailable)
	}
	return nil
}

var codeForm = regexp.MustCompile(`^[A-Z][A-Z_]{1,59}$`)

var errHeaders = errors.New("the bank wants visitor details the app does not have")

func (c *Client) failure(resp *http.Response, raw []byte) error {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(raw, &e)
	code := e.Error
	if !codeForm.MatchString(code) {
		code = ""
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests || code == "ASPSP_RATE_LIMIT_EXCEEDED":
		return &model.RefusedError{RetryAt: c.retryAt(resp.Header.Get("Retry-After"))}
	case code == "EXPIRED_SESSION", code == "CLOSED_SESSION", code == "REVOKED_SESSION", code == "WRONG_SESSION_STATUS":
		return model.ErrAccessEnded
	case code == "ASPSP_ACCOUNT_NOT_ACCESSIBLE", code == "ACCOUNT_DOES_NOT_EXIST":
		return fmt.Errorf("the bank does not give this account (status %d, %s): %w", resp.StatusCode, code, model.ErrUnreadable)
	case code == "PSU_HEADER_NOT_PROVIDED":
		return fmt.Errorf("the bank service turned the request down (status %d): %w", resp.StatusCode, errHeaders)
	case code == "ASPSP_ERROR":
		return fmt.Errorf("the bank failed (status %d): %w: %w", resp.StatusCode, model.ErrBankFailed, model.ErrUnavailable)
	case resp.StatusCode >= 500, code == "ASPSP_TIMEOUT", resp.StatusCode == http.StatusRequestTimeout:
		return fmt.Errorf("the bank service or the bank failed (status %d): %w", resp.StatusCode, model.ErrUnavailable)
	}
	if code != "" {
		return fmt.Errorf("the bank service turned the request down (status %d, %s)", resp.StatusCode, code)
	}
	return fmt.Errorf("the bank service turned the request down (status %d)", resp.StatusCode)
}

func (c *Client) retryAt(h string) time.Time {
	if h == "" {
		return time.Time{}
	}
	if s, err := strconv.ParseInt(h, 10, 64); err == nil && s >= 0 {
		// More seconds than a Duration holds would wrap round into the past.
		s = min(s, int64(math.MaxInt64/time.Second))
		return c.now().Add(time.Duration(s) * time.Second)
	}
	if t, err := http.ParseTime(h); err == nil {
		return t
	}
	return time.Time{}
}
