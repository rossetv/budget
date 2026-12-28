package weather

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const good = `{"latitude":0.01,"current":{"time":1,"weather_code":3,"is_day":1,"temperature_2m":4.5,"wind_speed_10m":null,"wind_gusts_10m":9},
"hourly":{"time":[1,2],"weather_code":[3,null],"rain":[0,1],"showers":[0,0],"snowfall":[0,0],"snow_depth":[0,null],"wind_speed_10m":[5,6]},"other":"x"}`

func place(t *testing.T, lat, lon float64) model.Place {
	t.Helper()
	p, ok := model.RoundedPlace(lat, lon)
	if !ok {
		t.Fatalf("%v, %v was refused", lat, lon)
	}
	return p
}

type pretend struct {
	*Service
	asked atomic.Int32
	clock atomic.Int64
}

func start(t *testing.T, h http.HandlerFunc) *pretend {
	t.Helper()
	p := &pretend{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.asked.Add(1)
		h(w, r)
	}))
	t.Cleanup(server.Close)
	p.Service = New(server.URL, func() time.Time { return time.Unix(p.clock.Load(), 0) })
	return p
}

func (p *pretend) pass(d time.Duration) { p.clock.Add(int64(d / time.Second)) }

func answers(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }
}

func TestAPlaceIsTakenOnlyAsFarRoundedAsItsLatitudeAsks(t *testing.T) {
	t.Parallel()
	// The step of the longitude, in tenths of a degree.
	for lat, step := range map[float64]int{0: 1, 25: 1, 26: 2, 53: 2, 60: 2, 63: 2, 64: 3, 80: 6, 90: 3600} {
		for _, lat := range []float64{lat, -lat} {
			for n := -1800; n <= 1800; n++ {
				if _, ok := model.RoundedPlace(lat, float64(n)/10); ok != (n%step == 0) {
					t.Fatalf("latitude %v, longitude %v: taken %v, the step is %d tenths", lat, float64(n)/10, ok, step)
				}
			}
		}
	}
	for _, c := range [][2]float64{{0.05, 0}, {0, 0.01}, {0.0001, 0}, {90.1, 0}, {-90.1, 0}, {0, 180.1}, {0, -180.1}, {1e300, 0}} {
		if _, ok := model.RoundedPlace(c[0], c[1]); ok {
			t.Errorf("%v was taken", c)
		}
	}
	if lat, lon := place(t, -0.1, -180).Degrees(); lat != "-0.1" || lon != "-180.0" {
		t.Errorf("got %s %s", lat, lon)
	}
}

func TestOnlyTheRoundedPlaceLeaves(t *testing.T) {
	t.Parallel()
	var got *http.Request
	var sent []byte
	s := start(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(context.Background())
		sent, _ = io.ReadAll(r.Body)
		answers(good)(w, r)
	})
	now, err := s.Now(t.Context(), 7, place(t, 50, -31))
	if err != nil {
		t.Fatal(err)
	}
	want := "current=weather_code%2Cis_day%2Ctemperature_2m%2Cwind_speed_10m%2Cwind_gusts_10m&forecast_hours=0" +
		"&hourly=weather_code%2Crain%2Cshowers%2Csnowfall%2Csnow_depth%2Cwind_speed_10m&latitude=50.0&longitude=-31.0" +
		"&past_hours=24&timeformat=unixtime&timezone=UTC"
	if got.Method != http.MethodGet || got.URL.Path != "/v1/forecast" || got.URL.RawQuery != want || len(sent) != 0 {
		t.Errorf("it sent %s %s with %q", got.Method, got.URL, sent)
	}
	if names := slices.Sorted(maps.Keys(got.Header)); !slices.Equal(names, []string{"Accept-Encoding", "User-Agent"}) ||
		!strings.HasPrefix(got.Header.Get("User-Agent"), "Go-http-client") {
		t.Errorf("it sent the headers %v", got.Header)
	}
	out, _ := json.Marshal(now)
	const kept = `{"current":{"time":1,"weather_code":3,"is_day":1,"temperature_2m":4.5,"wind_speed_10m":0,"wind_gusts_10m":9},` +
		`"hourly":{"weather_code":[3,0],"rain":[0,1],"showers":[0,0],"snowfall":[0,0],"snow_depth":[0,0],"wind_speed_10m":[5,6]}}`
	if string(out) != kept {
		t.Errorf("passed on %s", out)
	}
}

func TestAnAnswerThatIsNotAllThereIsAFailure(t *testing.T) {
	t.Parallel()
	hours := func(n int) string {
		list := "[" + strings.TrimSuffix(strings.Repeat("0,", n), ",") + "]"
		return `{"current":{},"hourly":{"weather_code":` + list + `,"rain":` + list + `,"showers":` + list +
			`,"snowfall":` + list + `,"snow_depth":` + list + `,"wind_speed_10m":` + list + `}}`
	}
	for name, body := range map[string]string{
		"not JSON":     `<html>`,
		"no current":   strings.Replace(good, `"current"`, `"was"`, 1),
		"null current": `{"current":null}`,
		"no hours":     `{"current":{}}`,
		"one short":    strings.Replace(good, `"showers":[0,0]`, `"showers":[0]`, 1),
		"too long":     hours(49),
		"too large":    good + strings.Repeat(" ", maxBody),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := start(t, answers(body)).Now(t.Context(), 1, place(t, 0, 0)); err == nil {
				t.Error("it was taken")
			}
		})
	}
	if _, err := start(t, answers(hours(48))).Now(t.Context(), 1, place(t, 0, 0)); err != nil {
		t.Errorf("48 hours: %v", err)
	}
}

func TestNoErrorHoldsThePlace(t *testing.T) {
	t.Parallel()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	for name, s := range map[string]*Service{
		"refused":  New(gone.URL, time.Now),
		"bad base": New("http://[", time.Now),
		"timed out": func() *Service {
			p := start(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
			p.timeout = 20 * time.Millisecond
			return p.Service
		}(),
		"500": start(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, r.URL.String(), 500) }).Service,
		"redirect": start(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "http://%zz/?"+r.URL.RawQuery)
			w.WriteHeader(302)
		}).Service,
		"hung up": start(t, func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }).Service,
		"echoes": start(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"current":{"time":50.7},"hourly":{}}`)
		}).Service,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := s.Now(t.Context(), 1, place(t, 50.7, -31.4))
			if err == nil {
				t.Fatal("no error")
			}
			for _, part := range []string{"50.7", "31.4", "latitude", "longitude"} {
				if strings.Contains(err.Error(), part) {
					t.Errorf("the error holds %q: %v", part, err)
				}
			}
		})
	}
}

func TestAnAnswerIsKeptForItsPersonAndTheirLastPlaceOnly(t *testing.T) {
	t.Parallel()
	s := start(t, answers(good))
	a, b := place(t, 0, 0), place(t, 0, 0.1)
	for i, c := range []struct {
		person int64
		at     model.Place
		after  time.Duration
		asked  int32
	}{
		{1, a, 0, 1},
		{1, a, keptFor - time.Second, 1},
		{2, a, 0, 2},
		{1, a, time.Second, 3},
		{1, b, 0, 4},
		{1, a, 0, 5},
	} {
		s.pass(c.after)
		if _, err := s.Now(t.Context(), c.person, c.at); err != nil {
			t.Fatal(err)
		}
		if got := s.asked.Load(); got != c.asked {
			t.Fatalf("step %d: the service was asked %d times, want %d", i, got, c.asked)
		}
	}
}

func TestAPersonMayAskAboutTwelveNewPlacesADay(t *testing.T) {
	t.Parallel()
	var down atomic.Bool
	s := start(t, func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			w.WriteHeader(503)
			return
		}
		answers(good)(w, r)
	})
	at := func(i int) model.Place {
		lon, _ := strconv.ParseFloat(strconv.Itoa(i), 64)
		return place(t, 0, lon)
	}
	down.Store(true) // a place counts once it has left, answered or not
	for i := range 2 {
		if _, err := s.Now(t.Context(), 1, at(i)); err == nil {
			t.Fatal("no error")
		}
	}
	down.Store(false)
	for i := 2; i < 12; i++ {
		s.pass(time.Minute)
		if _, err := s.Now(t.Context(), 1, at(i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Now(t.Context(), 1, at(12)); !errors.Is(err, model.ErrWeatherOften) {
		t.Fatalf("the thirteenth: %v", err)
	}
	s.pass(time.Hour)
	if _, err := s.Now(t.Context(), 1, at(11)); err != nil {
		t.Errorf("the last place again: %v", err)
	}
	if _, err := s.Now(t.Context(), 2, at(12)); err != nil {
		t.Errorf("another person: %v", err)
	}
	s.pass(23 * time.Hour)
	if _, err := s.Now(t.Context(), 1, at(12)); err != nil {
		t.Errorf("a day later: %v", err)
	}
	if got := s.asked.Load(); got != 15 {
		t.Errorf("the service was asked %d times", got)
	}
}

func TestAPersonHasOneRequestAtATime(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	s := start(t, func(w http.ResponseWriter, r *http.Request) {
		<-release
		answers(good)(w, r)
	})
	at := place(t, 0, 0)
	var done sync.WaitGroup
	for range 5 {
		done.Go(func() {
			if _, err := s.Now(t.Context(), 1, at); err != nil {
				t.Error(err)
			}
		})
	}
	for s.asked.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Now(gone, 1, at); !errors.Is(err, context.Canceled) {
		t.Errorf("one who left while waiting: %v", err)
	}
	close(release)
	done.Wait()
	if got := s.asked.Load(); got != 1 {
		t.Errorf("the service was asked %d times", got)
	}
}
