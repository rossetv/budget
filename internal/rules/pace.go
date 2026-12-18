package rules

import "github.com/rossetv/budget/internal/model"

// pace carries the week's spending so far, today included, forward to the next top-up.
// What is still to be spent is rounded to the nearest cent, half up, once: every figure follows from it.
func (b *Budget) pace(w Week, balance, left model.Cents) model.Pace {
	passed := model.Cents(w.Start.DaysTo(b.today) + 1)
	ahead := 7 - passed
	// More money back than spent does not mean that money keeps coming.
	spent := max(0, w.Spent)
	coming := (2*spent*ahead + passed) / (2 * passed)
	switch {
	case balance <= 0:
		return model.Pace{Kind: model.PaceSpent}
	case passed == 1 || !anythingBought(w):
		return model.Pace{Kind: model.PaceNewWeek}
	case coming > balance:
		lasts := (balance*passed + spent - 1) / spent // whole days, the one it runs out on included
		on := b.today.AddDays(int(lasts))
		return model.Pace{Kind: model.PaceRunsOut, RunsOut: on, DaysBefore: on.DaysTo(w.NextTopUp)}
	case w.TopUp != nil && coming > left:
		return model.Pace{Kind: model.PaceUseExtra, Amount: coming - left}
	}
	return model.Pace{Kind: model.PaceLeft, Amount: balance - coming}
}

func anythingBought(w Week) bool {
	for _, d := range w.Days {
		for _, p := range d.Purchases {
			if p.Cost > 0 {
				return true
			}
		}
	}
	return false
}
