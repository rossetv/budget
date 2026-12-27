package view

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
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
	// Equal rows are settled in one order, so a category reads the same wherever it is listed.
	listed := map[string]model.Cents{}
	for _, c := range cats.Categories {
		listed[c.Name] = c.Amount
	}
	totalled, err := h.Totals(ctx, h.alex, ByCategory, week, nil)
	h.must(err)
	for _, g := range totalled.Groups {
		if g.Total != listed[g.Label] {
			t.Errorf("%s: %d in the list, %d in the totals", g.Label, listed[g.Label], g.Total)
		}
	}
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
		if c.Total != listed[c.Name] {
			t.Errorf("%s: %d in the list, %d in the summary", c.Name, listed[c.Name], c.Total)
		}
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

func TestARowByTimeReadsItsOwnAmountWhateverTheRowsAddUpTo(t *testing.T) {
	t.Parallel()
	// Three weeks of 1.50 each, spent and received, at one tenge a euro: each reads 2 ₸, all together 5 ₸.
	var entries []model.Entry
	for _, day := range []model.Date{"2027-04-19", "2027-04-26", "2027-05-03"} {
		in := purchaseAt(day, "Employer", "", 150)
		in.Credit, in.Kind, in.Card = true, model.EntryTransfer, model.Card{}
		entries = append(entries, purchaseAt(day, "Kestrel Market", "", 150), in)
	}
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	h.weekly(40000)
	h.currency(h.alex, "KZT")
	h.with(oneRate(1))
	all := Range{From: "2027-04-19", To: "2027-05-09"}
	own := func(what string, total model.Cents, rows []Group) {
		t.Helper()
		if total != 5 || len(rows) == 0 {
			t.Errorf("%s: total %d of %d rows", what, total, len(rows))
		}
		for _, g := range rows {
			if g.Total != 2 || g.Other != nil && g.Other.Total != 2 {
				t.Errorf("%s: %s reads %d, compared %+v", what, g.Key, g.Total, g.Other)
			}
		}
	}
	for _, by := range []Grouping{ByWeek, ByPeriod} {
		sum, err := h.Totals(t.Context(), h.alex, by, all, &all)
		h.must(err)
		own(string(by), sum.Total, sum.Groups)
	}
	in, err := h.IncomeTotals(t.Context(), h.alex, all.From, all.To)
	h.must(err)
	own("income", in.Total, in.Periods)
}

// oneRate is a rate of every currency for every day.
type oneRate float64

func (r oneRate) Wake() {}

func (r oneRate) Rate(_ context.Context, _, _ string, day model.Date) (model.Rate, error) {
	return model.Rate{Value: float64(r), Day: day}, nil
}

func TestNoTranslatedRowMovesByMoreThanOneUnitAndAMonthHasOneTotal(t *testing.T) {
	t.Parallel()
	categories := []int64{model.CategoryGroceries, model.CategoryEatingOut, model.CategoryTransport}
	for _, to := range []struct {
		code string
		rate float64
		unit float64 // the shown currency's smallest, per cent of the account's: tenge are shown whole
	}{{"KZT", 581.37, 5.8137}, {"GBP", 0.8537, 0.8537}} {
		for seed := range uint64(6) {
			t.Run(fmt.Sprintf("%s %d", to.code, seed), func(t *testing.T) {
				t.Parallel()
				random := rand.New(rand.NewPCG(seed, 1))
				shops := map[string]model.Cents{} // what each took in May, in the account's cents
				entries := []model.Entry{purchaseAt("2027-04-20", "Shop 00", "", 100), purchaseAt("2027-05-03", "Landlord", "", 81426)}
				shops["Landlord"] = 81426
				for i := range 45 {
					shop, amount := fmt.Sprintf("Shop %02d", i), model.Cents(1+random.IntN(4000))
					shops[shop] = amount
					entries = append(entries, purchaseAt(model.Date("2027-05-03").AddDays(random.IntN(24)), shop, "", amount))
				}
				h, _ := oneAccount(t, "2027-05-26T11:30:00Z", 100000, entries...)
				h.weekly(40000)
				of := map[string]model.Cents{} // by category
				names := map[int64]string{model.CategoryGroceries: "Groceries", model.CategoryEatingOut: "Eating out", model.CategoryTransport: "Transport"}
				var month model.Cents
				i := 0
				for _, p := range h.purchases(h.alex).Purchases {
					if p.Date < "2027-05-01" {
						continue
					}
					id := categories[i%len(categories)]
					i++
					h.must(h.store.SetPurchaseCategory(t.Context(), p.ID, id))
					of[names[id]] += shops[p.Merchant]
					month += shops[p.Merchant]
				}
				h.currency(h.alex, to.code)
				h.with(oneRate(to.rate))
				own := func(a model.Cents) float64 { return math.Round(float64(a) * to.unit) }
				total := model.Cents(own(month))
				ctx, may := t.Context(), Range{From: "2027-05-01", To: "2027-05-31"}

				check := func(what string, got model.Cents, rows map[string]model.Cents, from map[string]model.Cents) {
					t.Helper()
					var sum model.Cents
					for name, r := range rows {
						sum += r
						if a, ok := from[name]; ok && math.Abs(float64(r)-own(a)) > 1 {
							t.Errorf("%s: %s reads %d, its own amount is %.0f", what, name, r, own(a))
						}
					}
					if got != total || sum != total {
						t.Errorf("%s: total %d, its rows %d, want %d", what, got, sum, total)
					}
				}

				places, err := h.InsightsPlaces(ctx, h.alex, model.InsightsMonth)
				h.must(err)
				listed := map[string]model.Cents{}
				for _, p := range places.Places {
					listed[p.Name] = p.Amount
				}
				check("places", places.Total, listed, shops)

				for by, from := range map[Grouping]map[string]model.Cents{ByMerchant: shops, ByCategory: of} {
					sum, err := h.Totals(ctx, h.alex, by, may, nil)
					h.must(err)
					rows := map[string]model.Cents{}
					for _, g := range sum.Groups {
						rows[g.Label] = g.Total
					}
					check("totals by "+string(by), sum.Total, rows, from)
				}

				chart := h.trends(h.alex, model.TrendMonth, 0)
				bar := chart.Bars[len(chart.Bars)-1]
				if bar.Total != total {
					t.Errorf("the chart's month is %d, want %d", bar.Total, total)
				}
				for _, d := range bar.Compare.Top {
					if math.Abs(float64(d.Total)-own(of[d.Name])) > 1 {
						t.Errorf("chart: %s reads %d, its own amount is %.0f", d.Name, d.Total, own(of[d.Name]))
					}
				}
			})
		}
	}
}

func TestAWeekReadsOneFigureInItsListAndInAStrip(t *testing.T) {
	t.Parallel()
	// The week's three amounts of 1.50 read 5 ₸ all together at one tenge a euro, so one of them reads 1.
	h, _ := oneAccount(t, tuesday, 100000,
		purchaseAt("2027-05-01", "Corner Books", "", 100),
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

	week, err := h.InsightsCategories(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	for _, c := range week.Categories {
		sheet, err := h.InsightsCategoryPurchases(t.Context(), h.alex, model.InsightsMonth, c.ID)
		h.must(err)
		for _, w := range sheet.Weeks {
			if w.First == week.Period.First && (w.Amount == nil || *w.Amount != c.Amount) {
				t.Errorf("%s: %d in the week's list, %v in the month's strip", c.Name, c.Amount, w.Amount)
			}
		}
	}
}

func TestARowOfOnePurchaseReadsAsThatPurchaseWhereAnotherCanMove(t *testing.T) {
	t.Parallel()
	// 1.50 and 1.50 at one tenge a euro read 2 ₸ each and 3 ₸ together. The first by name is one purchase.
	h, _ := oneAccount(t, tuesday, 100000,
		purchaseAt("2027-05-03", "Aspen Books", "", 150),
		purchaseAt("2027-05-03", "Kestrel Market", "", 100),
		purchaseAt("2027-05-04", "Kestrel Market", "", 50),
	)
	h.weekly(40000)
	h.spendIn("Aspen Books", model.CategoryEatingOut)
	h.spendIn("Kestrel Market", model.CategoryGroceries)
	h.currency(h.alex, "KZT")
	h.with(fakeRates{"2027-04-01": 1})
	week := Range{From: "2027-05-03", To: "2027-05-09"}
	reads := func(what string, rows map[string]model.Cents, one, two string) {
		t.Helper()
		if rows[one] != 2 || rows[two] != 1 {
			t.Errorf("%s: %v, want the single purchase's row at 2", what, rows)
		}
	}

	places, err := h.InsightsPlaces(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	rows := map[string]model.Cents{}
	for _, p := range places.Places {
		rows[p.Name] = p.Amount
	}
	reads("places", rows, "Aspen Books", "Kestrel Market")

	totalled, err := h.Totals(t.Context(), h.alex, ByMerchant, week, nil)
	h.must(err)
	rows = map[string]model.Cents{}
	for _, g := range totalled.Groups {
		rows[g.Label] = g.Total
	}
	reads("totals", rows, "Aspen Books", "Kestrel Market")

	list, err := h.InsightsCategories(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	rows = map[string]model.Cents{}
	for _, c := range list.Categories {
		rows[c.Name] = c.Amount
		if last := c.Trend[len(c.Trend)-1]; last == nil || *last != c.Amount {
			t.Errorf("%s: %d in the list, %v in its strip", c.Name, c.Amount, last)
		}
	}
	reads("categories", rows, "Eating out", "Groceries")
}

func TestTheChartGivesARowOfOnePurchaseWhatTheListDoes(t *testing.T) {
	t.Parallel()
	// 1.50 and 1.50 at one tenge a euro read 2 ₸ each and 3 ₸ together. The first category by name is one purchase.
	h, _ := oneAccount(t, tuesday, 100000,
		purchaseAt("2027-04-26", "Bus Co", "", 100),
		purchaseAt("2027-05-03", "Aspen Books", "", 150),
		purchaseAt("2027-05-03", "Kestrel Market", "", 100),
		purchaseAt("2027-05-04", "Kestrel Market", "", 50),
	)
	h.weekly(40000)
	h.spendIn("Aspen Books", model.CategoryEatingOut)
	h.spendIn("Kestrel Market", model.CategoryGroceries)
	h.currency(h.alex, "KZT")
	h.with(fakeRates{"2027-04-01": 1})

	chart := h.trends(h.alex, model.TrendWeek, 0)
	rows := map[string]model.Cents{}
	for _, d := range chart.Bars[len(chart.Bars)-1].Compare.Top {
		rows[d.Name] = d.Total
	}
	if rows["Eating out"] != 2 || rows["Groceries"] != 1 {
		t.Errorf("the chart reads %v, want the single purchase's category at 2", rows)
	}
}
