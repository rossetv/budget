package view

import (
	"cmp"
	"reflect"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

// firstSaving lets weeks pass, and gives the first saving stored for a period that holds a day or a later one.
func (h *home) firstSaving(from model.Date) *model.GoalsTake {
	h.t.Helper()
	h.now = h.now.AddDate(0, 0, 60)
	_, err := h.store.ChangeGoals(h.t.Context(), nil)
	h.must(err)
	l, g, err := h.store.ReadGoals(h.t.Context())
	h.must(err)
	r := rules.NewWithGoals(l, h.here(), nil, g)
	for _, m := range g.Moves {
		if m.Kind == model.MoveSaved && m.Last >= from {
			p := r.Frame(r.Ago(m.First))
			return &model.GoalsTake{First: p.First, Last: p.Last, Budget: *p.Budget + p.Saving, Saving: m.Amount}
		}
	}
	return nil
}

func TestABudgetPreviewSaysWhatGoalsSaveOnceTheStoreHasTheChange(t *testing.T) {
	t.Parallel()
	// 1 June 2026 is a Monday, so that a day, a week and a month all begin on it.
	const first, later = "2026-06-01T12:00:00Z", "2026-06-03T12:00:00Z"
	matched := []model.BudgetItem{{Budget: model.Budget{Matched: true, Rhythm: model.DefaultRhythm}}}
	weekly := func(from model.Date, day int, amount model.Cents) model.BudgetItem {
		return model.BudgetItem{First: from, Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: day}}}
	}
	twoBudgets := []model.BudgetItem{weekly("", 1, 15000), weekly("2026-06-17", 3, 5000)}
	to := func(amount model.Cents, every model.Length, day int) model.BudgetEdit {
		return model.BudgetEdit{Op: model.BudgetOpChange, Input: model.BudgetInput{Amount: amount, Rhythm: model.Rhythm{Every: every, Day: day}}}
	}
	remove := model.BudgetEdit{Op: model.BudgetOpRemove, Was: "2026-06-17"}
	for name, c := range map[string]struct {
		at   string
		list []model.BudgetItem
		edit model.BudgetEdit
		want model.Date
	}{
		"to days, on the first":     {first, matched, to(800, model.Daily, 0), "2026-06-01"},
		"to days, later":            {later, matched, to(800, model.Daily, 0), "2026-06-03"},
		"to weeks, on the first":    {first, matched, to(20000, model.Weekly, 1), "2026-06-01"},
		"to weeks, later":           {later, matched, to(20000, model.Weekly, 1), "2026-06-08"},
		"to months, on the first":   {first, matched, to(80000, model.Monthly, 1), "2026-06-01"},
		"to months, later":          {later, matched, to(80000, model.Monthly, 1), "2026-07-01"},
		"a budget to come, removed": {later, twoBudgets, remove, "2026-06-15"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHome(t, c.at)
			conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main account", "IE29AIBK93115212345678"), account("savings", "Savings", "IE29AIBK93115212345679"))
			h.count("main")
			in, out := topUps("2026-05-04", "2026-05-11", "2026-05-18", "2026-05-25")
			h.read(conn, counted("main", 100000, in...), leftOut("savings", out...))
			h.setUp()
			h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
				return model.BudgetPlan{Budgets: c.list}, nil
			}))
			h.store.SetClock(func() time.Time { return h.now })
			h.store.SettleGoalsWith(func(_ time.Time, l model.Ledger, g model.GoalLedger) model.GoalWrites {
				return rules.NewWithGoals(l, h.now, nil, g).Due()
			})
			h.goal(5000, 2000, "2026-06-01", 0)

			said, err := h.PreviewBudgets(t.Context(), c.edit)
			h.must(err)
			h.must(h.store.ChangeBudgets(t.Context(), func(l model.Ledger) (model.BudgetPlan, error) {
				return rules.New(l, h.here()).Plan(c.edit)
			}))

			saved := h.firstSaving(cmp.Or(c.edit.Input.First, c.edit.Was))
			if saved == nil || saved.First != c.want {
				t.Fatalf("goals save first from %+v, want %s", saved, c.want)
			}
			if !reflect.DeepEqual(said.Goals, saved) {
				t.Errorf("the preview says %+v, and the store saved %+v", said.Goals, saved)
			}
		})
	}
}
