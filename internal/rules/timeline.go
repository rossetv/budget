package rules

import (
	"cmp"
	"slices"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

const (
	// noItem stands for the days no budget covers.
	noItem = -1
	// withMoves ends the stored pick that came of the app's own choice: the rest names the stream it began with,
	// and every move since is followed. A pick of the admin's stays with its one stream.
	withMoves = "+moves"
	// goneStream is the pick of a kept matched budget whose transfer is no longer known.
	goneStream = "gone"
)

// segment is a stretch of days whose periods are cut by one rhythm and get their budget one way.
type segment struct {
	from, to model.Date // empty without a beginning or an end
	model.Rhythm
	amount  *model.Cents // of each period, where the top-ups give none
	topUps  []topUp
	matched bool
	source  string // of the transfer it follows
	item    int    // into Rules.items, or noItem
}

// divide works out the list of budgets and every period, and applies the tracking start last.
func (r *Rules) divide() {
	r.items = r.budgetItems()
	r.stream, r.topUps, r.matched = nil, nil, false
	if i := r.itemOn(r.today); i != noItem && r.items[i].Matched {
		if chain, topUps, ok := r.followed(r.items[i]); ok {
			r.stream, r.topUps, r.matched = &chain[len(chain)-1].stream, topUps, true
		}
	}
	r.segments = r.cutList()
	r.whole = r.timeline()
	r.periods = slices.Clone(r.whole)
	// A clock set back can leave the start after today, whose period stays.
	if from := min(r.ledger.Installation.TrackFrom, r.today); from != "" {
		r.periods = slices.DeleteFunc(r.periods, func(p period) bool { return p.Last < from })
		r.periods[0].First = max(r.periods[0].First, from)
	}
}

// budgetItems is the stored list, with the runs of like kept periods from before it in front. Those hold the
// budgets of an installation from before there was a list. With nothing stored the app looks for a transfer itself.
func (r *Rules) budgetItems() []model.BudgetItem {
	stored := r.ledger.Budgets
	if len(stored) == 0 {
		stored = []model.BudgetItem{{Budget: model.Budget{Matched: true}}}
	}
	var out []model.BudgetItem
	var run []model.KeptPeriod
	end := func() {
		if len(run) > 0 && run[0].Matched {
			out[len(out)-1].Pick = r.pickOf(run)
		}
		run = nil
	}
	for i, k := range r.ledger.Kept.Periods {
		if k.First >= stored[0].First {
			break
		}
		if !k.Matched && (k.Budget == nil || *k.Budget <= 0) {
			end()
			continue
		}
		if len(run) > 0 && alike(run[0], k) {
			run = append(run, k)
			continue
		}
		end()
		run = []model.KeptPeriod{k}
		item := model.BudgetItem{First: k.First, Budget: model.Budget{Matched: k.Matched, Rhythm: k.Rhythm}}
		if i == 0 {
			item.First = ""
		}
		if !k.Matched {
			item.Amount, item.Currency = *k.Budget, k.Currency
		}
		out = append(out, item)
	}
	end()
	return append(out, stored...)
}

// alike says whether two kept periods are of one budget. A matched one can bring another amount each time.
func alike(a, b model.KeptPeriod) bool {
	return a.Matched == b.Matched && a.Rhythm == b.Rhythm && (a.Matched || a.Currency == b.Currency && *a.Budget == *b.Budget)
}

// pickOf finds the transfer that brought the latest budget of a run of kept periods.
func (r *Rules) pickOf(run []model.KeptPeriod) string {
	var last model.KeptPeriod
	for _, k := range run {
		if k.Budget != nil {
			last = k
		}
	}
	if last.Budget == nil {
		return ""
	}
	brought := func(topUps []topUp) bool {
		return slices.ContainsFunc(topUps, func(t topUp) bool {
			return t.slot >= last.First && t.slot <= last.Last && t.amount == *last.Budget
		})
	}
	if _, topUps, _ := r.payments.choice(); brought(topUps) {
		return ""
	}
	for _, s := range r.payments.streams() {
		if brought(r.payments.pick([]reign{{stream: s}})) {
			return r.payments.id(s)
		}
	}
	return goneStream
}

// itemOn gives the budget that covers a day.
func (r *Rules) itemOn(d model.Date) int {
	i := len(r.items) - 1
	for i >= 0 && r.items[i].First > d {
		i--
	}
	return i
}

// endOf gives the last day of a budget, empty for the last one.
func endOf(items []model.BudgetItem, i int) model.Date {
	if i+1 == len(items) {
		return ""
	}
	return items[i+1].First.AddDays(-1)
}

// earlier is the first of two ends, of which an empty one is no end.
func earlier(a, b model.Date) model.Date {
	if a == "" || b != "" && b < a {
		return b
	}
	return a
}

// keptNow leaves out kept periods after today, which a clock set back can leave.
func (r *Rules) keptNow() []model.KeptPeriod {
	k := r.ledger.Kept.Periods
	for len(k) > 0 && k[len(k)-1].First > r.today {
		k = k[:len(k)-1]
	}
	return k
}

// cutList turns the list into segments that follow each other without a gap.
func (r *Rules) cutList() []segment {
	var out []segment
	for i := range r.items {
		out = append(out, r.cutItem(i)...)
	}
	first := r.items[0].First
	// Days older than all that is kept are cut as the oldest kept period was, and have no budget.
	kept := r.keptNow()
	old := len(kept) > 0 && (len(r.items) == 1 || kept[0].First < r.items[1].First)
	switch {
	case first != "" && old:
		out = append([]segment{{to: first.AddDays(-1), Rhythm: kept[0].Rhythm, item: noItem}}, out...)
	case first != "":
		out = append([]segment{{to: first.AddDays(-1), Rhythm: out[0].Rhythm, item: noItem}}, out...)
	case old:
		out = slices.DeleteFunc(out, func(s segment) bool { return s.to != "" && s.to < kept[0].First })
		out[0].from = kept[0].First
		out = append([]segment{{to: kept[0].First.AddDays(-1), Rhythm: kept[0].Rhythm}}, out...)
	}
	return out
}

func (r *Rules) cutItem(i int) []segment {
	b, to := r.items[i], endOf(r.items, i)
	if !b.Matched && b.Currency == r.currency.Code && validRhythm(b.Rhythm) == nil && b.Amount > 0 {
		return []segment{{from: b.First, to: to, Rhythm: b.Rhythm, amount: &b.Amount, item: i}}
	}
	chain, topUps, ok := r.followed(b)
	if b.Matched && ok {
		return matchedSegments(b, to, i, chain, topUps)
	}
	// No budget is known: cut as what was kept just before, as its lost transfer came, or as a week from Monday.
	s := segment{from: b.First, to: to, Rhythm: model.DefaultRhythm, item: i}
	if b.Matched && validRhythm(b.Rhythm) == nil {
		s.Rhythm = b.Rhythm
	}
	for _, k := range r.keptNow() {
		if k.Last.AddDays(1) >= b.First && (to == "" || k.First <= to) {
			s.Rhythm = k.Rhythm
		}
	}
	return []segment{s}
}

func matchedSegments(b model.BudgetItem, to model.Date, item int, chain []reign, topUps []topUp) []segment {
	var out []segment
	for j, reign := range chain {
		s := segment{from: max(b.First, reign.from), to: to, Rhythm: reign.Rhythm, topUps: topUps, matched: true, source: reign.source, item: item}
		if j+1 < len(chain) {
			s.to = earlier(to, chain[j+1].from.AddDays(-1))
		}
		if s.to != "" && s.to < s.from {
			continue
		}
		// One that begins between two transfers opens with what the last one before it brought. A list made from
		// the single budget there once was has no rhythm stored here, and goes on without a budget as it did.
		if len(out) == 0 && b.First != "" && validRhythm(b.Rhythm) == nil && startOf(s.Rhythm, b.First) < b.First {
			opening := s
			opening.topUps = nil
			opening.to = earlier(s.to, nextStart(s.Rhythm, b.First).AddDays(-1))
			for _, t := range topUps {
				if t.slot < b.First {
					amount := t.amount
					opening.amount = &amount
				}
			}
			out = append(out, opening)
			if opening.to == s.to {
				continue
			}
			s.from = opening.to.AddDays(1)
		}
		out = append(out, s)
	}
	return out
}

// followed is the stream a budget follows: the one picked, which only changes its amount, or the app's own choice
// with its moves.
func (r *Rules) followed(b model.BudgetItem) ([]reign, []topUp, bool) {
	if b.Pick == "" {
		return r.payments.choice()
	}
	id, moves := strings.CutSuffix(b.Pick, withMoves)
	for _, s := range r.payments.streams() {
		if r.payments.id(s) != id {
			continue
		}
		chain := []reign{{stream: s}}
		if !moves {
			return chain, r.payments.pick(chain), true
		}
		chain, topUps := r.payments.follow(s)
		return chain, topUps, true
	}
	return nil, nil, false
}

// timeline divides every day from the oldest to today into periods: the kept ones as they were, and between and
// after them those of the list.
func (r *Rules) timeline() []period {
	kept := r.keptNow()
	// Entries dated after today leave no day to cut from, so the first period never starts later than today's.
	reach := min(cmp.Or(r.first, r.today), r.today)
	if len(kept) > 0 {
		reach = min(reach, kept[0].First)
	}
	var out []period
	from := model.Date("")
	for _, k := range kept {
		out = r.fill(out, from, k.First.AddDays(-1), reach)
		p := period{Period: model.Period{First: k.First, Last: k.Last, Every: k.Every, TopUp: k.Matched}, rhythm: k.Rhythm, matched: k.Matched, item: r.itemOn(k.First), frozen: true}
		if k.Budget != nil && k.Currency == r.currency.Code {
			amount := *k.Budget
			p.budget = &amount
		}
		out = append(out, p)
		from = k.Last.AddDays(1)
	}
	out = r.fill(out, from, "", reach)
	for i := range out {
		p := &out[i]
		p.Ago, p.Next = len(out)-1-i, p.Last.AddDays(1)
		if i+1 < len(out) {
			if n := out[i+1]; n.item != noItem {
				p.NextEvery, p.NextTopUp = n.Every, n.TopUp
			}
			continue
		}
		for _, s := range r.segments {
			if s.from <= p.Next && (s.to == "" || s.to >= p.Next) && s.item != noItem {
				p.NextEvery, p.NextTopUp = s.Every, s.matched
			}
		}
	}
	return out
}

// fill adds the periods of the list from one day to another, beginning with the one that holds reach.
func (r *Rules) fill(out []period, from, to, reach model.Date) []period {
	for _, s := range r.segments {
		s.from, s.to = max(s.from, from), earlier(s.to, to)
		if s.to != "" && s.to < reach {
			continue
		}
		if s.from < reach {
			s.from = max(s.from, startOf(s.Rhythm, reach))
		}
		out = r.cut(out, s)
	}
	return out
}

// cut adds the periods of a segment, none of which begins after today.
func (r *Rules) cut(out []period, s segment) []period {
	for day := s.from; day <= r.today && (s.to == "" || day <= s.to); {
		last := earlier(s.to, nextStart(s.Rhythm, day).AddDays(-1))
		p := period{Period: model.Period{First: day, Last: last, Every: s.Every, TopUp: s.matched}, rhythm: s.Rhythm, budget: s.amount, matched: s.matched, item: s.item}
		for _, t := range s.topUps {
			if t.slot >= p.First && t.slot <= p.Last {
				amount := t.amount
				p.budget = &amount
			}
		}
		out = append(out, p)
		day = last.AddDays(1)
	}
	return out
}
