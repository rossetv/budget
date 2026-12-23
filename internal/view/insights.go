package view

import (
	"context"
	"math/big"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// glanceWeeks bounds how far back a run of weeks under budget is looked for.
const glanceWeeks = 1000

// Insights gives the overview of the current week or month as one person may see it. Each day counts at its
// share of the budget of the period it falls in, by that budget's own length: a seventh of a week, one day of a
// month. A week's budget is the sum of its days', and days after the current period count at its budget.
func (v *View) Insights(ctx context.Context, p model.Person, rng model.InsightsRange) (model.Insights, error) {
	if rng != model.InsightsWeek && rng != model.InsightsMonth {
		return model.Insights{}, model.ErrInsightsRange
	}
	s, err := v.look(ctx, p)
	if err != nil {
		return model.Insights{}, err
	}
	g := s.glance()
	today := g.today
	monday := today.AddDays(-glanceWeekday(today))
	out := model.Insights{Range: rng, Today: today, Currency: s.money.rules.Currency(), Unit: model.Daily, Buckets: []model.InsightsBucket{}}
	if rng == model.InsightsWeek {
		out.Period = model.InsightsSpan{First: monday, Last: monday.AddDays(6)}
	} else {
		out.Period, out.Unit = glanceMonth(today), model.Weekly
	}
	recap := recapOf(today)
	if out.Rate, err = g.translation(ctx, pageSpans(today)...); err != nil {
		return model.Insights{}, err
	}
	if g.shown {
		out.Currency = out.Rate.To
	}

	out.Hero = g.hero(out.Period, out.Unit)
	out.Line = g.line(out.Unit)
	if out.Unit == model.Daily {
		for d := out.Period.First; d <= out.Period.Last; d = d.AddDays(1) {
			out.Buckets = append(out.Buckets, g.bucket(d, d))
		}
	} else {
		for w := out.Period.First.AddDays(-glanceWeekday(out.Period.First)); w <= out.Period.Last; w = w.AddDays(7) {
			out.Buckets = append(out.Buckets, g.bucket(max(w, out.Period.First), min(w.AddDays(6), out.Period.Last)))
		}
	}
	if g.visible(recap.First) && !s.currentOnly() {
		out.Recap = g.recap(recap)
		out.Streak = g.streak(recap.First)
	}
	return out, nil
}

// pageSpans are the days whose rates decide whether the pages of Insights are translated: those of both ranges
// and of the recap, so that every page and every day sheet is in the same currency whichever range is read.
func pageSpans(today model.Date) []model.InsightsSpan {
	monday := today.AddDays(-glanceWeekday(today))
	return []model.InsightsSpan{{First: monday, Last: monday.AddDays(6)}, glanceMonth(today), recapOf(today)}
}

// currentOnly says the person may see the current period only, who are given no recap, streak, trend or change
// whatever the rhythm of the budget. A look-back that is not known counts as the shortest, as firstDay has it.
func (s *sight) currentOnly() bool {
	switch s.me.LookBack {
	case model.LookBackMonth, model.LookBackQuarter, model.LookBackYear, model.LookBackEverything:
		return false
	}
	return true
}

// recapOf is the week before the one that holds today.
func recapOf(today model.Date) model.InsightsSpan {
	monday := today.AddDays(-glanceWeekday(today))
	return model.InsightsSpan{First: monday.AddDays(-7), Last: monday.AddDays(-1)}
}

// glance works the overview out from what one person may see. Of the rules' periods it reads only the budget
// and the days: their spent sums everything stored, whatever the person's limit.
type glance struct {
	s       *sight
	today   model.Date
	from    model.Date                 // the first day the person may see; empty for any
	oldest  model.Date                 // the first day of the oldest period
	spent   map[model.Date]model.Cents // of the days the person may see only
	periods map[int]model.PeriodSum
	rates   map[model.Date]conv // by the day the rate stands for
	shown   bool                // amounts are translated into the person's currency
}

func (s *sight) glance() *glance {
	r := s.money.rules
	g := &glance{s: s, today: r.Today(), from: s.money.from(), spent: map[model.Date]model.Cents{},
		periods: map[int]model.PeriodSum{}, rates: map[model.Date]conv{}}
	g.oldest = g.period(r.Oldest()).First
	for _, b := range s.money.spending() {
		g.spent[b.Day()] += b.Spent()
	}
	return g
}

func (g *glance) visible(d model.Date) bool { return g.from == "" || d >= g.from }

func (g *glance) period(ago int) model.PeriodSum {
	p, ok := g.periods[ago]
	if !ok {
		p = g.s.money.rules.Frame(ago)
		g.periods[ago] = p
	}
	return p
}

// periodOf gives the ago of the period whose budget a day counts at: the current one for a day after it, and
// one past the oldest, whose period is empty, for a day before it.
func (g *glance) periodOf(d model.Date) int { return max(g.s.money.rules.Ago(d), 0) }

// share is a day's part of its period's budget, in the account's cents; nil when the day has none.
func (g *glance) share(d model.Date) *big.Rat {
	ago := g.periodOf(d)
	p := g.period(ago)
	if p.Budget == nil {
		return nil
	}
	return big.NewRat(int64(*p.Budget), int64(g.s.money.rules.Length(ago)))
}

// translation finds the rate of every period the visible days of the page fall in, as translate does: when any
// has none, every amount stays in the account's currency.
func (g *glance) translation(ctx context.Context, spans ...model.InsightsSpan) (*model.RateLine, error) {
	if _, ok := g.s.wanted(); !ok {
		return nil, nil
	}
	today, err := g.s.conversion(ctx, g.today)
	if err != nil || !today.active() {
		return today.line, err
	}
	for _, sp := range spans {
		for d := max(sp.First, g.from); d <= sp.Last; d = d.AddDays(1) {
			day := g.rateDay(d)
			c, seen := g.rates[day]
			if !seen {
				if c, err = g.s.conversion(ctx, day); err != nil {
					return nil, err
				}
				g.rates[day] = c
			}
			if !c.active() {
				return c.line, nil
			}
		}
	}
	g.rates[g.today], g.shown = today, true
	return today.line, nil
}

// rateOf gives the translation of the period a day falls in, asking for each rate once.
func (g *glance) rateOf(ctx context.Context, d model.Date) (conv, error) {
	day := g.rateDay(d)
	c, seen := g.rates[day]
	if !seen {
		var err error
		if c, err = g.s.conversion(ctx, day); err != nil {
			return conv{}, err
		}
		g.rates[day] = c
	}
	return c, nil
}

func (g *glance) rateDay(d model.Date) model.Date {
	ago := g.periodOf(d)
	return g.s.stands(ago, g.period(ago).Last)
}

// figure is an amount in the account's cents, which the states are judged by, and as shown to the person.
type figure struct{ own, shown big.Rat }

// add has a rate only for the days translation was asked about; the streak, which reaches further back, reads
// the account's amounts alone.
func (g *glance) add(f *figure, d model.Date, x *big.Rat) {
	f.own.Add(&f.own, x)
	if !g.shown {
		f.shown.Add(&f.shown, x)
	} else if c, ok := g.rates[g.rateDay(d)]; ok {
		f.shown.Add(&f.shown, new(big.Rat).Mul(x, c.mul))
	}
}

func (f *figure) minus(o *figure) *figure {
	out := &figure{}
	out.own.Sub(&f.own, &o.own)
	out.shown.Sub(&f.shown, &o.shown)
	return out
}

func (f *figure) times(n, d int64) *figure {
	k := big.NewRat(n, d)
	out := &figure{}
	out.own.Mul(&f.own, k)
	out.shown.Mul(&f.shown, k)
	return out
}

// over judges what the person is shown, so that a figure is over exactly when what they see says so.
func (f *figure) over(budget *figure) bool { return budget != nil && f.shown.Cmp(&budget.shown) > 0 }

// overOwn judges in the account's cents, for the weeks of the streak, which have no rates.
func (f *figure) overOwn(budget *figure) bool { return budget != nil && f.own.Cmp(&budget.own) > 0 }

// amount rounds half away from zero.
func (g *glance) amount(f *figure) *model.InsightsAmount {
	if f == nil {
		return nil
	}
	n, d := new(big.Int).Abs(f.shown.Num()), f.shown.Denom()
	n.Lsh(n, 1).Add(n, d)
	n.Div(n, new(big.Int).Lsh(d, 1))
	if f.shown.Sign() < 0 {
		n.Neg(n)
	}
	return &model.InsightsAmount{Amount: model.Cents(n.Int64()), Exact: !g.shown && f.shown.IsInt()}
}

// tally adds up the days from first to last: what was spent, and the budget of all
// of them, nil where any day has none.
func (g *glance) tally(first, last model.Date) (*figure, *figure) {
	spent, budget := &figure{}, &figure{}
	for d := first; d <= last; d = d.AddDays(1) {
		g.add(spent, d, new(big.Rat).SetInt64(int64(g.spent[d])))
		if share := g.share(d); share != nil && budget != nil {
			g.add(budget, d, share)
		} else {
			budget = nil
		}
	}
	return spent, budget
}

func (g *glance) bucket(first, last model.Date) model.InsightsBucket {
	b := model.InsightsBucket{InsightsSpan: model.InsightsSpan{First: first, Last: last}}
	spent, budget := g.tally(first, last)
	switch {
	case first > g.today:
		b.State, b.Budget = model.BucketFuture, g.amount(budget)
		return b
	case !g.visible(first):
		b.State = model.BucketHidden
		return b
	case last >= g.today:
		b.State = model.BucketCurrent
	case budget == nil:
		b.State = model.BucketDone
	case spent.over(budget):
		b.State = model.BucketOver
	default:
		b.State = model.BucketUnder
	}
	b.Spent, b.Budget = g.amount(spent), g.amount(budget)
	if spent.over(budget) {
		b.Over = g.amount(spent.minus(budget))
		b.Over.Amount = max(b.Over.Amount, 1) // rounding must not make an over week look level
	}
	return b
}

func (g *glance) hero(rng model.InsightsSpan, unit model.Length) model.InsightsHero {
	spent, budget := g.tally(rng.First, rng.Last)
	h := model.InsightsHero{Spent: *g.amount(spent), Hidden: !g.visible(rng.First)}
	// The budget of days hidden from the person would tell whether anything is stored there.
	if budget != nil && !h.Hidden {
		h.Budget, h.LeftOver = g.amount(budget), g.amount(budget.minus(spent))
	}
	first, last := rng.First, min(rng.Last, g.today)
	if g.from > first {
		first = g.from
	}
	if first <= last {
		per := int64(1)
		if unit == model.Weekly {
			per = 7
		}
		h.Average = g.amount(spent.times(per, int64(first.DaysTo(last))+1))
	}
	return h
}

// line is today's share of the budget, for a day or for seven.
func (g *glance) line(unit model.Length) *model.InsightsAmount {
	share := g.share(g.today)
	if share == nil {
		return nil
	}
	if unit == model.Weekly {
		share.Mul(share, big.NewRat(7, 1))
	}
	f := &figure{}
	g.add(f, g.today, share)
	return g.amount(f)
}

func (g *glance) recap(week model.InsightsSpan) *model.InsightsRecap {
	spent, budget := g.tally(week.First, week.Last)
	r := &model.InsightsRecap{InsightsSpan: week, Spent: *g.amount(spent), Budget: g.amount(budget)}
	if budget != nil {
		r.LeftOver = g.amount(budget.minus(spent))
	}
	for d := week.First; d <= week.Last; d = d.AddDays(1) {
		r.Days = append(r.Days, g.bucket(d, d))
	}
	return r
}

// streak counts back from the week that begins on monday. It stops at a week the person may not see all of, one
// before the oldest period, and one without a budget on every day: there the history it may count ends. The run
// is an edge for a person with a look-back limit when no week of it was over budget and it ran into the limit or
// the start of the history, whether or not anything is stored before the limit: the page must not tell.
func (g *glance) streak(monday model.Date) *model.InsightsStreak {
	var runs []int // newest first; the last one is cut where the history ends
	n, ended := 0, false
	for weeks := 0; weeks < glanceWeeks; weeks, monday = weeks+1, monday.AddDays(-7) {
		if !g.visible(monday) || monday < g.oldest {
			ended = true
			break
		}
		spent, budget := g.tally(monday, monday.AddDays(6))
		if budget == nil {
			break
		}
		if spent.overOwn(budget) {
			runs = append(runs, n)
			n = 0
		} else {
			n++
		}
	}
	runs = append(runs, n)
	if len(runs) == 1 && n == 0 {
		return nil // not even the last week could be counted
	}
	s := &model.InsightsStreak{Weeks: runs[0], Edge: ended && len(runs) == 1 && g.s.money.since != ""}
	s.Best = !s.Edge && s.Weeks > 0 && len(runs) > 1 && s.Weeks > slices.Max(runs[1:])
	return s
}

func glanceWeekday(d model.Date) int { return (int(d.Weekday()) + 6) % 7 }

func glanceMonth(d model.Date) model.InsightsSpan {
	t, _ := time.Parse(time.DateOnly, string(d))
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	return model.InsightsSpan{First: model.DateOf(first), Last: model.DateOf(first.AddDate(0, 1, -1))}
}
