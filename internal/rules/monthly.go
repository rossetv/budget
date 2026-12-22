package rules

import (
	"math"

	"github.com/rossetv/budget/internal/model"
)

// MonthlyBudget is what the budgets come to for the calendar month first..last: each period that overlaps it
// gives its budget by the share of its days inside the month. periods are newest first, so periods[0] is the
// current one; the days of the month after it are taken at its daily rate. It is nil when any part of the
// month has no known budget, as for a period without one or a month that starts before the oldest period.
func MonthlyBudget(periods []model.PeriodSum, first, last model.Date) *model.Cents {
	if len(periods) == 0 {
		return nil
	}
	covered := first.DaysTo(last) + 1
	var sum float64
	for _, p := range periods {
		from, to := max(p.First, first), min(p.Last, last)
		if to < from {
			continue
		}
		if p.Budget == nil {
			return nil
		}
		days := from.DaysTo(to) + 1
		sum += float64(*p.Budget) * float64(days) / float64(p.First.DaysTo(p.Last)+1)
		covered -= days
	}
	if now := periods[0]; last > now.Last {
		from := max(now.Last.AddDays(1), first)
		if now.Budget == nil {
			return nil
		}
		days := from.DaysTo(last) + 1
		sum += float64(*now.Budget) * float64(days) / float64(now.First.DaysTo(now.Last)+1)
		covered -= days
	}
	if covered > 0 {
		return nil
	}
	out := model.Cents(math.Round(sum))
	return &out
}
