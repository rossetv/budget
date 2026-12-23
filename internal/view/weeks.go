package view

import (
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// While the budget runs by the week, a week is the budget period that holds the day, as the week page has it.
// Otherwise, and for the days from before the budget last ran by another rhythm, it is Monday to Sunday.

// portion is what one day counts against: a period's budget spread over a number of days.
type portion struct {
	of     model.Date // the first day of the period
	budget *model.Cents
	days   int
	part   bool // budget is already a share of an amount, see model.PlannedPeriod
}

// budgetWeeks gives the first day of the unbroken run of weekly periods that ends with the current one, as far
// back as the person may see, empty when the budget does not run by the week now.
func (g *glance) budgetWeeks() model.Date {
	first := model.Date("")
	for ago := 0; ago <= min(g.s.money.reach(), g.s.money.rules.Oldest()) && g.period(ago).Every == model.Weekly; ago++ {
		first = g.period(ago).First
	}
	return first
}

// weekOf gives the week that holds a day, and what the day counts against.
func (g *glance) weekOf(d model.Date) (model.InsightsSpan, portion) {
	// Stored boundaries from before a look-back would tell what lies there, so the weeks before it step back
	// from the first one seen.
	if since := g.s.money.since; d < since {
		week, _ := g.weekOf(since)
		if d < week.First {
			start := week.First.AddDays(-7 * ((d.DaysTo(week.First) + 6) / 7))
			week = model.InsightsSpan{First: start, Last: start.AddDays(6)}
		}
		return week, portion{}
	}
	monday := d.AddDays(-((int(d.Weekday()) + 6) % 7))
	week := model.InsightsSpan{First: monday, Last: monday.AddDays(6)}
	byPeriod := func(p model.PeriodSum) portion {
		return portion{of: p.First, budget: p.Budget, days: p.First.DaysTo(p.Last) + 1}
	}
	// A weekly budget is for the days its period has; that of another rhythm is spread over its whole length,
	// whatever cut the period short.
	byRhythm := func() portion {
		ago := g.periodOf(d)
		p := g.period(ago)
		if p.Every == model.Weekly {
			return byPeriod(p)
		}
		return portion{of: p.First, budget: p.Budget, days: g.s.money.rules.Length(ago)}
	}
	switch {
	case d > g.period(0).Last:
		p := g.coming(d)
		planned := byPeriod(p.PeriodSum)
		planned.part = p.Share
		if g.weekly == "" {
			return week, planned
		}
		if p.Every == model.Weekly {
			return model.InsightsSpan{First: p.First, Last: p.Last}, planned
		}
		// The week is Monday to Sunday only as far as no weekly period, this one or a planned one, takes its days.
		g.coming(week.Last)
		week.First = max(week.First, g.ahead[0].First)
		for _, q := range g.ahead {
			switch {
			case q.Every != model.Weekly:
			case q.Last < d:
				week.First = max(week.First, q.Last.AddDays(1))
			case q.First > d:
				week.Last = min(week.Last, q.First.AddDays(-1))
			}
		}
		return week, planned
	case g.weekly == "":
		return week, byRhythm()
	case d >= g.weekly:
		p := g.period(g.s.money.rules.Ago(d))
		return model.InsightsSpan{First: p.First, Last: p.Last}, byPeriod(p)
	case g.weekly == g.oldest:
		// Before anything stored the weeks go on in step with the oldest one.
		start := g.period(g.s.money.rules.Oldest()).Last.AddDays(-6)
		start = start.AddDays(-7 * ((d.DaysTo(start) + 6) / 7))
		return model.InsightsSpan{First: start, Last: min(start.AddDays(6), g.oldest.AddDays(-1))}, portion{}
	}
	week.Last = min(week.Last, g.weekly.AddDays(-1))
	return week, byRhythm()
}

func (g *glance) week(d model.Date) model.InsightsSpan {
	w, _ := g.weekOf(d)
	return w
}

// coming is the planned period that holds a day after the current one.
func (g *glance) coming(d model.Date) model.PlannedPeriod {
	if len(g.ahead) == 0 || g.ahead[len(g.ahead)-1].Last < d {
		g.ahead = g.s.money.rules.Ahead(d)
	}
	return g.ahead[slices.IndexFunc(g.ahead, func(p model.PlannedPeriod) bool { return p.Last >= d })]
}

// weeksIn cuts a stretch into its weeks, those at its ends with only their days inside it.
func (g *glance) weeksIn(sp model.InsightsSpan) []model.InsightsSpan {
	var out []model.InsightsSpan
	for d := sp.First; d <= sp.Last; {
		w := g.week(d)
		out = append(out, model.InsightsSpan{First: d, Last: min(w.Last, sp.Last)})
		d = w.Last.AddDays(1)
	}
	return out
}

func monthOf(d model.Date) model.InsightsSpan {
	t, _ := time.Parse(time.DateOnly, string(d))
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	return model.InsightsSpan{First: model.DateOf(first), Last: model.DateOf(first.AddDate(0, 1, -1))}
}

// span is the stretch a range looks at.
func (g *glance) span(r model.InsightsRange) model.InsightsSpan {
	if r == model.InsightsMonth {
		return monthOf(g.today)
	}
	return g.week(g.today)
}
