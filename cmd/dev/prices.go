package main

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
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
	{model.Listing{Symbol: "EXWE.DEX", Name: "Example World ETF", Exchange: "Frankfurt", Currency: "EUR"}, "138.2000", ""},
	{model.Listing{Symbol: "EXBF.AMS", Name: "Example Bond Fund", Exchange: "Amsterdam", Currency: "EUR"}, "138.2000", ""},
	{model.Listing{Symbol: "EXBD.LON", Name: "Example Bond Fund (Dist)", Exchange: "London", Currency: "EUR"}, "96.4000", ""},
	{model.Listing{Symbol: "EXBI", Name: "Example Bond Index Inc", Exchange: "New York", Currency: "USD"}, "48.7000", ""},
	{model.Listing{Symbol: "SMEN.DEX", Name: "Sample Energy Trust", Exchange: "Frankfurt", Currency: "EUR"}, "20.0000", "2027-01-29"},
	{worldFund, "138.2000", ""},
	{bondFund, "52.1000", ""},
	{techShare, "184.6800", ""},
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

// madeUp is the pretend close of day, on a line with ups and downs that reaches price on the last day traded.
func madeUp(price string, day, last model.Date) map[string]string {
	end, _ := strconv.ParseFloat(price, 64)
	from, _ := time.Parse(time.DateOnly, string(day))
	to, _ := time.Parse(time.DateOnly, string(last))
	age := to.Sub(from).Hours() / 24
	v := end * (1 + 0.05*math.Sin(age/58) + 0.02*math.Sin(age/9)) / (1 + 0.09*age/365)
	return map[string]string{"4. close": strconv.FormatFloat(v, 'f', 4, 64)}
}

// pretendSeries are the days each series holds, newest first from the last one traded.
var pretendSeries = map[string]struct {
	field string
	days  func(last model.Date) []model.Date
}{
	"TIME_SERIES_DAILY": {"Time Series (Daily)", func(last model.Date) []model.Date {
		days := []model.Date{last}
		for len(days) < 100 {
			days = append(days, workingDayBefore(days[len(days)-1]))
		}
		return days
	}},
	"TIME_SERIES_WEEKLY": {"Weekly Time Series", func(last model.Date) []model.Date {
		days := []model.Date{last}
		// The Friday before last's week.
		friday := last.AddDays(-int(last.Weekday()) - 2)
		for range 7 * 52 {
			days = append(days, friday)
			friday = friday.AddDays(-7)
		}
		return days
	}},
	"TIME_SERIES_MONTHLY": {"Monthly Time Series", func(last model.Date) []model.Date {
		days := []model.Date{last}
		day := last
		for range 7 * 12 {
			t, _ := time.Parse(time.DateOnly, string(day))
			day = workingDayBefore(model.DateOf(t.AddDate(0, 0, 1-t.Day())))
			days = append(days, day)
		}
		return days
	}},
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
	case "TIME_SERIES_DAILY", "TIME_SERIES_WEEKLY", "TIME_SERIES_MONTHLY":
		of := pretendSeries[q.Get("function")]
		for _, l := range listed {
			if l.Symbol != q.Get("symbol") {
				continue
			}
			last := l.last
			if last == "" {
				last = workingDayBefore(model.DateOf(h.clock.now().UTC()))
			}
			series := map[model.Date]map[string]string{}
			for _, day := range of.days(last) {
				series[day] = madeUp(l.close, day, last)
				if l.Listing == worldFund || l.Listing == bondFund || l.Listing == techShare {
					series[day]["4. close"] = strconv.FormatFloat(livelyOn(l.Listing, day, last), 'f', 2, 64)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"Meta Data": map[string]string{"2. Symbol": l.Symbol}, of.field: series})
			return
		}
		refuse("Invalid API call")
	default:
		_, _ = io.WriteString(w, `{}`)
	}
}
