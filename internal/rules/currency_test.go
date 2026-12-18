package rules

import (
	"math/big"
	"testing"

	"github.com/rossetv/budget/internal/rates"
)

func cur(code string, decimals int, perEuro string) rates.Currency {
	r, _ := new(big.Rat).SetString(perEuro)
	return rates.Currency{Code: code, Decimals: decimals, PerEuro: r}
}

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
		want             Original
	}{
		{"two decimals", "12.00", "0.8000", Original{"AAA", "9.60"}},
		{"no decimals", "3.00", "60.0", Original{"BBB", "180"}},
		{"three decimals", "100.00", "0.05000", Original{"CCC", "5.000"}},
	}
	for _, c := range cases {
		got, ok := originalCurrency(made, c.euro, c.rate)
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
		got, ok := originalCurrency(list, c.euro, c.rate)
		if !ok || got.Currency == "" || got.Amount != "" {
			t.Errorf("%s: got %+v %v, want the currency alone", c.name, got, ok)
		}
	}
}

func TestOriginalCurrencyNothingBetweenTwoCurrencies(t *testing.T) {
	// 1.55 is within the drift of both EEE and FFF
	if got, ok := originalCurrency(made, "10.00", "1.55"); ok {
		t.Errorf("got %+v, want nothing", got)
	}
	// and a rate near none of them
	if got, ok := originalCurrency(made, "10.00", "7.5"); ok {
		t.Errorf("got %+v, want nothing", got)
	}
}

func TestOriginalCurrencyAllowsDriftButNotMore(t *testing.T) {
	if got, ok := originalCurrency(made, "10.00", "0.8480"); !ok || got.Currency != "AAA" {
		t.Errorf("6%% above: got %+v %v", got, ok)
	}
	if got, ok := originalCurrency(made, "10.00", "0.8800"); ok {
		t.Errorf("10%% above: got %+v, want nothing", got)
	}
	if got, ok := originalCurrency(made, "10.00", "0.7440"); !ok || got.Currency != "AAA" {
		t.Errorf("7%% below: got %+v %v", got, ok)
	}
}

func TestOriginalCurrencyNothingWithoutAUsableRate(t *testing.T) {
	for _, rate := range []string{"", "0", "-1", "abc"} {
		if got, ok := originalCurrency(made, "10.00", rate); ok {
			t.Errorf("rate %q: got %+v, want nothing", rate, got)
		}
	}
}

func TestOriginalCurrencyKeepsCurrencyWhenEuroIsNotInCents(t *testing.T) {
	got, ok := originalCurrency(made, "12.005", "0.8000")
	if !ok || got.Currency != "AAA" || got.Amount != "" {
		t.Errorf("got %+v %v, want the currency alone", got, ok)
	}
}

func TestOriginalCurrencyPackedList(t *testing.T) {
	got, ok := OriginalCurrency("10.00", "499")
	if !ok || got.Currency != "KZT" || got.Amount != "" {
		t.Errorf("KZT: got %+v %v", got, ok)
	}
	got, ok = OriginalCurrency("12.00", "0.8535")
	if !ok || got.Currency != "GBP" || got.Amount != "10.24" {
		t.Errorf("GBP: got %+v %v", got, ok)
	}
}

// At its own reference rate a currency is either named correctly or not at
// all; a pegged or neighbouring currency must never take its place.
func TestOriginalCurrencyNeverNamesAnotherAtReferenceRate(t *testing.T) {
	list := reference().Currencies
	for _, c := range list {
		got, ok := originalCurrency(list, "10.00", c.PerEuro.FloatString(6))
		if ok && got.Currency != c.Code {
			t.Errorf("%s was named %s", c.Code, got.Currency)
		}
	}
}

func TestOriginalCurrencyNamesDistinctCurrenciesAtReferenceRate(t *testing.T) {
	list := reference().Currencies
	for _, code := range []string{"USD", "GBP", "KZT", "CHF", "JPY", "BRL", "HUF", "CZK"} {
		for _, c := range list {
			if c.Code != code {
				continue
			}
			if got, ok := originalCurrency(list, "10.00", c.PerEuro.FloatString(6)); !ok || got.Currency != code {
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
			if got, ok := originalCurrency(list, "10.00", c.PerEuro.FloatString(6)); ok {
				t.Errorf("%s was named %+v", code, got)
			}
		}
	}
}
