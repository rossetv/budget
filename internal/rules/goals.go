package rules

import (
	"cmp"
	"iter"
	"maps"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

var _ model.GoalRules = (*Rules)(nil)

const (
	// leftoverHistory is how many closed periods say what the household usually has left.
	leftoverHistory = 12
	// enoughHistory is how many of them it takes to say anything.
	enoughHistory = 3
	// lookAhead is how many days off a budget can begin for goals to count on it, some 10 years.
	lookAhead = 3650
)

// sixteenths is each length in sixteenths of a day, so that a month of 365.25/12 days is whole.
var sixteenths = map[model.Length]model.Cents{model.Daily: 16, model.Weekly: 7 * 16, model.Monthly: 487}

type goalBook struct {
	// at is the figures in the zone goals go by, whose today may not be the viewer's.
	at    *Rules
	goals []model.Goal
	// rates holds each goal's, in the order added.
	rates map[int64][]model.GoalRate
	// since is the first day any rate holds from, empty without a rate.
	since     model.Date
	leftovers []model.GoalMove
	taken     map[model.Date]model.Cents // from the budget of the period that begins on a day, in the household currency
	saved     map[int64]model.Cents
	done      []model.SettledPeriod
	took      map[model.Date]bool // the first days of those that saved anything, in whatever currency
	got       map[goalPeriod]bool // the goals that did
	settled   model.Date          // no period that begins by this day saves any more
	due       model.GoalWrites
}

type goalPeriod struct {
	first model.Date
	goal  int64
}

// NewWithGoals is NewWith for a household with goals.
func NewWithGoals(l model.Ledger, now time.Time, days []model.DayRates, goals model.GoalLedger) *Rules {
	r := newRules(l, now, days)
	// What goals do is the same whoever is looking, so it is worked out in one zone, UTC without the admin's.
	zone := cmp.Or(model.ParseTimeZone(goals.Zone), time.UTC)
	at := r
	if zone.String() != now.Location().String() {
		at = newRules(l, now.In(zone), days)
	}
	b := &goalBook{at: at, goals: goals.Goals, rates: map[int64][]model.GoalRate{}, saved: map[int64]model.Cents{}, taken: map[model.Date]model.Cents{},
		done: slices.Clone(goals.Settled), took: map[model.Date]bool{}, got: map[goalPeriod]bool{}}
	r.goals, at.goals = b, b
	for _, rate := range goals.Rates {
		b.rates[rate.Goal] = append(b.rates[rate.Goal], rate)
		if b.since == "" || rate.From < b.since {
			b.since = rate.From
		}
	}
	for _, m := range goals.Moves {
		b.count(m)
	}
	for _, p := range goals.Settled {
		b.settled = max(b.settled, p.Last)
	}
	if goals.Was != nil {
		b.reopen(newRules(*goals.Was, now.In(zone), days))
	}
	periods := at.whole
	if b.since != "" {
		// The list begins at the oldest entry, which may come after the first rate or not be there at all.
		periods = append(at.fill(nil, "", periods[0].First.AddDays(-1), b.since), periods...)
	}
	b.pauseReached(at.today.AddDays(1))
	for _, p := range periods {
		b.settle(p)
	}
	return r
}

// reopen gives goals the days that a change of the budgets cut anew, was being the figures before it: from today where
// it set a period that begins today and nothing was saved from today yet, else from tomorrow.
func (b *goalBook) reopen(was *Rules) {
	open := b.at.today.AddDays(1)
	saved := slices.ContainsFunc(b.done, func(p model.SettledPeriod) bool {
		return b.took[p.First] && p.First <= b.at.today && b.at.today <= p.Last
	})
	if !saved && b.at.setsToday(was) {
		open = b.at.today
	}
	b.due.Open = open
	b.since = min(b.since, open)
	for id, rates := range b.rates {
		rates = slices.Clone(rates)
		for i := range rates {
			rates[i].From = min(rates[i].From, open)
		}
		b.rates[id] = rates
	}
	b.settled = ""
	var done []model.SettledPeriod
	for _, p := range b.done {
		if !b.took[p.First] {
			if p.First >= open {
				continue
			}
			p.Last = min(p.Last, open.AddDays(-1))
		}
		done = append(done, p)
		b.settled = max(b.settled, p.Last)
	}
	b.done = done
}

// setsToday says whether a period begins today that did not before, or not with this budget.
func (r *Rules) setsToday(was *Rules) bool {
	now, old := r.whole[len(r.whole)-1], was.whole[len(was.whole)-1]
	switch {
	case now.First != r.today:
		return false
	case old.First != now.First || old.Every != now.Every || old.matched != now.matched:
		return true
	}
	return now.budget != nil && (old.budget == nil || *old.budget != *now.budget)
}

// settle saves for goals from a period that has begun and is not done with.
func (b *goalBook) settle(p period) {
	if p.budget == nil || p.First <= b.settled || b.since == "" || p.First < b.since {
		return
	}
	for _, m := range b.at.split(p, *p.budget, b.at.rateOn(p.First)) {
		b.due.Moves = append(b.due.Moves, m)
		b.count(m)
	}
	done := model.SettledPeriod{First: p.First, Last: p.Last}
	b.due.Settled, b.done = append(b.due.Settled, done), append(b.done, done)
	b.settled = p.Last
	// Next is not set in the periods put in front of the list. The current period can still be cut short.
	b.pauseReached(min(p.Last, b.at.today).AddDays(1))
}

// asEdited is a copy to try an edited list of budgets on, cut by the day goals go by.
func (b *goalBook) asEdited(l model.Ledger) *goalBook {
	at, book := *b.at, *b
	at.ledger, at.goals, book.at = l, &book, &at
	at.items = at.budgetItems()
	at.divide()
	book.saved, book.rates, book.taken, book.took = maps.Clone(b.saved), maps.Clone(b.rates), maps.Clone(b.taken), maps.Clone(b.took)
	book.got = maps.Clone(b.got)
	book.due = model.GoalWrites{}
	book.reopen(b.at)
	return &book
}

// pauseReached ends from a day on the saving of each goal that has its price, so that it does not start again
// by itself when money is taken out or the price is raised.
func (b *goalBook) pauseReached(from model.Date) {
	for _, g := range b.goals {
		set := b.at.latest(g.ID)
		if set.Amount == 0 || g.Bought != "" || g.Removed != "" || b.saved[g.ID] < g.Price {
			continue
		}
		pause := model.GoalRate{Goal: g.ID, From: from, Resume: set.Amount, Every: set.Every}
		b.rates[g.ID] = append(b.rates[g.ID], pause)
		b.due.Rates = append(b.due.Rates, pause)
	}
}

func (b *goalBook) count(m model.GoalMove) {
	b.saved[m.Goal] += m.Amount
	switch m.Kind {
	case model.MoveLeftover:
		b.leftovers = append(b.leftovers, m)
	case model.MoveSaved:
		b.took[m.First], b.got[goalPeriod{m.First, m.Goal}] = true, true
		i := slices.IndexFunc(b.goals, func(g model.Goal) bool { return g.ID == m.Goal })
		if i >= 0 && b.goals[i].Currency == b.at.currency.Code {
			b.taken[m.First] += m.Amount
		}
	}
}

// takenFrom is what goals took from a period, whatever became of them since.
func (r *Rules) takenFrom(p period) model.Cents {
	if len(r.goals.taken) == 0 {
		return 0
	}
	var sum model.Cents
	// Periods cut anew since can hold the first days of several.
	for day := p.First; day <= p.Last; day = day.AddDays(1) {
		sum += r.goals.taken[day]
	}
	return sum
}

// marked is the money that goals hold of the balance.
func (r *Rules) marked() model.Cents {
	var sum model.Cents
	for _, g := range r.goals.goals {
		if g.Currency == r.currency.Code && g.Bought == "" && g.Removed == "" {
			sum += r.goals.saved[g.ID]
		}
	}
	return sum
}

func (r *Rules) goal(id int64) (model.Goal, bool) {
	i := slices.IndexFunc(r.goals.goals, func(g model.Goal) bool { return g.ID == id && g.Removed == "" })
	if i < 0 {
		return model.Goal{}, false
	}
	return r.goals.goals[i], true
}

// toSave is what a goal can still save: nothing once it is bought, removed, reached or in another currency.
func (r *Rules) toSave(g model.Goal, saved model.Cents) model.Cents {
	if g.Removed != "" || g.Bought != "" || g.Currency != r.currency.Code {
		return 0
	}
	return max(0, g.Price-saved)
}

// rateOn gives each goal's rate in force on a day. A later change wins over an earlier one that was to
// hold from further off, which a new cut of the periods can leave behind.
func (r *Rules) rateOn(day model.Date) func(int64) model.GoalRate {
	return func(id int64) model.GoalRate {
		rates := r.goals.rates[id]
		for i := len(rates) - 1; i >= 0; i-- {
			if rates[i].From <= day {
				return rates[i]
			}
		}
		return model.GoalRate{}
	}
}

// latest is a goal's rate as last set, whether or not it holds yet.
func (r *Rules) latest(id int64) model.GoalRate {
	if rates := r.goals.rates[id]; len(rates) > 0 {
		return rates[len(rates)-1]
	}
	return model.GoalRate{}
}

// split shares a period's budget among the goals, in the order they were added.
func (r *Rules) split(p period, budget model.Cents, rate func(int64) model.GoalRate) []model.GoalMove {
	var out []model.GoalMove
	for _, g := range r.goals.goals {
		set := rate(g.ID)
		amount := min(r.Convert(set.Amount, set.Every, p.Every), r.toSave(g, r.goals.saved[g.ID]), budget)
		if amount <= 0 {
			continue
		}
		budget -= amount
		out = append(out, model.GoalMove{Goal: g.ID, Day: p.First, Kind: model.MoveSaved, Amount: amount, First: p.First, Last: p.Last})
	}
	return out
}

func (r *Rules) Due() model.GoalWrites {
	due := r.goals.due
	return model.GoalWrites{Moves: slices.Clone(due.Moves), Rates: slices.Clone(due.Rates), Settled: slices.Clone(due.Settled), Open: due.Open}
}

// segmentOn is the stretch of a budget, or of days without one, that covers a day.
func (r *Rules) segmentOn(d model.Date) segment {
	return r.segments[slices.IndexFunc(r.segments, func(s segment) bool { return s.to == "" || s.to >= d })]
}

// after is the period that follows one.
func (r *Rules) after(p period) period {
	next := p.Last.AddDays(1)
	return r.withUsual(r.segmentOn(next), next)
}

// withUsual is period, with a matched one that no transfer has come for yet taken to bring what the last one did.
func (r *Rules) withUsual(s segment, day model.Date) period {
	p := r.period(s, day)
	if p.budget == nil {
		p.budget = s.usual()
	}
	return p
}

// savingFrom is the first period with a budget, from one that begins on a day, that has not been saved from.
func (r *Rules) savingFrom(day model.Date) (period, bool) {
	for _, s := range r.segments {
		if s.amount == nil && s.usual() == nil {
			continue
		}
		for first := max(day, s.from); first <= r.today.AddDays(lookAhead) && (s.to == "" || first <= s.to); {
			p := r.withUsual(s, first)
			if p.First > r.goals.settled {
				return p, true
			}
			first = p.Last.AddDays(1)
		}
	}
	return period{}, false
}

// following is the next period that goals can save from, or without one the next, which then has no budget.
func (r *Rules) following() period {
	cur := r.whole[len(r.whole)-1]
	if p, ok := r.savingFrom(cur.Next); ok {
		return p
	}
	p := r.after(cur)
	for p.First <= r.goals.settled {
		p = r.after(p)
	}
	p.budget = nil
	return p
}

// waiting is the current period while its transfer can still come, as goals save from it then.
func (r *Rules) waiting() (period, bool) {
	cur := r.whole[len(r.whole)-1]
	if cur.budget != nil || cur.frozen || cur.First <= r.goals.settled {
		return period{}, false
	}
	s := r.segmentOn(cur.First)
	cur.budget = s.usual()
	slot, ok := slotOf(s.Rhythm, max(cur.First, r.read))
	return cur, cur.budget != nil && ok && slot == cur.First
}

// afterAwaited is these rules once the period that waits for its transfer has saved, or as they are where none waits.
func (r *Rules) afterAwaited() *Rules {
	p, ok := r.waiting()
	if !ok {
		return r
	}
	then, book := *r, *r.goals
	book.saved = maps.Clone(book.saved)
	then.goals = &book
	for _, m := range r.split(p, *p.budget, r.rateOn(p.First)) {
		book.saved[m.Goal] += m.Amount
	}
	return &then
}

// savings gives each period to come with what goals will save from it, for as long as any of them saves.
func (r *Rules) savings() iter.Seq2[period, []model.GoalMove] {
	return func(yield func(period, []model.GoalMove) bool) {
		then, book := *r, *r.goals
		book.saved = maps.Clone(book.saved)
		then.goals = &book
		p, ok := then.waiting()
		if !ok {
			p, ok = then.savingFrom(then.whole[len(then.whole)-1].Next)
		}
		for ; ok && then.saves(p.First); p, ok = then.savingFrom(p.Last.AddDays(1)) {
			moves := then.split(p, *p.budget, then.rateOn(p.First))
			for _, m := range moves {
				book.saved[m.Goal] += m.Amount
			}
			if !yield(p, moves) {
				return
			}
		}
	}
}

// saves says whether any goal is set to save on a day or from a later one.
func (r *Rules) saves(day model.Date) bool {
	return slices.ContainsFunc(r.goals.goals, func(g model.Goal) bool {
		return r.toSave(g, r.goals.saved[g.ID]) > 0 && (r.rateOn(day)(g.ID).Amount > 0 ||
			slices.ContainsFunc(r.goals.rates[g.ID], func(rate model.GoalRate) bool { return rate.Amount > 0 && rate.From > day }))
	})
}

// usual is what the last transfer of a matched stretch brought, nil without one.
func (s segment) usual() *model.Cents {
	if !s.matched || len(s.topUps) == 0 {
		return nil
	}
	amount := s.topUps[len(s.topUps)-1].amount
	return &amount
}

func (r *Rules) GoalsDay() model.GoalRules { return r.goals.at }

func (r *Rules) Next() (model.Date, *model.Cents) {
	at := r.goals.at
	p := at.after(at.whole[len(at.whole)-1])
	if p.budget == nil {
		return p.First, nil
	}
	budget := *p.budget
	return p.First, &budget
}

func (r *Rules) NextSaving() (model.Date, model.Length, *model.Cents) {
	p := r.goals.at.following()
	if p.budget == nil {
		return p.First, p.Every, nil
	}
	budget := *p.budget
	return p.First, p.Every, &budget
}

// closedUnsaved says whether a goal set to save from a settled period got nothing: a change of the budgets closed
// it with nothing saved, or other goals took all of it.
func (r *Rules) closedUnsaved(p model.SettledPeriod, goal int64) bool {
	rate, took := r.rateOn(p.First), r.goals.took[p.First]
	return !r.goals.got[goalPeriod{p.First, goal}] && slices.ContainsFunc(r.goals.goals, func(g model.Goal) bool {
		return (!took || g.ID == goal) && g.Currency == r.currency.Code && rate(g.ID).Amount > 0
	})
}

func (r *Rules) SavesFrom(set model.Date, goal int64) model.Date {
	at := r.goals.at
	var first model.Date
	for _, p := range at.goals.done {
		if p.First >= set && (first == "" || p.First < first) && !at.closedUnsaved(p, goal) {
			first = p.First
		}
	}
	if first != "" {
		return first
	}
	if p, ok := at.waiting(); ok && p.First >= set {
		return p.First
	}
	return at.following().First
}

func (r *Rules) Split(first model.Date, budget model.Cents) []model.GoalMove {
	at := r.goals.at
	if first <= at.goals.settled {
		return nil
	}
	p := at.following()
	if i := slices.IndexFunc(at.whole, func(p period) bool { return p.First == first }); i >= 0 {
		p = at.whole[i]
	} else if p.First != first {
		p = at.period(at.segmentOn(first), first)
	}
	if first > at.today {
		at = at.afterAwaited()
	}
	return at.split(p, budget, at.rateOn(first))
}

func (r *Rules) Convert(amount model.Cents, from, to model.Length) model.Cents {
	f, t := sixteenths[from], sixteenths[to]
	if f == 0 || t == 0 || from == to {
		return amount
	}
	return (2*amount*t + f) / (2 * f)
}

func (r *Rules) Room(id int64) model.Cents {
	_, every, budget := r.NextSaving()
	if budget == nil {
		return 0
	}
	free, then := *budget, r.goals.at.afterAwaited()
	for _, g := range r.goals.goals {
		if g.ID != id {
			set := r.latest(g.ID)
			free -= min(r.Convert(set.Amount, set.Every, every), then.toSave(g, then.goals.saved[g.ID]))
		}
	}
	if id != 0 {
		g, ok := r.goal(id)
		if !ok {
			return 0
		}
		free = min(free, r.toSave(g, r.goals.saved[id]))
	}
	return max(0, free)
}

// Most is the most a goal can be set to save each period: its room or, while it saves, what the next period takes
// for it, if that is more, as after the budget is lowered under what the goals save.
func Most(r model.GoalRules, id int64) model.Cents {
	room := r.Room(id)
	if start, _, budget := r.NextSaving(); budget != nil {
		for _, m := range r.Split(start, *budget) {
			if m.Goal == id {
				return max(room, m.Amount)
			}
		}
	}
	return room
}

// periodsBetween counts how many periods the one holding b comes after the one holding a.
func periodsBetween(rh model.Rhythm, a, b model.Date) int {
	a, b = startOf(rh, a), startOf(rh, b)
	switch rh.Every {
	case model.Weekly:
		return a.DaysTo(b) / 7
	case model.Monthly:
		ay, am, _ := dateParts(a)
		by, bm, _ := dateParts(b)
		return (by-ay)*12 + int(bm-am)
	}
	return a.DaysTo(b)
}

func (r *Rules) Finish(remaining, amount model.Cents) (int, model.Date) {
	if remaining <= 0 {
		return 0, ""
	}
	return finishFrom(r.goals.at.following(), remaining, amount)
}

// finishFrom is Finish for a saving that starts with a period.
func finishFrom(p period, remaining, amount model.Cents) (int, model.Date) {
	periods := int((remaining + amount - 1) / amount)
	start, rh := p.First, p.rhythm
	if periods == 1 {
		return 1, start
	}
	// The date stops some 200 years off, long before it could no longer be written.
	switch rh.Every {
	case model.Weekly:
		return periods, startOf(rh, start).AddDays(7 * min(periods-1, 200*52))
	case model.Monthly:
		y, m, _ := dateParts(startOf(rh, start))
		return periods, monthDay(y, m+time.Month(min(periods-1, 200*12)), rh.Day)
	}
	return periods, start.AddDays(min(periods-1, 200*365))
}

// awaited is the period that waits for its transfer and what a goal takes from it once that comes, by the amount set
// before: 0 where none waits.
func (r *Rules) awaited(id int64) (period, model.Cents) {
	p, ok := r.waiting()
	if !ok {
		return p, 0
	}
	for _, m := range r.split(p, *p.budget, r.rateOn(p.First)) {
		if m.Goal == id {
			return p, m.Amount
		}
	}
	return p, 0
}

func (r *Rules) Earliest(id int64) model.Date {
	at := r.goals.at
	g, ok := at.goal(id)
	if !ok {
		return ""
	}
	p, taken := at.awaited(id)
	remaining := at.toSave(g, at.goals.saved[id]) - taken
	if taken > 0 && remaining == 0 {
		return p.First
	}
	most := Most(at, id)
	if most <= 0 {
		return ""
	}
	_, finish := at.Finish(remaining, most)
	// As it is set it can be sooner: its share grows where the period that waits ends another goal.
	if _, set := at.finishOf(id, at.toSave(g, at.goals.saved[id])); set != "" && set < finish {
		return set
	}
	return finish
}

func (r *Rules) AmountBy(id int64, remaining model.Cents, by model.Date) model.Cents {
	if remaining <= 0 {
		return 0
	}
	room := r.Room(id)
	start := r.goals.at.following()
	if by < start.First {
		return min(remaining, room)
	}
	periods := model.Cents(periodsBetween(start.rhythm, start.First, by) + 1)
	return min((remaining+periods-1)/periods, room)
}

// clamped says whether the tracking start cuts the oldest period shown, whose leftover then says nothing.
func (r *Rules) clamped() bool {
	return len(r.periods) > 0 && r.periods[0].First != r.whole[len(r.whole)-len(r.periods)].First
}

// usuallyLeft is the middle of what the last closed periods from since on had left before goals took of them,
// so that saving does not change it, each as of the length of the period to come, 0 when there is too little to go by.
func (r *Rules) usuallyLeft(since model.Date) model.Cents {
	every := r.following().Every
	clamped := r.clamped()
	var left []model.Cents
	for ago := 1; ago <= min(leftoverHistory, r.Oldest()); ago++ {
		if clamped && ago == r.Oldest() {
			break
		}
		if p := r.Period(ago); p.LeftOver != nil && p.First >= since {
			left = append(left, r.Convert(*p.LeftOver+p.Saving, p.Every, every))
		}
	}
	if len(left) < enoughHistory {
		return 0
	}
	slices.Sort(left)
	return max(0, (left[(len(left)-1)/2]+left[len(left)/2])/2)
}

// roundDown takes an amount down to 1, 5, 10, 50, 100 and so on whole units, at most a tenth of it.
func roundDown(amount, unit model.Cents) model.Cents {
	step := unit
	for five := true; ; five = !five {
		next := step * 2
		if five {
			next = step * 5
		}
		if next > amount/10 {
			return amount / step * step
		}
		step = next
	}
}

func (r *Rules) Presets(id int64, remaining model.Cents, since model.Date, in model.Currency, show func(model.Cents) model.Cents) []model.GoalPreset {
	_, _, budget := r.NextSaving()
	if budget == nil || remaining <= 0 {
		return nil
	}
	unit := model.Cents(1)
	for range in.Decimals {
		unit *= 10
	}
	most := show(min(Most(r, id), remaining)) / unit * unit
	switch {
	case most < unit:
		return nil
	case most == unit:
		return []model.GoalPreset{{Kind: model.PresetBalanced, Amount: most}}
	}
	left := show(r.goals.at.usuallyLeft(since))
	if left == 0 {
		left = show(*budget) / 5
	}
	from := [3]model.Cents{left / 4, left / 2, left / 4 * 3}
	out := []model.GoalPreset{{Kind: model.PresetEasy}, {Kind: model.PresetBalanced}, {Kind: model.PresetFast}}
	var last model.Cents
	for i := range out {
		last = max(roundDown(from[i], unit), last+unit)
		out[i].Amount = last
	}
	// From the top down, so that the amounts stay apart where there is little to take. Balanced and Easy also
	// take at least two and three periods, so that something cheap is not offered three ways to pay it at once.
	price, below := show(remaining), most
	for i := range out {
		parts := model.Cents(i+1) * unit
		out[2-i].Amount = min(out[2-i].Amount, below, (price+parts-1)/parts*unit)
		below = out[2-i].Amount - unit
	}
	if out[0].Amount <= 0 {
		return out[1:]
	}
	return out
}

func (r *Rules) Goal(id int64) (model.GoalRow, error) {
	g, ok := r.goal(id)
	if !ok {
		return model.GoalRow{}, model.ErrNotFound
	}
	saved := r.goals.saved[id]
	row := model.GoalRow{
		ID: id, GoalDetails: g.GoalDetails, Currency: r.currency, Saved: saved, Bought: g.Bought, Purchase: g.Purchase,
		State: model.GoalNoPlan, Room: r.Room(id),
	}
	row.Dormant = g.Currency != r.currency.Code
	if row.Dormant {
		row.Currency = model.CurrencyOf(g.Currency)
	}
	switch {
	case g.Bought != "":
		row.State = model.GoalBought
		return row, nil
	case saved >= g.Price:
		row.State = model.GoalDone
		return row, nil
	case row.Dormant:
		return row, nil
	}
	remaining := g.Price - saved
	at := r.goals.at
	row.Ready = remaining <= at.Now().Extra
	next := at.following()
	set := r.latest(id)
	row.Saving = r.Convert(set.Amount, set.Every, next.Every)
	if set.Amount == 0 {
		row.Resume = r.Convert(set.Resume, set.Every, next.Every)
	}
	if row.Saving > 0 {
		row.Periods, row.Finish = at.finishOf(id, remaining)
		row.From = next.First
		if p, taken := at.awaited(id); taken > 0 {
			if before := at.rateOn(p.First)(id); r.Convert(before.Amount, before.Every, next.Every) == row.Saving {
				row.From = p.First
			}
		}
	}
	rh := next.rhythm
	switch {
	case g.Target != "" && g.Target < at.today:
		row.State, row.Off = model.GoalOverDate, max(1, periodsBetween(rh, g.Target, at.today))
	case set.Amount == 0 && set.Resume > 0:
		row.State = model.GoalPaused
	case set.Amount == 0:
	case row.Finish == "":
		row.State = model.GoalNoRoom
	case g.Target == "":
		row.State = model.GoalSaving
	default:
		switch off := periodsBetween(rh, g.Target, row.Finish); {
		case off > 0:
			row.State, row.Off = model.GoalLate, off
		case off >= -1:
			row.State = model.GoalOnTrack
		default:
			row.State, row.Off = model.GoalEarly, -off
		}
	}
	return row, nil
}

// finishOf is how many more periods a goal saves in, and the first day of the last one. It is 0 and empty where the
// first period that its amount holds in leaves it nothing, as a budget lowered since can.
func (r *Rules) finishOf(id int64, remaining model.Cents) (int, model.Date) {
	before := 0
	for p, moves := range r.savings() {
		// A period that waits for its transfer shares it as set before, and what it brings can end another goal.
		if p.First > r.today && p.First >= r.latest(id).From {
			for _, m := range moves {
				if m.Goal == id {
					periods, finish := finishFrom(p, remaining, m.Amount)
					return before + periods, finish
				}
			}
			break
		}
		// Until then it saves what it was set to before.
		for _, m := range moves {
			if m.Goal != id {
				continue
			}
			before++
			if remaining -= m.Amount; remaining == 0 {
				return before, p.First
			}
		}
	}
	return 0, ""
}

// takes says why a goal takes no money, in or out.
func (r *Rules) takes(id int64) (model.Goal, error) {
	g, ok := r.goal(id)
	switch {
	case !ok:
		return g, model.ErrNotFound
	case g.Bought != "":
		return g, model.ErrBought
	case g.Currency != r.currency.Code:
		return g, model.ErrOtherCurrency
	}
	return g, nil
}

func (r *Rules) CheckPutIn(id int64, amount model.Cents) error {
	g, err := r.takes(id)
	if err != nil {
		return err
	}
	needed := g.Price - r.goals.saved[id]
	switch {
	case needed <= 0:
		return model.ErrPriceSaved
	case amount <= 0 || amount > needed || amount > r.goals.at.Now().Extra:
		return model.ErrNotEnough
	}
	return nil
}

func (r *Rules) CheckTakeOut(id int64, amount model.Cents) error {
	_, err := r.takes(id)
	if err == nil && (amount <= 0 || amount > r.goals.saved[id]) {
		err = model.ErrNotEnough
	}
	return err
}

func (r *Rules) Leftover() *model.GoalLeftover {
	at := r.goals.at
	if at.Oldest() < 1 || at.Oldest() == 1 && at.clamped() {
		return nil
	}
	left := at.Period(1).LeftOver
	if left == nil {
		return nil
	}
	p := at.whole[len(at.whole)-2]
	if slices.ContainsFunc(at.goals.leftovers, func(m model.GoalMove) bool { return m.First <= p.Last && m.Last >= p.First }) {
		return nil
	}
	var needed model.Cents
	for _, g := range r.goals.goals {
		needed = max(needed, r.toSave(g, r.goals.saved[g.ID]))
	}
	amount := min(*left, at.Now().Extra, needed)
	if amount <= 0 {
		return nil
	}
	return &model.GoalLeftover{Amount: amount, First: p.First, Last: p.Last}
}

// nextBudget is what can be spent of the next period's budget, only while goals make it differ from the
// current one's.
func (r *Rules) nextBudget() *model.Cents {
	at := r.goals.at
	cur := at.Period(0)
	first, budget := r.Next()
	if cur.Budget == nil || budget == nil {
		return nil
	}
	var taken model.Cents
	for _, m := range r.Split(first, *budget) {
		taken += m.Amount
	}
	next := *budget - taken
	if taken == cur.Saving || next == *cur.Budget {
		return nil
	}
	return &next
}
