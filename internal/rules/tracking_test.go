package rules

import (
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestTheTrackingStartHidesWhatCameBeforeAndOnlyThat(t *testing.T) {
	h := mondays(t, 7)
	h.buy("2026-09-30 12:00", 900)
	h.buy("2026-10-04 12:00", 1000)
	h.buy("2026-10-08 12:00", 2000)
	h.balance(60000)
	const now = "2026-10-21 12:00"
	all := h.asOf(now)
	before := figures(all)

	h.Installation.TrackFrom = "2026-10-05"
	r := h.asOf(now)
	same(t, "from 5 October", figures(r), before[4:])
	if len(countedRows(r)) != 1 || r.Ago("2026-10-04") <= r.Oldest() || r.Hidden("2026-10-05") != 2 || r.Hidden("2026-10-01") != 1 || r.Hidden("") != 0 {
		t.Errorf("%d purchases, %d/%d/%d hidden", len(countedRows(r)), r.Hidden("2026-10-05"), r.Hidden("2026-10-01"), r.Hidden(""))
	}
	if a, b := r.Now(), all.Now(); a.Balance != b.Balance || a.BudgetLeft != b.BudgetLeft || !r.Budget().Matched || *r.Budget().Amount != 45000 {
		t.Errorf("now %+v, without a start %+v", a, b)
	}
	if !slices.EqualFunc(r.Keep().Periods, all.Keep().Periods, func(a, b model.KeptPeriod) bool { return a.First == b.First && a.Last == b.Last }) {
		t.Errorf("the start changes what is kept: %+v", r.Keep().Periods)
	}

	h.Installation.TrackFrom = "2026-10-01"
	if r := h.asOf(now); len(countedRows(r)) != 2 || countedRows(r)[1].Key != countedRows(all)[1].Key {
		t.Errorf("moved earlier, the purchases are %+v", countedRows(r))
	}
	same(t, "from 1 October", figures(h.asOf(now))[:1], []string{"2026-10-01 2026-10-04 week true 45000 1000 44000"})
}

func TestAStartInsideThePeriodOfTodayKeepsItsWholeMatchedBudget(t *testing.T) {
	h := mondays(t, 7)
	h.buy("2026-10-19 12:00", 1000)
	h.buy("2026-10-21 12:00", 2000)
	h.Installation.TrackFrom = "2026-10-20"
	r := h.asOf("2026-10-21 12:00")
	same(t, "from Tuesday", figures(r), []string{"2026-10-20 2026-10-25 week true 45000 2000 -"})
	if list := r.Budgets(); list.Current == nil || *list.Current.Amount != 45000 {
		t.Errorf("the list is %+v", list)
	}
	h.Installation.TrackFrom = "2026-10-27" // as when the clock was set back
	if p := h.asOf("2026-10-21 12:00").Period(0); p.Last != "2026-10-25" || p.Spent != 0 {
		t.Errorf("with a start after today the period is %+v", p)
	}
}

func TestAnOutlookCountsPeriodsBeforeTheTrackingStartAndSaysHowManyAreHidden(t *testing.T) {
	const now = "2026-12-16 12:00"
	h := upgraded(t)
	change := changing("2026-10-25", byHand("2026-10-25", 170000, model.Monthly))
	o, err := h.asOf(now).Outlook(change)
	if err != nil || o.Changes != 2 || o.Hidden != 0 || o.Length != model.Monthly {
		t.Fatalf("outlook without a start %+v, %v", o, err)
	}
	h.Installation.TrackFrom = "2026-11-25"
	o, err = h.asOf(now).Outlook(change)
	if err != nil || o.Changes != 2 || o.Hidden != 1 || *o.Span != (model.Span{From: "2026-10-25", To: "2026-11-29"}) {
		t.Errorf("outlook with a start %+v, %v", o, err)
	}
}
