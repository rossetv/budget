package view

import (
	"context"
	"math/big"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// glanceWeeks bounds how far back a run of weeks under budget is looked for.
const glanceWeeks = 1000

// Insights gives the current week or month as one person may see it: how it stands against the budget, and where
// the money went. Each day counts at its share of the budget of the period it falls in (see weekOf); a week's
// budget is the sum of its days'. With a weekly budget the week's figures are the week page's own.
func (v *View) Insights(ctx context.Context, p model.Person, rng model.InsightsRange) (model.Insights, error) {
	g, rate, err := v.glanceAt(ctx, p, rng)
	if err != nil {
		return model.Insights{}, err
	}
	s, today := g.s, g.today
	out := model.Insights{Range: rng, Period: g.span(rng), Today: today, Currency: g.currency(rate), Rate: rate,
		Unit: model.Daily, Buckets: []model.InsightsBucket{}}
	if rng == model.InsightsWeek {
		for d := out.Period.First; d <= out.Period.Last; d = d.AddDays(1) {
			out.Buckets = append(out.Buckets, g.bucket(d, d))
		}
	} else {
		out.Unit = model.Weekly
		for _, w := range g.weeksIn(out.Period) {
			out.Buckets = append(out.Buckets, g.bucket(w.First, w.Last))
		}
	}
	if out.Hero, err = g.card(ctx, rng, out.Unit); err != nil {
		return model.Insights{}, err
	}
	out.Line = g.line(out.Unit)

	recap := g.week(g.week(today).First.AddDays(-1))
	if g.visible(recap.First) && !s.currentOnly() {
		if g.recapped(recap) {
			if out.Recap, err = g.recap(ctx, recap, rate); err != nil {
				return model.Insights{}, err
			}
		}
		out.Streak = g.streak(recap.First)
		// The first day of the look-back itself: that of its oldest period would depend on what is stored.
		out.StreakByLookBack = firstDay(p.LookBack, today) > s.money.track
	}

	in, err := g.lists(ctx, rng, rate)
	if err != nil {
		return model.Insights{}, err
	}
	out.Total, out.Exact, out.Compared = in.total(), in.exact, in.compared()
	out.Categories, out.Places = in.top()
	return out, nil
}

// glanceAt looks once and settles the currency of a range: the person's when every day of it that they may see
// has a rate, which for a budget week is today's alone.
func (v *View) glanceAt(ctx context.Context, p model.Person, rng model.InsightsRange) (*glance, *model.RateLine, error) {
	if rng != model.InsightsWeek && rng != model.InsightsMonth {
		return nil, nil, model.ErrInsightsRange
	}
	s, err := v.look(ctx, p)
	if err != nil {
		return nil, nil, err
	}
	g := s.glance()
	rate, err := g.translation(ctx, g.span(rng))
	return g, rate, err
}

// currency is that of the amounts the glance gives.
func (g *glance) currency(rate *model.RateLine) model.Currency {
	if g.shown {
		return rate.To
	}
	return g.s.money.rules.Currency()
}

// card is how a range stands, as the card of the overview says it.
func (g *glance) card(ctx context.Context, rng model.InsightsRange, unit model.Length) (model.InsightsHero, error) {
	h := g.hero(g.span(rng), unit)
	// An account that counts and has given no balance leaves the week page without figures to agree with.
	p := g.period(0)
	same := rng == model.InsightsWeek && g.weekly != "" ||
		rng == model.InsightsMonth && !h.Hidden && monthOf(g.today) == model.InsightsSpan{First: p.First, Last: p.Last}
	if same && g.s.inFigures() {
		if err := g.weekPage(ctx, &h); err != nil {
			return model.InsightsHero{}, err
		}
	}
	return h, nil
}

// weekPage takes what was spent, the budget and what is left from the very figures of the week page, so that
// translation and rounding agree with it.
func (g *glance) weekPage(ctx context.Context, h *model.InsightsHero) error {
	sum, err := g.s.money.period(0)
	if err != nil {
		return err
	}
	var c conv
	if g.shown {
		if c, err = g.rateOf(ctx, g.today); err != nil {
			return err
		}
	}
	f := c.figures(g.s.figures(sum))
	amount := func(a model.Cents) *model.InsightsAmount { return &model.InsightsAmount{Amount: a, Exact: !g.shown} }
	h.Spent, h.Budget, h.LeftOver, h.Over = *amount(f.Spent), nil, nil, nil
	if f.Budget != nil {
		h.Budget, h.LeftOver = amount(*f.Budget), amount(f.Now.BudgetLeft)
		if f.Spent > *f.Budget {
			h.Over = amount(f.Spent - *f.Budget)
		}
	}
	return nil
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

// glance works the overview out from what one person may see. Of the rules' periods it reads only the budget
// and the days: their spent sums everything stored, whatever the person's limit.
type glance struct {
	s       *sight
	today   model.Date
	from    model.Date                 // the first day the person may see; empty for any
	oldest  model.Date                 // the first day of the oldest period
	spent   map[model.Date]model.Cents // of the days the person may see only
	periods map[int]model.PeriodSum
	weekly  model.Date            // see budgetWeeks
	ahead   []model.PlannedPeriod // the planned periods, as far as they were asked for
	rates   map[model.Date]conv   // by the day the rate stands for
	shown   bool                  // amounts are translated into the person's currency
}

func (s *sight) glance() *glance {
	r := s.money.rules
	g := &glance{s: s, today: r.Today(), from: s.money.from(), spent: map[model.Date]model.Cents{},
		periods: map[int]model.PeriodSum{}, rates: map[model.Date]conv{}}
	g.oldest = g.period(r.Oldest()).First
	g.weekly = g.budgetWeeks()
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

// share is one day's part of the budget, in the account's cents; nil when there is none.
func (p portion) share() *big.Rat {
	if p.budget == nil {
		return nil
	}
	return big.NewRat(int64(*p.budget), int64(p.days))
}

// translation finds the rate of every period the visible days of the page fall in, as translate does: when any
// has none, every amount stays in the account's currency.
func (g *glance) translation(ctx context.Context, sp model.InsightsSpan) (*model.RateLine, error) {
	if _, ok := g.s.wanted(); !ok {
		return nil, nil
	}
	today, err := g.s.conversion(ctx, g.today)
	if err != nil || !today.active() {
		return today.line, err
	}
	if line, err := g.unrated(ctx, sp); err != nil || line != nil {
		return line, err
	}
	g.rates[g.today], g.shown = today, true
	return today.line, nil
}

// unrated gives why a day of a stretch cannot be translated, nil when every visible one can.
func (g *glance) unrated(ctx context.Context, sp model.InsightsSpan) (*model.RateLine, error) {
	for d := max(sp.First, g.from); d <= sp.Last; d = d.AddDays(1) {
		c, err := g.rateOf(ctx, d)
		if err != nil {
			return nil, err
		}
		if !c.active() {
			return c.line, nil
		}
	}
	return nil, nil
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
type figure struct {
	own, shown big.Rat
	prorated   bool // it holds only part of a budget, so it is not exact even in whole cents
}

// add has a rate only for the days translation was asked about; the streak, which reaches further back, reads
// the account's amounts alone.
func (g *glance) add(f *figure, d model.Date, x *big.Rat) {
	f.own.Add(&f.own, x)
	if !g.shown {
		f.shown.Add(&f.shown, x)
	} else if c, ok := g.rates[g.rateDay(d)]; ok && c.active() {
		f.shown.Add(&f.shown, new(big.Rat).Mul(x, c.mul))
	}
}

func (f *figure) minus(o *figure) *figure {
	out := &figure{prorated: f.prorated || o.prorated}
	out.own.Sub(&f.own, &o.own)
	out.shown.Sub(&f.shown, &o.shown)
	return out
}

func (f *figure) times(n, d int64) *figure {
	k := big.NewRat(n, d)
	out := &figure{prorated: f.prorated}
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
	return &model.InsightsAmount{Amount: model.Cents(n.Int64()), Exact: !g.shown && !f.prorated && f.shown.IsInt()}
}

// tally adds up the days from first to last: what was spent, and the budget of all
// of them, nil where any day has none.
func (g *glance) tally(first, last model.Date) (*figure, *figure) {
	spent, budget := &figure{}, &figure{}
	days, whole := map[model.Date]int{}, map[model.Date]int{} // by the period
	for d := first; d <= last; d = d.AddDays(1) {
		g.add(spent, d, new(big.Rat).SetInt64(int64(g.spent[d])))
		if _, p := g.weekOf(d); p.budget != nil && budget != nil {
			g.add(budget, d, p.share())
			budget.prorated = budget.prorated || p.part
			days[p.of]++
			whole[p.of] = p.days
		} else {
			budget = nil
		}
	}
	for of, n := range days {
		if budget != nil && n%whole[of] != 0 {
			budget.prorated = true
		}
	}
	return spent, budget
}

// excess is how much more than the budget was spent, nil when not over.
func (g *glance) excess(spent, budget *figure) *model.InsightsAmount {
	if !spent.over(budget) {
		return nil
	}
	out := g.amount(spent.minus(budget))
	out.Amount = max(out.Amount, 1) // rounding must not make an over week look level
	return out
}

func (g *glance) bucket(first, last model.Date) model.InsightsBucket {
	b := model.InsightsBucket{InsightsSpan: model.InsightsSpan{First: first, Last: last}}
	spent, budget := g.tally(first, last)
	switch {
	case first > g.today:
		b.State, b.Budget = model.BucketFuture, g.amount(budget)
		// Spending can be dated ahead, and the total and the lists count it.
		if g.spentIn(first, last) {
			b.Spent, b.Over = g.amount(spent), g.excess(spent, budget)
		}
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
	b.Over = g.excess(spent, budget)
	return b
}

// spentIn says whether any spending is dated from first to last.
func (g *glance) spentIn(first, last model.Date) bool {
	for d := first; d <= last; d = d.AddDays(1) {
		if _, ok := g.spent[d]; ok {
			return true
		}
	}
	return false
}

// lookBackHides says that the look-back cuts a stretch, and before the tracking start does.
func (g *glance) lookBackHides(sp model.InsightsSpan) bool {
	since := g.s.money.since
	return since > sp.First && since > g.s.money.track
}

func (g *glance) hero(rng model.InsightsSpan, unit model.Length) model.InsightsHero {
	spent, budget := g.tally(rng.First, rng.Last)
	h := model.InsightsHero{Spent: *g.amount(spent), Hidden: !g.visible(rng.First), LookBackHides: g.lookBackHides(rng)}
	if h.Hidden {
		h.Since = g.from
	}
	// The budget of days hidden from the person would tell whether anything is stored there.
	if budget != nil && !h.Hidden {
		h.Budget, h.LeftOver, h.Over = g.amount(budget), g.amount(budget.minus(spent)), g.excess(spent, budget)
	}
	first, last := rng.First, min(rng.Last, g.today)
	if g.from > first {
		first = g.from
	}
	if first <= last {
		// Spending dated after today is in no day counted here.
		soFar, _ := g.tally(first, last)
		per := int64(1)
		if unit == model.Weekly {
			per = 7
		}
		h.Average = g.amount(soFar.times(per, int64(first.DaysTo(last))+1))
	}
	return h
}

// line is the budget of one bucket today: a day's share, or a week's.
func (g *glance) line(unit model.Length) *model.InsightsAmount {
	_, p := g.weekOf(g.today)
	share := p.share()
	if share == nil {
		return nil
	}
	n := 1
	if unit == model.Weekly {
		n = 7
		if g.weekly != "" {
			n = p.days // the week is the period, whole
		}
	}
	f := &figure{prorated: n%p.days != 0}
	g.add(f, g.today, share.Mul(share, big.NewRat(int64(n), 1)))
	return g.amount(f)
}

// historyFrom is where the history begins: with the oldest period, and for a person with a limit with the period of
// the oldest entry they may see, as periods stored before it must not tell of themselves. False without such an entry.
func (g *glance) historyFrom() (model.Date, bool) {
	if g.s.money.since == "" {
		return g.oldest, true
	}
	seen := g.s.money.spending()
	if len(seen) == 0 {
		return "", false
	}
	return g.period(g.periodOf(seen[len(seen)-1].Day())).First, true
}

// recapped says that the week before this one has a recap: it does not lie wholly before the history, and with a
// weekly budget it is a period of that budget, as the weeks before the first one are not.
func (g *glance) recapped(week model.InsightsSpan) bool {
	from, ok := g.historyFrom()
	return ok && week.Last >= from && week.First >= g.weekly
}

// recap is in the page's currency, or in the account's where a day of that week has no rate.
func (g *glance) recap(ctx context.Context, week model.InsightsSpan, rate *model.RateLine) (*model.InsightsRecap, error) {
	at := *g
	if g.shown {
		line, err := g.unrated(ctx, week)
		if err != nil {
			return nil, err
		}
		at.shown = line == nil
	}
	spent, budget := at.tally(week.First, week.Last)
	r := &model.InsightsRecap{InsightsSpan: week, Currency: at.currency(rate), Spent: *at.amount(spent), Budget: at.amount(budget)}
	if budget != nil {
		r.LeftOver = at.amount(budget.minus(spent))
	}
	for d := week.First; d <= week.Last; d = d.AddDays(1) {
		r.Days = append(r.Days, at.bucket(d, d))
	}
	return r, nil
}

// streak counts back from the week that begins on first. It stops at a week the person may not see all of, one
// before the history (see historyFrom), one from before the budget ran by the week when it does now, and one
// without a budget on every day: there the history it may count ends. The run is an edge for a person with a
// look-back limit when no week of it was over budget and it ran into the limit or the start of the history, whether
// or not anything is stored before the limit: the page must not tell.
func (g *glance) streak(first model.Date) *model.InsightsStreak {
	oldest, ok := g.historyFrom()
	if !ok {
		return nil
	}
	var runs []int // newest first; the last one is cut where the history ends
	n, ended := 0, false
	week := g.week(first)
	for weeks := 0; weeks < glanceWeeks; weeks, week = weeks+1, g.week(week.First.AddDays(-1)) {
		if !g.visible(week.First) || week.First < oldest {
			ended = true
			break
		}
		spent, budget := g.tally(week.First, week.Last)
		if budget == nil || week.First < g.weekly {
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
