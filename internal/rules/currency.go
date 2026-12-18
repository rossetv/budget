package rules

import (
	"math/big"
	"strings"
	"sync"

	"github.com/rossetv/budget/internal/rates"
)

// Original says what a card purchase was paid in. Amount is empty when the
// exact original amount cannot be known.
type Original struct {
	Currency string
	Amount   string // a plain decimal such as "12.30", with the currency's own number of decimals
}

// driftPercent is how far a rate may sit from the reference rate of its
// currency: the reference is renewed only every few months.
const driftPercent = 7

var reference = sync.OnceValue(func() rates.Table {
	t, err := rates.Load()
	if err != nil {
		panic(err)
	}
	return t
})

// OriginalCurrency tells what a purchase was paid in from its euro amount and
// the bank's rate, given as units of the other currency for one euro. The
// euro amount is in cents, rounded up. It names a currency only when exactly
// one in the packed list lies within the drift of the rate, and the amount only
// when exactly one amount fits. ok is false when nothing can be said.
func OriginalCurrency(euro, rate string) (Original, bool) {
	return originalCurrency(reference().Currencies, euro, rate)
}

func originalCurrency(list []rates.Currency, euro, rate string) (Original, bool) {
	r, ok := new(big.Rat).SetString(rate)
	if !ok || r.Sign() <= 0 {
		return Original{}, false
	}
	var match *rates.Currency
	lo := big.NewRat(100-driftPercent, 100)
	hi := big.NewRat(100+driftPercent, 100)
	for i := range list {
		c := &list[i]
		ratio := new(big.Rat).Quo(r, c.PerEuro)
		if ratio.Cmp(lo) < 0 || ratio.Cmp(hi) > 0 {
			continue
		}
		if match != nil {
			return Original{}, false
		}
		match = c
	}
	if match == nil {
		return Original{}, false
	}
	out := Original{Currency: match.Code}
	if amount, ok := exactAmount(euro, rate, match.Decimals); ok {
		out.Amount = amount
	}
	return out, true
}

// exactAmount finds the one amount, in the smallest unit of a currency with
// the given decimals, that turns into the euro amount at the rate. The euro
// amount was rounded up to the cent, so the true price lies in (euro-0.01,
// euro]; the rate was rounded to its last digit, so it is known to half a
// unit of it. Ties count as fitting, so an amount is never claimed too early.
func exactAmount(euro, rate string, decimals int) (string, bool) {
	e, ok := new(big.Rat).SetString(euro)
	if !ok || e.Sign() <= 0 || !isCents(e) {
		return "", false
	}
	r, _ := new(big.Rat).SetString(rate)
	half := big.NewRat(1, 2)
	if i := strings.IndexByte(rate, '.'); i >= 0 {
		half.Quo(half, new(big.Rat).SetInt(pow10(len(rate)-i-1)))
	}
	rLow := new(big.Rat).Sub(r, half)
	if rLow.Sign() <= 0 {
		return "", false
	}
	rHigh := new(big.Rat).Add(r, half)
	scale := new(big.Rat).SetInt(pow10(decimals))
	eLow := new(big.Rat).Sub(e, big.NewRat(1, 100))

	// n/scale = rate * price, for a price in (eLow, e] and a rate in [rLow, rHigh]
	first := ceil(mul(eLow, rLow, scale))
	last := floor(mul(e, rHigh, scale))
	if new(big.Int).Sub(last, first).Cmp(big.NewInt(0)) != 0 {
		return "", false
	}
	return new(big.Rat).SetFrac(first, pow10(decimals)).FloatString(decimals), true
}

func isCents(x *big.Rat) bool {
	return new(big.Rat).Mul(x, big.NewRat(100, 1)).IsInt()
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
