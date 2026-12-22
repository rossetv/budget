package view

import (
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/alerts"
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

// savingHome is read on Tuesday 4 May 2027 with a balance of 1000 and a budget of 200 a week.
func savingHome(t *testing.T, entries ...model.Entry) *home {
	t.Helper()
	h, _ := oneAccount(t, "2027-05-04T20:00:00Z", 100000, entries...)
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Amount: 20000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}}}, nil
	}))
	return h
}

// 25 is saved from this week's 200 and 400 was put in before, so 425 of the 1000 is saved; 60 is spent.
func TestEveryFigureOfWhatCanBeSpentLeavesSavedMoneyOut(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                                 string
		saving                               bool
		budget, saved, left, extra, useExtra model.Cents
		evening, onCourse                    string
	}{
		{"with money saved", true, 17500, 42500, 11500, 46000, 3500, "115", "35"},
		{"with no goals", false, 20000, 0, 14000, 86000, 1000, "140", "10"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := savingHome(t, bought("2027-05-03", "1111", 6000))
			if c.saving {
				h.goal(90000, 2500, "2027-05-03", 40000)
			}
			page := h.period(h.alex, 0).Period
			now := page.Now
			if *page.Budget != c.budget || page.Saving != 20000-c.budget {
				t.Errorf("budget %d, saving %d", *page.Budget, page.Saving)
			}
			if now.Saved != c.saved || now.BudgetLeft != c.left || now.Extra != c.extra {
				t.Errorf("%+v", now)
			}
			if now.Pace == nil || now.Pace.Kind != model.PaceUseExtra || now.Pace.Amount != c.useExtra {
				t.Errorf("pace %+v", now.Pace)
			}
			if regular := h.regular(h.alex); *regular.Left != c.left || *regular.Free != c.left {
				t.Errorf("left %d, free %d", *regular.Left, *regular.Free)
			}
			trends, err := h.Trends(t.Context(), h.alex, model.TrendWeek, 0)
			h.must(err)
			if line := trends.Bars[len(trends.Bars)-1].Line; line == nil || *line != c.budget {
				t.Errorf("the trend line is %v", line)
			}
			dublin := h.alex
			dublin.TimeZone = "Europe/Dublin"
			told, _, err := alerts.Candidates(t.Context(), h.View, dublin, model.AlertEvening.Bit()|model.AlertOnCourse.Bit(),
				time.Date(2027, 5, 4, 20, 30, 0, 0, time.UTC))
			h.must(err)
			words := map[model.AlertKind]string{}
			for _, a := range told {
				words[a.Kind] = a.Title + " " + a.Body
			}
			if !strings.Contains(words[model.AlertEvening], c.evening) || !strings.Contains(words[model.AlertOnCourse], "€"+c.onCourse+" over") {
				t.Errorf("%v", words)
			}
		})
	}
}

func TestSavedMoneyIsTranslatedWithTheOtherFigures(t *testing.T) {
	t.Parallel()
	h := savingHome(t, bought("2027-05-03", "1111", 6000))
	h.goal(90000, 2500, "2027-05-03", 40000)
	// This one starts next week, which makes next week's budget differ from this one's.
	h.goal(90000, 1000, "2027-05-10", 0)
	h.with(dayRates{day: "2027-05-04"})
	h.currency(h.alex, "KZT")
	page := h.period(h.alex, 0).Period
	if page.Saving != 12500 || page.Now.Saved != 212500 || page.Now.NextBudget == nil || *page.Now.NextBudget != 82500 {
		t.Errorf("saving %d, %+v", page.Saving, page.Now)
	}
}

func TestGoalsWaitForALeftoverOrForAGoalExtraCouldPay(t *testing.T) {
	t.Parallel()
	// Last week has 170 left over, which only those who may look back to it are offered.
	lastWeek := bought("2027-04-27", "1111", 3000)
	for _, c := range []struct {
		name      string
		entries   []model.Entry
		price     model.Cents
		alex, sam bool
	}{
		{"a leftover", []model.Entry{lastWeek}, 500000, true, false},
		{"a goal Extra could pay for", nil, 5000, true, true},
		{"a goal out of reach and no leftover", nil, 500000, false, false},
		{"no goals", []model.Entry{lastWeek}, 0, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := savingHome(t, c.entries...)
			h.limit(h.sam, model.LookBackPeriod)
			if c.price > 0 {
				h.goal(c.price, 0, "2027-05-03", 0)
			}
			alex, sam := h.period(h.alex, 0).Period.Now, h.period(h.sam, 0).Period.Now
			if alex.GoalsWaiting != c.alex || sam.GoalsWaiting != c.sam {
				t.Errorf("Alex %v, Sam %v", alex.GoalsWaiting, sam.GoalsWaiting)
			}
		})
	}
}
