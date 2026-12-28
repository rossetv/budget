package web

import (
	"errors"
	"net/http"

	"github.com/rossetv/budget/internal/model"
)

const (
	problemWeatherOften  model.ProblemCode = "weather-often"  // 429
	problemWeatherSource model.ProblemCode = "weather-source" // 502
)

// weather takes the place in the body, as addresses end up in the logs of proxies.
func (s *server) weather(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Latitude == nil || in.Longitude == nil {
		return badField("")
	}
	// Refused rather than rounded here, so that a page that sends an exact place cannot go unnoticed.
	at, ok := model.RoundedPlace(*in.Latitude, *in.Longitude)
	if !ok {
		return badField("")
	}
	now, err := s.sky.Now(r.Context(), me.ID, at)
	switch {
	case errors.Is(err, model.ErrWeatherOften):
		return problemOf(http.StatusTooManyRequests, problemWeatherOften, "")
	case err != nil:
		s.log.Warn("the weather could not be asked", "err", err)
		return problemOf(http.StatusBadGateway, problemWeatherSource, "")
	}
	return writeJSON(w, now)
}
