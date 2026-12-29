// Package rules works out the figures from a model.Ledger as of one moment: spending, periods, the budget, Extra
// and the pace. It knows nothing of who is looking.
package rules

import (
	"cmp"
	"errors"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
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
	read     model.Date // the day up to which every account that counts was read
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
	goals   *goalBook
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

// New works everything out as of now, with days and times in now's time zone. It names no currency from a rate.
func New(l model.Ledger, now time.Time) *Rules { return NewWith(l, now, nil) }

// NewWith is New with the day rates of the national bank, oldest day first, to name the currency of a purchase
// from the bank's exchange rate.
func NewWith(l model.Ledger, now time.Time, days []model.DayRates) *Rules {
	r := newRules(l, now, days)
	r.goals = &goalBook{at: r}
	return r
}

func newRules(l model.Ledger, now time.Time, days []model.DayRates) *Rules {
	r := &Rules{ledger: l, today: model.DateOf(now)}
	r.read = r.today
	for _, a := range l.Accounts {
		if a.Counts {
			r.read = min(r.read, model.DateOf(a.LastRead.In(now.Location())))
		}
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
	named := r.sorter.namer(l)
	for _, x := range all {
		a := r.sorter.accounts[x.Account]
		// Own transfers and money in are not spending, and another currency has no amount to take off.
		if a.Booked && a.InFigures() && a.Currency == r.currency.Code && x.Status == model.StatusPending && x.kind == kindSpending {
			r.balance.Pending += x.Amount
		}
		s := model.Spending{
			Entry: x.Entry, Way: r.sorter.wayOf(x.Entry), Other: r.sorter.otherSide(x.Entry), At: x.at,
			Kind: x.row, As: x.Flow(),
		}
		if x.row == model.KindForeign {
			s.Original = ownAmount(x.Entry)
		} else {
			s.Cost = x.Amount
			if x.Credit {
				s.Cost = -s.Cost
			}
			s.Original = paidIn(x.Entry, r.currency, days)
		}
		if x.row == model.KindMove {
			s.Moved = named(x.Entry, x.other)
		}
		s.Excluded, s.ExcludedBy, s.Locked = r.exclusion(s)
		r.all = append(r.all, s)
	}
	slices.SortFunc(r.all, func(a, b model.Spending) int {
		return cmp.Or(cmp.Compare(b.Day(), a.Day()), b.At.Compare(a.At), cmp.Compare(a.Account, b.Account), cmp.Compare(a.Key, b.Key))
	})
	r.payments = newPayments(r.sorter.arrivals(all, r.today), r.today)
	for _, x := range all {
		if r.first == "" || x.Day() < r.first {
			r.first = x.Day()
		}
	}
	r.items = r.budgetItems()
	r.divide()
	r.markTopUps()
	behind := len(r.all) - r.before(l.Installation.TrackFrom)
	r.spending = r.all[min(r.ahead(), behind):behind]
	return r
}

// ahead counts the rows dated after the current period, which come first. Such rows, scheduled payments for one,
// show when their period comes.
func (r *Rules) ahead() int {
	i := slices.IndexFunc(r.all, func(s model.Spending) bool { return s.Day() <= r.whole[len(r.whole)-1].Last })
	if i < 0 {
		return len(r.all)
	}
	return i
}

// Before gives the rows dated before from as Spending would list them with no tracking start, newest first.
func (r *Rules) Before(from model.Date) []model.Spending {
	return r.all[max(r.ahead(), len(r.all)-r.before(from)):]
}

// exclusion is the one place that says whether a listed row is left out of the figures. Matching has been done
// by now and never reads this: only the figures do. The app leaves out whatever is not a plain line; a person's
// choice overrides that, except for a line in another currency, which has no amount to count.
func (r *Rules) exclusion(s model.Spending) (bool, model.ExcludedBy, model.Locked) {
	if s.Kind == model.KindForeign {
		return true, model.ExcludedApp, model.LockedCurrency
	}
	if out, chosen := r.ledger.Exclusions[[2]string{s.Account, s.Key}]; chosen {
		if out {
			return true, model.ExcludedPerson, model.LockedNone
		}
		return false, model.ExcludedNone, model.LockedNone
	}
	if s.Kind != model.KindPlain {
		return true, model.ExcludedApp, model.LockedNone
	}
	return false, model.ExcludedNone, model.LockedNone
}

// ownAmount is a line's amount in its own currency, for one that has no cost in the account's.
func ownAmount(e model.Entry) *model.Original {
	return &model.Original{Currency: e.Currency, Amount: decimal(e.Amount, model.CurrencyOf(e.Currency).Decimals)}
}

// before counts the rows dated before from, which come last, as the rows are newest first.
func (r *Rules) before(from model.Date) int {
	i := slices.IndexFunc(r.all, func(s model.Spending) bool { return s.Day() < from })
	if i < 0 {
		return 0
	}
	return len(r.all) - i
}

func (r *Rules) Hidden(from model.Date) int {
	n := 0
	for _, s := range r.all[len(r.all)-r.before(from):] {
		if s.As != model.FlowIncome && !s.Excluded {
			n++
		}
	}
	return n
}

func (r *Rules) Today() model.Date { return r.today }

func (r *Rules) Currency() model.Currency { return r.currency }

func (r *Rules) Oldest() int { return len(r.periods) - 1 }

// BackTo gives the same figures with periods back to that day at least, also where nothing is stored so early. The
// tracking start still ends them.
func (r *Rules) BackTo(d model.Date) *Rules {
	if d >= r.reach() {
		return r
	}
	back := *r
	back.first = d
	back.divide()
	return &back
}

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

func (r *Rules) PeriodOn(d model.Date) model.Period {
	i, _ := slices.BinarySearchFunc(r.periods, d, func(p period, d model.Date) int { return cmp.Compare(p.Last, d) })
	if i == len(r.periods) || d < r.periods[i].First {
		return model.Period{}
	}
	return r.periods[i].Period
}

func (r *Rules) Spending() []model.Spending { return r.spending }

func (r *Rules) Period(ago int) model.PeriodSum {
	if ago < 0 || ago >= len(r.periods) {
		return model.PeriodSum{}
	}
	p := r.periods[len(r.periods)-1-ago]
	sum := r.Frame(ago)
	for _, s := range r.spending {
		if s.Day() >= p.First && s.Day() <= p.Last {
			sum.Spent += s.Spent()
		}
	}
	if ago > 0 && sum.Budget != nil {
		over := *sum.Budget - sum.Spent
		if over > 0 {
			over = max(0, *p.budget-sum.Saving-sum.Spent)
		}
		sum.LeftOver = &over
	}
	return sum
}

func (r *Rules) Now() model.Now {
	now := r.balance
	sum := r.Period(0)
	now.Saved = r.marked()
	// What can be spent of the balance, which the pace goes by too.
	free := now
	free.Balance -= now.Saved + now.Pending
	free.BudgetLeft = budgetLeft(r.periods[len(r.periods)-1].budget, sum.Saving+sum.Spent, free.Balance)
	now.BudgetLeft = free.BudgetLeft
	now.Extra = free.Balance - free.BudgetLeft
	now.Pace = r.pace(sum, free)
	now.Expected = r.expected()
	now.NextBudget = r.nextBudget()
	return now
}

// budgetLeft is never more than the balance, since money moved out can leave less than was unspent.
func budgetLeft(budget *model.Cents, used, balance model.Cents) model.Cents {
	if budget == nil {
		return 0
	}
	return max(0, min(*budget-used, balance))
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
			InUse:   r.stream != nil && s == *r.stream,
			Account: accountOf(s.source),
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
// the current one. Those set by hand can always be worked out again, and one without an amount may still get it from
// what its bank has not been read for yet.
func (r *Rules) Keep() model.Kept {
	k := model.Kept{Moves: slices.Clone(r.moves), Periods: slices.Clone(r.ledger.Kept.Periods)}
	if !r.known() {
		return k
	}
	for _, p := range r.whole[:len(r.whole)-1] {
		if !p.frozen && p.item != noItem && r.items[p.item].Matched && (p.budget != nil || p.Last < r.read) {
			k.Periods = append(k.Periods, r.kept(p, p.Last))
		}
	}
	slices.SortFunc(k.Periods, func(a, b model.KeptPeriod) int { return cmp.Compare(a.First, b.First) })
	return k
}

func (r *Rules) kept(p period, last model.Date) model.KeptPeriod {
	return model.KeptPeriod{First: p.First, Last: last, Rhythm: p.rhythm, Budget: p.budget, Currency: r.currency.Code, Matched: p.matched}
}

// known says whether a budget has ever been known; until then the first one reaches back over everything.
func (r *Rules) known() bool {
	return r.ledger.Installation.SetUp && slices.ContainsFunc(r.whole, func(p period) bool { return p.budget != nil })
}

var errNoAmount = errors.New("rules: a budget set by hand needs an amount")

// MoveNamer gives, for a move of the ledger and the account it was matched with, the account it may be named
// by: the one the row's own number names, else the matched one, or "" where that is a guess.
func MoveNamer(l model.Ledger) func(e model.Entry, matched string) string {
	s := newSorter(l, "")
	s.private = true
	return s.namer(l)
}

// namer counts a match as a guess when a row that could be the other side is on a third account.
func (s *sorter) namer(l model.Ledger) func(e model.Entry, matched string) string {
	type sum struct {
		amount   model.Cents
		currency string
		credit   bool
		day      model.Date
	}
	var alike map[sum][]string // the accounts with such a row
	add := func(k sum, account string) {
		if !slices.Contains(alike[k], account) {
			alike[k] = append(alike[k], account)
		}
	}
	// index holds the rows that could be the other side of a move.
	index := func() {
		alike = map[sum][]string{}
		for _, e := range l.Entries {
			mine := !s.someoneElse(e) || s.private && s.otherSide(e).Number() == "" && s.holder(s.otherSide(e).Name)
			if counted(e) && canPair(e) && mine {
				add(sum{e.Amount, e.Currency, e.Credit, e.Day()}, e.Account)
			}
		}
		for _, t := range l.Traces {
			if t.Named != model.NamedSomeone {
				add(sum{t.Amount, t.Currency, t.Credit, t.Day}, t.Account)
			}
		}
	}
	return func(e model.Entry, matched string) string {
		number := s.otherSide(e).Number()
		if hash, ok := s.accountNumbered(number); ok {
			// An account connected twice has one number: the copy matched is the one to name.
			if model.SameNumber(number, s.accounts[matched].Number()) {
				return matched
			}
			return hash
		}
		if matched == "" {
			return ""
		}
		if alike == nil {
			index()
		}
		for days := -pairDays; days <= pairDays; days++ {
			for _, account := range alike[sum{e.Amount, e.Currency, !e.Credit, e.Day().AddDays(days)}] {
				if account != e.Account && account != matched {
					return ""
				}
			}
		}
		return matched
	}
}
