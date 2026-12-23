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

func TestAheadCountsAPeriodWithoutABudgetAtTheSameAmountADay(t *testing.T) {
	t.Parallel()
	byHand := func(amount model.Cents, every model.Length, day int) model.BudgetItem {
		return model.BudgetItem{Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: every, Day: day}}}
	}
	// A matched budget with no transfer to follow has no amount.
	matched := func(first model.Date, every model.Length, day int) model.BudgetItem {
		return model.BudgetItem{First: first, Budget: model.Budget{Matched: true, Rhythm: model.Rhythm{Every: every, Day: day}}}
	}
	later := func(first model.Date, amount model.Cents, every model.Length, day int) model.BudgetItem {
		item := byHand(amount, every, day)
		item.First = first
		return item
	}
	for _, c := range []struct {
		name  string
		items []model.BudgetItem
		until model.Date
		want  map[model.Date]model.Cents // by the first day of the period
	}{
		{"weekly to monthly", []model.BudgetItem{byHand(36500, model.Weekly, 1), matched("2027-05-10", model.Monthly, 1)}, "2027-06-01",
			map[model.Date]model.Cents{"2027-05-10": 114714, "2027-06-01": 156429}},
		{"monthly to weekly", []model.BudgetItem{byHand(310000, model.Monthly, 1), matched("2027-05-17", model.Weekly, 1)}, "2027-05-17",
			map[model.Date]model.Cents{"2027-05-17": 70000}},
		{"the same rhythm", []model.BudgetItem{byHand(36500, model.Weekly, 1), matched("2027-05-10", model.Weekly, 1)}, "2027-05-10",
			map[model.Date]model.Cents{"2027-05-10": 36500}},
		{"a month that begins part way", []model.BudgetItem{byHand(310000, model.Monthly, 1), later("2027-05-17", 620000, model.Monthly, 1)}, "2027-05-17",
			map[model.Date]model.Cents{"2027-05-17": 300000}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			l := model.Ledger{Accounts: []model.Account{{Hash: "main", Currency: "EUR", Counts: true}}, Budgets: c.items}
			got := map[model.Date]*model.Cents{}
			for _, p := range New(l, time.Date(2027, 5, 4, 12, 0, 0, 0, time.UTC)).Ahead(c.until) {
				got[p.First] = p.Budget
			}
			for first, want := range c.want {
				if b := got[first]; b == nil || *b != want {
					t.Errorf("the period from %s has %v, want %d", first, b, want)
				}
			}
		})
	}
}
