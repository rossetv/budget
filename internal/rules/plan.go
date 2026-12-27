package rules

import (
	"cmp"
	"slices"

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
	var stray *model.Rhythm
	last := r.lastSegment(i)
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
		} else if p.frozen && b.Matched && p.rhythm.Every != last.Every {
			stray = &p.rhythm
		}
	}
	if !b.Matched {
		e.Amount, e.Currency = &b.Amount, model.CurrencyOf(b.Currency)
		return e
	}
	e.Pick, e.Amount = b.Pick, latest.budget
	s := last
	// Days kept without a budget in another rhythm than the transfer's are shown as they are: the amount is not theirs.
	if stray != nil {
		e.Rhythm, e.Amount = *stray, nil
		return e
	}
	if e.Periods == 0 {
		e.Rhythm = s.Rhythm
	}
	// Periods frozen in another rhythm had no budget, and the transfer's amount is not theirs.
	if !s.matched || e.Periods > 0 && e.Every != s.Every {
		return e
	}
	e.Source, e.Account = r.payments.fromOf(s.source), accountOf(s.source)
	// The transfer may have come for a period that has not begun, or before this budget did.
	_, topUps, _ := r.asKnown(i).followed(b)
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

// Plan works out the new list. Every finished period of a matched budget is frozen as it shows, so that no later
// transfer touches it; only those the changed budget governs are worked out again first.
func (r *Rules) Plan(e model.BudgetEdit) (model.BudgetPlan, error) {
	after, err := r.edited(e)
	if err != nil {
		return model.BudgetPlan{}, err
	}
	return model.BudgetPlan{Budgets: after.ledger.Budgets, Periods: after.ledger.Kept.Periods}, nil
}

// edited gives the figures as they are once an edit is saved.
func (r *Rules) edited(e model.BudgetEdit) (*Rules, error) {
	items := slices.Clone(r.items)
	// Until setup is done there is only the first budget, which setting it again replaces.
	if e.Op == model.BudgetOpAdd && !r.ledger.Installation.SetUp {
		items = nil
	}
	var old, b *model.BudgetItem
	var was, is model.Span // the days it governed and those it governs now
	if e.Op != model.BudgetOpAdd {
		i := slices.IndexFunc(items, func(b model.BudgetItem) bool { return b.First == e.Was })
		if i < 0 {
			return nil, model.ErrNotFound
		}
		if e.Op == model.BudgetOpRemove && len(items) == 1 {
			return nil, model.ErrOnlyBudget
		}
		item := items[i]
		old, was = &item, model.Span{From: item.First, To: endOf(items, i)}
		items = slices.Delete(items, i, i+1)
	}
	if e.Op != model.BudgetOpRemove {
		item, err := r.itemFrom(e.Input, old)
		if err != nil {
			return nil, err
		}
		i, taken := slices.BinarySearchFunc(items, item.First, func(b model.BudgetItem, d model.Date) int { return cmp.Compare(b.First, d) })
		if taken {
			return nil, model.ErrSameDay
		}
		items = slices.Insert(items, i, item)
		b, is = &item, model.Span{From: item.First, To: endOf(items, i)}
	}
	after := *r
	after.ledger.Budgets, after.items, after.hindsight = items, items, true
	// A matched budget that keeps its transfer changes only on the days it gains or loses, and on those frozen in another
	// rhythm than its own, which are the days from before its transfer was known.
	following := old != nil && b != nil && old.Matched && b.Matched && r.samePick(old.Pick, b.Pick)
	after.ledger.Kept.Periods = after.refrozen(r.Keep().Periods, func(k model.KeptPeriod) bool {
		before, now := old != nil && holds(was, k.First), b != nil && holds(is, k.First)
		return before != now || now && (!following || k.Every != b.Every)
	})
	if old != nil {
		after.rejoin(old.First)
	}
	after.ledger.Kept.Periods = slices.DeleteFunc(after.ledger.Kept.Periods, func(k model.KeptPeriod) bool {
		return k.Last >= r.today && !slices.Contains(r.ledger.Kept.Periods, k) && !after.lost(k)
	})
	after.divide()
	saved := after
	saved.ledger.Kept.Periods, saved.hindsight = after.Keep().Periods, false
	saved.divide()
	// From now on the period of today is cut by what was known as it went. Where that would cut it otherwise than it
	// shows now, because the transfer was recognised only since, it is frozen too.
	now := after.whole[len(after.whole)-1]
	if !now.frozen && now.budget != nil && !sameFigures(now, saved.whole[len(saved.whole)-1]) {
		saved.ledger.Kept.Periods = append(saved.ledger.Kept.Periods, after.kept(now, now.Last))
		saved.divide()
	}
	return &saved, nil
}

func holds(s model.Span, d model.Date) bool { return d >= s.From && (s.To == "" || d <= s.To) }

// samePick also takes the app's choice for the same as the transfer it has chosen.
func (r *Rules) samePick(old, now string) bool {
	chain, _, ok := r.payments.choice()
	return old == now || now == "" && ok && old == r.payments.id(chain[len(chain)-1].stream)
}

// refrozen leaves out the days to be worked out again, but for those whose amount a lost transfer gave. A period that
// two budgets share now is divided between them.
func (r *Rules) refrozen(rows []model.KeptPeriod, again func(model.KeptPeriod) bool) []model.KeptPeriod {
	var out []model.KeptPeriod
	for _, k := range rows {
		for end := k.Last; k.First <= end; k.First = k.Last.AddDays(1) {
			k.Last = k.First
			for next := k.Last.AddDays(1); next <= end && r.itemOn(next) == r.itemOn(k.First); next = next.AddDays(1) {
				k.Last = next
			}
			if !again(k) || r.lost(k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// lost says that a frozen period has an amount its budget can no longer give.
func (r *Rules) lost(k model.KeptPeriod) bool {
	i := r.itemOn(k.First)
	if !k.Matched || k.Budget == nil || i == noItem || !r.items[i].Matched {
		return false
	}
	_, _, ok := r.followed(r.items[i])
	return !ok
}

// rejoin makes whole again the frozen period that was cut where a budget began, once none begins there.
func (r *Rules) rejoin(at model.Date) {
	if at == "" || slices.ContainsFunc(r.items, func(b model.BudgetItem) bool { return b.First == at }) {
		return
	}
	rows := r.ledger.Kept.Periods
	i := slices.IndexFunc(rows, func(k model.KeptPeriod) bool {
		return k.Last.AddDays(1) == at && nextStart(k.Rhythm, k.First) > at || k.First == at && startOf(k.Rhythm, at) < at
	})
	if i < 0 {
		return
	}
	whole := rows[i]
	item := r.itemOn(whole.First)
	switch {
	case whole.Last < at:
		whole.Last = earlier(nextStart(whole.Rhythm, whole.First).AddDays(-1), endOf(r.items, max(item, 0)))
	case r.lost(whole):
		whole.First = max(startOf(whole.Rhythm, at), r.items[item].First)
	default:
		// A matched budget opened here with an earlier amount. Its first period is worked out again.
		r.ledger.Kept.Periods = slices.Delete(rows, i, i+1)
		return
	}
	// It takes in the other part of itself, and stops at any period that is only partly inside.
	for _, k := range rows {
		switch {
		case k.First < whole.First && k.Last >= whole.First:
			whole.First = k.Last.AddDays(1)
		case k.First <= whole.Last && k.Last > whole.Last:
			whole.Last = k.First.AddDays(-1)
		case k.First >= whole.First && k.Last <= whole.Last && whole.Budget == nil:
			whole.Budget, whole.Matched = k.Budget, k.Matched
		}
	}
	rows = slices.DeleteFunc(rows, func(k model.KeptPeriod) bool { return k.First >= whole.First && k.Last <= whole.Last })
	i, _ = slices.BinarySearchFunc(rows, whole.First, func(k model.KeptPeriod, d model.Date) int { return cmp.Compare(k.First, d) })
	r.ledger.Kept.Periods = slices.Insert(rows, i, whole)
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
		if !r.samePick(in.Pick, "") {
			b.Pick = in.Pick
		}
		// Without a transfer to go by yet, weeks from Monday are assumed, as everywhere.
		b.Rhythm = model.DefaultRhythm
		if chain, _, ok := r.followed(b); ok {
			b.Rhythm = chain[len(chain)-1].Rhythm
		} else if old != nil && old.Matched && b.Pick == old.Pick {
			// Its transfer is gone, yet its days can change.
			if validRhythm(old.Rhythm) == nil {
				b.Rhythm = old.Rhythm
			}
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
		_, _, day := dateParts(in.First)
		_, _, next := dateParts(in.First.AddDays(1))
		// On the last day of a shorter month, the later day sent is kept.
		if next != 1 || in.Day < day {
			b.Day = day
		}
	default:
		b.Day = 0
	}
	return b, validRhythm(b.Rhythm)
}

// Outlook compares the periods there are with those after the edit.
func (r *Rules) Outlook(e model.BudgetEdit) (model.BudgetOutlook, error) {
	after, err := r.edited(e)
	if err != nil {
		return model.BudgetOutlook{}, err
	}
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
	from := e.Input.First
	if e.Op == model.BudgetOpRemove {
		from = e.Was
	}
	out.Goals = after.goalsTake(from)
	shown := min(r.ledger.Installation.TrackFrom, r.today)
	for _, p := range r.whole {
		if slices.ContainsFunc(after.whole, func(q period) bool { return sameFigures(p, q) }) {
			continue
		}
		if out.Changes++; out.Span == nil {
			out.Span = &model.Span{From: p.First}
			out.Length = p.Every
		} else if out.Length != p.Every {
			out.Length = ""
		}
		out.Span.To = p.Last
		if shown != "" && p.Last < shown {
			out.Hidden++
		}
	}
	return out, nil
}

// goalsTake is what goals take, once the list is as edited, from the first period they save from that does not end
// before a day: the current one only if it begins today or waits for its transfer, since a change leaves one already
// running alone.
func (r *Rules) goalsTake(from model.Date) *model.GoalsTake {
	book := r.goals.asEdited(r.ledger)
	then := book.at
	if cur := then.whole[len(then.whole)-1]; cur.First == then.today && cur.First > book.settled {
		book.settle(cur)
		if taken := then.takenFrom(cur); taken != 0 && from <= cur.Last {
			return &model.GoalsTake{First: cur.First, Last: cur.Last, Budget: *cur.budget, Saving: taken}
		}
	}
	for p, moves := range then.savings() {
		var taken model.Cents
		for _, m := range moves {
			taken += m.Amount
		}
		if taken != 0 && from <= p.Last {
			return &model.GoalsTake{First: p.First, Last: p.Last, Budget: *p.budget, Saving: taken}
		}
	}
	return nil
}

func sameFigures(p, q period) bool {
	return p.First == q.First && p.Last == q.Last && p.Every == q.Every && p.matched == q.matched &&
		(p.budget == nil) == (q.budget == nil) && (p.budget == nil || *p.budget == *q.budget)
}
