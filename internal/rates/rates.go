// Package rates holds reference exchange rates of common currencies against
// the euro, packed into the program from a data file that a developer renews
// by hand with the program in the gen folder.
package rates

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

//go:embed rates.json
var packed []byte

// Currency is one currency of the list.
type Currency struct {
	Code     string
	Decimals int      // digits after the point in the currency's smallest unit
	PerEuro  *big.Rat // units of this currency for one euro
}

// Table is the whole list with where it came from.
type Table struct {
	Source     string
	Date       string // the day the rates were published, YYYY-MM-DD
	Currencies []Currency
}

type file struct {
	Source     string     `json:"source"`
	Date       string     `json:"date"`
	Currencies []fileItem `json:"currencies"`
}

type fileItem struct {
	Code     string `json:"code"`
	Decimals int    `json:"decimals"`
	PerEuro  string `json:"per_euro"`
}

// Load reads the packed table.
func Load() (Table, error) { return parse(packed) }

func parse(data []byte) (Table, error) {
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return Table{}, fmt.Errorf("rates: %w", err)
	}
	t := Table{Source: f.Source, Date: f.Date}
	for _, it := range f.Currencies {
		r, ok := new(big.Rat).SetString(it.PerEuro)
		if !ok || r.Sign() <= 0 || it.Decimals < 0 || it.Decimals > 4 {
			return Table{}, fmt.Errorf("rates: bad entry for %q", it.Code)
		}
		t.Currencies = append(t.Currencies, Currency{Code: it.Code, Decimals: it.Decimals, PerEuro: r})
	}
	return t, nil
}

// Row is one line of the Treasury's table: units of a currency for one US dollar.
type Row struct {
	Desc string `json:"country_currency_desc"`
	Rate string `json:"exchange_rate"`
	Date string `json:"record_date"`
}

type listed struct {
	code     string
	decimals int
	desc     string // the Treasury's name for it; empty for the dollar itself
}

const euroDesc = "Euro Zone-Euro"

var wanted = []listed{
	{"USD", 2, ""},
	{"GBP", 2, "United Kingdom-Pound"}, {"CHF", 2, "Switzerland-Franc"},
	{"SEK", 2, "Sweden-Krona"}, {"NOK", 2, "Norway-Krone"}, {"DKK", 2, "Denmark-Krone"},
	{"PLN", 2, "Poland-Zloty"}, {"CZK", 2, "Czech Republic-Koruna"}, {"HUF", 2, "Hungary-Forint"},
	{"RON", 2, "Romania-New Leu"}, {"BAM", 2, "Bosnia-Marka"}, {"ALL", 2, "Albania-Lek"},
	{"ISK", 0, "Iceland-Krona"}, {"TRY", 2, "Turkey-New Lira"}, {"GEL", 2, "Georgia-Lari"},
	{"KZT", 2, "Kazakhstan-Tenge"}, {"ILS", 2, "Israel-Shekel"}, {"AED", 2, "United Arab Emirates-Dirham"},
	{"SAR", 2, "Saudi Arabia-Riyal"}, {"QAR", 2, "Qatar-Riyal"}, {"KWD", 3, "Kuwait-Dinar"},
	{"EGP", 2, "Egypt-Pound"}, {"MAD", 2, "Morocco-Dirham"}, {"ZAR", 2, "South Africa-Rand"},
	{"INR", 2, "India-Rupee"}, {"CNY", 2, "China-Renminbi"}, {"JPY", 0, "Japan-Yen"},
	{"KRW", 0, "Korea-Won"}, {"HKD", 2, "Hong Kong-Dollar"}, {"SGD", 2, "Singapore-Dollar"},
	{"THB", 2, "Thailand-Baht"}, {"MYR", 2, "Malaysia-Ringgit"}, {"IDR", 2, "Indonesia-Rupiah"},
	{"VND", 0, "Vietnam-Dong"}, {"PHP", 2, "Philippines-Peso"}, {"AUD", 2, "Australia-Dollar"},
	{"NZD", 2, "New Zealand-Dollar"}, {"CAD", 2, "Canada-Dollar"}, {"MXN", 2, "Mexico-Peso"},
	{"BRL", 2, "Brazil-Real"},
}

// Build turns the Treasury's rows into a table against the euro. Only the
// newest publication day is used. A currency with several rows that day is
// given the mean of them.
func Build(rows []Row) (Table, error) {
	var date string
	for _, r := range rows {
		if r.Date > date {
			date = r.Date
		}
	}
	if date == "" {
		return Table{}, fmt.Errorf("rates: no rows")
	}
	sum := map[string]*big.Rat{}
	n := map[string]int64{}
	for _, r := range rows {
		if r.Date != date {
			continue
		}
		v, ok := new(big.Rat).SetString(strings.TrimSpace(r.Rate))
		if !ok || v.Sign() <= 0 {
			continue
		}
		if sum[r.Desc] == nil {
			sum[r.Desc] = new(big.Rat)
		}
		sum[r.Desc].Add(sum[r.Desc], v)
		n[r.Desc]++
	}
	perUSD := func(desc string) (*big.Rat, bool) {
		if desc == "" {
			return big.NewRat(1, 1), true
		}
		s, ok := sum[desc]
		if !ok {
			return nil, false
		}
		return new(big.Rat).Quo(s, big.NewRat(n[desc], 1)), true
	}
	euro, ok := perUSD(euroDesc)
	if !ok {
		return Table{}, fmt.Errorf("rates: no euro rate on %s", date)
	}
	t := Table{Source: "US Treasury, Treasury Reporting Rates of Exchange", Date: date}
	for _, w := range wanted {
		v, ok := perUSD(w.desc)
		if !ok {
			return Table{}, fmt.Errorf("rates: no %s rate on %s", w.code, date)
		}
		t.Currencies = append(t.Currencies, Currency{w.code, w.decimals, v.Quo(v, euro)})
	}
	sort.Slice(t.Currencies, func(i, j int) bool { return t.Currencies[i].Code < t.Currencies[j].Code })
	return t, nil
}

// Marshal writes the table as the data file.
func (t Table) Marshal() ([]byte, error) {
	f := file{Source: t.Source, Date: t.Date}
	for _, c := range t.Currencies {
		f.Currencies = append(f.Currencies, fileItem{c.Code, c.Decimals, c.PerEuro.FloatString(4)})
	}
	return json.MarshalIndent(f, "", "  ")
}
