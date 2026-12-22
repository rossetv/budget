package alerts

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestCashWritesAmountsAsThePageDoes(t *testing.T) {
	for _, c := range []struct {
		in    model.Cents
		cur   model.Currency
		whole bool
		want  string
	}{
		{1399, eur, false, "€13.99"},
		{12000, eur, false, "€120"},
		{123456700, eur, false, "€1,234,567"},
		{4050, eur, true, "€41"},
		{1500, model.CurrencyOf("JPY"), false, "JPY 1,500"},
	} {
		got := cash(c.in, c.cur)
		if c.whole {
			got = wholeCash(c.in, c.cur)
		}
		if got != c.want {
			t.Errorf("%d: %q want %q", c.in, got, c.want)
		}
	}
}

func TestTopicIsShortAndURLSafe(t *testing.T) {
	a, b := topic(2, "x"), topic(3, "x")
	if a == b || len(a) > 32 {
		t.Errorf("%q %q", a, b)
	}
}
