package rates

import (
	"math/big"
	"strings"
	"testing"
)

func TestRatePackedTableLoads(t *testing.T) {
	tab, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if tab.Source == "" || len(tab.Date) != 10 {
		t.Errorf("source %q, date %q", tab.Source, tab.Date)
	}
	if len(tab.Currencies) < 35 {
		t.Errorf("only %d currencies", len(tab.Currencies))
	}
	seen := map[string]bool{}
	for _, c := range tab.Currencies {
		if seen[c.Code] {
			t.Errorf("%s twice", c.Code)
		}
		seen[c.Code] = true
	}
	for _, code := range []string{"KZT", "USD", "GBP", "JPY"} {
		if !seen[code] {
			t.Errorf("%s missing", code)
		}
	}
}

func rows(date string) []Row {
	r := []Row{
		{"Euro Zone-Euro", "0.5", date},
		{"Kazakhstan-Tenge", "500", date},
		{"Japan-Yen", "150", date},
		{"Brazil-Real", "4", date},
		{"Brazil-Real", "6", date},
		{"Kazakhstan-Tenge", "1", "2000-01-01"},
	}
	for _, w := range wanted {
		switch w.desc {
		case "", euroDesc, "Kazakhstan-Tenge", "Japan-Yen", "Brazil-Real":
		default:
			r = append(r, Row{w.desc, "2", date})
		}
	}
	return r
}

func TestRateBuildDividesByTheEuroRate(t *testing.T) {
	tab, err := Build(rows("2030-03-31"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	dec := map[string]int{}
	for _, c := range tab.Currencies {
		got[c.Code] = c.PerEuro.FloatString(2)
		dec[c.Code] = c.Decimals
	}
	// per dollar 500 and 0.5 euro to the dollar: 1000 per euro; the dollar itself is 2 per euro
	if got["KZT"] != "1000.00" || got["USD"] != "2.00" || got["BRL"] != "10.00" {
		t.Errorf("got %v", got)
	}
	if dec["JPY"] != 0 || dec["KWD"] != 3 || dec["KZT"] != 2 {
		t.Errorf("decimals %v", dec)
	}
	if tab.Date != "2030-03-31" {
		t.Errorf("date %q", tab.Date)
	}
}

func TestRateBuildFailsWhenACurrencyIsMissing(t *testing.T) {
	if _, err := Build(rows("2030-03-31")[:5]); err == nil || !strings.Contains(err.Error(), "no ") {
		t.Errorf("err %v", err)
	}
}

func TestRateMarshalRoundTrips(t *testing.T) {
	tab, err := Build(rows("2030-03-31"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := tab.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	back, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if back.Date != tab.Date || len(back.Currencies) != len(tab.Currencies) {
		t.Errorf("round trip lost data")
	}
}

func TestRateParseRefusesBadEntries(t *testing.T) {
	for _, bad := range []string{
		`{"currencies":[{"code":"X","decimals":2,"per_euro":"0","margin":"0.1"}]}`,
		`{"currencies":[{"code":"X","decimals":9,"per_euro":"1","margin":"0.1"}]}`,
		`{"currencies":[{"code":"X","decimals":2,"per_euro":"x","margin":"0.1"}]}`,
		`{"currencies":[{"code":"X","decimals":2,"per_euro":"1","margin":"0"}]}`,
		`{"currencies":[{"code":"X","decimals":2,"per_euro":"1"}]}`,
	} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestRatePackedMarginsAreSane(t *testing.T) {
	tab, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range tab.Currencies {
		if c.Margin.Cmp(big.NewRat(15, 1000)) < 0 || c.Margin.Cmp(big.NewRat(1, 1)) > 0 {
			t.Errorf("%s margin %v", c.Code, c.Margin.FloatString(4))
		}
	}
}

// history gives KZT 800, 1000 and 1100 per euro over three publications (the
// euro itself at 0.5 to the dollar throughout) and holds JPY still.
func history() []Row {
	var r []Row
	for _, d := range []struct{ date, kzt string }{{"2029-09-30", "400"}, {"2029-12-31", "500"}, {"2030-03-31", "550"}} {
		r = append(r, Row{euroDesc, "0.5", d.date}, Row{"Kazakhstan-Tenge", d.kzt, d.date}, Row{"Japan-Yen", "150", d.date})
	}
	r = append(r, Row{"Brazil-Real", "4", "2030-03-31"})
	return append(r, rows("2030-03-31")[6:]...)
}

func TestRateMarginIsTheLargestMoveOverTheQuartersPlusMarkup(t *testing.T) {
	margins := func(quarters int) map[string]string {
		tab, err := build(history(), quarters)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, c := range tab.Currencies {
			m[c.Code] = c.Margin.FloatString(4)
		}
		return m
	}
	// one quarter: 800 to 1000 is 25%; two quarters: 800 to 1100 is 37.5%
	if m := margins(1); m["KZT"] != "0.2600" {
		t.Errorf("one quarter: %v", m["KZT"])
	}
	if m := margins(2); m["KZT"] != "0.3850" {
		t.Errorf("two quarters: %v", m["KZT"])
	}
	// a currency that did not move gets the floor, not the bare mark-up
	if m := margins(2); m["JPY"] != "0.0150" {
		t.Errorf("floor: %v", m["JPY"])
	}
}
