package rules

import (
	"math"
	"math/big"
	"sort"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

const (
	// staleDays is how many days before a payment the latest day rates may be and still name its currency.
	staleDays = 7
	// within is how far, as a share, the bank's rate may lie from a day's rate for the currency to be named.
	within = "0.02"
	// widest is the most amounts a rate may leave open before no amount is named.
	widest = 100000
)

// nameCurrency tells what a payment in euro was made in from the bank's rate, given as units of the other
// currency for one euro. It compares the rate with the latest day rates on or up to a week before the payment
// and names a currency only when exactly one lies within the margin. It returns "" when nothing can be said.
func nameCurrency(days []model.DayRates, day model.Date, rate string) string {
	r, ok := new(big.Rat).SetString(rate)
	if !ok || r.Sign() <= 0 || day == "" {
		return ""
	}
	i := sort.Search(len(days), func(i int) bool { return days[i].Day > day })
	if i == 0 || days[i-1].Day.DaysTo(day) > staleDays {
		return ""
	}
	d := &days[i-1]
	euro := new(big.Rat)
	if euro.SetFloat64(d.PerUnit["EUR"]) == nil || euro.Sign() <= 0 {
		return ""
	}
	margin, _ := new(big.Rat).SetString(within)
	one := big.NewRat(1, 1)
	fits := func(perEuro *big.Rat) bool {
		off := new(big.Rat).Quo(r, perEuro)
		off.Sub(off, one).Abs(off)
		return off.Cmp(margin) <= 0
	}
	// Exact sums cost far more than these, which rule out most currencies first. A number of full precision is
	// out by far less than the margin; a smaller or larger one is left to the exact sums.
	near, _ := r.Float64()
	plain := func(x float64) bool { return x >= 0x1p-1022 && x <= math.MaxFloat64 }
	far := func(perEuro float64) bool {
		off := near / perEuro
		return plain(near) && plain(perEuro) && (off < 0.97 || off > 1.03)
	}
	var found []string
	if fits(euro) {
		found = append(found, "KZT")
	}
	for code, tenge := range d.PerUnit {
		if far(d.PerUnit["EUR"] / tenge) {
			continue
		}
		t := new(big.Rat)
		if code == "XDR" || code == "EUR" || code == "KZT" || t.SetFloat64(tenge) == nil || t.Sign() <= 0 {
			continue
		}
		if fits(new(big.Rat).Quo(euro, t)) {
			found = append(found, code)
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

// roundestAmount finds, in a currency with the given decimals, the amount that turns into the account's amount
// at the rate. That amount was rounded up to the cent, so the price lies just below it; the rate was rounded to
// its last digit, so it is known to half a unit of it. The price lies strictly above the cent below the amount
// and at most at the amount; refund may have been rounded either way, so it lies strictly between the cents
// either side. One fitting amount is exact. Of
// several, the roundest is given and approximate is true; it is "" when none or no single roundest one is.
func roundestAmount(amount, rate string, baseDecimals, decimals int, back bool) (string, bool) {
	first, last, ok := fitting(amount, rate, baseDecimals, decimals, back)
	if !ok {
		return "", false
	}
	format := func(n *big.Int) string {
		return new(big.Rat).SetFrac(n, pow10(decimals)).FloatString(decimals)
	}
	if first.Cmp(last) == 0 {
		return format(first), false
	}
	best, bestScore, tied := int64(0), -1, false
	for o := first.Int64(); o <= last.Int64(); o++ {
		switch s := roundness(o); {
		case s > bestScore:
			best, bestScore, tied = o, s, false
		case s == bestScore:
			tied = true
		}
	}
	if tied {
		return "", false
	}
	return format(big.NewInt(best)), true
}

// fitting gives the first and last amount, in the smallest unit of the currency, that fit. ok is false when none
// does, when the figures are not those of a bank, or when there are too many to weigh.
func fitting(amount, rate string, baseDecimals, decimals int, back bool) (first, last *big.Int, ok bool) {
	e, ok := new(big.Rat).SetString(amount)
	unit := new(big.Rat).SetFrac(big.NewInt(1), pow10(baseDecimals))
	if !ok || e.Sign() <= 0 || !new(big.Rat).Quo(e, unit).IsInt() {
		return nil, nil, false
	}
	r, ok := new(big.Rat).SetString(rate)
	if !ok {
		return nil, nil, false
	}
	half := big.NewRat(1, 2)
	if i := strings.IndexByte(rate, '.'); i >= 0 {
		half.Quo(half, new(big.Rat).SetInt(pow10(len(rate)-i-1)))
	}
	rLow := new(big.Rat).Sub(r, half)
	if rLow.Sign() <= 0 {
		return nil, nil, false
	}
	rHigh := new(big.Rat).Add(r, half)
	scale := new(big.Rat).SetInt(pow10(decimals))
	eLow := new(big.Rat).Sub(e, unit)

	// n/scale = rate * price, for a price in (eLow, e] (refund: (eLow, e+unit)) and a rate in [rLow, rHigh]
	first = floor(mul(eLow, rLow, scale))
	first.Add(first, big.NewInt(1))
	if back {
		last = ceil(mul(new(big.Rat).Add(e, unit), rHigh, scale))
		last.Sub(last, big.NewInt(1))
	} else {
		last = floor(mul(e, rHigh, scale))
	}
	if first.Sign() < 1 {
		return nil, nil, false
	}
	span := new(big.Int).Sub(last, first)
	if span.Sign() < 0 || span.Cmp(big.NewInt(widest)) > 0 || !first.IsInt64() || !last.IsInt64() {
		return nil, nil, false
	}
	return first, last, true
}

// roundness ranks a positive amount by the largest of the steps 1, 5, 10, 50, 100, 500 and so on that divides it.
func roundness(o int64) int {
	score := 0
	for step, five := int64(5), true; o%step == 0 && step > 0; score++ {
		if five {
			step *= 2
		} else {
			step *= 5
		}
		five = !five
	}
	return score
}

func pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

func mul(a, b, c *big.Rat) *big.Rat { return new(big.Rat).Mul(new(big.Rat).Mul(a, b), c) }

func floor(x *big.Rat) *big.Int { return new(big.Int).Div(x.Num(), x.Denom()) }

func ceil(x *big.Rat) *big.Int {
	n := floor(x)
	if !x.IsInt() {
		n.Add(n, big.NewInt(1))
	}
	return n
}
