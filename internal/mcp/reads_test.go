package mcp

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

// rentCo is paid on the 2nd of January to April: before Sam's look-back (from 5 April) every time.
func (h *home) payRent() {
	h.t.Helper()
	var rows []model.Entry
	for _, d := range []model.Date{"2027-01-02", "2027-02-02", "2027-03-02", "2027-04-02"} {
		rows = append(rows, shop(bought(d, "1111", 85000), "Rentco Lettings"))
	}
	h.alsoRead(rows...)
}

type regularAnswer struct {
	Coming      []regularItem `json:"coming"`
	ComingTotal money         `json:"comingTotal"`
	Later       []regularItem `json:"later"`
	Stopped     []regularItem `json:"stopped"`
	Free        *money        `json:"free"`
}

type regularItem struct {
	Stream   string                `json:"stream"`
	Cadence  string                `json:"cadence"`
	Day      string                `json:"day"`
	Next     string                `json:"next"`
	LastSeen string                `json:"lastSeen"`
	Amount   money                 `json:"amount"`
	Flag     string                `json:"flag"`
	Previous *money                `json:"previous"`
	LeftOut  bool                  `json:"leftOut"`
	Name     struct{ Name string } `json:"untrusted"`
}

func (r regularAnswer) all() []regularItem {
	return append(append(append([]regularItem{}, r.Coming...), r.Later...), r.Stopped...)
}

func TestARegularPaymentIsListedWithItsStreamCadenceAndNextDay(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.payRent()
	var got regularAnswer
	said, failed := call(t, h.claude("alex@example.com"), "list_regular_payments", nil, &got)
	if failed {
		t.Fatal(said)
	}
	var rent *regularItem
	for _, p := range got.all() {
		if p.Name.Name == "Rentco Lettings" {
			rent = &p
		}
	}
	if rent == nil {
		t.Fatalf("no rent in %+v", got)
	}
	if rent.Stream == "" || rent.Cadence != "monthly" || rent.Day != "2" || rent.Amount.Amount != "850.00" || rent.Next == "" {
		t.Errorf("rent: %+v", rent)
	}
	if got.Free == nil || got.Free.Currency != "EUR" || !strings.Contains(said, "once they are paid") {
		t.Errorf("free to spend: %+v, said %q", got.Free, said)
	}
}

func TestWithNoBudgetWhatIsFreeToSpendIsSaidToo(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.payRent()
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) { return model.BudgetPlan{}, nil }))
	var got regularAnswer
	said, failed := call(t, h.claude("alex@example.com"), "list_regular_payments", nil, &got)
	if failed {
		t.Fatal(said)
	}
	// 500 less the rent of 850 still to come.
	if got.Free == nil || got.Free.Amount != "-350.00" || !strings.Contains(said, "short by EUR 350.00 once they are paid") {
		t.Errorf("free %+v, said %q", got.Free, said)
	}
}

func TestAMembersRegularPaymentsAndRentSearchShowNothingBeforeTheirLookBack(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.payRent()
	sam, alex := h.claude("sam@example.com"), h.claude("alex@example.com")

	var found foundAnswer
	call(t, alex, "find_purchases", map[string]any{"text": "rent"}, &found)
	if found.Total != 4 {
		t.Fatalf("the admin finds %d rent payments, want 4", found.Total)
	}
	call(t, sam, "find_purchases", map[string]any{"text": "rent"}, &found)
	if found.Total != 0 {
		t.Errorf("the member finds %d rent payments from before their look-back", found.Total)
	}

	var got regularAnswer
	call(t, sam, "list_regular_payments", nil, &got)
	for _, p := range got.all() {
		if p.LastSeen != "" && p.LastSeen < "2027-04-05" || p.Previous != nil && p.Name.Name == "Rentco Lettings" {
			t.Errorf("shows what was paid before the look-back: %+v", p)
		}
	}
}

func TestFindPurchasesTotalsWhatCountsAndSplitsItByPerson(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var got struct {
		foundAnswer
		Spent  money `json:"spent"`
		People []struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
			Spent money  `json:"spent"`
		} `json:"people"`
	}
	call(t, h.claude("alex@example.com"), "find_purchases", map[string]any{"from": "2027-05-03", "to": "2027-05-04", "minimum": true}, &got)
	// 987.65 and 42.10 on Alex's cards are in; Sam's 19.99 is under 20.
	if got.Total != 2 || got.Spent.Amount != "1029.75" {
		t.Fatalf("minimum: %d found, %+v", got.Total, got.Spent)
	}
	call(t, h.claude("alex@example.com"), "find_purchases", map[string]any{"from": "2027-05-03", "persons": []string{"sam"}}, &got)
	if got.Total != 1 || got.Spent.Amount != "19.99" {
		t.Errorf("Sam's: %d found, %+v", got.Total, got.Spent)
	}
	shares := map[string]string{}
	for _, p := range got.People {
		shares[p.Name] = p.Spent.Amount
	}
	if shares["Sam"] != "19.99" || shares["Alex"] != "0.00" {
		t.Errorf("shares: %+v", got.People)
	}
	if _, failed := call(t, h.claude("alex@example.com"), "find_purchases", map[string]any{"persons": []string{"nobody"}}, &got); !failed {
		t.Error("a name nobody has was accepted")
	}
}

func TestFindPurchasesTextAlsoMatchesTheAmount(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var got foundAnswer
	call(t, h.claude("alex@example.com"), "find_purchases", map[string]any{"text": "42.10"}, &got)
	if got.Total != 1 || got.names()[0] != "Harbour Bakery" {
		t.Errorf("by amount: %v", got.names())
	}
}

func TestSpendingTrendsGivesEachWeekWithTheBudgetLine(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var got trendList
	said, failed := call(t, h.claude("alex@example.com"), "spending_trends", map[string]any{"by": "week"}, &got)
	if failed || len(got.Bars) == 0 {
		t.Fatalf("%v %s %+v", failed, said, got)
	}
	last := got.Bars[len(got.Bars)-1]
	if !last.SoFar || got.LineKind != "budget" || last.Line == nil || last.Line.Amount != "300.00" || !last.Over {
		t.Errorf("this week: %+v, line %s", last, got.LineKind)
	}
	if _, failed := call(t, h.claude("alex@example.com"), "spending_trends", map[string]any{"by": "year"}, &got); !failed {
		t.Error("an unknown by was accepted")
	}
}

func TestSpendingTrendsForAnUnknownCategoryIsNotFoundNotEmpty(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var got trendList
	said, failed := call(t, h.claude("alex@example.com"), "spending_trends", map[string]any{"by": "week", "category_id": 9999}, &got)
	if !failed || len(got.Bars) != 0 {
		t.Errorf("failed %v, %d bars, said %q", failed, len(got.Bars), said)
	}
}

func TestCategoryLimitsGiveSpentAndLeftAndTheCategoriesWithNone(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.must(h.store.SetLimit(t.Context(), model.CategoryLimit{Category: model.CategoryGroceries, Amount: 1000, Every: model.LimitMonth}))
	var got limitList
	call(t, h.claude("alex@example.com"), "list_category_limits", nil, &got)
	if len(got.Limits) != 1 || got.Limits[0].Limit.Amount != "10.00" || got.Limits[0].Every != "month" || len(got.Unset) == 0 {
		t.Errorf("limits: %+v", got)
	}
	for _, u := range got.Unset {
		if u.Category == model.CategoryGroceries {
			t.Error("a category with a limit is listed as having none")
		}
	}
}

func TestCategoryLimitsGiveNoForecastTooEarlyInTheWindow(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.must(h.store.SetLimit(t.Context(), model.CategoryLimit{Category: model.CategoryGroceries, Amount: 1000, Every: model.LimitMonth}))
	var got limitList
	call(t, h.claude("alex@example.com"), "list_category_limits", nil, &got)
	if len(got.Limits) != 1 || got.Limits[0].Forecast == nil || got.Limits[0].Note != "" {
		t.Fatalf("five days into the month: %+v", got.Limits)
	}

	// Tracking began the day before, so the window is two days old.
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackFrom = "2027-05-04" }))
	got = limitList{}
	said, _ := call(t, h.claude("alex@example.com"), "list_category_limits", nil, &got)
	if len(got.Limits) != 1 || got.Limits[0].Forecast != nil || got.Limits[0].Note == "" {
		t.Errorf("two days in: %+v (%s)", got.Limits, said)
	}
}

func TestCategoryRulesAreListedInOrderWithTheirCategory(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	ctx := t.Context()
	over := model.Cents(5000)
	for _, r := range []model.CategoryRule{
		{Contains: "bakery", Key: "bakery", Band: model.BandAny, Category: model.CategoryGroceries},
		{Contains: "market", Key: "market", Band: model.BandOver, Amount: &over, Category: model.CategoryEatingOut, Past: true},
	} {
		if _, err := h.store.CreateRule(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	var got struct {
		Rules []ruleRow `json:"rules"`
	}
	call(t, h.claude("sam@example.com"), "list_category_rules", nil, &got)
	if len(got.Rules) != 2 || got.Rules[0].Untrusted.Contains != "bakery" || got.Rules[0].Amount != nil ||
		got.Rules[1].Band != "over" || got.Rules[1].Amount.Amount != "50.00" || !got.Rules[1].Past || got.Rules[1].Untrusted.Category == "" {
		t.Errorf("rules: %+v", got.Rules)
	}
}

func TestARuleAmountIsInThePersonsCurrencyWithTheAccountsBeside(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	ctx := t.Context()
	h.chooseTenge()
	h.alsoRead(shop(bought("2027-05-03", "1111", 1200), "Corner Cafe"))
	h.served(view.WithFX(fiveHundred{}))
	over := model.Cents(5000)
	_, err := h.store.CreateRule(ctx, model.CategoryRule{Contains: "market", Key: "market", Band: model.BandOver, Amount: &over, Category: model.CategoryEatingOut})
	h.must(err)
	var got struct {
		Rules []ruleRow `json:"rules"`
	}
	call(t, h.claude("sam@example.com"), "list_category_rules", nil, &got)
	if len(got.Rules) != 1 || got.Rules[0].Amount == nil || got.Rules[0].Amount.Currency != "KZT" || got.Rules[0].Amount.InAccount == nil || got.Rules[0].Amount.InAccount.Amount != "50.00" ||
		got.Rules[0].Untrusted.Category == "" {
		t.Errorf("rules: %+v", got.Rules)
	}
}

func TestAFinishedMonthsTrendBudgetIsApproximateOnlyWhenAPeriodCrossesItsEdge(t *testing.T) {
	t.Parallel()
	months := func(h *home) map[string]*money {
		var got trendList
		call(t, h.claude("alex@example.com"), "spending_trends", map[string]any{"by": "month"}, &got)
		out := map[string]*money{}
		for _, b := range got.Bars {
			out[b.Label] = b.Line
		}
		return out
	}
	// February 2027 is four whole weeks from Monday; April is not.
	weekly := months(newHome(t))
	if l := weekly["Feb"]; l == nil || *l != eur("1200.00") {
		t.Errorf("February %+v", l)
	}
	if l := weekly["Apr"]; l == nil || !l.Approximate {
		t.Errorf("April %+v", l)
	}
	h := newHome(t)
	h.budget(300000, model.Monthly, 1)
	if l := months(h)["Apr"]; l == nil || *l != eur("3000.00") {
		t.Errorf("April of a monthly budget %+v", l)
	}
}

func TestTheTrendsByWeekNameTheBudgetPeriodsByWhatTheyAre(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		every model.Length
		want  string
	}{
		"weekly":  {model.Weekly, "budget periods of spending, each a week."},
		"monthly": {model.Monthly, "budget periods of spending, each a month."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHome(t)
			h.budget(300000, c.every, 1)
			var got trendList
			if said, _ := call(t, h.claude("alex@example.com"), "spending_trends", map[string]any{"by": "week"}, &got); !strings.Contains(said, c.want) {
				t.Errorf("said %q", said)
			}
		})
	}
}

func TestClaudeCountsOnlyThePaymentsWhoseMoneyIsInTheTotal(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.payRent()
	alex := h.claude(h.alex.Email)
	var got regularAnswer
	call(t, alex, "list_regular_payments", nil, &got)
	if len(got.Coming) != 1 {
		t.Fatalf("want one payment to come, got %+v", got.Coming)
	}
	var out struct{}
	call(t, alex, "set_regular_payment_left_out", map[string]any{"stream": got.Coming[0].Stream, "left_out": true}, &out)
	said, _ := call(t, alex, "list_regular_payments", nil, &got)
	if !strings.HasPrefix(said, "0 regular payments still to come this period, EUR 0.00 in all") {
		t.Errorf("said %q", said)
	}
}

func TestCategoryLimitsGiveTheUsualAndWhatIsSpentWithNoLimit(t *testing.T) {
	t.Parallel()
	at := func(day model.Date, name string, cents model.Cents) model.Entry {
		return shop(bought(day, "1111", cents), name)
	}
	h := newHome(t, at("2027-04-20", "Tidewater Stores", 900), at("2027-04-20", "Tidewater Cafe", 600), at("2027-05-04", "Tidewater Stores", 450))
	for name, category := range map[string]int64{"tidewater stores": model.CategoryGroceries, "tidewater cafe": model.CategoryEatingOut} {
		call(t, h.claude(h.alex.Email), "create_category_rule", map[string]any{"contains": name, "band": "any", "category": category, "past": true}, &struct{}{})
	}
	h.must(h.store.SetLimit(t.Context(), model.CategoryLimit{Category: model.CategoryEatingOut, Amount: 1000, Every: model.LimitMonth}))
	groceries := func(email string) (limitRow, unsetRow) {
		var got limitList
		call(t, h.claude(email), "list_category_limits", nil, &got)
		for _, u := range got.Unset {
			if u.Category == model.CategoryGroceries && len(got.Limits) == 1 {
				return got.Limits[0], u
			}
		}
		t.Fatalf("%+v", got)
		return limitRow{}, unsetRow{}
	}
	is := func(m *money, want string) bool { return m != nil && *m == eur(want) }

	row, unset := groceries(h.alex.Email)
	if unset.Spent != eur("4.50") || unset.Since != "" || !is(unset.Usual.Week, "3.00") || !is(unset.Usual.Month, "3.00") {
		t.Errorf("with no limit: %+v", unset)
	}
	if !is(row.Usual.Week, "2.00") || !is(row.Usual.Month, "2.00") {
		t.Errorf("with a limit: %+v", row.Usual)
	}

	h.lookBack(h.sam, model.LookBackPeriod)
	row, unset = groceries(h.sam.Email)
	if unset.Since != "2027-05-03" || unset.Usual != (usual{}) || row.Usual != (usual{}) {
		t.Errorf("the current period only: %+v and %+v", unset, row.Usual)
	}
}

func TestClaudesFreeToSpendCountsTheExtraAndSaysHowMuchIsShort(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, free, said string
		balance          model.Cents
	}{
		{name: "extra", balance: 100000, free: "150.00", said: "EUR 150.00 to spend once they are paid"},
		{name: "short", balance: -2000, free: "-870.00", said: "short by EUR 870.00 once they are paid"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := newHome(t)
			h.payRent()
			h.readWith(c.balance)
			var got regularAnswer
			said, failed := call(t, h.claude("alex@example.com"), "list_regular_payments", nil, &got)
			if failed {
				t.Fatal(said)
			}
			if got.Free == nil || got.Free.Amount != c.free || !strings.Contains(said, c.said) {
				t.Errorf("free %+v, said %q", got.Free, said)
			}
		})
	}
}

func TestClaudeIsToldWhatIsPendingAtABookedBalance(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	held := shop(bought("2027-05-04", "1111", 1840), "Corner Grocer")
	held.Status = model.StatusPending
	l, err := h.store.Ledger(t.Context())
	h.must(err)
	h.must(noKeys(h.store.SaveRead(t.Context(), model.Read{Connection: l.Connections[0].ID, At: noon.Add(-time.Minute), Accounts: []model.AccountRead{{
		Account: "main", Ticks: l.Accounts[0].Ticks, State: model.AccountOpen,
		Balance: model.Balance{Amount: 50000, Booked: true}, Entries: []model.Entry{held},
	}}})))
	var got struct {
		Pending *money `json:"pending"`
	}
	said, failed := call(t, h.claude("alex@example.com"), "get_budget", nil, &got)
	if failed || got.Pending == nil || got.Pending.Amount != "18.40" || !strings.Contains(said, "EUR 18.40 is still pending") {
		t.Errorf("pending %+v, said %q", got.Pending, said)
	}
}

func TestAWeeklyPaymentSaysHowManyTimesTheTotalCountsIt(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var rows []model.Entry
	for week := range 5 {
		rows = append(rows, shop(bought(model.DateOf(noon).AddDays(-7*week-6), "1111", 2000), "Window Cleaner Co"))
	}
	h.alsoRead(rows...)
	// A month, so that a weekly payment falls in it more than once.
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Amount: 200000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 31}}}}}, nil
	}))
	var got struct {
		Coming []struct {
			Times int `json:"times"`
		} `json:"coming"`
		ComingTotal money `json:"comingTotal"`
	}
	said, failed := call(t, h.claude("alex@example.com"), "list_regular_payments", nil, &got)
	if failed {
		t.Fatal(said)
	}
	if len(got.Coming) != 1 || got.Coming[0].Times < 2 {
		t.Fatalf("coming %+v", got.Coming)
	}
	if want := fmt.Sprintf("%d.00", 20*got.Coming[0].Times); got.ComingTotal.Amount != want {
		t.Errorf("total %s, want %s for %d times", got.ComingTotal.Amount, want, got.Coming[0].Times)
	}
}
