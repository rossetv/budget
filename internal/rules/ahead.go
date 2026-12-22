package rules

import (
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// Ahead gives the periods after the current one, oldest first, up to the one that holds until, as the list of
// budgets plans them. One whose budget is not known yet counts at the current period's.
func (r *Rules) Ahead(until model.Date) []model.PeriodSum {
	now := r.periods[len(r.periods)-1]
	var out []model.PeriodSum
	for day := now.Next; day <= until; {
		i := slices.IndexFunc(r.segments, func(s segment) bool { return s.to == "" || s.to >= day })
		p := r.period(r.segments[i], day)
		if p.budget == nil {
			p.budget = now.budget
		}
		out = append(out, model.PeriodSum{Period: p.Period, Budget: p.budget})
		day = p.Last.AddDays(1)
	}
	return out
}
