package view

import (
	"context"
	"errors"
	"math/big"
	"strconv"

	"github.com/rossetv/budget/internal/model"
)

// oldRate is how many days older than the day it stands for a rate must be for the page to name its day.
const oldRate = 3

// conv translates finished amounts, each on its own, at one rate. Nothing is worked out from what it gives.
type conv struct {
	line *model.RateLine // null when there is nothing to translate; with Why set, the amounts stay as they are
	mul  *big.Rat        // what a Cents of the account's currency is multiplied by; nil when amounts stay
}

// wanted gives the currency this person chose, when it is not the account's own.
func (s *sight) wanted() (string, bool) {
	own := s.money.rules.Currency().Code
	return s.me.Currency, s.me.Currency != "" && own != "" && s.me.Currency != own
}

// conversion gives the translation for amounts that stand for day. Only ErrNoRate and its likes are
// answered with the account's currency: another error from the rates is the app's own.
func (s *sight) conversion(ctx context.Context, day model.Date) (conv, error) {
	to, ok := s.wanted()
	if !ok {
		return conv{}, nil
	}
	from, shown := s.money.rules.Currency(), model.Shown(to)
	line := &model.RateLine{From: from, To: shown}
	if s.rates == nil {
		line.Why = model.RateNone
		return conv{line: line}, nil
	}
	r, err := s.rates.Rate(ctx, from.Code, to, day)
	if errors.Is(err, model.ErrNoRate) {
		line.Why = model.RateNone
		return conv{line: line}, nil
	}
	if err != nil {
		return conv{}, err
	}
	rate, ok := new(big.Rat).SetString(strconv.FormatFloat(r.Value, 'f', -1, 64))
	if !ok || rate.Sign() <= 0 {
		line.Why = model.RateNone
		return conv{line: line}, nil
	}
	line.Rate = r.Value
	if r.Day.DaysTo(day) > oldRate {
		line.Day = r.Day
	}
	scale := new(big.Rat).SetFrac(pow10(shown.Decimals), pow10(from.Decimals))
	return conv{line: line, mul: rate.Mul(rate, scale)}, nil
}

func pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

func (c conv) active() bool { return c.mul != nil }

// currency is the currency of the amounts it gives, for one that is given the account's.
func (c conv) currency(own model.Currency) model.Currency {
	if c.active() {
		return c.line.To
	}
	return own
}

// cents translates one amount, rounding half away from zero.
func (c conv) cents(a model.Cents) model.Cents {
	if !c.active() {
		return a
	}
	x := new(big.Rat).Mul(new(big.Rat).SetInt64(int64(a)), c.mul)
	n, d := new(big.Int).Abs(x.Num()), x.Denom()
	n.Lsh(n, 1).Add(n, d)
	n.Div(n, new(big.Int).Lsh(d, 1))
	if x.Sign() < 0 {
		n.Neg(n)
	}
	return model.Cents(n.Int64())
}

// told translates an amount that was typed, or is read beside one. Where a cent of the account's currency is worth
// two or more of the smallest units of the person's, as in tenge, 120,000 typed would come back as 120,002: it
// is told as the roundest figure, up to the nearest ten, or hundred for a cent worth more than ten, that is within
// half a cent of it, unless that would make it nothing.
func (c conv) told(a model.Cents) model.Cents {
	t := c.cents(a)
	if !c.active() || c.mul.Cmp(big.NewRat(2, 1)) < 0 {
		return t
	}
	grain := model.Cents(10)
	for c.mul.Cmp(big.NewRat(int64(grain), 1)) > 0 {
		grain *= 10
	}
	for ; grain >= 10; grain /= 10 {
		half := grain / 2
		if t < 0 {
			half = -half
		}
		near := (t + half) / grain * grain
		// Both t and the half cent are of rounded figures, so one unit more is allowed.
		if off := max(near-t, t-near); near != 0 && big.NewRat(2*int64(off)-1, 1).Cmp(c.mul) <= 0 {
			return near
		}
	}
	return t
}

func (c conv) maybeTold(a *model.Cents) *model.Cents {
	if a == nil || !c.active() {
		return a
	}
	t := c.told(*a)
	return &t
}

func (c conv) maybe(a *model.Cents) *model.Cents {
	if a == nil || !c.active() {
		return a
	}
	t := c.cents(*a)
	return &t
}

// purchase translates one purchase, whose own amount is kept in Paid. Its details keep the bank's Original.
func (c conv) purchase(p model.Purchase) model.Purchase {
	if !c.active() {
		return p
	}
	paid := p.Amount
	p.Amount, p.Paid = c.cents(paid), &paid
	return p
}

// balance translates the balance and its parts. One part is what the others leave of the balance as they show, so
// that they add up to it: Extra, or where there is none what is left of the budget, or with nothing left what is
// pending.
func (c conv) balance(n model.Now) model.Now {
	out := n
	out.Balance, out.BudgetLeft = c.cents(n.Balance), c.cents(n.BudgetLeft)
	out.Saved, out.Pending = c.cents(n.Saved), c.cents(n.Pending)
	switch {
	case n.Extra != 0:
		out.Extra = out.Balance - out.BudgetLeft - out.Saved - out.Pending
	case n.BudgetLeft != 0:
		out.Extra, out.BudgetLeft = 0, out.Balance-out.Saved-out.Pending
	case n.Pending != 0:
		out.Extra, out.Pending = 0, out.Balance-out.Saved
	default:
		out.Extra = 0
	}
	return out
}

// figures gives the period's figures translated, as new ones: the given ones are left as they are.
func (c conv) figures(f *model.PeriodFigures) *model.PeriodFigures {
	if f == nil || !c.active() {
		return f
	}
	out := *f
	out.Budget, out.Spent, out.LeftOver = c.maybe(f.Budget), c.cents(f.Spent), c.maybe(f.LeftOver)
	out.Saving = c.cents(f.Saving)
	if n := f.Now; n != nil {
		now := *n
		now = c.balance(now)
		now.NextBudget = c.maybe(n.NextBudget)
		if n.Expected != nil {
			expected := *n.Expected
			expected.Amount = c.cents(expected.Amount)
			now.Expected = &expected
		}
		if n.Pace != nil {
			pace := *n.Pace
			pace.Amount = c.cents(pace.Amount)
			now.Pace = &pace
		}
		out.Now = &now
	}
	out.Days = make([]model.Day, len(f.Days))
	for i, d := range f.Days {
		d.Total = c.cents(d.Total)
		d.Purchases = make([]model.Purchase, len(f.Days[i].Purchases))
		for j, p := range f.Days[i].Purchases {
			d.Purchases[j] = c.purchase(p)
		}
		out.Days[i] = d
	}
	return &out
}

// stands is the day the rate of the period that holds ago stands for: today for the current one, its last day
// for a finished one.
func (s *sight) stands(ago int, last model.Date) model.Date {
	if ago <= 0 || last == "" {
		return s.money.rules.Today()
	}
	return last
}

// rateDay is the day whose rate a row of this date is translated at: its period's, or its own when it is
// older than the budget's first period, since today's would move the past.
func (s *sight) rateDay(d model.Date) model.Date {
	ago := max(s.money.rules.Ago(d), 0)
	if ago > s.money.rules.Oldest() {
		return d
	}
	return s.stands(ago, s.money.rules.Frame(ago).Last)
}
