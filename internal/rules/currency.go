package rules

import (
	"math/big"
	"slices"
	"strings"
	"sync"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rates"
)

// Original says what a card purchase was paid in. Amount is empty when the
// exact original amount cannot be known.
type Original struct {
	Currency string
	Amount   string // a plain decimal such as "12.30", with the currency's own number of decimals
}

var reference = sync.OnceValue(func() rates.Table {
	t, err := rates.Load()
	if err != nil {
		panic(err)
	}
	return t
})

// OriginalCurrency tells what a purchase was paid in from its euro amount and
// the bank's rate, given as units of the other currency for one euro. The
// euro amount is in cents, rounded up. It names a currency only when the rate
// lies within the margin of exactly one in the packed list, and the amount only
// when exactly one amount fits. ok is false when nothing can be said.
func OriginalCurrency(euro, rate string) (Original, bool) {
	return originalCurrency(reference().Currencies, euro, rate)
}

func originalCurrency(list []rates.Currency, euro, rate string) (Original, bool) {
	return originalIn(list, model.CurrencyOf("EUR"), euro, rate)
}

// originalIn is OriginalCurrency for an account in any currency of the list, whose rate gives units of the
// other currency for one unit of the account's.
func originalIn(list []rates.Currency, base model.Currency, amount, rate string) (Original, bool) {
	r, ok := new(big.Rat).SetString(rate)
	if !ok || r.Sign() <= 0 {
		return Original{}, false
	}
	perEuro, slack := new(big.Rat).Set(r), new(big.Rat)
	if base.Code != "EUR" {
		i := slices.IndexFunc(list, func(c rates.Currency) bool { return c.Code == base.Code })
		if i < 0 {
			return Original{}, false
		}
		perEuro.Mul(perEuro, list[i].PerEuro)
		slack.Set(list[i].Margin)
	}
	var match *rates.Currency
	one := big.NewRat(1, 1)
	for i := range list {
		c := &list[i]
		if c.Code == base.Code {
			continue
		}
		off := new(big.Rat).Quo(perEuro, c.PerEuro)
		off.Sub(off, one).Abs(off)
		if off.Cmp(new(big.Rat).Add(c.Margin, slack)) > 0 {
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
	if amount, ok := exactAmount(amount, rate, base.Decimals, match.Decimals); ok {
		out.Amount = amount
	}
	return out, true
}

// exactAmount finds the one amount, in the smallest unit of a currency with
// the given decimals, that turns into the account's amount at the rate. That
// amount was rounded up to its smallest unit, so the true price lies just
// below it; the rate was rounded to its last digit, so it is known to half a
// unit of it. Ties count as fitting, so an amount is never claimed too early.
func exactAmount(amount, rate string, baseDecimals, decimals int) (string, bool) {
	e, ok := new(big.Rat).SetString(amount)
	unit := new(big.Rat).SetFrac(big.NewInt(1), pow10(baseDecimals))
	if !ok || e.Sign() <= 0 || !new(big.Rat).Quo(e, unit).IsInt() {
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
	eLow := new(big.Rat).Sub(e, unit)

	// n/scale = rate * price, for a price in (eLow, e] and a rate in [rLow, rHigh]
	first := ceil(mul(eLow, rLow, scale))
	last := floor(mul(e, rHigh, scale))
	if new(big.Int).Sub(last, first).Cmp(big.NewInt(0)) != 0 {
		return "", false
	}
	return new(big.Rat).SetFrac(first, pow10(decimals)).FloatString(decimals), true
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
