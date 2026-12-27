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
			if regular := h.regular(h.alex); *regular.Left != c.left || *regular.Free != c.left+c.extra {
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

// 25 of each week's 200 has been saved since 19 April, so each day has 25 to spend. Last week 180 was spent, and the
// week before it 100.
func TestTrendsJudgesEveryPeriodByWhatGoalsLeftOfItsBudget(t *testing.T) {
	t.Parallel()
	h := savingHome(t, bought("2027-04-13", "1111", 100), bought("2027-04-20", "1111", 10000), bought("2027-04-27", "1111", 18000), bought("2027-05-03", "1111", 6000))
	h.goal(90000, 2500, "2027-04-19", 0)

	week, month := h.overview(h.alex, model.InsightsWeek), h.overview(h.alex, model.InsightsMonth)
	if !is(week.Hero.Budget, exact(17500)) || !is(week.Hero.LeftOver, exact(11500)) {
		t.Errorf("this week %v, left %v", week.Hero.Budget, week.Hero.LeftOver)
	}
	if monday := week.Buckets[0]; !is(monday.Budget, rounded(2500)) || !is(monday.Over, rounded(3500)) || !is(week.Line, rounded(2500)) {
		t.Errorf("Monday %+v, the line %v", monday, week.Line)
	}
	day, err := h.InsightsDay(t.Context(), h.alex, "2027-05-03")
	h.must(err)
	if day.Budget == nil || *day.Budget != 2500 || *day.Left != -3500 {
		t.Errorf("the day sheet has %v, left %v", day.Budget, day.Left)
	}
	if r := week.Recap; r == nil || !is(r.Budget, exact(17500)) || !is(r.LeftOver, exact(-500)) {
		t.Errorf("last week %+v", r)
	}
	if week.Streak == nil || week.Streak.Weeks != 0 {
		t.Errorf("a week over what goals left of its budget ends the run: %+v", week.Streak)
	}
	if !is(month.Buckets[0].Budget, rounded(5000)) || !is(month.Buckets[1].Budget, exact(17500)) || !is(month.Line, exact(17500)) {
		t.Errorf("the month's weeks %+v, the line %v", month.Buckets[:2], month.Line)
	}
	trends, err := h.Trends(t.Context(), h.alex, model.TrendWeek, 0)
	h.must(err)
	if n := len(trends.Bars); *trends.Bars[n-2].Line != 17500 || !trends.Bars[n-2].Over || *trends.Bars[n-1].Line != 17500 {
		t.Errorf("the last two bars %+v", trends.Bars[n-2:])
	}
}

// 25 a week is saved from next week on, so this week keeps its 200.
func TestTrendsCountsTheWeeksToComeAtWhatGoalsWillLeave(t *testing.T) {
	t.Parallel()
	h := savingHome(t, bought("2027-04-13", "1111", 100))
	h.goal(90000, 2500, "2027-05-10", 0)
	month := h.overview(h.alex, model.InsightsMonth)
	wantBuckets(t, month.Buckets[1:], []model.InsightsBucket{
		bucketOf("2027-05-03", "2027-05-09", exact(20000)),
		bucketOf("2027-05-10", "2027-05-16", exact(17500)),
		bucketOf("2027-05-17", "2027-05-23", exact(17500)),
		bucketOf("2027-05-24", "2027-05-30", exact(17500)),
		bucketOf("2027-05-31", "2027-05-31", rounded(2500)),
	})
	if next := h.period(h.alex, 0).Period.Now.NextBudget; next == nil || *next != month.Buckets[2].Budget.Amount {
		t.Errorf("the main page has %v for next week", next)
	}
	trends, err := h.Trends(t.Context(), h.alex, model.TrendMonth, 0)
	h.must(err)
	// 2/7 of 200, 200, three weeks of 175 and 1/7 of 175.
	if line := trends.Bars[len(trends.Bars)-1].Line; line == nil || *line != 80714 || !is(month.Hero.Budget, rounded(80714)) {
		t.Errorf("May has %v over time and %v on the card", line, month.Hero.Budget)
	}
}

func TestTheShownPartsOfTheBalanceAddUpToItInAnotherCurrency(t *testing.T) {
	t.Parallel()
	h := savingHome(t, bought("2027-05-03", "1111", 6000))
	h.goal(90000, 2503, "2027-05-03", 40007)
	h.currency(h.alex, "KZT")
	// Rates enough for the parts, rounded one by one, to miss the balance.
	for _, rate := range []float64{500.49, 500.91, 501.61, 520} {
		h.with(fakeRates{"2027-05-04": rate})
		page := h.period(h.alex, 0).Period
		now := page.Now
		if now.BudgetLeft+now.Extra+now.Saved+now.Pending != now.Balance {
			t.Errorf("at %v: %d+%d+%d+%d is not %d", rate, now.BudgetLeft, now.Extra, now.Saved, now.Pending, now.Balance)
		}
		if got, want := free(h.regular(h.alex)), now.BudgetLeft+now.Extra; got != want {
			t.Errorf("at %v: free %d, the page says %d", rate, got, want)
		}
	}
}

func TestNoExtraIsShownWhereThereIsNoneInAnotherCurrency(t *testing.T) {
	t.Parallel()
	// The balance is less than what is left of the budget once goals are taken off, so all of it is that.
	h := savingHome(t)
	h.read(h.connection(), counted("main", 10007))
	h.goal(90000, 0, "2027-05-03", 3003)
	h.currency(h.alex, "KZT")
	for _, rate := range []float64{500.35, 501.05, 539.27, 539.97} {
		h.with(fakeRates{"2027-05-04": rate})
		now := h.period(h.alex, 0).Period.Now
		if now.Extra != 0 || now.BudgetLeft+now.Saved != now.Balance {
			t.Errorf("at %v: %+v", rate, now)
		}
	}
}

// A bank that gives only its booked balance has not yet taken off what is pending.
func TestWhatIsPendingAtABookedBalanceIsNotFreeToSpend(t *testing.T) {
	t.Parallel()
	pending := func(e model.Entry) model.Entry { e.Status = model.StatusPending; return e }
	moneyIn := pending(bought("2027-05-04", "1111", 700))
	moneyIn.Credit, moneyIn.Card, moneyIn.Kind = true, model.Card{}, model.EntryTransfer
	for _, c := range []struct {
		name    string
		booked  bool
		pending model.Cents
	}{
		{"booked", true, 1840},
		{"available", false, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := savingHome(t)
			read := counted("main", 100000, pending(bought("2027-05-03", "1111", 1840)), moneyIn)
			read.Balance.Booked = c.booked
			h.read(h.connection(), read)
			now := h.period(h.alex, 0).Period.Now
			if now.Pending != c.pending || now.BudgetLeft != 20000-1840 || now.Extra != 100000-c.pending-now.BudgetLeft {
				t.Errorf("%+v", now)
			}
			if got := free(h.regular(h.alex)); got != 100000-c.pending {
				t.Errorf("free %d", got)
			}
			if got := h.goals(h.alex).Extra; got != now.Extra {
				t.Errorf("Goals shows Extra %d, Home %d", got, now.Extra)
			}
		})
	}
}

func TestNoExtraIsMadeOfRoundingWithSomethingPendingInAnotherCurrency(t *testing.T) {
	t.Parallel()
	// The week's budget is spent, and the balance is what goals hold and what is pending.
	h := savingHome(t)
	held := bought("2027-05-03", "1111", 20013)
	held.Status = model.StatusPending
	read := counted("main", 23016, held)
	read.Balance.Booked = true
	h.read(h.connection(), read)
	h.goal(90000, 0, "2027-05-03", 3003)
	h.currency(h.alex, "KZT")
	for _, rate := range []float64{500.98, 501.61, 502.24, 502.87} {
		h.with(fakeRates{"2027-05-04": rate})
		now := h.period(h.alex, 0).Period.Now
		if now.Extra != 0 || now.BudgetLeft != 0 || now.Saved+now.Pending != now.Balance {
			t.Errorf("at %v: %+v", rate, now)
		}
	}
}
