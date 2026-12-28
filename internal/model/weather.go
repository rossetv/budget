package model

import (
	"context"
	"errors"
	"math"
	"strconv"
)

// Weather says what the weather is at a place, for one person.
type Weather interface {
	// Now gives ErrWeatherOften once the person has asked about too many places. No error holds the place.
	Now(ctx context.Context, person int64, at Place) (WeatherNow, error)
}

// ErrWeatherOften is a person who has asked about too many places in a day.
var ErrWeatherOften = errors.New("too many places in a day")

// Place is a place rounded far enough to leave the app. RoundedPlace makes every one, so that no finer one can.
type Place struct{ lat, lon int } // in tenths of a degree

// RoundedPlace takes degrees that are already rounded as the device rounds them, and refuses any other. The
// longitude's step widens towards the poles, so that it is never under 10 km.
func RoundedPlace(latitude, longitude float64) (Place, bool) {
	lat, ok := tenths(latitude, 900)
	if !ok {
		return Place{}, false
	}
	lon, ok := tenths(longitude, 1800)
	step := int(min(3600, max(1, math.Ceil(0.9/math.Cos(float64(lat)/10*math.Pi/180)))))
	if !ok || lon%step != 0 {
		return Place{}, false
	}
	return Place{lat, lon}, true
}

func tenths(degrees float64, most float64) (int, bool) {
	t := math.Round(degrees * 10)
	return int(t), math.Abs(degrees*10-t) < 1e-6 && math.Abs(t) <= most
}

// Degrees are the latitude and the longitude, each with one decimal.
func (p Place) Degrees() (latitude, longitude string) {
	text := func(t int) string { return strconv.FormatFloat(float64(t)/10, 'f', 1, 64) }
	return text(p.lat), text(p.lon)
}

// WeatherNow is what the service said, its own names kept, in types of ours: nothing else of its answer passes.
type WeatherNow struct {
	Current WeatherCurrent `json:"current"`
	Hourly  WeatherHours   `json:"hourly"` // the last 24 hours, lists of one length, oldest first
}

// WeatherCurrent is the weather at this moment.
type WeatherCurrent struct {
	Time  int64   `json:"time"` // in seconds since 1970
	Code  int     `json:"weather_code"`
	IsDay int     `json:"is_day"`
	Temp  float64 `json:"temperature_2m"`
	Wind  float64 `json:"wind_speed_10m"` // km/h
	Gusts float64 `json:"wind_gusts_10m"`
}

// WeatherHours is the weather of the hours before.
type WeatherHours struct {
	Code      []int     `json:"weather_code"`
	Rain      []float64 `json:"rain"`       // mm
	Showers   []float64 `json:"showers"`    // mm
	Snowfall  []float64 `json:"snowfall"`   // cm
	SnowDepth []float64 `json:"snow_depth"` // metres
	Wind      []float64 `json:"wind_speed_10m"`
}
