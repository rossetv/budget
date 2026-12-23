package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/devaccess"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/store"
	"github.com/rossetv/budget/internal/view"
)

const (
	team     = "example.cloudflareaccess.com"
	siteURL  = "https://budget.example.test"
	host     = "budget.example.test"
	code     = "ABCD2345"
	alex     = "alex@example.com"
	sam      = "sam@example.com"
	stranger = "jamie@example.com"
)

var (
	audiences = map[access.Part]string{
		access.Site: strings.Repeat("a", 64), access.Connect: strings.Repeat("b", 64), access.MCP: strings.Repeat("c", 64),
	}
	signIn *devaccess.Access
	noon   = time.Date(2027, 3, 3, 12, 0, 0, 0, time.UTC)
)

// The checker fetches the sign-in's keys through the default transport, which the pretend sign-in answers.
func TestMain(m *testing.M) {
	var err error
	if signIn, err = devaccess.New(team, audiences); err != nil {
		panic(err)
	}
	http.DefaultTransport = signIn
	os.Exit(m.Run())
}

// fakeReader stands for the bank side. It counts what it is asked, so a test can see that nothing went through.
type fakeReader struct {
	mu      sync.Mutex
	calls   []string
	codes   []string
	start   string
	finish  error
	added   bool
	refresh error
	hold    chan struct{} // when set, Refresh waits for it to close
	readCtx context.Context
	failure error // what SetTracking and ChangeBudgets answer
	edit    model.BudgetEdit
	from    model.Date
}

func (f *fakeReader) SetTracking(_ context.Context, from model.Date) error {
	f.called("tracking")
	f.mu.Lock()
	f.from = from
	f.mu.Unlock()
	return f.failure
}

func (f *fakeReader) ChangeBudgets(_ context.Context, e model.BudgetEdit) error {
	f.called("budgets")
	f.mu.Lock()
	f.edit = e
	f.mu.Unlock()
	return f.failure
}

func (f *fakeReader) called(what string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, what)
}

func (f *fakeReader) asked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakeReader) Refresh(ctx context.Context, _ model.Visitor) error {
	f.mu.Lock()
	f.readCtx = ctx
	f.mu.Unlock()
	f.called("refresh")
	if f.hold != nil {
		<-f.hold
	}
	return f.refresh
}

func (f *fakeReader) Banks(context.Context, string) (model.BankList, error) {
	f.called("banks")
	return model.BankList{Countries: []string{"IE"}, Banks: []model.BankChoice{}}, nil
}

func (f *fakeReader) Prepare(context.Context, model.ConnectRequest) (string, error) {
	f.called("prepare")
	return "state-1", nil
}

func (f *fakeReader) Start(_ context.Context, state string) (string, error) {
	f.called("start")
	if state != "state-1" {
		return "", model.ErrUnknownReturn
	}
	return f.start, nil
}

func (f *fakeReader) Finish(_ context.Context, _, code string, _ model.Visitor) (bool, error) {
	f.called("finish")
	f.mu.Lock()
	f.codes = append(f.codes, code)
	f.mu.Unlock()
	return f.added, f.finish
}

func (f *fakeReader) Count(context.Context, model.CountChoice, model.Visitor) error {
	f.called("count")
	return nil
}

func (f *fakeReader) Disconnect(context.Context, int64, model.Visitor) error {
	f.called("disconnect")
	return nil
}

// fakeRates counts how often the rates were woken, and knows no rate.
type fakeRates struct{ woken atomic.Int32 }

func (f *fakeRates) Rate(context.Context, string, string, model.Date) (model.Rate, error) {
	return model.Rate{}, model.ErrNoRate
}
func (f *fakeRates) Wake() { f.woken.Add(1) }

// logs keeps what the app wrote.
type logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

type site struct {
	h      http.Handler
	store  *store.Store
	reader *fakeReader
	rates  *fakeRates
	logs   *logs
	alex   model.Person
	sam    model.Person
}

// newSite is an installation with no admin yet. A view given replaces the real one.
func newSite(t *testing.T, v ...model.View) *site {
	t.Helper()
	st, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s := &site{store: st, reader: &fakeReader{start: "https://bank.example.test/approve"}, logs: &logs{}, rates: &fakeRates{}}
	var shown model.View = view.New(st, func() time.Time { return noon }, view.WithFX(s.rates))
	if len(v) > 0 {
		shown = v[0]
	}
	s.h, err = New(Parts{
		Store: st, Reader: s.reader, View: shown, Rates: s.rates, Prices: &fakePrices{}, Access: access.New(team, audiences),
		Site: siteURL, Code: code, Log: slog.New(slog.NewTextHandler(s.logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// household is a site claimed by Alex, with Sam as a member.
func household(t *testing.T, v ...model.View) *site {
	t.Helper()
	s := newSite(t, v...)
	ctx := t.Context()
	var err error
	if s.alex, err = s.store.Claim(ctx, alex); err != nil {
		t.Fatal(err)
	}
	name := "Alex"
	must(t, s.store.ChangePerson(ctx, s.alex.ID, model.PersonChange{Name: &name}))
	if s.sam, err = s.store.AddPerson(ctx, model.NewPerson{Name: "Sam", Email: sam, LookBack: model.LookBackMonth}); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *site) setUp(t *testing.T) {
	t.Helper()
	must(t, s.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.SetUp = true }))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func proof(t *testing.T, email string, part access.Part) string {
	t.Helper()
	p, err := signIn.Proof(email, part)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// request is one request from the page. An empty email sends no proof; the part is the one the path needs.
func request(t *testing.T, method, path, email, body string) *http.Request {
	t.Helper()
	part := access.Site
	if strings.HasPrefix(path, "/connect/") {
		part = access.Connect
	}
	return requestFor(t, method, path, email, part, body)
}

func requestFor(t *testing.T, method, path, email string, part access.Part, body string) *http.Request {
	t.Helper()
	r := httptest.NewRequest(method, siteURL+path, strings.NewReader(body))
	r.Host = host
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if email != "" {
		r.Header.Set(access.Header, proof(t, email, part))
	}
	return r
}

func (s *site) serve(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.h.ServeHTTP(w, r)
	return w
}

func (s *site) do(t *testing.T, method, path, email, body string) *httptest.ResponseRecorder {
	t.Helper()
	return s.serve(request(t, method, path, email, body))
}

func problemIn(t *testing.T, w *httptest.ResponseRecorder) model.Problem {
	t.Helper()
	var p model.Problem
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatalf("the answer %d is no Problem: %q", w.Code, w.Body.String())
	}
	return p
}

func wantProblem(t *testing.T, w *httptest.ResponseRecorder, status int, code model.ProblemCode) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("got %d %q, want %d %s", w.Code, w.Body.String(), status, code)
	}
	if p := problemIn(t, w); p.Code != code {
		t.Fatalf("got the code %q, want %q", p.Code, code)
	}
}

func wantEmptyForbidden(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if body, _ := io.ReadAll(w.Body); w.Code != http.StatusForbidden || len(body) != 0 {
		t.Fatalf("got %d %q, want an empty 403", w.Code, body)
	}
}

func TestTheLogHoldsNoCardDigits(t *testing.T) {
	t.Parallel()
	s := household(t)
	s.do(t, "PATCH", "/api/cards/8642", alex, `{"name":"Food card"}`)
	s.do(t, "PATCH", "/api/cards/8642", sam, `{"name":"Sam's"}`)
	s.do(t, "PATCH", "//api/cards/8642", alex, `{}`)
	s.do(t, "PATCH", "/api/cards/8642", "", `{}`)
	got := s.logs.String()
	if !strings.Contains(got, `msg="refused a sign-in" path=/api/cards/{last4} `) ||
		strings.Count(got, "msg=request method=PATCH path=/api/cards/{last4} ") != 4 || strings.Contains(got, "cards/8642") {
		t.Errorf("logged:\n%s", got)
	}
}

// unnaming is a store that cannot save a card's name.
type unnaming struct{ model.Store }

func (unnaming) NameCard(context.Context, string, string) error {
	return errors.New("the disk is full")
}

func TestAFailedCardRenameLeavesNoDigitsInTheLog(t *testing.T) {
	t.Parallel()
	s := household(t)
	var err error
	s.h, err = New(Parts{
		Store: unnaming{s.store}, Access: access.New(team, audiences), Site: siteURL, Code: code,
		Log: slog.New(slog.NewTextHandler(s.logs, nil)),
	})
	must(t, err)
	s.do(t, "PATCH", "/api/cards/8642", alex, `{"name":""}`)
	got := s.logs.String()
	if !strings.Contains(got, `msg="request failed" method=PATCH path=/api/cards/{last4} `) || strings.Contains(got, "cards/8642") {
		t.Errorf("logged:\n%s", got)
	}
}
