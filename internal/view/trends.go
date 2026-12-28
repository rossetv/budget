package view

import (
	"cmp"
	"context"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

const (
	trendWeeks  = 8
	trendMonths = 6
	topCount    = 3
)

// span is one bar's days, and the budget it is held against.
type span struct {
	first, last model.Date
	key         string
	label       string
	budget      *model.Cents
	shared      bool         // see model.TrendBar.LineShared
	every       model.Length // of a week bar
	cut         bool         // not a whole period of the current rhythm, so it counts in no average
}

// Trends gives the counted spending of the last 8 budget periods or 6 calendar months, for all spending or for
// one category, each bar with how it compares. A person with a look-back sees only periods wholly inside it.
func (v *View) Trends(ctx context.Context, p model.Person, by model.TrendBy, category int64) (model.Trends, error) {
	if by != model.TrendWeek && by != model.TrendMonth {
		return model.Trends{}, &model.FieldError{Field: "by", Message: "Choose week or month."}
	}
	s, err := v.look(ctx, p)
	if err != nil {
		return model.Trends{}, err
	}
	if c, ok := s.categories[category]; category != 0 && (!ok || c.Income) {
		return model.Trends{}, model.ErrNotFound
	}
	r := s.money.rules
	spans, periods := s.trendSpans(by)
	out := model.Trends{Currency: r.Currency(), By: by, Category: category, Bars: []model.TrendBar{}, Categories: []model.TrendCategory{}}

	// One pass over the window: what each bar and category spent, in the account's currency, by the budget
	// period it fell in, since each period is translated at its own rate.
	type tally struct {
		all model.Cents
		cat map[int64]model.Cents
		n   map[int64]int // the purchases of each category
	}
	tallies := make([]map[int]*tally, len(spans))
	names := map[int64]string{0: "Uncategorised"}
	agos := map[int]bool{}
	for _, b := range s.money.spending() {
		if len(spans) == 0 || b.Day() < spans[0].first {
			break
		}
		if !inSpending(b) {
			continue
		}
		i := slices.IndexFunc(spans, func(sp span) bool { return b.Day() >= sp.first && b.Day() <= sp.last })
		if i < 0 {
			continue
		}
		pu := s.purchase(b)
		ago := max(r.Ago(pu.Date), 0)
		if tallies[i] == nil {
			tallies[i] = map[int]*tally{}
		}
		t := tallies[i][ago]
		if t == nil {
			t = &tally{cat: map[int64]model.Cents{}, n: map[int64]int{}}
			tallies[i][ago] = t
		}
		t.all += pu.Amount
		t.cat[pu.CategoryID] += pu.Amount
		t.n[pu.CategoryID]++
		names[pu.CategoryID] = cmp.Or(pu.Category, names[pu.CategoryID])
		agos[ago] = true
	}

	// The chart is in one currency: the person's when every period it shows has a rate, else the account's.
	rates := map[int]conv{}
	rate := func(ago int) (conv, error) {
		if c, ok := rates[ago]; ok {
			return c, nil
		}
		var last model.Date
		if ago < len(periods) {
			last = periods[ago].Last
		}
		c, err := s.conversion(ctx, s.stands(ago, last))
		rates[ago] = c
		return c, err
	}
	translating := false
	if _, wants := s.wanted(); wants {
		translating = true
		if len(agos) == 0 {
			agos[0] = true
		}
		for ago := range agos {
			c, err := rate(ago)
			if err != nil {
				return model.Trends{}, err
			}
			if !c.active() {
				translating = false
			}
			out.Currency = c.currency(r.Currency())
		}
		if !translating {
			out.Currency = r.Currency()
		}
	}
	at := func(ago int) (conv, error) {
		if !translating {
			return conv{}, nil
		}
		return rate(ago)
	}
	if len(spans) == 0 {
		return out, nil
	}

	whole := make([]model.Cents, len(spans))
	byCat := make([]map[int64]model.Cents, len(spans))
	size := map[int64]model.Cents{}
	for i := range spans {
		// A bar and each of its categories is translated once, over all the periods it takes in.
		all, cat, bought := new(big.Rat), map[int64]*big.Rat{}, map[int64]int{}
		for ago, t := range tallies[i] {
			c, err := at(ago)
			if err != nil {
				return model.Trends{}, err
			}
			all.Add(all, c.exact(t.all))
			for id, sum := range t.cat {
				if cat[id] == nil {
					cat[id] = new(big.Rat)
				}
				cat[id].Add(cat[id], c.exact(sum))
				bought[id] += t.n[id]
			}
		}
		whole[i], byCat[i] = round(all), map[int64]model.Cents{}
		for id, sum := range cat {
			byCat[i][id] = round(sum)
		}
		// The categories add up to the bar, as the rows of the insights page do to its total.
		ids := slices.SortedFunc(maps.Keys(byCat[i]), func(a, b int64) int {
			return cmp.Or(cmp.Compare(names[a], names[b]), cmp.Compare(a, b))
		})
		rows := make([]model.Cents, len(ids))
		into := make([]*model.Cents, len(ids))
		var lone []*model.Cents
		for n, id := range ids {
			rows[n], into[n] = byCat[i][id], &rows[n]
			if bought[id] == 1 {
				lone = append(lone, &rows[n])
			}
		}
		addUp(whole[i], into, lone...)
		for n, id := range ids {
			byCat[i][id] = rows[n]
			size[id] += rows[n]
		}
	}

	// A period without a rate has no budget, rather than one in another currency.
	for i := range periods {
		c, err := at(i)
		if err != nil {
			return model.Trends{}, err
		}
		switch {
		case !translating:
		case c.active():
			periods[i].Budget = c.maybe(periods[i].Budget)
		default:
			periods[i].Budget = nil
		}
	}
	for i := range spans {
		if by == model.TrendMonth && spans[i].last >= r.Today() {
			// The current month is on the card above the chart too: one rule, one figure.
			if spans[i].budget, spans[i].shared, err = s.cardBudget(ctx, translating, spans[i].first); err != nil {
				return model.Trends{}, err
			}
		} else if by == model.TrendMonth {
			spans[i].budget = rules.MonthlyBudget(periods, r.Length, spans[i].first, spans[i].last)
			for ago, p := range periods {
				if p.First <= spans[i].last && p.Last >= spans[i].first {
					cut := p.Every != model.Weekly && p.First.DaysTo(p.Last)+1 < r.Length(ago)
					spans[i].shared = spans[i].shared || cut || p.First < spans[i].first || p.Last > spans[i].last
				}
			}
		} else if ago := r.Ago(spans[i].first); ago >= 0 && ago < len(periods) {
			spans[i].budget = periods[ago].Budget
		}
	}
	// A chip is for a category with spending in the window, not one that only had money back.
	for id, sum := range size {
		if id != 0 && sum > 0 {
			out.Categories = append(out.Categories, model.TrendCategory{ID: id, Name: names[id]})
		}
	}
	slices.SortFunc(out.Categories, func(a, b model.TrendCategory) int {
		return cmp.Or(cmp.Compare(size[b.ID], size[a.ID]), cmp.Compare(a.Name, b.Name))
	})

	one := category != 0
	out.Line = model.LineBudget
	if one {
		out.Line = model.LineAverage
	}
	unit := model.Cents(1)
	for range out.Currency.Decimals {
		unit *= 10
	}
	same := func(d model.Cents) bool { return d < unit && -d < unit }

	totalOf := make([]model.Cents, len(spans))
	finished := make([]bool, len(spans))
	for i, sp := range spans {
		totalOf[i] = whole[i]
		if one {
			totalOf[i] = byCat[i][category]
		}
		finished[i] = sp.last < r.Today()
	}
	// average is over the whole, finished bars, one figure for the whole chart; ok is false when there are none.
	average := func(of func(int) model.Cents) (avg model.Cents, ok bool) {
		var sum model.Cents
		n := 0
		for j := range spans {
			if finished[j] && !spans[j].cut {
				sum += of(j)
				n++
			}
		}
		if n == 0 {
			return 0, false
		}
		return roundedDiv(sum, n), true
	}
	line, averaged := average(func(j int) model.Cents { return totalOf[j] })
	// The only bar that is averaged has nothing to be compared with.
	alone := func(i int) bool {
		for j := range spans {
			if j != i && finished[j] && !spans[j].cut {
				return false
			}
		}
		return true
	}

	for i, sp := range spans {
		bar := model.TrendBar{Label: sp.label, First: sp.first, Last: sp.last, Total: totalOf[i], SoFar: !finished[i], Line: sp.budget, Every: sp.every}
		c := model.TrendCompare{Total: totalOf[i], Top: []model.TrendDiff{}}
		if one {
			bar.Line = nil // the budget is of all spending
			if averaged {
				bar.Line = &line
				if !alone(i) {
					c.Against = &line
				}
			}
		} else {
			bar.LineShared = sp.shared
			bar.Over = sp.budget != nil && totalOf[i] > *sp.budget
			c.Against = sp.budget
			if !alone(i) {
				c.Top = topThree(byCat[i], byCat, names, average, same)
			}
		}
		// The averages are of the newest week's rhythm, and a week of another is of another length. Its own
		// budget is still true of it.
		if sp.every != spans[len(spans)-1].every {
			c.Top = []model.TrendDiff{}
			if one {
				c.Against = nil
			}
		}
		if c.Against != nil {
			c.Diff = c.Total - *c.Against
			c.Same = same(c.Diff)
		}
		bar.Compare = c
		out.Bars = append(out.Bars, bar)
	}
	if !one {
		if err := s.leftAsOnTheCard(ctx, by, &out, same); err != nil {
			return model.Trends{}, err
		}
	}
	return out, nil
}

// leftAsOnTheCard gives the running bar what is left as the week page and the card above the chart say it: the
// balance can hold less than the budget has left, and the budget and what was spent, each rounded alone, can be
// a unit off.
func (s *sight) leftAsOnTheCard(ctx context.Context, by model.TrendBy, out *model.Trends, same func(model.Cents) bool) error {
	if len(out.Bars) == 0 {
		return nil
	}
	bar := &out.Bars[len(out.Bars)-1]
	g, rng := s.glance(), model.InsightsWeek
	if by == model.TrendMonth {
		rng = model.InsightsMonth
	}
	if bar.Compare.Against == nil || bar.First > g.today || bar.Last < g.today {
		return nil
	}
	// A bar under Week is the budget period itself, whatever its rhythm: the week page's own.
	span := g.span(rng)
	if by == model.TrendWeek {
		span = model.InsightsSpan{First: bar.First, Last: bar.Last}
	}
	rate, err := g.translation(ctx, span)
	if err != nil || g.currency(rate) != out.Currency {
		return err
	}
	var h model.InsightsHero
	switch {
	case by == model.TrendMonth:
		h, err = g.card(ctx, rng, model.Daily)
	case s.inFigures():
		err = g.weekPage(ctx, &h)
	}
	if err != nil || h.LeftOver == nil || h.Over != nil {
		return err
	}
	bar.Compare.Diff = -h.LeftOver.Amount
	bar.Compare.Same = same(bar.Compare.Diff)
	return nil
}

// cardBudget is the budget of a month as the overview of it has it; none when the chart is translated and the
// month cannot be. It also says whether that budget is inexact.
func (s *sight) cardBudget(ctx context.Context, translating bool, first model.Date) (*model.Cents, bool, error) {
	g := s.glance()
	month := monthOf(first)
	if translating {
		if _, err := g.translation(ctx, month); err != nil || !g.shown {
			return nil, false, err
		}
	}
	_, budget := g.tally(month.First, month.Last)
	if budget == nil {
		return nil, false, nil
	}
	a := g.amount(budget)
	return &a.Amount, !a.Exact, nil
}

// topThree is the three largest categories of one bar against their average over the whole, finished bars.
func topThree(bar map[int64]model.Cents, byCat []map[int64]model.Cents, names map[int64]string,
	average func(func(int) model.Cents) (model.Cents, bool), same func(model.Cents) bool) []model.TrendDiff {
	top := []model.TrendDiff{}
	for id, total := range bar {
		if total > 0 {
			avg, _ := average(func(j int) model.Cents { return byCat[j][id] })
			top = append(top, model.TrendDiff{Category: id, Name: names[id], Total: total, Before: avg, Diff: total - avg, Same: same(total - avg)})
		}
	}
	slices.SortFunc(top, func(a, b model.TrendDiff) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Category, b.Category))
	})
	return top[:min(len(top), topCount)]
}

// roundedDiv divides rounding half away from zero.
func roundedDiv(sum model.Cents, n int) model.Cents {
	d := model.Cents(n)
	if sum < 0 {
		return -((-sum*2 + d) / (d * 2))
	}
	return (sum*2 + d) / (d * 2)
}

// trendSpans lists the bars to draw, oldest first: only periods or months wholly inside what the person may
// see, and for months none that started before the oldest period, as such a month is only part of one, unless it
// is the current month, which is drawn as so far and counts in no average. It also gives the budget periods the bars
// touch, newest first from the current one, and no older: each costs a scan of all spending.
func (s *sight) trendSpans(by model.TrendBy) ([]span, []model.PeriodSum) {
	r := s.money.rules
	since := s.money.from()
	if r.Oldest() < 0 {
		return nil, nil
	}
	build := func(n int) []model.PeriodSum {
		periods := make([]model.PeriodSum, 0, n)
		for ago := range n {
			periods = append(periods, r.Period(ago))
		}
		return periods
	}
	var out []span
	if by == model.TrendWeek {
		periods := build(min(trendWeeks, r.Oldest()+1))
		for ago := len(periods) - 1; ago >= 0; ago-- {
			p := periods[ago]
			if p.First >= since {
				t, _ := time.Parse(time.DateOnly, string(p.First))
				out = append(out, span{first: p.First, last: p.Last, key: string(p.First), label: t.Format("2 Jan"), every: p.Every,
					cut: p.First.DaysTo(p.Last)+1 < r.Length(ago) || p.Every != periods[0].Every})
			}
		}
		return out, periods
	}
	this, _ := time.Parse(time.DateOnly, string(r.Today()))
	this = time.Date(this.Year(), this.Month(), 1, 0, 0, 0, 0, time.UTC)
	need := 0
	begun := r.Period(r.Oldest()).First
	for back := trendMonths - 1; back >= 0; back-- {
		start := this.AddDate(0, -back, 0)
		first, last := model.DateOf(start), model.DateOf(start.AddDate(0, 1, -1))
		if first >= since && (first >= begun || last >= r.Today()) {
			out = append(out, span{first: first, last: last, key: start.Format("2006-01"), label: start.Format("Jan")})
			need = max(need, min(r.Ago(first), r.Oldest()))
		}
	}
	return out, build(need + 1)
}
