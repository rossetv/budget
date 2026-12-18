package rules

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// mondays is a household with €450 from savings every Monday from 7 September 2026.
func mondays(t *testing.T, weeks int) *history {
	h := newHistory(t)
	h.weekly("2026-09-07", "07:10", slices.Repeat([]model.Cents{45000}, weeks)...)
	return h
}

// edit saves a change of the list as the store would, and works the figures out again.
func (h *history) edit(at string, e model.BudgetEdit) *Rules {
	h.t.Helper()
	p, err := h.asOf(at).Plan(e)
	if err != nil {
		h.t.Fatal(err)
	}
	h.Budgets = p.Budgets
	h.Kept.Periods = slices.DeleteFunc(h.Kept.Periods, func(k model.KeptPeriod) bool {
		return p.Forget != nil && k.Last >= p.Forget.From && (p.Forget.To == "" || k.First <= p.Forget.To)
	})
	return h.asOf(at)
}

func adding(in model.BudgetInput) model.BudgetEdit {
	return model.BudgetEdit{Op: model.BudgetOpAdd, Input: in}
}

func changing(was model.Date, in model.BudgetInput) model.BudgetEdit {
	return model.BudgetEdit{Op: model.BudgetOpChange, Was: was, Input: in}
}

func removing(was model.Date) model.BudgetEdit {
	return model.BudgetEdit{Op: model.BudgetOpRemove, Was: was}
}

// byHand is a budget typed in, whose rhythm comes from its first day.
func byHand(first model.Date, amount model.Cents, every model.Length) model.BudgetInput {
	return model.BudgetInput{First: first, Amount: amount, Rhythm: model.Rhythm{Every: every}}
}

func TestTheBudgetOfSetupReplacesWhatTheAppFoundAndReachesBackOverEverything(t *testing.T) {
	h := mondays(t, 3)
	h.Installation.SetUp = false
	h.buy("2026-08-12 12:00", 3000)
	friday := model.BudgetInput{Amount: 20000, Rhythm: model.Rhythm{Every: model.Weekly, Day: 5}}
	h.edit("2026-09-30 12:00", adding(friday))
	r := h.edit("2026-09-30 12:00", adding(friday)) // as after going a step back
	if got := budgets(r); len(h.Budgets) != 1 || r.Period(r.Oldest()).First != "2026-08-07" || slices.Contains(got, 0) {
		t.Errorf("list %+v, budgets %v from %v", h.Budgets, got, firsts(r))
	}
}

func TestAnEditIsCheckedFirst(t *testing.T) {
	h := mondays(t, 4)
	if _, err := h.asOf("2026-10-01 12:00").Plan(removing("")); !errors.Is(err, model.ErrOnlyBudget) {
		t.Errorf("removing the only budget gives %v", err)
	}
	h.edit("2026-10-01 12:00", adding(byHand("2026-12-07", 50000, model.Weekly)))
	r := h.asOf("2026-10-01 12:00")
	for _, c := range []struct {
		name string
		edit model.BudgetEdit
		want error // nil for any
	}{
		{"no amount", adding(byHand("2026-12-14", 0, model.Weekly)), nil},
		{"no such length", adding(byHand("2026-12-14", 100, "fortnight")), nil},
		{"no such weekday", changing("", model.BudgetInput{Amount: 100, Rhythm: model.Rhythm{Every: model.Weekly, Day: 8}}), nil},
		{"no such day", adding(byHand("2026-02-30", 100, model.Weekly)), nil},
		{"a transfer nobody knows", adding(model.BudgetInput{First: "2026-12-14", Matched: true, Pick: "week/none"}), model.ErrNotFound},
		{"a budget that is not there", changing("2026-12-08", byHand("2026-12-14", 100, model.Weekly)), model.ErrNotFound},
		{"the day of another, added", adding(byHand("2026-12-07", 100, model.Weekly)), model.ErrSameDay},
		{"the day of another, moved", changing("2026-12-07", model.BudgetInput{Matched: true}), model.ErrSameDay},
	} {
		_, err := r.Plan(c.edit)
		if _, also := r.Outlook(c.edit); err == nil || also == nil || c.want != nil && (!errors.Is(err, c.want) || !errors.Is(also, c.want)) {
			t.Errorf("%s: plan gives %v, outlook %v", c.name, err, also)
		}
	}
	choice := r.Budget().Transfers[0].ID
	if p, err := r.Plan(changing("2026-12-07", model.BudgetInput{First: "2026-12-07", Matched: true, Pick: choice})); err != nil || p.Budgets[1].Pick != "" {
		t.Errorf("picking the app's own choice gives %+v, %v", p.Budgets, err)
	}
}

func TestWhatIsKeptGivesTheSameFigures(t *testing.T) {
	h := mondays(t, 6)
	h.buy("2026-09-15 12:00", 3000)
	if k := newHistory(t).asOf("2026-10-14 12:00").Keep(); len(k.Periods) != 0 {
		t.Errorf("periods were kept before any budget was known: %+v", k.Periods)
	}
	h.Installation.SetUp = false
	if k := h.asOf("2026-10-14 12:00").Keep(); len(k.Periods) != 0 {
		t.Errorf("periods were kept during setup: %+v", k.Periods)
	}
	h.Installation.SetUp = true
	r := h.asOf("2026-10-14 12:00")
	k := r.Keep()
	if len(k.Periods) != 5 || k.Periods[4].Last != "2026-10-11" {
		t.Fatalf("kept %+v", k.Periods)
	}
	h.Kept = k
	h.Traces = nil // as when the savings account is disconnected
	again := h.asOf("2026-10-14 12:00")
	if got := budgets(again); !slices.Equal(got, []model.Cents{45000, 45000, 45000, 45000, 45000, 45000}) || again.Period(4).Spent != 3000 {
		t.Errorf("after keeping: %v", got)
	}
	h.Kept.Periods[1].Currency = "GBP"
	if got := budgets(h.asOf("2026-10-14 12:00")); got[1] != 0 {
		t.Errorf("a budget kept in another currency still counts: %v", got)
	}
}

func TestABudgetInAnotherCurrencyIsNoBudget(t *testing.T) {
	h := mondays(t, 4)
	h.Budgets[0].Budget = model.Budget{Amount: 20000, Currency: "GBP", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}
	r := h.asOf("2026-10-01 12:00")
	if got := budgets(r); slices.ContainsFunc(got, func(c model.Cents) bool { return c != 0 }) || r.Budget().Amount != nil {
		t.Errorf("budgets %v", got)
	}
}

func TestOlderEntriesFoundLaterGoBackWithTheFirstKeptRhythm(t *testing.T) {
	h := mondays(t, 6)
	h.Kept = h.asOf("2026-10-14 12:00").Keep()
	h.buy("2026-08-26 12:00", 3000)
	r := h.asOf("2026-10-14 12:00")
	p := r.Period(r.Oldest())
	if p.First != "2026-08-24" || p.Every != model.Weekly || p.Budget != nil || p.Spent != 3000 || r.Period(r.Oldest()-1).First != "2026-08-31" {
		t.Errorf("the oldest period is %+v", p)
	}
}

func TestAFirstMatchedBudgetReachesBackOnlyWhereATopUpCame(t *testing.T) {
	h := mondays(t, 3)
	h.buy("2026-08-26 12:00", 3000)
	r := h.asOf("2026-09-23 12:00")
	if got := budgets(r); r.Period(r.Oldest()).First != "2026-08-24" || !slices.Equal(got, []model.Cents{0, 0, 45000, 45000, 45000}) {
		t.Errorf("budgets %v from %v", got, firsts(r))
	}
}

func TestABudgetSetByHandHoldsWhenEveryEntryIsDatedAfterToday(t *testing.T) {
	h := newHistory(t)
	h.buy("2026-10-12 12:00", 3000)
	h.Budgets[0].Budget = model.Budget{Amount: 15000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 5}}
	r := h.asOf("2026-09-30 12:00")
	if got := figures(r); !slices.Equal(got, []string{"2026-09-25 2026-10-01 week false 15000 0 -"}) {
		t.Errorf("the periods are %q", got)
	}
	if s := r.Budget(); s.Amount == nil || *s.Amount != 15000 || s.Rhythm != (model.Rhythm{Every: model.Weekly, Day: 5}) {
		t.Errorf("status %+v", s)
	}
}

// last gives the figures of the newest periods, the oldest of them first.
func last(r *Rules, n int) []string {
	all := figures(r)
	return all[max(0, len(all)-n):]
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n%q, want\n%q", what, got, want)
	}
}

func TestABudgetThatBeginsLaterChangesNothingBeforeItsDay(t *testing.T) {
	h := mondays(t, 18)
	h.buy("2026-12-16 12:00", 3000)
	const now = "2026-12-18 12:00"
	before := figures(h.asOf(now))
	add := adding(byHand("2027-01-04", 50000, model.Weekly))
	if o, err := h.asOf(now).Outlook(add); err != nil || o.Changes != 0 || o.Span != nil || o.Before != "2027-01-03" || o.Until != "" || o.Opens != "" || o.Rhythm != model.DefaultRhythm {
		t.Errorf("outlook %+v, %v", o, err)
	}
	r := h.edit(now, add)
	same(t, "before its day", figures(r), before)
	list := r.Budgets()
	if len(list.Entries) != 2 || list.Next == nil || list.Next.First != "2027-01-04" || list.Next.Phase != model.BudgetLater || list.Next.Periods != 0 ||
		list.Current == nil || list.Current.First != "" || list.Current.Last != "2027-01-03" || *list.Current.Amount != 45000 || list.Current.Source != "Sample Savings" {
		t.Errorf("the list is %+v", list)
	}
	r = h.asOf("2027-01-05 12:00")
	same(t, "from its day", last(r, 2), []string{"2026-12-28 2027-01-03 week true 45000 0 45000", "2027-01-04 2027-01-10 week false 50000 0 -"})
	if e := r.Budgets().Entries; e[0].Phase != model.BudgetNow || e[1].Phase != model.BudgetEarlier || e[1].Periods != 17 {
		t.Errorf("the list is %+v", e)
	}
}

func TestChangingAnEarlierBudgetChangesItsPeriodsOnly(t *testing.T) {
	h := newHistory(t)
	h.Budgets = []model.BudgetItem{
		{First: "2026-10-05", Budget: model.Budget{Amount: 40000, Currency: "EUR", Rhythm: model.DefaultRhythm}},
		{First: "2026-11-02", Budget: model.Budget{Amount: 45000, Currency: "EUR", Rhythm: model.DefaultRhythm}},
	}
	h.buy("2026-10-05 12:00", 100)
	change := changing("2026-10-05", byHand("2026-10-05", 42000, model.Weekly))
	o, err := h.asOf("2026-11-11 12:00").Outlook(change)
	if err != nil || o.Changes != 4 || *o.Span != (model.Span{From: "2026-10-05", To: "2026-11-01"}) || o.Before != "" || o.Until != "2026-11-01" {
		t.Errorf("outlook %+v, %v", o, err)
	}
	if got := budgets(h.edit("2026-11-11 12:00", change)); !slices.Equal(got, []model.Cents{42000, 42000, 42000, 42000, 45000, 45000}) {
		t.Errorf("budgets %v", got)
	}
}

func TestAPeriodEndsWhereAnotherBudgetBeginsAndKeepsItsWholeBudget(t *testing.T) {
	h := newHistory(t)
	h.Budgets[0].Budget = model.Budget{Amount: 45000, Currency: "EUR", Rhythm: model.DefaultRhythm}
	h.buy("2026-12-08 12:00", 10000)
	h.buy("2026-12-09 23:59", 2000)
	h.buy("2026-12-10 00:01", 300)
	h.balance(100000)
	h.edit("2026-12-08 12:00", adding(byHand("2026-12-10", 180000, model.Monthly)))
	r := h.asOf("2026-12-08 12:00")
	p := r.Period(0)
	if p.First != "2026-12-07" || p.Last != "2026-12-09" || p.Next != "2026-12-10" || p.Every != model.Weekly || *p.Budget != 45000 || p.NextEvery != model.Monthly || p.NextTopUp {
		t.Errorf("the week is %+v", p)
	}
	// 120.00 in two days brings 60.00 in the one day left, not 300.00 in the five of a whole week.
	if pace := r.Now().Pace; pace.Kind != model.PaceLeft || pace.Amount != 100000-6000 {
		t.Errorf("pace %+v", pace)
	}
	r = h.asOf("2026-12-11 12:00")
	same(t, "after it", figures(r), []string{"2026-12-07 2026-12-09 week false 45000 12000 33000", "2026-12-10 2027-01-09 month false 180000 300 -"})
	if p := r.Period(0); p.NextEvery != model.Monthly || r.Period(1).NextEvery != model.Monthly {
		t.Errorf("after the last budget comes %q", p.NextEvery)
	}
}

func TestAMatchedBudgetThatBeginsBetweenTwoTransfersOpensWithTheLatestOne(t *testing.T) {
	h := mondays(t, 11)
	h.Budgets[0].Budget = model.Budget{Amount: 10000, Currency: "EUR", Rhythm: model.DefaultRhythm}
	in := model.BudgetInput{First: "2026-11-05", Matched: true}
	o, err := h.asOf("2026-11-18 12:00").Outlook(adding(in))
	if err != nil || o.Opens != "2026-11-09" || o.Before != "2026-11-04" || o.Rhythm != model.DefaultRhythm || o.Changes != 3 || o.Span.To != "2026-11-22" {
		t.Errorf("outlook %+v, %v", o, err)
	}
	same(t, "from a Thursday", last(h.edit("2026-11-18 12:00", adding(in)), 4), []string{
		"2026-11-02 2026-11-04 week false 10000 0 10000", "2026-11-05 2026-11-08 week true 45000 0 45000",
		"2026-11-09 2026-11-15 week true 45000 0 45000", "2026-11-16 2026-11-22 week true 45000 0 -",
	})

	early := mondays(t, 3)
	early.Budgets[0].First = "2026-09-03"
	early.Budgets[0].Rhythm = model.DefaultRhythm
	early.buy("2026-09-04 12:00", 100)
	same(t, "before the first transfer", figures(early.asOf("2026-09-23 12:00"))[:1], []string{"2026-09-03 2026-09-06 week true - 100 -"})

	// On the day of the transfer itself there is nothing to open with.
	if o, err := h.asOf("2026-11-18 12:00").Outlook(changing("2026-11-05", model.BudgetInput{First: "2026-11-09", Matched: true})); err != nil || o.Opens != "" {
		t.Errorf("outlook %+v, %v", o, err)
	}
}

func TestTimeBeforeTheFirstBudgetIsDividedInItsRhythmWithoutABudget(t *testing.T) {
	h := newHistory(t)
	h.buy("2026-01-30 12:00", 100)
	h.buy("2026-02-28 12:00", 200)
	h.Budgets = []model.BudgetItem{{First: "2026-03-31", Budget: model.Budget{Amount: 90000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 31}}}}
	r := h.asOf("2026-05-02 12:00")
	same(t, "months from the 31st", figures(r), []string{
		"2025-12-31 2026-01-30 month false - 100 -", "2026-01-31 2026-02-27 month false - 0 -", "2026-02-28 2026-03-30 month false - 200 -",
		"2026-03-31 2026-04-29 month false 90000 0 90000", "2026-04-30 2026-05-30 month false 90000 0 -",
	})
	if r.Period(4).NextEvery != "" || r.Period(2).NextEvery != model.Monthly {
		t.Errorf("next are %q and %q", r.Period(4).NextEvery, r.Period(2).NextEvery)
	}
	// With its first day still to come there is no budget now.
	early := h.asOf("2026-03-10 12:00")
	if list := early.Budgets(); list.Current != nil || list.Next == nil || early.Budget().Amount != nil || early.Budget().Matched || early.Period(0).Budget != nil {
		t.Errorf("before the first budget: %+v, %+v", list, early.Budget())
	}
}

func TestABudgetOnThe31stKeepsItsDayWhenOnlyItsAmountChanges(t *testing.T) {
	h := newHistory(t)
	h.Budgets = []model.BudgetItem{{First: "2026-02-28", Budget: model.Budget{Amount: 90000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 31}}}}
	r := h.edit("2026-04-02 12:00", changing("2026-02-28", byHand("2026-02-28", 95000, model.Monthly)))
	if p := r.Period(0); p.First != "2026-03-31" || *p.Budget != 95000 {
		t.Errorf("the month is %+v", p)
	}
	r = h.edit("2026-04-02 12:00", changing("2026-02-28", byHand("2026-01-31", 95000, model.Monthly)))
	if b := h.Budgets[0]; b.Day != 31 || r.Period(0).First != "2026-03-31" {
		t.Errorf("stored %+v", b)
	}
}

func TestAfterARemovalTheBudgetBeforeCarriesOn(t *testing.T) {
	h := mondays(t, 11)
	const now = "2026-11-18 12:00"
	before := figures(h.asOf(now))
	h.edit(now, adding(byHand("2026-10-08", 99900, model.Monthly)))
	h.Kept = h.asOf(now).Keep() // the week cut short is kept with the others
	if n := len(h.Kept.Periods); n != 5 || h.Kept.Periods[4].Last != "2026-10-07" {
		t.Fatalf("kept %+v", h.Kept.Periods)
	}
	same(t, "after the removal", figures(h.edit(now, removing("2026-10-08"))), before)
	if h.Budgets[0].Pick != "" {
		t.Errorf("the last one no longer leaves the choice to the app: %+v", h.Budgets)
	}

	h.edit(now, adding(byHand("2026-11-02", 50000, model.Weekly)))
	r := h.edit(now, removing(""))
	if got := budgets(r); !slices.Equal(got, []model.Cents{0, 0, 0, 0, 0, 0, 0, 0, 50000, 50000, 50000}) {
		t.Errorf("with none before it, the budgets are %v", got)
	}
}

func TestAMatchedBudgetThatAnotherFollowsKeepsItsTransferAndItsMoves(t *testing.T) {
	h := mondays(t, 4)
	h.weekly("2026-10-09", "07:10", 45000, 45000, 45000, 45000) // it moved to Fridays
	const now = "2026-11-04 12:00"
	before := budgets(h.asOf(now))
	if slices.Index(before, 0) != 4 || len(before) != 9 {
		t.Fatalf("budgets %v from %v", before, firsts(h.asOf(now)))
	}
	h.edit(now, adding(byHand("2026-11-06", 50000, model.Weekly)))
	// A greater transfer of the owner's becomes what the app would choose now.
	h.weeklyFrom("holidays", "2026-09-09", "07:10", slices.Repeat([]model.Cents{90000}, 12)...)
	r := h.asOf("2026-11-12 12:00")
	if got := budgets(r); !slices.Equal(got, append(slices.Clone(before), 50000)) {
		t.Errorf("budgets were %v and are %v", before, got)
	}
	e := r.Budgets().Entries[1]
	if !slices.ContainsFunc(r.Budget().Transfers, func(t model.RegularTransfer) bool { return t.ID == e.Pick }) {
		t.Errorf("its pick %q is not one of the transfers", e.Pick)
	}
	// Saved again as the page shows it, nothing changes.
	if o, err := r.Outlook(changing("", model.BudgetInput{Matched: true, Pick: e.Pick})); err != nil || o.Changes != 0 {
		t.Errorf("outlook %+v, %v", o, err)
	}
}

func TestKeepingFreezesMatchedPeriodsOnly(t *testing.T) {
	h := mondays(t, 8)
	h.edit("2026-10-28 12:00", adding(byHand("2026-09-21", 10000, model.Weekly)))
	h.edit("2026-10-28 12:00", adding(model.BudgetInput{First: "2026-10-12", Matched: true}))
	before := figures(h.asOf("2026-10-28 12:00"))
	h.Kept = h.asOf("2026-10-28 12:00").Keep()
	var kept []model.Date
	for _, k := range h.Kept.Periods {
		kept = append(kept, k.First)
	}
	if !slices.Equal(kept, []model.Date{"2026-09-07", "2026-09-14", "2026-10-12", "2026-10-19"}) {
		t.Errorf("kept %v", kept)
	}
	same(t, "with a gap between the kept ones", figures(h.asOf("2026-10-28 12:00")), before)
	r := h.edit("2026-10-28 12:00", changing("2026-09-21", byHand("2026-09-21", 12000, model.Weekly)))
	if got := budgets(r); !slices.Equal(got, []model.Cents{45000, 45000, 12000, 12000, 12000, 45000, 45000, 45000}) || len(h.Kept.Periods) != 4 {
		t.Errorf("budgets %v, kept %+v", got, h.Kept.Periods)
	}
}

func TestKeptBudgetsFromBeforeTheListAreEntriesOfTheirOwn(t *testing.T) {
	const now = "2026-12-16 12:00"
	h := upgraded(t)
	before := figures(h.asOf(now))
	list := h.asOf(now).Budgets().Entries
	type row struct {
		first, last model.Date
		matched     bool
		amount      model.Cents
		periods     int
	}
	var got []row
	for _, e := range list {
		got = append(got, row{e.First, e.Last, e.Matched, *e.Amount, e.Periods})
	}
	if !slices.Equal(got, []row{{"2026-11-30", "", true, 45000, 3}, {"2026-10-25", "2026-11-29", false, 180000, 2}, {"", "2026-10-24", true, 45000, 9}}) {
		t.Errorf("the list is %+v", got)
	}

	later, err := h.asOf(now).Plan(adding(byHand("2027-01-04", 100, model.Weekly)))
	if err != nil || later.Forget != nil {
		t.Errorf("a later budget forgets %+v, %v", later.Forget, err)
	}

	change := changing("2026-10-25", byHand("2026-10-25", 170000, model.Monthly))
	if o, err := h.asOf(now).Outlook(change); err != nil || o.Changes != 2 || *o.Span != (model.Span{From: "2026-10-25", To: "2026-11-29"}) {
		t.Errorf("outlook %+v, %v", o, err)
	}
	r := h.edit(now, change)
	want := slices.Clone(before)
	want[9], want[10] = "2026-10-25 2026-11-24 month false 170000 190000 -20000", "2026-11-25 2026-11-29 month false 170000 6600 163400"
	same(t, "after changing the month's", figures(r), want)

	h = upgraded(t)
	r = h.edit(now, removing("2026-10-25"))
	same(t, "after removing the month's", figures(r)[8:11], []string{
		"2026-10-19 2026-10-25 week true 45000 7700 37300", "2026-10-26 2026-11-01 week true 45000 0 45000", "2026-11-02 2026-11-08 week true 45000 0 45000",
	})
	same(t, "elsewhere", append(figures(r)[:8], last(r, 3)...), append(slices.Clone(before[:8]), before[11:]...))

	// Once the bank behind the first is gone, its kept weeks stay and what it carries on into has no budget.
	h = upgraded(t)
	h.Entries = slices.DeleteFunc(h.Entries, func(e model.Entry) bool { return e.Credit })
	h.weeklyFrom("holidays", "2026-09-07", "08:00", slices.Repeat([]model.Cents{20000}, 15)...)
	r = h.edit(now, removing("2026-10-25"))
	if got := budgets(r); !slices.Equal(got, []model.Cents{0, 0, 45000, 45000, 45000, 45000, 0, 45000, 0, 0, 0, 0, 0, 0, 20000, 20000, 20000}) {
		t.Errorf("budgets %v", got)
	}
}

// However the list is made and changed, every purchase is in one period, and an edit taken back leaves no trace.
func TestAnyListOfBudgetsDividesTheDaysOnce(t *testing.T) {
	for seed := range uint64(200) {
		g := rand.New(rand.NewPCG(seed, 2))
		h := mondays(t, 14)
		h.weeklyFrom("holidays", "2026-09-16", "08:00", 20000, 20000, 20000, 20000, 20000)
		for range 40 {
			h.buy(string(model.Date("2026-08-20").AddDays(g.IntN(118)))+" 12:00", model.Cents(1+g.IntN(9000)))
		}
		const now = "2026-12-16 12:00"
		for range 6 {
			in := byHand(model.Date("2026-08-01").AddDays(g.IntN(170)), model.Cents(1+g.IntN(90000)), []model.Length{model.Daily, model.Weekly, model.Monthly}[g.IntN(3)])
			in.Matched = g.IntN(2) == 0
			r := h.asOf(now)
			if transfers := r.Budget().Transfers; g.IntN(3) == 0 {
				in.Pick = transfers[g.IntN(len(transfers))].ID
			}
			before, budgets, kept := figures(r), slices.Clone(h.Budgets), slices.Clone(h.Kept.Periods)
			if _, err := r.Plan(adding(in)); errors.Is(err, model.ErrSameDay) {
				continue
			}
			r = h.edit(now, adding(in))
			switch g.IntN(4) {
			case 0:
				same(t, fmt.Sprintf("seed %d: added %+v and removed", seed, in), figures(h.edit(now, removing(in.First))), before)
				h.Budgets, h.Kept.Periods = budgets, kept
			case 1:
				added := figures(r)
				h.Kept = r.Keep()
				same(t, fmt.Sprintf("seed %d: kept", seed), figures(h.asOf(now)), added)
			}
		}
		if g.IntN(2) == 0 {
			h.Installation.TrackFrom = model.Date("2026-08-10").AddDays(g.IntN(128))
		}
		r := h.asOf(now)
		var spent, want model.Cents
		for ago := range r.Oldest() + 1 {
			p := r.Period(ago)
			spent += p.Spent
			if p.Ago != ago || p.First > p.Last || p.First > r.Today() || ago > 0 && p.Next != r.Period(ago-1).First || ago == 0 && p.Last < r.Today() {
				t.Fatalf("seed %d: period %d is %+v", seed, ago, p)
			}
		}
		for _, e := range h.Entries {
			if !e.Credit && e.Day() >= h.Installation.TrackFrom {
				want += e.Amount
			}
		}
		if spent != want {
			t.Fatalf("seed %d: spent %d of %d", seed, spent, want)
		}
	}
}
