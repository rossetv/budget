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

// once is what purchases come to as the week page would say it: the account's amounts of one period and rate are
// added up first and translated once. A purchase that was not translated counts as it stands.
func (s *sight) once(ps []model.Purchase) (out model.Cents) {
	type at struct {
		ago  int
		from model.Currency
		rate float64
	}
	sums, lines := map[at]model.Cents{}, map[at]model.RateLine{}
	for _, p := range ps {
		if p.Rate == nil || p.Paid == nil {
			out += p.Amount
			continue
		}
		k := at{max(s.money.rules.Ago(p.Date), 0), p.Rate.From, p.Rate.Rate}
		sums[k] += *p.Paid
		lines[k] = *p.Rate
	}
	for k, sum := range sums {
		line := lines[k]
		mul, _ := multiplier(line) // a purchase has Paid only where its rate is usable
		out += conv{line: &line, mul: mul}.cents(sum)
	}
	return out
}

// addUp puts what rounded rows are short of their total, or over it, into the largest, the first of equals, so
// that they add up to it.
func addUp(total model.Cents, rows []*model.Cents) {
	if len(rows) == 0 {
		return
	}
	largest := rows[0]
	for _, r := range rows {
		total -= *r
		if abs(int64(*r)) > abs(int64(*largest)) {
			largest = r
		}
	}
	*largest += total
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
		now.Balance, now.BudgetLeft, now.Extra = c.cents(n.Balance), c.cents(n.BudgetLeft), c.cents(n.Extra)
		now.Saved, now.NextBudget = c.cents(n.Saved), c.maybe(n.NextBudget)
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
