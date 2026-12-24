package handover

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	prefix = "https://files.example.com/drop#"
	code   = "abcdefghijklmnopqrstuvwxyz012345"
)

// to is a client whose one listed app is handled by h.
func to(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New(map[string]string{prefix: srv.URL + "/drop"})
}

func TestAFileArrivesWithTheHeadersOfTheHandover(t *testing.T) {
	t.Parallel()
	var got *http.Request
	var body []byte
	c := to(t, func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		_, _ = io.WriteString(w, `{"id":7,"echo":"`+code+`"}`)
	})
	since := time.Date(2027, 3, 4, 13, 5, 6, 0, time.FixedZone("", 3600))
	answer, err := c.Send(context.Background(), prefix+code, []byte("%PDF-1.4"), "Façade 100%.pdf", since)
	if err != nil || strings.Contains(answer, code) || !strings.Contains(answer, `"id":7`) {
		t.Fatalf("%q, %v", answer, err)
	}
	name, err := url.PathUnescape(got.Header.Get("X-Drop-Name"))
	if err != nil || name != "Façade 100%.pdf" {
		t.Errorf("name %q, %v", name, err)
	}
	if got.Host != "files.example.com" || got.URL.Path != "/drop" || got.Header.Get("X-Upload-Token") != code ||
		got.Header.Get("X-Drop-Since") != "2027-03-04T12:05:06Z" || got.ContentLength != 8 || string(body) != "%PDF-1.4" {
		t.Errorf("host %q path %q length %d body %q headers %v", got.Host, got.URL.Path, got.ContentLength, body, got.Header)
	}
}

func TestEachAnswerEndsAsTakenRefusedOrUnclearAfterOneSend(t *testing.T) {
	t.Parallel()
	answers := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}
	}
	for name, one := range map[string]struct {
		app  http.HandlerFunc
		want error // *Refused or *Unclear, with the words that came back
	}{
		"a refusal before the file": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"no such link `+code+`"}`)
		}, &Refused{"no such link [code]"}},
		"a 5xx with words": {answers(503, `{"error":"busy `+code+`"}`), &Unclear{Reason: "busy [code]"}},
		"a bare 5xx":       {answers(502, "<html>"), &Unclear{}},
		"a page in place":  {answers(200, "<html>"), &Unclear{}},
		"a broken connection": {func(_ http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			panic(http.ErrAbortHandler)
		}, &Unclear{}},
		"a 5xx before the file": {func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"error":"busy"}`)
		}, ErrNotSent},
		"a redirect": {func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/elsewhere", http.StatusSeeOther)
		}, &Refused{}},
	} {
		var calls atomic.Int32
		c := to(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); one.app(w, r) })
		_, err := c.Send(context.Background(), prefix+code, []byte("file"), "a.pdf", time.Time{})
		if !reflect.DeepEqual(err, one.want) {
			t.Errorf("%s: %#v, want %#v", name, err, one.want)
		}
		if calls.Load() != 1 {
			t.Errorf("%s: asked %d times", name, calls.Load())
		}
	}
}

// Go's own test server closes the connection of an early answer itself, so this app is written by hand.
func TestAnAppThatRefusesEarlyGetsNoneOfTheFile(t *testing.T) {
	t.Parallel()
	for status, want := range map[string]error{"404 Not Found": &Refused{}, "503 Service Unavailable": ErrNotSent} {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Close() })
		got := make(chan int, 1)
		go func() {
			conn, err := l.Accept()
			if err != nil {
				got <- -1
				return
			}
			defer func() { _ = conn.Close() }()
			r := bufio.NewReader(conn)
			if _, err := http.ReadRequest(r); err != nil {
				got <- -1
				return
			}
			_, _ = io.WriteString(conn, "HTTP/1.1 "+status+"\r\nContent-Length: 2\r\n\r\n{}")
			n, _ := io.Copy(io.Discard, r)
			got <- int(n)
		}()
		c := New(map[string]string{prefix: "http://" + l.Addr().String() + "/drop"})
		_, err = c.Send(context.Background(), prefix+code, []byte("file"), "a.pdf", time.Time{})
		if n := <-got; n != 0 || !reflect.DeepEqual(err, want) {
			t.Errorf("%s: %d bytes of the file left, %#v", status, n, err)
		}
	}
}

func TestNothingLeavesForAnAppThatIsNotThereOrALinkThatIsNotListed(t *testing.T) {
	t.Parallel()
	gone := New(map[string]string{prefix: "http://127.0.0.1:1/drop"})
	if _, err := gone.Send(context.Background(), prefix+code, []byte("file"), "a.pdf", time.Time{}); !errors.Is(err, ErrNotSent) {
		t.Errorf("an app that is not there: %v", err)
	}
	c := to(t, func(http.ResponseWriter, *http.Request) { t.Error("sent") })
	for _, link := range []string{
		"https://other.example.com/drop#" + code, "https://files.example.com.example.org/drop#" + code,
		"https://files.example.com/drop?x#" + code, prefix + "short", prefix + code + "/..", prefix + code + "\r\nX: y", code,
	} {
		if _, err := c.Send(context.Background(), link, []byte("file"), "a.pdf", time.Time{}); !errors.Is(err, ErrLink) {
			t.Errorf("%q: %v", link, err)
		}
	}
}

// Budget's containers have HTTPS_PROXY set.
func TestTheFileNeverGoesThroughAProxy(t *testing.T) {
	t.Parallel()
	if New(nil).transport.Proxy != nil {
		t.Error("the client has a proxy")
	}
}

func TestAListOfAppsIsReadWholeOrNotAtAll(t *testing.T) {
	t.Parallel()
	got, err := Parse("https://a.example.com/drop#=http://a:8080/drop, https://b.example.com/drop#=http://b/drop")
	if err != nil || len(got) != 2 || got["https://a.example.com/drop#"] != "http://a:8080/drop" {
		t.Fatalf("%v, %v", got, err)
	}
	good := "https://a.example.com/drop#=http://a/drop"
	for _, bad := range []string{
		"", good + ",", good + "," + good, "http://a.example.com/drop#=http://a/drop", "https://a.example.com/drop=http://a/drop",
		"https://A.example.com/drop#=http://a/drop", "https://u@a.example.com/drop#=http://a/drop", "https://a.example.com/x/drop#=http://a/drop",
		"https://a.example.com/drop#=https://a/drop", "https://a.example.com/drop#=http://a/other", "https://a.example.com/drop#=http://u@a/drop",
		"https://a.example.com/drop#=http://a/drop?x=1", "https://a.example.com/drop#",
	} {
		if got, err := Parse(bad); err == nil {
			t.Errorf("%q was read as %v", bad, got)
		}
	}
}
