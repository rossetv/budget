package view

import (
	"fmt"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// topUps are weekly transfers of 365 from the savings pocket into the account that counts, on the Mondays given.
func topUps(days ...model.Date) (main, pocket []model.Entry) {
	for _, d := range days {
		at, _ := time.Parse(time.DateOnly, string(d))
		ref := fmt.Sprintf("%08x-topup", at.Add(7*time.Hour).Unix())
		main = append(main, model.Entry{Account: "main", Reference: ref, Status: model.StatusBooked, Credit: true, Amount: 36500,
			Currency: "EUR", Kind: model.EntryTransfer, BookingDate: d, Text: []string{"To EUR"}})
		pocket = append(pocket, model.Entry{Account: "savings", Reference: ref + "-p", Status: model.StatusBooked, Amount: 36500,
			Currency: "EUR", Kind: model.EntryTransfer, BookingDate: d, TransactionDate: d})
	}
	return main, pocket
}

func TestALateTopUpIsTranslatedWithTheOtherFigures(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-05-04T12:00:00Z")
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main account", "IE29AIBK93115212345678"), account("savings", "Savings", "IE29AIBK93115212345679"))
	h.count("main")
	in, out := topUps("2027-04-05", "2027-04-12", "2027-04-19", "2027-04-26")
	h.read(conn, counted("main", 100000, in...), leftOut("savings", out...))
	h.setUp()
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Matched: true}}}}, nil
	}))
	h.currency(h.sam, "KZT")
	h.with(fakeRates{"2027-05-04": 500})

	own := h.period(h.alex, 0).Period.Now.Expected
	if own == nil || own.Amount != 36500 || !own.Late {
		t.Fatalf("the account's own page expects %+v", own)
	}
	got := h.period(h.sam, 0).Period.Now.Expected
	if got == nil || got.Amount != 182500 {
		t.Errorf("a person who chose tenge is told %+v, want 182500 tenge", got)
	}
}
