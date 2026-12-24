package view

import (
	"cmp"
	"reflect"
	"slices"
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
		"an amount set the same day": {
			[]model.BudgetItem{budgetOf("", 80000, model.Monthly, 1)}, "2026-05-13", 8000, "2026-05-13",
			model.BudgetEdit{Op: model.BudgetOpChange, Input: model.BudgetInput{Amount: 20000, Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}},
			"2026-05-18", model.GoalsTake{First: "2026-05-18", Last: "2026-05-24", Budget: 20000, Saving: 1840}, 1840, "2027-04-19", 49,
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

func TestGoalsASaveAskedAboutAfterABudgetChangeSaysTheDayThatItFirstSaves(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		budget         model.BudgetItem
		saver          bool // another goal, which saves already
		added, changed model.Date
		edit           model.BudgetEdit
		first          model.Date
	}{
		"added and changed the day a week has saved": {
			budgetOf("", 40000, model.Weekly, 1), true, "2027-06-07", "2027-06-07", startingOn("2027-06-07", 30000, model.Weekly), "2027-06-14",
		},
		"changed in a week that has saved": {
			budgetOf("", 40000, model.Weekly, 1), true, "2027-06-07", "2027-06-09", startingOn("2027-06-09", 30000, model.Weekly), "2027-06-16",
		},
		"to weeks, of which one is running": {
			budgetOf("", 40000, model.Monthly, 1), false, "2027-05-10", "2027-05-20",
			model.BudgetEdit{Op: model.BudgetOpChange, Input: model.BudgetInput{Amount: 10000, Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}, "2027-05-24",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := budgeted(t, "2027-05-05", c.budget)
			if c.saver {
				other := thing("Kayak", 90000)
				other.Saving = 5000
				h.add(h.alex, other)
			}
			h.onDay(c.added)
			g := thing("Canoe", 90000)
			g.Saving, g.Token = 2000, "a token long enough"
			id := h.add(h.alex, g).ID
			h.onDay(c.changed)
			h.edit(c.edit)
			says := func(when string) {
				t.Helper()
				again, err := h.AddGoal(t.Context(), h.alex, g)
				h.must(err)
				asked, err := h.SettleGoalToken(t.Context(), h.alex, g.Token)
				h.must(err)
				if again.Stored.From != c.first || asked.Stored.From != c.first {
					t.Errorf("%s: sent again it says from %s and asked about %s, want %s", when, again.Stored.From, asked.Stored.From, c.first)
				}
			}
			says("after the change")
			if page := h.goals(h.alex).First; page != c.first {
				t.Errorf("the page says %s, want %s", page, c.first)
			}
			h.onDay(c.first.AddDays(-1))
			if early := h.taken(id); len(early) != 0 {
				t.Errorf("saved early: %+v", early)
			}
			h.onDay(c.first)
			if got := h.taken(id); len(got) != 1 || got[0].Day != c.first {
				t.Errorf("saved %+v, want first on %s", got, c.first)
			}
			says("once it has saved")
		})
	}
}

func startingOn(first model.Date, amount model.Cents, every model.Length) model.BudgetEdit {
	day := 1
	if every == model.Daily {
		day = 0
	}
	return model.BudgetEdit{Op: model.BudgetOpAdd, Input: model.BudgetInput{First: first, Amount: amount, Rhythm: model.Rhythm{Every: every, Day: day}}}
}

// taken lists what a goal has saved from budgets, oldest first.
func (h *home) taken(id int64) []model.GoalEntry {
	h.t.Helper()
	var out []model.GoalEntry
	for _, m := range slices.Backward(h.history(id)) {
		if m.Kind == model.MoveSaved {
			out = append(out, model.GoalEntry{Day: m.Day, Amount: m.Amount})
		}
	}
	return out
}

func TestASavingNotBegunStartsWithTheFirstPeriodAfterTheDayItWasSet(t *testing.T) {
	t.Parallel()
	const thursday = "2027-05-27"
	monthly := startingOn("2027-05-29", 100000, model.Monthly)
	remove := func(first model.Date) model.BudgetEdit {
		return model.BudgetEdit{Op: model.BudgetOpRemove, Was: first}
	}
	type change struct {
		on   model.Date
		edit model.BudgetEdit
	}
	for name, c := range map[string]struct {
		earlier bool // a goal bought long ago, so that the running week is settled with nothing taken
		changes []change
		first   model.Date
		saving  model.Cents
	}{
		"to months":                          {false, []change{{thursday, monthly}}, "2027-05-29", 100000},
		"to months, the week being settled":  {true, []change{{thursday, monthly}}, "2027-05-29", 100000},
		"to months, a day later":             {false, []change{{"2027-05-28", monthly}}, "2027-05-29", 100000},
		"to days":                            {false, []change{{thursday, startingOn("2027-05-29", 5000, model.Daily)}}, "2027-05-29", 4286},
		"to months and back":                 {false, []change{{thursday, monthly}, {"2027-05-28", remove("2027-05-29")}}, "2027-05-31", 30000},
		"to months, then from another day":   {false, []change{{thursday, startingOn("2027-06-02", 100000, model.Monthly)}, {"2027-05-28", monthly}}, "2027-05-29", 100000},
		"to months from today":               {false, []change{{thursday, startingOn(thursday, 100000, model.Monthly)}}, thursday, 100000},
		"from today, the week being settled": {true, []change{{"2027-05-28", startingOn("2027-05-28", 100000, model.Monthly)}}, "2027-05-28", 100000},
		// The month has begun already, so it is left alone.
		"to months from yesterday": {false, []change{{"2027-05-28", startingOn(thursday, 100000, model.Monthly)}}, "2027-06-27", 100000},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := budgeted(t, "2027-05-03", budgetOf("", 40000, model.Weekly, 1))
			if c.earlier {
				old := thing("Tent", 5000)
				old.Saving = 1000
				id := h.add(h.alex, old).ID
				h.onDay("2027-05-19")
				_, err := h.MarkGoalBought(t.Context(), h.alex, id, model.GoalBoughtInput{})
				h.must(err)
			}
			h.onDay(thursday)
			first, second := thing("Canoe", 300000), thing("Kayak", 90000)
			first.Saving, first.Target, second.Saving = 30000, "2027-05-31", 10000
			id := h.add(h.alex, first).ID
			h.add(h.alex, second)

			var said *model.GoalsTake
			for _, one := range c.changes {
				h.onDay(one.on)
				said = h.edit(one.edit)
			}

			if c.first > model.DateOf(h.now) {
				if page := h.goals(h.alex); page.First != c.first {
					t.Errorf("the page says from %s, want %s", page.First, c.first)
				}
			}
			h.onDay(c.first)
			if got := h.taken(id); len(got) != 1 || got[0].Day != c.first || got[0].Amount != c.saving {
				t.Errorf("saved %+v, want %d on %s", got, c.saving, c.first)
			}
			if said == nil || said.First != c.first {
				t.Errorf("the preview says %+v, want %s", said, c.first)
			}
		})
	}
}

func TestAPauseAResumeAndAnAmountNotBegunHoldFromTheFirstPeriodOfAChangedBudget(t *testing.T) {
	t.Parallel()
	yes, no, less := true, false, model.Cents(3000)
	for name, c := range map[string]struct {
		before, then model.GoalSavingInput
		want         []model.GoalEntry
	}{
		"a pause":  {then: model.GoalSavingInput{Paused: &yes}},
		"a resume": {model.GoalSavingInput{Paused: &yes}, model.GoalSavingInput{Paused: &no}, []model.GoalEntry{{Day: "2027-05-22", Amount: 43482}}},
		"less":     {then: model.GoalSavingInput{Amount: &less}, want: []model.GoalEntry{{Day: "2027-05-22", Amount: 13045}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := budgeted(t, "2027-05-19", budgetOf("", 40000, model.Weekly, 1))
			g := thing("Canoe", 300000)
			g.Saving = 10000
			id := h.add(h.alex, g).ID
			if c.before.Paused != nil {
				h.saving(h.alex, id, c.before)
			}
			h.onDay("2027-05-20")
			h.saving(h.alex, id, c.then)
			h.edit(startingOn("2027-05-22", 100000, model.Monthly))
			h.onDay("2027-05-23")
			if got := h.taken(id); !slices.Equal(got, c.want) {
				t.Errorf("saved %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestWhileATransferIsAwaitedAFinishCountsWhatItsPeriodLeavesOfTheOtherGoals(t *testing.T) {
	t.Parallel()
	rate := func(from model.Date, amount model.Cents) model.GoalRate {
		return model.GoalRate{From: from, Amount: amount, Every: model.Weekly}
	}
	for name, c := range map[string]struct {
		other, price model.Cents
		rates        []model.GoalRate // the other goal's
		finish       model.Date
	}{
		"the other saves more after it":   {900000, 49000, []model.GoalRate{rate("2027-05-03", 10000), rate("2027-05-04", 30000)}, "2027-05-31"},
		"the other has its price with it": {10000, 99500, []model.GoalRate{rate("2027-05-03", 10000)}, "2027-05-17"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHome(t, "2027-05-03T12:00:00Z")
			conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main account", "IE29AIBK93115212345678"), account("savings", "Savings", "IE29AIBK93115212345679"))
			h.count("main")
			days := []model.Date{"2027-04-05", "2027-04-12", "2027-04-19", "2027-04-26"}
			in, out := topUps(days...)
			h.read(conn, counted("main", 100000, in...), leftOut("savings", out...))
			h.setUp()
			h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
				return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Matched: true}}}}, nil
			}))
			h.store.SetClock(func() time.Time { return h.now })
			h.store.SettleGoalsWith(func(at time.Time, l model.Ledger, g model.GoalLedger) model.GoalWrites {
				return rules.NewWithGoals(l, at, nil, g).Due()
			})
			add := func(price model.Cents, rates ...model.GoalRate) int64 {
				id, err := h.store.ChangeGoals(t.Context(), func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) {
					return model.GoalWrites{Add: &model.Goal{GoalDetails: model.GoalDetails{Name: "Canoe", Price: price}, Currency: "EUR", Added: h.now}, Rates: rates}, nil
				})
				h.must(err)
				return id
			}
			add(c.other, c.rates...)
			id := add(c.price, rate("2027-05-03", 36500))

			if row := h.goals(h.alex).Goals[1]; row.Finish != c.finish {
				t.Errorf("finishes %s, want %s", row.Finish, c.finish)
			}
			if earliest, err := h.GoalEarliest(t.Context(), h.alex, id); err != nil || earliest > c.finish {
				t.Errorf("the earliest finish is %s, after %s: %v", earliest, c.finish, err)
			}
			for day := model.Date("2027-05-03"); day <= c.finish; day = day.AddDays(7) {
				h.now = moment(t, string(day)+"T13:00:00Z")
				days = append(days, day)
				in, out = topUps(days...)
				h.read(conn, counted("main", 100000, in...), leftOut("savings", out...))
				if row := h.goals(h.alex).Goals[1]; (row.Saved == row.Price) != (day == c.finish) {
					t.Errorf("on %s it holds %d of %d", day, row.Saved, row.Price)
				}
			}
		})
	}
}

func TestAnEndedPeriodKeepsWhatItSavedOnceItsBudgetIsRemoved(t *testing.T) {
	t.Parallel()
	h := budgeted(t, "2027-05-10", budgetOf("", 40000, model.Monthly, 1), budgetOf("2027-07-01", 50000, model.Monthly, 1))
	g := thing("Canoe", 300000)
	g.Saving = 30000
	h.add(h.alex, g)
	l, err := h.store.Ledger(t.Context())
	h.must(err)
	h.read(l.Connections[0].ID, counted("main", 100000, bought("2027-05-09", "1111", 700)))
	h.onDay("2027-07-03")
	if june := h.period(h.alex, 1).Period; june.Saving != 30000 || *june.Budget != 10000 {
		t.Fatalf("June saves %d and leaves %d", june.Saving, *june.Budget)
	}
	h.edit(model.BudgetEdit{Op: model.BudgetOpRemove})
	var saved model.Cents
	for ago := 1; ago <= h.period(h.alex, 0).Oldest; ago++ {
		p := h.period(h.alex, ago).Period
		if p.Budget != nil || p.LeftOver != nil {
			t.Errorf("%s has a budget of %v with %v left", p.First, p.Budget, p.LeftOver)
		}
		if p.First >= "2027-06-01" {
			saved += p.Saving
		}
	}
	if saved != 30000 {
		t.Errorf("June saved %d", saved)
	}
	if now := h.period(h.alex, 0).Period; now.Saving != 30000 || *now.Budget != 20000 {
		t.Errorf("July saves %d and leaves %d", now.Saving, *now.Budget)
	}
}

func TestAnAmountSetAgainAfterAChangeOfRhythmIsCutOnlyToTheBudget(t *testing.T) {
	t.Parallel()
	h := budgeted(t, "2027-05-27", budgetOf("", 40000, model.Weekly, 1))
	first, second := thing("Canoe", 300000), thing("Kayak", 90000)
	first.Saving, second.Saving = 30000, 10000
	id := h.add(h.alex, first).ID
	h.add(h.alex, second)
	h.edit(startingOn("2027-05-29", 100000, model.Monthly))
	row := h.goals(h.alex).Goals[0]
	if row.Saving != 130446 || row.Room != 100000 {
		t.Errorf("saving %d with room for %d", row.Saving, row.Room)
	}
	same := row.Saving
	if row = h.saving(h.alex, id, model.GoalSavingInput{Amount: &same}); row.Saving != 100000 {
		t.Errorf("set again it saves %d", row.Saving)
	}
	h.onDay("2027-05-29")
	if got := h.taken(id); len(got) != 1 || got[0].Amount != 100000 {
		t.Errorf("saved %+v", got)
	}
}

func TestGoalsASaveSaysNoPeriodThatTheOtherGoalsTookAllOf(t *testing.T) {
	t.Parallel()
	h := budgeted(t, "2027-05-05", budgetOf("", 40000, model.Weekly, 1))
	first := thing("Kayak", 60000)
	first.Saving = 30000
	h.add(h.alex, first)
	g := thing("Canoe", 90000)
	g.Saving, g.Token = 10000, "a token long enough"
	h.add(h.alex, g)
	h.edit(startingOn("2027-05-10", 30000, model.Weekly))
	h.onDay("2027-05-18")
	asked, err := h.SettleGoalToken(t.Context(), h.alex, g.Token)
	h.must(err)
	if got := asked.Stored.From; got != "2027-05-24" {
		t.Errorf("asked about, it says from %s", got)
	}
}
