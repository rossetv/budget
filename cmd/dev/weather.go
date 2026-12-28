package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const weatherPath = "/v1/forecast"

// skies are the weathers the pretend service knows. At latitude 50.0 the longitude picks one: the first at
// -31.0, the next at -32.0 and so on, all in mid-Atlantic. Any other place is under cloud.
// A person may ask about only 12 new places a day; -weather shows the skies beyond that.
var skies = []string{
	"snow-started", "snow-hours", "snow-day", "rain", "sun", "sun-after-snow", "cloud",
	"leaves", // in autumn; on another day the same wind brings none
	"wind", "fog", "thunder", "night", "down", "snow-lying",
}

const nightToo = "night"

// checkSky takes one of the skies, night beside another one, or nothing.
func checkSky(sky string) error {
	name, night, both := strings.Cut(sky, ",")
	if sky == "" || slices.Contains(skies, name) && (!both || night == nightToo) {
		return nil
	}
	return fmt.Errorf("-weather is one of %s, with ,%s after it for the night, not %q", strings.Join(skies, ", "), nightToo, sky)
}

// pastHours are the last 24, oldest first.
type pastHours struct {
	Time      []int64   `json:"time"`
	Code      []int     `json:"weather_code"`
	Rain      []float64 `json:"rain"`
	Showers   []float64 `json:"showers"`
	Snowfall  []float64 `json:"snowfall"`
	SnowDepth []float64 `json:"snow_depth"`
	Wind      []float64 `json:"wind_speed_10m"`
}

// last sets the latest n hours of a list.
func last[T any](list []T, n int, v T) {
	for i := len(list) - n; i < len(list); i++ {
		list[i] = v
	}
}

// forecast answers as the weather service does, with figures that make the sky asked for.
func (h *household) forecast(w http.ResponseWriter, r *http.Request) {
	lat, lon := r.URL.Query().Get("latitude"), r.URL.Query().Get("longitude")
	name, night, _ := strings.Cut(h.sky, ",")
	if name == "" {
		name = "cloud"
		if at, err := strconv.ParseFloat(lon, 64); err == nil && lat == "50.0" {
			if i := -31 - at; i >= 0 && i < float64(len(skies)) && i == math.Trunc(i) {
				name = skies[int(i)]
			}
		}
	}
	if name == "down" {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}

	const n = 24
	past := pastHours{
		Time: make([]int64, n), Code: make([]int, n), Rain: make([]float64, n), Showers: make([]float64, n),
		Snowfall: make([]float64, n), SnowDepth: make([]float64, n), Wind: make([]float64, n),
	}
	now := h.clock.now().UTC().Truncate(15 * time.Minute)
	for i := range n {
		past.Time[i] = now.Truncate(time.Hour).Add(time.Duration(i-n+1) * time.Hour).Unix()
	}
	code, temp, wind, isDay := 3, 9.0, 8.0, 1
	last(past.Code, n, 3)
	last(past.Wind, n, wind)
	switch name {
	case "snow-started":
		code, temp = 71, -1
		last(past.Code, 1, code)
		last(past.Snowfall, 1, 0.3)
	case "snow-hours":
		code, temp = 73, -2
		last(past.Code, 4, code)
		last(past.Snowfall, 4, 0.9)
		last(past.SnowDepth, 3, 0.04)
	case "snow-day":
		code, temp = 75, -4
		last(past.Code, n, code)
		last(past.Snowfall, n, 0.4)
		last(past.SnowDepth, 12, 0.15)
	case "rain":
		code = 63
		last(past.Code, 5, code)
		last(past.Rain, 5, 1.0)
	case "sun", "night":
		code, temp = 0, 18
		last(past.Code, n, code)
		if name == "night" {
			temp, isDay = 4, 0
		}
	case "sun-after-snow", "snow-lying":
		if name == "sun-after-snow" {
			code, temp = 0, 3
			last(past.Code, 6, code)
		} else {
			temp = -2
		}
		for i := 4; i < 14; i++ {
			past.Code[i], past.Snowfall[i] = 73, 0.6
		}
		last(past.SnowDepth, 12, 0.06)
	case "leaves", "wind":
		wind = 28
		last(past.Wind, 6, wind)
	case "fog":
		code, wind = 45, 3
		last(past.Code, 5, code)
		last(past.Wind, 5, wind)
	case "thunder":
		code, temp = 95, 16
		last(past.Code, 2, code)
		last(past.Rain, 6, 0.4)
		last(past.Showers, 6, 0.6)
	}
	if night == nightToo {
		isDay = 0
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"latitude": json.Number(lat), "longitude": json.Number(lon),
		"current": map[string]any{
			"time": now.Unix(), "weather_code": code, "is_day": isDay, "temperature_2m": temp,
			"wind_speed_10m": wind, "wind_gusts_10m": wind * 1.6,
		},
		"hourly": past,
	})
}
