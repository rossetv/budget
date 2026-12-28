package view

import (
	"errors"
	"math/big"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// shopped is a household on Tuesday 4 May 2027 with purchases of every kind of category, and one from January
// that Sam, with a month's look-back, may not see.
func shopped(t *testing.T) *home {
	t.Helper()
	h, _ := oneAccount(t, tuesday, 100000,
		purchaseAt("2027-05-03", "Kestrel Market", "5411", 500),
		purchaseAt("2027-05-02", "Kestrel Market", "5411", 700),
		purchaseAt("2027-04-26", "Tidewater Cafe", "5812", 1200),
		purchaseAt("2027-04-10", "Plain Shop", "", 900),
		purchaseAt("2027-04-12", "Mystery Co", "", 250),
		purchaseAt("2027-01-10", "Kestrel Market", "5411", 5000),
		purchaseAt("2027-01-11", "Ancient Ltd", "", 100),
	)
	for _, c := range []struct {
		merchant, date string
		category       int64
	}{
		{"Kestrel Market", "2027-05-03", model.CategoryGroceries},
		{"Kestrel Market", "2027-01-10", model.CategoryGroceries},
		{"Kestrel Market", "2027-05-02", model.CategoryEatingOut},
		{"Tidewater Cafe", "2027-04-26", model.CategoryEatingOut},
		{"Plain Shop", "2027-04-10", model.CategoryShopping},
	} {
		for _, p := range h.purchases(h.alex).Purchases {
			if p.Merchant == c.merchant && string(p.Date) == c.date {
				h.must(h.store.SetPurchaseCategory(t.Context(), p.ID, c.category))
			}
		}
	}
	h.must(h.store.RenameMerchant(t.Context(), "Plain Shop", "The shop"))
	return h
}

func TestNothingOlderThanTheLookBackShowsInAnyAnalysis(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	ctx := t.Context()

	cats, err := h.CategorySummary(ctx, h.sam, "", "")
	h.must(err)
	count := cats.Uncategorised.Count
	for _, c := range cats.Categories {
		count += c.Count
	}
	page, err := h.Find(ctx, h.sam, Filter{}, 0)
	h.must(err)
	merchants, err := h.MerchantSummary(ctx, h.sam, "", "")
	h.must(err)
	totals, err := h.Totals(ctx, h.sam, ByMonth, Range{}, nil)
	h.must(err)
	if count != 5 || page.Total != 5 || len(totals.Groups) != 2 || totals.Count != 5 {
		t.Errorf("Sam sees %d by category, %d found, %d months with %d", count, page.Total, len(totals.Groups), totals.Count)
	}
	for _, m := range merchants.Merchants {
		if m.Key == "ancient ltd" || m.Key == "kestrel market" && m.Count != 2 {
			t.Errorf("Sam sees %+v", m)
		}
	}
	if page.Since == "" || page.Since != cats.Since {
		t.Errorf("since is %q and %q", page.Since, cats.Since)
	}
	for _, name := range []string{"Ancient Ltd", "Kestrel Market"} {
		_, sam, err := h.ResolveMerchant(ctx, h.sam, name)
		h.must(err)
		_, alex, err := h.ResolveMerchant(ctx, h.alex, name)
		h.must(err)
		if want := name == "Kestrel Market"; sam != want || !alex {
			t.Errorf("%s seen by Sam %v, by Alex %v", name, sam, alex)
		}
	}
	if old, err := h.MerchantPurchases(ctx, h.sam, "ancient ltd"); err != nil || old.Total != 0 {
		t.Errorf("Sam's list of an old merchant: %+v, %v", old, err)
	}
}

func TestNothingBeforeTheTrackingStartShowsInAnyAnalysis(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.trackFrom("2027-04-20")
	page, err := h.Find(t.Context(), h.alex, Filter{}, 0)
	h.must(err)
	totals, err := h.Totals(t.Context(), h.alex, ByMerchant, Range{}, nil)
	h.must(err)
	_, seen, err := h.ResolveMerchant(t.Context(), h.alex, "Mystery Co")
	h.must(err)
	if page.Total != 3 || totals.Count != 3 || seen || page.TrackFrom != "2027-04-20" {
		t.Errorf("found %d, totals %d, seen %v, from %q", page.Total, totals.Count, seen, page.TrackFrom)
	}
}

func TestACategorySummaryCountsEachPurchaseUnderTheCategoryItShows(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	got, err := h.CategorySummary(t.Context(), h.alex, "2027-04-01", "")
	h.must(err)
	by := map[int64]CategoryRow{}
	for _, c := range got.Categories {
		by[c.ID] = c
	}
	if g := by[model.CategoryGroceries]; g.Count != 1 || g.Total != 500 || g.Name != "Groceries" || g.Icon == "" {
		t.Errorf("groceries %+v", g)
	}
	if e := by[model.CategoryEatingOut]; e.Count != 2 || e.Total != 1900 {
		t.Errorf("eating out, one by the bank's code and one chosen %+v", e)
	}
	if s := by[model.CategoryShopping]; s.Count != 1 || s.Total != 900 {
		t.Errorf("shopping, by the merchant's default %+v", s)
	}
	if got.Uncategorised.Count != 1 || got.Uncategorised.Total != 250 || got.Uncategorised.ID != 0 {
		t.Errorf("uncategorised %+v", got.Uncategorised)
	}
}

func TestFiltersCombineAndUncategorisedLeavesOutAMerchantsDefault(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	ten, nine := model.Cents(1000), model.Cents(900)
	for _, c := range []struct {
		name string
		f    Filter
		want []string // by merchant, newest first
	}{
		{"none", Filter{From: "2027-04-01"}, []string{"Kestrel Market", "Kestrel Market", "Tidewater Cafe", "Mystery Co", "Plain Shop"}},
		{"uncategorised leaves the merchant's default out", Filter{Uncategorised: true, From: "2027-04-01"}, []string{"Mystery Co"}},
		{"a category", Filter{CategoryID: model.CategoryEatingOut}, []string{"Kestrel Market", "Tidewater Cafe"}},
		{"a merchant, whatever the case", Filter{Merchant: " KESTREL  market ", From: "2027-04-01"}, []string{"Kestrel Market", "Kestrel Market"}},
		{"text in the custom name", Filter{Text: "THE SHOP"}, []string{"Plain Shop"}},
		{"text in the merchant", Filter{Text: "cafe"}, []string{"Tidewater Cafe"}},
		{"a day range", Filter{From: "2027-04-12", To: "2027-04-26"}, []string{"Tidewater Cafe", "Mystery Co"}},
		{"amounts at the edges", Filter{From: "2027-04-01", Min: &nine, Max: &ten}, []string{"Plain Shop"}},
		// The two are 3 May and January; the 2 May one was chosen as eating out.
		{"a category and a merchant", Filter{CategoryID: model.CategoryGroceries, Merchant: "kestrel market"}, []string{"Kestrel Market", "Kestrel Market"}},
		{"a category and uncategorised cannot both hold", Filter{CategoryID: model.CategoryGroceries, Uncategorised: true}, nil},
	} {
		got, err := h.Find(t.Context(), h.alex, c.f, 0)
		h.must(err)
		var names []string
		for _, p := range got.Purchases {
			names = append(names, p.Merchant)
		}
		if !slices.Equal(names, c.want) || got.Total != len(c.want) || got.More {
			t.Errorf("%s: got %v of %d", c.name, names, got.Total)
		}
	}
}

func TestEachPurchaseSaysWhoSetItsCategory(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	got, err := h.Find(t.Context(), h.alex, Filter{From: "2027-04-01"}, 0)
	h.must(err)
	for _, p := range got.Purchases {
		want := SourcePerson
		if p.Merchant == "Mystery Co" {
			want = SourceNone
		}
		if p.Source != want {
			t.Errorf("%s on %s came from %q, want %q", p.Merchant, p.Date, p.Source, want)
		}
	}
}

func TestPagingReachesEveryPurchaseOnce(t *testing.T) {
	t.Parallel()
	var entries []model.Entry
	for day, n := model.Date("2026-09-01"), 0; n < 230; day, n = day.AddDays(1), n+1 {
		entries = append(entries, bought(day, "1111", model.Cents(100+n)))
	}
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	seen := map[string]bool{}
	var last PurchasePage
	for offset, pages := 0, 0; ; pages++ {
		page, err := h.Find(t.Context(), h.alex, Filter{}, offset)
		h.must(err)
		for _, p := range page.Purchases {
			seen[p.ID] = true
		}
		last = page
		if !page.More {
			if pages != 2 || len(page.Purchases) != 30 {
				t.Errorf("last page %d holds %d", pages, len(page.Purchases))
			}
			break
		}
		if len(page.Purchases) != PageSize || pages > 3 {
			t.Fatalf("page %d holds %d", pages, len(page.Purchases))
		}
		offset += len(page.Purchases)
	}
	if len(seen) != 230 || last.Total != 230 {
		t.Errorf("reached %d of %d", len(seen), last.Total)
	}
	if past, err := h.Find(t.Context(), h.alex, Filter{}, 1000); err != nil || len(past.Purchases) != 0 || past.More || past.Total != 230 {
		t.Errorf("past the end: %+v, %v", past, err)
	}
}

func TestMerchantSummaryGivesTheCustomNameAndDefaultCategory(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	got, err := h.MerchantSummary(t.Context(), h.alex, "2027-04-01", "")
	h.must(err)
	if len(got.Merchants) != 4 || got.Merchants[0].Key != "kestrel market" || got.Merchants[0].Count != 2 || got.Merchants[0].Total != 1200 {
		t.Fatalf("got %+v", got.Merchants)
	}
	i := slices.IndexFunc(got.Merchants, func(m MerchantRow) bool { return m.Merchant == "Plain Shop" })
	if m := got.Merchants[i]; m.Custom != "The shop" || m.CategoryID != model.CategoryShopping || m.Category != "Shopping" || m.Key != "plain shop" {
		t.Errorf("got %+v", m)
	}
}

func TestTotalsByABudgetPeriodAgreeWithThePage(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.weekly(40000)
	got, err := h.Totals(t.Context(), h.alex, ByPeriod, Range{From: "2027-04-01"}, nil)
	h.must(err)
	if got.Other != nil || len(got.Groups) != 4 {
		t.Fatalf("groups %+v", got.Groups)
	}
	for _, g := range got.Groups {
		var ago int
		for ago = 0; h.period(h.alex, ago).Period.First != model.Date(g.Key); ago++ {
		}
		if spent := h.period(h.alex, ago).Period.Spent; spent != g.Total {
			t.Errorf("period of %s: page says %d, totals %d", g.Key, spent, g.Total)
		}
	}
}

func TestTotalsGroupByWeekMonthCategoryAndMerchant(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	r := Range{From: "2027-04-01"}
	keys := func(by Grouping) []string {
		got, err := h.Totals(t.Context(), h.alex, by, r, nil)
		h.must(err)
		var out []string
		for _, g := range got.Groups {
			out = append(out, g.Key)
		}
		return out
	}
	for by, want := range map[Grouping][]string{
		ByMonth:    {"2027-04", "2027-05"},
		ByWeek:     {"2027-W14", "2027-W15", "2027-W17", "2027-W18"},
		ByCategory: {"2", "4", "1", "0"},
		ByMerchant: {"kestrel market", "tidewater cafe", "plain shop", "mystery co"},
	} {
		if got := keys(by); !slices.Equal(got, want) {
			t.Errorf("by %s: %v, want %v", by, got, want)
		}
	}
	if _, err := h.Totals(t.Context(), h.alex, "year", r, nil); err == nil {
		t.Error("an unknown grouping is accepted")
	}
}

func TestTotalsCompareTwoRangesGroupByGroup(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	got, err := h.Totals(t.Context(), h.alex, ByMerchant, Range{From: "2027-05-01"}, &Range{From: "2027-04-01", To: "2027-04-30"})
	h.must(err)
	if got.Total != 1200 || got.Other.Total != 2350 || got.Diff != -1150 {
		t.Errorf("overall %+v %+v %d", got.Slot, got.Other, got.Diff)
	}
	by := map[string]Group{}
	for _, g := range got.Groups {
		by[g.Key] = g
	}
	if k := by["kestrel market"]; k.Total != 1200 || k.Other.Total != 0 || k.Diff != 1200 {
		t.Errorf("kestrel %+v", k)
	}
	if k := by["tidewater cafe"]; k.Total != 0 || k.Other.Total != 1200 || k.Diff != -1200 || k.Other.Count != 1 {
		t.Errorf("tidewater %+v", k)
	}
}

func TestAComparisonStaysInOneCurrencyWhenOnlyOneRangeHasARate(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000,
		bought("2027-05-03", "2222", 1000),
		bought("2027-04-20", "2222", 400),
	)
	h.currency(h.sam, "KZT")
	// The rate stands for the last day of a finished week, so the week of 20 April has none.
	h.with(fakeRates{"2027-05-02": 500})
	now, then := Range{From: "2027-05-01"}, Range{From: "2027-04-19", To: "2027-04-25"}

	alone, err := h.Totals(t.Context(), h.sam, ByMonth, now, nil)
	h.must(err)
	if alone.Currency.Code != "KZT" || alone.NoRate != nil || alone.Total != 5000 {
		t.Fatalf("alone: %+v total %d", alone.Currency, alone.Total)
	}
	both, err := h.Totals(t.Context(), h.sam, ByMonth, now, &then)
	h.must(err)
	if both.Currency.Code != "EUR" || both.NoRate == nil || both.NoRate.Why == "" || both.Total != 1000 || both.Other.Total != 400 || both.Diff != 600 {
		t.Errorf("together: %s %+v total %d other %d", both.Currency.Code, both.NoRate, both.Total, both.Other.Total)
	}
}

func TestAMerchantTheBankOnlyNamedAsTheHouseholdIsSeenByTheNameItShows(t *testing.T) {
	t.Parallel()
	back := bought("2027-05-03", "2222", 1500)
	back.Creditor.Name = holder
	back.Text = []string{"Kestrel Returns"}
	h, _ := oneAccount(t, tuesday, 100000, back)
	for merchant, want := range map[string]bool{"Kestrel Returns": true, holder: false} {
		if _, seen, err := h.ResolveMerchant(t.Context(), h.alex, merchant); err != nil || seen != want {
			t.Errorf("%q seen %v, want %v (%v)", merchant, seen, want, err)
		}
	}
}

func TestAnEmptyResultInAChosenCurrencySaysWhyNothingWasTranslated(t *testing.T) {
	t.Parallel()
	h := translated(t, fakeRates{})
	page, err := h.Find(t.Context(), h.sam, Filter{From: "2026-01-01", To: "2026-01-02"}, 0)
	h.must(err)
	if len(page.Purchases) != 0 || page.Currency.Code != "EUR" || page.NoRate == nil || page.NoRate.Why == "" {
		t.Errorf("%s, no rate %+v", page.Currency.Code, page.NoRate)
	}
}

func TestTotalsByPeriodInAChosenCurrencyMatchThePageToTheCent(t *testing.T) {
	t.Parallel()
	// Three small purchases that round up one by one, but not when the period's sum is translated once.
	h, _ := oneAccount(t, tuesday, 100000,
		bought("2027-05-03", "2222", 1),
		bought("2027-05-03", "3333", 1),
		bought("2027-04-26", "2222", 1),
		bought("2027-04-26", "3333", 1),
		bought("2027-04-26", "4444", 1),
	)
	h.weekly(40000)
	h.currency(h.sam, "KZT")
	h.with(fakeRates{"2027-04-01": 150})
	got, err := h.Totals(t.Context(), h.sam, ByPeriod, Range{From: "2027-04-01"}, nil)
	h.must(err)
	var sum model.Cents
	for _, g := range got.Groups {
		var ago int
		for ago = 0; h.period(h.sam, ago).Period.First != model.Date(g.Key); ago++ {
		}
		if spent := h.period(h.sam, ago).Period.Spent; spent != g.Total {
			t.Errorf("period of %s: page says %d, totals %d", g.Key, spent, g.Total)
		}
		sum += g.Total
	}
	if got.Total != sum {
		t.Errorf("the total %d is not the periods' %d", got.Total, sum)
	}
}

func TestTotalsByPeriodOfAThousandsOfPurchasesAreQuick(t *testing.T) {
	t.Parallel()
	var entries []model.Entry
	for i := range 4000 {
		day := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i%360)
		e := bought(model.Date(day.Format(time.DateOnly)), "2222", model.Cents(100+i))
		e.Reference += strconv.Itoa(i)
		entries = append(entries, e)
	}
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	h.weekly(40000)
	start := time.Now()
	_, err := h.Totals(t.Context(), h.alex, ByPeriod, Range{From: "2026-01-01"}, nil)
	h.must(err)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("took %s", took)
	}
}

func TestFindAllGivesEveryMatchInOnePage(t *testing.T) {
	t.Parallel()
	var entries []model.Entry
	for day, n := model.Date("2026-09-01"), 0; n < 230; day, n = day.AddDays(1), n+1 {
		entries = append(entries, bought(day, "1111", model.Cents(100+n)))
	}
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	got, err := h.FindAll(t.Context(), h.alex, Filter{})
	h.must(err)
	if len(got.Purchases) != 230 || got.Total != 230 || got.More {
		t.Errorf("%d listed of %d, more %v", len(got.Purchases), got.Total, got.More)
	}
}

func TestPurchasesByIDGiveEachOrNothingForOneOutOfReachOrUnknown(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	var recent, old string
	for _, p := range h.purchases(h.alex).Purchases {
		switch p.Date {
		case "2027-05-03":
			recent = p.ID
		case "2027-01-10":
			old = p.ID
		}
	}
	ids := []string{old, "nope", recent}
	check := func(who model.Person, want []bool) {
		t.Helper()
		got, err := h.PurchasesByID(t.Context(), who, ids)
		h.must(err)
		for i, l := range got {
			if l.ID != ids[i] || (l.Found != nil) != want[i] {
				t.Errorf("%s: %+v", ids[i], l)
			}
		}
	}
	check(h.alex, []bool{true, false, true})
	check(h.sam, []bool{false, false, true})
}

func TestTotalsByTimeKeepTheNewestGroupsAndSayWhichEndWasCut(t *testing.T) {
	t.Parallel()
	var entries []model.Entry
	for day, n := model.Date("2023-01-02"), 0; n < MaxTimeGroups+10; day, n = day.AddDays(7), n+1 {
		entries = append(entries, bought(day, "1111", 100))
	}
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	got, err := h.Totals(t.Context(), h.alex, ByWeek, Range{}, nil)
	h.must(err)
	if len(got.Groups) != MaxTimeGroups || got.AllGroups != MaxTimeGroups+10 || got.Cut != "older" || got.Count != MaxTimeGroups+10 {
		t.Fatalf("%d groups of %d, cut %q, count %d", len(got.Groups), got.AllGroups, got.Cut, got.Count)
	}
	if last := got.Groups[len(got.Groups)-1].Key; last != "2027-W01" {
		t.Errorf("newest group is %s", last)
	}
}

func TestMerchantSummaryFromAnOffsetPagesAllMerchants(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	got, err := h.MerchantSummaryFrom(t.Context(), h.alex, "2027-04-01", "", 3)
	h.must(err)
	if got.Total != 4 || len(got.Merchants) != 1 || got.Merchants[0].Key != "mystery co" {
		t.Errorf("%d in all, then %+v", got.Total, got.Merchants)
	}
	if past, err := h.MerchantSummaryFrom(t.Context(), h.alex, "2027-04-01", "", 9); err != nil || len(past.Merchants) != 0 || past.Total != 4 {
		t.Errorf("past the end: %+v, %v", past, err)
	}
}

func TestAnEmptyFirstRangeStillCarriesTheRateOfItsComparison(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-03", "2222", 1000))
	h.currency(h.sam, "KZT")
	h.with(fakeRates{"2027-05-02": 500})

	sum, err := h.Totals(t.Context(), h.sam, ByMonth, Range{From: "2027-04-12", To: "2027-04-14"}, &Range{From: "2027-05-01"})
	h.must(err)
	if sum.Currency.Code != "KZT" || sum.Rate == nil || sum.Rate.Rate != 500 || sum.Shown != 0 || sum.Account != 0 || sum.Other == nil || sum.Other.Total != 5000 {
		t.Errorf("%s, rate %+v, shown %d, account %d, other %+v", sum.Currency.Code, sum.Rate, sum.Shown, sum.Account, sum.Other)
	}
}

func TestAFilterByMerchantTakesTheCustomNameToo(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	find := func(name string) ([]string, error) {
		got, err := h.Find(t.Context(), h.alex, Filter{Merchant: name, From: "2027-04-01"}, 0)
		var names []string
		for _, p := range got.Purchases {
			names = append(names, p.Merchant)
		}
		return names, err
	}
	if got, err := find(" THE  shop "); err != nil || !slices.Equal(got, []string{"Plain Shop"}) {
		t.Errorf("by the custom name: %v %v", got, err)
	}

	// Another shop given the same name makes it ambiguous, and a person is told so, not shown a guess.
	h.must(h.store.RenameMerchant(t.Context(), "Mystery Co", "The shop"))
	var bad *model.FieldError
	if _, err := find("the shop"); !errors.As(err, &bad) || bad.Field != "merchant" {
		t.Errorf("an ambiguous custom name gave %v", err)
	}

	// A custom name that is another shop's bank name does not take that shop's place.
	h.must(h.store.RenameMerchant(t.Context(), "Mystery Co", "Tidewater Cafe"))
	if got, err := find("tidewater cafe"); err != nil || !slices.Equal(got, []string{"Tidewater Cafe"}) {
		t.Errorf("a bank name beside a custom one: %v %v", got, err)
	}
}

func TestResolvingAMerchantGivesTheBanksKeyForEitherName(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	for name, want := range map[string]struct {
		key  string
		seen bool
	}{"PLAIN shop": {"plain shop", true}, "the shop": {"plain shop", true}, "Nowhere": {"", false}, "Ancient Ltd": {"", false}} {
		key, seen, err := h.ResolveMerchant(t.Context(), h.sam, name)
		if err != nil || key != want.key || seen != want.seen {
			t.Errorf("%q: %q %v %v", name, key, seen, err)
		}
	}
}

func TestTypedAmountReadsSeparators(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"11,175", "11175", true},
		{"1,234", "1234", true},
		{"1.234", "1234", true},
		{"1.234,56", "1234.56", true},
		{"1,234.56", "1234.56", true},
		{"1,234,567", "1234567", true},
		{"12,5", "12.5", true},
		{"12.50", "12.5", true},
		{"0,125", "0.125", true},
		{"€ 7", "7", true},
		{"1,2,3x", "", false},
	} {
		got, ok := typedAmount(c.in)
		if ok != c.ok || ok && got.Cmp(mustRat(c.want)) != 0 {
			t.Errorf("typedAmount(%q) = %v, %v; want %s, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func mustRat(s string) *big.Rat {
	r, _ := new(big.Rat).SetString(s)
	return r
}

func TestTypedAmountInAThreeDecimalCurrencyAlsoReadsTheMarkAsDecimal(t *testing.T) {
	t.Parallel()
	p := model.Purchase{Amount: 12345}
	for _, c := range []struct {
		decimals int
		text     string
		want     bool
	}{
		{3, "12.345", true},
		{3, "12,345", true},
		{3, "12345", false},
		{2, "12.345", false},
		{2, "123,45", true},
	} {
		f := Filter{Text: c.text, shownDecimals: c.decimals}
		if got := f.amountIs(p); got != c.want {
			t.Errorf("%d decimals, %q: got %v, want %v", c.decimals, c.text, got, c.want)
		}
	}
}

func TestSearchingForAWholeNumberFindsAmountsNearIt(t *testing.T) {
	t.Parallel()
	of := func(cents model.Cents) model.Purchase { return model.Purchase{Name: "Plain Shop", Amount: cents} }
	paid := model.Cents(1699)
	tenge := model.Purchase{Name: "Plain Shop", Amount: 849500, Paid: &paid}
	hidden := model.Purchase{Name: "The Corner", Merchant: "KIOSK 45", BankText: "REF 4512", Amount: 999900}
	for _, c := range []struct {
		text string
		p    model.Purchase
		want bool
	}{
		{"31", of(3150), true},
		{"31", of(3200), true},
		{"31", of(3201), false},
		{"35", of(3485), true},
		{"3000", of(303000), true},
		{"3000", of(303001), false},
		{"31", of(-3150), true},
		{"31.5", of(3150), true},
		{"31.00", of(3150), false},
		{"31,49", of(3150), false},
		{"8500", tenge, true},
		{"8,495", tenge, true},
		{"17", tenge, true},
		{"17.00", tenge, false},
		{"1,234", of(123450), true},
		{"1.234", of(123450), true},
		{"1.234", of(123), false},
		{"0", of(50), true},
		{"0", of(150), false},
		{"24", model.Purchase{Name: "Shop 24", Amount: 999900}, true},
		{"45", model.Purchase{Name: "Plain Shop", Note: "table 45", Amount: 999900}, true},
		{"45", model.Purchase{Merchant: "Kiosk 45", Amount: 999900}, true},
		{"45", hidden, false},
		{"45.12", hidden, false},
		{"ref", hidden, true},
		{"kiosk", hidden, true},
	} {
		f := Filter{Text: c.text, shownDecimals: 2, ownDecimals: 2}
		if got := f.matches(c.p); got != c.want {
			t.Errorf("%q of %q %d: got %v, want %v", c.text, c.p.Name, c.p.Amount, got, c.want)
		}
	}
}
