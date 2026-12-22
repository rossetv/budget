package view

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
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
	if row.Spent != 9600 || row.Left != 2400 || row.State != model.LimitCaution || row.Last != "2027-05-31" || row.Since != "" {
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
	if row.Spent != 1500 || row.Left != 3500 || row.State != model.LimitOK || row.Last != "2027-05-09" {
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
