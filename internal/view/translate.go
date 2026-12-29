package view

import (
	"cmp"
	"context"
	"errors"
	"math/big"
	"slices"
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
	line.Rate = r.Value
	mul, ok := multiplier(*line)
	if !ok {
		line.Rate, line.Why = 0, model.RateNone
		return conv{line: line}, nil
	}
	if r.Day.DaysTo(day) > oldRate {
		line.Day = r.Day
	}
	return conv{line: line, mul: mul}, nil
}

// multiplier is what a Cents of the line's From is multiplied by to give one of its To; false for no usable rate.
func multiplier(line model.RateLine) (*big.Rat, bool) {
	rate, ok := new(big.Rat).SetString(strconv.FormatFloat(line.Rate, 'f', -1, 64))
	if !ok || rate.Sign() <= 0 {
		return nil, false
	}
	return rate.Mul(rate, new(big.Rat).SetFrac(pow10(line.To.Decimals), pow10(line.From.Decimals))), true
}

// Translated is a, an amount in own, in the line's To, rounded as on every page; false when line does not
// translate from own.
func Translated(line *model.RateLine, own model.Currency, a model.Cents) (model.Cents, bool) {
	if line == nil || line.Why != "" || line.From.Code != own.Code {
		return 0, false
	}
	mul, ok := multiplier(*line)
	if !ok {
		return 0, false
	}
	return conv{mul: mul}.cents(a), true
}

// once is what purchases come to, translated once: each at its own period's rate, rounded only at the end, as
// the overview adds up its total. A purchase that was not translated counts as it stands.
func (s *sight) once(ps []model.Purchase) model.Cents {
	total, sums := new(big.Rat), map[model.RateLine]model.Cents{}
	for _, p := range ps {
		if p.Rate == nil || p.Paid == nil {
			total.Add(total, conv{}.exact(p.Amount))
			continue
		}
		sums[*p.Rate] += *p.Paid
	}
	for line, sum := range sums {
		mul, _ := multiplier(line) // a purchase has Paid only where its rate is usable
		total.Add(total, conv{mul: mul}.exact(sum))
	}
	return round(total)
}

// addUp hands out what rounded rows are short of their total, or over it, one unit each to the largest, so that
// they add up to it. The first of equals goes first: rows given in the order of their names settle alike everywhere.
// The lone rows, those of a single purchase, move only after the rest, so that each reads as its purchase does.
func addUp(total model.Cents, rows []*model.Cents, lone ...*model.Cents) {
	if len(rows) == 0 {
		return
	}
	for _, r := range rows {
		total -= *r
	}
	largest := slices.Clone(rows)
	last := map[*model.Cents]int{}
	for _, r := range lone {
		last[r] = 1
	}
	slices.SortStableFunc(largest, func(a, b *model.Cents) int {
		return cmp.Or(cmp.Compare(last[a], last[b]), cmp.Compare(abs(int64(*b)), abs(int64(*a))))
	})
	unit := model.Cents(cmp.Compare(total, 0))
	for i := 0; total != 0; i, total = i+1, total-unit {
		*largest[i%len(largest)] += unit
	}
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
	return round(c.exact(a))
}

// exact translates one amount without rounding it, for one that is part of a total.
func (c conv) exact(a model.Cents) *big.Rat {
	x := new(big.Rat).SetInt64(int64(a))
	if c.active() {
		x.Mul(x, c.mul)
	}
	return x
}

// round rounds half away from zero.
func round(x *big.Rat) model.Cents {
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
	var whole model.Cents
	var rows, lone []*model.Cents
	for i, d := range f.Days {
		whole += d.Total
		d.Total = c.cents(d.Total)
		d.Purchases = make([]model.Purchase, len(f.Days[i].Purchases))
		for j, p := range f.Days[i].Purchases {
			d.Purchases[j] = c.purchase(p)
		}
		out.Days[i] = d
		rows = append(rows, &out.Days[i].Total)
		if len(d.Purchases) == 1 {
			lone = append(lone, &out.Days[i].Total)
		}
	}
	// The days add up to what was spent, where they do in the account's currency.
	if whole == f.Spent {
		addUp(out.Spent, rows, lone...)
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
// older than the budget's first period, since today's would move the past, or than the look-back, since the
// period would tell that something is stored there.
func (s *sight) rateDay(d model.Date) model.Date {
	ago := max(s.money.rules.Ago(d), 0)
	if ago > s.money.rules.Oldest() || d < s.money.since {
		return d
	}
	return s.stands(ago, s.money.rules.Frame(ago).Last)
}
