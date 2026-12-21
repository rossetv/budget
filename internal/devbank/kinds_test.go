package devbank

import (
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func count(l Ledger, place int, keep func(entry) bool) int {
	return len(slices.DeleteFunc(l.lines(place), func(e entry) bool { return !keep(e) }))
}

func TestEveryKindAddsEachKindAndLeavesTheRestAlone(t *testing.T) {
	before := First()
	after := before.EveryKind()
	if got, want := len(after.lines(0)), len(before.lines(0))+10; got != want {
		t.Fatalf("the current account holds %d entries, want %d", got, want)
	}
	if got, want := len(after.lines(1)), len(before.lines(1)); got != want {
		t.Fatalf("the pocket holds %d entries, want %d", got, want)
	}
	old := map[string]bool{}
	for _, e := range before.lines(0) {
		old[reference(e)] = true
	}
	var added []entry
	for _, e := range after.lines(0) {
		if !old[reference(e)] {
			added = append(added, e)
		}
	}
	has := func(what string, ok func(entry) bool) {
		t.Helper()
		if !slices.ContainsFunc(added, ok) {
			t.Errorf("no %s was added", what)
		}
	}
	text := func(e entry) string { return e["remittance_information"].([]string)[0] }
	amount := func(e entry) string { return e["transaction_amount"].(map[string]any)["amount"].(string) }
	has("credit card repayment", func(e entry) bool {
		return text(e) == "Credit card repayment" && e["creditor"].(map[string]any)["name"] == "Alex Robin Sample" &&
			e["creditor_account"].(map[string]any)["iban"] != "IE29AIBK93115212345678" && amount(e) == "612.35"
	})
	has("card check", func(e entry) bool {
		return amount(e) == "0.00" && e["bank_transaction_code"].(map[string]any)["code"] == "CARD_PAYMENT"
	})
	has("exchange", func(e entry) bool {
		return e["bank_transaction_code"].(map[string]any)["code"] == "EXCHANGE" && e["exchange_rate"] != nil
	})
	has("pocket move", func(e entry) bool { return text(e) == "To EUR Savings" && amount(e) == "150.00" })
	has("cancelled payment", func(e entry) bool { return e["status"] == "CNCL" })
	has("declined payment", func(e entry) bool { return e["status"] == "RJCT" })
	has("interest", func(e entry) bool {
		return text(e) == "Interest" && amount(e) == "0.42" && e["credit_debit_indicator"] == "CRDT"
	})
	has("refund", func(e entry) bool {
		return e["bank_transaction_code"].(map[string]any)["code"] == "CARD_REFUND" && amount(e) == "10.99"
	})
	has("money in from a person", func(e entry) bool { return e["credit_debit_indicator"] == "CRDT" && amount(e) == "400.00" })
	has("booking in another currency", func(e entry) bool { return e["transaction_amount"].(map[string]any)["currency"] == "USD" })
	for _, e := range added {
		if t0 := timeOf(e); t0.After(after.at) || after.at.Sub(t0) > 3*24*time.Hour {
			t.Errorf("%s is dated %s, outside the ledger's last three days", reference(e), t0)
		}
	}
}

func TestEveryKindFollowsTheLedgerToAnotherDay(t *testing.T) {
	at := time.Date(2027, time.June, 11, 7, 0, 0, 0, Zone)
	l := First().EveryKind().At(at)
	for _, e := range l.lines(0) {
		if timeOf(e).After(at) {
			t.Fatalf("%s is still to come at %s", reference(e), at)
		}
	}
	if n := count(l, 0, func(e entry) bool { return e["status"] == "RJCT" }); n != 1 {
		t.Fatalf("%d declined payments, want 1", n)
	}
}

// topUpDays gives the days of the top-ups the current account holds, and says whether the pocket
// holds the same ones.
func topUpDays(t *testing.T, l Ledger) []model.Date {
	t.Helper()
	moves := l.topUps()
	var days []model.Date
	for _, e := range l.lines(0) {
		if moves[reference(e)] {
			days = append(days, model.DateOf(timeOf(e)))
		}
	}
	if n := count(l, 1, func(e entry) bool { return moves[reference(e)] }); n != len(days) {
		t.Fatalf("the pocket sends %d top-ups and the current account gets %d", n, len(days))
	}
	return days
}

func TestBudgetDueHoldsBackTodaysTopUp(t *testing.T) {
	plain := First()
	l := First().BudgetDue()
	today := model.DateOf(l.at)
	days := topUpDays(t, l)
	if len(days) == 0 || len(days) >= len(topUpDays(t, plain)) {
		t.Fatalf("%d top-ups of %d are left", len(days), len(topUpDays(t, plain)))
	}
	for _, d := range days {
		if d >= today {
			t.Errorf("a top-up falls on %s, not before %s", d, today)
		}
	}
	if !slices.Contains(days, today.AddDays(-7)) {
		t.Errorf("last week's top-up is not on the same weekday as today: %v", days[:3])
	}
	if l.accounts[0].balance == plain.accounts[0].balance {
		t.Error("the balance still holds the top-up that was held back")
	}
}

func TestBudgetLateHoldsBackYesterdaysToo(t *testing.T) {
	l := First().BudgetLate()
	today := model.DateOf(l.at)
	days := topUpDays(t, l)
	for _, d := range days {
		if d >= today.AddDays(-1) {
			t.Errorf("a top-up falls on %s, not before %s", d, today.AddDays(-1))
		}
	}
	if !slices.Contains(days, today.AddDays(-8)) {
		t.Errorf("the last top-up is not on the weekday before today's, a week back: %v", days[:3])
	}
}

func TestTheBuildersGiveACopyAndLeaveTheLedgerAsItWas(t *testing.T) {
	base := First()
	want := len(base.lines(0))
	base.EveryKind()
	base.BudgetDue()
	base.BudgetLate()
	if got := len(base.lines(0)); got != want || len(base.accounts[0].made) != 1 {
		t.Errorf("the ledger changed: %d entries of %d, %d makers", got, want, len(base.accounts[0].made))
	}
}
