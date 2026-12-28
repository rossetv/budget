package rules

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestAChoiceOfAccountsSaysWhenItEndsTheTransferTheBudgetFollows(t *testing.T) {
	const e, today = model.Cents(45000), "2026-04-16 12:00"
	// The budget follows savings into main on seven Wednesdays. joint counts too, spare does not.
	household := func(t *testing.T) *history {
		h := newHistory(t)
		joint, spare := h.Accounts[0], h.Accounts[1]
		joint.Hash, joint.Name, joint.IBAN = "joint", "Joint", "DE75512108001245126199"
		spare.Hash, spare.Name, spare.OtherID = "spare", "Spare", "S-3"
		// One that does not count has been read all the same, and what it holds is still traces.
		spare.LastRead, spare.BalanceRead = joint.LastRead, joint.BalanceRead
		h.Accounts[1].LastRead, h.Accounts[1].BalanceRead = joint.LastRead, joint.BalanceRead
		dollars := spare
		dollars.Hash, dollars.Name, dollars.OtherID, dollars.Currency = "dollars", "Dollars", "S-4", "USD"
		h.Accounts = append(h.Accounts, joint, spare, dollars)
		h.weekly(firstWednesday, "07:10", e, e, e, e, e, e, e)
		return h
	}
	// into sends money from savings to another account than main, whose own side is an entry where it counts.
	into := func(h *history, account, day string, amount model.Cents) {
		at := h.clock(day + " 07:20")
		key := account + day
		if account == "joint" {
			h.add(at, model.Entry{Account: account, Kind: model.EntryTransfer, Credit: true, Amount: amount, Debtor: model.Party{Name: "Alex Example", OtherID: "S-1"}})
			return
		}
		h.Traces = append(h.Traces, model.Trace{Account: account, Key: key, Credit: true, Amount: amount, Currency: "EUR", BookingDate: model.DateOf(at),
			Day: model.DateOf(at), Named: model.NamedOwner, Other: model.MarkNumber(account, "S-1")})
	}
	early := func(account string) func(h *history) {
		return func(h *history) {
			for _, day := range []string{"2026-01-07", "2026-01-14", "2026-01-21"} {
				into(h, account, day, 9000)
			}
		}
	}
	pick := func(h *history) {
		for _, transfer := range h.asOf(today).Budget().Transfers {
			if transfer.InUse {
				h.Budgets[0].Pick = transfer.ID
			}
		}
	}
	byHand := func(h *history) {
		h.Budgets[0].Budget = model.Budget{Amount: 30000, Currency: "EUR", Rhythm: model.DefaultRhythm}
	}
	cases := []struct {
		name  string
		build []func(h *history)
		want  []string
		loses bool
	}{
		{"nothing changes", nil, []string{"main", "joint"}, false},
		{"where it comes from goes in", nil, []string{"main", "joint", "savings"}, true},
		{"where it comes into goes out", nil, []string{"joint"}, true},
		{"an account it does not touch goes in", nil, []string{"main", "joint", "holidays"}, false},
		{"an account in another currency, which the save refuses", nil, []string{"main", "joint", "dollars"}, false},
		{"an account it does not touch goes out", nil, []string{"main"}, false},
		{"picked, and another it came into first goes out", []func(h *history){early("joint"), pick}, []string{"main"}, true},
		{"picked, and another it came into first goes in", []func(h *history){pick, early("spare")}, []string{"main", "joint", "spare"}, true},
		{"left to the app, which finds it again by another name", []func(h *history){early("joint")}, []string{"main"}, false},
		{"set by hand", []func(h *history){byHand}, []string{"joint"}, false},
		{"set by hand, with a later one that follows it", []func(h *history){byHand, func(h *history) {
			h.Budgets = append(h.Budgets, model.BudgetItem{First: "2026-05-06", Budget: model.Budget{Matched: true}})
		}}, []string{"joint"}, true},
		{"still being set up", []func(h *history){func(h *history) { h.Installation.SetUp = false }}, []string{"joint"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := household(t)
			for _, build := range c.build {
				build(h)
			}
			if got := LosesTransfer(h.Ledger, h.clock(today), c.want); got != c.loses {
				t.Errorf("loses it: %v, want %v", got, c.loses)
			}
		})
	}
}
