package view

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestTranslatedRowsAddUpToTheTotalTranslatedOnce(t *testing.T) {
	t.Parallel()
	// Three amounts of 1.50 at a rate of one tenge a euro: each reads 2 ₸, all together 4.50, which reads 5 ₸.
	h, _ := oneAccount(t, tuesday, 100000,
		purchaseAt("2027-05-03", "Kestrel Market", "", 150),
		purchaseAt("2027-05-03", "Harbour Grill", "", 150),
		purchaseAt("2027-05-04", "Bus Co", "", 150),
	)
	h.weekly(40000)
	for merchant, category := range map[string]int64{"Kestrel Market": model.CategoryGroceries,
		"Harbour Grill": model.CategoryEatingOut, "Bus Co": model.CategoryTransport} {
		h.spendIn(merchant, category)
	}
	h.currency(h.alex, "KZT")
	h.with(fakeRates{"2027-04-01": 1})
	const want = model.Cents(5)
	ctx, week := t.Context(), Range{From: "2027-05-03", To: "2027-05-09"}

	adds := func(what string, total model.Cents, rows ...model.Cents) {
		t.Helper()
		var sum model.Cents
		for _, r := range rows {
			sum += r
		}
		if total != want || sum != want {
			t.Errorf("%s: total %d, its rows %v, want %d", what, total, rows, want)
		}
	}
	home := h.period(h.alex, 0)
	if home.Period.Spent != want {
		t.Fatalf("home says %d", home.Period.Spent)
	}

	cats, err := h.InsightsCategories(ctx, h.alex, model.InsightsWeek)
	h.must(err)
	var rows []model.Cents
	for _, c := range cats.Categories {
		rows = append(rows, c.Amount)
		last := c.Trend[len(c.Trend)-1]
		list, err := h.InsightsCategoryPurchases(ctx, h.alex, model.InsightsWeek, c.ID)
		h.must(err)
		bar := list.Weeks[len(list.Weeks)-1].Amount
		if list.Total != c.Amount || last == nil || *last != c.Amount || bar == nil || *bar != c.Amount {
			t.Errorf("%s: row %d, its sheet %d, the week's values %v and %v", c.Name, c.Amount, list.Total, last, bar)
		}
		if got := list.Days[0].Purchases[0].Amount; got != 2 {
			t.Errorf("a purchase of 1.50 reads %d", got)
		}
	}
	adds("categories", cats.Total, rows...)

	places, err := h.InsightsPlaces(ctx, h.alex, model.InsightsWeek)
	h.must(err)
	rows = nil
	for _, p := range places.Places {
		rows = append(rows, p.Amount)
	}
	adds("places", places.Total, rows...)

	found, err := h.Search(ctx, h.alex, model.SearchQuery{})
	h.must(err)
	rows = nil
	for _, p := range found.Persons {
		rows = append(rows, p.Total)
	}
	adds("search", found.Total, rows...)

	for _, by := range []Grouping{ByCategory, ByMerchant, ByWeek, ByMonth, ByPeriod} {
		sum, err := h.Totals(ctx, h.alex, by, week, &week)
		h.must(err)
		rows = nil
		var other []model.Cents
		for _, g := range sum.Groups {
			rows, other = append(rows, g.Total), append(other, g.Other.Total)
		}
		adds("totals by "+string(by), sum.Total, rows...)
		adds("compared totals by "+string(by), sum.Other.Total, other...)
	}

	summary, err := h.CategorySummary(ctx, h.alex, week.From, week.To)
	h.must(err)
	rows = []model.Cents{summary.Uncategorised.Total}
	for _, c := range summary.Categories {
		rows = append(rows, c.Total)
	}
	adds("category summary", summary.Shown, rows...)

	shops, err := h.MerchantSummary(ctx, h.alex, week.From, week.To)
	h.must(err)
	rows = nil
	for _, m := range shops.Merchants {
		rows = append(rows, m.Total)
	}
	adds("merchant summary", shops.Shown, rows...)

	// The trends' categories are compared only where there is an earlier week.
	h, _ = oneAccount(t, tuesday, 100000,
		purchaseAt("2027-04-26", "Bus Co", "", 100),
		purchaseAt("2027-05-03", "Kestrel Market", "", 150),
		purchaseAt("2027-05-03", "Harbour Grill", "", 150),
		purchaseAt("2027-05-04", "Bus Co", "", 150),
	)
	h.weekly(40000)
	for merchant, category := range map[string]int64{"Kestrel Market": model.CategoryGroceries,
		"Harbour Grill": model.CategoryEatingOut, "Bus Co": model.CategoryTransport} {
		h.spendIn(merchant, category)
	}
	h.currency(h.alex, "KZT")
	h.with(fakeRates{"2027-04-01": 1})
	trend := h.trends(h.alex, model.TrendWeek, 0)
	bar := trend.Bars[len(trend.Bars)-1]
	rows = nil
	for _, d := range bar.Compare.Top {
		rows = append(rows, d.Total)
	}
	adds("trends", bar.Total, rows...)
}
