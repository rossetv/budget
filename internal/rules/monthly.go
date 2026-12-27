package rules

import (
	"math"

	"github.com/rossetv/budget/internal/model"
)

// MonthlyBudget is what the budgets come to for the calendar month first..last: each period that overlaps it
// gives its budget by the share of its days inside the month. periods are newest first, so periods[0] is the
// current one; the days of the month after it are taken at its daily rate. It is nil when any part of the
// month has no known budget, as for a period without one or a month that starts before the oldest period.
// length is Rules.Length: a budget that is not weekly is spread over its period's whole length, whatever cut it.
func MonthlyBudget(periods []model.PeriodSum, length func(ago int) int, first, last model.Date) *model.Cents {
	if len(periods) == 0 {
		return nil
	}
	covered := first.DaysTo(last) + 1
	var sum float64
	over := func(ago int) float64 {
		if p := periods[ago]; p.Every == model.Weekly {
			return float64(p.First.DaysTo(p.Last) + 1)
		}
		return float64(length(ago))
	}
	for ago, p := range periods {
		from, to := max(p.First, first), min(p.Last, last)
		if to < from {
			continue
		}
		if p.Budget == nil {
			return nil
		}
		days := from.DaysTo(to) + 1
		sum += float64(*p.Budget) * float64(days) / over(ago)
		covered -= days
	}
	if now := periods[0]; last > now.Last {
		from := max(now.Last.AddDays(1), first)
		if now.Budget == nil {
			return nil
		}
		days := from.DaysTo(last) + 1
		sum += float64(*now.Budget) * float64(days) / over(0)
		covered -= days
	}
	if covered > 0 {
		return nil
	}
	out := model.Cents(math.Round(sum))
	return &out
}
