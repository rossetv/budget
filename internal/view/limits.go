package view

import (
	"context"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

// minForecastDays is how many days of a limit's window must have passed before it is forecast.
var minForecastDays = map[model.LimitEvery]int{model.LimitWeek: 2, model.LimitMonth: 3}

// Limits gives every spending category in the household's order: those with a limit as a row with what is
// spent in its window, the others as unset. A person's look-back cuts the window, and nothing before it is
// counted. In the person's currency what is spent is added up as Trends does, each purchase at its period's
// rate, and the rest of a row follows from the limit and that sum as they are shown.
func (v *View) Limits(ctx context.Context, p model.Person) (model.Limits, error) {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.Limits{}, err
	}
	return v.limitsOf(ctx, s)
}

// limitsOf is Limits for a sight already read, at that sight's rate.
func (v *View) limitsOf(ctx context.Context, s goalSight) (model.Limits, error) {
	all, err := v.store.Limits(ctx)
	if err != nil {
		return model.Limits{}, err
	}
	limits := map[int64]model.CategoryLimit{}
	for _, l := range all {
		limits[l.Category] = l
	}

	r, c := s.money.rules, s.conv
	today := r.Today()
	period := r.Period(0).Period
	from := s.money.from()
	counted := s.money.spending()

	spentIn := func(cat model.Category, first, last model.Date) model.Cents {
		var spent model.Cents
		for _, b := range counted {
			if day := b.Day(); day < first || day > last || !inSpending(b) {
				continue
			}
			if _, id := s.categoryOf(b, s.merchants[model.MerchantKey(model.MerchantOf(b.Entry, s.ledger.Accounts))]); id == cat.ID {
				spent += b.Cost
			}
		}
		return spent
	}

	// shown gives what a category took in a window as the person is told it, from the account's sum of it.
	added := map[model.InsightsSpan]map[int64]model.Cents{}
	shown := func(every model.LimitEvery, first, last model.Date, category int64, spent model.Cents) (model.Cents, error) {
		window := model.InsightsSpan{First: first, Last: last}
		sums, ok := added[window]
		if !ok {
			var err error
			if sums, err = s.asTrends(ctx, every, window); err != nil {
				return 0, err
			}
			added[window] = sums
		}
		if sums == nil {
			return c.cents(spent), nil
		}
		return sums[category], nil
	}

	usual := s.usualSpending(counted, today, period)
	out := model.Limits{Currency: c.currency(s.own), Rate: c.line, Rows: []model.LimitRow{}, Unset: []model.Unset{}}
	for _, cat := range s.categoryList() {
		if cat.Income {
			continue
		}
		l, ok := limits[cat.ID]
		if !ok {
			first, last := rules.LimitWindow(model.LimitMonth, today, period)
			var since model.Date
			if first < from {
				first, since = from, from
			}
			spent := spentIn(cat, first, last)
			told, err := shown(model.LimitMonth, first, last, cat.ID, spent)
			if err != nil {
				return model.Limits{}, err
			}
			unset := model.Unset{Category: cat, Spent: told, Since: since, Usual: usual(cat.ID)}
			if c.active() {
				unset.Own = &model.UnsetSums{Spent: spent}
			}
			out.Unset = append(out.Unset, unset)
			continue
		}
		start, last := rules.LimitWindow(l.Every, today, period)
		// The pace runs over the whole window; the figures count only from where tracking or the look-back starts.
		first, whole := start, start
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
		// Only this person's own cut: what the tracking start leaves out counts for nobody.
		hidden := s.money.since > start && s.money.since > s.money.track
		spent := spentIn(cat, first, last)
		own := rules.LimitFigures(l.Amount, spent, first, last, today)
		row := own
		if c.active() {
			told, err := shown(l.Every, first, last, cat.ID, spent)
			if err != nil {
				return model.Limits{}, err
			}
			limit := c.told(l.Amount)
			// The two are rounded apart, so a limit that holds the spending can be told as passed by it.
			if spent <= l.Amount && told > limit && told-limit <= c.cents(1)+1 {
				told = limit
			}
			row = rules.LimitFigures(limit, told, first, last, today)
		}
		// A forecast from the first day or two of a window swings wildly, so none is given until a few days are in.
		early := first.DaysTo(today)+1 < minForecastDays[l.Every]
		if early {
			row.Forecast, row.Over, row.Early = 0, false, true
		}
		if hidden {
			row.Left, row.Forecast, row.Over, row.Early = nil, 0, false, false
			if row.State != model.LimitOver {
				row.State = ""
			}
		}
		row.Usual = usual(cat.ID)
		row.Pace = rules.LimitFigures(l.Amount, spent, min(whole, first), last, today).Pace
		row.Category, row.Name, row.Icon, row.Every, row.Since, row.First = cat.ID, cat.Name, cat.Icon, l.Every, since, start
		if c.active() {
			row.Own = &model.LimitSums{Limit: own.Limit, Spent: own.Spent, Left: own.Left, Forecast: own.Forecast}
			if early || hidden {
				row.Own.Forecast = 0
			}
			if hidden {
				row.Own.Left = nil
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// asTrends gives what each category took in the window of a limit, in the person's currency, as Trends adds it
// up. Nil where the amounts are not translated, or a purchase in the window has no rate: today's then stands for all.
func (s goalSight) asTrends(ctx context.Context, every model.LimitEvery, window model.InsightsSpan) (map[int64]model.Cents, error) {
	if !s.conv.active() {
		return nil, nil
	}
	g := s.glance()
	// Only days with a purchase in sight are asked for: the period of any other can be there for a hidden one.
	for d := window.First; d <= window.Last; d = d.AddDays(1) {
		if _, spent := g.spent[d]; !spent {
			continue
		}
		c, err := g.rateOf(ctx, d)
		if err != nil || !c.active() {
			return nil, err
		}
	}
	g.shown = true
	rng := model.InsightsMonth
	if every == model.LimitWeek {
		rng = model.InsightsWeek
	}
	in, err := g.lists(ctx, rng, s.conv.line)
	if err != nil {
		return nil, err
	}
	// The window can be cut where Trends shows the whole week or month.
	in.f.period = window
	spent, _ := g.tally(window.First, window.Last)
	in.spent = g.amount(spent).Amount
	out := map[int64]model.Cents{}
	for _, t := range in.tallies(byCategory) {
		out[t.id] = t.cur
	}
	return out, nil
}

// usualWindows is how many whole windows a usual figure is averaged over, at most.
const usualWindows = 3

// monthGrace is how many days into a month the first purchase in sight may lie for the month to count when there
// is no whole one: often nothing is bought on the 1st. Beside whole ones it would lower the average by what was
// paid before that purchase.
const monthGrace = 6

// usualSpending reads the purchases once and gives each category's Usual: the windows before the current one
// that the person knows of from their beginning, or else the last month within its grace.
func (s goalSight) usualSpending(counted []model.Spending, today model.Date, period model.Period) func(category int64) model.Usual {
	from := s.knownFrom()
	// The windows, newest first: each ends where the one before it began.
	windows := func(every model.LimitEvery) (out []model.InsightsSpan) {
		first, _ := rules.LimitWindow(every, today, period)
		for range usualWindows {
			last := first.AddDays(-1)
			if every == model.LimitWeek {
				first = first.AddDays(-7)
			} else {
				first, _ = rules.LimitWindow(every, last, period)
			}
			begins := first
			if every == model.LimitMonth && len(out) == 0 {
				begins = first.AddDays(monthGrace)
			}
			if from == "" || begins < from {
				break
			}
			out = append(out, model.InsightsSpan{First: first, Last: last})
		}
		return out
	}
	weeks, months := windows(model.LimitWeek), windows(model.LimitMonth)
	inWeeks, inMonths := map[int64]model.Cents{}, map[int64]model.Cents{}
	within := func(all []model.InsightsSpan, day model.Date) bool {
		return len(all) > 0 && day >= all[len(all)-1].First && day <= all[0].Last
	}
	for _, b := range counted {
		day := b.Day()
		if !inSpending(b) || !within(weeks, day) && !within(months, day) {
			continue
		}
		_, id := s.categoryOf(b, s.merchants[model.MerchantKey(model.MerchantOf(b.Entry, s.ledger.Accounts))])
		if within(weeks, day) {
			inWeeks[id] += b.Cost
		}
		if within(months, day) {
			inMonths[id] += b.Cost
		}
	}
	average := func(sum model.Cents, n int) *model.Cents {
		if n == 0 || sum <= 0 {
			return nil
		}
		mean := s.conv.cents((sum + model.Cents(n)/2) / model.Cents(n))
		if mean <= 0 {
			return nil
		}
		return &mean
	}
	return func(category int64) model.Usual {
		return model.Usual{Week: average(inWeeks[category], len(weeks)), Month: average(inMonths[category], len(months))}
	}
}

// SetLimit keeps a category's limit, typed in the person's currency, in the account's. A figure left as it was
// shown stays as it is stored, and one sent in the account's currency is taken as it is.
func (v *View) SetLimit(ctx context.Context, p model.Person, category int64, in model.LimitInput) error {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return err
	}
	// A removed limit is put back by its stored figure, which the person's currency cannot always tell.
	stored := s.conv.active() && in.Currency == s.own.Code
	own := in.Amount
	if !stored {
		if err := s.readsAs(in.Currency); err != nil {
			return err
		}
		if own, err = s.typed("amount", in.Amount); err != nil {
			return err
		}
	}
	all, err := v.store.Limits(ctx)
	if err != nil {
		return err
	}
	for _, l := range all {
		// Sent back as it was shown, it is still the limit it was.
		if !stored && l.Category == category && in.Amount == s.conv.told(l.Amount) {
			own = l.Amount
		}
	}
	if own <= 0 {
		return &model.FieldError{Field: "amount", Message: "Give an amount above nothing."}
	}
	if own > model.MaxBudget {
		return &model.FieldError{Field: "amount", Message: "That amount is more than the app can hold."}
	}
	return v.store.SetLimit(ctx, model.CategoryLimit{Category: category, Amount: own, Every: in.Every})
}
