package rules

import (
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func TestAheadFollowsThePlannedBudgetsFromTheEndOfTheCurrentPeriod(t *testing.T) {
	t.Parallel()
	weekly := func(first model.Date, day int, amount model.Cents) model.BudgetItem {
		return model.BudgetItem{First: first, Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: day}}}
	}
	// Tuesday 4 May, in a week from Friday; from Wednesday the 12th another amount, in weeks from Monday.
	l := model.Ledger{
		Accounts: []model.Account{{Hash: "main", Currency: "EUR", Counts: true}},
		Budgets:  []model.BudgetItem{weekly("", 5, 36500), weekly("2027-05-12", 1, 40000)},
	}
	got := New(l, time.Date(2027, 5, 4, 12, 0, 0, 0, time.UTC)).Ahead("2027-05-17")
	want := []struct {
		first, last model.Date
		budget      model.Cents
	}{
		{"2027-05-07", "2027-05-11", 36500},
		{"2027-05-12", "2027-05-16", 40000},
		{"2027-05-17", "2027-05-23", 40000},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if p := got[i]; p.First != w.first || p.Last != w.last || p.Budget == nil || *p.Budget != w.budget {
			t.Errorf("%d: %s to %s budget %v, want %+v", i, p.First, p.Last, p.Budget, w)
		}
	}
}
