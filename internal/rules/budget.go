// Package rules works out the figures from a model.Ledger as of one moment: spending, periods, the budget, Extra
// and the pace. It knows nothing of who is looking.
package rules

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rates"
)

// Rules is model.Rules.
type Rules struct {
	ledger   model.Ledger
	today    model.Date
	currency model.Currency
	sorter   *sorter
	moves    []model.Move
	spending []model.Spending
	payments *payments
	periods  []period // oldest first, the current one last
	balance  model.Now
	// what the budget in use follows
	stream  *stream
	topUps  []topUp
	matched bool
}

var _ model.Rules = (*Rules)(nil)

type period struct {
	model.Period
	rhythm  model.Rhythm
	budget  *model.Cents
	matched bool
}

// ratesMonths is how long after they were published the packed exchange rates still name a currency.
const ratesMonths = 6

// New works everything out as of now, with days and times in now's time zone.
func New(l model.Ledger, now time.Time) *Rules { return NewWith(l, now, reference()) }

// NewWith is New with a table of exchange rates handed in instead of the packed one.
func NewWith(l model.Ledger, now time.Time, packed rates.Table) *Rules {
	r := &Rules{ledger: l, today: model.DateOf(now)}
	var list []rates.Currency
	if published, err := time.Parse(time.DateOnly, packed.Date); err == nil && r.today <= model.DateOf(published.AddDate(0, ratesMonths, 0)) {
		list = packed.Currencies
	}
	for _, a := range l.Accounts {
		if a.Counts && a.Currency != "" {
			r.currency = model.CurrencyOf(a.Currency)
		}
		if a.InFigures() && a.Currency == r.currency.Code {
			r.balance.Balance += a.Amount
			r.balance.Booked = r.balance.Booked || a.Booked
		}
	}
	r.sorter = newSorter(l, r.currency.Code)
	all, moves := r.sorter.sort(l, now.Location())
	r.moves = moves
	for _, x := range all {
		if x.kind != kindSpending && x.kind != kindRefund {
			continue
		}
		cost := x.Amount
		if x.kind == kindRefund {
			cost = -cost
		}
		r.spending = append(r.spending, model.Spending{
			Entry: x.Entry, Cost: cost, Way: r.sorter.wayOf(x.Entry), Other: r.sorter.otherSide(x.Entry), At: x.at,
			Original: paidIn(x.Entry, r.currency, list),
		})
	}
	slices.SortFunc(r.spending, func(a, b model.Spending) int {
		return cmp.Or(cmp.Compare(b.Day(), a.Day()), b.At.Compare(a.At), cmp.Compare(a.Account, b.Account), cmp.Compare(a.Key, b.Key))
	})
	r.payments = newPayments(r.sorter.arrivals(all, r.today), r.today)
	r.periods = r.timeline(l.Budget, oldest(all, l.Kept))
	return r
}

func oldest(all []sorted, k model.Kept) model.Date {
	var first model.Date
	for _, x := range all {
		if x.kind != kindIgnored && (first == "" || x.Day() < first) {
			first = x.Day()
		}
	}
	if len(k.Periods) > 0 && (first == "" || k.Periods[0].First < first) {
		first = k.Periods[0].First
	}
	return first
}

// segment is a stretch of days whose periods are cut by one rhythm and get their budget one way.
type segment struct {
	from, to model.Date // to is empty for the one that holds today
	model.Rhythm
	amount  *model.Cents // set by hand
	topUps  []topUp      // matched
	matched bool
}

// timeline cuts every day from the oldest into periods: the kept ones as they were, then those of the budget in use.
func (r *Rules) timeline(b model.Budget, first model.Date) []period {
	var out []period
	kept := r.ledger.Kept.Periods
	// Entries dated after today leave no day to cut from, so the first period never starts later than today's.
	reach := min(cmp.Or(first, r.today), r.today)
	from := model.Date("")
	if len(kept) > 0 {
		if first != "" && first < kept[0].First {
			out = r.cut(out, segment{from: startOf(kept[0].Rhythm, first), to: kept[0].First.AddDays(-1), Rhythm: kept[0].Rhythm})
		}
		for _, k := range kept {
			p := period{Period: model.Period{First: k.First, Last: k.Last, Next: k.Last.AddDays(1), Every: k.Every, TopUp: k.Matched}, rhythm: k.Rhythm, matched: k.Matched}
			if k.Budget != nil && k.Currency == r.currency.Code {
				amount := *k.Budget
				p.budget = &amount
			}
			out = append(out, p)
		}
		from = kept[len(kept)-1].Last.AddDays(1)
	}
	for _, s := range r.current(b) {
		if s.to != "" && from != "" && s.to < from {
			continue
		}
		switch {
		case from != "" && s.from < from:
			s.from = from
		case from == "" && s.from == "":
			s.from = startOf(s.Rhythm, reach)
		}
		out = r.cut(out, s)
		from = ""
	}
	// A clock set back can leave nothing that holds today.
	if len(out) == 0 || out[len(out)-1].Last < r.today {
		out = r.cut(out, segment{from: startOf(r.lastRhythm(), r.today), Rhythm: r.lastRhythm()})
	}
	for i := range out {
		out[i].Ago = len(out) - 1 - i
	}
	return out
}

// cut adds the periods of a segment, the last of which holds its last day, or today for the one in use.
func (r *Rules) cut(out []period, s segment) []period {
	for day := s.from; s.to == "" && day <= r.today || s.to != "" && day <= s.to; {
		last := nextStart(s.Rhythm, day).AddDays(-1)
		if s.to != "" && last > s.to {
			last = s.to
		}
		p := period{Period: model.Period{First: day, Last: last, Next: last.AddDays(1), Every: s.Every, TopUp: s.matched}, rhythm: s.Rhythm, matched: s.matched}
		p.budget = s.amount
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

// current gives the segments of the budget in use, oldest first. The first one's from is empty: it reaches back
// as far as it is let.
func (r *Rules) current(b model.Budget) []segment {
	if !b.Matched {
		if b.Currency != r.currency.Code || validRhythm(b.Rhythm) != nil || b.Amount <= 0 {
			return []segment{{Rhythm: r.lastRhythm()}}
		}
		amount := b.Amount
		return []segment{{Rhythm: b.Rhythm, amount: &amount}}
	}
	chain, topUps, ok := r.followed(b)
	if !ok {
		return []segment{{Rhythm: r.lastRhythm()}}
	}
	last := chain[len(chain)-1]
	r.stream, r.topUps, r.matched = &last.stream, topUps, true
	var out []segment
	for i, reign := range chain {
		s := segment{from: reign.from, Rhythm: reign.Rhythm, topUps: topUps, matched: true}
		if i+1 < len(chain) {
			s.to = chain[i+1].from.AddDays(-1)
		}
		out = append(out, s)
	}
	return out
}

// followed is the stream the budget in use follows: the one picked, which only changes its amount, or the app's own choice.
func (r *Rules) followed(b model.Budget) ([]reign, []topUp, bool) {
	if b.Pick == "" {
		return r.payments.choice()
	}
	for _, s := range r.payments.streams() {
		if r.payments.id(s) == b.Pick {
			chain := []reign{{stream: s}}
			return chain, r.payments.pick(chain), true
		}
	}
	return nil, nil, false
}

// lastRhythm cuts periods while no budget is known: as the last kept one was, or a week from Monday.
func (r *Rules) lastRhythm() model.Rhythm {
	if k := r.ledger.Kept.Periods; len(k) > 0 {
		return k[len(k)-1].Rhythm
	}
	return model.DefaultRhythm
}

func (r *Rules) Today() model.Date { return r.today }

func (r *Rules) Currency() model.Currency { return r.currency }

func (r *Rules) Oldest() int { return len(r.periods) - 1 }

// Ago gives -1 for a day after the current period, and more than Oldest for one before the oldest.
func (r *Rules) Ago(d model.Date) int {
	if d > r.periods[len(r.periods)-1].Last {
		return -1
	}
	for _, p := range r.periods {
		if d <= p.Last && d >= p.First {
			return p.Ago
		}
	}
	return len(r.periods)
}

func (r *Rules) Spending() []model.Spending { return r.spending }

func (r *Rules) Period(ago int) model.PeriodSum {
	if ago < 0 || ago >= len(r.periods) {
		return model.PeriodSum{}
	}
	p := r.periods[len(r.periods)-1-ago]
	sum := model.PeriodSum{Period: p.Period, Budget: p.budget}
	for _, s := range r.spending {
		if s.Day() >= p.First && s.Day() <= p.Last {
			sum.Spent += s.Cost
		}
	}
	if ago > 0 && p.budget != nil {
		over := *p.budget - sum.Spent
		sum.LeftOver = &over
	}
	return sum
}

func (r *Rules) Now() model.Now {
	now := r.balance
	sum := r.Period(0)
	now.BudgetLeft = budgetLeft(sum.Budget, sum.Spent, now.Balance)
	now.Extra = now.Balance - now.BudgetLeft
	now.Pace = r.pace(sum, now)
	return now
}

// budgetLeft is never more than the balance, since money moved out can leave less than was unspent.
func budgetLeft(budget *model.Cents, spent, balance model.Cents) model.Cents {
	if budget == nil {
		return 0
	}
	return max(0, min(*budget-spent, balance))
}

func (r *Rules) Budget() model.BudgetStatus {
	b := r.ledger.Budget
	cur := r.periods[len(r.periods)-1]
	status := model.BudgetStatus{Currency: r.currency, Matched: b.Matched, Rhythm: cur.rhythm, Looked: true}
	for _, a := range r.ledger.Accounts {
		status.Looked = status.Looked && (!a.Counts || a.InFigures())
	}
	switch {
	case !b.Matched && cur.budget != nil:
		amount := *cur.budget
		status.Amount = &amount
	case r.matched && len(r.topUps) > 0:
		amount := r.topUps[len(r.topUps)-1].amount
		status.Amount = &amount
	}
	choice := ""
	if chain, _, ok := r.payments.choice(); ok {
		choice = r.payments.id(chain[len(chain)-1].stream)
	}
	listed := slices.Clone(r.payments.streams())
	regular := len(listed)
	if r.stream != nil && !slices.Contains(listed, *r.stream) {
		listed = append(listed, *r.stream)
	}
	// What each brought on its own orders the list; one that is not regular yet goes last.
	brought := map[string]model.Cents{}
	for i, s := range listed {
		alone := r.payments.pick([]reign{{stream: s}})
		topUps := alone
		if r.stream != nil && s == *r.stream {
			topUps = r.topUps
		}
		t := model.RegularTransfer{
			ID: r.payments.id(s), Rhythm: s.Rhythm, From: r.payments.fromOf(s.source), Own: r.payments.own(s.source),
			InUse: r.stream != nil && s == *r.stream,
		}
		t.Choice = t.ID == choice
		if i < regular {
			brought[t.ID] = total(alone)
		}
		if n := len(topUps); n > 0 {
			t.Amount, t.Last = topUps[n-1].amount, topUps[n-1].day
		}
		status.Transfers = append(status.Transfers, t)
	}
	slices.SortStableFunc(status.Transfers, func(a, b model.RegularTransfer) int {
		return cmp.Or(cmp.Compare(brought[b.ID], brought[a.ID]), cmp.Compare(a.ID, b.ID))
	})
	return status
}

// Keep gives the moves, and every period before the current one once a budget has been known.
func (r *Rules) Keep() model.Kept {
	k := model.Kept{Moves: slices.Clone(r.moves)}
	if !r.known() {
		return k
	}
	for _, p := range r.periods[:len(r.periods)-1] {
		k.Periods = append(k.Periods, r.kept(p, p.Last))
	}
	return k
}

func (r *Rules) kept(p period, last model.Date) model.KeptPeriod {
	return model.KeptPeriod{First: p.First, Last: last, Rhythm: p.rhythm, Budget: p.budget, Currency: r.currency.Code, Matched: p.matched}
}

// known says whether a budget has ever been known; until then the first one reaches back over everything.
func (r *Rules) known() bool {
	return r.ledger.Installation.SetUp && slices.ContainsFunc(r.periods, func(p period) bool { return p.budget != nil })
}

var errNoAmount = errors.New("rules: a budget set by hand needs an amount")

// Change gives the budget to save and the periods to keep, which end the day before the period of the new budget
// that holds today.
func (r *Rules) Change(c model.BudgetChange) (model.Budget, model.Kept, error) {
	b := model.Budget{Matched: c.Matched}
	var rhythm model.Rhythm
	if c.Matched {
		chain, _, ok := r.payments.choice()
		if c.Pick != "" && (!ok || c.Pick != r.payments.id(chain[len(chain)-1].stream)) {
			i := slices.IndexFunc(r.payments.streams(), func(s stream) bool { return r.payments.id(s) == c.Pick })
			if i < 0 {
				return model.Budget{}, model.Kept{}, model.ErrNotFound
			}
			b.Pick, rhythm = c.Pick, r.payments.streams()[i].Rhythm
		} else {
			rhythm = r.lastRhythm()
			if ok {
				rhythm = chain[len(chain)-1].Rhythm
			}
		}
	} else {
		if c.Amount <= 0 {
			return model.Budget{}, model.Kept{}, errNoAmount
		}
		if err := validRhythm(c.Rhythm); err != nil {
			return model.Budget{}, model.Kept{}, err
		}
		b.Amount, b.Currency, b.Rhythm, rhythm = c.Amount, r.currency.Code, c.Rhythm, c.Rhythm
	}
	k := model.Kept{Moves: slices.Clone(r.moves)}
	if !r.known() {
		return b, k, nil
	}
	from := startOf(rhythm, r.today)
	for _, p := range r.periods {
		if p.First >= from {
			break
		}
		k.Periods = append(k.Periods, r.kept(p, min(p.Last, from.AddDays(-1))))
	}
	return b, k, nil
}
