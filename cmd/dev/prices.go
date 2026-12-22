package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// priceKey is the one key the pretend price source takes.
const priceKey = "example"

// listed is what the pretend price source knows.
var listed = []struct {
	model.Listing
	close string
	last  model.Date // the last day it traded, when not the last working day
}{
	{model.Listing{Symbol: "EXBF.AMS", Name: "Example Bond Fund", Exchange: "Amsterdam", Currency: "EUR"}, "138.2000", ""},
	{model.Listing{Symbol: "EXBD.LON", Name: "Example Bond Fund (Dist)", Exchange: "London", Currency: "EUR"}, "96.4000", ""},
	{model.Listing{Symbol: "EXBI", Name: "Example Bond Index Inc", Exchange: "New York", Currency: "USD"}, "48.7000", ""},
	{model.Listing{Symbol: "SMEN.DEX", Name: "Sample Energy Trust", Exchange: "Frankfurt", Currency: "EUR"}, "20.0000", "2027-01-29"},
	{model.Listing{Symbol: model.ProbeSymbol, Name: "Sample Machines", Exchange: "New York", Currency: "USD"}, "100.0000", ""},
}

// workingDayBefore is the last day from Monday to Friday before d.
func workingDayBefore(d model.Date) model.Date {
	d = d.AddDays(-1)
	for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = d.AddDays(-1)
	}
	return d
}

// quotes is the pretend price source, which answers as the real one does: a refusal is a 200 with words in
// place of what was asked for.
func (h *household) quotes(w http.ResponseWriter, r *http.Request) {
	if h.noPrices.Load() {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	q := r.URL.Query()
	refuse := func(why string) { _ = json.NewEncoder(w).Encode(map[string]string{"Error Message": why}) }
	if q.Get("apikey") != priceKey {
		refuse("the parameter apikey is invalid or missing")
		return
	}
	switch q.Get("function") {
	case "SYMBOL_SEARCH":
		term := strings.ToLower(q.Get("keywords"))
		matches := []map[string]string{}
		for _, l := range listed {
			if strings.Contains(strings.ToLower(l.Symbol+" "+l.Name), term) {
				matches = append(matches, map[string]string{
					"1. symbol": l.Symbol, "2. name": l.Name, "4. region": l.Exchange, "8. currency": l.Currency,
				})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"bestMatches": matches})
	case "TIME_SERIES_DAILY":
		for _, l := range listed {
			if l.Symbol != q.Get("symbol") {
				continue
			}
			day := l.last
			if day == "" {
				day = workingDayBefore(model.DateOf(h.clock.now().UTC()))
			}
			series := map[model.Date]map[string]string{}
			for range 5 {
				series[day] = map[string]string{"4. close": l.close}
				day = workingDayBefore(day)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Meta Data": map[string]string{"2. Symbol": l.Symbol}, "Time Series (Daily)": series})
			return
		}
		refuse("Invalid API call")
	default:
		_, _ = io.WriteString(w, `{}`)
	}
}
