package view

import (
	"cmp"
	"context"
	"slices"
	"strconv"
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
	r := s.money.rules
	spans, periods := s.trendSpans(by)

	from := r.Today()
	if len(spans) > 0 {
		from = spans[0].first
	}
	grouping := ByPeriod
	if by == model.TrendMonth {
		grouping = ByMonth
	}
	totals, err := v.Totals(ctx, p, grouping, Range{From: from}, nil)
	if err != nil {
		return model.Trends{}, err
	}
	out := model.Trends{Currency: totals.Currency, By: by, Category: category, Bars: []model.TrendBar{}, Categories: []model.TrendCategory{}}
	if len(spans) == 0 {
		return out, nil
	}

	// Each period's budget is at the rate of its own day, as its spending is.
	if totals.Currency != r.Currency() {
		for i := range periods {
			c, err := s.conversion(ctx, s.stands(i, periods[i].Last))
			if err != nil {
				return model.Trends{}, err
			}
			periods[i].Budget = c.maybe(periods[i].Budget)
		}
	}
	for i := range spans {
		if by == model.TrendMonth {
			spans[i].budget = rules.MonthlyBudget(periods, spans[i].first, spans[i].last)
		} else if ago := r.Ago(spans[i].first); ago >= 0 && ago < len(periods) {
			spans[i].budget = periods[ago].Budget
		}
	}
	whole := map[string]model.Cents{}
	for _, g := range totals.Groups {
		whole[g.Key] = g.Total
	}

	// byCat[i] is each category's spending in bar i; size is how much each has in all of them.
	byCat := make([]map[int64]model.Cents, len(spans))
	names := map[int64]string{0: "Uncategorised"}
	size := map[int64]model.Cents{}
	for i, sp := range spans {
		got, err := v.Totals(ctx, p, ByCategory, Range{From: sp.first, To: sp.last}, nil)
		if err != nil {
			return model.Trends{}, err
		}
		byCat[i] = map[int64]model.Cents{}
		for _, g := range got.Groups {
			id, _ := strconv.ParseInt(g.Key, 10, 64)
			byCat[i][id] = g.Total
			names[id] = g.Label
			if g.Count > 0 {
				size[id] += g.Total
			}
		}
	}
	for id := range size {
		if id != 0 {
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
	for range totals.Currency.Decimals {
		unit *= 10
	}
	same := func(d model.Cents) bool { return d < unit && -d < unit }

	totalOf := make([]model.Cents, len(spans))
	finished := make([]bool, len(spans))
	for i, sp := range spans {
		totalOf[i] = whole[sp.key]
		if one {
			totalOf[i] = byCat[i][category]
		}
		finished[i] = sp.last < r.Today()
	}
	// others averages the finished bars but bar i; ok is false when there are none.
	others := func(i int, of func(int) model.Cents) (avg model.Cents, ok bool) {
		var sum model.Cents
		n := 0
		for j := range spans {
			if j != i && finished[j] {
				sum += of(j)
				n++
			}
		}
		if n == 0 {
			return 0, false
		}
		return roundedDiv(sum, n), true
	}
	var average *model.Cents
	if one {
		if a, ok := others(-1, func(j int) model.Cents { return totalOf[j] }); ok {
			average = &a
		}
	}

	for i, sp := range spans {
		bar := model.TrendBar{Label: sp.label, First: sp.first, Last: sp.last, Total: totalOf[i], SoFar: !finished[i], Line: sp.budget}
		c := model.TrendCompare{Total: totalOf[i], Top: []model.TrendDiff{}}
		if one {
			bar.Line = average
			if a, ok := others(i, func(j int) model.Cents { return totalOf[j] }); ok {
				c.Against = &a
			}
		} else {
			bar.Over = sp.budget != nil && totalOf[i] > *sp.budget
			c.Against = sp.budget
			c.Top = topThree(i, byCat, names, others, same)
		}
		if c.Against != nil {
			c.Diff = c.Total - *c.Against
			c.Same = same(c.Diff)
		}
		bar.Compare = c
		out.Bars = append(out.Bars, bar)
	}
	return out, nil
}

// topThree is the three largest categories of bar i against their average over the other finished bars. With
// no other finished bar there is nothing to set them against.
func topThree(i int, byCat []map[int64]model.Cents, names map[int64]string,
	others func(int, func(int) model.Cents) (model.Cents, bool), same func(model.Cents) bool) []model.TrendDiff {
	top := []model.TrendDiff{}
	if _, ok := others(i, func(int) model.Cents { return 0 }); !ok {
		return top
	}
	for id, total := range byCat[i] {
		if total > 0 {
			avg, _ := others(i, func(j int) model.Cents { return byCat[j][id] })
			top = append(top, model.TrendDiff{Category: id, Name: names[id], Total: total, Before: avg, Diff: total - avg, Same: same(total - avg)})
		}
	}
	slices.SortFunc(top, func(a, b model.TrendDiff) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Category, b.Category))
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
// see, and for months none that ended before the oldest period. It also gives the budget periods the bars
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
				out = append(out, span{first: p.First, last: p.Last, key: string(p.First), label: t.Format("2 Jan")})
			}
		}
		return out, periods
	}
	this, _ := time.Parse(time.DateOnly, string(r.Today()))
	this = time.Date(this.Year(), this.Month(), 1, 0, 0, 0, 0, time.UTC)
	need := 0
	for back := trendMonths - 1; back >= 0; back-- {
		start := this.AddDate(0, -back, 0)
		first, last := model.DateOf(start), model.DateOf(start.AddDate(0, 1, -1))
		if first >= since && r.Ago(last) <= r.Oldest() {
			out = append(out, span{first: first, last: last, key: start.Format("2006-01"), label: start.Format("Jan")})
			need = max(need, min(r.Ago(first), r.Oldest()))
		}
	}
	return out, build(need + 1)
}
