package rules

import "github.com/rossetv/budget/internal/model"

// Frame is a period with its budget and nothing spent: what Period gives without reading any spending.
func (r *Rules) Frame(ago int) model.PeriodSum {
	if ago < 0 || ago >= len(r.periods) {
		return model.PeriodSum{}
	}
	p := r.periods[len(r.periods)-1-ago]
	return model.PeriodSum{Period: p.Period, Budget: p.budget}
}
