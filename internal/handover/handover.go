// Package handover posts a file to a one-time link of another app, and only to an app the settings list.
package handover

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const (
	maxAnswer  = 8 << 10
	maxHeaders = 64 << 10
	maxName    = 255 // bytes, before percent-encoding
	maxEnding  = 32  // a longer one is no file ending worth keeping
)

var (
	// ErrLink means the link is not a listed address followed by a code.
	ErrLink = errors.New("not a link of a listed app")
	// ErrNotSent means none of the file left: the app was not reached or did not answer as one that takes it.
	ErrNotSent = errors.New("the app was not reached")
)

// Refused is an app's answer that it did not take the file.
type Refused struct {
	Reason string // the app's own words, empty when it gave none
}

func (*Refused) Error() string { return "the app did not take the file" }

// Unclear means the file went out and it is not known whether the app took it.
type Unclear struct {
	Reason string // the words that came back, empty when there were none
	Wait   int    // the seconds the app asked to wait, zero when it did not say
}

func (*Unclear) Error() string { return "the app may have taken the file" }

var codeForm = regexp.MustCompile(`^[A-Za-z0-9_-]{20,128}$`)

// Parse reads the list of apps, comma-separated https://<host>/drop#=http://<inside>/drop, into the start of
// each app's links and the address the file goes to instead. Its error says no value.
func Parse(setting string) (map[string]string, error) {
	bad := errors.New("not a list of https://<host>/drop#=http://<inside>/drop, comma-separated, each host once")
	to := map[string]string{}
	for _, pair := range strings.Split(setting, ",") {
		prefix, inside, _ := strings.Cut(strings.TrimSpace(pair), "=")
		public, err := url.Parse(strings.TrimSuffix(prefix, "#"))
		if err != nil || public.Host == "" || prefix != "https://"+strings.ToLower(public.Host)+"/drop#" {
			return nil, bad
		}
		in, err := url.Parse(inside)
		if err != nil || in.Host == "" || inside != "http://"+in.Host+"/drop" || to[prefix] != "" {
			return nil, bad
		}
		to[prefix] = inside
	}
	return to, nil
}

// Client sends files to the apps of one list.
type Client struct {
	to        map[string]string
	transport *http.Transport // used without an http.Client, which would follow redirects
}

// New returns a client for a list that Parse gave.
func New(to map[string]string) *Client {
	return &Client{to: to, transport: &http.Transport{
		Proxy:                  nil, // the file stays inside, whatever HTTPS_PROXY says
		DisableKeepAlives:      true,
		DisableCompression:     true,
		ExpectContinueTimeout:  time.Second,
		MaxResponseHeaderBytes: maxHeaders,
	}}
}

// Prefixes are what a link may begin with.
func (c *Client) Prefixes() []string { return slices.Sorted(maps.Keys(c.to)) }

// split compares the link as it was given: a parsed one could name another place than its text shows.
func (c *Client) split(link string) (prefix, code string, ok bool) {
	for p := range c.to {
		if code, ok := strings.CutPrefix(link, p); ok && codeForm.MatchString(code) {
			return p, code, true
		}
	}
	return "", "", false
}

// Send posts file to link, once, and gives the app's own JSON answer when it took it. since is left out when
// zero. An error is ErrLink, ErrNotSent, an *Unclear or a *Refused, and none holds the link's code.
func (c *Client) Send(ctx context.Context, link string, file []byte, name string, since time.Time) (string, error) {
	prefix, code, ok := c.split(link)
	if !ok {
		return "", ErrLink
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.to[prefix], nil)
	if err != nil {
		return "", ErrNotSent
	}
	// The app is asked as its public address would be.
	req.Host, _, _ = strings.Cut(strings.TrimPrefix(prefix, "https://"), "/")
	// With no GetBody the transport cannot send the file a second time.
	var sent atomic.Bool
	req.Body = io.NopCloser(&content{file: bytes.NewReader(file), sent: &sent})
	req.ContentLength = int64(len(file))
	// The app can refuse the link before the file goes out.
	req.Header.Set("Expect", "100-continue")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Upload-Token", code)
	req.Header.Set("X-Drop-Name", url.PathEscape(cutName(name)))
	if !since.IsZero() {
		req.Header.Set("X-Drop-Since", since.UTC().Format(time.RFC3339))
	}
	res, err := c.transport.RoundTrip(req)
	if err != nil {
		if sent.Load() {
			return "", &Unclear{}
		}
		return "", ErrNotSent
	}
	defer func() { _ = res.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	var fields map[string]json.RawMessage
	if err != nil || len(data) > maxAnswer || json.Unmarshal(data, &fields) != nil {
		fields = nil
	}
	said, failed := fields["error"]
	ok = res.StatusCode == http.StatusOK || res.StatusCode == http.StatusCreated
	if ok && len(fields) > 0 && !failed && sent.Load() {
		return strings.ReplaceAll(string(data), code, "[code]"), nil
	}
	var reason string
	_ = json.Unmarshal(said, &reason) // no reason is one of the answers
	reason = strings.ReplaceAll(reason, code, "[code]")
	// A 5xx, whatever its words, may come from something in front of an app that has the file.
	if res.StatusCode/100 == 2 || res.StatusCode >= 500 {
		if !sent.Load() {
			return "", ErrNotSent
		}
		wait, err := strconv.Atoi(res.Header.Get("Retry-After"))
		if err != nil || wait < 0 {
			wait = 0
		}
		return "", &Unclear{Reason: reason, Wait: wait}
	}
	return "", &Refused{Reason: reason}
}

// content is a file on its way out. It notes when the first of it is asked for, since from then on the app may
// have it.
type content struct {
	file *bytes.Reader // not embedded: its WriteTo would go past Read
	sent *atomic.Bool
}

func (c *content) Read(p []byte) (int, error) {
	c.sent.Store(true)
	return c.file.Read(p)
}

// cutName shortens name to maxName bytes between two characters, keeping its ending.
func cutName(name string) string {
	name = strings.ToValidUTF8(name, "_")
	if len(name) <= maxName {
		return name
	}
	ending := path.Ext(name)
	if len(ending) > maxEnding {
		ending = ""
	}
	n := maxName - len(ending)
	for !utf8.RuneStart(name[n]) {
		n--
	}
	return name[:n] + ending
}
