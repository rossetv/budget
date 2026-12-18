package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/config"
	"github.com/rossetv/budget/internal/devaccess"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/store"
)

const (
	team  = "example.cloudflareaccess.com"
	alex  = "alex@example.com"
	robin = "robin@example.com"
)

var audiences = map[access.Part]string{
	access.Site:    strings.Repeat("a", 64),
	access.Connect: strings.Repeat("b", 64),
	access.MCP:     strings.Repeat("c", 64),
}

var bankKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
})

// signIn plays Cloudflare Access for the app's own fetch of the team's keys. It changes the default
// transport, so the tests that use it do not run in parallel.
func signIn(t *testing.T) *devaccess.Access {
	t.Helper()
	a, err := devaccess.New(team, audiences)
	if err != nil {
		t.Fatal(err)
	}
	before := http.DefaultTransport
	http.DefaultTransport = a
	t.Cleanup(func() { http.DefaultTransport = before })
	return a
}

// lockedBuffer is a log the app writes to from several goroutines.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type app struct {
	site, health string
	log          *lockedBuffer
	stop         func() error
}

// startApp serves the app on free ports with this data folder.
func startApp(t *testing.T, dir string) *app {
	t.Helper()
	site, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	well, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := &app{site: "http://" + site.Addr().String(), health: "http://" + well.Addr().String() + "/health", log: &lockedBuffer{}}
	c := config.Config{
		Site: "https://budget.example.test", Team: team, Audiences: audiences,
		BankApplication: "00000000-0000-4000-8000-000000000001", BankKey: bankKey(),
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() { ended <- serve(ctx, c, dir, site, well, slog.New(slog.NewTextHandler(a.log, nil))) }()
	var once sync.Once
	var result error
	a.stop = func() error {
		once.Do(func() { cancel(); result = <-ended })
		return result
	}
	t.Cleanup(func() { _ = a.stop() })
	for range 250 {
		if !strings.Contains(a.log.String(), "serving") {
			time.Sleep(20 * time.Millisecond)
		}
	}
	return a
}

// withStore changes the data folder while the app is not running.
func withStore(t *testing.T, dir string, change func(context.Context, *store.Store) error) {
	t.Helper()
	s, err := store.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := change(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

var client = &http.Client{
	Timeout:       10 * time.Second,
	Transport:     &http.Transport{},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func send(t *testing.T, method, address, proof, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if proof != "" {
		req.Header.Set(access.Header, proof)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	got, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(got)
}

func TestEachPartOpensOnlyWithItsOwnProof(t *testing.T) {
	sign := signIn(t)
	dir := t.TempDir()
	withStore(t, dir, func(ctx context.Context, s *store.Store) error {
		_, err := s.Claim(ctx, alex)
		return err
	})
	a := startApp(t, dir)

	const hello = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}` //nolint:misspell // the protocol's own word
	doors := []struct {
		method, path, body string
		part               access.Part
		opens              int
	}{
		{"GET", "/api/profile", "", access.Site, http.StatusOK},
		{"GET", "/connect/start?state=unknown", "", access.Connect, http.StatusSeeOther},
		{"POST", "/mcp", hello, access.MCP, http.StatusOK},
	}
	for _, door := range doors {
		for _, part := range []access.Part{access.Site, access.Connect, access.MCP} {
			proof, err := sign.Proof(alex, part)
			if err != nil {
				t.Fatal(err)
			}
			status, body := send(t, door.method, a.site+door.path, proof, door.body)
			switch {
			case part == door.part && status != door.opens:
				t.Errorf("%s with its own proof answered %d", door.path, status)
			case part != door.part && (status != http.StatusForbidden || body != ""):
				t.Errorf("%s with a proof for %s answered %d %q", door.path, part, status, body)
			}
		}
		if status, body := send(t, door.method, a.site+door.path, "", door.body); status != http.StatusForbidden || body != "" {
			t.Errorf("%s without a proof answered %d %q", door.path, status, body)
		}
	}
	if strings.Contains(a.log.String(), alex) {
		t.Error("the log holds an address")
	}
}

var codeLine = regexp.MustCompile(`code=([A-Z2-9]{8})\b`)

func TestTheLoggedCodeClaimsTheSiteAndIsLoggedOnlyUntilSetupIsDone(t *testing.T) {
	sign := signIn(t)
	dir := t.TempDir()
	a := startApp(t, dir)
	proof, err := sign.Proof(robin, access.Site)
	if err != nil {
		t.Fatal(err)
	}
	found := codeLine.FindStringSubmatch(a.log.String())
	if found == nil {
		t.Fatal("no code in the log while setup is not done")
	}
	if status, _ := send(t, "POST", a.site+"/api/setup/claim", proof, `{"code":"`+found[1]+`"}`); status != http.StatusNoContent {
		t.Fatalf("the logged code claimed nothing: %d", status)
	}
	if err := a.stop(); err != nil {
		t.Fatal(err)
	}

	withStore(t, dir, func(ctx context.Context, s *store.Store) error {
		return s.UpdateInstallation(ctx, func(i *model.Installation) { i.SetUp = true })
	})
	again := startApp(t, dir)
	if status, _ := send(t, "GET", again.health, "", ""); status != http.StatusOK {
		t.Fatalf("health answered %d", status)
	}
	if strings.Contains(again.log.String(), "code=") {
		t.Error("a code is logged once setup is done")
	}
}

func TestItAnswersForItsHealthMakesTheDaysCopyAndStopsCleanly(t *testing.T) {
	dir := t.TempDir()
	a := startApp(t, dir)
	if err := health(t.Context(), a.health); err != nil {
		t.Fatalf("budget health says %v", err)
	}
	copyOf := filepath.Join(dir, "backups", "budget-"+string(model.DateOf(time.Now()))+".db")
	for range 100 {
		if _, err := os.Stat(copyOf); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := os.Stat(copyOf); err != nil {
		t.Errorf("no copy of the day: %v", err)
	}
	if err := a.stop(); err != nil {
		t.Fatalf("it stopped with %v", err)
	}
	if err := health(t.Context(), a.health); err == nil {
		t.Error("budget health says a stopped app is well")
	}
}

func TestItRefusesToStartWithoutItsSettings(t *testing.T) {
	names := []string{"BUDGET_SITE", "BUDGET_ACCESS_TEAM", "BUDGET_AUDIENCE_SITE", "BUDGET_AUDIENCE_CONNECT", "BUDGET_AUDIENCE_MCP", "BUDGET_BANK_APPLICATION"}
	for _, name := range names {
		t.Setenv(name, "")
	}
	err := run(t.Context(), nil, slog.New(slog.DiscardHandler))
	if err == nil {
		t.Fatal("it started")
	}
	for _, name := range names {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("%s is not named", name)
		}
	}
}

func TestAdminGivesTheAdminANewAddressAndNoOneElse(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := setAdmin(t.Context(), dir, robin); err == nil {
		t.Error("it gave an address with no admin yet")
	}
	withStore(t, dir, func(ctx context.Context, s *store.Store) error {
		if _, err := s.Claim(ctx, alex); err != nil {
			return err
		}
		_, err := s.AddPerson(ctx, model.NewPerson{Name: "Sam", Email: "sam@example.com", LookBack: model.LookBackMonth})
		return err
	})
	for _, wrong := range []string{"robin", "Robin <robin@example.com>", "sam@example.com"} {
		if err := setAdmin(t.Context(), dir, wrong); err == nil {
			t.Errorf("%q was taken", wrong)
		}
	}
	if err := setAdmin(t.Context(), dir, robin); err != nil {
		t.Fatal(err)
	}
	withStore(t, dir, func(ctx context.Context, s *store.Store) error {
		p, err := s.PersonByEmail(ctx, robin)
		if err == nil && !p.Admin {
			t.Error("the new address is not the admin's")
		}
		return err
	})
}

// Without the rates the view never translates, and no page would show it.
func TestTheViewIsGivenTheRates(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "view.New(s, time.Now, view.WithFX(rates))") {
		t.Error("the view is built without the rates")
	}
}
