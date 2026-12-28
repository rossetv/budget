// Package weather asks Open-Meteo about a rounded place, and sends it nothing else. No place is written
// anywhere, and none is in any error.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	// DefaultBase is the service's host.
	DefaultBase  = "https://api.open-meteo.com"
	fetchTimeout = 20 * time.Second
	maxBody      = 1 << 20
	maxHours     = 48
	// keptFor is how often the service renews its answer.
	keptFor = 15 * time.Minute
	// newPlaces is how many different places a person may ask about in a day.
	newPlaces = 12
)

// Service is the model.Weather that asks. It keeps one answer for each person, for their last place only, so
// that a quick answer tells nobody where another has been.
type Service struct {
	base      string
	now       func() time.Time
	timeout   time.Duration
	transport http.RoundTripper
	seed      maphash.Seed

	mu     sync.Mutex
	people map[int64]*asker
}

// asker is what is kept of one person. The place itself is not: mark only tells whether the next one is the same.
type asker struct {
	turn  chan struct{} // held by the one request at a time, which alone reads mark and asked
	mark  uint64
	asked []time.Time // when each new place of the last day was asked about
	kept  *model.WeatherNow
	until time.Time
}

// New asks the service at base.
func New(base string, now func() time.Time) *Service {
	return &Service{
		base: base, now: now, timeout: fetchTimeout, seed: maphash.MakeSeed(), people: map[int64]*asker{},
		// Through HTTPS_PROXY, and by a transport of its own, as the bank's client is. It is asked itself rather
		// than through a client, whose errors hold the whole address; so no redirect is followed and no cookie kept.
		transport: &http.Transport{Proxy: http.ProxyFromEnvironment},
	}
}

// Now gives the weather at a place, the kept answer where the person asked about that place a moment ago.
func (s *Service) Now(ctx context.Context, person int64, at model.Place) (model.WeatherNow, error) {
	s.mu.Lock()
	p := s.people[person]
	if p == nil {
		p = &asker{turn: make(chan struct{}, 1)}
		s.people[person] = p
	}
	s.mu.Unlock()
	select {
	case p.turn <- struct{}{}:
		defer func() { <-p.turn }()
	case <-ctx.Done():
		return model.WeatherNow{}, ctx.Err()
	}

	now := s.now()
	mark := maphash.Comparable(s.seed, at)
	if mark != p.mark {
		p.asked = slices.DeleteFunc(p.asked, func(t time.Time) bool { return now.Sub(t) >= 24*time.Hour })
		if len(p.asked) >= newPlaces {
			return model.WeatherNow{}, model.ErrWeatherOften
		}
		// Counted before it is asked, as the place leaves whether or not an answer comes.
		p.asked, p.mark = append(p.asked, now), mark
		s.keep(p, nil, time.Time{})
	}
	s.mu.Lock()
	kept, until := p.kept, p.until
	s.mu.Unlock()
	if kept != nil && now.Before(until) {
		return *kept, nil
	}
	answer, err := s.ask(ctx, at)
	if err != nil {
		return model.WeatherNow{}, err
	}
	s.keep(p, &answer, now.Add(keptFor))
	return answer, nil
}

// keep holds an answer, and drops it when it is old, whether or not anyone asks again.
func (s *Service) keep(p *asker, answer *model.WeatherNow, until time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.kept, p.until = answer, until
	if answer != nil {
		time.AfterFunc(keptFor, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if p.kept == answer {
				p.kept = nil
			}
		})
	}
}

func (s *Service) ask(ctx context.Context, at model.Place) (model.WeatherNow, error) {
	var none model.WeatherNow
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	latitude, longitude := at.Degrees()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/v1/forecast?"+url.Values{
		"latitude":       {latitude},
		"longitude":      {longitude},
		"current":        {"weather_code,is_day,temperature_2m,wind_speed_10m,wind_gusts_10m"},
		"hourly":         {"weather_code,rain,showers,snowfall,snow_depth,wind_speed_10m"},
		"past_hours":     {"24"},
		"forecast_hours": {"0"},
		"timezone":       {"UTC"},
		"timeformat":     {"unixtime"},
	}.Encode(), nil)
	if err != nil {
		// Its text quotes the address.
		return none, errors.New("the request cannot be made")
	}
	resp, err := s.transport.RoundTrip(req)
	if err != nil {
		return none, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return none, fmt.Errorf("the service answered %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return none, err
	}
	if len(body) > maxBody {
		return none, errors.New("the service's answer is too large")
	}
	var in struct {
		Current *model.WeatherCurrent `json:"current"`
		Hourly  model.WeatherHours    `json:"hourly"`
	}
	// The decoder's error can quote the answer, which names the place.
	if json.Unmarshal(body, &in) != nil || in.Current == nil {
		return none, errors.New("the service's answer cannot be read")
	}
	h := in.Hourly
	n := len(h.Code)
	if n == 0 || n > maxHours || len(h.Rain) != n || len(h.Showers) != n || len(h.Snowfall) != n || len(h.SnowDepth) != n || len(h.Wind) != n {
		return none, errors.New("the service's hours are not all there")
	}
	return model.WeatherNow{Current: *in.Current, Hourly: h}, nil
}
