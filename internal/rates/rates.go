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
	Margin   *big.Rat // how far, as a fraction of PerEuro, a real rate may sit from it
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
	Margin   string `json:"margin"`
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
		m, mok := new(big.Rat).SetString(it.Margin)
		if !ok || !mok || r.Sign() <= 0 || m.Sign() <= 0 || it.Decimals < 0 || it.Decimals > 4 {
			return Table{}, fmt.Errorf("rates: bad entry for %q", it.Code)
		}
		t.Currencies = append(t.Currencies, Currency{Code: it.Code, Decimals: it.Decimals, PerEuro: r, Margin: m})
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

const (
	// Quarters is how many publications a reference rate may be behind the
	// bank's rate: the file is renewed about every quarter and the newest
	// publication is already a little old.
	Quarters = 2
	markup   = "0.01"  // the bank's own mark-up on top of the market move
	floor    = "0.015" // the smallest margin of any currency
)

// Build turns the Treasury's rows, which should reach back some years, into a
// table against the euro. The rates are those of the newest publication day;
// a currency with several rows that day is given the mean of them. Each
// currency's margin is its largest move against the euro over up to Quarters
// publications in the rows, plus the mark-up, never below the floor.
func Build(rows []Row) (Table, error) { return build(rows, Quarters) }

func build(rows []Row, quarters int) (Table, error) {
	sum := map[string]map[string]*big.Rat{} // date, then Treasury name
	cnt := map[string]map[string]int64{}
	var dates []string
	for _, r := range rows {
		v, ok := new(big.Rat).SetString(strings.TrimSpace(r.Rate))
		if !ok || v.Sign() <= 0 {
			continue
		}
		if sum[r.Date] == nil {
			sum[r.Date], cnt[r.Date] = map[string]*big.Rat{}, map[string]int64{}
			dates = append(dates, r.Date)
		}
		if sum[r.Date][r.Desc] == nil {
			sum[r.Date][r.Desc] = new(big.Rat)
		}
		sum[r.Date][r.Desc].Add(sum[r.Date][r.Desc], v)
		cnt[r.Date][r.Desc]++
	}
	if len(dates) == 0 {
		return Table{}, fmt.Errorf("rates: no rows")
	}
	sort.Strings(dates)
	// perEuro is nil when the Treasury did not give the currency or the euro that day.
	perEuro := func(date, desc string) *big.Rat {
		get := func(d string) *big.Rat {
			if d == "" {
				return big.NewRat(1, 1)
			}
			s, ok := sum[date][d]
			if !ok {
				return nil
			}
			return new(big.Rat).Quo(s, big.NewRat(cnt[date][d], 1))
		}
		v, e := get(desc), get(euroDesc)
		if v == nil || e == nil {
			return nil
		}
		return v.Quo(v, e)
	}
	last := dates[len(dates)-1]
	mark, _ := new(big.Rat).SetString(markup)
	flr, _ := new(big.Rat).SetString(floor)
	t := Table{Source: "US Treasury, Treasury Reporting Rates of Exchange", Date: last}
	for _, w := range wanted {
		now := perEuro(last, w.desc)
		if now == nil {
			return Table{}, fmt.Errorf("rates: no %s rate on %s", w.code, last)
		}
		series := make([]*big.Rat, len(dates))
		for i, d := range dates {
			series[i] = perEuro(d, w.desc)
		}
		move := new(big.Rat)
		for i := range series {
			for lag := 1; lag <= quarters && lag <= i; lag++ {
				if series[i] == nil || series[i-lag] == nil {
					continue
				}
				m := new(big.Rat).Quo(series[i], series[i-lag])
				m.Sub(m, big.NewRat(1, 1)).Abs(m)
				if m.Cmp(move) > 0 {
					move = m
				}
			}
		}
		margin := move.Add(move, mark)
		if margin.Cmp(flr) < 0 {
			margin = flr
		}
		t.Currencies = append(t.Currencies, Currency{w.code, w.decimals, now, roundUp(margin, 4)})
	}
	sort.Slice(t.Currencies, func(i, j int) bool { return t.Currencies[i].Code < t.Currencies[j].Code })
	return t, nil
}

func roundUp(x *big.Rat, places int) *big.Rat {
	scale := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil))
	y := new(big.Rat).Mul(x, scale)
	n := new(big.Int).Div(y.Num(), y.Denom())
	if !y.IsInt() {
		n.Add(n, big.NewInt(1))
	}
	return new(big.Rat).Quo(new(big.Rat).SetInt(n), scale)
}

// Marshal writes the table as the data file.
func (t Table) Marshal() ([]byte, error) {
	f := file{Source: t.Source, Date: t.Date}
	for _, c := range t.Currencies {
		f.Currencies = append(f.Currencies, fileItem{c.Code, c.Decimals, c.PerEuro.FloatString(4), c.Margin.FloatString(4)})
	}
	return json.MarshalIndent(f, "", "  ")
}
