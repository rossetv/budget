package view

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// goal adds one of price in EUR, saving weekly from a day on when each is above 0, with putIn already in it.
func (h *home) goal(price, each model.Cents, from model.Date, putIn model.Cents) {
	h.t.Helper()
	w := model.GoalWrites{Add: &model.Goal{GoalDetails: model.GoalDetails{Name: "Canoe", Price: price}, Currency: "EUR", Added: h.now}}
	if each > 0 {
		w.Rates = []model.GoalRate{{From: from, Amount: each, Every: model.Weekly}}
	}
	if putIn > 0 {
		w.Moves = []model.GoalMove{{Day: from, Kind: model.MovePutIn, Amount: putIn}}
	}
	_, err := h.store.ChangeGoals(h.t.Context(), func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) { return w, nil })
	h.must(err)
}

// savingHome is read on Tuesday 4 May 2027 with a balance of 1000, a budget of 200 a week and 30 of it spent.
func savingHome(t *testing.T) *home {
	t.Helper()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 100000, bought("2027-05-03", "1111", 3000))
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Amount: 20000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}}}, nil
	}))
	return h
}

func TestMoneySavedInGoalsIsNotPartOfWhatCanBeSpent(t *testing.T) {
	t.Parallel()
	h := savingHome(t)
	h.goal(90000, 2500, "2027-05-03", 40000)
	page := h.period(h.alex, 0)
	// 25 is saved from this week's 200; with the 400 put in, 425 is saved.
	if *page.Period.Budget != 17500 || page.Period.Saving != 2500 {
		t.Errorf("budget %d, saving %d", *page.Period.Budget, page.Period.Saving)
	}
	if now := page.Period.Now; now.Saved != 42500 || now.BudgetLeft != 14500 || now.Extra != 43000 {
		t.Errorf("%+v", now)
	}
}
