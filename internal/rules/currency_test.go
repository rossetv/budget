package rules

import (
	"fmt"
	"math/big"
	"math/rand/v2"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

var euro = model.CurrencyOf("EUR")

// A made-up day: a euro is 502 tenge, 1.07 dollars and 0.85 pounds.
func dayOf(day model.Date) model.DayRates {
	return model.DayRates{Day: day, PerUnit: map[string]float64{"EUR": 502, "USD": 469.158878504672, "GBP": 590.588235294117, "XDR": 650, "AAA": 0}}
}

func purchase(amount model.Cents, rate string, change ...func(*model.Entry)) model.Entry {
	e := model.Entry{Kind: model.EntryCard, Amount: amount, BookingDate: "2026-05-12", Exchange: &model.Exchange{Currency: "EUR", Rate: rate}}
	for _, c := range change {
		c(&e)
	}
	return e
}

func TestAnOriginalIsWorkedOutFromTheBanksRate(t *testing.T) {
	days := []model.DayRates{dayOf("2026-05-11")}
	cases := []struct {
		name string
		e    model.Entry
		want *model.Original
	}{
		{"the roundest of several tenge amounts", purchase(378, "503.40"), &model.Original{Currency: "KZT", Amount: "1900.00", Approximate: true}},
		{"a multiple of five when no hundred fits", purchase(381, "503.40"), &model.Original{Currency: "KZT", Amount: "1915.00", Approximate: true}},
		{"one amount fits", purchase(1856, "1.0778"), &model.Original{Currency: "USD", Amount: "20.00"}},
		{"refund", purchase(378, "503.40", func(e *model.Entry) { e.Credit = true }), &model.Original{Currency: "KZT", Amount: "1900.00", Approximate: true}},
		{"refund rounded either way", purchase(1855, "1.0778", func(e *model.Entry) { e.Credit = true }), &model.Original{Currency: "USD", Amount: "20.00", Approximate: true}},
		{"the lower edge is no fit", purchase(1, "503.40"), &model.Original{Currency: "KZT", Amount: "5.00", Approximate: true}},
		{"a fee inside the amount", purchase(1900, "1.0778", func(e *model.Entry) { e.Exchange.InstructedAmount = "18.56" }), &model.Original{Currency: "USD", Amount: "20.00"}},
		{"a fee and an amount that is no number", purchase(1900, "1.0778", func(e *model.Entry) { e.Exchange.InstructedAmount = "x" }), &model.Original{Currency: "USD"}},
		{"between two currencies", purchase(1000, "0.96"), nil},
		{"near none", purchase(1000, "7.5"), nil},
		{"no usable rate", purchase(1000, "0"), nil},
		{"a rate the other way round", purchase(1000, "1.07", func(e *model.Entry) { e.Exchange.Currency = "USD" }), nil},
		{"the bank's own original", purchase(1000, "1.07", func(e *model.Entry) {
			e.Exchange.InstructedCurrency, e.Exchange.InstructedAmount = "CHF", "9.50"
		}), &model.Original{Currency: "CHF", Amount: "9.50"}},
		{"a payment a week after the day", purchase(1856, "1.0778", func(e *model.Entry) { e.BookingDate = "2026-05-18" }), &model.Original{Currency: "USD", Amount: "20.00"}},
		{"a payment more than a week after", purchase(1856, "1.0778", func(e *model.Entry) { e.BookingDate = "2026-05-19" }), nil},
		{"a payment before the first day", purchase(1856, "1.0778", func(e *model.Entry) { e.BookingDate = "2026-05-10" }), nil},
	}
	for _, c := range cases {
		got := paidIn(c.e, euro, days)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestTheLatestDayOnOrBeforeThePaymentNamesTheCurrency(t *testing.T) {
	older, newer := dayOf("2026-05-05"), dayOf("2026-05-11")
	newer.PerUnit["USD"] = 700 // the dollar is dear on the later day alone
	e := purchase(1856, "1.0778")
	if got := paidIn(e, euro, []model.DayRates{older, newer}); got != nil {
		t.Errorf("got %+v, want the later day to decide", got)
	}
	e.BookingDate = "2026-05-10"
	if got := paidIn(e, euro, []model.DayRates{older, newer}); got == nil || got.Currency != "USD" {
		t.Errorf("got %+v, want the earlier day to decide", got)
	}
}

func TestTheSpecialDrawingRightIsNeverNamed(t *testing.T) {
	day := dayOf("2026-05-11")
	day.PerUnit["XDR"] = day.PerUnit["EUR"] / 1.07
	if got := nameCurrency([]model.DayRates{day}, "2026-05-12", "1.07"); got != "USD" {
		t.Errorf("got %q, want USD", got)
	}
	delete(day.PerUnit, "USD")
	if got := nameCurrency([]model.DayRates{day}, "2026-05-12", "1.07"); got != "" {
		t.Errorf("got %q, want nothing", got)
	}
}

func TestNothingIsNamedWithoutDaysOrAEuroRate(t *testing.T) {
	e := purchase(1856, "1.0778")
	if got := paidIn(e, euro, nil); got != nil {
		t.Errorf("no days: %+v", got)
	}
	day := dayOf("2026-05-11")
	delete(day.PerUnit, "EUR")
	if got := paidIn(e, euro, []model.DayRates{day}); got != nil {
		t.Errorf("no euro rate: %+v", got)
	}
}

func TestAnAccountNotInEuroNamesNothingEvenWithDayRates(t *testing.T) {
	pounds := model.CurrencyOf("GBP")
	e := purchase(1856, "1.0778", func(e *model.Entry) { e.Exchange.Currency = "GBP" })
	if got := paidIn(e, pounds, []model.DayRates{dayOf("2026-05-11")}); got != nil {
		t.Errorf("an account in pounds: %+v", got)
	}
}

func TestWithoutDaysTheBanksOwnOriginalsAreStillShown(t *testing.T) {
	e := purchase(1150, "1.0730", func(e *model.Entry) {
		e.Exchange.InstructedCurrency, e.Exchange.InstructedAmount = "USD", "12.34"
	})
	if got := paidIn(e, euro, nil); got == nil || *got != (model.Original{Currency: "USD", Amount: "12.34"}) {
		t.Errorf("got %+v", got)
	}
}

func TestNoAmountIsNamedWhenNoneOrNoSingleRoundestFits(t *testing.T) {
	cases := []struct {
		name, euro, rate string
		decimals         int
	}{
		{"none fits", "10.00", "0.0100", 0},
		{"two as round as each other", "1.00", "1030", 2},
	}
	for _, c := range cases {
		if got, approx := roundestAmount(c.euro, c.rate, 2, c.decimals, false); got != "" || approx {
			t.Errorf("%s: got %q %v", c.name, got, approx)
		}
	}
}

func TestTheEnumerationIsBounded(t *testing.T) {
	// a rate with no digits after the point is known to half a unit, so a tenge price spans a huge range
	if got, approx := roundestAmount("1.00", "500000", 2, 2, false); got != "" || approx {
		t.Errorf("got %q %v, want none", got, approx)
	}
}

// Whatever it names must turn into the euro amount taken: rounded up to the cent (refund, to either cent), at some rate the bank's digits allow.
func TestAnAmountNamedAlwaysFits(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		cents := model.Cents(1 + rng.IntN(500000))
		rate := big.NewRat(int64(1+rng.IntN(60000)), int64(10+rng.IntN(3))*[]int64{1, 10, 100, 1000}[rng.IntN(4)])
		digits := rng.IntN(5)
		rs := rate.FloatString(digits)
		for _, decimals := range []int{0, 2, 3} {
			back := rng.IntN(2) == 0
			got, _ := roundestAmount(decimal(cents, 2), rs, 2, decimals, back)
			if got == "" {
				continue
			}
			o, _ := new(big.Rat).SetString(got)
			r, _ := new(big.Rat).SetString(rs)
			half := big.NewRat(1, 2)
			half.Quo(half, new(big.Rat).SetInt(pow10(digits)))
			e := new(big.Rat).SetFrac(big.NewInt(int64(cents)), big.NewInt(100))
			// the price in euro is amount / rate, for a rate within half a unit of the digits
			lo := new(big.Rat).Quo(o, new(big.Rat).Add(r, half))
			hi := new(big.Rat).Quo(o, new(big.Rat).Sub(r, half))
			cent := big.NewRat(1, 100)
			above := lo.Cmp(e) > 0
			if back { // refund may have been rounded either way
				above = lo.Cmp(new(big.Rat).Add(e, cent)) >= 0
			}
			if hi.Cmp(new(big.Rat).Sub(e, cent)) <= 0 || above {
				t.Fatalf("%s at %s named for %s euro (refund %v) does not fit", got, rs, e.FloatString(2), back)
			}
		}
	}
}

func TestACurrencyIsNamedUpToTwoInAHundredFromTheBanksRate(t *testing.T) {
	// A euro is 500 tenge and 1.25 francs.
	days := []model.DayRates{{Day: "2026-05-11", PerUnit: map[string]float64{"EUR": 500, "CHF": 400, "AAA": 0, "BBB": -3}}}
	for rate, want := range map[string]string{
		"1.225": "CHF", "1.275": "CHF", "1.2249999999999999999": "", "1.2750000000000000001": "",
		"490": "KZT", "510": "KZT", "489.99999999999999999": "", "510.00000000000000001": "",
		"0": "", "1e-400": "", "1e400": "",
	} {
		if got := nameCurrency(days, "2026-05-12", rate); got != want {
			t.Errorf("rate %s: named %q, want %q", rate, got, want)
		}
	}
	for _, euroRate := range []float64{0, -500} {
		days[0].PerUnit["EUR"] = euroRate
		if got := nameCurrency(days, "2026-05-12", "1.25"); got != "" {
			t.Errorf("a euro of %v tenge names %q", euroRate, got)
		}
	}
	// A rate beyond what a plain number holds is still weighed exactly.
	tiny := []model.DayRates{{Day: "2026-05-11", PerUnit: map[string]float64{"EUR": 1e-100, "CHF": 1.3477e223}}}
	if got := nameCurrency(tiny, "2026-05-12", "7.3e-324"); got != "CHF" {
		t.Errorf("named %q, want CHF", got)
	}
}

func TestCurrenciesFarFromTheBanksRateCostLittle(t *testing.T) {
	day := model.DayRates{Day: "2026-05-11", PerUnit: map[string]float64{"EUR": 500, "CHF": 400}}
	one := testing.AllocsPerRun(10, func() { nameCurrency([]model.DayRates{day}, "2026-05-12", "1.25") })
	for i := range 40 {
		day.PerUnit[fmt.Sprintf("X%02d", i)] = float64(i + 1)
	}
	if many := testing.AllocsPerRun(10, func() { nameCurrency([]model.DayRates{day}, "2026-05-12", "1.25") }); many > one+10 {
		t.Errorf("%v allocations with 40 currencies far from the rate, %v without them", many, one)
	}
}
