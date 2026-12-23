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

// Length is how many days the whole of a period lasts by its rhythm, whatever cut it short: a change of budget
// or the tracking start. It is 0 past Oldest.
func (r *Rules) Length(ago int) int {
	if ago < 0 || ago >= len(r.periods) {
		return 0
	}
	p := r.periods[len(r.periods)-1-ago]
	return int(startOf(p.rhythm, p.First).DaysTo(nextStart(p.rhythm, p.First)))
}
