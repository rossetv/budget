package web

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

func TestChangesFromAnotherSiteAreRefused(t *testing.T) {
	t.Parallel()
	const jamie = `{"name":"Jamie","email":"jamie@example.com","lookBack":"1m","last4":""}`
	for name, change := range map[string]func(r *http.Request){
		"cross-site fetch": func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		"other origin": func(r *http.Request) {
			r.Header.Del("Sec-Fetch-Site")
			r.Header.Set("Origin", "https://elsewhere.example.test")
		},
		"form content":    func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		"no content type": func(r *http.Request) { r.Header.Del("Content-Type") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := household(t)
			r := request(t, "POST", "/api/people", alex, jamie)
			change(r)
			if w := s.serve(r); w.Code < 400 {
				t.Fatalf("got %d", w.Code)
			}
			if _, err := s.store.PersonByEmail(t.Context(), "jamie@example.com"); err == nil {
				t.Error("the person was added")
			}
		})
	}
}

func TestACrossSiteRefreshIsRefused(t *testing.T) {
	t.Parallel()
	s := household(t)
	r := request(t, "POST", "/api/refresh", sam, "")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	wantProblem(t, s.serve(r), http.StatusForbidden, model.ProblemForbidden)
	if got := s.reader.asked(); len(got) > 0 {
		t.Errorf("the bank side was asked: %v", got)
	}
}

func TestEveryKindOfAnswerCarriesTheSecurityHeaders(t *testing.T) {
	t.Parallel()
	s := household(t)
	s.setUp(t)
	for _, c := range []struct {
		name, method, path, email string
		status                    int
		stored                    bool // may be kept by the browser
	}{
		{"page", "GET", "/", sam, 200, false},
		{"answer", "GET", "/api/profile", sam, 200, false},
		{"problem", "GET", "/api/settings", sam, 403, false},
		{"empty refusal", "GET", "/api/profile", stranger, 403, false},
		{"redirect", "GET", "/setup", alex, 303, false},
		{"not found", "GET", "/nothing", sam, 404, false},
		{"public page", "GET", "/privacy", "", 200, false},
		{"script", "GET", "/static/kit.js", sam, 200, true},
		{"font", "GET", "/static/fonts/inter-400.woff2", sam, 200, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := s.do(t, c.method, c.path, c.email, "")
			if w.Code != c.status {
				t.Fatalf("got %d, want %d", w.Code, c.status)
			}
			h := w.Header()
			for name, want := range map[string]string{
				"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer", "X-Frame-Options": "DENY",
			} {
				if h.Get(name) != want {
					t.Errorf("%s is %q", name, h.Get(name))
				}
			}
			csp := h.Get("Content-Security-Policy")
			if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "frame-ancestors 'none'") ||
				strings.Contains(csp, "unsafe") || strings.Contains(csp, "http") || strings.Contains(csp, "*") {
				t.Errorf("the policy is %q", csp)
			}
			if !strings.Contains(h.Get("Permissions-Policy"), "camera=()") {
				t.Errorf("Permissions-Policy is %q", h.Get("Permissions-Policy"))
			}
			if stored := h.Get("Cache-Control") != "no-store"; stored != c.stored {
				t.Errorf("Cache-Control is %q", h.Get("Cache-Control"))
			}
		})
	}
}

func TestTheMadeUpStatesAreNeverPacked(t *testing.T) {
	t.Parallel()
	must(t, fs.WalkDir(files, ".", func(name string, _ fs.DirEntry, err error) error {
		if strings.Contains(name, "states") {
			t.Errorf("%s was packed", name)
		}
		return err
	}))
	s := household(t)
	for _, path := range []string{"/static/states/index.html", "/static/states/loader.js", "/static/states/usual.json"} {
		if w := s.do(t, "GET", path, alex, ""); w.Code != http.StatusNotFound {
			t.Errorf("%s gave %d", path, w.Code)
		}
	}
}

func TestPublicPagesOpenToEveryoneAndLoadNothingElse(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for _, path := range []string{"/privacy", "/terms"} {
		w := s.do(t, "GET", path, "", "")
		if w.Code != http.StatusOK {
			t.Fatalf("%s gave %d", path, w.Code)
		}
		body := strings.ToLower(w.Body.String())
		if strings.Contains(body, "google") {
			t.Errorf("%s names one sign-in, though another household may use another", path)
		}
		for _, loads := range []string{"<script", "<link", "src=", "url(", "@import", "://", "style=", "<img", "<iframe"} {
			if strings.Contains(body, loads) {
				t.Errorf("%s holds %q", path, loads)
			}
		}
		csp := w.Header().Get("Content-Security-Policy")
		if strings.Contains(csp, "'self'") || !strings.Contains(csp, "style-src 'sha256-") {
			t.Errorf("%s has the policy %q", path, csp)
		}
	}
}

// pageOf answers Period with what it is given.
type pageOf struct {
	model.View
	page model.PeriodPage
	err  error
}

func (p pageOf) Period(context.Context, model.Person, int) (model.PeriodPage, error) {
	return p.page, p.err
}

func TestThePeriod(t *testing.T) {
	t.Parallel()
	read := pageOf{page: model.PeriodPage{State: model.StateLive, Banks: []string{}, Accounts: []string{"Main"}}}
	t.Run("read without a balance gives a null period", func(t *testing.T) {
		t.Parallel()
		w := household(t, read).do(t, "GET", "/api/period?ago=0", sam, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"state":"live"`) || !strings.Contains(w.Body.String(), `"period":null`) {
			t.Errorf("got %d %s", w.Code, w.Body.String())
		}
	})
	t.Run("past the look-back", func(t *testing.T) {
		t.Parallel()
		s := household(t, pageOf{err: &view.OutOfReachError{Since: "2027-02-01"}})
		wantProblem(t, s.do(t, "GET", "/api/period?ago=9", sam, ""), http.StatusForbidden, model.ProblemOutOfReach)
	})
	t.Run("past the oldest", func(t *testing.T) {
		t.Parallel()
		s := household(t, pageOf{err: model.ErrNotFound})
		wantProblem(t, s.do(t, "GET", "/api/period?ago=9", sam, ""), http.StatusNotFound, model.ProblemNotFound)
	})
	t.Run("a removed person", func(t *testing.T) {
		t.Parallel()
		wantEmptyForbidden(t, household(t, pageOf{err: view.ErrNobody}).do(t, "GET", "/api/period?ago=0", sam, ""))
	})
	for _, ago := range []string{"-1", "x", "1e3"} {
		t.Run("ago "+ago, func(t *testing.T) {
			t.Parallel()
			w := household(t, read).do(t, "GET", "/api/period?ago="+ago, sam, "")
			wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
			if problemIn(t, w).Field != "ago" {
				t.Errorf("the field is %q", problemIn(t, w).Field)
			}
		})
	}
	t.Run("refresh reads first", func(t *testing.T) {
		t.Parallel()
		s := household(t, read)
		if w := s.do(t, "POST", "/api/refresh", sam, ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"period":null`) {
			t.Errorf("got %d %s", w.Code, w.Body.String())
		}
		if got := s.reader.asked(); len(got) != 1 || got[0] != "refresh" {
			t.Errorf("the reader was asked %v", got)
		}
	})
}

// serveBy serves in the background, so that a handler that never returns fails the test instead of hanging it.
func serveBy(t *testing.T, s *site, r *http.Request, release func()) *httptest.ResponseRecorder {
	t.Helper()
	var w *httptest.ResponseRecorder
	done := make(chan struct{})
	go func() {
		defer close(done)
		w = s.serve(r)
	}()
	select {
	case <-done:
		return w
	case <-time.After(5 * time.Second):
		release()
		<-done
		t.Fatal("the request was still waiting after 5 seconds")
		return nil
	}
}

// Not parallel: it shortens the wait every refresh is built with.
func TestASlowRefreshAnswersWithThePeriodAsItStandsAndReadsOn(t *testing.T) {
	was := refreshWait
	refreshWait = 20 * time.Millisecond
	t.Cleanup(func() { refreshWait = was })
	s := household(t, pageOf{page: model.PeriodPage{State: model.StateLoading, Banks: []string{}, Accounts: []string{}}})
	s.reader.hold = make(chan struct{})
	release := sync.OnceFunc(func() { close(s.reader.hold) })
	defer release()
	ctx, leave := context.WithCancel(t.Context())
	w := serveBy(t, s, request(t, "POST", "/api/refresh", sam, "").WithContext(ctx), release)
	leave()
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"state":"loading"`) {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	for i := 0; i < 1000 && len(s.reader.asked()) == 0; i++ {
		time.Sleep(time.Millisecond)
	}
	s.reader.mu.Lock()
	defer s.reader.mu.Unlock()
	if s.reader.readCtx == nil || s.reader.readCtx.Err() != nil {
		t.Error("the read was not left running once the person had their answer")
	}
}

// Not parallel: it lengthens the wait every refresh is built with.
func TestARefreshIsLetGoWhenThePersonLeaves(t *testing.T) {
	was := refreshWait
	refreshWait = time.Hour
	t.Cleanup(func() { refreshWait = was })
	s := household(t, pageOf{page: model.PeriodPage{State: model.StateLoading, Banks: []string{}, Accounts: []string{}}})
	s.reader.hold = make(chan struct{})
	ctx, leave := context.WithCancel(t.Context())
	release := sync.OnceFunc(func() { close(s.reader.hold) })
	defer release()
	go func() {
		for ctx.Err() == nil && len(s.reader.asked()) == 0 {
			time.Sleep(time.Millisecond)
		}
		leave()
	}()
	serveBy(t, s, request(t, "POST", "/api/refresh", sam, "").WithContext(ctx), release)
}
