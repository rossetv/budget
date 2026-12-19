package devbank

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// RatesPath is where the pretend rate source answers, as the National Bank of Kazakhstan's does.
const RatesPath = "/rss/get_rates.cfm"

// ratesFor are tenge for the quantity of each currency on a day, which drift a little from day to day. They
// agree with the exchange rates the pretend banks put on foreign payments, so each names its currency.
var ratesFor = []struct {
	code  string
	quant int
	base  float64
}{
	{"EUR", 1, 502}, {"USD", 1, 466}, {"GBP", 1, 593}, {"JPY", 10, 33},
}

// Rates answers the rate source's one request, `?fdate=DD.MM.YYYY`, with made-up rates for any day.
func Rates() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		day, err := time.Parse("02.01.2006", r.URL.Query().Get("fdate"))
		if err != nil {
			http.Error(w, "bad day", http.StatusBadRequest)
			return
		}
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="utf-8"?><rates><generator>made up</generator><title>Rates</title>`)
		for _, c := range ratesFor {
			drift := float64(day.YearDay()%20) / 10
			fmt.Fprintf(&b, "<item><fullname>%s</fullname><title>%s</title><description>%.2f</description><quant>%d</quant></item>",
				c.code, c.code, (c.base+drift)*float64(c.quant), c.quant)
		}
		b.WriteString("</rates>")
		w.Header().Set("Content-Type", "application/xml")
		_, _ = fmt.Fprint(w, b.String())
	})
}
