package rules

import (
	"math/big"
	"testing"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rates"
)

func cur(code string, decimals int, perEuro string) rates.Currency {
	return curMargin(code, decimals, perEuro, "0.07")
}

func curMargin(code string, decimals int, perEuro, margin string) rates.Currency {
	r, _ := new(big.Rat).SetString(perEuro)
	m, _ := new(big.Rat).SetString(margin)
	return rates.Currency{Code: code, Decimals: decimals, PerEuro: r, Margin: m}
}

var euro = model.CurrencyOf("EUR")

var made = []rates.Currency{
	cur("AAA", 2, "0.8"),
	cur("BBB", 0, "60"),
	cur("CCC", 3, "0.05"),
	cur("DDD", 2, "1000"),
	cur("EEE", 2, "1.5"),
	cur("FFF", 2, "1.6"),
}

func TestOriginalCurrencyNamesAmountWhenOneFits(t *testing.T) {
	cases := []struct {
		name, euro, rate string
		want             model.Original
	}{
		{"two decimals", "12.00", "0.8000", model.Original{Currency: "AAA", Amount: "9.60"}},
		{"no decimals", "3.00", "60.0", model.Original{Currency: "BBB", Amount: "180"}},
		{"three decimals", "100.00", "0.05000", model.Original{Currency: "CCC", Amount: "5.000"}},
	}
	for _, c := range cases {
		got, ok := originalIn(made, euro, c.euro, c.rate)
		if !ok || got != c.want {
			t.Errorf("%s: got %+v %v, want %+v", c.name, got, ok, c.want)
		}
	}
}

func TestOriginalCurrencyOnlyCurrencyWhenSeveralAmountsFit(t *testing.T) {
	cases := []struct{ name, euro, rate string }{
		{"a cent is many units", "5.00", "1000.00"},
		{"rate given too coarsely", "10.00", "0.8"},
		{"no decimals, two fit", "3.00", "100.000"},
	}
	for _, c := range cases {
		list := made
		if c.name == "no decimals, two fit" {
			list = []rates.Currency{cur("BBB", 0, "100")}
		}
		got, ok := originalIn(list, euro, c.euro, c.rate)
		if !ok || got.Currency == "" || got.Amount != "" {
			t.Errorf("%s: got %+v %v, want the currency alone", c.name, got, ok)
		}
	}
}

func TestOriginalCurrencyNothingBetweenTwoCurrencies(t *testing.T) {
	// 1.55 is within the drift of both EEE and FFF
	if got, ok := originalIn(made, euro, "10.00", "1.55"); ok {
		t.Errorf("got %+v, want nothing", got)
	}
	// and a rate near none of them
	if got, ok := originalIn(made, euro, "10.00", "7.5"); ok {
		t.Errorf("got %+v, want nothing", got)
	}
}

func TestOriginalCurrencyAllowsDriftButNotMore(t *testing.T) {
	if got, ok := originalIn(made, euro, "10.00", "0.8480"); !ok || got.Currency != "AAA" {
		t.Errorf("6%% above: got %+v %v", got, ok)
	}
	if got, ok := originalIn(made, euro, "10.00", "0.8800"); ok {
		t.Errorf("10%% above: got %+v, want nothing", got)
	}
	if got, ok := originalIn(made, euro, "10.00", "0.7440"); !ok || got.Currency != "AAA" {
		t.Errorf("7%% below: got %+v %v", got, ok)
	}
}

func TestOriginalCurrencyNothingWithoutAUsableRate(t *testing.T) {
	for _, rate := range []string{"", "0", "-1", "abc"} {
		if got, ok := originalIn(made, euro, "10.00", rate); ok {
			t.Errorf("rate %q: got %+v, want nothing", rate, got)
		}
	}
}

func TestOriginalCurrencyKeepsCurrencyWhenEuroIsNotInCents(t *testing.T) {
	got, ok := originalIn(made, euro, "12.005", "0.8000")
	if !ok || got.Currency != "AAA" || got.Amount != "" {
		t.Errorf("got %+v %v, want the currency alone", got, ok)
	}
}

func TestOriginalCurrencyPackedList(t *testing.T) {
	got, ok := originalIn(reference().Currencies, euro, "10.00", "499")
	if !ok || got.Currency != "KZT" || got.Amount != "" {
		t.Errorf("KZT: got %+v %v", got, ok)
	}
	got, ok = originalIn(reference().Currencies, euro, "12.00", "0.8535")
	if !ok || got.Currency != "GBP" || got.Amount != "10.24" {
		t.Errorf("GBP: got %+v %v", got, ok)
	}
}

// At its own reference rate a currency is either named correctly or not at
// all; a pegged or neighbouring currency must never take its place.
func TestOriginalCurrencyNeverNamesAnotherAtReferenceRate(t *testing.T) {
	list := reference().Currencies
	for _, c := range list {
		got, ok := originalIn(list, euro, "10.00", c.PerEuro.FloatString(6))
		if ok && got.Currency != c.Code {
			t.Errorf("%s was named %s", c.Code, got.Currency)
		}
	}
}

func TestOriginalCurrencyNamesDistinctCurrenciesAtReferenceRate(t *testing.T) {
	list := reference().Currencies
	for _, code := range []string{"USD", "GBP", "KZT", "CHF", "JPY", "BRL", "HUF"} {
		for _, c := range list {
			if c.Code != code {
				continue
			}
			if got, ok := originalIn(list, euro, "10.00", c.PerEuro.FloatString(6)); !ok || got.Currency != code {
				t.Errorf("%s: got %+v %v", code, got, ok)
			}
		}
	}
}

// The gulf currencies are pegged within a few per cent of each other, so none can be named.
func TestOriginalCurrencyNothingForCurrenciesThatCannotBeToldApart(t *testing.T) {
	list := reference().Currencies
	for _, code := range []string{"AED", "SAR", "QAR"} {
		for _, c := range list {
			if c.Code != code {
				continue
			}
			if got, ok := originalIn(list, euro, "10.00", c.PerEuro.FloatString(6)); ok {
				t.Errorf("%s was named %+v", code, got)
			}
		}
	}
}

func TestOriginalCurrencyEachCurrencyHasItsOwnMargin(t *testing.T) {
	list := []rates.Currency{
		curMargin("KZT", 2, "500", "0.10"),
		curMargin("PEG", 2, "7.46", "0.015"),
		curMargin("NEAR", 2, "7.70", "0.015"),
	}
	// 6.7% from a volatile reference is named
	if got, ok := originalIn(list, euro, "10.00", "533.5"); !ok || got.Currency != "KZT" {
		t.Errorf("KZT at 6.7%%: got %+v %v", got, ok)
	}
	// the same distance from a tied currency is not
	if got, ok := originalIn(list, euro, "10.00", "7.96"); ok {
		t.Errorf("tied currency at 6.7%%: got %+v", got)
	}
	// 7.50 is within the margin of PEG only; NEAR's own margin does not reach it
	if got, ok := originalIn(list, euro, "10.00", "7.50"); !ok || got.Currency != "PEG" {
		t.Errorf("got %+v %v, want PEG", got, ok)
	}
	// 7.58 is within the margin of both
	if got, ok := originalIn(list, euro, "10.00", "7.58"); ok {
		t.Errorf("got %+v, want nothing", got)
	}
	// a wide margin of one currency spoils a neighbour that is inside it
	wide := []rates.Currency{curMargin("WID", 2, "10", "0.20"), curMargin("TIE", 2, "11", "0.015")}
	if got, ok := originalIn(wide, euro, "10.00", "11"); ok {
		t.Errorf("got %+v, want nothing", got)
	}
}

// The rate was rounded to its last digit, so the true rate may be half a unit
// lower: at 100.00 euro and 0.8000 that adds the amount 79.99 to 80.00.
func TestOriginalCurrencyRateRoundedDownwardsAddsAnAmount(t *testing.T) {
	list := []rates.Currency{cur("AAA", 2, "0.8")}
	if got, ok := originalIn(list, euro, "100.00", "0.8000"); !ok || got.Amount != "" {
		t.Errorf("got %+v %v, want the currency alone", got, ok)
	}
}
