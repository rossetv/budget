package rules

import (
	"math"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// Ahead gives the periods after the current one, oldest first, up to the one that holds until, as the list of
// budgets plans them. Each budget is for the days the period holds: a weekly one keeps the whole of it when cut
// short, as the week page has it, and another rhythm's is shared over its whole length, as once it is current.
// One whose budget is not known yet counts at the current period's, or, where its rhythm is another, at the same
// amount a day.
func (r *Rules) Ahead(until model.Date) []model.PeriodSum {
	now := r.periods[len(r.periods)-1]
	var out []model.PeriodSum
	for day := now.Next; day <= until; {
		i := slices.IndexFunc(r.segments, func(s segment) bool { return s.to == "" || s.to >= day })
		p := r.period(r.segments[i], day)
		days := int(p.First.DaysTo(p.Last)) + 1
		switch {
		case p.budget == nil && p.Every != now.Every:
			p.budget = scaled(now.budget, days, r.Length(0))
		default:
			if p.budget == nil {
				p.budget = now.budget
			}
			if p.Every != model.Weekly {
				p.budget = scaled(p.budget, days, int(startOf(p.rhythm, p.First).DaysTo(nextStart(p.rhythm, p.First))))
			}
		}
		out = append(out, model.PeriodSum{Period: p.Period, Budget: p.budget})
		day = p.Last.AddDays(1)
	}
	return out
}

// scaled is the budget of days at the daily rate of a budget for of days; nil without one.
func scaled(budget *model.Cents, days, of int) *model.Cents {
	if budget == nil {
		return nil
	}
	out := model.Cents(math.Round(float64(*budget) * float64(days) / float64(of)))
	return &out
}
