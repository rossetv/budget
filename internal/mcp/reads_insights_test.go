package mcp

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

func (h *home) budget(amount model.Cents, every model.Length, day int) {
	h.t.Helper()
	h.must(h.store.ChangeBudgets(h.t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: every, Day: day}}}}}, nil
	}))
}

func eur(amount string) money { return money{Amount: amount, Currency: "EUR"} }

// sameFigure holds a tool's amount to be the view's.
func sameFigure(t *testing.T, what string, got *money, want *model.InsightsAmount, cur model.Currency) {
	t.Helper()
	switch {
	case want == nil && got == nil:
	case want == nil || got == nil:
		t.Errorf("%s: %v, the page has %v", what, got, want)
	case *got != figureOf(want.Amount, cur, want.Exact):
		t.Errorf("%s: %v (approximate %v), the page has %+v", what, got, got.Approximate, *want)
	}
}

func sameBuckets(t *testing.T, what string, got []bucket, want []model.InsightsBucket, cur model.Currency) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d buckets, the page has %d", what, len(got), len(want))
	}
	for i, b := range want {
		at := fmt.Sprintf("%s, %s", what, b.First)
		if got[i].First != b.First || got[i].Last != b.Last || got[i].State != b.State {
			t.Errorf("%s: %+v, the page has %+v", at, got[i], b)
		}
		sameFigure(t, at+" spent", got[i].Spent, b.Spent, cur)
		sameFigure(t, at+" budget", got[i].Budget, b.Budget, cur)
		sameFigure(t, at+" over", got[i].Over, b.Over, cur)
	}
}

func TestTheOverviewGivesThePagesOwnFigures(t *testing.T) {
	t.Parallel()
	for name, b := range map[string]struct {
		every     model.Length
		day       int
		weekFirst model.Date
	}{
		"a weekly budget from Friday": {model.Weekly, 5, "2027-04-30"},
		"a monthly budget":            {model.Monthly, 1, "2027-05-03"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHome(t)
			h.budget(300000, b.every, b.day)
			cs := h.claude("alex@example.com")
			for _, rng := range []model.InsightsRange{model.InsightsWeek, model.InsightsMonth} {
				page, err := h.view.Insights(t.Context(), h.alex, rng)
				h.must(err)
				var got overview
				if _, failed := call(t, cs, "spending_overview", map[string]any{"range": string(rng)}, &got); failed {
					t.Fatalf("%s refused", rng)
				}
				what, cur, hero := string(rng), page.Currency, page.Hero
				if got.First != page.Period.First || got.Last != page.Period.Last || got.Currency != cur.Code || got.Unit != page.Unit {
					t.Errorf("%s: %+v, the page has %+v", what, got, page.Period)
				}
				if rng == model.InsightsWeek && got.First != b.weekFirst {
					t.Errorf("the week starts on %s", got.First)
				}
				sameFigure(t, what+" spent", &got.Spent, &hero.Spent, cur)
				sameFigure(t, what+" budget", got.Budget, hero.Budget, cur)
				sameFigure(t, what+" left over", got.LeftOver, hero.LeftOver, cur)
				sameFigure(t, what+" over", got.Over, hero.Over, cur)
				sameFigure(t, what+" average", got.Average, hero.Average, cur)
				sameFigure(t, what+" line", got.BudgetLine, page.Line, cur)
				sameBuckets(t, what, got.Buckets, page.Buckets, cur)
				if (got.Streak == nil) != (page.Streak == nil) || got.Streak != nil &&
					*got.Streak != (streak{Weeks: page.Streak.Weeks, AtLeast: page.Streak.Edge, Best: page.Streak.Best}) {
					t.Errorf("%s streak %+v, the page has %+v", what, got.Streak, page.Streak)
				}
				r := page.Recap
				if r == nil || got.Recap == nil {
					t.Fatalf("%s: recap %+v, the page has %+v", what, got.Recap, r)
				}
				sameFigure(t, what+" recap spent", &got.Recap.Spent, &r.Spent, r.Currency)
				sameFigure(t, what+" recap budget", got.Recap.Budget, r.Budget, r.Currency)
				sameFigure(t, what+" recap left over", got.Recap.LeftOver, r.LeftOver, r.Currency)
				sameBuckets(t, what+" recap", got.Recap.Days, r.Days, r.Currency)
			}
		})
	}
}

func TestTheOverviewSaysHowFarOverBudgetAndWhatADayHeld(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var got overview
	said, _ := call(t, h.claude("alex@example.com"), "spending_overview", map[string]any{"range": "week", "date": "2027-05-04"}, &got)
	if got.LeftOver == nil || *got.LeftOver != eur("0.00") || got.Over == nil || *got.Over != eur("749.74") {
		t.Errorf("left %v over %v", got.LeftOver, got.Over)
	}
	if !strings.Contains(said, "EUR 749.74 over budget") {
		t.Errorf("the sentence leaves out how far over: %s", said)
	}
	d := got.Day
	if d == nil || d.Total != eur("1029.75") || len(d.Purchases) != 2 || d.Purchases[0].Untrusted.Name != canaryShop {
		t.Fatalf("the day %+v", d)
	}
	page, err := h.view.InsightsDay(t.Context(), h.alex, "2027-05-04")
	h.must(err)
	if d.Budget == nil || *d.Budget != figureOf(*page.Budget, page.Currency, false) || *d.Left != figureOf(*page.Left, page.Currency, false) {
		t.Errorf("share %v left %v, the page has %d and %d", d.Budget, d.Left, *page.Budget, *page.Left)
	}

	var r refusal
	if _, failed := call(t, h.claude("alex@example.com"), "spending_overview", map[string]any{"range": "week", "date": "2027-05-06"}, &r); !failed || r.Error.Field != "date" {
		t.Errorf("tomorrow: %+v", r)
	}
	if _, failed := call(t, h.claude("sam@example.com"), "spending_overview", map[string]any{"range": "week", "date": "2026-12-10"}, &r); !failed || r.Error.Code != model.ProblemOutOfReach {
		t.Errorf("a day past the look-back: %+v", r)
	}
}

func TestTheBreakdownRanksWhatThePageListsAndItsRowsFindTheirPurchases(t *testing.T) {
	t.Parallel()
	nameless := bought("2027-05-04", "1111", 333)
	nameless.Creditor = model.Party{}
	h := newHome(t, nameless)
	cs := h.claude("alex@example.com")

	categories, err := h.view.InsightsCategories(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	var byCategory breakdown
	call(t, cs, "spending_breakdown", map[string]any{"range": "week", "by": "category"}, &byCategory)
	if byCategory.Total != figureOf(categories.Total, categories.Currency, true) || len(byCategory.Categories) != len(categories.Categories) {
		t.Fatalf("%+v, the page has %+v", byCategory, categories)
	}
	for i, c := range categories.Categories {
		got := byCategory.Categories[i]
		if got.ID != c.ID || got.Amount != figureOf(c.Amount, categories.Currency, true) || !reflect.DeepEqual(got.Share, c.Share) ||
			(got.Change == nil) != (c.Change == nil) || got.Change != nil && *got.Change != *c.Change || len(got.Trend) != len(c.Trend) {
			t.Errorf("row %+v, the page has %+v", got, c)
		}
	}

	places, err := h.view.InsightsPlaces(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	var byPlace breakdown
	call(t, cs, "spending_breakdown", map[string]any{"range": "week", "by": "place"}, &byPlace)
	if len(byPlace.Places) != len(places.Places) {
		t.Fatalf("%+v, the page has %+v", byPlace.Places, places.Places)
	}
	var none int
	for i, p := range places.Places {
		got := byPlace.Places[i]
		if got.Amount != figureOf(p.Amount, places.Currency, true) || got.Visits != p.Visits || got.Untrusted.Name != p.Name {
			t.Errorf("row %+v, the page has %+v", got, p)
		}
		args := map[string]any{"from": string(byPlace.First), "to": string(byPlace.Last), "excluded": false}
		if got.NoMerchant {
			none++
			args["no_merchant"] = true
		} else {
			args["merchant"] = got.Untrusted.Merchant
		}
		var found foundList
		call(t, cs, "find_purchases", args, &found)
		if found.Spent != eur(got.Amount.Amount) || found.Total == 0 {
			t.Errorf("%q: %d purchases of %s, the row says %s", got.Untrusted.Name, found.Total, found.Spent, got.Amount)
		}
	}
	if none != 1 {
		t.Errorf("%d places without a name, want 1", none)
	}

	var found foundList
	call(t, cs, "find_purchases", map[string]any{"no_merchant": true}, &found)
	if found.Total != 1 || found.Purchases[0].Amount != eur("3.33") {
		t.Errorf("no_merchant found %+v", found.Purchases)
	}
	var r refusal
	if _, failed := call(t, cs, "find_purchases", map[string]any{"no_merchant": true, "merchant": canaryShop}, &r); !failed || r.Error.Field != "no_merchant" {
		t.Errorf("both: %+v", r)
	}
}

func TestAPersonOfTheCurrentPeriodIsToldWhyThereIsNoStreakRecapOrChange(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	only := model.LookBackPeriod
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{LookBack: &only}))
	sam := h.claude("sam@example.com")
	for _, rng := range []string{"week", "month"} {
		var got overview
		said, _ := call(t, sam, "spending_overview", map[string]any{"range": rng}, &got)
		if got.Streak != nil || got.Recap != nil || !strings.Contains(said, "the current period only") {
			t.Errorf("%s: streak %+v recap %+v said %q", rng, got.Streak, got.Recap, said)
		}
		var rows breakdown
		said, _ = call(t, sam, "spending_breakdown", map[string]any{"range": rng, "by": "category"}, &rows)
		if !strings.Contains(said, "the current period only") || slices.ContainsFunc(rows.Categories, func(c rankedCategory) bool {
			return c.Change != nil || slices.ContainsFunc(c.Trend, func(m *money) bool { return m != nil })
		}) {
			t.Errorf("%s: %q %+v", rng, said, rows.Categories)
		}
		said, _ = call(t, sam, "spending_breakdown", map[string]any{"range": rng, "by": "place"}, &rows)
		if !strings.Contains(said, "no weekly trend") {
			t.Errorf("%s by place: %q", rng, said)
		}
	}
}

func TestOnlyALookBackThatCutsLastMonthIsNamedForAMissingChange(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	month := map[string]any{"range": "month", "by": "category"}
	var rows breakdown
	if said, _ := call(t, h.claude("sam@example.com"), "spending_breakdown", month, &rows); !strings.Contains(said, "look back one month") {
		t.Errorf("Sam is not told why: %q", said)
	}
	// Nothing was spent in April, which three months reach, so there is no change and no look-back to blame.
	quarter := model.LookBackQuarter
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{LookBack: &quarter}))
	if said, _ := call(t, h.claude("sam@example.com"), "spending_breakdown", month, &rows); strings.Contains(said, "look back") {
		t.Errorf("three months are blamed: %q", said)
	}
	short := model.LookBackMonth
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{LookBack: &short}))
	if said, _ := call(t, h.claude("sam@example.com"), "spending_breakdown", map[string]any{"range": "week", "by": "category"}, &rows); strings.Contains(said, "look back") {
		t.Errorf("a week is blamed on a month's look-back: %q", said)
	}
}

func TestTheInsightToolsShowNothingOfAPrivateAccount(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.samsOwn()
	alex := h.claude("alex@example.com")
	for what, args := range map[string]map[string]any{
		"spending_overview":  {"range": "week", "date": "2027-05-03"},
		"spending_breakdown": {"range": "week", "by": "place"},
		"find_purchases":     {"no_merchant": true},
	} {
		var out json.RawMessage
		said, failed := call(t, alex, what, args, &out)
		if failed || strings.Contains(said+string(out), "Quiet Florist") || strings.Contains(said+string(out), "Rainy") {
			t.Errorf("%s: %s %s", what, said, out)
		}
	}
	var day overview
	call(t, alex, "spending_overview", map[string]any{"range": "week", "date": "2027-05-03"}, &day)
	if day.Day.Total != eur("19.99") {
		t.Errorf("Monday holds %s", day.Day.Total)
	}
}

func TestTranslatedAmountsOfTheInsightToolsAndTrendsAreMarkedApproximate(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var plain trendList
	call(t, h.claude("sam@example.com"), "spending_trends", map[string]any{"by": "week"}, &plain)
	if last := plain.Bars[len(plain.Bars)-1]; last.Total.Approximate || last.Line.Approximate {
		t.Errorf("in the account's currency: %+v", last)
	}
	// May is no whole number of weeks, so its budget line adds up shares.
	call(t, h.claude("sam@example.com"), "spending_trends", map[string]any{"by": "month"}, &plain)
	if last := plain.Bars[len(plain.Bars)-1]; last.Total.Approximate || !last.Line.Approximate || !last.Compare.Diff.Approximate {
		t.Errorf("the month's line: %+v", last)
	}

	h.chooseTenge()
	sam := h.claude("sam@example.com")
	var got overview
	said, _ := call(t, sam, "spending_overview", map[string]any{"range": "week"}, &got)
	if got.Currency != "KZT" || !got.Spent.Approximate || got.Spent.InAccount != nil || !strings.Contains(said, "about KZT") || strings.Contains(said, "inAccount") {
		t.Errorf("%+v %q", got.Spent, said)
	}
	var rows breakdown
	call(t, sam, "spending_breakdown", map[string]any{"range": "week", "by": "place"}, &rows)
	if !rows.Total.Approximate || !rows.Places[0].Amount.Approximate {
		t.Errorf("breakdown %+v", rows)
	}
	var trends trendList
	call(t, sam, "spending_trends", map[string]any{"by": "week"}, &trends)
	if last := trends.Bars[len(trends.Bars)-1]; trends.Currency != "KZT" || !last.Total.Approximate || !last.Line.Approximate {
		t.Errorf("trends %s %+v", trends.Currency, last)
	}
}

// A monthly budget from the 1st makes this month's line the budget itself.
func TestThisMonthsTrendLineIsExactWhenTheCardsBudgetIs(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.budget(300000, model.Monthly, 1)
	h.served(view.WithFX(fiveHundred{}))
	var got trendList
	call(t, h.claude("alex@example.com"), "spending_trends", map[string]any{"by": "month"}, &got)
	if last := got.Bars[len(got.Bars)-1]; last.Line == nil || *last.Line != eur("3000.00") {
		t.Errorf("line %+v", last.Line)
	}
}

func (h *home) lookBack(p model.Person, l model.LookBack) {
	h.t.Helper()
	h.must(h.store.ChangePerson(h.t.Context(), p.ID, model.PersonChange{LookBack: &l}))
}

func (h *home) trackFrom(day model.Date) {
	h.t.Helper()
	h.must(h.store.UpdateInstallation(h.t.Context(), func(i *model.Installation) { i.TrackFrom = day }))
}

func TestARangeCountedInPartSaysSoAndNamesTheLookBackOnlyWhenItIsTheReason(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		track    model.Date
		lookBack model.LookBack
		monthly  bool
		rng      string
		hidden   bool
		named    bool
	}{
		"the current period only":                             {lookBack: model.LookBackPeriod, rng: "month", hidden: true, named: true},
		"tracking began inside the month":                     {track: "2027-05-03", lookBack: model.LookBackEverything, rng: "month", hidden: true},
		"tracking began inside the current period":            {track: "2027-05-03", lookBack: model.LookBackPeriod, monthly: true, rng: "month", hidden: true},
		"tracking began before the current period":            {track: "2027-04-01", lookBack: model.LookBackPeriod, rng: "month", hidden: true, named: true},
		"a week that is all in the current period":            {lookBack: model.LookBackPeriod, rng: "week"},
		"a month that is all within a longer look-back limit": {lookBack: model.LookBackMonth, rng: "month"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHome(t)
			if c.monthly {
				h.budget(300000, model.Monthly, 1)
			}
			if c.track != "" {
				h.trackFrom(c.track)
			}
			h.lookBack(h.sam, c.lookBack)
			sam := h.claude("sam@example.com")

			check := func(tool string, hidden bool, said string) {
				t.Helper()
				partly := "Only part of this " + c.rng + " can be counted"
				named := "Part of this " + c.rng + " is hidden: this person can look back at the current period only"
				if hidden != c.hidden || strings.Contains(said, named) != c.named || strings.Contains(said, partly) != (c.hidden && !c.named) {
					t.Errorf("%s: hidden %v, said %q", tool, hidden, said)
				}
			}
			var got overview
			said, _ := call(t, sam, "spending_overview", map[string]any{"range": c.rng}, &got)
			check("overview", got.Hidden, said)
			for _, by := range []string{"category", "place"} {
				var rows breakdown
				said, _ := call(t, sam, "spending_breakdown", map[string]any{"range": c.rng, "by": by}, &rows)
				check(by, rows.Hidden, said)
			}
		})
	}
}

func TestAStreakThatMayBeLongerNamesTheLookBackOnlyWhenTrackingDoesNotCutItFirst(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		track model.Date
		want  string
	}{
		"tracking began after the look-back does": {"2027-04-19", "at least 2 weeks in a row."},
		"nothing else cuts it":                    {"", "this person can look back one year."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHome(t, bought("2027-04-20", "1111", 100))
			h.budget(10000000, model.Weekly, 1)
			if c.track != "" {
				h.trackFrom(c.track)
			}
			h.lookBack(h.sam, model.LookBackYear)
			var got overview
			said, _ := call(t, h.claude("sam@example.com"), "spending_overview", map[string]any{"range": "week"}, &got)
			if got.Streak == nil || !got.Streak.AtLeast || !strings.Contains(said, c.want) || (c.track != "" && strings.Contains(said, "look back")) {
				t.Errorf("streak %+v, said %q", got.Streak, said)
			}
		})
	}
}

func TestTheBreakdownSaysToLeaveIncomeOutOfARowsPurchases(t *testing.T) {
	t.Parallel()
	list, err := newHome(t).claude("alex@example.com").ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list.Tools, func(tool *sdk.Tool) bool { return tool.Name == "spending_breakdown" })
	if !strings.Contains(list.Tools[i].Description, "leave out the rows whose as is income") {
		t.Errorf("the description lets income be listed with a row: %s", list.Tools[i].Description)
	}
}

func TestAPlaceHasTheViewsOwnWeeklyTrend(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	cs := h.claude("alex@example.com")
	for _, rng := range []model.InsightsRange{model.InsightsWeek, model.InsightsMonth} {
		page, err := h.view.InsightsPlaces(t.Context(), h.alex, rng)
		h.must(err)
		var got breakdown
		call(t, cs, "spending_breakdown", map[string]any{"range": string(rng), "by": "place"}, &got)
		if len(got.Weeks) == 0 || len(got.Weeks) != len(page.Weeks) || len(got.Places) != len(page.Places) {
			t.Fatalf("%s: weeks %+v, places %+v", rng, got.Weeks, got.Places)
		}
		for i, p := range page.Places {
			trend := got.Places[i].Trend
			if len(trend) != len(got.Weeks) {
				t.Fatalf("%s %s: trend %v", rng, p.Name, trend)
			}
			for w, v := range p.Trend {
				if (v == nil) != (trend[w] == nil) || v != nil && *trend[w] != figureOf(*v, page.Currency, page.Exact) {
					t.Errorf("%s %s week %d: %v, the view has %v", rng, p.Name, w, trend[w], v)
				}
			}
		}
	}
}

// With a monthly budget the oldest period in reach starts on the 1st, before the look-back's own first day, when
// something older is stored.
func TestAMissingChangeIsNamedTheSameWhateverIsStored(t *testing.T) {
	t.Parallel()
	for name, monthly := range map[string]bool{"a period that starts before the look-back": true, "a period that does not": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHome(t)
			if monthly {
				h.budget(300000, model.Monthly, 1)
			}
			var rows breakdown
			said, _ := call(t, h.claude("sam@example.com"), "spending_breakdown", map[string]any{"range": "month", "by": "category"}, &rows)
			if !strings.Contains(said, "look back one month") {
				t.Errorf("said %q", said)
			}
		})
	}
}

// The look-back reaches all of April here, so the change is missing for want of spending on its first two days.
func TestAMissingChangeIsNotBlamedOnTheLookBackAlone(t *testing.T) {
	t.Parallel()
	h := newHome(t, bought("2027-04-20", "2222", 500))
	h.budget(300000, model.Monthly, 1)
	h.now = time.Date(2027, 5, 2, 11, 0, 0, 0, time.UTC)
	var rows breakdown
	said, _ := call(t, h.claude("sam@example.com"), "spending_breakdown", map[string]any{"range": "month", "by": "category"}, &rows)
	if len(rows.Categories) == 0 || !strings.Contains(said, "with spending of that category") || !strings.Contains(said, "look back one month") {
		t.Errorf("%+v said %q", rows.Categories, said)
	}
}

func TestTheTrendsSayThatALookBackLimitsTheHistory(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var out trendList
	said := func(email, by string) string {
		s, _ := call(t, h.claude(email), "spending_trends", map[string]any{"by": by}, &out)
		return s
	}
	for _, by := range []string{"week", "month"} {
		if s := said("sam@example.com", by); !strings.Contains(s, "can look back one month") {
			t.Errorf("by %s: %q", by, s)
		}
		if s := said("alex@example.com", by); strings.Contains(s, "look back") {
			t.Errorf("no limit, by %s: %q", by, s)
		}
	}
	h.lookBack(h.sam, model.LookBackPeriod)
	s := said("sam@example.com", "month")
	if len(out.Bars) != 0 || !strings.Contains(s, "No whole calendar month") || !strings.Contains(s, "the current period only") {
		t.Errorf("%d bars: %q", len(out.Bars), s)
	}
}
