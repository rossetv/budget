package web

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
)

// fakePrices stands for the price service: it answers err to all but On, and keeps what it was asked.
type fakePrices struct {
	err   error
	mu    sync.Mutex
	calls []string
}

func (f *fakePrices) called(what string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, what)
	return f.err
}

func (f *fakePrices) Search(_ context.Context, ticker string) ([]model.Listing, error) {
	return []model.Listing{{Symbol: "EXBF.AMS", Name: "Example Bond Fund", Exchange: "Amsterdam", Currency: "EUR"}}, f.called("search " + ticker)
}

func (f *fakePrices) Price(_ context.Context, symbol string) (model.Quote, error) {
	return model.Quote{Price: 138_200_000, Currency: "EUR", Day: "2027-03-02"}, f.called("price " + symbol)
}

func (f *fakePrices) On(context.Context) bool { return true }

func (f *fakePrices) Status(context.Context) (model.KeyStatus, error) {
	return model.KeyStatus{State: model.KeyUntried}, f.called("status")
}

func (f *fakePrices) SetKey(_ context.Context, key string) (model.KeyStatus, error) {
	return model.KeyStatus{State: model.KeyUntried}, f.called("set " + key)
}

func (f *fakePrices) RemoveKey(context.Context) error { return f.called("remove") }

func priceSite(t *testing.T, p model.Prices) *site {
	t.Helper()
	s := household(t)
	var err error
	s.h, err = New(Parts{
		Store: s.store, Reader: s.reader, Prices: p, Access: access.New(team, audiences),
		Site: siteURL, Code: code, Log: slog.New(slog.NewTextHandler(s.logs, nil)),
	})
	must(t, err)
	return s
}

func TestAnyoneSearchesAndPricesATickerAndTheLogKeepsNeither(t *testing.T) {
	t.Parallel()
	p := &fakePrices{}
	s := priceSite(t, p)
	w := s.do(t, "GET", "/api/tickers?q=+exbd+", sam, "")
	var found []model.Listing
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &found) != nil || len(found) != 1 || found[0].Exchange != "Amsterdam" {
		t.Errorf("the search gave %d %q", w.Code, w.Body.String())
	}
	w = s.do(t, "GET", "/api/tickers/price?symbol=EXBF.AMS", sam, "")
	if want := `{"price":138200000,"currency":"EUR","day":"2027-03-02"}` + "\n"; w.Body.String() != want {
		t.Errorf("the price gave %d %q", w.Code, w.Body.String())
	}
	if want := []string{"search exbd", "price EXBF.AMS"}; !slices.Equal(p.calls, want) {
		t.Errorf("asked %q", p.calls)
	}
	if log := s.logs.String(); strings.Contains(strings.ToLower(log), "exbd") {
		t.Errorf("the log says what was searched for: %s", log)
	}
}

func TestAnEmptyOrEndlessTickerIsNotSentOn(t *testing.T) {
	t.Parallel()
	p := &fakePrices{}
	s := priceSite(t, p)
	long := strings.Repeat("x", 65)
	for path, field := range map[string]string{
		"/api/tickers": "q", "/api/tickers?q=++": "q", "/api/tickers?q=" + long: "q",
		"/api/tickers/price": "symbol", "/api/tickers/price?symbol=" + long: "symbol",
	} {
		w := s.do(t, "GET", path, sam, "")
		if want := `{"code":"bad-request","field":"` + field + `"}` + "\n"; w.Code != http.StatusBadRequest || w.Body.String() != want {
			t.Errorf("%s gave %d %q", path, w.Code, w.Body.String())
		}
	}
	if len(p.calls) > 0 {
		t.Errorf("asked %q", p.calls)
	}
}

func TestEachFailureOfThePriceSourceHasItsOwnCode(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		err    error
		status int
		code   model.ProblemCode
	}{
		{model.ErrNoPriceKey, http.StatusConflict, "no-price-key"},
		{model.ErrKeyRefused, http.StatusConflict, "key-refused"},
		{model.ErrNoLookups, http.StatusTooManyRequests, "no-lookups"},
		{model.ErrTooSoon, http.StatusTooManyRequests, "too-soon"},
		{model.ErrUnknownSymbol, http.StatusNotFound, "unknown-ticker"},
		{model.ErrPriceSource, http.StatusBadGateway, "price-source"},
	} {
		t.Run(string(c.code), func(t *testing.T) {
			t.Parallel()
			s := priceSite(t, &fakePrices{err: c.err})
			wantProblem(t, s.do(t, "GET", "/api/tickers?q=exbd", alex, ""), c.status, c.code)
			wantProblem(t, s.do(t, "GET", "/api/tickers/price?symbol=EXBF.AMS", alex, ""), c.status, c.code)
			wantProblem(t, s.do(t, "PUT", "/api/price-key", alex, `{"key":"EXAMPLEKEY"}`), c.status, c.code)
		})
	}
}

func TestAMemberIsNotToldThatTheKeyWasRefused(t *testing.T) {
	t.Parallel()
	s := priceSite(t, &fakePrices{err: model.ErrKeyRefused})
	for _, path := range []string{"/api/tickers?q=exbd", "/api/tickers/price?symbol=EXBF.AMS"} {
		wantProblem(t, s.do(t, "GET", path, sam, ""), http.StatusConflict, "no-price-key")
		wantProblem(t, s.do(t, "GET", path, alex, ""), http.StatusConflict, "key-refused")
	}
}

func TestTheAdminSetsSeesAndRemovesTheKey(t *testing.T) {
	t.Parallel()
	p := &fakePrices{}
	s := priceSite(t, p)
	const state = `{"state":"untried","looked_up":null}` + "\n"
	if w := s.do(t, "PUT", "/api/price-key", alex, `{"key":" EXAMPLEKEY\n"}`); w.Code != http.StatusOK || w.Body.String() != state {
		t.Errorf("setting gave %d %q", w.Code, w.Body.String())
	}
	if w := s.do(t, "GET", "/api/price-key", alex, ""); w.Code != http.StatusOK || w.Body.String() != state {
		t.Errorf("reading gave %d %q", w.Code, w.Body.String())
	}
	if w := s.do(t, "DELETE", "/api/price-key", alex, ""); w.Code != http.StatusNoContent {
		t.Errorf("removing gave %d %q", w.Code, w.Body.String())
	}
	if want := []string{"set EXAMPLEKEY", "status", "remove"}; !slices.Equal(p.calls, want) {
		t.Errorf("asked %q", p.calls)
	}
}

func TestSomethingThatCannotBeAKeyIsNeitherTriedNorRepeated(t *testing.T) {
	t.Parallel()
	p := &fakePrices{}
	s := priceSite(t, p)
	for _, body := range []string{
		`{}`, `{"key":"  "}`, `{"key":"two words"}`, `{"key":"abc&apikey=def"}`,
		`{"key":"` + strings.Repeat("Z", 129) + `"}`,
	} {
		w := s.do(t, "PUT", "/api/price-key", alex, body)
		if want := `{"code":"bad-request","field":"key"}` + "\n"; w.Code != http.StatusBadRequest || w.Body.String() != want {
			t.Errorf("%s gave %d %q", body, w.Code, w.Body.String())
		}
	}
	if len(p.calls) > 0 {
		t.Errorf("asked %q", p.calls)
	}
}
