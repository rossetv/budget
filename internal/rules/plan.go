package rules

import (
	"cmp"
	"slices"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

// Budgets lists every budget, newest first.
func (r *Rules) Budgets() model.BudgetList {
	list := model.BudgetList{Entries: []model.BudgetEntry{}}
	now := r.itemOn(r.today)
	for i := range slices.Backward(r.items) {
		e := r.entry(i)
		switch {
		case i > now:
			e.Phase = model.BudgetLater
		case i == now:
			e.Phase = model.BudgetNow
			list.Current = &e
		default:
			e.Phase = model.BudgetEarlier
		}
		if i == now+1 {
			list.Next = &e
		}
		list.Entries = append(list.Entries, e)
	}
	return list
}

func (r *Rules) entry(i int) model.BudgetEntry {
	b := r.items[i]
	e := model.BudgetEntry{First: b.First, Last: endOf(r.items, i), Matched: b.Matched, Currency: r.currency, Rhythm: b.Rhythm}
	var latest period // the latest with a budget
	for _, p := range r.whole {
		if p.item != i {
			continue
		}
		e.Periods++
		if b.Matched {
			e.Rhythm = p.rhythm
		}
		if p.budget != nil {
			latest = p
		}
	}
	if !b.Matched {
		e.Amount, e.Currency = &b.Amount, model.CurrencyOf(b.Currency)
		return e
	}
	e.Pick, e.Amount = strings.TrimSuffix(b.Pick, withMoves), latest.budget
	s := r.lastSegment(i)
	if e.Periods == 0 {
		e.Rhythm = s.Rhythm
	}
	if !s.matched {
		return e
	}
	e.Source = r.payments.fromOf(s.source)
	// The transfer may have come for a period that has not begun, or before this budget did.
	_, topUps, _ := r.followed(b)
	for _, t := range topUps {
		if t.slot > latest.Last && (e.Last == "" || t.slot <= e.Last) {
			amount := t.amount
			e.Amount = &amount
		}
	}
	return e
}

func (r *Rules) lastSegment(item int) segment {
	var last segment
	for _, s := range r.segments {
		if s.item == item {
			last = s
		}
	}
	return last
}

// Plan works out the new list, and which kept periods are to be worked out again.
func (r *Rules) Plan(e model.BudgetEdit) (model.BudgetPlan, error) {
	items := slices.Clone(r.items)
	// Until setup is done there is only the first budget, which setting it again replaces.
	if e.Op == model.BudgetOpAdd && !r.ledger.Installation.SetUp {
		items = nil
	}
	var old *model.BudgetItem
	var spans []model.Span
	if e.Op != model.BudgetOpAdd {
		i := slices.IndexFunc(items, func(b model.BudgetItem) bool { return b.First == e.Was })
		if i < 0 {
			return model.BudgetPlan{}, model.ErrNotFound
		}
		if e.Op == model.BudgetOpRemove && len(items) == 1 {
			return model.BudgetPlan{}, model.ErrOnlyBudget
		}
		was := items[i]
		old = &was
		spans = append(spans, model.Span{From: was.First, To: endOf(items, i)})
		items = slices.Delete(items, i, i+1)
	}
	if e.Op != model.BudgetOpRemove {
		b, err := r.itemFrom(e.Input, old)
		if err != nil {
			return model.BudgetPlan{}, err
		}
		i, taken := slices.BinarySearchFunc(items, b.First, func(b model.BudgetItem, d model.Date) int { return cmp.Compare(b.First, d) })
		if taken {
			return model.BudgetPlan{}, model.ErrSameDay
		}
		items = slices.Insert(items, i, b)
		spans = append(spans, model.Span{From: b.First, To: endOf(items, i)})
	}
	// A period that a budget cut short is whole again once that budget no longer begins there.
	if old != nil && old.First != "" && (e.Op == model.BudgetOpRemove || e.Input.First > old.First) {
		for _, k := range r.ledger.Kept.Periods {
			if k.Last.AddDays(1) == old.First && nextStart(k.Rhythm, k.First) > old.First {
				spans[0].From = k.First
			}
		}
	}
	r.settlePicks(items)
	plan := model.BudgetPlan{Budgets: items}
	forget := spans[0]
	for _, s := range spans[1:] {
		forget.From = min(forget.From, s.From)
		if s.To == "" || forget.To != "" && s.To > forget.To {
			forget.To = s.To
		}
	}
	if slices.ContainsFunc(r.ledger.Kept.Periods, func(k model.KeptPeriod) bool { return touches(forget, k) }) {
		plan.Forget = &forget
	}
	return plan, nil
}

func touches(s model.Span, k model.KeptPeriod) bool {
	return k.Last >= s.From && (s.To == "" || k.First <= s.To)
}

// itemFrom checks a budget as given. old is the one it takes the place of, if any.
func (r *Rules) itemFrom(in model.BudgetInput, old *model.BudgetItem) (model.BudgetItem, error) {
	b := model.BudgetItem{First: in.First, Budget: model.Budget{Matched: in.Matched}}
	if in.First != "" {
		if _, err := model.ParseDate(string(in.First)); err != nil {
			return b, err
		}
	}
	if in.Matched {
		chain, _, ok := r.payments.choice()
		switch {
		case old != nil && old.Matched && in.Pick != "" && in.Pick == strings.TrimSuffix(old.Pick, withMoves):
			b.Pick = old.Pick
		case in.Pick != "" && (!ok || in.Pick != r.payments.id(chain[len(chain)-1].stream)):
			b.Pick = in.Pick
		}
		// Without a transfer to go by yet, weeks from Monday are assumed, as everywhere.
		b.Rhythm = model.DefaultRhythm
		if chain, _, ok := r.followed(b); ok {
			b.Rhythm = chain[len(chain)-1].Rhythm
		} else if b.Pick != "" {
			return b, model.ErrNotFound
		}
		return b, nil
	}
	if in.Amount <= 0 {
		return b, errNoAmount
	}
	b.Amount, b.Currency, b.Rhythm = in.Amount, r.currency.Code, in.Rhythm
	switch {
	case in.First == "":
	// The 31st stays the 31st where the budget begins on the last day of a shorter month.
	case old != nil && !old.Matched && old.First == in.First && old.Every == in.Every:
		b.Rhythm = old.Rhythm
	case in.Every == model.Weekly:
		b.Day = weekdayNumber(in.First)
	case in.Every == model.Monthly:
		_, _, b.Day = dateParts(in.First)
	default:
		b.Day = 0
	}
	return b, validRhythm(b.Rhythm)
}

// settlePicks ties every matched budget that another follows to the transfer it follows now, so that a later choice
// of the app leaves it alone. The last one goes on with the app's choice while that is the same.
func (r *Rules) settlePicks(items []model.BudgetItem) {
	chain, _, ok := r.payments.choice()
	if !ok {
		return
	}
	settled := r.payments.id(chain[0].stream) + withMoves
	for i := range items {
		b, last := &items[i], i == len(items)-1
		switch {
		case !b.Matched:
		case !last && b.Pick == "":
			b.Pick = settled
		case last && b.Pick == settled:
			b.Pick = ""
		}
	}
}

// Outlook compares the periods there are with those after the edit.
func (r *Rules) Outlook(e model.BudgetEdit) (model.BudgetOutlook, error) {
	plan, err := r.Plan(e)
	if err != nil {
		return model.BudgetOutlook{}, err
	}
	after := r.with(plan)
	var out model.BudgetOutlook
	if e.Op != model.BudgetOpRemove {
		i := slices.IndexFunc(after.items, func(b model.BudgetItem) bool { return b.First == e.Input.First })
		first := after.segments[slices.IndexFunc(after.segments, func(s segment) bool { return s.item == i })]
		out.Rhythm, out.Until = after.lastSegment(i).Rhythm, endOf(after.items, i)
		if i > 0 {
			out.Before = e.Input.First.AddDays(-1)
		}
		if first.matched && e.Input.First != "" && startOf(first.Rhythm, e.Input.First) != e.Input.First {
			if next := nextStart(first.Rhythm, e.Input.First); out.Until == "" || next <= out.Until {
				out.Opens = next
			}
		}
	}
	for _, p := range r.periods {
		if slices.ContainsFunc(after.periods, func(q period) bool { return sameFigures(p, q) }) {
			continue
		}
		if out.Changes++; out.Span == nil {
			out.Span = &model.Span{From: p.First}
		}
		out.Span.To = p.Last
	}
	return out, nil
}

func sameFigures(p, q period) bool {
	return p.First == q.First && p.Last == q.Last && p.Every == q.Every && p.matched == q.matched &&
		(p.budget == nil) == (q.budget == nil) && (p.budget == nil || *p.budget == *q.budget)
}

// with gives the figures once a plan is saved.
func (r *Rules) with(plan model.BudgetPlan) *Rules {
	after := *r
	after.ledger.Budgets = plan.Budgets
	after.ledger.Kept.Periods = slices.DeleteFunc(slices.Clone(r.ledger.Kept.Periods), func(k model.KeptPeriod) bool {
		return plan.Forget != nil && touches(*plan.Forget, k)
	})
	after.divide()
	return &after
}
