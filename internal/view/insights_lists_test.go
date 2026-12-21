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
	top, err := h.InsightsTop(t.Context(), h.alex, model.InsightsWeek)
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
	top, err := h.InsightsTop(t.Context(), h.alex, model.InsightsWeek)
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
	top, err := h.InsightsTop(t.Context(), h.alex, model.InsightsMonth)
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
	top, err := h.InsightsTop(t.Context(), h.alex, model.InsightsWeek)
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
	if e.Share < 0.65 || e.Share > 0.66 || len(e.Trend) != 6 {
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
	if cats.Categories[0].Trend[4] != nil || cats.Categories[0].Trend[5] == nil {
		t.Errorf("trend %v", cats.Categories[0].Trend)
	}
	_, err = h.InsightsDay(t.Context(), h.sam, "2027-03-02")
	var beyond *OutOfReachError
	if !errors.As(err, &beyond) {
		t.Errorf("a day before the look-back: %v", err)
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
	if _, err := h.InsightsDay(t.Context(), h.alex, "2027-05-06"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a day to come: %v", err)
	}
}

func TestInsightsListsTranslatedAmountsAreNotExactAndFallBackWithoutARate(t *testing.T) {
	t.Parallel()
	h := listsHome(t)
	h.currency(h.sam, "KZT")
	h.with(fakeRates{"2027-04-01": 500})
	top, err := h.InsightsTop(t.Context(), h.sam, model.InsightsWeek)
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
	top, err = h.InsightsTop(t.Context(), h.sam, model.InsightsWeek)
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
	if monday.Budget == nil || *monday.Budget != 5714 || monday.BudgetExact || tuesday.Budget == nil || *tuesday.Budget != 10000 || !tuesday.BudgetExact {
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
	top, err := h.InsightsTop(t.Context(), h.sam, model.InsightsMonth)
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
