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

// budgeted is a household on a day with these budgets, whose goals save as the days pass.
func budgeted(t *testing.T, at model.Date, list ...model.BudgetItem) *home {
	t.Helper()
	h, _ := oneAccount(t, string(at)+"T12:00:00Z", 100000)
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) { return model.BudgetPlan{Budgets: list}, nil }))
	h.store.SetClock(func() time.Time { return h.now })
	h.store.SettleGoalsWith(func(at time.Time, l model.Ledger, g model.GoalLedger) model.GoalWrites {
		return rules.NewWithGoals(l, at, nil, g).Due()
	})
	return h
}

func (h *home) onDay(d model.Date) {
	h.t.Helper()
	h.now = moment(h.t, string(d)+"T12:00:00Z")
	_, err := h.store.ChangeGoals(h.t.Context(), nil)
	h.must(err)
}

func (h *home) edit(e model.BudgetEdit) *model.GoalsTake {
	h.t.Helper()
	said, err := h.PreviewBudgets(h.t.Context(), e)
	h.must(err)
	h.must(h.store.ChangeBudgets(h.t.Context(), func(l model.Ledger) (model.BudgetPlan, error) { return rules.New(l, h.here()).Plan(e) }))
	return said.Goals
}

func budgetOf(first model.Date, amount model.Cents, every model.Length, day int) model.BudgetItem {
	return model.BudgetItem{First: first, Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: every, Day: day}}}
}

func TestAfterABudgetChangeThePageAndThePreviewSayWhereSavingReallyStarts(t *testing.T) {
	t.Parallel()
	weekly := budgetOf("", 15000, model.Weekly, 1)
	for name, c := range map[string]struct {
		list        []model.BudgetItem
		added       model.Date
		saving      model.Cents
		changed     model.Date
		edit        model.BudgetEdit
		first       model.Date // the page's, for a new saving
		take        model.GoalsTake
		each        model.Cents
		finish      model.Date
		periodsLeft int
	}{
		"an amount that holds from a later day": {
			[]model.BudgetItem{budgetOf("", 80000, model.Monthly, 1)}, "2026-05-13", 8000, "2026-05-13",
			model.BudgetEdit{Op: model.BudgetOpChange, Input: model.BudgetInput{Amount: 20000, Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}},
			"2026-05-18", model.GoalsTake{First: "2026-06-01", Last: "2026-06-07", Budget: 20000, Saving: 1840}, 1840, "2027-05-03", 49,
		},
		"weeks without a budget first": {
			[]model.BudgetItem{weekly, budgetOf("2026-06-01", 20000, model.Weekly, 1)}, "2026-05-13", 2000, "2026-05-20",
			model.BudgetEdit{Op: model.BudgetOpRemove}, "2026-06-01",
			model.GoalsTake{First: "2026-06-01", Last: "2026-06-07", Budget: 20000, Saving: 2000}, 2000, "2027-03-29", 44,
		},
		"another budget the day after the last settled one": {
			[]model.BudgetItem{budgetOf("", 15000, model.Weekly, 4), budgetOf("2026-06-03", 3000, model.Daily, 0)}, "2026-05-27", 2100, "2026-05-28",
			model.BudgetEdit{Op: model.BudgetOpAdd, Input: model.BudgetInput{First: "2026-06-01", Amount: 10000, Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}},
			"2026-06-03", model.GoalsTake{First: "2026-06-03", Last: "2026-06-03", Budget: 3000, Saving: 300}, 300, "2027-03-22", 293,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := budgeted(t, c.added, c.list...)
			g := thing("Canoe", 90000)
			g.Saving = c.saving
			id := h.add(h.alex, g).ID
			h.onDay(c.changed)
			if said := h.edit(c.edit); said == nil || *said != c.take {
				t.Errorf("the preview says %+v, want %+v", said, c.take)
			}
			page := h.goals(h.alex)
			if page.First != c.first {
				t.Errorf("saving can start %s, want %s", page.First, c.first)
			}
			if row := page.Goals[0]; row.Finish != c.finish || row.Periods != c.periodsLeft || page.Every == model.Monthly || row.Saving != c.each {
				t.Errorf("%d a %s in %d to %s, want %d in %d to %s", row.Saving, page.Every, row.Periods, row.Finish, c.each, c.periodsLeft, c.finish)
			}
			h.onDay(c.take.First)
			if moves := h.history(id); moves[0].Day != c.take.First || moves[0].Amount != c.take.Saving {
				t.Errorf("saved %+v, want %+v", moves[0], c.take)
			}
			h.onDay(c.finish.AddDays(-1))
			if row := h.goals(h.alex).Goals[0]; row.State == model.GoalDone {
				t.Errorf("done before %s", c.finish)
			}
			h.onDay(c.finish)
			if row := h.goals(h.alex).Goals[0]; row.State != model.GoalDone {
				t.Errorf("on %s only %d is saved", c.finish, row.Saved)
			}
		})
	}
}

func (h *home) history(id int64) []model.GoalEntry {
	h.t.Helper()
	all, err := h.GoalMoves(h.t.Context(), h.alex, id)
	h.must(err)
	return all.History
}

func TestGoalsASavingIsLoweredWhileNoBudgetCoversTheNextDays(t *testing.T) {
	t.Parallel()
	for name, first := range map[string]model.Date{"until a day soon": "2026-06-01", "for years": "2046-06-04"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := budgeted(t, "2026-05-13", budgetOf("", 15000, model.Weekly, 1), budgetOf(first, 20000, model.Weekly, 1))
			g := thing("Canoe", 90000)
			g.Saving = 2000
			id := h.add(h.alex, g).ID
			h.onDay("2026-05-20")
			h.edit(model.BudgetEdit{Op: model.BudgetOpRemove})
			less := model.Cents(1000)
			if row := h.saving(h.alex, id, model.GoalSavingInput{Amount: &less}); row.Saving != less {
				t.Errorf("lowered to %d", row.Saving)
			}
			if first == "2026-06-01" {
				h.onDay(first)
				if moves := h.history(id); moves[0].Day != first || moves[0].Amount != less {
					t.Errorf("then saved %+v", moves[0])
				}
			}
		})
	}
}

func TestGoalsASaveSaysTheDayThatSavingReallyStarts(t *testing.T) {
	t.Parallel()
	h := budgeted(t, "2026-05-13", budgetOf("", 15000, model.Weekly, 1), budgetOf("2026-06-01", 20000, model.Weekly, 1))
	h.onDay("2026-05-20")
	h.edit(model.BudgetEdit{Op: model.BudgetOpRemove})
	starts := h.goals(h.alex).First
	g := thing("Canoe", 90000)
	g.Saving, g.Token = 2000, "a token long enough"
	added, err := h.AddGoal(t.Context(), h.alex, g)
	h.must(err)
	settled, err := h.SettleGoalToken(t.Context(), h.alex, g.Token)
	h.must(err)
	for how, stored := range map[string]*model.GoalStored{"the save": added.Stored, "asked again": settled.Stored} {
		if starts != "2026-06-01" || stored.From != starts {
			t.Errorf("%s says from %s, and the page %s", how, stored.From, starts)
		}
	}
}
