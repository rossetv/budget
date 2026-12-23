package rules

import (
	"cmp"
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
	settled   model.Date // no period that begins by this day saves any more
	due       model.GoalWrites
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
	b := &goalBook{at: at, goals: goals.Goals, rates: map[int64][]model.GoalRate{}, saved: map[int64]model.Cents{}, taken: map[model.Date]model.Cents{}}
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
	periods := at.whole
	if b.since != "" {
		// The list begins at the oldest entry, which may come after the first rate or not be there at all.
		periods = append(at.fill(nil, "", periods[0].First.AddDays(-1), b.since), periods...)
	}
	b.pauseReached(at.following().First)
	for _, p := range periods {
		b.settle(p)
	}
	return r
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
	b.due.Settled = append(b.due.Settled, model.SettledPeriod{First: p.First, Last: p.Last})
	b.settled = p.Last
	// Next is not set in the periods put in front of the list.
	b.pauseReached(p.Last.AddDays(1))
}

// asEdited is a copy to try an edited list of budgets on, cut by the day goals go by.
func (b *goalBook) asEdited(l model.Ledger) *goalBook {
	at, book := *b.at, *b
	at.ledger, at.goals, book.at = l, &book, &at
	at.items = at.budgetItems()
	at.divide()
	book.saved, book.rates, book.taken = maps.Clone(b.saved), maps.Clone(b.rates), maps.Clone(b.taken)
	book.due = model.GoalWrites{}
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
	return model.GoalWrites{Moves: slices.Clone(due.Moves), Rates: slices.Clone(due.Rates), Settled: slices.Clone(due.Settled)}
}

// segmentOn is the stretch of a budget that covers a day after the current period.
func (r *Rules) segmentOn(d model.Date) (segment, bool) {
	for _, s := range r.segments {
		if s.from <= d && (s.to == "" || s.to >= d) && s.item != noItem {
			return s, true
		}
	}
	return segment{}, false
}

// following is the period after the current one. A matched one that no transfer has come for yet is taken to
// bring what the last one did.
func (r *Rules) following() period {
	cur := r.whole[len(r.whole)-1]
	s, ok := r.segmentOn(cur.Next)
	if !ok {
		s = segment{Rhythm: cur.rhythm, item: noItem}
	}
	p := r.period(s, cur.Next)
	if p.budget == nil {
		p.budget = s.usual()
	}
	return p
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
	p := r.goals.at.following()
	if p.budget == nil {
		return p.First, nil
	}
	budget := *p.budget
	return p.First, &budget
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
		if s, ok := at.segmentOn(first); ok {
			p = at.period(s, first)
		}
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
	_, budget := r.Next()
	if budget == nil {
		return 0
	}
	every := r.goals.at.following().Every
	free := *budget
	for _, g := range r.goals.goals {
		if g.ID != id {
			set := r.latest(g.ID)
			free -= min(r.Convert(set.Amount, set.Every, every), r.toSave(g, r.goals.saved[g.ID]))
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
	if _, budget := r.Next(); budget != nil {
		_, start := r.Finish(1, 1)
		for _, m := range r.Split(start, *budget) {
			if m.Goal == id {
				return max(room, m.Amount)
			}
		}
	}
	return room
}

// savingStart is the next period that can save, and the rhythm from there.
func (r *Rules) savingStart() (model.Date, model.Rhythm) {
	at := r.goals.at
	p := at.following()
	if p.First <= at.goals.settled {
		return nextStart(p.rhythm, at.goals.settled), p.rhythm
	}
	return p.First, p.rhythm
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
	periods := int((remaining + amount - 1) / amount)
	start, rh := r.savingStart()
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

func (r *Rules) AmountBy(id int64, remaining model.Cents, by model.Date) model.Cents {
	if remaining <= 0 {
		return 0
	}
	room := r.Room(id)
	start, rh := r.savingStart()
	if by < start {
		return min(remaining, room)
	}
	periods := model.Cents(periodsBetween(rh, start, by) + 1)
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
	_, budget := r.Next()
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
	_, budget := r.Next()
	next := at.following()
	set := r.latest(id)
	row.Saving = r.Convert(set.Amount, set.Every, next.Every)
	if set.Amount == 0 {
		row.Resume = r.Convert(set.Resume, set.Every, next.Every)
	}
	if row.Saving > 0 && budget != nil {
		// A budget lowered since can leave the goal less than it is set to save, or nothing.
		for _, m := range at.split(next, *budget, r.latest) {
			if m.Goal == id {
				row.Periods, row.Finish = r.Finish(remaining, m.Amount)
			}
		}
	}
	_, rh := r.savingStart()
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
