package view

import (
	"errors"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func (h *home) trends(p model.Person, by model.TrendBy, category int64) model.Trends {
	h.t.Helper()
	got, err := h.Trends(h.t.Context(), p, by, category)
	h.must(err)
	return got
}

func TestTrendBarsOverTheBudgetAreMarkedAndTheCurrentOneIsSoFar(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.weekly(1000)
	got := h.trends(h.alex, model.TrendWeek, 0)
	if len(got.Bars) != 8 || got.Line != model.LineBudget {
		t.Fatalf("got %d bars, line %q", len(got.Bars), got.Line)
	}
	for _, b := range got.Bars {
		if b.Line == nil || *b.Line != 1000 {
			t.Fatalf("%s line %v", b.First, b.Line)
		}
		if want := b.Total > 1000; b.Over != want {
			t.Errorf("%s total %d over %v", b.First, b.Total, b.Over)
		}
		if b.SoFar != (b.First == "2027-05-03") {
			t.Errorf("%s so far %v", b.First, b.SoFar)
		}
	}
	if !got.Bars[6].Over || got.Bars[6].Total != 1900 {
		t.Errorf("the week of 26 April: %+v", got.Bars[6])
	}
}

func TestTrendMonthsEachHaveTheirOwnBudgetLine(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.weekly(40000)
	got := h.trends(h.alex, model.TrendMonth, 0)
	feb, mar := got.Bars[0], got.Bars[1]
	if feb.First != "2027-02-01" || feb.Line == nil || *feb.Line != 160000 {
		t.Errorf("february %s line %v, want 4 weeks of 400", feb.First, feb.Line)
	}
	if mar.Line == nil || *mar.Line == *feb.Line {
		t.Errorf("march line %v is not its own", mar.Line)
	}
}

// halfYear is a household whose data begins on 12 January, so January is only part of a month.
func halfYear(t *testing.T) *home {
	t.Helper()
	h, _ := oneAccount(t, tuesday, 100000,
		purchaseAt("2027-01-12", "Grocer", "", 9000),
		purchaseAt("2027-02-10", "Grocer", "", 2000),
		purchaseAt("2027-02-11", "Cafe", "", 1000),
		purchaseAt("2027-03-10", "Grocer", "", 2500),
		purchaseAt("2027-03-11", "Cafe", "", 1000),
		purchaseAt("2027-04-10", "Grocer", "", 3000),
		purchaseAt("2027-04-11", "Cafe", "", 1050),
		purchaseAt("2027-05-03", "Grocer", "", 500),
	)
	h.spendIn("Grocer", model.CategoryGroceries)
	h.spendIn("Cafe", model.CategoryEatingOut)
	h.weekly(40000)
	return h
}

func TestTrendLeavesOutAMonthThatStartedBeforeTheData(t *testing.T) {
	t.Parallel()
	h := halfYear(t)
	got := h.trends(h.alex, model.TrendMonth, 0)
	if len(got.Bars) != 4 || got.Bars[0].First != "2027-02-01" {
		t.Fatalf("bars %+v", got.Bars)
	}
	// 9000 of January would lift the average of the others to 4000 if it counted.
	if a := got.Bars[0].Compare.Top; len(a) == 0 || a[0].Before != 2500 {
		t.Errorf("february against %+v", a)
	}
}

func TestTrendDifferenceUnderOneWholeUnitIsAboutTheSame(t *testing.T) {
	t.Parallel()
	h := halfYear(t)
	apr := h.trends(h.alex, model.TrendMonth, 0).Bars[2].Compare.Top
	if len(apr) != 2 || apr[0].Diff != 500 || apr[0].Same || apr[1].Name != "Eating out" || apr[1].Diff != 33 || !apr[1].Same {
		t.Errorf("april: %+v", apr)
	}
}

func TestTrendAnUnknownOrIncomeCategoryIsNotFound(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.must(h.store.AddIncomeCategory(t.Context(), "Wages", "coin"))
	var wages int64
	prof, err := h.Profile(t.Context(), h.alex)
	h.must(err)
	for _, c := range prof.Categories {
		if c.Income {
			wages = c.ID
		}
	}
	for _, id := range []int64{9999, wages} {
		if _, err := h.Trends(t.Context(), h.alex, model.TrendWeek, id); !errors.Is(err, model.ErrNotFound) {
			t.Errorf("category %d: %v", id, err)
		}
	}
	if got := h.trends(h.alex, model.TrendWeek, model.CategoryTravel); len(got.Bars) != 8 {
		t.Errorf("a spending category with none spent shows %d bars", len(got.Bars))
	}
}

func TestTrendIsInOneCurrencyWhenARateIsMissingForPartOfTheWindow(t *testing.T) {
	t.Parallel()
	h := halfYear(t)
	h.currency(h.alex, "KZT")
	h.with(fakeRates{"2027-04-01": 500})
	got := h.trends(h.alex, model.TrendMonth, 0)
	if got.Currency.Code != "EUR" {
		t.Fatalf("currency %s: February has no rate, so none is translated", got.Currency.Code)
	}
	apr := got.Bars[2]
	if apr.Total != 4050 || apr.Compare.Top[0].Total != 3000 || *got.Bars[0].Line != 160000 {
		t.Errorf("april %d, its top %+v, february line %v", apr.Total, apr.Compare.Top, got.Bars[0].Line)
	}
}

func TestTrendAPeriodWithoutARateHasNoLineRatherThanOneInAnotherCurrency(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000,
		purchaseAt("2027-03-02", "Grocer", "", 700),
		purchaseAt("2027-04-12", "Grocer", "", 900),
		purchaseAt("2027-05-03", "Grocer", "", 500),
	)
	h.weekly(40000)
	h.currency(h.alex, "KZT")
	h.with(fakeRates{"2027-04-01": 500})
	got := h.trends(h.alex, model.TrendWeek, 0)
	if got.Currency.Code != "KZT" || len(got.Bars) != 8 {
		t.Fatalf("currency %s, %d bars", got.Currency.Code, len(got.Bars))
	}
	for _, b := range got.Bars[:2] {
		if b.Line != nil {
			t.Errorf("%s has no rate yet a line %d", b.First, *b.Line)
		}
	}
	for _, b := range got.Bars[2:] {
		if b.Line == nil {
			t.Fatalf("%s has a rate yet no line", b.First)
		}
		if *b.Line != 200000 {
			t.Errorf("%s line %d, want 400 euros at 500 tenge a euro", b.First, *b.Line)
		}
	}
}

func TestTrendOneCategoryIsHeldAgainstOneAverageOfTheFinishedPeriods(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.weekly(40000)
	got := h.trends(h.alex, model.TrendWeek, model.CategoryEatingOut)
	if got.Line != model.LineAverage {
		t.Fatalf("line %q", got.Line)
	}
	for _, b := range got.Bars {
		// 1900 over the 7 finished weeks.
		if b.Over || b.Line == nil || *b.Line != 271 || b.Compare.Against == nil || *b.Compare.Against != 271 {
			t.Errorf("%s over %v line %v against %v", b.First, b.Over, b.Line, b.Compare.Against)
		}
	}
	spent, rest := got.Bars[6].Compare, got.Bars[0].Compare
	if spent.Diff != 1629 || len(spent.Top) != 0 {
		t.Errorf("the week it was spent: %+v", spent)
	}
	if rest.Diff != -271 {
		t.Errorf("a week without it differs by %d", rest.Diff)
	}
	if len(got.Categories) != 3 {
		t.Errorf("chips %+v", got.Categories)
	}
}

func TestTrendMemberSeesOnlyPeriodsWhollyInsideTheLookBack(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.weekly(40000)
	h.read(h.connection(), counted("main", 100000, bought("2027-03-30", "1111", 500))) // the bars begin with the oldest purchase in reach
	h.limit(h.sam, model.LookBackMonth)
	weeks := h.trends(h.sam, model.TrendWeek, model.CategoryEatingOut)
	if len(weeks.Bars) != 6 || weeks.Bars[0].First != "2027-03-29" {
		t.Fatalf("weeks %+v", weeks.Bars)
	}
	// 1900 over the 5 finished weeks shown, not the 6 the household has.
	if l := weeks.Bars[0].Line; l == nil || *l != 380 {
		t.Errorf("average %v", l)
	}
	months := h.trends(h.sam, model.TrendMonth, 0)
	if len(months.Bars) != 2 || months.Bars[0].First != "2027-04-01" {
		t.Errorf("months %+v", months.Bars)
	}
}

func TestTrendBuildsOnlyTheBudgetPeriodsTheBarsTouch(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	if s.money.rules.Oldest()+1 <= trendWeeks {
		t.Fatalf("history has only %d periods, too short to show the cut", s.money.rules.Oldest()+1)
	}
	if _, periods := s.trendSpans(model.TrendWeek); len(periods) != trendWeeks {
		t.Errorf("weeks built %d periods, want %d", len(periods), trendWeeks)
	}
	spans, periods := s.trendSpans(model.TrendMonth)
	if want := min(s.money.rules.Ago(spans[0].first), s.money.rules.Oldest()) + 1; len(periods) != want {
		t.Errorf("months built %d periods, want %d", len(periods), want)
	}
}

func TestTrendOffersNoChipForACategoryThatOnlyHadMoneyBack(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000,
		bought("2027-05-03", "2222", 500),
		moneyBack("2027-05-02", "2222", 800),
	)
	for _, p := range h.purchases(h.alex).Purchases {
		category := int64(model.CategoryGroceries)
		if p.Amount < 0 {
			category = model.CategoryTravel
		}
		h.must(h.store.SetPurchaseCategory(t.Context(), p.ID, category))
	}
	got := h.trends(h.alex, model.TrendWeek, 0)
	if len(got.Categories) != 1 || got.Categories[0].ID != model.CategoryGroceries {
		t.Errorf("chips %+v, want groceries alone", got.Categories)
	}
}

func TestTrendWithOneBarHasNoAverageToHoldACategoryAgainst(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.weekly(40000)
	h.limit(h.sam, model.LookBackPeriod)
	got := h.trends(h.sam, model.TrendWeek, model.CategoryEatingOut)
	if len(got.Bars) != 1 {
		t.Fatalf("bars %+v", got.Bars)
	}
	if b := got.Bars[0]; b.Line != nil || b.Compare.Against != nil || b.Compare.Diff != 0 || b.Compare.Same {
		t.Errorf("an average was made up from nothing: line %v, compare %+v", b.Line, b.Compare)
	}
	all := h.trends(h.sam, model.TrendWeek, 0)
	if c := all.Bars[0].Compare; c.Against == nil || len(c.Top) != 0 {
		t.Errorf("against the budget, with no other period to rank categories by: %+v", c)
	}
}

func TestTrendCurrentMonthHasTheBudgetOfTheOverviewWithAPlannedChange(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-04-30", "1111", 900))
	h.budgets(weeklyFrom("", 40000), weeklyFrom("2027-05-17", 70000))
	card := h.overview(h.alex, model.InsightsMonth).Hero.Budget
	bars := h.trends(h.alex, model.TrendMonth, 0).Bars
	if line := bars[len(bars)-1].Line; card == nil || line == nil || *line != card.Amount {
		t.Errorf("the chart's month has %v, the card %v", line, card)
	}
}

func TestTrendAMonthTheCardCannotTranslateHasNoLineRatherThanOneInAnotherCurrency(t *testing.T) {
	t.Parallel()
	// Rates from 9 May on and nothing spent before them: the bar is translated, its month's budget cannot be.
	// The money in from April starts the history before the month without being spending.
	in := bought("2027-04-20", "2222", 500)
	in.Credit, in.Kind, in.Card = true, model.EntryTransfer, model.Card{}
	h, _ := oneAccount(t, "2027-05-26T11:30:00Z", 100000, in, bought("2027-05-25", "2222", 4000))
	h.weekly(40000)
	h.currency(h.sam, "KZT")
	h.with(fakeRates{"2027-05-09": 500})
	got := h.trends(h.sam, model.TrendMonth, 0)
	if bar := got.Bars[len(got.Bars)-1]; got.Currency.Code != "KZT" || bar.Line != nil {
		t.Errorf("a chart in %s has the line %v", got.Currency.Code, bar.Line)
	}
}

func TestTrendPastMonthSpreadsAPeriodCutByANewBudgetAsItsMonthCardDid(t *testing.T) {
	t.Parallel()
	// 900 a month until 10 April, then 200 a week from Sunday 11 April.
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-03-02", "1111", 100), bought("2027-04-20", "1111", 100000))
	weekly := weeklyFrom("2027-04-11", 20000)
	weekly.Day = 7
	h.budgets(monthlyFrom("", 90000), weekly)
	bars := h.trends(h.alex, model.TrendMonth, 0).Bars
	april := bars[len(bars)-2]
	// Ten thirtieths of April's 900, then twenty days of 200 a week.
	if april.First != "2027-04-01" || april.Line == nil || *april.Line != 87143 || !april.Over || !april.LineShared {
		t.Errorf("april %s line %v over %v shared %v", april.First, april.Line, april.Over, april.LineShared)
	}
}

func TestTrendAllBarsCarryOneAverageOfTheWholeFinishedWeeks(t *testing.T) {
	t.Parallel()
	// Tracked from Sunday 18 April, which cuts that week to one day; then 70, 140 and, so far, 20.
	h, _ := oneAccount(t, tuesday, 100000,
		bought("2027-04-18", "1111", 1000),
		bought("2027-04-19", "1111", 7000),
		bought("2027-04-26", "1111", 14000),
		bought("2027-05-03", "1111", 2000),
	)
	h.weekly(40000)
	h.trackFrom("2027-04-18")
	h.spendIn("Corner Grocer", model.CategoryGroceries)
	one := h.trends(h.alex, model.TrendWeek, model.CategoryGroceries).Bars
	all := h.trends(h.alex, model.TrendWeek, 0).Bars
	if len(one) != 4 || one[0].Total != 1000 {
		t.Fatalf("bars %+v", one)
	}
	for i, b := range one {
		if b.Line == nil || *b.Line != 10500 || b.Compare.Against == nil || *b.Compare.Against != 10500 {
			t.Errorf("%s line %v against %v, want 10500 for both", b.First, b.Line, b.Compare.Against)
		}
		if top := all[i].Compare.Top; len(top) != 1 || top[0].Before != 10500 {
			t.Errorf("%s: the categories are held against %+v", b.First, top)
		}
	}
	// With one whole, finished week there is nothing to hold that one against; the others are held against it.
	h.trackFrom("2027-04-26")
	one = h.trends(h.alex, model.TrendWeek, model.CategoryGroceries).Bars
	all = h.trends(h.alex, model.TrendWeek, 0).Bars
	if len(one) != 2 || one[0].Compare.Against != nil || len(all[0].Compare.Top) != 0 {
		t.Errorf("the only finished week: %+v and %+v", one[0].Compare, all[0].Compare.Top)
	}
	for _, b := range one {
		if b.Line == nil || *b.Line != 14000 {
			t.Errorf("%s line %v", b.First, b.Line)
		}
	}
	if a := one[1].Compare.Against; a == nil || *a != 14000 || len(all[1].Compare.Top) != 1 {
		t.Errorf("the running week: %+v and %+v", one[1].Compare, all[1].Compare.Top)
	}
}

func TestTrendAveragesOnlyWholePeriodsOfTheCurrentRhythm(t *testing.T) {
	t.Parallel()
	// 800 in February and in March, then 200 every week from Monday 5 April.
	entries := []model.Entry{bought("2027-02-01", "1111", 80000), bought("2027-03-01", "1111", 80000)}
	for d := model.Date("2027-04-05"); d <= "2027-05-03"; d = d.AddDays(7) {
		entries = append(entries, bought(d, "1111", 20000))
	}
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	h.budgets(monthlyFrom("", 90000), weeklyFrom("2027-04-05", 40000))
	h.spendIn("Corner Grocer", model.CategoryGroceries)
	one := h.trends(h.alex, model.TrendWeek, model.CategoryGroceries).Bars
	for _, b := range one {
		if b.Line == nil || *b.Line != 20000 {
			t.Errorf("%s average %v, want that of the whole weeks", b.First, b.Line)
		}
	}
	all := h.trends(h.alex, model.TrendWeek, 0).Bars
	if top := all[len(all)-2].Compare.Top; len(top) != 1 || top[0].Before != 20000 {
		t.Errorf("the category against its average: %+v", top)
	}
	onlyItsOwnRhythm(t, one, all)
}

func TestTrendABarOfAnotherRhythmIsStillHeldAgainstItsOwnBudget(t *testing.T) {
	t.Parallel()
	// 500 a month, with 800 spent in February and 300 in March, then 400 a week.
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-02-01", "1111", 80000), bought("2027-03-01", "1111", 30000),
		bought("2027-04-05", "1111", 100))
	h.budgets(monthlyFrom("", 50000), weeklyFrom("2027-04-05", 40000))
	bars := h.trends(h.alex, model.TrendWeek, 0).Bars
	for i, want := range []model.Cents{30000, -20000} {
		if b := bars[i]; b.Every != model.Monthly || b.Compare.Against == nil || *b.Compare.Against != 50000 || b.Compare.Diff != want {
			t.Errorf("%s by the %s against its budget: %+v", b.First, b.Every, b.Compare)
		}
	}
}

func TestTrendABarOfAnEarlierWeeklyRhythmIsNotHeldAgainstMonths(t *testing.T) {
	t.Parallel()
	// 200 every week in February, then 800 a month from March.
	var entries []model.Entry
	for d := model.Date("2027-02-01"); d <= "2027-02-22"; d = d.AddDays(7) {
		entries = append(entries, bought(d, "1111", 20000))
	}
	entries = append(entries, bought("2027-03-01", "1111", 80000), bought("2027-04-01", "1111", 80000), bought("2027-05-03", "1111", 100))
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	h.budgets(weeklyFrom("", 40000), monthlyFrom("2027-03-01", 90000))
	h.spendIn("Corner Grocer", model.CategoryGroceries)
	onlyItsOwnRhythm(t, h.trends(h.alex, model.TrendWeek, model.CategoryGroceries).Bars, h.trends(h.alex, model.TrendWeek, 0).Bars)
}

// onlyItsOwnRhythm wants no comparison with an average for a bar of another rhythm than the newest's: no
// average for one category, and no categories behind all spending.
func onlyItsOwnRhythm(t *testing.T, one, all []model.TrendBar) {
	t.Helper()
	now, other, compared := one[len(one)-1].Every, 0, 0
	for _, b := range one {
		switch {
		case b.Every != now:
			other++
			if b.Compare.Against != nil {
				t.Errorf("%s by the %s is compared: %+v", b.First, b.Every, b.Compare)
			}
		case b.Compare.Against != nil:
			compared++
		}
	}
	for _, b := range all {
		if b.Every != now && len(b.Compare.Top) != 0 {
			t.Errorf("%s by the %s is ranked: %+v", b.First, b.Every, b.Compare)
		}
	}
	if other == 0 || compared == 0 {
		t.Errorf("%d bars of another rhythm, %d compared", other, compared)
	}
}

func TestTrendTheRunningStretchHasTheCardsFigureLeftInTenge(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-03", "2222", 150), bought("2027-04-20", "2222", 100))
	h.budgets(weeklyFrom("", 40100))
	h.currency(h.alex, "KZT")
	// The budget, the spending and what is left each round their own way at this rate.
	h.with(fakeRates{"2027-04-01": 500.4})
	for by, rng := range map[model.TrendBy]model.InsightsRange{model.TrendWeek: model.InsightsWeek, model.TrendMonth: model.InsightsMonth} {
		card := h.overview(h.alex, rng).Hero.LeftOver
		bars := h.trends(h.alex, by, 0).Bars
		if now := bars[len(bars)-1].Compare; card == nil || -now.Diff != card.Amount {
			t.Errorf("%s: the chart says %d left, the card %+v", by, -now.Diff, card)
		}
	}
}

func TestTrendARunningBudgetMonthHasTheWeekPagesFigureLeft(t *testing.T) {
	t.Parallel()
	for _, code := range []string{"", "KZT"} {
		// A month's budget larger than the balance, so what is left is what the account holds.
		h, _ := oneAccount(t, tuesday, 56833, bought("2027-05-03", "2222", 150), bought("2027-04-20", "2222", 100))
		h.budgets(monthlyFrom("", 250000))
		if code != "" {
			h.currency(h.alex, code)
			h.with(fakeRates{"2027-04-01": 500.4})
		}
		bars := h.trends(h.alex, model.TrendWeek, 0).Bars
		left := h.period(h.alex, 0).Period.Now.BudgetLeft
		if now := bars[len(bars)-1].Compare; -now.Diff != left {
			t.Errorf("%q: the chart says %d left, the week page %d", code, -now.Diff, left)
		}
	}
}
