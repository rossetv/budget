package view

import (
	"errors"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// listsHome has this week (Tuesday 4 May) and the first two days of the week before, with a weekly budget.
func listsHome(t *testing.T, extra ...model.Entry) *home {
	t.Helper()
	entries := append([]model.Entry{
		purchaseAt("2027-05-03", "Kestrel Market", "", 1000),
		purchaseAt("2027-05-03", "KESTREL  market", "", 500),
		purchaseAt("2027-05-03", "Harbour Grill", "", 2500),
		purchaseAt("2027-05-04", "Harbour Grill", "", 1500),
		purchaseAt("2027-05-03", "Bus Co", "", 300),
		purchaseAt("2027-05-03", "Gift Shop", "", 200),
		purchaseAt("2027-05-03", "Clinic", "", 100),
		purchaseAt("2027-04-26", "Kestrel Market", "", 1000),
		purchaseAt("2027-04-27", "Harbour Grill", "", 1000),
		purchaseAt("2027-04-28", "Harbour Grill", "", 9999), // after the days so far of that week
	}, extra...)
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	h.weekly(40000)
	pick := map[string]int64{"Kestrel Market": model.CategoryGroceries, "KESTREL  market": model.CategoryGroceries,
		"Harbour Grill": model.CategoryEatingOut, "Bus Co": model.CategoryTransport, "Gift Shop": model.CategoryShopping,
		"Clinic": model.CategoryHealth}
	for _, p := range h.purchases(h.alex).Purchases {
		if id, ok := pick[strings.TrimSpace(p.Merchant)]; ok {
			h.must(h.store.SetPurchaseCategory(t.Context(), p.ID, id))
		}
	}
	return h
}

func TestInsightsListsTopFourCutsCategoriesAndPlacesAndComparesTheSameDays(t *testing.T) {
	t.Parallel()
	h := listsHome(t)
	top, err := h.Insights(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	if top.Total != 5600+500 || !top.Exact || top.Currency.Code != "EUR" {
		t.Fatalf("total %d exact %v %s", top.Total, top.Exact, top.Currency.Code)
	}
	if len(top.Categories) != 4 || len(top.Places) != 4 {
		t.Fatalf("%d categories, %d places", len(top.Categories), len(top.Places))
	}
	eating, groceries := top.Categories[0], top.Categories[1]
	if eating.ID != model.CategoryEatingOut || eating.Amount != 4000 || eating.Icon != "fork" || eating.Change == nil || *eating.Change != 300 {
		t.Errorf("eating out %+v", eating)
	}
	if groceries.Amount != 1500 || groceries.Change == nil || *groceries.Change != 50 {
		t.Errorf("groceries %+v", groceries)
	}
	if top.Categories[3].Amount != 200 {
		t.Errorf("the fourth is %+v, health should be cut", top.Categories[3])
	}
	if p := top.Places[1]; p.Name != "Kestrel Market" || p.Amount != 1500 || p.Visits != 2 || p.Initial != "K" {
		t.Errorf("one place under two spellings: %+v", p)
	}
	if top.Period.First != "2027-05-03" || top.Period.Last != "2027-05-09" {
		t.Errorf("period %+v", top.Period)
	}
}

func TestInsightsListsShowNoChangeWhereHistoryDoesNotReach(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, purchaseAt("2027-05-03", "Kestrel Market", "", 1000))
	h.weekly(40000)
	top, err := h.Insights(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	if len(top.Categories) != 1 || top.Categories[0].Change != nil || top.Categories[0].ID != 0 || top.Categories[0].Name != "Uncategorised" {
		t.Errorf("%+v", top.Categories)
	}
}

func TestInsightsListsMonthComparisonStopsAtTheLastDayOfAShorterMonth(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-03-30T11:30:00Z", 100000,
		purchaseAt("2027-02-01", "Kestrel Market", "", 1000),
		purchaseAt("2027-02-28", "Kestrel Market", "", 1000),
		purchaseAt("2027-03-01", "Kestrel Market", "", 1000),
	)
	h.weekly(40000)
	top, err := h.Insights(t.Context(), h.alex, model.InsightsMonth)
	h.must(err)
	if c := top.Categories[0]; c.Amount != 1000 || c.Change == nil || *c.Change != -50 {
		t.Errorf("%+v", c)
	}
}

func TestInsightsListsRefundsNetOffACategory(t *testing.T) {
	t.Parallel()
	back := moneyBack("2027-05-04", "1111", 400)
	back.Debtor = model.Party{Name: "Kestrel Market"}
	h := listsHome(t, back)
	top, err := h.Insights(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	var got model.Cents
	for _, c := range top.Categories {
		if c.ID == model.CategoryGroceries {
			got = c.Amount
		}
	}
	if got != 1100 {
		t.Errorf("groceries after a refund of 400: %d", got)
	}
}

func TestInsightsListsFullListsHaveSharesTrendsAndRankedPlaces(t *testing.T) {
	t.Parallel()
	h := listsHome(t)
	cats, err := h.InsightsCategories(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	if len(cats.Categories) != 5 || len(cats.Weeks) != 6 {
		t.Fatalf("%d categories, %d weeks", len(cats.Categories), len(cats.Weeks))
	}
	e := cats.Categories[0]
	if *e.Share < 0.65 || *e.Share > 0.66 || len(e.Trend) != 6 {
		t.Errorf("eating out %+v", e)
	}
	if last := e.Trend[5]; last == nil || *last != 4000 {
		t.Errorf("this week's trend value %v", last)
	}
	if prev := e.Trend[4]; prev == nil || *prev != 10999 {
		t.Errorf("last week's trend value %v", prev)
	}
	places, err := h.InsightsPlaces(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	if len(places.Places) != 5 || places.Places[0].Name != "Harbour Grill" || places.Places[0].Visits != 2 {
		t.Errorf("%+v", places.Places)
	}
}

func TestInsightsListsLeakNothingBeyondTheLookBack(t *testing.T) {
	t.Parallel()
	h := listsHome(t, purchaseAt("2027-03-02", "Old Place", "", 7777))
	h.limit(h.sam, model.LookBackPeriod)
	places, err := h.InsightsPlaces(t.Context(), h.sam, model.InsightsMonth)
	h.must(err)
	if strings.Contains(asJSON(t, places), "Old Place") {
		t.Errorf("an old place shows: %+v", places)
	}
	cats, err := h.InsightsCategories(t.Context(), h.sam, model.InsightsWeek)
	h.must(err)
	if len(cats.Weeks) != 0 || len(cats.Categories[0].Trend) != 0 {
		t.Errorf("weeks %+v, trend %v", cats.Weeks, cats.Categories[0].Trend)
	}
	_, err = h.InsightsDay(t.Context(), h.sam, "2027-03-02")
	var beyond *OutOfReachError
	if !errors.As(err, &beyond) {
		t.Errorf("a day before the look-back: %v", err)
	}
}

func TestInsightsListsACategoryOfAnyStretchOfDaysAddsUpToItsBarInTheTrends(t *testing.T) {
	t.Parallel()
	h := listsHome(t)
	bar := h.trends(h.alex, model.TrendWeek, model.CategoryGroceries).Bars
	before := bar[len(bar)-2]
	got, err := h.InsightsCategoryBetween(t.Context(), h.alex, model.InsightsSpan{First: before.First, Last: before.Last}, model.CategoryGroceries)
	h.must(err)
	if got.Name != "Groceries" || got.Total != before.Total || got.Total != 1000 || len(got.Days) != 1 || got.Days[0].Date != "2027-04-26" || len(got.Weeks) != 0 {
		t.Errorf("%+v against the bar %d", got, before.Total)
	}
	h.limit(h.sam, model.LookBackPeriod)
	var beyond *OutOfReachError
	if _, err := h.InsightsCategoryBetween(t.Context(), h.sam, model.InsightsSpan{First: before.First, Last: before.Last}, model.CategoryGroceries); !errors.As(err, &beyond) {
		t.Errorf("days before the look-back: %v", err)
	}
	if _, err := h.InsightsCategoryBetween(t.Context(), h.alex, model.InsightsSpan{First: "2027-01-01", Last: "2027-04-30"}, model.CategoryGroceries); err == nil {
		t.Error("a stretch longer than any bar is answered")
	}
}

func TestInsightsListsEveryBarInACurrencyWithNoDecimalsEqualsItsSheet(t *testing.T) {
	t.Parallel()
	// Amounts that fall between two units of the other currency, so that rounding leaves a remainder to hand out.
	h := listsHome(t, purchaseAt("2027-04-26", "Harbour Grill", "", 137), purchaseAt("2027-04-26", "Bus Co", "", 211),
		purchaseAt("2027-04-26", "Gift Shop", "", 313), purchaseAt("2027-04-26", "Clinic", "", 419))
	h.currency(h.alex, "KZT")
	h.with(fakeRates{"2027-04-01": 505.61})
	checked := 0
	for _, by := range []model.TrendBy{model.TrendWeek, model.TrendMonth} {
		for _, c := range h.trends(h.alex, by, 0).Categories {
			for _, bar := range h.trends(h.alex, by, c.ID).Bars {
				got, err := h.InsightsCategoryBetween(t.Context(), h.alex, model.InsightsSpan{First: bar.First, Last: bar.Last}, c.ID)
				h.must(err)
				if got.Total != bar.Total || got.Currency.Code != "KZT" {
					t.Errorf("%s of %s from %s: the sheet says %d %s, the bar %d", c.Name, by, bar.First, got.Total, got.Currency.Code, bar.Total)
				}
				checked++
			}
		}
	}
	if checked == 0 {
		t.Error("there is no bar to compare")
	}
}

func TestInsightsListsAStretchThatStartsAfterTodayIsRefused(t *testing.T) {
	t.Parallel()
	h := listsHome(t)
	h.currency(h.alex, "KZT")
	h.with(fakeRates{"2027-04-01": 505.61})
	// The last day of the calendar has none after it, so a walk over the days would never end.
	for _, days := range []model.InsightsSpan{{First: "9999-12-01", Last: "9999-12-31"}, {First: "2027-05-05", Last: "2027-05-09"}} {
		var field *model.FieldError
		if _, err := h.InsightsCategoryBetween(t.Context(), h.alex, days, model.CategoryGroceries); !errors.As(err, &field) || field.Field != "first" {
			t.Errorf("%v: %v", days, err)
		}
	}
}

func TestInsightsListsPurchasesByDayCarryNoPayer(t *testing.T) {
	t.Parallel()
	h := listsHome(t)
	got, err := h.InsightsPlacePurchases(t.Context(), h.alex, model.InsightsWeek, "harbour grill")
	h.must(err)
	if got.Total != 4000 || got.Visits != 2 || got.Category != "Eating out" || len(got.Days) != 2 ||
		got.Days[0].Date != "2027-05-04" || got.Days[0].Total != 1500 || got.Days[1].Total != 2500 {
		t.Fatalf("%+v", got)
	}
	if w := got.Weeks[4]; w.Amount == nil || *w.Amount != 10999 {
		t.Errorf("strip %+v", got.Weeks)
	}
	cat, err := h.InsightsCategoryPurchases(t.Context(), h.alex, model.InsightsWeek, model.CategoryGroceries)
	h.must(err)
	if cat.Name != "Groceries" || cat.Total != 1500 || cat.Icon != "cart" || len(cat.Days) != 1 || len(cat.Days[0].Purchases) != 2 {
		t.Errorf("%+v", cat)
	}
	if _, err := h.InsightsPlacePurchases(t.Context(), h.alex, model.InsightsWeek, "nowhere"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("an unknown place: %v", err)
	}
	for _, field := range []string{`"by"`, `"person"`, `"paid`, `"card`} {
		if strings.Contains(asJSON(t, got)+asJSON(t, cat), field) {
			t.Errorf("a purchase names %s", field)
		}
	}
}

func TestInsightsListsADayShowsItsShareOfTheBudgetAndAnEmptyDayIsEmpty(t *testing.T) {
	t.Parallel()
	h := listsHome(t)
	day, err := h.InsightsDay(t.Context(), h.alex, "2027-05-04")
	h.must(err)
	if day.Total != 1500 || day.Budget == nil || *day.Budget != 5714 || *day.Left != 5714-1500 || day.BudgetExact || !day.Exact {
		t.Errorf("%+v", day)
	}
	empty, err := h.InsightsDay(t.Context(), h.alex, "2027-04-30")
	h.must(err)
	if empty.Purchases == nil || len(empty.Purchases) != 0 || empty.Total != 0 || empty.Left == nil || *empty.Left != 5714 {
		t.Errorf("%+v", empty)
	}
	last, err := h.InsightsDay(t.Context(), h.alex, "2027-05-09")
	if err != nil || len(last.Purchases) != 0 {
		t.Errorf("the last day of the week: %v, %+v", err, last)
	}
	if _, err := h.InsightsDay(t.Context(), h.alex, "2027-05-10"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a day after this week: %v", err)
	}
}

func TestInsightsListsTranslatedAmountsAreNotExactAndFallBackWithoutARate(t *testing.T) {
	t.Parallel()
	h := listsHome(t)
	h.currency(h.sam, "KZT")
	h.with(fakeRates{"2027-04-01": 500})
	top, err := h.Insights(t.Context(), h.sam, model.InsightsWeek)
	h.must(err)
	if top.Exact || top.Currency.Code != "KZT" || top.Categories[0].Amount != 20000 {
		t.Errorf("%v %s %d", top.Exact, top.Currency.Code, top.Categories[0].Amount)
	}
	day, err := h.InsightsDay(t.Context(), h.sam, "2027-05-04")
	h.must(err)
	if day.Exact || day.Total != 7500 || day.Budget == nil || *day.Budget != 28571 {
		t.Errorf("%+v", day)
	}

	h.with(fakeRates{"2027-05-03": 500}) // none for the weeks before
	top, err = h.Insights(t.Context(), h.sam, model.InsightsMonth)
	h.must(err)
	if !top.Exact || top.Currency.Code != "EUR" || top.Categories[0].Amount != 4000 {
		t.Errorf("%v %s %d", top.Exact, top.Currency.Code, top.Categories[0].Amount)
	}
}

func TestInsightsListsADayCountsItsBudgetTheWayTheRingsDo(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, purchaseAt("2027-05-03", "Kestrel Market", "", 2000))
	h.budgets(weeklyFrom("", 40000), weeklyFrom("2027-05-04", 70000))
	monday, err := h.InsightsDay(t.Context(), h.alex, "2027-05-03")
	h.must(err)
	tuesday, err := h.InsightsDay(t.Context(), h.alex, "2027-05-04")
	h.must(err)
	// Monday is a whole week cut to one day; the other six share the new budget.
	if monday.Budget == nil || *monday.Budget != 40000 || !monday.BudgetExact || tuesday.Budget == nil || *tuesday.Budget != 11667 || tuesday.BudgetExact {
		t.Errorf("Monday %v %v, Tuesday %v %v", monday.Budget, monday.BudgetExact, tuesday.Budget, tuesday.BudgetExact)
	}

	// A translated day rounds once, after the rate: the same figure as the ring's.
	k := translated(t, fakeRates{"2027-04-01": 500})
	ring := k.overview(k.sam, model.InsightsWeek)
	day, err := k.InsightsDay(t.Context(), k.sam, "2027-05-03")
	k.must(err)
	if day.Budget == nil || ring.Buckets[0].Budget == nil || *day.Budget != ring.Buckets[0].Budget.Amount {
		t.Errorf("sheet %v, ring %v", day.Budget, ring.Buckets[0].Budget)
	}
}

func TestInsightsListsNeedARateOnlyForTheDaysTheyShow(t *testing.T) {
	t.Parallel()
	h := listsHome(t, purchaseAt("2027-04-01", "Harbour Grill", "", 700), purchaseAt("2027-04-13", "Harbour Grill", "", 700))
	h.currency(h.sam, "KZT")
	h.with(fakeRates{"2027-05-02": 500}) // none for the weeks before last week
	week, err := h.InsightsCategories(t.Context(), h.sam, model.InsightsWeek)
	h.must(err)
	if week.Currency.Code != "KZT" || week.Exact || week.Rate == nil || week.Rate.Why != "" || week.Rate.To.Code != "KZT" {
		t.Fatalf("%s %v %+v", week.Currency.Code, week.Exact, week.Rate)
	}
	for _, c := range week.Categories {
		if c.Trend[len(c.Trend)-1] == nil {
			t.Errorf("the current week has no trend: %+v", c)
		}
		if c.Trend[len(c.Trend)-3] != nil {
			t.Errorf("a week without a rate has a trend: %+v", c.Trend)
		}
	}
	top, err := h.Insights(t.Context(), h.sam, model.InsightsMonth)
	h.must(err)
	if top.Currency.Code != "KZT" || top.Rate == nil {
		t.Fatalf("%s %+v", top.Currency.Code, top.Rate)
	}
	for _, c := range top.Categories {
		if c.Change != nil {
			t.Errorf("%s changes by %d with no rate for the month before", c.Name, *c.Change)
		}
	}
	place, err := h.InsightsPlacePurchases(t.Context(), h.sam, model.InsightsWeek, "harbour grill")
	h.must(err)
	if place.Currency.Code != "KZT" || place.Rate == nil || place.Weeks[0].Amount != nil {
		t.Errorf("%s %+v %+v", place.Currency.Code, place.Rate, place.Weeks[0])
	}
	day, err := h.InsightsDay(t.Context(), h.sam, "2027-05-04")
	h.must(err)
	if day.Rate == nil || day.Rate.To.Code != "KZT" {
		t.Errorf("%+v", day.Rate)
	}
}

func TestInsightsListsAPlaceWithTiedCategoriesTakesTheLowerId(t *testing.T) {
	t.Parallel()
	for range 20 {
		got := dominant(&tally{count: map[int64]int{9: 1, 3: 1, 5: 1}, cats: map[int64]string{9: "Beta", 3: "Same", 5: "Same"}})
		if got != "Same" {
			t.Fatalf("got %s", got)
		}
	}
	for range 20 {
		got := dominant(&tally{count: map[int64]int{9: 1, 3: 1}, cats: map[int64]string{9: "Alpha", 3: "Zed"}})
		if got != "Zed" {
			t.Fatalf("got %s", got)
		}
	}
}

func TestInsightsListsAPurchaseThatNamesNoMerchantIsAPlaceOfItsOwn(t *testing.T) {
	t.Parallel()
	h := listsHome(t, named(bought("2027-05-04", "1111", 333), ""))
	places, err := h.InsightsPlaces(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	var key string
	for _, p := range places.Places {
		if p.Name == "" {
			key = p.Key
		}
	}
	if key == "" {
		t.Fatalf("no place has the unnamed purchase under a key: %+v", places.Places)
	}
	got, err := h.InsightsPlacePurchases(t.Context(), h.alex, model.InsightsWeek, key)
	h.must(err)
	if got.Total != 333 || got.Visits != 1 || got.Name != "" || len(got.Days) != 1 {
		t.Errorf("%+v", got)
	}
	// The key is one no merchant's name can make.
	if key != strings.ToUpper(key) || model.MerchantKey(key) == key {
		t.Errorf("key %q could be a merchant's", key)
	}
}

func TestInsightsListsADayBeforeTheOldestPeriodIsAnEmptyDay(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-04", "1111", 1500))
	h.budgets(weeklyFrom("2027-05-04", 40000))
	day, err := h.InsightsDay(t.Context(), h.alex, "2027-05-03")
	if err != nil || len(day.Purchases) != 0 || day.Total != 0 || day.Budget != nil || day.Left != nil {
		t.Errorf("%+v, %v", day, err)
	}
}

func TestInsightsListsADaySheetIsInTheCurrencyOfTheOverviewItWasTappedFrom(t *testing.T) {
	t.Parallel()
	// Rates from 9 May on: none for the first week of the month.
	h, _ := oneAccount(t, "2027-05-26T11:30:00Z", 100000, bought("2027-05-25", "2222", 4000), bought("2027-05-03", "2222", 1000), bought("2027-04-27", "2222", 700))
	h.weekly(40000)
	h.currency(h.sam, "KZT")
	h.with(fakeRates{"2027-05-09": 500})
	week, month := h.overview(h.sam, model.InsightsWeek), h.overview(h.sam, model.InsightsMonth)
	day, err := h.InsightsDay(t.Context(), h.sam, "2027-05-25")
	h.must(err)
	if day.Currency != week.Currency || week.Currency.Code != "KZT" || month.Currency.Code != "EUR" || day.Total != 20000 {
		t.Errorf("the day is %d in %s, the week in %s, the month in %s", day.Total, day.Currency.Code, week.Currency.Code, month.Currency.Code)
	}
}

func TestInsightsListsChangeEarlyInAPeriodComparesTheSameNumberOfDays(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		rng  model.InsightsRange
		now  string
		days [3]model.Date // this period's first day, the same day of the previous one, and the day after it
	}{
		{model.InsightsWeek, "2027-05-03T11:30:00Z", [3]model.Date{"2027-05-03", "2027-04-26", "2027-04-27"}},
		{model.InsightsMonth, "2027-05-01T11:30:00Z", [3]model.Date{"2027-05-01", "2027-04-01", "2027-04-02"}},
	} {
		t.Run(string(tc.rng), func(t *testing.T) {
			t.Parallel()
			h, _ := oneAccount(t, tc.now, 100000,
				purchaseAt(tc.days[0], "Kestrel Market", "", 1500), purchaseAt(tc.days[1], "Kestrel Market", "", 1000),
				purchaseAt(tc.days[2], "Kestrel Market", "", 9000))
			h.weekly(40000)
			top, err := h.Insights(t.Context(), h.alex, tc.rng)
			h.must(err)
			if len(top.Categories) != 1 || top.Categories[0].Change == nil || *top.Categories[0].Change != 50 {
				t.Errorf("%+v", top.Categories)
			}
		})
	}
}

func TestInsightsListsAChangeLeavesOutWhatIsDatedLaterInTheWeekWhichTheAmountCounts(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000,
		purchaseAt("2027-04-26", "Kestrel Market", "", 1000),
		purchaseAt("2027-05-03", "Kestrel Market", "", 1500),
		purchaseAt("2027-05-06", "Kestrel Market", "", 700),
	)
	h.weekly(40000)
	got := h.overview(h.alex, model.InsightsWeek)
	if len(got.Categories) != 1 || got.Categories[0].Amount != 2200 || got.Total != 2200 || got.Hero.Spent.Amount != 2200 ||
		got.Categories[0].Change == nil || *got.Categories[0].Change != 50 {
		t.Errorf("total %d, hero %+v, %+v", got.Total, got.Hero.Spent, got.Categories)
	}
	list, err := h.InsightsCategoryPurchases(t.Context(), h.alex, model.InsightsWeek, 0)
	h.must(err)
	if list.Total != 2200 || len(list.Days) != 2 || list.Days[0].Purchases[0].ID != h.purchases(h.alex).Purchases[0].ID {
		t.Errorf("%+v", list)
	}
}

func TestInsightsListsAWeekShowsNoChangeAgainstAShorterOne(t *testing.T) {
	t.Parallel()
	// Ten a day. The budget is monthly until a weekly one starts on Wednesday 12 May, which leaves the week
	// before it two days, Monday and Tuesday.
	var daily []model.Entry
	for day := model.Date("2027-04-01"); day <= "2027-05-18"; day = day.AddDays(1) {
		daily = append(daily, bought(day, "1111", 1000))
	}
	h, _ := oneAccount(t, "2027-05-18T11:30:00Z", 100000, daily...)
	h.budgets(
		model.BudgetItem{Budget: model.Budget{Amount: 310000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 1}}},
		model.BudgetItem{First: "2027-05-12", Budget: model.Budget{Amount: 7000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 3}}},
	)
	got := h.overview(h.alex, model.InsightsWeek)
	if got.Period.First != "2027-05-12" || len(got.Categories) != 1 {
		t.Fatalf("period %+v, categories %+v", got.Period, got.Categories)
	}
	if c := got.Categories[0].Change; c != nil {
		t.Errorf("seven days against two give %d%%", *c)
	}
}

func TestInsightsListsShareIsOfTheMoneySpentAndARefundedCategoryHasNone(t *testing.T) {
	t.Parallel()
	back := moneyBack("2027-05-04", "1111", 2000)
	back.Debtor = model.Party{Name: "Bus Co"}
	h := listsHome(t, back) // transport: 300 spent, 2000 back
	cats, err := h.InsightsCategories(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	sum := 0.0
	for _, c := range cats.Categories {
		if c.Amount < 0 {
			if c.Share != nil {
				t.Errorf("%s has a share of %v", c.Name, *c.Share)
			}
			continue
		}
		sum += *c.Share
	}
	if sum < 0.999 || sum > 1.001 {
		t.Errorf("the shares add up to %v", sum)
	}
	places, err := h.InsightsPlaces(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	if last := places.Places[len(places.Places)-1]; last.Amount >= 0 || last.Share != nil || *places.Places[0].Share > 4000.0/5300+0.001 {
		t.Errorf("places: %+v", places.Places)
	}
}

func TestInsightsListsAStripLeavesOutHiddenWeeksAndMarksTheOneSeenInPart(t *testing.T) {
	t.Parallel()
	// Sunday 9 May: a month's look-back begins on 9 April.
	h, _ := oneAccount(t, "2027-05-09T11:30:00Z", 100000,
		purchaseAt("2027-03-30", "Harbour Grill", "", 700),
		purchaseAt("2027-04-10", "Harbour Grill", "", 300),
		purchaseAt("2027-05-03", "Harbour Grill", "", 500),
	)
	h.budgets(monthlyFrom("", 310000))
	h.limit(h.sam, model.LookBackMonth)
	cats, err := h.InsightsCategories(t.Context(), h.sam, model.InsightsWeek)
	h.must(err)
	trend := cats.Categories[0].Trend
	if len(cats.Weeks) != 5 || len(trend) != 5 {
		t.Fatalf("weeks %+v, %d values", cats.Weeks, len(trend))
	}
	for i, w := range cats.Weeks {
		if w.Part != (i == 0) {
			t.Errorf("%s part %v", w.First, w.Part)
		}
	}
	if cats.Weeks[0].First != "2027-04-05" || trend[0] == nil || *trend[0] != 300 {
		t.Errorf("the week seen in part: %+v, %v", cats.Weeks[0], trend[0])
	}
	list, err := h.InsightsCategoryPurchases(t.Context(), h.sam, model.InsightsWeek, 0)
	h.must(err)
	if len(list.Weeks) != 5 || !list.Weeks[0].Part || list.Weeks[0].Amount == nil || *list.Weeks[0].Amount != 300 {
		t.Errorf("sheet %+v", list.Weeks)
	}
	whole, err := h.InsightsCategories(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	if len(whole.Weeks) != 6 || whole.Weeks[0].Part {
		t.Errorf("without a look-back: %+v", whole.Weeks)
	}
	h.limit(h.sam, model.LookBackPeriod)
	only, err := h.InsightsCategories(t.Context(), h.sam, model.InsightsWeek)
	h.must(err)
	if len(only.Weeks) != 0 || len(only.Categories[0].Trend) != 0 {
		t.Errorf("current period only: %+v", only.Weeks)
	}
}

func TestInsightsListsGiveNoPercentageOverATinyFigureAndSayWhatIsNew(t *testing.T) {
	t.Parallel()
	h := listsHome(t, purchaseAt("2027-04-26", "Bus Co", "", 5)) // 0.05 then, 3.00 now
	top, err := h.Insights(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	cats, err := h.InsightsCategories(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	for _, c := range cats.Categories {
		switch c.ID {
		case model.CategoryTransport:
			if c.Change != nil || c.New {
				t.Errorf("from a few cents: %v, new %v", *c.Change, c.New)
			}
		case model.CategoryShopping:
			if c.Change != nil || !c.New {
				t.Errorf("from nothing: %+v", c.InsightsCategory)
			}
		case model.CategoryEatingOut:
			if c.Change == nil || c.New {
				t.Errorf("from 10.00: %+v", c.InsightsCategory)
			}
		}
	}
	want := model.InsightsSpan{First: "2027-04-26", Last: "2027-04-27"}
	if top.Compared == nil || *top.Compared != want || cats.Compared == nil || *cats.Compared != want {
		t.Errorf("compared with %v and %v", top.Compared, cats.Compared)
	}
	h.limit(h.sam, model.LookBackPeriod)
	only, err := h.InsightsCategories(t.Context(), h.sam, model.InsightsWeek)
	h.must(err)
	if only.Compared != nil || only.Categories[0].New {
		t.Errorf("current period only: %+v", only)
	}
}

func TestInsightsListsAWeekTheTrackingStartCutsHasNoValueInAStrip(t *testing.T) {
	t.Parallel()
	week := func(h *home, first model.Date) *model.Cents {
		t.Helper()
		cats, err := h.InsightsCategories(t.Context(), h.alex, model.InsightsWeek)
		h.must(err)
		for i, w := range cats.Weeks {
			if w.First == first {
				return cats.Categories[0].Trend[i]
			}
		}
		t.Fatalf("no week from %s: %+v", first, cats.Weeks)
		return nil
	}
	entries := []model.Entry{bought("2027-03-01", "1111", 100), bought("2027-04-22", "1111", 700), bought("2027-05-03", "1111", 500)}
	weekly, _ := oneAccount(t, tuesday, 100000, entries...)
	weekly.weekly(40000)
	weekly.trackFrom("2027-04-21")
	if got := week(weekly, "2027-04-21"); got != nil {
		t.Errorf("tracked from a Wednesday, that week has %d", *got)
	}
	if got := week(weekly, "2027-04-26"); got == nil {
		t.Error("the whole week after it has no value")
	}
	// Under a monthly budget the weeks are Monday to Sunday, and tracking from a Monday cuts none of them.
	monthly, _ := oneAccount(t, tuesday, 100000, entries...)
	monthly.budgets(monthlyFrom("", 90000))
	monthly.trackFrom("2027-04-19")
	if got := week(monthly, "2027-04-19"); got == nil || *got != 700 {
		t.Errorf("a whole Monday to Sunday week: %v", got)
	}
	// Weeks from Friday, tracked from a Monday, then a month: the Monday to Sunday week reaches past the cut one.
	fridays, _ := oneAccount(t, tuesday, 100000, entries...)
	friday := weeklyFrom("", 40000)
	friday.Day = 5
	fridays.budgets(friday, monthlyFrom("2027-05-01", 90000))
	fridays.trackFrom("2027-04-19")
	if got := week(fridays, "2027-04-19"); got == nil || *got != 700 {
		t.Errorf("a Monday to Sunday week longer than the cut one: %v", got)
	}
	// The first week of tracking, still running, shows what it has.
	first, _ := oneAccount(t, "2027-05-07T11:30:00Z", 100000, bought("2027-03-01", "1111", 100), bought("2027-05-06", "1111", 1600))
	first.weekly(40000)
	first.trackFrom("2027-05-05")
	if got := week(first, "2027-05-05"); got == nil || *got != 1600 {
		t.Errorf("the current week, begun on Wednesday: %v", got)
	}
}
