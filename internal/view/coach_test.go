package view

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// friday is in the week that began on Monday 17 May 2027.
const friday = "2027-05-21T11:30:00Z"

func (h *home) coachFor(p model.Person) *model.Coach {
	h.t.Helper()
	got := h.period(p, 0).Coach
	if got == nil {
		h.t.Fatal("no coach")
	}
	return got
}

// coachHome has a weekly budget of 70.00, 10.00 a day, from the beginning, and these purchases at a cafe in
// eating out.
func coachHome(t *testing.T, now string, entries ...model.Entry) *home {
	t.Helper()
	h, _ := oneAccount(t, now, 100000, entries...)
	h.weeklyBudget(7000)
	h.spendIn("Tidewater Cafe", model.CategoryEatingOut)
	return h
}

func lineFor(c *model.Coach, category int64) *model.CoachLine {
	for i, l := range c.Lines {
		if l.Category == category {
			return &c.Lines[i]
		}
	}
	return nil
}

// kinds gives the marks by the day of their purchase.
func (h *home) kinds(p model.Person) map[model.Date]model.CoachMarkKind {
	h.t.Helper()
	day := map[string]model.Date{}
	for _, b := range h.purchases(p).Purchases {
		day[b.ID] = b.Date
	}
	out := map[model.Date]model.CoachMarkKind{}
	for _, m := range h.coachFor(p).Marks {
		out[day[m.ID]] = m.Kind
	}
	return out
}

func TestCoachGradesALimit(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		spent model.Cents
		state model.LimitState
		step  int
		share float64
	}{
		{7900, model.LimitOK, 0, 0.79},
		{8000, model.LimitCaution, 0, 0.8},
		{10000, model.LimitCaution, 0, 1},
		{10100, model.LimitOver, 1, 1.01},
		{12500, model.LimitOver, 1, 1.25},
		{12600, model.LimitOver, 2, 1.26},
		{16000, model.LimitOver, 2, 1.6},
		{16100, model.LimitOver, 3, 1.61},
	} {
		h := coachHome(t, friday, cafe("2027-05-18", c.spent))
		h.setLimit(model.CategoryEatingOut, 10000, model.LimitWeek)
		want := model.CoachLine{Category: model.CategoryEatingOut, Set: true, First: "2027-05-17", State: c.state, Share: c.share, Step: c.step, Spent: true}
		if got := h.coachFor(h.alex); got.Week != "2027-05-17" || len(got.Lines) != 1 || got.Lines[0] != want {
			t.Errorf("%d spent: week %s, lines %+v, want %+v", c.spent, got.Week, got.Lines, want)
		}
	}
}

func TestCoachDrawsTheLineFromTheUsualMonthWithoutALimit(t *testing.T) {
	t.Parallel()
	// April took 100.00, so the line is 150.00, and it must be passed by a day's 10.00 of the budget.
	for _, c := range []struct {
		spent model.Cents
		step  int
	}{{15999, 0}, {16000, 1}, {19000, 2}, {25000, 3}} {
		h := coachHome(t, friday, cafe("2027-04-01", 10000), cafe("2027-05-18", c.spent))
		line := lineFor(h.coachFor(h.alex), model.CategoryEatingOut)
		if line == nil || line.Set || line.State != "" || line.First != "2027-05-01" || line.Step != c.step {
			t.Errorf("%d spent: %+v", c.spent, line)
		}
	}
	h := coachHome(t, friday, cafe("2027-05-18", 25000))
	if got := h.coachFor(h.alex).Lines; len(got) != 0 {
		t.Errorf("with no usual month: %+v", got)
	}
}

func TestCoachDrawsNoUsualLineForHealthBillsCashOrFees(t *testing.T) {
	t.Parallel()
	h := coachHome(t, friday, cafe("2027-04-01", 10000), cafe("2027-05-18", 25000))
	for _, category := range []int64{model.CategoryHealth, model.CategoryBills, model.CategoryCash, model.CategoryFees} {
		h.spendIn("Tidewater Cafe", category)
		if got := h.coachFor(h.alex).Lines; len(got) != 0 {
			t.Errorf("category %d: %+v", category, got)
		}
		h.setLimit(category, 1000, model.LimitMonth)
		if got := lineFor(h.coachFor(h.alex), category); got == nil || got.Step != 3 {
			t.Errorf("category %d with a limit: %+v", category, got)
		}
		h.must(h.store.RemoveLimit(t.Context(), category))
	}
}

func TestCoachOrdersLinesByMoneyOverNotByShare(t *testing.T) {
	t.Parallel()
	h := coachHome(t, friday, cafe("2027-05-18", 3000), purchaseAt("2027-05-18", "Fern Books", "5942", 54000))
	h.spendIn("Fern Books", model.CategoryShopping)
	h.setLimit(model.CategoryEatingOut, 1000, model.LimitWeek)
	h.setLimit(model.CategoryShopping, 50000, model.LimitWeek)
	got := h.coachFor(h.alex).Lines
	if len(got) != 2 || got[0].Category != model.CategoryShopping || got[1].Category != model.CategoryEatingOut {
		t.Errorf("%+v", got)
	}
}

func TestCoachTakesARefundOffTheLine(t *testing.T) {
	t.Parallel()
	back := cafe("2027-05-19", 2000)
	back.Credit, back.Reference = true, "refund-1"
	back.Creditor, back.Debtor = model.Party{}, back.Creditor
	h := coachHome(t, friday, cafe("2027-05-18", 11000), back)
	h.setLimit(model.CategoryEatingOut, 10000, model.LimitWeek)
	line := lineFor(h.coachFor(h.alex), model.CategoryEatingOut)
	if line == nil || line.State != model.LimitCaution || line.Step != 0 {
		t.Errorf("%+v", line)
	}
}

func TestCoachSaysWhetherAMonthLimitWasSpentOnSinceTheWeekBegan(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		entries []model.Entry
		want    bool
	}{
		{[]model.Entry{cafe("2027-05-10", 12000)}, false},
		{[]model.Entry{cafe("2027-05-10", 12000), cafe("2027-05-17", 100)}, true},
	} {
		h := coachHome(t, friday, c.entries...)
		h.setLimit(model.CategoryEatingOut, 10000, model.LimitMonth)
		line := lineFor(h.coachFor(h.alex), model.CategoryEatingOut)
		if line == nil || line.Spent != c.want || line.Step != 1 {
			t.Errorf("%+v, want spent %v", line, c.want)
		}
	}
}

func TestCoachMarksTheFourthVisitOnly(t *testing.T) {
	t.Parallel()
	// An old purchase elsewhere puts five weeks in sight.
	old := purchaseAt("2027-03-01", "Fern Books", "5942", 500)
	week := []model.Entry{cafe("2027-05-17", 301), cafe("2027-05-18", 302), cafe("2027-05-19", 303), cafe("2027-05-20", 304), cafe("2027-05-21", 305)}
	before := func(n int) (out []model.Entry) {
		for i := range n {
			out = append(out, cafe(model.Date("2027-04-20").AddDays(i), model.Cents(400+i)))
		}
		return out
	}
	for _, c := range []struct {
		name    string
		entries []model.Entry
		want    map[model.Date]model.CoachMarkKind
	}{
		{"three", week[:3], map[model.Date]model.CoachMarkKind{}},
		{"five", week, map[model.Date]model.CoachMarkKind{"2027-05-20": model.MarkFourth}},
		{"two above the average", append(before(8), week[:4]...), map[model.Date]model.CoachMarkKind{"2027-05-20": model.MarkFourth}},
		{"under two above it", append(before(9), week[:4]...), map[model.Date]model.CoachMarkKind{}},
	} {
		h := coachHome(t, friday, append([]model.Entry{old}, c.entries...)...)
		if got := h.kinds(h.alex); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	h := coachHome(t, friday, week...)
	if got := h.kinds(h.alex); len(got) != 0 {
		t.Errorf("with under five weeks in sight: %v", got)
	}
}

func TestCoachMarksBillsAndSparesHealth(t *testing.T) {
	t.Parallel()
	debit := purchaseAt("2027-05-17", "Northwind Power", "4900", 4000)
	debit.Kind = model.EntryDebit
	healthDebit := purchaseAt("2027-05-18", "Willow Clinic", "8011", 4100)
	healthDebit.Kind = model.EntryDebit
	rent := func(day model.Date) model.Entry { return purchaseAt(day, "Elm Lettings", "6513", 90000) }
	h := coachHome(t, friday, debit, healthDebit, rent("2027-02-19"), rent("2027-03-19"), rent("2027-04-19"), rent("2027-05-19"),
		purchaseAt("2027-05-20", "Fibre Co", "4814", 3000), cafe("2027-05-21", 500))
	h.spendIn("Willow Clinic", model.CategoryHealth)
	h.spendIn("Fibre Co", model.CategoryBills)
	want := map[model.Date]model.CoachMarkKind{
		"2027-05-17": model.MarkBill, "2027-05-18": model.MarkSpared, "2027-05-19": model.MarkBill, "2027-05-20": model.MarkBill,
	}
	if got := h.kinds(h.alex); !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestCoachCountsQuietDays(t *testing.T) {
	t.Parallel()
	debit := cafe("2027-05-20", 900)
	debit.Kind, debit.Creditor.Name = model.EntryDebit, "Northwind Power"
	for _, c := range []struct {
		last  model.Date
		quiet int
		since model.Date
	}{
		{"2027-05-21", 0, ""},
		{"2027-05-20", 0, ""},
		{"2027-05-18", 2, "2027-05-19"},
		{"2027-05-17", 3, "2027-05-18"},
		{"2027-05-13", 7, "2027-05-14"},
	} {
		entries := []model.Entry{cafe(c.last, 1200)}
		// A bill on the last quiet day breaks no run.
		if c.quiet > 0 {
			entries = append(entries, debit)
		}
		h := coachHome(t, friday, entries...)
		if got := h.coachFor(h.alex); got.Quiet != c.quiet || got.Since != c.since {
			t.Errorf("last spent %s: %d since %q, want %d since %q", c.last, got.Quiet, got.Since, c.quiet, c.since)
		}
	}
	h := coachHome(t, friday, cafe("2027-05-10", 1200))
	h.now = h.now.AddDate(0, 0, 1)
	if got := h.coachFor(h.alex); got.Quiet != 0 || got.Since != "" {
		t.Errorf("with the bank not read today: %+v", got)
	}
}

func TestCoachTellsWhatWasLeftOfTheWeekBefore(t *testing.T) {
	t.Parallel()
	old := cafe("2027-04-05", 100)
	for _, c := range []struct{ spent, left model.Cents }{{7000, 0}, {6999, 1}} {
		h := coachHome(t, friday, old, cafe("2027-05-11", c.spent))
		want := model.CoachBefore{First: "2027-05-10", Every: model.Weekly, LeftOver: c.left}
		if got := h.coachFor(h.alex).Before; got == nil || *got != want {
			t.Errorf("%d spent: %+v, want %+v", c.spent, got, want)
		}
	}

	h := coachHome(t, friday, old, cafe("2027-05-11", 1000))
	for back, told := range map[model.LookBack]bool{model.LookBackPeriod: false, model.LookBackMonth: true, model.LookBackEverything: true} {
		h.limit(h.sam, back)
		if got := h.coachFor(h.sam).Before; (got != nil) != told {
			t.Errorf("look-back %s: %+v", back, got)
		}
	}
	h.trackFrom("2027-05-12")
	if got := h.coachFor(h.alex).Before; got != nil {
		t.Errorf("cut by the tracking start: %+v", got)
	}
}

func TestCoachGivesNoLineWhereALookBackCutsTheWindow(t *testing.T) {
	t.Parallel()
	h := coachHome(t, friday, cafe("2027-04-01", 10000), cafe("2027-05-03", 100), cafe("2027-05-18", 500))
	h.setLimit(model.CategoryEatingOut, 10000, model.LimitMonth)
	h.limit(h.sam, model.LookBackPeriod)
	if got := h.coachFor(h.sam).Lines; len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestCoachIsTheSameWhetherOrNotSomethingIsHidden(t *testing.T) {
	t.Parallel()
	rent := func(day model.Date) model.Entry { return purchaseAt(day, "Elm Lettings", "6513", 90000) }
	seen := []model.Entry{rent("2027-05-19"), cafe("2027-05-17", 301), cafe("2027-05-18", 302)}
	hidden := []model.Entry{rent("2027-02-19"), rent("2027-03-19"), rent("2027-04-19"), cafe("2027-05-10", 9000), cafe("2027-04-01", 50)}
	answer := func(entries []model.Entry) model.Coach {
		h := coachHome(t, friday, entries...)
		h.setLimit(model.CategoryEatingOut, 500, model.LimitWeek)
		h.limit(h.sam, model.LookBackPeriod)
		got := *h.coachFor(h.sam)
		got.Marks = slices.Clone(got.Marks)
		return got
	}
	with, without := answer(slices.Concat(seen, hidden)), answer(seen)
	if !reflect.DeepEqual(with, without) {
		t.Errorf("with hidden purchases %+v, without %+v", with, without)
	}
}

func TestCoachAndLimitsDoNotTellWhetherSomethingOlderIsStored(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, now string
		seen      []model.Entry
	}{
		{"a month begins before the first visible purchase", "2027-05-03T11:30:00Z", []model.Entry{cafe("2027-04-03", 1000), cafe("2027-05-02", 5000)}},
		{"nothing visible where the look-back begins", "2027-05-03T11:30:00Z", []model.Entry{cafe("2027-04-12", 1000), cafe("2027-05-02", 5000)}},
		{"nothing visible before this week", friday, []model.Entry{cafe("2027-05-18", 500)}},
	} {
		answer := func(entries ...model.Entry) (model.Coach, model.Limits) {
			h := coachHome(t, c.now, entries...)
			h.limit(h.sam, model.LookBackMonth)
			limits, err := h.Limits(t.Context(), h.sam)
			h.must(err)
			return *h.coachFor(h.sam), limits
		}
		coach, limits := answer(c.seen...)
		hiddenCoach, hiddenLimits := answer(append(slices.Clone(c.seen), cafe("2027-03-01", 700))...)
		if !reflect.DeepEqual(hiddenCoach, coach) {
			t.Errorf("%s: coach %+v with an older purchase, %+v without", c.name, hiddenCoach, coach)
		}
		if !reflect.DeepEqual(hiddenLimits, limits) {
			t.Errorf("%s: limits %+v with an older purchase, %+v without", c.name, hiddenLimits, limits)
		}
	}
}

func TestCoachCountsQuietDaysFromWhereALookBackBegins(t *testing.T) {
	t.Parallel()
	debit := cafe("2027-04-20", 900)
	debit.Kind, debit.Creditor.Name = model.EntryDebit, "Northwind Power"
	for _, entries := range [][]model.Entry{{debit}, {debit, cafe("2027-03-01", 700)}} {
		h := coachHome(t, friday, entries...)
		h.limit(h.sam, model.LookBackMonth)
		if got := h.coachFor(h.sam); got.Quiet != 32 || got.Since != "2027-04-19" {
			t.Errorf("%d stored: %d since %q", len(entries), got.Quiet, got.Since)
		}
	}
}

func TestCoachSpeaksThePersonsCurrency(t *testing.T) {
	t.Parallel()
	h := coachHome(t, friday, cafe("2027-04-05", 100), cafe("2027-05-11", 6000), cafe("2027-05-18", 500))
	h.View = New(h.store, func() time.Time { return h.now }, WithFX(dayRates{day: "2027-05-21"}))
	usd := "USD"
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Currency: &usd}))
	// 10.00 left at 500/450.
	if got := h.coachFor(h.sam).Before; got == nil || got.LeftOver != 1111 {
		t.Errorf("%+v", got)
	}
}

func TestCoachIsOnlyForTheCurrentPeriodOfThePage(t *testing.T) {
	t.Parallel()
	h := coachHome(t, friday, cafe("2027-05-11", 1000), cafe("2027-05-18", 500))
	if got := h.period(h.alex, 1).Coach; got != nil {
		t.Errorf("an earlier period: %+v", got)
	}
	page, err := h.PeriodBoth(t.Context(), h.alex, 0)
	h.must(err)
	if page.Coach != nil {
		t.Errorf("for Claude: %+v", page.Coach)
	}
}

type noLimits struct{ model.Store }

func (noLimits) Limits(context.Context) ([]model.CategoryLimit, error) {
	return nil, errors.New("no limits to be had")
}

func TestAPageWhoseCoachFailsStillShows(t *testing.T) {
	t.Parallel()
	h := coachHome(t, friday, cafe("2027-05-18", 500))
	h.View = New(noLimits{h.store}, func() time.Time { return h.now })
	page := h.period(h.alex, 0)
	if page.Coach != nil || page.Period == nil || page.Period.Spent != 500 {
		t.Errorf("coach %+v, period %+v", page.Coach, page.Period)
	}
}
