package rules

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// matchedWeeks has four Wednesday top-ups of 450.00 up to 25 March, and a purchase after the last.
func matchedWeeks(t *testing.T) *history {
	h := newHistory(t)
	h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 45000)
	h.buy("2026-03-26 10:00", 1000)
	h.balance(60000)
	return h
}

func topUpRows(r *Rules) []model.Spending {
	var out []model.Spending
	for _, s := range r.Spending() {
		if s.TopUp {
			out = append(out, s)
		}
	}
	return out
}

func TestEveryMatchedPeriodsTopUpIsMarkedAndLockedEvenAfterAPersonLeftItOut(t *testing.T) {
	h := matchedWeeks(t)
	r := h.asOf("2026-03-31 12:00")
	rows := topUpRows(r)
	if len(rows) != 4 {
		t.Fatalf("%d top-ups marked, want one for each of the four weeks", len(rows))
	}
	h.Exclusions = map[[2]string]bool{{rows[0].Account, rows[0].Key}: true}
	for _, s := range topUpRows(h.asOf("2026-03-31 12:00")) {
		if s.Kind != model.KindPlain || s.As != model.FlowIncome || s.Excluded || s.Locked != model.LockedTopUp {
			t.Errorf("top-up of %s: %+v", s.Day(), s)
		}
	}
	if len(topUpRows(h.asOf("2026-03-31 12:00"))) != 4 {
		t.Error("a stored exclusion took a top-up out of the marked ones")
	}
}

func TestABudgetSetByHandHasNoTopUpRowAndAnyTransferCanBeLeftOut(t *testing.T) {
	h := matchedWeeks(t)
	h.Budgets = []model.BudgetItem{{Budget: model.Budget{Amount: 40000, Currency: "EUR", Rhythm: model.DefaultRhythm}}}
	first := h.Entries[0]
	h.Exclusions = map[[2]string]bool{{first.Account, first.Key}: true}
	r := h.asOf("2026-03-31 12:00")
	if got := topUpRows(r); len(got) != 0 {
		t.Errorf("marked %d top-ups under a budget set by hand", len(got))
	}
	for _, s := range r.Spending() {
		if s.Key == first.Key && (!s.Excluded || s.Locked != model.LockedNone) {
			t.Errorf("the transfer a person left out: %+v", s)
		}
	}
}

func TestTheBudgetIsDueOnItsDayAndLateAfterIt(t *testing.T) {
	h := matchedWeeks(t)
	now := h.asOf("2026-04-01 12:00").Now()
	if e := now.Expected; e == nil || e.On != "2026-04-01" || e.Late || e.Amount != 45000 {
		t.Fatalf("on the day: %+v", e)
	}
	if now.BudgetLeft != 0 || now.Extra != 60000 {
		t.Errorf("before it arrives, left %d and extra %d", now.BudgetLeft, now.Extra)
	}
	if e := h.asOf("2026-04-02 12:00").Now().Expected; e == nil || !e.Late || e.On != "2026-04-01" {
		t.Errorf("the day after: %+v", e)
	}
}

func TestOnceThePendingTopUpShowsNothingIsExpectedAndEverythingOfThePeriodCounts(t *testing.T) {
	h := matchedWeeks(t)
	h.buy("2026-04-01 06:00", 2000)
	h.pocketIn("savings", "2026-04-01 07:10", 45000)
	h.Entries[len(h.Entries)-1].Status = model.StatusPending
	h.balance(100000)
	now := h.asOf("2026-04-01 12:00").Now()
	if now.Expected != nil {
		t.Errorf("expected %+v with the top-up shown", now.Expected)
	}
	if now.BudgetLeft != 43000 {
		t.Errorf("budget left %d, want the budget less the purchase made before it arrived", now.BudgetLeft)
	}
}

func TestABudgetBegunAfterItsDayIsNotExpectedYet(t *testing.T) {
	h := matchedWeeks(t)
	h.Budgets = []model.BudgetItem{{Budget: model.Budget{Matched: true}}, {First: "2026-04-02", Budget: model.Budget{Matched: true}}}
	if e := h.asOf("2026-04-03 12:00").Now().Expected; e != nil {
		t.Errorf("expected %+v from a budget that began after the day", e)
	}
}

func TestATopUpOnThePeriodsFirstDayIsNotLateWhenTrackingStartsInsideThePeriod(t *testing.T) {
	h := matchedWeeks(t)
	h.Installation.TrackFrom = "2026-03-27"
	now := h.asOf("2026-03-31 12:00").Now()
	if now.BudgetLeft != 45000 || now.Expected != nil {
		t.Errorf("left %d, expected %+v with the top-up arrived", now.BudgetLeft, now.Expected)
	}
}

func TestWeeksKeptWithABudgetSetByHandKeepTheirTransfersOutOfTheTopUpsUnderAMatchedItem(t *testing.T) {
	h := matchedWeeks(t)
	amount := model.Cents(40000)
	for _, first := range []model.Date{"2026-03-04", "2026-03-11"} {
		h.Kept.Periods = append(h.Kept.Periods, model.KeptPeriod{First: first, Last: first.AddDays(6), Rhythm: model.DefaultRhythm, Budget: &amount, Currency: "EUR"})
	}
	h.Budgets = []model.BudgetItem{{Budget: model.Budget{Matched: true}}}
	first := h.Entries[1]
	h.Exclusions = map[[2]string]bool{{first.Account, first.Key}: true}
	for _, s := range topUpRows(h.asOf("2026-03-31 12:00")) {
		if s.Day() == "2026-03-04" || s.Day() == "2026-03-11" {
			t.Errorf("transfer of %s in a hand-set week marked as a top-up: %+v", s.Day(), s)
		}
	}
}
