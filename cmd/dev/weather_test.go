package main

import (
	"io"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/weather"
)

// ask goes through the app's own client to the pretend service of a household with only a clock and a sky.
func ask(t *testing.T, sky string, lon float64) (model.WeatherNow, error) {
	t.Helper()
	h := &household{clock: &clock{}, sky: sky}
	h.clock.set(time.Date(2027, 10, 5, 12, 30, 0, 0, time.UTC))
	server := httptest.NewServer(h.bankHandler())
	t.Cleanup(server.Close)
	at, ok := model.RoundedPlace(50, lon)
	if !ok {
		t.Fatalf("%v is not rounded", lon)
	}
	return weather.New(server.URL, h.clock.now).Now(t.Context(), 1, at)
}

func TestThePretendWeatherGoesByThePlaceOrByTheNameGiven(t *testing.T) {
	t.Parallel()
	for i, name := range skies {
		t.Run(name+" at "+strconv.Itoa(-31-i), func(t *testing.T) {
			t.Parallel()
			byPlace, err := ask(t, "", float64(-31-i))
			named, namedErr := ask(t, name, 0)
			if name == "down" {
				if err == nil || namedErr == nil {
					t.Fatal("it answered")
				}
				return
			}
			if err != nil || namedErr != nil {
				t.Fatal(err, namedErr)
			}
			if byPlace.Current != named.Current || len(byPlace.Hourly.Code) != 24 {
				t.Errorf("by the place %+v, by the name %+v", byPlace.Current, named.Current)
			}
			// The day is the household's, which decides whether wind brings leaves.
			if got := time.Unix(named.Current.Time, 0).UTC().Format(time.DateOnly); got != "2027-10-05" {
				t.Errorf("the day is %s", got)
			}
		})
	}
	night, err := ask(t, "rain,night", 0)
	if err != nil || night.Current.IsDay != 0 || night.Current.Code != 63 {
		t.Errorf("a rainy night is %+v, %v", night.Current, err)
	}
}

func TestAWeatherThatIsNotOneIsRefused(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"-weather", "hail"}, {"-weather", "rain,day"}, {"-weather", "night,rain"}} {
		if _, err := parse(args, io.Discard); err == nil {
			t.Errorf("%v was taken", args)
		}
	}
	o, err := parse([]string{"-weather", "snow-day,night"}, io.Discard)
	if err != nil || o.sky != "snow-day,night" {
		t.Errorf("got %q, %v", o.sky, err)
	}
}
