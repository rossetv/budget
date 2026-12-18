package fx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

type fakeStore struct {
	model.Store
	mu     sync.Mutex
	days   map[model.Date]map[string]float64
	people []model.Person
	saved  []model.Date
	over   map[model.Date]bool
}

func newStore(people ...model.Person) *fakeStore {
	return &fakeStore{days: map[model.Date]map[string]float64{}, over: map[model.Date]bool{}, people: people}
}

func (f *fakeStore) People(context.Context) ([]model.Person, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.people, nil
}
func (f *fakeStore) Ledger(context.Context) (model.Ledger, error) {
	return model.Ledger{Accounts: []model.Account{{Counts: true, Currency: "KZT"}}}, nil
}
func (f *fakeStore) SaveRates(_ context.Context, r model.DayRates, overwrite bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved = append(f.saved, r.Day)
	f.over[r.Day] = overwrite
	if _, kept := f.days[r.Day]; kept && !overwrite {
		return nil
	}
	f.days[r.Day] = r.PerUnit
	return nil
}
func (f *fakeStore) RatesOn(_ context.Context, day model.Date) (model.DayRates, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for d := day; d > day.AddDays(-30); d = d.AddDays(-1) {
		if m := f.days[d]; len(m) > 0 {
			return model.DayRates{Day: d, PerUnit: m}, nil
		}
	}
	return model.DayRates{}, model.ErrNotFound
}
func (f *fakeStore) RateDays(_ context.Context, from, to model.Date) ([]model.Date, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []model.Date
	for d := range f.days {
		if d >= from && d <= to {
			out = append(out, d)
		}
	}
	return out, nil
}

const today = model.Date("2026-12-19")

func service(st model.Store, base string) *Service {
	return serviceLogging(st, base, slog.New(slog.DiscardHandler))
}

func serviceLogging(st model.Store, base string, log *slog.Logger) *Service {
	s := New(st, base, func() model.Date { return today }, log)
	s.pace, s.retryMin = 0, time.Millisecond
	return s
}

func item(code, tenge, quant string) string {
	return fmt.Sprintf("<item><title>%s</title><description>%s</description><quant>%s</quant></item>", code, tenge, quant)
}

// offered is the three currencies the app offers, at rates that are easy to check.
var offered = item("EUR", "600", "1") + item("USD", "500", "1") + item("GBP", "700", "1")

func write(w http.ResponseWriter, s string) { _, _ = io.WriteString(w, s) }

func feedOf(inner string) string { return "<rates><date>x</date>" + inner + "</rates>" }

func serve(t *testing.T, h http.HandlerFunc) string {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestTheSourceIsAskedOnlyForTheDate(t *testing.T) {
	var got *http.Request
	base := serve(t, func(w http.ResponseWriter, r *http.Request) {
		got = r
		write(w, feedOf(item("EUR", "600", "1")+item("USD", "500.5", "1")+item("GBP", "700", "1")))
	})
	rates, err := newSource(base).day(context.Background(), "2026-03-07")
	if err != nil || rates["USD"] != 500.5 {
		t.Fatalf("got %v %v", rates, err)
	}
	if got.URL.Path != "/rss/get_rates.cfm" || got.URL.RawQuery != "fdate=07.03.2026" || got.Header.Get("Cookie") != "" || got.Header.Get("Authorization") != "" {
		t.Fatalf("request: %v", got.URL)
	}
}

func TestRatesAreTengePerUnitAndBadOnesAreRefused(t *testing.T) {
	base := serve(t, func(w http.ResponseWriter, r *http.Request) {
		write(w, feedOf(offered+item("JPY", "340", "100")+item("CNY", "0", "1")+item("AUD", "-5", "1")+
			item("CAD", "abc", "1")+item("CHF", "70", "0")+item("KZT", "1", "1")))
	})
	rates, err := newSource(base).day(context.Background(), "2026-03-07")
	if err != nil || len(rates) != 4 || rates["JPY"] != 3.4 {
		t.Fatalf("got %v %v", rates, err)
	}
}

func TestADayMissingAnOfferedCurrencyIsAnErrorSoItIsAskedAgain(t *testing.T) {
	for _, bad := range []string{item("EUR", "-", "1"), item("EUR", "0", "1"), ""} {
		base := serve(t, func(w http.ResponseWriter, r *http.Request) {
			write(w, feedOf(bad+item("USD", "500", "1")+item("GBP", "700", "1")))
		})
		if _, err := newSource(base).day(context.Background(), "2026-03-07"); err == nil {
			t.Fatalf("a day without EUR was taken (%q)", bad)
		}
	}
}

func TestADayWithOnlyBadRatesIsAnErrorSoItIsAskedAgain(t *testing.T) {
	base := serve(t, func(w http.ResponseWriter, r *http.Request) { write(w, feedOf(item("USD", "0", "1"))) })
	if _, err := newSource(base).day(context.Background(), "2026-03-07"); err == nil {
		t.Fatal("a zero rate was taken")
	}
}

func TestADayWithoutDataIsAnswerWithNoRates(t *testing.T) {
	base := serve(t, func(w http.ResponseWriter, r *http.Request) { write(w, feedOf("<info>no data</info>")) })
	rates, err := newSource(base).day(context.Background(), "2026-03-07")
	if err != nil || len(rates) != 0 {
		t.Fatalf("got %v %v", rates, err)
	}
}

func TestARedirectAnAnErrorAndATooLargeAnswerAreRefused(t *testing.T) {
	var followed bool
	other := serve(t, func(w http.ResponseWriter, r *http.Request) { followed = true })
	redir := serve(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other, http.StatusFound) })
	if _, err := newSource(redir).day(context.Background(), "2026-03-07"); err == nil || followed {
		t.Fatalf("redirect: err %v followed %v", err, followed)
	}
	big := serve(t, func(w http.ResponseWriter, r *http.Request) {
		write(w, feedOf(item("USD", "5", "1")+"<!--"+strings.Repeat("x", maxBody)+"-->"))
	})
	if _, err := newSource(big).day(context.Background(), "2026-03-07"); err == nil {
		t.Fatal("a huge answer was taken")
	}
}

func TestEUROToUSDGoesThroughTheTengeFromTheDayKept(t *testing.T) {
	st := newStore()
	st.days["2026-12-15"] = map[string]float64{"EUR": 600, "USD": 500}
	s := service(st, "")
	r, err := s.Rate(context.Background(), "EUR", "USD", "2026-12-19")
	if err != nil || r.Value != 1.2 || r.Day != "2026-12-15" {
		t.Fatalf("got %v %v", r, err)
	}
	if r, _ = s.Rate(context.Background(), "KZT", "USD", "2026-12-19"); r.Value != 1.0/500 {
		t.Fatalf("KZT: %v", r)
	}
	if _, err := s.Rate(context.Background(), "EUR", "GBP", "2026-12-19"); !errors.Is(err, model.ErrNoRate) {
		t.Fatalf("a currency the day lacks: %v", err)
	}
	if _, err := s.Rate(context.Background(), "EUR", "USD", "2026-11-01"); !errors.Is(err, model.ErrNoRate) {
		t.Fatalf("no day before: %v", err)
	}
}

func TestASweepAsksForEveryDayNewestFirstAndKeepsKnownPastDays(t *testing.T) {
	var asked []string
	base := serve(t, func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Query().Get("fdate"))
		write(w, feedOf(offered))
	})
	st := newStore(model.Person{Currency: "USD"})
	st.days["2026-12-18"] = map[string]float64{"USD": 1}
	s := service(st, base)
	if !s.sweep(context.Background()) {
		t.Fatal("sweep failed")
	}
	if len(asked) != rangeDays-1 || asked[0] != "19.12.2026" || asked[1] != "17.12.2026" {
		t.Fatalf("asked %d, first %v", len(asked), asked[:2])
	}
	if st.days["2026-12-18"]["USD"] != 1 {
		t.Fatal("a kept past day was replaced")
	}
	if !st.over[today] || st.over["2026-12-17"] {
		t.Fatalf("overwrite: %v", st.over[today])
	}
}

func TestAFailedDayIsAskedAgainAndNeverBlocksTheOthers(t *testing.T) {
	var mu sync.Mutex
	failing := true
	base := serve(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if failing && r.URL.Query().Get("fdate") == "10.12.2026" {
			http.Error(w, "no", http.StatusBadGateway)
			return
		}
		write(w, feedOf(offered))
	})
	st := newStore(model.Person{Currency: "USD"})
	var logged strings.Builder
	s := serviceLogging(st, base, slog.New(slog.NewTextHandler(&logged, nil)))
	if s.sweep(context.Background()) {
		t.Fatal("a sweep with a failed day was reported as done")
	}
	if _, ok := st.days["2026-12-10"]; ok || len(st.days) != rangeDays-1 {
		t.Fatalf("kept %d", len(st.days))
	}
	if !strings.Contains(logged.String(), "days=1") || !strings.Contains(logged.String(), "502") {
		t.Fatalf("log: %q", logged.String())
	}
	mu.Lock()
	failing = false
	mu.Unlock()
	if !s.sweep(context.Background()) || len(st.days) != rangeDays {
		t.Fatal("the failed day was not made good")
	}
}

func TestTodayIsAskedAgainAfterTheRetryWaitWhenItAloneFails(t *testing.T) {
	var asked atomic.Int32
	base := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if asked.Add(1) == 1 {
			http.Error(w, "no", http.StatusGatewayTimeout)
			return
		}
		write(w, feedOf(offered))
	})
	st := newStore(model.Person{Currency: "USD"})
	for i := 1; i < rangeDays; i++ {
		st.days[today.AddDays(-i)] = map[string]float64{"USD": 1}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { service(st, base).Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if r, err := st.RatesOn(ctx, today); err == nil && r.Day == today {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("today has no rates after %d requests", asked.Load())
		}
		time.Sleep(time.Millisecond)
	}
}

func TestASweepStopsAfterThreeFailuresInARowAndSaysSo(t *testing.T) {
	var asked atomic.Int32
	base := serve(t, func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		http.Error(w, "no", http.StatusServiceUnavailable)
	})
	var logged strings.Builder
	s := serviceLogging(newStore(model.Person{Currency: "USD"}), base, slog.New(slog.NewTextHandler(&logged, nil)))
	if s.sweep(context.Background()) {
		t.Fatal("a sweep that gave up was reported as done")
	}
	if asked.Load() != giveUp {
		t.Fatalf("asked %d days", asked.Load())
	}
	if !strings.Contains(logged.String(), "days=3") || !strings.Contains(logged.String(), "503") {
		t.Fatalf("log: %q", logged.String())
	}
}

func TestARecentDayWithoutRatesIsNotKeptAndAnOlderOneIs(t *testing.T) {
	base := serve(t, func(w http.ResponseWriter, r *http.Request) { write(w, feedOf("<info>no data</info>")) })
	st := newStore(model.Person{Currency: "USD"})
	if !service(st, base).sweep(context.Background()) {
		t.Fatal("sweep failed")
	}
	if _, ok := st.days["2026-12-13"]; ok {
		t.Fatal("a day of the last 7 without rates was kept")
	}
	if _, ok := st.days["2026-12-12"]; !ok || len(st.days) != rangeDays-recent {
		t.Fatalf("kept %d", len(st.days))
	}
}

func TestNothingIsAskedWhileNobodyChoseAnotherCurrencyAndAChoiceWakesIt(t *testing.T) {
	var mu sync.Mutex
	n := 0
	base := serve(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n++
		mu.Unlock()
		write(w, feedOf(offered))
	})
	st := newStore(model.Person{ID: 1, Currency: "KZT"}) // the account's own
	s := service(st, base)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	if n != 0 {
		t.Fatalf("asked %d times", n)
	}
	mu.Unlock()

	st.mu.Lock()
	st.people = []model.Person{{ID: 1, Currency: "USD"}}
	st.mu.Unlock()
	s.Wake()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st.mu.Lock()
		got := len(st.days)
		st.mu.Unlock()
		if got == rangeDays {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d days after the wake", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
}

func TestAGapInOneCurrencyIsFilledFromTheLatestDayThatHasIt(t *testing.T) {
	st := newStore()
	st.days["2026-12-16"] = map[string]float64{"EUR": 600, "USD": 500}
	st.days["2026-12-18"] = map[string]float64{"USD": 510}
	s := service(st, "")
	r, err := s.Rate(context.Background(), "EUR", "USD", "2026-12-19")
	if err != nil || r.Value != 600.0/510 || r.Day != "2026-12-16" {
		t.Fatalf("got %v %v", r, err)
	}
	if _, err := s.Rate(context.Background(), "GBP", "USD", "2026-12-19"); !errors.Is(err, model.ErrNoRate) {
		t.Fatalf("a currency never kept: %v", err)
	}
}

func TestARateThatIsNotFiniteIsRefused(t *testing.T) {
	st := newStore()
	st.days["2026-12-18"] = map[string]float64{"EUR": 1e308, "USD": 1e-308}
	if _, err := service(st, "").Rate(context.Background(), "EUR", "USD", "2026-12-19"); !errors.Is(err, model.ErrNoRate) {
		t.Fatalf("got %v", err)
	}
}
