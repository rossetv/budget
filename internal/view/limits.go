package view

import (
	"context"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

// minForecastDays is how many days of a limit's window must have passed before it is forecast.
var minForecastDays = map[model.LimitEvery]int{model.LimitWeek: 2, model.LimitMonth: 3}

// Limits gives every spending category in the household's order: those with a limit as a row with what is
// spent in its window, in the account's currency, the others as unset. A person's look-back cuts the window,
// and nothing before it is counted.
func (v *View) Limits(ctx context.Context, p model.Person) (model.Limits, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return model.Limits{}, err
	}
	all, err := v.store.Limits(ctx)
	if err != nil {
		return model.Limits{}, err
	}
	limits := map[int64]model.CategoryLimit{}
	for _, l := range all {
		limits[l.Category] = l
	}

	r := s.money.rules
	today := r.Today()
	period := r.Period(0)
	from := s.money.from()
	counted := s.money.spending()

	spentIn := func(c model.Category, first, last model.Date) model.Cents {
		var spent model.Cents
		for _, b := range counted {
			if day := b.Day(); day < first || day > last || !inSpending(b) {
				continue
			}
			if _, id := s.categoryOf(b, s.merchants[model.MerchantKey(model.MerchantOf(b.Entry, s.ledger.Accounts))]); id == c.ID {
				spent += b.Cost
			}
		}
		return spent
	}

	out := model.Limits{Currency: r.Currency(), Rows: []model.LimitRow{}, Unset: []model.Unset{}}
	for _, c := range s.categoryList() {
		if c.Income {
			continue
		}
		l, ok := limits[c.ID]
		if !ok {
			first, last := rules.LimitWindow(model.LimitMonth, today, period.First, period.Last)
			out.Unset = append(out.Unset, model.Unset{Category: c, Spent: spentIn(c, max(first, from), last)})
			continue
		}
		first, last := rules.LimitWindow(l.Every, today, period.First, period.Last)
		// The pace runs over the whole window; the figures count only from where tracking or the look-back starts.
		whole := first
		if l.Every == model.LimitWeek && period.Every == model.Weekly {
			whole = last.AddDays(-6)
			// A period shorter than a week stays short, but one cut where tracking starts still paces the whole week.
			if period.First > s.money.track {
				whole = max(whole, period.First)
			}
		}
		var since model.Date
		if first < from {
			first, since = from, from
		} else if first > whole && first == s.money.track {
			since = first
		}
		spent := spentIn(c, first, last)
		row := rules.LimitFigures(l.Amount, spent, first, last, today)
		// A forecast from the first day or two of a window swings wildly, so none is given until a few days are in.
		if first.DaysTo(today)+1 < minForecastDays[l.Every] {
			row.Forecast, row.Over, row.Early = 0, false, true
		}
		row.Pace = rules.LimitFigures(l.Amount, spent, min(whole, first), last, today).Pace
		row.Category, row.Name, row.Icon, row.Every, row.Since = c.ID, c.Name, c.Icon, l.Every, since
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}
