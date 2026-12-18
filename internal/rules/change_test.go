package rules

import (
	"errors"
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

// apply saves a change as the store would, and works the figures out again.
func (h *history) apply(c model.BudgetChange, at string) (*Rules, error) {
	b, k, err := h.asOf(at).Change(c)
	if err != nil {
		return nil, err
	}
	h.Budget = b
	h.Kept.Periods = k.Periods
	return h.asOf(at), nil
}

func TestABudgetSetByHandCountsFromItsPeriodThatHoldsToday(t *testing.T) {
	h := mondays(t, 11)
	h.buy("2026-10-20 12:00", 3000)
	h.buy("2026-10-27 12:00", 2000)
	before := budgets(h.asOf("2026-11-18 12:00"))
	r, err := h.apply(model.BudgetChange{Amount: 180000, Rhythm: model.Rhythm{Every: model.Monthly, Day: 25}}, "2026-11-18 12:00")
	if err != nil {
		t.Fatal(err)
	}
	now, last := r.Period(0), r.Period(1)
	if now.First != "2026-10-25" || now.Last != "2026-11-24" || now.Every != model.Monthly || now.TopUp || *now.Budget != 180000 || now.Spent != 2000 {
		t.Errorf("this month is %+v", now)
	}
	if last.First != "2026-10-19" || last.Last != "2026-10-24" || last.Every != model.Weekly || *last.Budget != 45000 || last.Spent != 3000 {
		t.Errorf("the week before it is %+v", last)
	}
	if got := budgets(r); !slices.Equal(got[:len(got)-1], before[:7]) {
		t.Errorf("earlier weeks had %v and now %v", before, got)
	}
	if s := r.Budget(); s.Matched || *s.Amount != 180000 || s.Rhythm != (model.Rhythm{Every: model.Monthly, Day: 25}) || slices.ContainsFunc(s.Transfers, func(t model.RegularTransfer) bool { return t.InUse }) {
		t.Errorf("status %+v", s)
	}
}

func TestAPickedOutsidePaymentCountsFromItsPeriodThatHoldsToday(t *testing.T) {
	h := mondays(t, 15)
	for _, day := range []string{"2026-09-28", "2026-10-28", "2026-11-27", "2026-12-28"} {
		h.paid("Sample Studio", day+" 09:00", 150000)
	}
	r := h.asOf("2026-12-18 12:00")
	status := r.Budget()
	studio := slices.IndexFunc(status.Transfers, func(t model.RegularTransfer) bool { return !t.Own })
	if len(status.Transfers) != 2 || studio < 0 || status.Transfers[studio].Choice || status.Transfers[studio].Rhythm != (model.Rhythm{Every: model.Monthly, Day: 28}) || *status.Amount != 45000 {
		t.Fatalf("status %+v", status)
	}
	r, err := h.apply(model.BudgetChange{Matched: true, Pick: status.Transfers[studio].ID}, "2026-12-18 12:00")
	if err != nil {
		t.Fatal(err)
	}
	if p := r.Period(0); p.First != "2026-11-28" || p.Last != "2026-12-27" || p.Budget == nil || *p.Budget != 150000 || !p.TopUp {
		t.Errorf("this month is %+v", p)
	}
	if p := r.Period(1); p.First != "2026-11-23" || p.Last != "2026-11-27" || *p.Budget != 45000 {
		t.Errorf("the week before it is %+v", p)
	}
}

func TestTheFirstBudgetReachesBackOverEverything(t *testing.T) {
	for _, c := range []struct {
		name  string
		setUp bool
		build func(*history)
	}{
		{"during setup, though one was found", false, func(h *history) { h.weekly("2026-09-07", "07:10", 45000, 45000, 45000) }},
		{"after setup, while none was ever known", true, func(*history) {}},
	} {
		h := newHistory(t)
		h.Installation.SetUp = c.setUp
		c.build(h)
		h.buy("2026-08-12 12:00", 3000)
		r, err := h.apply(model.BudgetChange{Amount: 20000, Rhythm: model.Rhythm{Every: model.Weekly, Day: 5}}, "2026-09-30 12:00")
		if err != nil {
			t.Fatal(err)
		}
		if len(h.Kept.Periods) != 0 || r.Period(r.Oldest()).First != "2026-08-07" || slices.Contains(budgets(r), 0) {
			t.Errorf("%s: kept %+v, oldest from %s, budgets %v", c.name, h.Kept.Periods, r.Period(r.Oldest()).First, budgets(r))
		}
	}
}

func TestAChangeIsCheckedFirst(t *testing.T) {
	h := mondays(t, 4)
	r := h.asOf("2026-10-01 12:00")
	for _, c := range []model.BudgetChange{
		{Amount: 0, Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}},
		{Amount: 100, Rhythm: model.Rhythm{Every: model.Weekly, Day: 8}},
		{Amount: 100, Rhythm: model.Rhythm{Every: model.Daily, Day: 3}},
		{Amount: 100, Rhythm: model.Rhythm{Every: "fortnight", Day: 1}},
	} {
		if _, _, err := r.Change(c); err == nil {
			t.Errorf("%+v was taken", c)
		}
	}
	if _, _, err := r.Change(model.BudgetChange{Matched: true, Pick: "week/1/none"}); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("an unknown pick gives %v", err)
	}
	choice := r.Budget().Transfers[0].ID
	if b, _, err := r.Change(model.BudgetChange{Matched: true, Pick: choice}); err != nil || b.Pick != "" || !b.Matched {
		t.Errorf("picking the app's own choice gives %+v, %v", b, err)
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
	h.Budget = model.Budget{Amount: 20000, Currency: "GBP", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}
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
	h := newHistory(t)
	h.Installation.SetUp = false
	h.Budget = model.Budget{Amount: 20000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 5}}
	h.weekly("2026-09-07", "07:10", 45000, 45000, 45000)
	h.buy("2026-08-26 12:00", 3000)
	r, err := h.apply(model.BudgetChange{Matched: true}, "2026-09-23 12:00")
	if err != nil {
		t.Fatal(err)
	}
	if got := budgets(r); len(h.Kept.Periods) != 0 || r.Period(r.Oldest()).First != "2026-08-24" || !slices.Equal(got, []model.Cents{0, 0, 45000, 45000, 45000}) {
		t.Errorf("kept %+v, budgets %v from %v", h.Kept.Periods, got, firsts(r))
	}
}

func TestABudgetSetByHandHoldsWhenEveryEntryIsDatedAfterToday(t *testing.T) {
	h := newHistory(t)
	h.Installation.SetUp = false
	h.buy("2026-10-12 12:00", 3000)
	r, err := h.apply(model.BudgetChange{Amount: 15000, Rhythm: model.Rhythm{Every: model.Weekly, Day: 5}}, "2026-09-30 12:00")
	if err != nil {
		t.Fatal(err)
	}
	now := r.Period(0)
	if now.First != "2026-09-25" || now.Last != "2026-10-01" || now.Budget == nil || *now.Budget != 15000 {
		t.Errorf("this week is %+v", now)
	}
	if s := r.Budget(); s.Amount == nil || *s.Amount != 15000 || s.Rhythm != (model.Rhythm{Every: model.Weekly, Day: 5}) {
		t.Errorf("status %+v", s)
	}
}
