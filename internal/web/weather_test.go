package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
)

type fakeSky struct {
	err    error
	people []int64
	places []model.Place
}

func (f *fakeSky) Now(_ context.Context, person int64, at model.Place) (model.WeatherNow, error) {
	f.people, f.places = append(f.people, person), append(f.places, at)
	return model.WeatherNow{Current: model.WeatherCurrent{Code: 3}}, f.err
}

func underSky(t *testing.T, sky *fakeSky) *site {
	t.Helper()
	s := household(t)
	var err error
	s.h, err = New(Parts{
		Store: s.store, Reader: s.reader, Access: access.New(team, audiences), Site: siteURL, Weather: sky,
		Log: slog.New(slog.NewTextHandler(s.logs, nil)),
	})
	must(t, err)
	return s
}

const atSea = `{"latitude":50.7,"longitude":-31.4}`

func TestTheWeatherIsAskedForTheRoundedPlaceOfTheOneSignedIn(t *testing.T) {
	t.Parallel()
	sky := &fakeSky{}
	s := underSky(t, sky)
	w := s.do(t, "POST", "/api/weather", sam, atSea)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"weather_code":3`) {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	want, _ := model.RoundedPlace(50.7, -31.4)
	if len(sky.places) != 1 || sky.places[0] != want || sky.people[0] != s.sam.ID {
		t.Errorf("asked %v for %v", sky.places, sky.people)
	}
}

func TestAWeatherPlaceThatIsNoneOrTooFineIsRefused(t *testing.T) {
	t.Parallel()
	sky := &fakeSky{}
	s := underSky(t, sky)
	for _, body := range []string{
		`{}`, `{"latitude":0}`, `{"longitude":0}`, `{"latitude":null,"longitude":0}`,
		`{"latitude":50.71,"longitude":-31.4}`, `{"latitude":50.7,"longitude":-31.3}`, `{"latitude":91,"longitude":0}`,
		`{"latitude":0,"longitude":181}`, `{"latitude":"0","longitude":0}`, `{"latitude":1e999,"longitude":0}`,
		`{"latitude":0,"longitude":0,"name":"x"}`,
	} {
		wantProblem(t, s.do(t, "POST", "/api/weather", sam, body), http.StatusBadRequest, model.ProblemBadRequest)
	}
	if len(sky.places) != 0 {
		t.Errorf("asked %v", sky.places)
	}
}

func TestAWeatherFailureSaysNothingOfThePlace(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		err    error
		status int
		code   model.ProblemCode
	}{
		{model.ErrWeatherOften, http.StatusTooManyRequests, "weather-often"},
		{errors.New("the service answered 500"), http.StatusBadGateway, "weather-source"},
	} {
		s := underSky(t, &fakeSky{err: c.err})
		w := s.do(t, "POST", "/api/weather", sam, atSea)
		wantProblem(t, w, c.status, c.code)
		for _, part := range []string{"50.7", "31.4"} {
			if strings.Contains(w.Body.String()+s.logs.String(), part) {
				t.Errorf("%q is in the answer or the log: %s %s", part, w.Body.String(), s.logs.String())
			}
		}
	}
}

func TestTheWeatherIsNotAskedFromAnotherSiteOrByAStranger(t *testing.T) {
	t.Parallel()
	sky := &fakeSky{}
	s := underSky(t, sky)
	for _, r := range []*http.Request{
		fromElsewhere(request(t, "POST", "/api/weather", sam, atSea)),
		request(t, "POST", "/api/weather", stranger, atSea),
	} {
		if w := s.serve(r); w.Code != http.StatusForbidden {
			t.Errorf("got %d", w.Code)
		}
	}
	if len(sky.places) != 0 {
		t.Errorf("asked %v", sky.places)
	}
}
