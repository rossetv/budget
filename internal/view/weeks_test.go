package view

import (
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func rhythmFrom(first model.Date, amount model.Cents, every model.Length, day int) model.BudgetItem {
	return model.BudgetItem{First: first, Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: every, Day: day}}}
}

// wantBuckets checks which buckets there are, and the budget of each.
func wantBuckets(t *testing.T, got []model.InsightsBucket, want []model.InsightsBucket) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d buckets, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.InsightsSpan != w.InsightsSpan || (w.Budget == nil) != (g.Budget == nil) || w.Budget != nil && *g.Budget != *w.Budget {
			t.Errorf("bucket %d is %+v budget %v, want %+v %v", i, g.InsightsSpan, g.Budget, w.InsightsSpan, w.Budget)
		}
	}
}

func bucketOf(first, last model.Date, budget model.InsightsAmount) model.InsightsBucket {
	return model.InsightsBucket{InsightsSpan: model.InsightsSpan{First: first, Last: last}, Budget: &budget}
}

func TestInsightsWeekHasTheFiguresOfTheWeekPage(t *testing.T) {
	t.Parallel()
	// Today is Tuesday 4 May, in a week that began on Friday 30 April.
	for _, tc := range []struct {
		name         string
		balance      model.Cents
		spent        []model.Entry
		currency     string
		left, overBy model.Cents
		overspent    bool
	}{
		{name: "under", balance: 100000, spent: []model.Entry{bought("2027-04-30", "1111", 20657)}, left: 15843},
		{name: "overspent", balance: 100000, spent: []model.Entry{bought("2027-05-01", "1111", 40000)}, overBy: 3500, overspent: true},
		{name: "a balance below what was unspent", balance: 1200, spent: []model.Entry{bought("2027-05-01", "1111", 500)}, left: 1200},
		{name: "a purchase dated later in the week", balance: 100000,
			spent: []model.Entry{bought("2027-05-01", "1111", 500), bought("2027-05-06", "1111", 900)}, left: 35100},
		{name: "translated", balance: 100000, spent: []model.Entry{bought("2027-05-01", "1111", 101), bought("2027-05-03", "1111", 303)}, currency: "KZT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, _ := oneAccount(t, tuesday, tc.balance, tc.spent...)
			h.budgets(rhythmFrom("", 36500, model.Weekly, 5))
			if tc.currency != "" {
				h.currency(h.sam, tc.currency)
				h.with(fakeRates{"2027-05-04": 1.5}) // today's alone
			}
			who := h.sam
			got, page := h.overview(who, model.InsightsWeek), h.period(who, 0)
			sum := page.Period
			if got.Period != (model.InsightsSpan{First: "2027-04-30", Last: "2027-05-06"}) || len(got.Buckets) != 7 {
				t.Fatalf("period %+v, %d buckets", got.Period, len(got.Buckets))
			}
			want := func(a model.Cents) model.InsightsAmount {
				return model.InsightsAmount{Amount: a, Exact: tc.currency == ""}
			}
			hero := got.Hero
			if hero.Spent != want(sum.Spent) || got.Total != sum.Spent || !is(hero.Budget, want(*sum.Budget)) || !is(hero.LeftOver, want(sum.Now.BudgetLeft)) {
				t.Errorf("hero %+v %v %v, total %d; the week page has %d of %d, %d left", hero.Spent, hero.Budget, hero.LeftOver, got.Total, sum.Spent, *sum.Budget, sum.Now.BudgetLeft)
			}
			if tc.currency == "" && sum.Now.BudgetLeft != tc.left {
				t.Errorf("the week page has %d left, want %d", sum.Now.BudgetLeft, tc.left)
			}
			if got.Currency != page.Currency {
				t.Errorf("in %s, the week page in %s", got.Currency.Code, page.Currency.Code)
			}
			if tc.overspent != (hero.Over != nil) || tc.overspent && *hero.Over != exact(tc.overBy) {
				t.Errorf("over %+v", hero.Over)
			}
		})
	}
}

func TestInsightsWeekOfAWeeklyBudgetWithNoAmountIsTheWeekPages(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-01", "1111", 700))
	h.budgets(model.BudgetItem{Budget: model.Budget{Matched: true, Rhythm: model.Rhythm{Every: model.Weekly, Day: 5}}})
	got := h.overview(h.alex, model.InsightsWeek)
	if got.Period.First != "2027-04-30" || got.Hero.Spent != exact(700) || got.Hero.Budget != nil || got.Hero.LeftOver != nil || got.Line != nil || got.Streak != nil {
		t.Errorf("period %+v, hero %+v, line %v, streak %v", got.Period, got.Hero, got.Line, got.Streak)
	}
}

func TestInsightsMonthIsBudgetWeeksClippedAtBothEndsAtTheirPlannedBudgets(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-04-30", "1111", 900))
	h.budgets(rhythmFrom("", 36500, model.Weekly, 5), rhythmFrom("2027-05-14", 70000, model.Weekly, 5))
	got := h.overview(h.alex, model.InsightsMonth)
	wantBuckets(t, got.Buckets, []model.InsightsBucket{
		bucketOf("2027-05-01", "2027-05-06", rounded(31286)),
		bucketOf("2027-05-07", "2027-05-13", exact(36500)),
		bucketOf("2027-05-14", "2027-05-20", exact(70000)),
		bucketOf("2027-05-21", "2027-05-27", exact(70000)),
		bucketOf("2027-05-28", "2027-05-31", rounded(40000)), // whole cents, but a share
	})
	if !is(got.Line, exact(36500)) || !is(got.Hero.Budget, rounded(247786)) {
		t.Errorf("line %v, budget %v", got.Line, got.Hero.Budget)
	}
}

func TestInsightsDaysFromBeforeAChangeToAWeeklyBudgetGoByMondayWeeks(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-04-05", "1111", 100))
	h.budgets(rhythmFrom("", 3100, model.Monthly, 1), rhythmFrom("2027-05-04", 36500, model.Weekly, 2))
	got := h.overview(h.alex, model.InsightsMonth)
	wantBuckets(t, got.Buckets[:3], []model.InsightsBucket{
		bucketOf("2027-05-01", "2027-05-02", rounded(200)),
		bucketOf("2027-05-03", "2027-05-03", rounded(100)),
		bucketOf("2027-05-04", "2027-05-10", exact(36500)),
	})
}

func TestInsightsStreakCountsBudgetWeeksAndACutOneAgainstItsWholeBudget(t *testing.T) {
	t.Parallel()
	// Two days of the week of 19 April spend nearly a whole budget.
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-04-12", "1111", 100), bought("2027-04-19", "1111", 2900),
		bought("2027-04-21", "1111", 100), bought("2027-04-26", "1111", 100))
	h.budgets(weeklyFrom("", 3000), weeklyFrom("2027-04-21", 3000))
	got := h.overview(h.alex, model.InsightsWeek)
	if got.Streak == nil || got.Streak.Weeks != 4 {
		t.Errorf("streak %+v, want 4 budget weeks", got.Streak)
	}
	if r := got.Recap; r == nil || r.First != "2027-04-26" || !is(r.Budget, exact(3000)) {
		t.Errorf("recap %+v", r)
	}
}

func TestInsightsStreakEndsWhereTheBudgetDidNotRunByTheWeek(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-03-01", "1111", 100), bought("2027-04-20", "1111", 100))
	h.budgets(rhythmFrom("", 30000, model.Monthly, 1), weeklyFrom("2027-04-19", 3000))
	got := h.overview(h.alex, model.InsightsWeek)
	if got.Streak == nil || got.Streak.Weeks != 2 {
		t.Errorf("streak %+v, want the two budget weeks", got.Streak)
	}
}

func TestInsightsMonthKeepsTheWholeBudgetOfACutWeekOnceAnotherRhythmRuns(t *testing.T) {
	t.Parallel()
	// 700 a week, then 3,100 a month from Friday 14 May: 10 to 13 May keep the whole 700 on both days.
	for _, now := range []string{"2027-05-13T11:30:00Z", "2027-05-14T11:30:00Z"} {
		h, _ := oneAccount(t, now, 100000, bought("2027-04-26", "1111", 100))
		h.budgets(weeklyFrom("", 70000), monthlyFrom("2027-05-14", 310000))
		if got := h.overview(h.alex, model.InsightsMonth).Hero.Budget; got == nil || got.Amount != 340000 {
			t.Errorf("%s: May's budget is %v", now, got)
		}
	}
}

func TestInsightsMonthMarksAShareOfAComingBudgetAsInexact(t *testing.T) {
	t.Parallel()
	// February 2027 begins on a Monday: two weeks of 70, then 14 of its 28 days at the budget from the 15th.
	for _, tc := range []struct {
		name string
		now  string
		then model.BudgetItem
		want model.InsightsAmount
	}{
		{"a month to come", "2027-02-10T11:30:00Z", monthlyFrom("2027-02-15", 100000), rounded(64000)},
		{"the same month once current", "2027-02-16T11:30:00Z", monthlyFrom("2027-02-15", 100000), rounded(64000)},
		{"an amount carried into another rhythm", "2027-02-10T11:30:00Z",
			model.BudgetItem{First: "2027-02-15", Budget: model.Budget{Matched: true, Rhythm: model.Rhythm{Every: model.Monthly, Day: 1}}}, rounded(28000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, _ := oneAccount(t, tc.now, 100000, bought("2027-02-01", "1111", 100))
			h.budgets(weeklyFrom("", 7000), tc.then)
			if got := h.overview(h.alex, model.InsightsMonth).Hero.Budget; !is(got, tc.want) {
				t.Errorf("budget %v, want %v", got, tc.want)
			}
		})
	}
}

func TestInsightsRecapIsOfAFinishedWeekOfTheHistory(t *testing.T) {
	t.Parallel()
	weekly := rhythmFrom("", 36500, model.Weekly, 5)
	monthly := rhythmFrom("", 150000, model.Monthly, 1)
	for _, tc := range []struct {
		name    string
		first   model.Date // the oldest entry
		budgets []model.BudgetItem
		want    *model.InsightsSpan
	}{
		{"no budget week has finished since a switch to weekly", "2027-03-01",
			[]model.BudgetItem{monthly, rhythmFrom("2027-05-04", 36500, model.Weekly, 2)}, nil},
		{"the history starts in this budget week", "2027-05-01", []model.BudgetItem{weekly}, nil},
		{"the last budget week has an entry", "2027-04-29", []model.BudgetItem{weekly},
			&model.InsightsSpan{First: "2027-04-23", Last: "2027-04-29"}},
		{"the whole week lies before the history", "2027-05-04", []model.BudgetItem{rhythmFrom("", 1000, model.Daily, 0)}, nil},
		{"the history starts inside the week", "2027-05-04", []model.BudgetItem{monthly},
			&model.InsightsSpan{First: "2027-04-26", Last: "2027-05-02"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, _ := oneAccount(t, tuesday, 100000, bought(tc.first, "1111", 100))
			h.budgets(tc.budgets...)
			got := h.overview(h.alex, model.InsightsWeek).Recap
			if (got == nil) != (tc.want == nil) || got != nil && got.InsightsSpan != *tc.want {
				t.Errorf("recap %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestInsightsRecapOfALimitedPersonDoesNotDependOnWhatLiesBeforeTheirReach(t *testing.T) {
	t.Parallel()
	for name, older := range map[string][]model.Entry{"nothing older": nil, "a purchase in January": {bought("2027-01-04", "1111", 100)}} {
		h, _ := oneAccount(t, tuesday, 100000, append(older, bought("2027-05-03", "1111", 100))...)
		h.budgets(weeklyFrom("", 40000))
		h.limit(h.sam, model.LookBackMonth)
		if got := h.overview(h.sam, model.InsightsWeek).Recap; got != nil {
			t.Errorf("%s: recap %+v", name, got)
		}
	}
}

func TestInsightsAPlannedPeriodsWeekStopsWhereAWeeklyBudgetStartsAgain(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-03", "1111", 100))
	h.budgets(rhythmFrom("", 36500, model.Weekly, 5), rhythmFrom("2027-05-10", 310000, model.Monthly, 1),
		rhythmFrom("2027-05-19", 36500, model.Weekly, 3), rhythmFrom("2027-05-27", 310000, model.Monthly, 1))
	var got []model.InsightsSpan
	for _, b := range h.overview(h.alex, model.InsightsMonth).Buckets {
		got = append(got, b.InsightsSpan)
	}
	want := []model.InsightsSpan{
		{First: "2027-05-01", Last: "2027-05-06"}, {First: "2027-05-07", Last: "2027-05-09"}, {First: "2027-05-10", Last: "2027-05-16"},
		{First: "2027-05-17", Last: "2027-05-18"}, {First: "2027-05-19", Last: "2027-05-25"}, {First: "2027-05-26", Last: "2027-05-26"},
		{First: "2027-05-27", Last: "2027-05-30"}, {First: "2027-05-31", Last: "2027-05-31"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("May's weeks are %+v", got)
	}
	// Nor does the week of a day after that last weekly period reach back into it.
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	if w := s.glance().week("2027-05-28"); w != (model.InsightsSpan{First: "2027-05-27", Last: "2027-05-30"}) {
		t.Errorf("the week of 28 May is %+v", w)
	}
}
