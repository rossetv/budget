package prices

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const testKey = "example"

var noon = time.Date(2027, 2, 10, 12, 0, 0, 0, time.UTC)

const daily = `{"Meta Data":{"2. Symbol":"EXBF.AMS"},"Time Series (Daily)":{
	"2027-02-10":{"4. close":"139.5000"},
	"2027-02-08":{"4. close":"137.0000"},
	"2027-02-09":{"4. close":"138.2000"}}}`

func serve(t *testing.T, h http.HandlerFunc) *Source {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewSource(srv.URL)
}

func answering(t *testing.T, body string) *Source {
	t.Helper()
	return serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) })
}

func TestASearchGivesTheSourcesListings(t *testing.T) {
	t.Parallel()
	s := serve(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/query" || q.Get("function") != "SYMBOL_SEARCH" || q.Get("keywords") != "EX WD&" || q.Get("apikey") != testKey {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"bestMatches":[
			{"1. symbol":"EXBF.AMS","2. name":"Example Bond Fund","4. region":"Amsterdam","8. currency":"EUR"},
			{"1. symbol":"EXBD.LON","2. name":"Example Bond Fund","4. region":"United Kingdom","8. currency":"GBX"},
			{"1. symbol":"","2. name":"Nameless","4. region":"Amsterdam","8. currency":"EUR"}]}`)
	})
	got, err := s.Search(context.Background(), testKey, "EX WD&")
	want := []model.Listing{
		{Symbol: "EXBF.AMS", Name: "Example Bond Fund", Exchange: "Amsterdam", Currency: "EUR"},
		{Symbol: "EXBD.LON", Name: "Example Bond Fund", Exchange: "United Kingdom", Currency: "GBX"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestASearchThatFindsNothingIsNotAnError(t *testing.T) {
	t.Parallel()
	got, err := answering(t, `{"bestMatches":[]}`).Search(context.Background(), testKey, "none")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestTheCloseUsedIsTheLastBeforeTheDayOfTheRound(t *testing.T) {
	t.Parallel()
	s := serve(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("function") != "TIME_SERIES_DAILY" || q.Get("symbol") != "EXBF.AMS" || q.Get("outputsize") != "compact" || q.Get("apikey") != testKey {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, daily)
	})
	zone := time.FixedZone("east", 3*3600)
	for _, c := range []struct {
		name string
		now  time.Time
		want Close
	}{
		{"during the round of the 10th", noon, Close{"2027-02-09", 138_200_000}},
		{"late that evening", time.Date(2027, 2, 10, 22, 30, 0, 0, time.UTC), Close{"2027-02-09", 138_200_000}},
		{"just before the next round", time.Date(2027, 2, 11, 5, 59, 59, 0, time.UTC), Close{"2027-02-09", 138_200_000}},
		{"in the next round", time.Date(2027, 2, 11, 6, 0, 0, 0, time.UTC), Close{"2027-02-10", 139_500_000}},
		// 07:00 on the 11th in this zone is 04:00 UTC.
		{"by UTC, not local time", time.Date(2027, 2, 11, 7, 0, 0, 0, zone), Close{"2027-02-09", 138_200_000}},
	} {
		got, err := s.Daily(context.Background(), testKey, "EXBF.AMS", "EUR", c.now)
		if err != nil || got != c.want {
			t.Errorf("%s: got %+v, %v", c.name, got, err)
		}
	}
}

func TestACloseInPenceIsGivenInPounds(t *testing.T) {
	t.Parallel()
	s := answering(t, `{"Time Series (Daily)":{"2027-02-09":{"4. close":"13820.5000"}}}`)
	got, err := s.Daily(context.Background(), testKey, "EXBD.LON", "GBX", noon)
	if err != nil || got.Price != 138_205_000 || Currency("GBX") != "GBP" || Currency("EUR") != "EUR" {
		t.Fatalf("got %+v, %v, %q", got, err, Currency("GBX"))
	}
}

func TestACloseIsReadExactlyToAMillionth(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int64{
		"0.000001": 1, "1.0000005": 1_000_001, "7": 7_000_000, "9007199254.740993": 9_007_199_254_740_993,
		"0.0000": 0, "-1.0": 0, "1e3": 0, "": 0, ".5": 0, "1.": 0, "10000000000000": 0,
	} {
		s := answering(t, `{"Time Series (Daily)":{"2027-02-09":{"4. close":"`+text+`"}}}`)
		got, err := s.Daily(context.Background(), testKey, "EXBF.AMS", "EUR", noon)
		if got.Price != want || (want == 0) != errors.Is(err, model.ErrPriceSource) {
			t.Errorf("%q: got %d, %v", text, got.Price, err)
		}
	}
}

type seriesFunc func(*Source, context.Context, string, string, string, time.Time) ([]Close, error)

var everySeries = []struct {
	function, field string
	get             seriesFunc
}{
	{"TIME_SERIES_DAILY", "Time Series (Daily)", (*Source).DailySeries},
	{"TIME_SERIES_WEEKLY", "Weekly Time Series", (*Source).Weekly},
	{"TIME_SERIES_MONTHLY", "Monthly Time Series", (*Source).Monthly},
}

func TestEverySeriesIsTheFinishedDaysWithAPriceOldestFirst(t *testing.T) {
	t.Parallel()
	for _, c := range everySeries {
		s := serve(t, func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			// Only the daily call takes a size, and the full one is refused to a free key.
			size := ""
			if c.function == "TIME_SERIES_DAILY" {
				size = "compact"
			}
			if q.Get("function") != c.function || q.Get("symbol") != "EXWE.DEX" || q.Get("outputsize") != size || q.Get("apikey") != testKey {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = io.WriteString(w, `{"Meta Data":{"2. Symbol":"EXWE.DEX"},"`+c.field+`":{
				"2027-02-10":{"4. close":"9900.0"},
				"2027-02-09":{"1. open":"1.0","4. close":"10300.0000","5. volume":"7"},
				"2027-01-29":{"4. close":"0.0000"},
				"2027-01-22":{"4. close":"n/a"},
				"2027-01-15":{},
				"not a day":{"4. close":"1.0"},
				"2026-12-31":{"4. close":"10100.5000"}}}`)
		})
		got, err := c.get(s, context.Background(), testKey, "EXWE.DEX", "GBX", noon)
		want := []Close{{"2026-12-31", 101_005_000}, {"2027-02-09", 103_000_000}}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %+v, %v", c.function, got, err)
		}
	}
}

func TestASeriesWithNothingToKeepOrARefusalIsAnError(t *testing.T) {
	t.Parallel()
	for _, c := range everySeries {
		for body, want := range map[string]error{
			`{"` + c.field + `":{"2027-02-10":{"4. close":"1.0"},"2027-02-09":{"4. close":"0"}}}`: model.ErrPriceSource,
			`{"Meta Data":{}}`: model.ErrPriceSource,
			`{"Information":"standard API rate limit is 25 requests per day ` + testKey + `"}`: model.ErrNoLookups,
			`{"Information":"` + burst + `"}`:                                                  model.ErrTooSoon,
		} {
			got, err := c.get(answering(t, body), context.Background(), testKey, "EXWE.DEX", "EUR", noon)
			if got != nil || !errors.Is(err, want) || strings.Contains(err.Error(), testKey) {
				t.Errorf("%s %s: got %+v, %v", c.function, body, got, err)
			}
		}
	}
}

func TestALastDayWithNoPriceGivesNoCloseRatherThanAnOlderOne(t *testing.T) {
	t.Parallel()
	s := answering(t, `{"Time Series (Daily)":{"2027-02-09":{"4. close":"0"},"2027-02-08":{"4. close":"137.0"}}}`)
	got, err := s.Daily(context.Background(), testKey, "EXWE.DEX", "EUR", noon)
	if !errors.Is(err, model.ErrPriceSource) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestEachFailureIsToldApartAndNeverHoldsTheKey(t *testing.T) {
	t.Parallel()
	// Every body quotes the key, as the source's own refusals may.
	for _, c := range []struct {
		name string
		body string
		want error
	}{
		{"refused key", `{"Error Message":"the parameter apikey is invalid or missing: example"}`, model.ErrKeyRefused},
		{"demo key", `{"Information":"The **demo** API key is for demo purposes only. example"}`, model.ErrKeyRefused},
		{"daily limit", `{"Information":"We have detected your API key as example and our standard API rate limit is 25 requests per day."}`, model.ErrNoLookups},
		{"note", `{"Note":"Our standard API call frequency is 5 calls per minute. example"}`, model.ErrTooSoon},
		{"burst", `{"Information":"` + burst + ` example"}`, model.ErrTooSoon},
		{"premium", `{"Information":"This is a premium endpoint. example"}`, model.ErrPriceSource},
		{"unknown symbol", `{"Error Message":"Invalid API call. Please retry. example"}`, model.ErrUnknownSymbol},
		{"empty series", `{"Meta Data":{"x":"example"},"Time Series (Daily)":{}}`, model.ErrPriceSource},
		{"only today", `{"Time Series (Daily)":{"2027-02-10":{"4. close":"1.0"}}}`, model.ErrPriceSource},
		{"other shape", `{"example":true}`, model.ErrPriceSource},
		{"not JSON", `<html>example`, model.ErrPriceSource},
		{"over 1 MiB", daily + strings.Repeat(" ", 1<<20), model.ErrPriceSource},
	} {
		s := answering(t, c.body)
		_, err := s.Daily(context.Background(), testKey, "EXBF.AMS", "EUR", noon)
		if !errors.Is(err, c.want) || strings.Contains(err.Error(), testKey) {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
}

// The source's own words for two calls that came too close. It names premium plans and the daily limit too.
const burst = "Please consider spreading out your free API requests more sparingly (1 request per second). " +
	"You may subscribe to any of the premium plans to lift the free key rate limit (25 requests per day), " +
	"raise the per-second burst limit, and unlock all premium endpoints."

func TestASearchFailsTheSameWays(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]error{
		`{"Error Message":"the parameter apikey is invalid or missing"}`:   model.ErrKeyRefused,
		`{"Information":"standard API rate limit is 25 requests per day"}`: model.ErrNoLookups,
		`{"Error Message":"Invalid API call."}`:                            model.ErrPriceSource,
		`{}`:                                                               model.ErrPriceSource,
	} {
		if _, err := answering(t, body).Search(context.Background(), testKey, "EXBD"); !errors.Is(err, want) {
			t.Errorf("%s: got %v", body, err)
		}
	}
}

func TestAFailureToReachTheSourceNeverHoldsTheKeyOrTheAddress(t *testing.T) {
	t.Parallel()
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	elsewhere := answering(t, daily)
	for name, c := range map[string]struct {
		s    *Source
		ctx  context.Context
		want error
	}{
		"nothing listening": {NewSource(closed.URL), context.Background(), model.ErrPriceSource},
		"bad address":       {NewSource("http://%zz"), context.Background(), model.ErrPriceSource},
		"given up":          {elsewhere, cancelled, model.ErrPriceSource},
		"redirect": {serve(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, elsewhere.base+"/query?"+r.URL.RawQuery, http.StatusFound)
		}), context.Background(), model.ErrPriceSource},
		"too many requests": {serve(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}), context.Background(), model.ErrNoLookups},
		"server error": {serve(t, func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, daily, http.StatusInternalServerError)
		}), context.Background(), model.ErrPriceSource},
	} {
		_, err := c.s.Daily(c.ctx, testKey, "EXBF.AMS", "EUR", noon)
		if !errors.Is(err, c.want) || strings.Contains(err.Error(), testKey) || strings.Contains(err.Error(), "http") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

type logged struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *logged) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

// Not parallel: it takes over the standard log, where net/http reports what arrives on an idle connection.
func TestWhatTheSourceSendsAfterItsAnswerIsNotLogged(t *testing.T) {
	var out logged
	was := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(was)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	hungUp := make(chan struct{})
	go func() {
		defer close(hungUp)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		in := bufio.NewReader(conn)
		if _, err := http.ReadRequest(in); err != nil {
			return
		}
		body := `{"bestMatches":[]}`
		_, _ = fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%syour key is %s", len(body), body, testKey)
		// The client logs before it closes, so once it has hung up the log is complete.
		_, _ = io.Copy(io.Discard, in)
	}()
	if _, err := NewSource("http://"+listener.Addr().String()).Search(context.Background(), testKey, "EXBD"); err != nil {
		t.Fatal(err)
	}
	<-hungUp
	out.mu.Lock()
	defer out.mu.Unlock()
	if strings.Contains(out.text.String(), testKey) {
		t.Fatalf("logged %q", out.text.String())
	}
}
