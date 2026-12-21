package rules

import "github.com/rossetv/budget/internal/model"

// pace carries the period's spending so far, today included, forward to the next period.
// What is still to be spent is rounded to the nearest unit, half up, once: every figure follows from it.
func (r *Rules) pace(p model.PeriodSum, now model.Now) *model.Pace {
	passed := model.Cents(p.First.DaysTo(r.today) + 1)
	ahead := model.Cents(r.today.DaysTo(p.Last))
	// More money back than spent does not mean that money keeps coming.
	spent := max(0, p.Spent)
	coming := (2*spent*ahead + passed) / (2 * passed)
	switch {
	case now.Balance <= 0:
		return &model.Pace{Kind: model.PaceSpent}
	case p.Every == model.Daily:
		// A day cannot be carried forward.
		if p.Budget != nil && p.Spent > *p.Budget {
			return &model.Pace{Kind: model.PaceBudgetGone}
		}
		return nil
	case passed == 1 || !r.bought(p):
		return &model.Pace{Kind: model.PaceNewPeriod}
	case coming > now.Balance:
		lasts := (now.Balance*passed + spent - 1) / spent // whole days, the one it runs out on included
		on := r.today.AddDays(int(lasts))
		return &model.Pace{Kind: model.PaceRunsOut, RunsOut: on, DaysBefore: on.DaysTo(p.Next)}
	case p.Budget != nil && coming > now.BudgetLeft:
		return &model.Pace{Kind: model.PaceUseExtra, Amount: coming - now.BudgetLeft}
	}
	return &model.Pace{Kind: model.PaceLeft, Amount: now.Balance - coming}
}

func (r *Rules) bought(p model.PeriodSum) bool {
	for _, s := range r.spending {
		if s.Spent() > 0 && s.Day() >= p.First && s.Day() <= p.Last {
			return true
		}
	}
	return false
}
