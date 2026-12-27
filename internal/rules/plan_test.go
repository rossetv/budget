package rules

import (
	"cmp"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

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
	for i, k := range p.Periods {
		if k.First > k.Last || i > 0 && k.First <= p.Periods[i-1].Last {
			h.t.Fatalf("after %+v the store would refuse %+v beside the one before it", e, k)
		}
	}
	h.Budgets = p.Budgets
	h.Kept.Periods = p.Periods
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

func TestABudgetAddedOnTheLastDayOfAShorterMonthKeepsTheDaySent(t *testing.T) {
	h := newHistory(t)
	h.Budgets = []model.BudgetItem{{First: "2026-01-31", Budget: model.Budget{Amount: 90000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 31}}}}
	in := byHand("2026-04-30", 95000, model.Monthly)
	in.Day = 31
	r := h.edit("2026-05-02 12:00", adding(in))
	if b := h.Budgets[1]; b.Day != 31 || r.Period(0).First != "2026-04-30" || r.Period(0).Last != "2026-05-30" {
		t.Errorf("stored %+v, the month is %+v", b, r.Period(0))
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
	if err != nil || !slices.Equal(later.Periods[2:2+len(h.Kept.Periods)], h.Kept.Periods) {
		t.Errorf("a later budget leaves %+v, %v", later.Periods, err)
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
	if got := budgets(r); !slices.Equal(got, []model.Cents{0, 0, 45000, 45000, 45000, 45000, 0, 45000, 45000, 0, 0, 0, 0, 0, 20000, 20000, 20000}) {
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

func TestFinishedPeriodsKeepTheirBudgetWhateverTheTransferDoesLater(t *testing.T) {
	hand := adding(byHand("2026-10-05", 50000, model.Weekly))
	for _, c := range []struct {
		name   string
		before func(*history)
		edit   model.BudgetEdit
		later  func(*history)
		want   []model.Cents // of the weeks before 5 October
	}{
		{"it comes every other week", func(h *history) { h.weekly("2026-09-07", "07:10", 45000, 45000, 45000, 45000) }, hand,
			func(h *history) { h.weekly("2026-10-12", "07:10", 45000, 0, 45000, 0, 45000, 0, 45000) }, []model.Cents{45000, 45000, 45000, 45000}},
		{"another amount becomes regular", func(h *history) { h.weekly("2026-08-31", "07:10", 50000, 45000, 45000, 45000, 45000) }, hand,
			func(h *history) { h.weekly("2026-10-05", "07:10", 50000, 50000, 50000) }, []model.Cents{50000, 45000, 45000, 45000, 45000}},
		{"it is regular only later", func(h *history) { h.weekly("2026-09-21", "07:10", 45000, 45000) }, hand,
			func(h *history) { h.weekly("2026-10-05", "07:10", 45000, 45000) }, []model.Cents{0, 0}},
		{"the budget that follows is still to come", func(h *history) { h.weekly("2026-09-07", "07:10", 45000, 45000, 45000, 45000) },
			adding(byHand("2026-11-30", 50000, model.Weekly)),
			func(h *history) { h.weekly("2026-10-12", "07:10", 45000, 0, 45000, 0, 45000, 0, 45000) }, []model.Cents{45000, 45000, 45000, 45000}},
	} {
		h := newHistory(t)
		c.before(h)
		h.edit("2026-10-05 12:00", c.edit)
		c.later(h)
		if got := budgets(h.asOf("2026-11-23 12:00"))[:len(c.want)]; !slices.Equal(got, c.want) {
			t.Errorf("%s: budgets %v, want %v", c.name, got, c.want)
		}
		amount := model.Cents(0)
		if list := h.asOf("2026-11-23 12:00").Budgets().Entries; list[1].Amount != nil {
			amount = *list[1].Amount
		}
		if amount != c.want[len(c.want)-1] {
			t.Errorf("%s: the list shows %d for it", c.name, amount)
		}
	}
}

// savingsGone is €450 every Monday, kept when its bank was disconnected on 18 December, with nothing matched since.
func savingsGone(t *testing.T) *history {
	h := mondays(t, 15)
	h.edit("2026-12-18 12:00", adding(byHand("2026-12-17", 30000, model.Weekly)))
	h.Kept = h.asOf("2026-12-18 12:00").Keep()
	h.Entries, h.Traces = nil, nil
	return h
}

func TestAnEditLeavesFrozenBudgetsThatCannotBeWorkedOutAgain(t *testing.T) {
	const now = "2026-12-18 12:00"
	h := savingsGone(t)
	before := figures(h.asOf(now))
	add := adding(byHand("2026-12-10", 20000, model.Weekly))
	// What is put over a finished period takes its place for good, and is counted.
	if o, err := h.asOf(now).Outlook(add); err != nil || o.Changes != 2 || *o.Span != (model.Span{From: "2026-12-07", To: "2026-12-16"}) {
		t.Errorf("outlook %+v, %v", o, err)
	}
	same(t, "a week cut short", figures(h.edit(now, add)), append(slices.Clone(before[:13]),
		"2026-12-07 2026-12-09 week true 45000 0 45000", "2026-12-10 2026-12-16 week false 20000 0 20000", before[15]))
	same(t, "and whole again", figures(h.edit(now, removing("2026-12-10"))), append(slices.Clone(before[:14]),
		"2026-12-14 2026-12-16 week false - 0 -", before[15]))

	h = savingsGone(t)
	same(t, "up to today", last(h.edit(now, removing("2026-12-17")), 1), []string{"2026-12-14 2026-12-20 week true 45000 0 -"})

	// One budget moves past another, which stays as it was.
	h = savingsGone(t)
	h.edit(now, adding(model.BudgetInput{First: "2026-10-05", Matched: true}))
	h.edit(now, adding(byHand("2026-09-21", 10000, model.Weekly)))
	r := h.edit(now, changing("2026-09-21", byHand("2026-12-16", 10000, model.Weekly)))
	if got := budgets(r)[4:14]; slices.Min(got) != 45000 {
		t.Errorf("the budget passed by has %v", got)
	}
}

func TestAMatchedBudgetWhoseTransferIsGoneCanBeginOnAnotherDay(t *testing.T) {
	const now = "2026-12-18 12:00"
	h := upgraded(t)
	h.Entries, h.Traces = nil, nil
	h.buy("2026-09-08 12:00", 100)
	h.edit(now, adding(byHand("2027-01-04", 100, model.Weekly)))
	pick := h.asOf(now).Budgets().Entries[3].Pick
	r := h.edit(now, changing("", model.BudgetInput{First: "2026-09-16", Matched: true, Pick: pick}))
	same(t, "from a Wednesday", figures(r)[1:4], []string{
		"2026-09-14 2026-09-15 week false - 0 -", "2026-09-16 2026-09-20 week true 45000 0 45000", "2026-09-21 2026-09-27 week true 45000 0 45000",
	})
	r = h.edit(now, changing("2026-09-16", model.BudgetInput{First: "2026-09-14", Matched: true, Pick: pick}))
	same(t, "from its Monday", figures(r)[1:2], []string{"2026-09-14 2026-09-20 week true 45000 0 45000"})
}

func TestWeeksTheBankWasNotReadForGetTheirBudgetOnceItIs(t *testing.T) {
	h := mondays(t, 18)
	h.unread = "2026-11-20"
	r := h.edit("2026-12-18 12:00", adding(byHand("2027-01-04", 50000, model.Weekly)))
	if got := budgets(r); !slices.Equal(got[10:], []model.Cents{45000, 0, 0, 0, 0}) {
		t.Errorf("while it is not read, the budgets are %v", got)
	}
	h.Kept = r.Keep()
	h.unread = ""
	if got := budgets(h.asOf("2026-12-19 12:00")); slices.Min(got) != 45000 {
		t.Errorf("once it is, the budgets are %v", got)
	}
}

func TestAWeekCutWhileItsTransferIsLostKeepsItsAmountInBothParts(t *testing.T) {
	const now = "2026-12-18 12:00"
	h := mondays(t, 15)
	h.edit(now, adding(model.BudgetInput{First: "2026-11-02", Matched: true}))
	before := figures(h.asOf(now))[:14]
	h.Entries, h.Traces = nil, nil
	r := h.edit(now, changing("2026-11-02", model.BudgetInput{First: "2026-12-09", Matched: true}))
	same(t, "cut", last(r, 3)[:2], []string{"2026-12-07 2026-12-08 week true 45000 0 45000", "2026-12-09 2026-12-13 week true 45000 0 45000"})
	same(t, "whole", figures(h.edit(now, removing("2026-12-09")))[:14], before)
}

func TestAPeriodMadeWholeStopsAtTheNextOne(t *testing.T) {
	for _, e := range []model.BudgetEdit{removing("2026-09-10"), changing("2026-09-10", model.BudgetInput{First: "2026-10-06", Matched: true})} {
		h := newHistory(t)
		h.buy("2026-09-01 12:00", 100)
		h.Budgets[0].Rhythm = model.DefaultRhythm
		h.weekly("2026-09-08", "07:10", 45000, 45000)
		h.edit("2026-09-17 12:00", adding(model.BudgetInput{First: "2026-09-10", Matched: true}))
		h.weekly("2026-09-22", "07:10", 45000, 45000, 45000, 45000, 45000)
		h.Kept = h.asOf("2026-10-25 12:00").Keep()
		h.Entries, h.Traces = h.Entries[:1], nil
		h.edit("2026-10-25 12:00", e) // which checks the rows
	}
}

func TestTheWeekOfTodayGoesOnWaitingForItsTransferAfterABudgetWasAddedAndRemoved(t *testing.T) {
	h := mondays(t, 10)
	h.edit("2026-11-18 12:00", adding(byHand("2026-11-18", 100, model.Weekly)))
	h.edit("2026-11-18 12:00", removing("2026-11-18"))
	h.pocketIn("savings", "2026-11-18 15:00", 45000)
	same(t, "this week", last(h.asOf("2026-11-18 16:00"), 1), []string{"2026-11-16 2026-11-22 week true 45000 0 -"})
}

func TestAWeekDividedBetweenTwoLostTransfersIsJoinedAgain(t *testing.T) {
	const now = "2026-12-18 12:00"
	for _, e := range []model.BudgetEdit{removing("2026-12-10"), changing("2026-12-10", model.BudgetInput{First: "2026-12-07", Matched: true})} {
		h := mondays(t, 15)
		h.edit(now, adding(model.BudgetInput{First: "2026-12-10", Matched: true}))
		same(t, "divided", last(h.asOf(now), 3)[:2], []string{"2026-12-07 2026-12-09 week true 45000 0 45000", "2026-12-10 2026-12-13 week true 45000 0 45000"})
		h.Entries, h.Traces = nil, nil
		same(t, "joined", last(h.edit(now, e), 2)[:1], []string{"2026-12-07 2026-12-13 week true 45000 0 45000"})
	}
}

func TestAWeekMadeWholeKeepsTheAmountOneOfItsPartsHad(t *testing.T) {
	const now = "2026-12-18 12:00"
	h := mondays(t, 13)
	h.weekly("2026-12-14", "07:10", 45000)
	h.edit(now, adding(model.BudgetInput{First: "2026-12-10", Matched: true}))
	h.Entries, h.Traces = nil, nil
	same(t, "divided", last(h.asOf(now), 3)[:2], []string{"2026-12-07 2026-12-09 week true - 0 -", "2026-12-10 2026-12-13 week true 45000 0 45000"})
	same(t, "joined", last(h.edit(now, removing("2026-12-10")), 2)[:1], []string{"2026-12-07 2026-12-13 week true 45000 0 45000"})
}

func TestAMatchedBudgetMovedToTheDayOfItsTransferNoLongerOpensWithAnEarlierOne(t *testing.T) {
	const now = "2026-11-25 12:00"
	h := newHistory(t)
	h.weekly("2026-10-19", "07:10", 45000, 45000, 45000, 0, 45000, 45000)
	h.Budgets[0].Budget = model.Budget{Amount: 10000, Currency: "EUR", Rhythm: model.DefaultRhythm}
	r := h.edit(now, adding(model.BudgetInput{First: "2026-11-12", Matched: true}))
	same(t, "from Thursday", last(r, 3)[:1], []string{"2026-11-12 2026-11-15 week true 45000 0 45000"})
	r = h.edit(now, changing("2026-11-12", model.BudgetInput{First: "2026-11-09", Matched: true}))
	same(t, "from Monday", last(r, 3)[:1], []string{"2026-11-09 2026-11-15 week true - 0 -"})
}

func TestALaterBudgetLeavesThePeriodOfTodayAsItShows(t *testing.T) {
	const now = "2026-09-20 12:00"
	h := newHistory(t)
	for d := model.Date("2026-09-07"); d <= "2026-09-20"; d = d.AddDays(1) {
		h.pocketIn("holidays", string(d)+" 08:00", 3000)
	}
	// Known for a regular transfer only on the day after the week began, as its third came late.
	for _, day := range []string{"2026-09-04", "2026-09-11", "2026-09-19"} {
		h.pocketIn("savings", day+" 07:10", 60000)
	}
	before := figures(h.asOf(now))
	same(t, "the week of today", before[len(before)-1:], []string{"2026-09-18 2026-09-24 week true 60000 0 -"})
	same(t, "with a later budget", figures(h.edit(now, adding(byHand("2026-11-02", 100, model.Weekly)))), before)
}

func TestTimeBeforeAMatchedBudgetStaysDividedAsWhenItWasSaved(t *testing.T) {
	h := newHistory(t)
	h.buy("2026-08-20 12:00", 100)
	h.weekly("2026-09-04", "07:10", 45000, 45000, 45000, 45000)
	h.weeklyFrom("holidays", "2026-09-09", "07:10", 50000, 50000, 50000)
	h.edit("2026-09-28 12:00", changing("", model.BudgetInput{First: "2026-09-25", Matched: true}))
	want := figures(h.asOf("2026-09-28 12:00"))[:5]
	same(t, "weeks from Friday", want[:1], []string{"2026-08-14 2026-08-20 week false - 100 -"})
	h.weeklyFrom("holidays", "2026-09-30", "07:10", 50000, 50000, 50000)
	same(t, "once the app follows another", figures(h.asOf("2026-10-15 12:00"))[:5], want)
	h.Entries, h.Traces = h.Entries[:1], nil
	h.edit("2026-10-15 12:00", changing("2026-09-25", model.BudgetInput{First: "2026-10-02", Matched: true}))
	same(t, "once every transfer is gone", figures(h.asOf("2026-10-15 12:00"))[:5], want)
}

// After any edits, days pass and transfers come, stop, move and change. What is finished stays as it was shown, but
// for the last matched budget, which goes on learning from its transfer.
func TestAFinishedPeriodNeverChangesByItself(t *testing.T) {
	for seed := range uint64(60) {
		g := rand.New(rand.NewPCG(seed, 3))
		h := newHistory(t)
		day, due, amount := model.Date("2026-09-07"), model.Date("2026-09-07"), model.Cents(45000)
		other := day.AddDays(g.IntN(20))
		h.buy("2026-09-01 12:00", 100)
		pass := func(days int) {
			for range days {
				day = day.AddDays(1)
				if day >= due {
					if g.IntN(6) > 0 {
						h.pocketIn("savings", string(day)+" 07:10", amount)
					}
					if g.IntN(6) == 0 {
						amount += 5000
					}
					due = day.AddDays([]int{7, 7, 7, 7, 7, 8, 14}[g.IntN(7)])
				}
				if day >= other {
					h.pocketIn("holidays", string(day)+" 08:00", 60000)
					other = day.AddDays(7)
				}
			}
		}
		at := func() string { return string(day) + " 12:00" }
		pass(20 + g.IntN(30))
		for range 4 {
			r := h.asOf(at())
			switch g.IntN(6) {
			case 0:
				h.unread = day // and perhaps approved again later
			case 1, 2:
				h.unread = ""
			case 3:
				// The bank is disconnected, and another one's transfers may come.
				h.Kept = r.Keep()
				h.Entries, h.Traces, h.unread = h.Entries[:1], nil, ""
				amount += 1000
				gone := figures(h.asOf(at()))
				for i, p := range r.periods[:len(r.periods)-1] {
					if p.budget != nil && !slices.Contains(gone, figures(r)[i]) {
						t.Fatalf("seed %d: without the bank %s is not in %q", seed, figures(r)[i], gone)
					}
				}
			}
			r = h.asOf(at())
			in := byHand(day.AddDays(g.IntN(60)-35), model.Cents(1000+g.IntN(90000)), []model.Length{model.Daily, model.Weekly, model.Monthly}[g.IntN(3)])
			in.Matched = g.IntN(2) == 0
			one := r.items[g.IntN(len(r.items))]
			e := adding(in)
			switch g.IntN(4) {
			case 0:
				e = removing(one.First)
			case 1:
				in.Pick = one.Pick
				e = changing(one.First, in)
			}
			outlook, err := r.Outlook(e)
			if errors.Is(err, model.ErrSameDay) || errors.Is(err, model.ErrOnlyBudget) {
				continue
			}
			shown := map[string]bool{}
			for _, f := range figures(r) {
				shown[f] = true
			}
			r = h.edit(at(), e)
			after, changed := map[string]bool{}, 0
			for _, f := range figures(r) {
				after[f] = true
			}
			for f := range shown {
				if !after[f] {
					changed++
				}
			}
			if changed != outlook.Changes {
				t.Fatalf("seed %d: %+v changed %d periods, and the outlook says %+v", seed, e, changed, outlook)
			}

			seen := map[model.Date]string{}
			listed := map[model.Date]string{}
			for range 3 + g.IntN(30) {
				r := h.asOf(at())
				all := figures(r)
				for i, p := range r.periods[:len(r.periods)-1] {
					was, ok := seen[p.First]
					if ok && was != all[i] {
						t.Fatalf("seed %d, on %s after %+v: %q became %q\nlist %+v", seed, day, e, was, all[i], h.Budgets)
					}
					// One without a budget that ended while the bank was not read may still get it.
					if p.budget == nil && h.unread != "" && p.Last >= h.unread {
						continue
					}
					if p.frozen || p.item != len(r.items)-1 || !r.items[p.item].Matched {
						seen[p.First] = all[i]
					}
				}
				for _, e := range r.Budgets().Entries {
					if e.Phase != model.BudgetEarlier || h.unread != "" {
						continue
					}
					amount := model.Cents(0)
					if e.Amount != nil {
						amount = *e.Amount
					}
					row := fmt.Sprint(e.Last, e.Matched, amount, e.Source, e.Rhythm, e.Periods)
					if was, ok := listed[e.First]; ok && was != row {
						t.Fatalf("seed %d, on %s: the budget of %q was listed as %s and is as %s", seed, day, e.First, was, row)
					}
					listed[e.First] = row
				}
				pass(1)
			}
		}
	}
}

func TestAPeriodMadeWholeStopsAtOneThatIsOnlyPartlyInside(t *testing.T) {
	const now = "2026-12-18 12:00"
	h := newHistory(t)
	h.weekly("2026-09-03", "07:10", slices.Repeat([]model.Cents{45000}, 16)...)
	h.weeklyFrom("holidays", "2026-09-01", "08:00", slices.Repeat([]model.Cents{20000}, 16)...)
	var holidays string
	for _, tr := range h.asOf(now).Budget().Transfers {
		if tr.Amount == 20000 {
			holidays = tr.ID
		}
	}
	h.edit(now, adding(model.BudgetInput{First: "2026-10-08", Matched: true, Pick: holidays}))
	h.Kept = h.asOf(now).Keep()
	h.Entries, h.Traces = nil, nil
	h.edit(now, removing("2026-10-08")) // which checks the rows
}

func TestTheWeekOfTodayWithoutAnAmountStillTakesTheTransferThatComesLater(t *testing.T) {
	const now = "2026-11-11 12:00"
	h := newHistory(t)
	h.weekly("2026-09-03", "07:10", slices.Repeat([]model.Cents{45000}, 8)...)
	h.edit(now, adding(byHand("2026-10-27", 100, model.Weekly)))
	h.Kept = h.asOf(now).Keep()
	h.Entries, h.Traces = nil, nil
	h.edit(now, changing("2026-10-27", model.BudgetInput{First: "2026-11-10", Matched: true}))
	h.weekly("2026-11-12", "07:10", 45000, 45000, 45000)
	same(t, "the week of its transfer", last(h.asOf("2026-11-27 12:00"), 4)[:2], []string{
		"2026-11-10 2026-11-11 week true - 0 -", "2026-11-12 2026-11-18 week true 45000 0 45000"})
}

func TestAnOutlookSaysWhatGoalsWouldTakeOfTheBudget(t *testing.T) {
	s := newSaver(t)
	s.goal(90000, "2026-03-09", 2000)
	set := func(first model.Date, amount model.Cents, every model.Length) model.BudgetInput {
		return model.BudgetInput{First: first, Amount: amount, Rhythm: model.Rhythm{Every: every, Day: 1}}
	}
	for _, c := range []struct {
		name string
		edit model.BudgetEdit
		want model.GoalsTake
	}{
		{"a new amount", model.BudgetEdit{Op: model.BudgetOpChange, Input: set("", 10000, model.Weekly)},
			model.GoalsTake{First: "2026-03-16", Last: "2026-03-22", Budget: 10000, Saving: 2000}},
		{"less than the goals save", model.BudgetEdit{Op: model.BudgetOpChange, Input: set("", 1500, model.Weekly)},
			model.GoalsTake{First: "2026-03-16", Last: "2026-03-22", Budget: 1500, Saving: 1500}},
		{"one that begins later", model.BudgetEdit{Op: model.BudgetOpAdd, Input: set("2026-04-06", 5000, model.Weekly)},
			model.GoalsTake{First: "2026-04-06", Last: "2026-04-12", Budget: 5000, Saving: 2000}},
		// March has been saved from already.
		{"by the month", model.BudgetEdit{Op: model.BudgetOpChange, Input: set("", 62000, model.Monthly)},
			model.GoalsTake{First: "2026-04-01", Last: "2026-04-30", Budget: 62000, Saving: 8696}},
	} {
		out, err := s.on("2026-03-11 12:00").Outlook(c.edit)
		if err != nil || out.Goals == nil || *out.Goals != c.want {
			t.Errorf("%s: %+v %v, want %+v", c.name, out.Goals, err, c.want)
		}
	}
	s.g.Goals[0].Bought = "2026-03-10"
	if out, err := s.on("2026-03-11 12:00").Outlook(model.BudgetEdit{Op: model.BudgetOpChange, Input: set("", 10000, model.Weekly)}); err != nil || out.Goals != nil {
		t.Errorf("with nothing left to save for: %+v %v", out.Goals, err)
	}
}

func TestAnOutlookCountsWhatGoalsSaveTodayOnceTheChangeIsMade(t *testing.T) {
	// 1 June 2026 is a Monday.
	const monday, wednesday = "2026-06-01 12:00", "2026-06-03 12:00"
	matched := model.BudgetItem{Budget: model.Budget{Matched: true, Rhythm: model.DefaultRhythm}}
	may := matched
	may.First = "2026-05-04"
	weekly, monthly := []model.BudgetItem{weeklyFrom("", 1, 15000)}, []model.BudgetItem{monthlyFrom("", 80000)}
	unknown := []model.BudgetItem{matched}
	week := func(first model.Date, amount model.Cents) model.BudgetInput {
		return model.BudgetInput{First: first, Amount: amount, Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}
	}
	days := model.BudgetInput{Amount: 800, Rhythm: model.Rhythm{Every: model.Daily}}
	for _, c := range []struct {
		name, at, zone string
		list           []model.BudgetItem
		edit           model.BudgetEdit
		price          model.Cents
		want           model.GoalsTake
	}{
		{"a week that begins today", monday, "", unknown, changing("", week("", 20000)), 90000,
			model.GoalsTake{First: "2026-06-01", Last: "2026-06-07", Budget: 20000, Saving: 2000}},
		{"a week already running", wednesday, "", unknown, changing("", week("", 20000)), 90000,
			model.GoalsTake{First: "2026-06-08", Last: "2026-06-14", Budget: 20000, Saving: 2000}},
		{"less than goals save", monday, "", unknown, changing("", week("", 1500)), 90000,
			model.GoalsTake{First: "2026-06-01", Last: "2026-06-07", Budget: 1500, Saving: 1500}},
		{"a goal that needs less", monday, "", unknown, changing("", week("", 20000)), 1000,
			model.GoalsTake{First: "2026-06-01", Last: "2026-06-07", Budget: 20000, Saving: 1000}},
		{"a week saved from already", monday, "", weekly, changing("", week("", 20000)), 3000,
			model.GoalsTake{First: "2026-06-08", Last: "2026-06-14", Budget: 20000, Saving: 1000}},
		{"days of a week saved from already", wednesday, "", weekly, changing("", days), 90000,
			model.GoalsTake{First: "2026-06-08", Last: "2026-06-08", Budget: 800, Saving: 286}},
		{"weeks of a month saved from already", wednesday, "", monthly, changing("", week("", 20000)), 90000,
			model.GoalsTake{First: "2026-07-06", Last: "2026-07-12", Budget: 20000, Saving: 2000}},
		{"moved to a later day, after two weeks that save too", monday, "", append(slices.Clone(weekly), may), changing("2026-05-04", week("2026-06-15", 20000)), 5000,
			model.GoalsTake{First: "2026-06-15", Last: "2026-06-21", Budget: 20000, Saving: 1000}},
		{"still Sunday, but Monday already where the goals go by", "2026-05-31 20:00", "Pacific/Auckland", unknown, changing("", week("", 20000)), 90000,
			model.GoalsTake{First: "2026-06-01", Last: "2026-06-07", Budget: 20000, Saving: 2000}},
		{"Monday already, but still Sunday where the goals go by", "2026-06-08 02:00", "America/New_York", weekly, changing("", week("", 20000)), 90000,
			model.GoalsTake{First: "2026-06-08", Last: "2026-06-14", Budget: 20000, Saving: 2000}},
	} {
		s := newSaver(t)
		s.weekly("2026-04-06", "07:10", slices.Repeat([]model.Cents{15000}, 8)...)
		s.Budgets = c.list
		s.goal(c.price, "2026-06-01", 2000)
		s.g.Zone = cmp.Or(c.zone, s.g.Zone)
		if out, err := s.on(c.at).Outlook(c.edit); err != nil || out.Goals == nil || *out.Goals != c.want {
			t.Errorf("%s: %+v %v, want %+v", c.name, out.Goals, err, c.want)
		}
	}
}

func TestAnOutlookPromisesOfAMatchedBudgetOnlyWhatATransferCanBring(t *testing.T) {
	matched := func(first model.Date) model.BudgetInput { return model.BudgetInput{First: first, Matched: true} }
	byTransfer := []model.BudgetItem{{Budget: model.Budget{Matched: true, Rhythm: model.DefaultRhythm}}}
	thisWeek := &model.GoalsTake{First: "2026-06-01", Last: "2026-06-07", Budget: 15000, Saving: 2000}
	nextWeek := &model.GoalsTake{First: "2026-06-08", Last: "2026-06-14", Budget: 15000, Saving: 2000}
	for _, c := range []struct {
		name, at string
		weeks    int // that the transfer has come, each Monday from 6 April
		list     []model.BudgetItem
		edit     model.BudgetEdit
		want     *model.GoalsTake
	}{
		{"no transfer", "2026-05-20 12:00", 0, nil, adding(matched("2026-06-01")), nil},
		{"no transfer until a budget by hand", "2026-05-20 12:00", 0, []model.BudgetItem{weeklyFrom("", 1, 15000), weeklyFrom("2026-06-08", 1, 15000)},
			adding(matched("2026-06-01")), nextWeek},
		{"a transfer due today", "2026-06-01 06:00", 8, byTransfer, changing("", matched("")), thisWeek},
		{"a transfer that is late", "2026-06-03 12:00", 8, byTransfer, changing("", matched("")), thisWeek},
		{"a transfer too late for the week", "2026-06-04 12:00", 8, byTransfer, changing("", matched("")), nextWeek},
		{"a transfer that has come", "2026-06-03 12:00", 9, byTransfer, changing("", matched("")), nextWeek},
	} {
		s := newSaver(t)
		s.weekly("2026-04-06", "07:10", slices.Repeat([]model.Cents{15000}, c.weeks)...)
		if c.list != nil {
			s.Budgets = c.list
		}
		s.goal(90000, "2026-06-01", 2000)
		s.g.Settled = []model.SettledPeriod{{First: "2026-05-25", Last: "2026-05-31"}}
		if out, err := s.on(c.at).Outlook(c.edit); err != nil || !reflect.DeepEqual(out.Goals, c.want) {
			t.Errorf("%s: %+v %v, want %+v", c.name, out.Goals, err, c.want)
		}
	}
}

func TestAnOutlookOfABudgetFarOffDoesNotCountEveryPeriodUntilThen(t *testing.T) {
	for name, saving := range map[string]model.Cents{"no goals": 0, "a goal that saves for ever": 700} {
		s := newSaver(t)
		if saving > 0 {
			s.goal(model.MaxBudget, "2026-03-09", saving)
		}
		began := time.Now()
		out, err := s.on("2026-03-11 12:00").Outlook(adding(byHand("9999-05-13", 3000, model.Daily)))
		if took := time.Since(began); err != nil || out.Goals != nil || took > 500*time.Millisecond {
			t.Errorf("%s: %+v %v after %v", name, out.Goals, err, took)
		}
	}
}
