package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/config"
	"github.com/rossetv/budget/internal/devaccess"
	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/fx"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/prices"
	"github.com/rossetv/budget/internal/rules"
	"github.com/rossetv/budget/internal/store"
	"github.com/rossetv/budget/internal/weather"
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
func startApp(t *testing.T, dir string) *app { return startWith(t, dir, "", nil, nil) }

// startWith is startApp with the receipt links' own doors, each nil for none, and the address they point to.
func startWith(t *testing.T, dir, upload string, public, apps net.Listener) *app {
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
		BankApplication: "00000000-0000-4000-8000-000000000001", BankKey: bankKey(), UploadURL: upload,
	}
	ctx, cancel := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	go func() {
		ended <- serve(ctx, c, dir, site, well, public, apps, slog.New(slog.NewTextHandler(a.log, nil)))
	}()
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
	copyOf := filepath.Join(dir, "backups", "budget-"+string(model.DateOf(time.Now().UTC()))+".db")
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

// apart sends the sign-in's keys to the pretend sign-in and every other address, the local rate source
// included, to the network.
type apart struct {
	signIn *devaccess.Access
	local  string // the only other host that is called
	other  http.RoundTripper
}

func (a apart) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == team {
		return a.signIn.RoundTrip(r)
	}
	if r.URL.Host != a.local {
		return nil, fmt.Errorf("a call to %s, which no test may make", r.URL.Host)
	}
	return a.other.RoundTrip(r)
}

func TestAPersonWhoChoosesAnotherCurrencyGetsTheirPageTranslatedAtTheSourcesRates(t *testing.T) {
	if ratesBase != "https://nationalbank.kz" {
		t.Fatalf("the rates are asked of %s", ratesBase)
	}
	sign := signIn(t)
	asked := make(chan struct{}, 1)
	source := devbank.Rates()
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case asked <- struct{}{}:
		default:
		}
		source.ServeHTTP(w, r)
	}))
	t.Cleanup(local.Close)
	http.DefaultTransport = apart{signIn: sign, local: strings.TrimPrefix(local.URL, "http://"), other: &http.Transport{}}
	ratesBase = local.URL
	t.Cleanup(func() { ratesBase = fx.DefaultBase })

	dir := t.TempDir()
	var admin model.Person
	withStore(t, dir, func(ctx context.Context, s *store.Store) error {
		var err error
		if admin, err = s.Claim(ctx, alex); err != nil {
			return err
		}
		main := model.Account{Hash: "main", UID: "uid-main", Holder: "Alex Example", Name: "Main", Kind: model.AccountCurrent,
			IBAN: "IE29AIBK93115212345678", Currency: "EUR", State: model.AccountOpen}
		id, err := s.SaveApproval(ctx, 0, model.BankID{Country: "IE", Name: "Example Bank"},
			model.Session{ID: "approval", ValidUntil: time.Now().AddDate(0, 3, 0), Accounts: []model.Account{main}})
		if err != nil {
			return err
		}
		if err := s.Count(ctx, model.CountChoice{Accounts: []string{"main"}}, func(model.Ledger) model.Kept { return model.Kept{} }); err != nil {
			return err
		}
		l, err := s.Ledger(ctx)
		if err != nil {
			return err
		}
		if err := noKeys(s.SaveRead(ctx, model.Read{Connection: id, At: time.Now(), Accounts: []model.AccountRead{{
			Account: "main", Ticks: l.Accounts[0].Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 5000},
			Entries: []model.Entry{},
		}}})); err != nil {
			return err
		}
		zone := "Europe/Dublin"
		if err := s.ChangePerson(ctx, admin.ID, model.PersonChange{TimeZone: &zone}); err != nil {
			return err
		}
		return s.UpdateInstallation(ctx, func(i *model.Installation) {
			i.SetUp, i.TrackingAsked = true, true
		})
	})
	a := startApp(t, dir)
	proof, err := sign.Proof(alex, access.Site)
	if err != nil {
		t.Fatal(err)
	}
	currency := func() string {
		_, body := send(t, "GET", a.site+"/api/period?ago=0", proof, "")
		var page model.PeriodPage
		if err := json.Unmarshal([]byte(body), &page); err != nil {
			t.Fatalf("the page is %q", body)
		}
		return page.Currency.Code
	}
	if got := currency(); got != "EUR" {
		t.Fatalf("before the choice the page is in %s", got)
	}
	if status, body := send(t, "PATCH", fmt.Sprintf("%s/api/people/%d", a.site, admin.ID), proof, `{"currency":"KZT"}`); status != http.StatusNoContent {
		t.Fatalf("the choice answered %d %q", status, body)
	}
	for range 500 {
		if currency() == "KZT" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case <-asked:
		t.Error("the source was asked and the page is still not translated")
	default:
		t.Error("the source was never asked")
	}
}

func TestThePriceKeyIsNeverInAnAnswerTheLogOrACopyOfTheData(t *testing.T) {
	const key = "EXAMPLEKEY" // the start of every key here, so one search finds any of them
	sign := signIn(t)
	// The source quotes the key it was given wherever it can, and hangs up when asked to, so that the
	// failed call's own error holds the address with the key in it.
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		given := r.URL.Query().Get("apikey")
		switch term := r.URL.Query().Get("keywords"); {
		case term == "zzgone" || given == key+"LOST":
			panic(http.ErrAbortHandler)
		case term != "" || given == key+"WRONG":
			_, _ = fmt.Fprintf(w, `{"Error Message":"the parameter apikey %s is invalid"}`, given)
		default:
			_, _ = fmt.Fprintf(w, `{"Time Series (Daily)":{"2020-01-02":{"4. close":"1.0000"}},"Meta Data":{"key":"%s"}}`, given)
		}
	}))
	t.Cleanup(source.Close)
	pricesBase = source.URL
	t.Cleanup(func() { pricesBase = prices.DefaultBase })

	dir := t.TempDir()
	withStore(t, dir, func(ctx context.Context, s *store.Store) error {
		_, err := s.Claim(ctx, alex)
		return err
	})
	a := startApp(t, dir)
	proof, err := sign.Proof(alex, access.Site)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path, body string
		status             int
		says               string
	}{
		{"PUT", "/api/price-key", `{"key":"` + key + `GOOD"}`, http.StatusOK, `"state":"working"`},
		{"GET", "/api/tickers?q=zzwanted", "", http.StatusConflict, "key-refused"},
		{"GET", "/api/tickers?q=zzgone", "", http.StatusBadGateway, "price-source"},
		{"PUT", "/api/price-key", `{"key":"` + key + `WRONG"}`, http.StatusConflict, "key-refused"},
		{"PUT", "/api/price-key", `{"key":"` + key + `LOST"}`, http.StatusOK, `"state":"untried"`},
		{"GET", "/api/price-key", "", http.StatusOK, `"state":"untried"`},
	} {
		status, body := send(t, c.method, a.site+c.path, proof, c.body)
		if status != c.status || !strings.Contains(body, c.says) {
			t.Errorf("%s %s %s answered %d %q", c.method, c.path, c.body, status, body)
		}
		if strings.Contains(body, key) {
			t.Errorf("%s %s answered with the key: %q", c.method, c.path, body)
		}
	}
	if err := a.stop(); err != nil {
		t.Fatal(err)
	}
	if log := a.log.String(); strings.Contains(log, key) || strings.Contains(log, "zz") {
		t.Errorf("the log holds the key or what was searched for: %s", log)
	}
	withStore(t, dir, func(ctx context.Context, s *store.Store) error { return s.Backup(ctx, "2027-01-01") })
	var holding []string
	if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if bytes.Contains(content, []byte(key)) {
			holding = append(holding, d.Name())
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// The key's own file, which also shows that the search finds it.
	if !slices.Equal(holding, []string{"price-key.json"}) {
		t.Errorf("the key is in %q", holding)
	}
}

// noKeys drops the new entries SaveRead names, for a test that needs only its error.
func noKeys(_ []model.EntryKey, err error) error { return err }

// savingHousehold has bought something every week since the start of 2020 at the latest, and has a goal that
// was to save 1 of each week's 200 from then on.
func savingHousehold(ctx context.Context, s *store.Store) error {
	if _, err := s.Claim(ctx, alex); err != nil {
		return err
	}
	main := model.Account{Hash: "main", UID: "uid-main", Holder: "Alex Example", Name: "Main", Kind: model.AccountCurrent,
		IBAN: "IE29AIBK93115212345678", Currency: "EUR", State: model.AccountOpen}
	id, err := s.SaveApproval(ctx, 0, model.BankID{Country: "IE", Name: "Example Bank"},
		model.Session{ID: "approval", ValidUntil: time.Now().AddDate(0, 3, 0), Accounts: []model.Account{main}})
	if err != nil {
		return err
	}
	if err := s.Count(ctx, model.CountChoice{Accounts: []string{"main"}}, func(model.Ledger) model.Kept { return model.Kept{} }); err != nil {
		return err
	}
	l, err := s.Ledger(ctx)
	if err != nil {
		return err
	}
	if err := noKeys(s.SaveRead(ctx, model.Read{Connection: id, At: time.Now(), Accounts: []model.AccountRead{{
		Account: "main", Ticks: l.Accounts[0].Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 500000},
		Entries: []model.Entry{{Account: "main", Reference: "first", Status: model.StatusBooked, Amount: 100, Currency: "EUR",
			Kind: model.EntryCard, BookingDate: "2020-01-06", Creditor: model.Party{Name: "Corner Grocer"}}},
	}}})); err != nil {
		return err
	}
	if err := s.ChangeBudgets(ctx, func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Amount: 20000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}}}, nil
	}); err != nil {
		return err
	}
	_, err = s.ChangeGoals(ctx, func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) {
		return model.GoalWrites{
			Add:   &model.Goal{GoalDetails: model.GoalDetails{Name: "Canoe", Price: 10000000}, Currency: "EUR", Added: time.Now()},
			Rates: []model.GoalRate{{From: "2020-01-06", Amount: 100, Every: model.Weekly}},
		}, nil
	})
	return err
}

func TestTheWeeksGoalsSavedWhileTheAppWasOffAreRecordedAtStartAndOnlyOnce(t *testing.T) {
	signIn(t)
	dir := t.TempDir()
	withStore(t, dir, savingHousehold)
	recorded := func() (g model.GoalLedger) {
		withStore(t, dir, func(ctx context.Context, s *store.Store) error {
			var err error
			_, g, err = s.ReadGoals(ctx)
			return err
		})
		return g
	}
	if g := recorded(); len(g.Settled) != 0 {
		t.Fatalf("%d weeks recorded before the app ran", len(g.Settled))
	}
	run := func() {
		a := startApp(t, dir)
		if err := a.stop(); err != nil {
			t.Fatal(err)
		}
	}
	run()
	first := recorded()
	// The first week of 2020 to the current one.
	if len(first.Settled) < 300 || len(first.Moves) != len(first.Settled) || first.Settled[0].First != "2020-01-06" {
		t.Fatalf("%d weeks and %d moves recorded", len(first.Settled), len(first.Moves))
	}
	run()
	if again := recorded(); len(again.Settled) != len(first.Settled) || len(again.Moves) != len(first.Moves) {
		t.Errorf("a second start leaves %d weeks and %d moves", len(again.Settled), len(again.Moves))
	}
}

func TestSavingIsRecordedWhileTheAppRunsWithNobodyLooking(t *testing.T) {
	t.Parallel()
	s, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if err := savingHousehold(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	// Only now, so that nothing is recorded yet: what was due is left for the loop.
	s.SettleGoalsWith(func(now time.Time, l model.Ledger, g model.GoalLedger) model.GoalWrites {
		return rules.NewWithGoals(l, now, nil, g).Due()
	})
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		keepGoalsPinned(ctx, s, time.Millisecond, slog.New(slog.DiscardHandler))
	}()
	defer func() { cancel(); <-ended }()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		_, g, err := s.ReadGoals(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(g.Settled) > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no period was recorded")
		}
	}
}

// It sits beside the app so that a kept pass is dropped whenever what the app is built from changes.
func TestTheAppHoldsNothingOfTheDevelopmentProgram(t *testing.T) {
	t.Parallel()
	const module = "github.com/rossetv/budget/"
	list, err := exec.CommandContext(t.Context(), "go", "list", "-deps", module+"cmd/budget").Output()
	if err != nil {
		t.Fatal(err)
	}
	packages := strings.Fields(string(list))
	if packages[len(packages)-1] != module+"cmd/budget" {
		t.Fatalf("the list ends with %s", packages[len(packages)-1])
	}
	for _, p := range packages {
		if strings.HasPrefix(p, module+"cmd/dev") || strings.HasPrefix(p, module+"internal/dev") {
			t.Errorf("the app depends on %s", p)
		}
	}
}

func TestTheWeatherIsAskedOfTheServiceAndThePlaceIsNotLogged(t *testing.T) {
	if weatherBase != "https://api.open-meteo.com" {
		t.Fatalf("the weather is asked of %s", weatherBase)
	}
	sign := signIn(t)
	var asked atomic.Value
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Store(r.URL.Query().Get("latitude") + " " + r.URL.Query().Get("longitude"))
		if r.URL.Query().Get("longitude") != "-31.4" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, `{"current":{"weather_code":95},"hourly":{"weather_code":[95],"rain":[1],"showers":[0],"snowfall":[0],"snow_depth":[0],"wind_speed_10m":[4]}}`)
	}))
	t.Cleanup(source.Close)
	weatherBase = source.URL
	t.Cleanup(func() { weatherBase = weather.DefaultBase })

	dir := t.TempDir()
	withStore(t, dir, func(ctx context.Context, s *store.Store) error {
		_, err := s.Claim(ctx, alex)
		return err
	})
	a := startApp(t, dir)
	proof, err := sign.Proof(alex, access.Site)
	if err != nil {
		t.Fatal(err)
	}
	status, body := send(t, "POST", a.site+"/api/weather", proof, `{"latitude":50.7,"longitude":-31.4}`)
	if status != http.StatusOK || !strings.Contains(body, `"weather_code":95`) || asked.Load() != "50.7 -31.4" {
		t.Errorf("got %d %s, the source was asked %v", status, body, asked.Load())
	}
	if status, body = send(t, "POST", a.site+"/api/weather", proof, `{"latitude":50.7,"longitude":-33.4}`); status != http.StatusBadGateway {
		t.Errorf("a failing source gave %d %s", status, body)
	}
	if err := a.stop(); err != nil {
		t.Fatal(err)
	}
	lines := a.log.String()
	if !strings.Contains(lines, "the weather could not be asked") {
		t.Error("the failure was not logged")
	}
	for _, part := range []string{"50.7", "31.4", "33.4"} {
		if strings.Contains(lines, part) {
			t.Errorf("the log holds %q", part)
		}
	}
}
