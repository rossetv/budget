package rules

import (
	"maps"
	"math"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// planned is a period to come: its budget is that of the whole of it, and taken what goals will save from that.
type planned struct {
	period
	taken   model.Cents
	carried bool // its budget is the current one's, whose rhythm is another
}

// Ahead gives the periods after the current one, oldest first, up to the one that holds until, as the list of
// budgets plans them. Each budget is for the days the period holds: a weekly one keeps the whole of it when cut
// short, as the week page has it, and another rhythm's is shared over its whole length, as once it is current.
// One whose budget is not known yet counts at the current period's, or, where its rhythm is another, at the same
// amount a day. What goals will save from each is taken off it.
func (r *Rules) Ahead(until model.Date) []model.PlannedPeriod {
	now := r.periods[len(r.periods)-1]
	var out []model.PlannedPeriod
	for _, p := range r.coming(until) {
		days, whole := int(p.First.DaysTo(p.Last))+1, p.length()
		sum := model.PeriodSum{Period: p.Period, Budget: scaled(p.budget, days, whole)}
		if p.carried {
			sum.Budget = scaled(now.budget, days, r.Length(0))
		}
		if p.taken != 0 {
			net := max(0, *p.budget-p.taken)
			sum.Budget, sum.Saving = scaled(&net, days, whole), *scaled(&p.taken, days, whole)
		}
		out = append(out, model.PlannedPeriod{PeriodSum: sum, Share: p.carried || days != whole})
	}
	return out
}

func (r *Rules) coming(until model.Date) []planned {
	now := r.periods[len(r.periods)-1]
	// What goals save on the way is added up on a copy, as none of it has happened yet.
	then, book := *r, *r.goals
	book.saved = maps.Clone(book.saved)
	then.goals = &book
	var out []planned
	for day := now.Next; day <= until; {
		s := r.segments[slices.IndexFunc(r.segments, func(s segment) bool { return s.to == "" || s.to >= day })]
		p := planned{period: r.period(s, day)}
		if p.budget == nil && book.since != "" {
			p.budget = s.usual() // as the next budget that goals go by
		}
		switch {
		case p.budget != nil:
		case p.Every == now.Every:
			p.budget = now.budget
		default:
			p.budget, p.carried = scaled(now.budget, p.length(), r.Length(0)), true
		}
		if p.budget != nil {
			p.taken = then.willTake(p.period)
		}
		out = append(out, p)
		day = p.Last.AddDays(1)
	}
	return out
}

// length is how many days a budget to come is for: a weekly one those its period holds, another the whole of its
// rhythm's.
func (p planned) length() int {
	if p.Every == model.Weekly {
		return int(p.First.DaysTo(p.Last)) + 1
	}
	return int(startOf(p.rhythm, p.First).DaysTo(nextStart(p.rhythm, p.First)))
}

// willTake is what goals take from a period still to come, which it counts into what they have saved.
func (r *Rules) willTake(p period) model.Cents {
	taken := r.takenFrom(p)
	if p.First <= r.goals.settled {
		return taken
	}
	for _, m := range r.split(p, *p.budget, r.rateOn(p.First)) {
		r.goals.saved[m.Goal] += m.Amount
		taken += m.Amount
	}
	return taken
}

// scaled is the budget of days at the daily rate of a budget for of days; nil without one.
func scaled(budget *model.Cents, days, of int) *model.Cents {
	if budget == nil {
		return nil
	}
	out := model.Cents(math.Round(float64(*budget) * float64(days) / float64(of)))
	return &out
}
