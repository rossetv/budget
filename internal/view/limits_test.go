package view

import (
	"context"
	"errors"
	"math"
	"math/big"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

func (h *home) limits(p model.Person) model.Limits {
	h.t.Helper()
	got, err := h.Limits(h.t.Context(), p)
	h.must(err)
	return got
}

// spendIn puts the household's purchases of this merchant in a category.
func (h *home) spendIn(merchant string, category int64) {
	h.t.Helper()
	for _, p := range h.purchases(h.alex).Purchases {
		if p.Merchant == merchant {
			h.must(h.store.SetPurchaseCategory(h.t.Context(), p.ID, category))
		}
	}
}

func (h *home) setLimit(category int64, amount model.Cents, every model.LimitEvery) {
	h.t.Helper()
	h.must(h.store.SetLimit(h.t.Context(), model.CategoryLimit{Category: category, Amount: amount, Every: every}))
}

func eatingOut(t *testing.T, got model.Limits) model.LimitRow {
	t.Helper()
	for _, r := range got.Rows {
		if r.Category == model.CategoryEatingOut {
			return r
		}
	}
	t.Fatalf("no row for eating out in %+v", got.Rows)
	return model.LimitRow{}
}

func cafe(day model.Date, amount model.Cents) model.Entry {
	return purchaseAt(day, "Tidewater Cafe", "5812", amount)
}

func TestAMonthLimitCountsTheCalendarMonthAndForecastsTheRest(t *testing.T) {
	t.Parallel()
	// 120 a month, 96 spent by the 21st: 80% is caution, and the pace of 21 days gives about 142 by the 31st.
	h, _ := oneAccount(t, "2027-05-21T11:30:00Z", 100000, cafe("2027-05-02", 6000), cafe("2027-05-18", 3600), cafe("2027-04-28", 9900))
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.setLimit(model.CategoryEatingOut, 12000, model.LimitMonth)

	row := eatingOut(t, h.limits(h.alex))
	if row.Spent != 9600 || *row.Left != 2400 || row.State != model.LimitCaution || row.Last != "2027-05-31" || row.Since != "" {
		t.Errorf("%+v", row)
	}
	if !row.Over || row.Forecast != 14171 {
		t.Errorf("forecast %d over %v, want 14171 and over", row.Forecast, row.Over)
	}
}

func TestAWeekLimitCountsTheBudgetPeriod(t *testing.T) {
	t.Parallel()
	// Tuesday 4 May 2027: the period began on Monday 3rd.
	h, _ := oneAccount(t, tuesday, 100000, cafe("2027-05-03", 1500), cafe("2027-05-02", 4000))
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.weekly(40000)
	h.setLimit(model.CategoryEatingOut, 5000, model.LimitWeek)

	row := eatingOut(t, h.limits(h.alex))
	if row.Spent != 1500 || *row.Left != 3500 || row.State != model.LimitOK || row.Last != "2027-05-09" {
		t.Errorf("%+v", row)
	}
}

func TestLeftOutPurchasesAndOwnMovesAreNotCounted(t *testing.T) {
	t.Parallel()
	move := cafe("2027-05-04", 7000)
	move.Kind, move.Creditor.IBAN = model.EntryTransfer, "IE29AIBK93115212345678"
	h, _ := oneAccount(t, tuesday, 100000, cafe("2027-05-03", 1000), named(cafe("2027-05-03", 2000), "Skipped Bistro"), move)
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.spendIn("Skipped Bistro", model.CategoryEatingOut)
	for _, p := range h.purchases(h.alex).Purchases {
		if p.Merchant == "Skipped Bistro" {
			h.must(h.store.SetExcluded(t.Context(), p.ID, true))
		}
	}
	h.setLimit(model.CategoryEatingOut, 5000, model.LimitMonth)

	if row := eatingOut(t, h.limits(h.alex)); row.Spent != 1000 {
		t.Errorf("spent %d, want only the plain purchase", row.Spent)
	}
}

func TestEverySpendingCategoryIsListedAndNoIncomeOne(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000)
	h.setLimit(model.CategoryEatingOut, 5000, model.LimitMonth)

	got := h.limits(h.alex)
	if got.Currency.Code != "EUR" || len(got.Rows) != 1 {
		t.Fatalf("%+v", got)
	}
	var spending int
	cats, err := h.store.Categories(t.Context())
	h.must(err)
	for _, c := range cats {
		if !c.Income {
			spending++
		}
	}
	if len(got.Rows)+len(got.Unset) != spending {
		t.Errorf("%d rows and %d unset of %d spending categories", len(got.Rows), len(got.Unset), spending)
	}
	for _, c := range got.Unset {
		if c.Income || c.ID == model.CategoryEatingOut {
			t.Errorf("unset holds %+v", c)
		}
	}
}

func TestAMembersLimitCountsOnlyWhatTheyMaySee(t *testing.T) {
	t.Parallel()
	// Sam's month ends well before the limit's window, so the window is whole; what is older is not counted.
	h, _ := oneAccount(t, "2027-05-21T11:30:00Z", 100000, cafe("2027-05-02", 6000), cafe("2027-05-18", 3600), cafe("2027-03-02", 5000))
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.setLimit(model.CategoryEatingOut, 12000, model.LimitMonth)
	h.limit(h.sam, model.LookBackMonth)

	if row := eatingOut(t, h.limits(h.sam)); row.Spent != 9600 || row.Since != "" {
		t.Errorf("%+v", row)
	}
}

func TestALimitCutShortSaysWhereItStarts(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-21T11:30:00Z", 100000, cafe("2027-05-02", 6000), cafe("2027-05-18", 3600))
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.setLimit(model.CategoryEatingOut, 12000, model.LimitMonth)
	h.trackFrom("2027-05-10")

	row := eatingOut(t, h.limits(h.sam))
	if row.Since != "2027-05-10" || row.Spent != 3600 {
		t.Errorf("%+v", row)
	}
	// Twelve days gone of the 22 from the 10th to the 31st.
	if row.Forecast != 6600 {
		t.Errorf("forecast %d, want 6600", row.Forecast)
	}
}

func TestAWeekLimitCutShortSaysWhereItStartsAndPacesTheWholeWeek(t *testing.T) {
	t.Parallel()
	// The week runs Monday the 17th to Sunday the 23rd; tracking starts on the Wednesday.
	h, _ := oneAccount(t, "2027-05-21T11:30:00Z", 100000, cafe("2027-05-18", 5000), cafe("2027-05-20", 3600))
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.setLimit(model.CategoryEatingOut, 12000, model.LimitWeek)
	h.trackFrom("2027-05-19")

	row := eatingOut(t, h.limits(h.sam))
	if row.Since != "2027-05-19" || row.Spent != 3600 {
		t.Fatalf("%+v", row)
	}
	if want := 5.0 / 7; row.Pace < want-0.001 || row.Pace > want+0.001 {
		t.Errorf("pace %v, want the fifth day of seven", row.Pace)
	}
	// Three days gone of the five from the Wednesday to Sunday.
	if row.Forecast != 6000 {
		t.Errorf("forecast %d, want 6000", row.Forecast)
	}
}

func TestNoForecastUntilThreeDaysOfAMonthHavePassed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		now   string
		early bool
	}{
		{"2027-05-01T11:30:00Z", true},
		{"2027-05-02T11:30:00Z", true},
		{"2027-05-03T11:30:00Z", false},
	} {
		h, _ := oneAccount(t, c.now, 100000, cafe("2027-05-01", 10050))
		h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
		h.setLimit(model.CategoryEatingOut, 20000, model.LimitMonth)

		row := eatingOut(t, h.limits(h.alex))
		if row.Early != c.early || (c.early && (row.Forecast != 0 || row.Over)) || (!c.early && row.Forecast == 0) {
			t.Errorf("on %s: early %v forecast %d over %v", c.now, row.Early, row.Forecast, row.Over)
		}
	}
}

func TestNoForecastUntilTwoDaysOfAWeekHavePassed(t *testing.T) {
	t.Parallel()
	// The budget week begins on a Monday.
	for _, c := range []struct {
		now   string
		early bool
	}{
		{"2027-05-03T11:30:00Z", true},
		{"2027-05-04T11:30:00Z", false},
	} {
		h, _ := oneAccount(t, c.now, 100000, cafe("2027-05-03", 4000))
		h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
		h.weekly(40000)
		h.setLimit(model.CategoryEatingOut, 5000, model.LimitWeek)

		if row := eatingOut(t, h.limits(h.alex)); row.Early != c.early {
			t.Errorf("on %s: early %v, want %v", c.now, row.Early, c.early)
		}
	}
}

func TestTheDaysBeforeAForecastCountFromWhereTrackingStarts(t *testing.T) {
	t.Parallel()
	// The 21st is the twenty-first day of May, but only the second since tracking started.
	h, _ := oneAccount(t, "2027-05-21T11:30:00Z", 100000, cafe("2027-05-20", 3600))
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.setLimit(model.CategoryEatingOut, 12000, model.LimitMonth)
	h.trackFrom("2027-05-20")

	if row := eatingOut(t, h.limits(h.sam)); !row.Early || row.Forecast != 0 {
		t.Errorf("early %v forecast %d, want too early", row.Early, row.Forecast)
	}
}

func TestACategoryWithNoLimitShowsWhatWasSpentThisMonth(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-21T11:30:00Z", 100000, cafe("2027-05-02", 6000), cafe("2027-05-18", 3600), cafe("2027-04-28", 9900))
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)

	var spent model.Cents = -1
	for _, u := range h.limits(h.alex).Unset {
		if u.ID == model.CategoryEatingOut {
			spent = u.Spent
		}
	}
	if spent != 9600 {
		t.Errorf("spent %d, want this month's 9600 and not April's", spent)
	}
}

// runsBy changes the budget to the given rhythm.
func (h *home) runsBy(r model.Rhythm) {
	h.t.Helper()
	edit := model.BudgetEdit{Op: model.BudgetOpChange, Input: model.BudgetInput{Amount: 90000, Rhythm: r}}
	h.must(h.store.ChangeBudgets(h.t.Context(), func(l model.Ledger) (model.BudgetPlan, error) {
		return rules.New(l, h.here()).Plan(edit)
	}))
}

func TestAWeekLimitRunsSevenDaysWhenTheBudgetDoesNotRunByTheWeek(t *testing.T) {
	t.Parallel()
	for name, rhythm := range map[string]model.Rhythm{
		"monthly": {Every: model.Monthly, Day: 1},
		"daily":   {Every: model.Daily},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// Thursday 20 May 2027: the week began on Monday 17th.
			h, _ := oneAccount(t, "2027-05-20T11:30:00Z", 100000,
				cafe("2027-05-20", 100), cafe("2027-05-17", 1500), cafe("2027-05-16", 4000), cafe("2027-05-03", 9000))
			h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
			h.runsBy(rhythm)
			h.setLimit(model.CategoryEatingOut, 5000, model.LimitWeek)

			row := eatingOut(t, h.limits(h.alex))
			if row.Spent != 1600 || row.Last != "2027-05-23" || row.State != model.LimitOK {
				t.Errorf("%+v", row)
			}
		})
	}
}

func TestLimitsAreInThePersonsCurrency(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, cafe("2027-05-03", 1000))
	h.with(dayRates{day: "2027-05-04"})
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.setLimit(model.CategoryEatingOut, 5000, model.LimitMonth)
	h.currency(h.sam, "KZT")

	got := h.limits(h.sam)
	row := eatingOut(t, got)
	if got.Currency.Code != "KZT" || row.Limit != 25000 || row.Spent != 5000 {
		t.Errorf("%s: %+v", got.Currency.Code, row)
	}
}

func TestAMemberWhoseWindowIsCutIsToldSinceWhenAndNoLeft(t *testing.T) {
	t.Parallel()
	// Friday 21 May 2027, the budget running by the month from the 20th: a member who sees the current period
	// only has both the month and the week cut at the 20th.
	h, _ := oneAccount(t, "2027-05-21T11:30:00Z", 100000, cafe("2027-05-20", 1000), cafe("2027-05-02", 9000))
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.runsBy(model.Rhythm{Every: model.Monthly, Day: 20})
	h.limit(h.sam, model.LookBackPeriod)

	for _, every := range []model.LimitEvery{model.LimitWeek, model.LimitMonth} {
		h.setLimit(model.CategoryEatingOut, 5000, every)
		got := h.limits(h.sam)
		row := eatingOut(t, got)
		if row.Since != "2027-05-20" || row.Spent != 1000 || row.Left != nil || row.Forecast != 0 || row.Over || row.State != "" {
			t.Errorf("%s: %+v", every, row)
		}
		if got.Unset[0].Since != "2027-05-20" {
			t.Errorf("unset: %+v", got.Unset[0])
		}
		if whole := eatingOut(t, h.limits(h.alex)); whole.Since != "" || whole.Left == nil {
			t.Errorf("the admin's %s: %+v", every, whole)
		}
	}
	h.setLimit(model.CategoryEatingOut, 500, model.LimitMonth)
	if row := eatingOut(t, h.limits(h.sam)); row.State != model.LimitOver || row.Left != nil {
		t.Errorf("already over in what is seen: %+v", row)
	}
}

func TestTheUsualSpendingIsOfWholeWindowsThePersonMaySee(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-20T11:30:00Z", 100000, cafe("2027-05-18", 100), cafe("2027-05-12", 1200),
		cafe("2027-04-05", 900), cafe("2027-03-10", 600), cafe("2027-02-01", 300))
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.runsBy(model.Rhythm{Every: model.Monthly, Day: 1})
	h.limit(h.sam, model.LookBackMonth)
	h.setLimit(model.CategoryEatingOut, 5000, model.LimitMonth)

	// The three weeks before this one hold 1200, nothing and nothing; the three months 300, 600 and 900.
	for _, c := range []struct {
		who         model.Person
		week, month model.Cents
	}{{h.alex, 400, 600}, {h.sam, 400, 900}} {
		got := eatingOut(t, h.limits(c.who)).Usual
		if got.Week == nil || got.Month == nil || *got.Week != c.week || *got.Month != c.month {
			t.Errorf("%s: week %d, month %d", c.who.Name, deref(got.Week), deref(got.Month))
		}
	}
	for _, u := range h.limits(h.alex).Unset {
		if u.Usual != (model.Usual{}) {
			t.Errorf("nothing was spent in %s: %+v", u.Name, u.Usual)
		}
	}
}

func TestALimitTypedInThePersonsCurrencyIsKeptInTheAccounts(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000)
	h.with(dayRates{day: "2027-05-04"})
	h.currency(h.sam, "GBP")
	stored := func() model.Cents {
		all, err := h.store.Limits(t.Context())
		h.must(err)
		return all[0].Amount
	}
	set := func(amount model.Cents, currency string) error {
		return h.SetLimit(t.Context(), h.sam, model.CategoryEatingOut, model.LimitInput{Amount: amount, Every: model.LimitMonth, Currency: currency})
	}
	h.setLimit(model.CategoryEatingOut, 9, model.LimitMonth)
	shown := eatingOut(t, h.limits(h.sam))
	if shown.Own == nil || shown.Own.Limit != 9 {
		t.Fatalf("%+v", shown)
	}
	// As shown, it comes to another figure on the way back.
	h.must(set(shown.Limit, "GBP"))
	if got := stored(); got != 9 {
		t.Errorf("left as shown, stored %d", got)
	}
	h.must(set(5900, "GBP"))
	if got := stored(); got != 7080 {
		t.Errorf("59.00 pounds stored as %d, want 7080", got)
	}
	// The account's own currency is taken as it stands, as for a limit put back after it was removed.
	h.must(h.store.RemoveLimit(t.Context(), model.CategoryEatingOut))
	h.must(set(9, "EUR"))
	if got := stored(); got != 9 {
		t.Errorf("sent in the account's currency, stored %d", got)
	}
	if err := set(100, "USD"); !errors.Is(err, model.ErrChanged) {
		t.Errorf("typed in another currency: %v", err)
	}
}

func deref(c *model.Cents) model.Cents {
	if c == nil {
		return -1
	}
	return *c
}

func TestTheUsualSpendingCountsNoWindowFromBeforeTheFirstPurchase(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-20T11:30:00Z", 100000, cafe("2027-05-18", 100), cafe("2027-04-01", 900))
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.runsBy(model.Rhythm{Every: model.Monthly, Day: 1})
	h.setLimit(model.CategoryEatingOut, 5000, model.LimitMonth)

	// April is the only whole month since the first purchase, so it is the average by itself.
	if got := eatingOut(t, h.limits(h.alex)).Usual.Month; deref(got) != 900 {
		t.Errorf("month %d, want 900", deref(got))
	}
}

func TestTheUsualMonthMayBeginUpToAWeekBeforeTheFirstPurchase(t *testing.T) {
	t.Parallel()
	for first, want := range map[model.Date]model.Cents{"2027-04-07": 900, "2027-04-08": -1} {
		h, _ := oneAccount(t, "2027-05-20T11:30:00Z", 100000, cafe(first, 900))
		h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
		h.setLimit(model.CategoryEatingOut, 5000, model.LimitMonth)
		if got := eatingOut(t, h.limits(h.alex)).Usual.Month; deref(got) != want {
			t.Errorf("first on %s: month %d, want %d", first, deref(got), want)
		}
	}
}

func TestAMonthCutByTheFirstPurchaseIsNotAveragedWithWholeOnes(t *testing.T) {
	t.Parallel()
	// March begins with the purchase of the 3rd, so a payment on its 1st would be missing.
	h := coachHome(t, "2027-05-26T11:30:00Z", purchaseAt("2027-03-03", "Fern Books", "5942", 500),
		cafe("2027-04-01", 90000), cafe("2027-05-01", 90000))
	if line := lineFor(h.coachFor(h.alex), model.CategoryEatingOut); line == nil || line.Step != 0 {
		t.Errorf("the same payment as last month is graded %+v", line)
	}
	h.setLimit(model.CategoryEatingOut, 100000, model.LimitMonth)
	if got := eatingOut(t, h.limits(h.alex)).Usual.Month; deref(got) != 90000 {
		t.Errorf("month %d, want 90000", deref(got))
	}
}

func TestAMonthCutByTheLookBackIsNotAveragedWithWholeOnes(t *testing.T) {
	t.Parallel()
	seen := []model.Entry{purchaseAt("2027-05-07", "Fern Books", "5942", 500),
		cafe("2027-06-01", 90000), cafe("2027-07-01", 90000), cafe("2027-08-01", 90000)}
	older := []model.Entry{cafe("2027-05-01", 90000), cafe("2027-04-01", 90000), cafe("2026-08-01", 90000)}
	for _, now := range []string{"2027-08-05T11:30:00Z", "2027-08-09T11:30:00Z"} {
		for name, entries := range map[string][]model.Entry{"nothing older": seen, "older ones stored": slices.Concat(seen, older)} {
			h := coachHome(t, now, entries...)
			h.limit(h.sam, model.LookBackQuarter)
			h.setLimit(model.CategoryEatingOut, 100000, model.LimitMonth)
			if got := eatingOut(t, h.limits(h.sam)).Usual.Month; deref(got) != 90000 {
				t.Errorf("%s, %s: month %d, want 90000", now, name, deref(got))
			}
		}
	}
}

// ratesByDay has 1.10 dollars to the euro up to 16 May 2027 and 1.20 after it, but none for 9 May.
type ratesByDay struct{}

func (ratesByDay) Wake() {}

func (ratesByDay) Rate(_ context.Context, _, _ string, day model.Date) (model.Rate, error) {
	switch {
	case day == "2027-05-09":
		return model.Rate{}, model.ErrNoRate
	case day <= "2027-05-16":
		return model.Rate{Value: 1.1, Day: day}, nil
	}
	return model.Rate{Value: 1.2, Day: day}, nil
}

func TestADayWithoutARateOrAPurchaseInSightChangesNoTranslatedLimit(t *testing.T) {
	t.Parallel()
	seen := []model.Entry{cafe("2027-05-11", 1000), cafe("2027-05-18", 1000)}
	for _, entries := range [][]model.Entry{seen, append(slices.Clone(seen), cafe("2027-03-01", 700))} {
		h := coachHome(t, friday, entries...)
		h.with(ratesByDay{})
		h.currency(h.sam, "USD")
		h.limit(h.sam, model.LookBackMonth)
		h.setLimit(model.CategoryEatingOut, 5000, model.LimitMonth)
		if got := eatingOut(t, h.limits(h.sam)); got.Spent != 2300 {
			t.Errorf("%d stored: spent %d, want 2300", len(entries), got.Spent)
		}
	}
}

func TestALimitAboveWhatTheAppCanHoldIsNotToldToBeAboveNothing(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000)
	said := func(amount model.Cents) string {
		var field *model.FieldError
		err := h.SetLimit(t.Context(), h.alex, model.CategoryEatingOut, model.LimitInput{Amount: amount, Every: model.LimitMonth})
		if !errors.As(err, &field) || field.Field != "amount" {
			t.Fatalf("%d: %v", amount, err)
		}
		return field.Message
	}
	if nothing, huge := said(0), said(model.MaxBudget+1); nothing == huge {
		t.Errorf("both told %q", huge)
	}
}

// A cent is 11.1 öre or 25 haléř: what is typed comes back from the cents it is kept in as typed, and a round
// amount that lost a little on the way comes back round.
func TestATypedAmountIsNotRoundedFurtherThanACentReaches(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		perCent     *big.Rat
		typed, told model.Cents
	}{
		{big.NewRat(111, 10), 9950, 9950},
		{big.NewRat(111, 10), 14950, 14950},
		{big.NewRat(25, 1), 9950, 9950},
		{big.NewRat(111, 10), 10000, 10000},
		{big.NewRat(500, 1), 12_000_000, 12_000_000},
		{big.NewRat(5, 1), 25005, 25005},
	} {
		s := conv{mul: c.perCent}
		kept, _ := new(big.Rat).Quo(big.NewRat(int64(c.typed), 1), c.perCent).Float64()
		if got := s.told(model.Cents(math.Round(kept))); got != c.told {
			t.Errorf("%d at %s a cent comes back as %d, want %d", c.typed, c.perCent.FloatString(1), got, c.told)
		}
	}
}

// A euro cent is five tenge and barely more than an American one.
func TestATranslatedAmountIsToTheNearestTenOnlyWhereACentIsWorthSeveralUnits(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, cafe("2027-05-03", 1000))
	h.with(dayRates{day: "2027-05-04"})
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.setLimit(model.CategoryEatingOut, 5001, model.LimitMonth)
	stored := func() model.Cents {
		all, err := h.store.Limits(t.Context())
		h.must(err)
		return all[0].Amount
	}
	rule, _, err := h.CreateRule(t.Context(), h.alex, model.RuleDraft{Contains: "cafe", Band: model.BandUnder, Amount: ptr(model.Cents(5001)), Category: model.CategoryEatingOut})
	h.must(err)

	h.currency(h.sam, "KZT")
	row := eatingOut(t, h.limits(h.sam))
	if row.Limit != 25005 || deref(row.Left) != 20005 || row.Spent != 5000 {
		t.Errorf("in tenge: limit %d, left %d, spent %d", row.Limit, deref(row.Left), row.Spent)
	}
	page, err := h.Rules(t.Context(), h.sam)
	h.must(err)
	if got := deref(page.Rules[0].Amount); got != 25005 {
		t.Errorf("the rule in tenge is under %d", got)
	}
	// Saved as shown, both are still what was stored.
	h.must(h.SetLimit(t.Context(), h.sam, model.CategoryEatingOut, model.LimitInput{Amount: row.Limit, Every: model.LimitMonth, Currency: "KZT"}))
	if got := stored(); got != 5001 {
		t.Errorf("the limit left as shown is stored as %d", got)
	}
	saved, _, err := h.UpdateRule(t.Context(), h.sam, model.RuleDraft{ID: rule.ID, Contains: "cafe", Band: model.BandUnder, Amount: page.Rules[0].Amount, Currency: "KZT", Category: model.CategoryEatingOut})
	h.must(err)
	if got := deref(saved.Amount); got != 5001 {
		t.Errorf("the rule left as shown is stored as %d", got)
	}

	h.currency(h.sam, "USD")
	h.must(h.SetLimit(t.Context(), h.sam, model.CategoryEatingOut, model.LimitInput{Amount: 2599, Every: model.LimitMonth, Currency: "USD"}))
	if got := eatingOut(t, h.limits(h.sam)).Limit; got != 2599 {
		t.Errorf("25.99 dollars is shown as %d", got)
	}
}

// 120,000 tenge at 520 to the euro, of which 146.64 is spent: what is left is the two figures shown apart, not
// the account's remainder translated and rounded by itself.
func TestWhatIsLeftIsTheShownLimitLessTheShownSpent(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, cafe("2027-05-03", 14664))
	h.with(fakeRates{"2027-05-01": 520})
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	h.setLimit(model.CategoryEatingOut, 23077, model.LimitMonth)
	h.currency(h.sam, "KZT")

	row := eatingOut(t, h.limits(h.sam))
	if row.Limit != 120000 || row.Spent != 76253 || deref(row.Left) != 43747 {
		t.Errorf("in tenge: limit %d, spent %d, left %d", row.Limit, row.Spent, deref(row.Left))
	}
	if deref(row.Own.Left) != 23077-14664 {
		t.Errorf("in the account: left %d", deref(row.Own.Left))
	}
}

// The budget runs by the month from the 20th, so both the calendar month and the week of Monday 17 May hold days
// of two periods, each with its own rate.
func TestASpendingWindowIsTranslatedAsTrendsTranslatesIt(t *testing.T) {
	t.Parallel()
	for _, every := range []model.LimitEvery{model.LimitMonth, model.LimitWeek} {
		h, _ := oneAccount(t, "2027-05-21T11:30:00Z", 100000, cafe("2027-05-18", 4500), cafe("2027-05-21", 100),
			purchaseAt("2027-05-18", "Harbour Grocer", "5411", 777), purchaseAt("2027-05-21", "Harbour Grocer", "5411", 333))
		h.setBudget(model.Rhythm{Every: model.Monthly, Day: 20})
		h.with(fakeRates{"2027-04-01": 600, "2027-05-20": 500})
		h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
		h.spendIn("Harbour Grocer", model.CategoryGroceries)
		h.setLimit(model.CategoryEatingOut, 5000, every)
		h.currency(h.sam, "KZT")

		rng := map[model.LimitEvery]model.InsightsRange{model.LimitMonth: model.InsightsMonth, model.LimitWeek: model.InsightsWeek}
		trends := func(r model.InsightsRange, category int64) model.Cents {
			page, err := h.Insights(t.Context(), h.sam, r)
			h.must(err)
			if page.Currency.Code != "KZT" {
				t.Fatalf("trends in %+v", page.Currency)
			}
			for _, c := range page.Categories {
				if c.ID == category {
					return c.Amount
				}
			}
			t.Fatalf("trends have no category %d: %+v", category, page.Categories)
			return 0
		}
		got := h.limits(h.sam)
		row := eatingOut(t, got)
		// 45 euros at 600 and 1 at 500 is over 50 euros at 500, though 46 euros is not over 50.
		if row.Spent != 27500 || row.Spent != trends(rng[every], model.CategoryEatingOut) ||
			deref(row.Left) != row.Limit-row.Spent || row.State != model.LimitOver || !row.Over && !row.Early {
			t.Errorf("by the %s: %+v left %d", every, row, deref(row.Left))
		}
		if row.Own.Spent != 4600 || deref(row.Own.Left) != 400 {
			t.Errorf("by the %s, in the account: %+v", every, row.Own)
		}
		for _, u := range got.Unset {
			if u.ID == model.CategoryGroceries && u.Spent != trends(model.InsightsMonth, u.ID) {
				t.Errorf("unset %d, trends %d", u.Spent, trends(model.InsightsMonth, u.ID))
			}
		}
	}
}

// The limit and the spending are rounded apart, and the spending can take a unit left over from the rounding of
// the others: neither makes a limit that is exactly taken read as passed.
func TestALimitExactlyTakenIsNotOverInAnotherCurrency(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		currency     string
		rates        model.Rates
		limit, spent model.Cents
		state        model.LimitState
	}{
		// 230.81 euros at 520 is 120,021 tenge spent, and the limit is told as 120,020.
		"in tenge": {"KZT", fakeRates{"2027-05-01": 520}, 23081, 23081, model.LimitCaution},
		// At 10/9 the two purchases add up to a unit more than they come to apart.
		"in dollars":            {"USD", dayRates{day: "2027-05-04"}, 4621, 4621, model.LimitCaution},
		"a cent over, in tenge": {"KZT", fakeRates{"2027-05-01": 520}, 23081, 23082, model.LimitOver},
		"a cent over, dollars":  {"USD", dayRates{day: "2027-05-04"}, 4621, 4622, model.LimitOver},
	} {
		h, _ := oneAccount(t, tuesday, 100000, cafe("2027-05-03", c.spent), purchaseAt("2027-05-03", "Harbour Grocer", "5411", 103))
		h.with(c.rates)
		h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
		h.spendIn("Harbour Grocer", model.CategoryGroceries)
		h.setLimit(model.CategoryEatingOut, c.limit, model.LimitMonth)
		h.currency(h.sam, c.currency)

		row := eatingOut(t, h.limits(h.sam))
		left := deref(row.Left)
		if row.State != c.state || left != row.Limit-row.Spent || (c.state == model.LimitOver) != (left < 0) {
			t.Errorf("%s: %s, %d of %d, left %d", name, row.State, row.Spent, row.Limit, left)
		}
	}
}
