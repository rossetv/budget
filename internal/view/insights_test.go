package view

import (
	"errors"
	"math/big"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func (h *home) overview(p model.Person, rng model.InsightsRange) model.Insights {
	h.t.Helper()
	out, err := h.Insights(h.t.Context(), p, rng)
	h.must(err)
	return out
}

func (h *home) budgets(items ...model.BudgetItem) {
	h.t.Helper()
	h.must(h.store.ChangeBudgets(h.t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: items}, nil
	}))
}

func weeklyFrom(first model.Date, amount model.Cents) model.BudgetItem {
	return model.BudgetItem{First: first, Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}
}

func exact(a model.Cents) model.InsightsAmount { return model.InsightsAmount{Amount: a, Exact: true} }

func rounded(a model.Cents) model.InsightsAmount { return model.InsightsAmount{Amount: a} }

func is(got *model.InsightsAmount, want model.InsightsAmount) bool { return got != nil && *got == want }

func TestInsightsOverviewWeekCountsEachDayAtASeventhOfTheWeeklyBudget(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-03", "1111", 2000), bought("2027-05-04", "1111", 500))
	h.budgets(weeklyFrom("", 40000))
	got := h.overview(h.alex, model.InsightsWeek)
	if got.Period != (model.InsightsSpan{First: "2027-05-03", Last: "2027-05-09"}) || got.Unit != model.Daily || len(got.Buckets) != 7 {
		t.Fatalf("period %+v unit %s, %d buckets", got.Period, got.Unit, len(got.Buckets))
	}
	hero := got.Hero
	if hero.Spent != exact(2500) || !is(hero.Budget, exact(40000)) || !is(hero.LeftOver, exact(37500)) || hero.Hidden || !is(hero.Average, exact(1250)) {
		t.Errorf("hero %+v budget %v left %v average %v", hero.Spent, hero.Budget, hero.LeftOver, hero.Average)
	}
	if !is(got.Line, rounded(5714)) {
		t.Errorf("the line is %v, want a rounded 57.14", got.Line)
	}
	mon, tue, wed := got.Buckets[0], got.Buckets[1], got.Buckets[2]
	if mon.State != model.BucketUnder || !is(mon.Spent, exact(2000)) || !is(mon.Budget, rounded(5714)) || mon.Over != nil {
		t.Errorf("Monday %+v", mon)
	}
	if tue.State != model.BucketCurrent || !is(tue.Spent, exact(500)) {
		t.Errorf("Tuesday %+v", tue)
	}
	if wed.State != model.BucketFuture || wed.Spent != nil || !is(wed.Budget, rounded(5714)) {
		t.Errorf("Wednesday %+v", wed)
	}
}

func TestInsightsOverviewMonthIsTheWeeksTouchingItWithOnlyItsOwnDays(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-04-30", "1111", 9900), bought("2027-05-01", "1111", 1500), bought("2027-05-03", "1111", 50000))
	h.budgets(weeklyFrom("", 40000))
	got := h.overview(h.alex, model.InsightsMonth)
	if got.Period != (model.InsightsSpan{First: "2027-05-01", Last: "2027-05-31"}) || got.Unit != model.Weekly || len(got.Buckets) != 6 {
		t.Fatalf("period %+v unit %s, %d buckets", got.Period, got.Unit, len(got.Buckets))
	}
	first, current, last := got.Buckets[0], got.Buckets[1], got.Buckets[5]
	if first.InsightsSpan != (model.InsightsSpan{First: "2027-05-01", Last: "2027-05-02"}) || !is(first.Spent, exact(1500)) ||
		!is(first.Budget, rounded(11429)) || first.State != model.BucketUnder {
		t.Errorf("the first week is %+v, spent %v budget %v", first.InsightsSpan, first.Spent, first.Budget)
	}
	if current.State != model.BucketCurrent || !is(current.Budget, exact(40000)) || !is(current.Over, exact(10000)) {
		t.Errorf("the current week is %+v, budget %v over %v", current.State, current.Budget, current.Over)
	}
	if last.InsightsSpan != (model.InsightsSpan{First: "2027-05-31", Last: "2027-05-31"}) || last.State != model.BucketFuture {
		t.Errorf("the last week is %+v", last)
	}
	// 31 days at 400/7, and 515 over the four days so far, by seven.
	if got.Hero.Spent != exact(51500) || !is(got.Hero.Budget, rounded(177143)) || !is(got.Hero.Average, exact(90125)) || !is(got.Line, exact(40000)) {
		t.Errorf("hero %+v budget %v average %v line %v", got.Hero.Spent, got.Hero.Budget, got.Hero.Average, got.Line)
	}
}

func TestInsightsOverviewAWeekCutByAChangeOfBudgetKeepsItsWholeBudgetOverItsOwnDays(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-03", "1111", 2000))
	h.budgets(weeklyFrom("", 40000), weeklyFrom("2027-05-04", 70000))
	got := h.overview(h.alex, model.InsightsWeek)
	if got.Period != (model.InsightsSpan{First: "2027-05-04", Last: "2027-05-09"}) || len(got.Buckets) != 6 {
		t.Fatalf("period %+v, %d buckets", got.Period, len(got.Buckets))
	}
	if !is(got.Buckets[0].Budget, rounded(11667)) || !is(got.Line, rounded(11667)) || !is(got.Hero.Budget, exact(70000)) {
		t.Errorf("a day %v, line %v, week %v", got.Buckets[0].Budget, got.Line, got.Hero.Budget)
	}
	// Monday is all of the week before, which was cut too.
	if r := got.Recap; r == nil || r.InsightsSpan != (model.InsightsSpan{First: "2027-05-03", Last: "2027-05-03"}) || !is(r.Budget, exact(40000)) {
		t.Errorf("recap %+v", r)
	}
}

func TestInsightsOverviewWithoutABudgetGivesOnlySpending(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-03", "1111", 2000), bought("2027-04-27", "1111", 700))
	got := h.overview(h.alex, model.InsightsWeek)
	if got.Hero.Spent != exact(2000) || got.Hero.Budget != nil || got.Hero.LeftOver != nil || got.Line != nil || got.Streak != nil {
		t.Errorf("hero %+v, line %v, streak %v", got.Hero, got.Line, got.Streak)
	}
	if mon := got.Buckets[0]; mon.State != model.BucketDone || mon.Budget != nil || !is(mon.Spent, exact(2000)) {
		t.Errorf("Monday %+v", mon)
	}
	if got.Recap == nil || got.Recap.Spent != exact(700) || got.Recap.Budget != nil || got.Recap.LeftOver != nil {
		t.Errorf("recap %+v", got.Recap)
	}
}

// shortSight is Sam, who may see the current day only, beside spending from before it unless before is 0.
func shortSight(t *testing.T, before model.Cents) *home {
	t.Helper()
	entries := []model.Entry{bought("2027-05-04", "1111", 600)}
	if before != 0 {
		entries = append(entries, bought("2027-05-03", "1111", before), bought("2027-04-27", "1111", before+1))
	}
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	h.setBudget(model.Rhythm{Every: model.Daily})
	h.limit(h.sam, model.LookBackPeriod)
	return h
}

func TestInsightsOverviewHidesWhatALookBackCutsAndKeepsNoTraceOfIt(t *testing.T) {
	t.Parallel()
	h := shortSight(t, 2000)
	for _, rng := range []model.InsightsRange{model.InsightsWeek, model.InsightsMonth} {
		got := h.overview(h.sam, rng)
		if !got.Hero.Hidden || got.Hero.LeftOver != nil || got.Hero.Spent != exact(600) || got.Recap != nil || got.Streak != nil {
			t.Errorf("%s: hero %+v, recap %v, streak %v", rng, got.Hero, got.Recap, got.Streak)
		}
		var beyond *OutOfReachError
		if _, err := h.InsightsDay(t.Context(), h.sam, "2027-05-03"); !errors.As(err, &beyond) || got.Hero.Since != beyond.Since {
			t.Errorf("%s: the card says since %q, the day is refused with %v", rng, got.Hero.Since, err)
		}
		hidden := 0
		for _, b := range got.Buckets {
			if b.State == model.BucketHidden {
				hidden++
				if b.Spent != nil || b.Budget != nil || b.Over != nil {
					t.Errorf("%s: hidden %+v carries an amount", rng, b.InsightsSpan)
				}
			}
		}
		if hidden == 0 {
			t.Errorf("%s: nothing is hidden", rng)
		}
		for _, before := range []model.Cents{9999, 0} {
			if other := shortSight(t, before).overview(h.sam, rng); asJSON(t, other) != asJSON(t, got) {
				t.Errorf("%s: what lies before the look-back shows:\n%s\n%s", rng, asJSON(t, got), asJSON(t, other))
			}
		}
	}
	if alex := h.overview(h.alex, model.InsightsWeek); alex.Hero.Hidden || alex.Hero.Since != "" || alex.Hero.Spent != exact(2600) {
		t.Errorf("Alex sees %+v", alex.Hero)
	}
}

func TestInsightsOverviewStreakCountsFinishedWeeksUnderBudgetInTheHistory(t *testing.T) {
	t.Parallel()
	// The budget is 30 a week; each week from Monday 29 March to Monday 26 April spends one amount.
	for _, tc := range []struct {
		name  string
		weeks [5]model.Cents
		want  model.InsightsStreak
	}{
		{"an earlier run as long", [5]model.Cents{100, 200, 4000, 300, 400}, model.InsightsStreak{Weeks: 2}},
		{"the longest run", [5]model.Cents{4000, 200, 4000, 300, 400}, model.InsightsStreak{Weeks: 2, Best: true}},
		{"back to where the history begins", [5]model.Cents{100, 200, 3000, 300, 400}, model.InsightsStreak{Weeks: 5}},
		{"over last week", [5]model.Cents{100, 200, 300, 400, 4000}, model.InsightsStreak{Weeks: 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var entries []model.Entry
			for i, amount := range tc.weeks {
				entries = append(entries, bought(model.Date("2027-03-29").AddDays(7*i), "1111", amount))
			}
			h, _ := oneAccount(t, tuesday, 100000, entries...)
			h.setBudget(model.Rhythm{Every: model.Weekly, Day: 1})
			got := h.overview(h.alex, model.InsightsWeek)
			if got.Streak == nil || *got.Streak != tc.want {
				t.Errorf("streak %+v, want %+v", got.Streak, tc.want)
			}
			if r := got.Recap; r == nil || r.First != "2027-04-26" || len(r.Days) != 7 || r.Spent != exact(tc.weeks[4]) || !is(r.LeftOver, exact(3000-tc.weeks[4])) {
				t.Errorf("recap %+v", r)
			}
		})
	}
}

func TestInsightsOverviewTranslatesAtEachPeriodsRateOrNotAtAll(t *testing.T) {
	t.Parallel()
	h := translated(t, fakeRates{"2027-04-01": 480, "2027-05-02": 500, "2027-05-04": 503})
	got := h.overview(h.sam, model.InsightsWeek)
	page := h.period(h.sam, 0).Period
	if got.Currency.Code != "KZT" || got.Hero.Spent != rounded(page.Spent) || !is(got.Hero.Budget, rounded(*page.Budget)) {
		t.Errorf("currency %s, hero %+v budget %v; the week page has %d of %d", got.Currency.Code, got.Hero.Spent, got.Hero.Budget, page.Spent, *page.Budget)
	}
	// The week before is at its last day's rate.
	if got.Recap == nil || got.Recap.Spent != rounded(495) {
		t.Errorf("recap %+v", got.Recap)
	}
	for _, b := range got.Buckets {
		if b.Budget != nil && b.Budget.Exact || b.Spent != nil && b.Spent.Exact {
			t.Errorf("%s is exact", b.First)
		}
	}
	h.with(fakeRates{})
	got = h.overview(h.sam, model.InsightsWeek)
	if got.Currency.Code != "EUR" || got.Rate == nil || got.Rate.Why != model.RateNone || got.Hero.Spent != exact(30840) || got.Recap.Spent != exact(99) {
		t.Errorf("no rate: currency %s rate %+v hero %+v", got.Currency.Code, got.Rate, got.Hero.Spent)
	}
	// The week needs today's rate only; the recap has its own currency, and the month falls back.
	h.with(fakeRates{"2027-05-04": 503})
	got = h.overview(h.sam, model.InsightsWeek)
	if got.Currency.Code != "KZT" || got.Recap.Currency.Code != "EUR" || got.Recap.Spent != exact(99) || len(got.Recap.Days) != 7 {
		t.Errorf("none for last week: currency %s, recap %s %+v", got.Currency.Code, got.Recap.Currency.Code, got.Recap.Spent)
	}
	if month := h.overview(h.sam, model.InsightsMonth); month.Currency.Code != "EUR" || month.Hero.Spent != exact(30840) {
		t.Errorf("the month is %s, %+v", month.Currency.Code, month.Hero.Spent)
	}
}

func TestInsightsOverviewNetsRefundsOffTheirDay(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-03", "1111", 5000), moneyBack("2027-05-03", "1111", 8000))
	h.budgets(weeklyFrom("", 40000))
	got := h.overview(h.alex, model.InsightsWeek)
	if mon := got.Buckets[0]; !is(mon.Spent, exact(-3000)) || mon.State != model.BucketUnder || !is(got.Hero.LeftOver, exact(43000)) {
		t.Errorf("Monday %+v, left over %v", mon, got.Hero.LeftOver)
	}
}

func TestInsightsOverviewOfAnEmptyHouseholdIsEmptyAndWhole(t *testing.T) {
	t.Parallel()
	for name, h := range map[string]*home{"no account": newHome(t, tuesday), "no history": func() *home { h, _ := oneAccount(t, tuesday, 0); return h }()} {
		for _, rng := range []model.InsightsRange{model.InsightsWeek, model.InsightsMonth} {
			got, err := h.Insights(t.Context(), h.alex, rng)
			if err != nil || len(got.Buckets) == 0 || got.Hero.Spent != exact(0) {
				t.Errorf("%s, %s: %v, %d buckets, spent %+v", name, rng, err, len(got.Buckets), got.Hero.Spent)
			}
			for _, b := range got.Buckets {
				if b.Spent != nil && b.Spent.Amount != 0 {
					t.Errorf("%s, %s: %s spent %d", name, rng, b.First, b.Spent.Amount)
				}
			}
		}
	}
}

func TestInsightsOverviewRefusesAnUnknownRange(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 0)
	if _, err := h.Insights(t.Context(), h.alex, "year"); !errors.Is(err, model.ErrInsightsRange) {
		t.Errorf("got %v", err)
	}
}

func TestInsightsOverviewCountsADayOfAMonthlyBudgetAsOneDayOfItsMonth(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-04-20", "1111", 700))
	h.setBudget(model.Rhythm{Every: model.Monthly, Day: 1})
	week, month := h.overview(h.alex, model.InsightsWeek), h.overview(h.alex, model.InsightsMonth)
	if !is(week.Hero.Budget, rounded(677)) || !is(week.Line, rounded(97)) {
		t.Errorf("the week's budget is %v, a day's %v", week.Hero.Budget, week.Line)
	}
	if !is(month.Hero.Budget, exact(3000)) || !is(month.Line, rounded(677)) || !is(month.Buckets[0].Budget, rounded(194)) {
		t.Errorf("the month's budget is %v, a week's %v, its first two days' %v", month.Hero.Budget, month.Line, month.Buckets[0].Budget)
	}
}

func TestInsightsOverviewOverMeansAtLeastOneMinorUnitOver(t *testing.T) {
	t.Parallel()
	// A budget of 400.04 a week is 57.14857 a day: 57.15 spent is over by less than a cent.
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-03", "1111", 5715))
	h.budgets(weeklyFrom("", 40004))
	got := h.overview(h.alex, model.InsightsWeek)
	b := got.Buckets[0]
	if b.State != model.BucketOver || b.Over == nil || b.Over.Amount < 1 {
		t.Errorf("state %v over %v", b.State, b.Over)
	}
}

// shares adds up the day shares of the period ago back, and says which period it was.
func (h *home) shares(ago int) (total *big.Rat, p model.Period) {
	h.t.Helper()
	s, err := h.look(h.t.Context(), h.alex)
	h.must(err)
	g := s.glance()
	p = g.period(ago).Period
	total = new(big.Rat)
	for d := p.First; d <= p.Last; d = d.AddDays(1) {
		_, day := g.weekOf(d)
		total.Add(total, day.share())
	}
	return total, p
}

func TestInsightsOverviewDaySharesOfAMonthlyBudgetAddUpToItWhateverTheMonthsBetween(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-03-10T12:00:00Z", 100000, bought("2027-01-20", "1111", 700))
	h.setBudget(model.Rhythm{Every: model.Monthly, Day: 31})
	for ago, want := range map[int][2]model.Date{0: {"2027-02-28", "2027-03-30"}, 1: {"2027-01-31", "2027-02-27"}} {
		total, p := h.shares(ago)
		if p.First != want[0] || p.Last != want[1] {
			t.Fatalf("period %d is %s to %s", ago, p.First, p.Last)
		}
		if total.Cmp(big.NewRat(3000, 1)) != 0 {
			t.Errorf("%s to %s: the days add up to %s, not 3000", p.First, p.Last, total.FloatString(4))
		}
	}
}

func TestInsightsOverviewDaySharesOfAPeriodCutByTheTrackingStartAreOfTheWholeOne(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-03-10T12:00:00Z", 100000, bought("2027-01-30", "1111", 700))
	h.setBudget(model.Rhythm{Every: model.Monthly, Day: 25})
	h.trackFrom("2027-02-03")
	total, p := h.shares(1)
	if p.First != "2027-02-03" || p.Last != "2027-02-24" {
		t.Fatalf("period is %s to %s", p.First, p.Last)
	}
	// The 22 tracked days of a period of 31 are 22/31 of its budget.
	if want := big.NewRat(3000*22, 31); total.Cmp(want) != 0 {
		t.Errorf("the days add up to %s, not %s", total.FloatString(4), want.FloatString(4))
	}
}

func TestInsightsOverviewSpentSoFarIsTheSumTheListsTotalShows(t *testing.T) {
	t.Parallel()
	// Each of these rounds up at the rate, so their sum rounded once is less than the sum of their roundings.
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-03", "2222", 101), bought("2027-05-03", "2222", 303), bought("2027-05-04", "2222", 505))
	h.weekly(40000)
	h.currency(h.sam, "KZT")
	h.with(fakeRates{"2027-04-01": 1.5})
	for _, rng := range []model.InsightsRange{model.InsightsWeek, model.InsightsMonth} {
		hero := h.overview(h.sam, rng).Hero.Spent
		top, err := h.Insights(t.Context(), h.sam, rng)
		h.must(err)
		cats, err := h.InsightsCategories(t.Context(), h.sam, rng)
		h.must(err)
		places, err := h.InsightsPlaces(t.Context(), h.sam, rng)
		h.must(err)
		if hero.Exact || top.Total != hero.Amount || cats.Total != hero.Amount || places.Total != hero.Amount {
			t.Errorf("%s: spent so far %d, where it went %d, %d, %d", rng, hero.Amount, top.Total, cats.Total, places.Total)
		}
	}
}

func TestInsightsOverviewStreakEdgeDependsOnWhoLooksAndNotOnWhatLiesBeforeTheLookBack(t *testing.T) {
	t.Parallel()
	// A run of weeks, each Monday from first to 26 April, with a weekly budget.
	weeksFrom := func(first model.Date, weeks int) *home {
		var entries []model.Entry
		for i := range weeks {
			entries = append(entries, bought(first.AddDays(7*i), "1111", 100))
		}
		h, _ := oneAccount(t, tuesday, 100000, entries...)
		h.setBudget(model.Rhythm{Every: model.Weekly, Day: 1})
		return h
	}
	// A month back starts on Monday 29 March, so Sam counts five weeks with or without anything before it.
	older, alone := weeksFrom("2027-03-01", 9), weeksFrom("2027-03-29", 5)
	for name, h := range map[string]*home{"older history stored": older, "nothing before": alone} {
		if got := h.overview(h.sam, model.InsightsWeek).Streak; got == nil || *got != (model.InsightsStreak{Weeks: 5, Edge: true}) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if a, b := asJSON(t, older.overview(older.sam, model.InsightsWeek)), asJSON(t, alone.overview(alone.sam, model.InsightsWeek)); a != b {
		t.Errorf("what lies before the look-back shows:\n%s\n%s", a, b)
	}
	// Alex sees everything, so the true start of the history is no edge.
	if got := older.overview(older.alex, model.InsightsWeek).Streak; got == nil || *got != (model.InsightsStreak{Weeks: 9}) {
		t.Errorf("an unlimited person at the start of the history: %+v", got)
	}
}

func TestInsightsOverviewLimitedPersonsStreakHasAnEdgeOnlyWhereTheRunItselfReachesTheLimit(t *testing.T) {
	t.Parallel()
	// The budget is 30 a week; 40 is over. The weeks are each Monday from 1 March to 26 April.
	for _, tc := range []struct {
		name  string
		limit model.LookBack
		weeks [9]model.Cents
		want  model.InsightsStreak
	}{
		{"last week over", model.LookBackMonth, [9]model.Cents{10, 10, 10, 10, 10, 10, 10, 10, 40}, model.InsightsStreak{Weeks: 0}},
		{"a run broken inside what is seen", model.LookBackMonth, [9]model.Cents{10, 10, 10, 10, 10, 40, 10, 10, 10}, model.InsightsStreak{Weeks: 3, Best: true}},
		{"an earlier run as long", model.LookBackYear, [9]model.Cents{10, 10, 10, 10, 40, 10, 10, 10, 10}, model.InsightsStreak{Weeks: 4}},
		{"a longer run before", model.LookBackYear, [9]model.Cents{10, 10, 10, 10, 10, 40, 10, 10, 10}, model.InsightsStreak{Weeks: 3}},
		{"no week over", model.LookBackYear, [9]model.Cents{10, 10, 10, 10, 10, 10, 10, 10, 10}, model.InsightsStreak{Weeks: 9, Edge: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var entries []model.Entry
			for i, amount := range tc.weeks {
				entries = append(entries, bought(model.Date("2027-03-01").AddDays(7*i), "1111", amount*100))
			}
			h, _ := oneAccount(t, tuesday, 100000, entries...)
			h.setBudget(model.Rhythm{Every: model.Weekly, Day: 1})
			h.limit(h.sam, tc.limit)
			if got := h.overview(h.sam, model.InsightsWeek).Streak; got == nil || *got != tc.want {
				t.Errorf("streak %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestInsightsStreakOfALimitedPersonStartsAtTheFirstEntryTheyMaySeeWhateverElseIsStored(t *testing.T) {
	t.Parallel()
	older, unseen := bought("2027-03-10", "1111", 100), ownEntry(100, "2027-04-14")
	weekly, monthly := model.Rhythm{Every: model.Weekly, Day: 1}, model.Rhythm{Every: model.Monthly, Day: 1}
	streakWith := func(t *testing.T, rhythm model.Rhythm, own []model.Entry, main ...model.Entry) *model.InsightsStreak {
		t.Helper()
		h := newHome(t, "2027-05-18T11:30:00Z")
		conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main account", "IE29AIBK93115212345678"), account("own", "Own account", ownIBAN))
		h.count("main")
		h.read(conn, counted("main", 100000, main...), leftOut("own", own...))
		h.setUp()
		h.setBudget(rhythm)
		return h.overview(h.sam, model.InsightsWeek).Streak
	}
	for _, tc := range []struct {
		name   string
		rhythm model.Rhythm
		first  []model.Entry // the entries in reach
		want   *model.InsightsStreak
	}{
		{"a weekly budget", weekly, []model.Entry{bought("2027-05-05", "1111", 100)}, &model.InsightsStreak{Weeks: 2, Edge: true}},
		{"a monthly budget whose first period starts inside a week", monthly, []model.Entry{bought("2027-05-01", "1111", 100)}, &model.InsightsStreak{Weeks: 2, Edge: true}},
		{"nothing in reach", weekly, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for name, got := range map[string]*model.InsightsStreak{
				"nothing else stored":          streakWith(t, tc.rhythm, nil, tc.first...),
				"an entry before the limit":    streakWith(t, tc.rhythm, nil, append([]model.Entry{older}, tc.first...)...),
				"another person's private one": streakWith(t, tc.rhythm, []model.Entry{unseen}, append([]model.Entry{older}, tc.first...)...),
			} {
				if asJSON(t, got) != asJSON(t, tc.want) {
					t.Errorf("%s: streak %s, want %s", name, asJSON(t, got), asJSON(t, tc.want))
				}
			}
		})
	}
}

func TestInsightsOverviewGivesAPersonOfTheCurrentPeriodNoRecapOrStreakWhateverTheRhythm(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-19T11:30:00Z", 100000, bought("2027-04-12", "1111", 100), bought("2027-05-12", "1111", 100), bought("2027-05-19", "1111", 100))
	h.setBudget(model.Rhythm{Every: model.Monthly, Day: 1})
	h.limit(h.sam, model.LookBackPeriod)
	if got := h.overview(h.alex, model.InsightsWeek); got.Recap == nil || got.Streak == nil {
		t.Fatalf("a person with everything gets recap %v and streak %v", got.Recap, got.Streak)
	}
	for _, rng := range []model.InsightsRange{model.InsightsWeek, model.InsightsMonth} {
		if got := h.overview(h.sam, rng); got.Recap != nil || got.Streak != nil {
			t.Errorf("%s: recap %v, streak %v", rng, got.Recap, got.Streak)
		}
		cats, err := h.InsightsCategories(t.Context(), h.sam, rng)
		h.must(err)
		top, err := h.Insights(t.Context(), h.sam, rng)
		h.must(err)
		if len(cats.Categories) == 0 {
			t.Fatalf("%s: no categories", rng)
		}
		for _, c := range cats.Categories {
			for _, w := range c.Trend {
				if w != nil || c.Change != nil {
					t.Errorf("%s: %s has a trend or a change", rng, c.Name)
				}
			}
		}
		for _, c := range top.Categories {
			if c.Change != nil {
				t.Errorf("%s: %s changes by %d", rng, c.Name, *c.Change)
			}
		}
	}
}

func monthlyFrom(first model.Date, amount model.Cents) model.BudgetItem {
	return model.BudgetItem{First: first, Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 1}}}
}

func TestInsightsOverviewWeeksBeforeALookBackStepBackFromTheFirstOneSeen(t *testing.T) {
	t.Parallel()
	// Monthly, then by the week from Friday 30 April. Sam sees the week from Friday 14 May only.
	household := func(older ...model.Entry) []model.InsightsSpan {
		h, _ := oneAccount(t, "2027-05-18T11:30:00Z", 100000, append(older, bought("2027-05-18", "1111", 100))...)
		friday := weeklyFrom("2027-04-30", 40000)
		friday.Day = 5
		h.budgets(monthlyFrom("", 310000), friday)
		h.limit(h.sam, model.LookBackPeriod)
		s, err := h.look(t.Context(), h.sam)
		h.must(err)
		return s.glance().frame(model.InsightsWeek).weeks
	}
	want := []model.InsightsSpan{
		{First: "2027-04-09", Last: "2027-04-15"}, {First: "2027-04-16", Last: "2027-04-22"}, {First: "2027-04-23", Last: "2027-04-29"},
		{First: "2027-04-30", Last: "2027-05-06"}, {First: "2027-05-07", Last: "2027-05-13"}, {First: "2027-05-14", Last: "2027-05-20"},
	}
	for name, got := range map[string][]model.InsightsSpan{"nothing older": household(), "a purchase in March": household(bought("2027-03-10", "1111", 100))} {
		if !slices.Equal(got, want) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestInsightsOverviewMonthCountsTheDaysToComeAtThePlannedBudget(t *testing.T) {
	t.Parallel()
	// A month of 3,100 now, weeks of 70 from Monday 17 May: 16 days at 100 and 15 at 10.
	for _, now := range []string{"2027-05-10T11:30:00Z", "2027-05-18T11:30:00Z"} {
		h, _ := oneAccount(t, now, 100000, bought("2027-05-03", "1111", 100))
		h.budgets(monthlyFrom("", 310000), weeklyFrom("2027-05-17", 7000))
		if got := h.overview(h.alex, model.InsightsMonth).Hero.Budget; got == nil || got.Amount != 175000 {
			t.Errorf("%s: May's budget is %v", now, got)
		}
	}
}

func TestInsightsOverviewWeeksBeforeAnythingStoredGoOnInStepWithTheOldestOne(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-18T11:30:00Z", 100000, bought("2027-05-12", "1111", 100))
	friday := weeklyFrom("", 40000)
	friday.Day = 5
	h.budgets(friday)
	got := h.overview(h.alex, model.InsightsMonth)
	if got.Buckets[0].InsightsSpan != (model.InsightsSpan{First: "2027-05-01", Last: "2027-05-06"}) {
		t.Errorf("the first week of the month is %+v", got.Buckets[0].InsightsSpan)
	}
}

func TestInsightsOverviewAnAccountWithoutABalanceDoesNotShowNothingLeft(t *testing.T) {
	t.Parallel()
	h := newHome(t, tuesday)
	h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main account", "IE29AIBK93115212345678"))
	h.count("main")
	h.setUp()
	h.budgets(weeklyFrom("", 40000))
	if got := h.overview(h.alex, model.InsightsWeek).Hero.LeftOver; !is(got, exact(40000)) {
		t.Errorf("left over %v", got)
	}
}

func TestInsightsOverviewAverageLeavesOutSpendingDatedLater(t *testing.T) {
	t.Parallel()
	// Tuesday 4 May, the fifth day of a week from Friday and the fourth of May.
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-01", "1111", 1000), bought("2027-05-06", "1111", 9000))
	h.budgets(rhythmFrom("", 36500, model.Weekly, 5))
	for rng, want := range map[model.InsightsRange]model.Cents{model.InsightsWeek: 200, model.InsightsMonth: 1750} {
		hero := h.overview(h.alex, rng).Hero
		if !is(hero.Average, exact(want)) || hero.Spent != exact(10000) {
			t.Errorf("%s: average %v, spent %+v", rng, hero.Average, hero.Spent)
		}
	}
}

func TestInsightsOverviewADayOrWeekToComeHasTheSpendingDatedInIt(t *testing.T) {
	t.Parallel()
	// Tuesday 4 May; Thursday 6 May and the week of 17 May are to come.
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-06", "1111", 9000), bought("2027-05-18", "1111", 700))
	h.budgets(weeklyFrom("", 40000))

	week := h.overview(h.alex, model.InsightsWeek)
	if thu := week.Buckets[3]; thu.State != model.BucketFuture || !is(thu.Spent, exact(9000)) || !is(thu.Over, rounded(3286)) {
		t.Errorf("Thursday %s, spent %v over %v", thu.State, thu.Spent, thu.Over)
	}
	if fri := week.Buckets[4]; fri.Spent != nil || fri.Over != nil {
		t.Errorf("Friday, with nothing dated in it, has spent %v over %v", fri.Spent, fri.Over)
	}
	day, err := h.InsightsDay(t.Context(), h.alex, "2027-05-06")
	if err != nil || day.Total != 9000 || len(day.Purchases) != 1 {
		t.Errorf("Thursday's purchases: %v, total %d, %d of them", err, day.Total, len(day.Purchases))
	}

	// A month's budget period holds the weeks to come, so what is dated in them is counted already.
	h.budgets(rhythmFrom("", 150000, model.Monthly, 1))
	month := h.overview(h.alex, model.InsightsMonth)
	if w := month.Buckets[3]; w.First != "2027-05-17" || w.State != model.BucketFuture || !is(w.Spent, exact(700)) || w.Over != nil {
		t.Errorf("week of %s: %s, spent %v over %v", w.First, w.State, w.Spent, w.Over)
	}
}

func TestInsightsOverviewOfTheBudgetsOwnMonthLeavesNoMoreThanTheBalance(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 56833, bought("2027-05-03", "1111", 2000), bought("2027-04-20", "1111", 100))
	h.budgets(model.BudgetItem{Budget: model.Budget{Amount: 250000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 1}}})
	home := h.period(h.alex, 0).Period
	got := h.overview(h.alex, model.InsightsMonth).Hero
	if home.First != "2027-05-01" || home.Now.BudgetLeft != 56833 || !is(got.LeftOver, exact(56833)) || got.Spent != exact(home.Spent) {
		t.Errorf("home from %s has %d left of %d spent, the month %+v left %+v", home.First, home.Now.BudgetLeft, home.Spent, got.Spent, got.LeftOver)
	}
	bars := h.trends(h.alex, model.TrendMonth, 0).Bars
	if now := bars[len(bars)-1].Compare; now.Diff != -56833 {
		t.Errorf("the chart says %d left", -now.Diff)
	}
}

func TestAPastWeeksDaysAddUpToWhatWasSpentInTenge(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000,
		bought("2027-04-26", "2222", 100), bought("2027-04-27", "2222", 100), bought("2027-04-28", "2222", 100))
	h.weekly(40000)
	h.currency(h.alex, "KZT")
	// Each day is 500.4 tenge, the three 1501.2.
	h.with(fakeRates{"2027-04-01": 500.4})
	week := h.period(h.alex, 1).Period
	var sum model.Cents
	for _, d := range week.Days {
		sum += d.Total
		if d.Total < 500 || d.Total > 501 {
			t.Errorf("%s is %d", d.Date, d.Total)
		}
	}
	if len(week.Days) != 3 || week.Spent != 1501 || sum != week.Spent {
		t.Errorf("%d days come to %d under %d spent", len(week.Days), sum, week.Spent)
	}
}
