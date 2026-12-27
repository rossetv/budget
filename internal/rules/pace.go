package rules

import "github.com/rossetv/budget/internal/model"

// Bills is what the pace knows of the current period's regular payments.
type Bills struct {
	Paid model.Cents // of what the period spent, what was regular payments
	Due  []Bill      // those still to come in it
}

// Bill is one regular payment still to come. One already past its day is still to come.
type Bill struct {
	On     model.Date
	Amount model.Cents
}

// by adds up what is due up to day.
func (b Bills) by(day model.Date) model.Cents {
	var sum model.Cents
	for _, d := range b.Due {
		if d.On <= day {
			sum += d.Amount
		}
	}
	return sum
}

// PaceWith is the current period's pace once its regular payments are known, from the figures Now and Period give.
func PaceWith(today model.Date, p model.PeriodSum, now model.Now, bills Bills) *model.Pace {
	now.Balance -= now.Saved // what goals hold is not to spend
	return paceOf(today, p, now, bills, p.Spent > 0)
}

// pace is the pace as Now gives it, which knows of no regular payment. now holds what can be spent of the balance.
func (r *Rules) pace(p model.PeriodSum, now model.Now) *model.Pace {
	return paceOf(r.today, p, now, Bills{}, r.bought(p))
}

// paceOf carries the spending that is not a regular payment, today included, forward to the next period, and adds
// the regular payments still due. That part is rounded to the nearest unit, half up, once: every figure follows
// from it. Where the period ends over its budget, or runs out of money, Amount is how much more than the budget
// left is still to be spent.
func paceOf(today model.Date, p model.PeriodSum, now model.Now, bills Bills, bought bool) *model.Pace {
	passed := model.Cents(p.First.DaysTo(today) + 1)
	ahead := model.Cents(today.DaysTo(p.Last))
	// More refunds than spent does not mean that money keeps coming.
	daily := max(0, p.Spent-bills.Paid)
	coming := (2*daily*ahead+passed)/(2*passed) + bills.by(p.Last)
	switch {
	case now.Balance <= 0:
		return &model.Pace{Kind: model.PaceSpent}
	case p.Every == model.Daily:
		// A day cannot be carried forward.
		if p.Budget != nil && p.Spent > *p.Budget {
			return &model.Pace{Kind: model.PaceBudgetGone}
		}
		return nil
	case passed == 1 || !bought:
		return &model.Pace{Kind: model.PaceNewPeriod}
	case coming > now.Balance:
		lasts := 0 // whole days, the one it runs out on included
		for daily*model.Cents(lasts) < (now.Balance-bills.by(today.AddDays(lasts)))*passed {
			lasts++
		}
		on := today.AddDays(lasts)
		out := &model.Pace{Kind: model.PaceRunsOut, RunsOut: on, DaysBefore: on.DaysTo(p.Next)}
		if p.Budget != nil {
			out.Amount = coming - now.BudgetLeft
		}
		return out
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
