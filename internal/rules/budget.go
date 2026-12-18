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
	all      []model.Spending // whatever the tracking start
	spending []model.Spending // from the tracking start on
	payments *payments
	balance  model.Now
	first    model.Date // the oldest day with an entry, empty without any

	items    []model.BudgetItem // the whole list, see budgetItems
	segments []segment
	// hindsight works every period out by what is known today, as while the list is being changed.
	hindsight bool
	whole     []period // oldest first, the current one last, whatever the tracking start
	periods   []period // those from the tracking start on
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
	item    int  // into Rules.items, or noItem
	frozen  bool // kept, and not worked out again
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
		r.all = append(r.all, model.Spending{
			Entry: x.Entry, Cost: cost, Way: r.sorter.wayOf(x.Entry), Other: r.sorter.otherSide(x.Entry), At: x.at,
			Original: paidIn(x.Entry, r.currency, list),
		})
	}
	slices.SortFunc(r.all, func(a, b model.Spending) int {
		return cmp.Or(cmp.Compare(b.Day(), a.Day()), b.At.Compare(a.At), cmp.Compare(a.Account, b.Account), cmp.Compare(a.Key, b.Key))
	})
	r.payments = newPayments(r.sorter.arrivals(all, r.today), r.today)
	for _, x := range all {
		if x.kind != kindIgnored && (r.first == "" || x.Day() < r.first) {
			r.first = x.Day()
		}
	}
	r.spending = r.all[:len(r.all)-r.Hidden(l.Installation.TrackFrom)]
	r.items = r.budgetItems()
	r.divide()
	return r
}

// Hidden relies on the purchases being newest first.
func (r *Rules) Hidden(from model.Date) int {
	i := slices.IndexFunc(r.all, func(s model.Spending) bool { return s.Day() < from })
	if i < 0 {
		return 0
	}
	return len(r.all) - i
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
	cur := r.whole[len(r.whole)-1]
	now := r.itemOn(r.today)
	matched := now != noItem && r.items[now].Matched
	status := model.BudgetStatus{Currency: r.currency, Matched: matched, Rhythm: cur.rhythm, Looked: true}
	for _, a := range r.ledger.Accounts {
		status.Looked = status.Looked && (!a.Counts || a.InFigures())
	}
	switch {
	case !matched && cur.budget != nil:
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

// Keep gives the moves, what is kept already, and once a budget has been known every period of a matched one before
// the current one. Those set by hand can always be worked out again.
func (r *Rules) Keep() model.Kept {
	k := model.Kept{Moves: slices.Clone(r.moves), Periods: slices.Clone(r.ledger.Kept.Periods)}
	if !r.known() {
		return k
	}
	for _, p := range r.whole[:len(r.whole)-1] {
		if r.keeps(p) {
			k.Periods = append(k.Periods, r.kept(p, p.Last))
		}
	}
	slices.SortFunc(k.Periods, func(a, b model.KeptPeriod) int { return cmp.Compare(a.First, b.First) })
	return k
}

// keeps says whether a period is to be frozen once it is over.
func (r *Rules) keeps(p period) bool { return !p.frozen && p.item != noItem && r.items[p.item].Matched }

func (r *Rules) kept(p period, last model.Date) model.KeptPeriod {
	return model.KeptPeriod{First: p.First, Last: last, Rhythm: p.rhythm, Budget: p.budget, Currency: r.currency.Code, Matched: p.matched}
}

// known says whether a budget has ever been known; until then the first one reaches back over everything.
func (r *Rules) known() bool {
	return r.ledger.Installation.SetUp && slices.ContainsFunc(r.whole, func(p period) bool { return p.budget != nil })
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
	for _, p := range r.whole {
		if p.First >= from {
			break
		}
		k.Periods = append(k.Periods, r.kept(p, min(p.Last, from.AddDays(-1))))
	}
	return b, k, nil
}
