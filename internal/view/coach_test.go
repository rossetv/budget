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

func TestCoachJudgesPurchasesAndNotBills(t *testing.T) {
	t.Parallel()
	bill := func(day model.Date, amount model.Cents) model.Entry {
		e := purchaseAt(day, "Harbour Insurance", "6300", amount)
		e.Kind = model.EntryDebit
		return e
	}
	back := func(e model.Entry) model.Entry {
		e.Credit, e.Reference, e.Kind = true, "back-"+e.Reference, model.EntryCard
		e.Creditor, e.Debtor = model.Party{}, e.Creditor
		return e
	}
	// Without a time in its reference an entry is listed within its day by that reference.
	untimed := func(reference string, e model.Entry) model.Entry {
		e.Reference = reference
		return e
	}
	// A monthly payment by card, which only its rhythm tells for a bill.
	gym := func(day model.Date, amount model.Cents) model.Entry {
		return purchaseAt(day, "Harbour Gym", "7997", amount)
	}
	const ok, near, over = model.LimitOK, model.LimitCaution, model.LimitOver
	for _, c := range []struct {
		name    string
		limit   model.Cents // 0 for none: the usual month is then 100.00 and the line 150.00
		entries []model.Entry
		state   model.LimitState
		step    int
		spent   bool
	}{
		{"a bill alone", 10000, []model.Entry{bill("2027-05-18", 15000)}, ok, 0, false},
		{"a regular payment alone", 10000, []model.Entry{gym("2027-02-18", 15000), gym("2027-03-18", 15000), gym("2027-04-18", 15000), gym("2027-05-18", 15000)}, ok, 0, false},
		{"a bill over the limit, then a purchase", 10000, []model.Entry{bill("2027-05-17", 15000), cafe("2027-05-18", 500)}, ok, 0, true},
		{"a bill near the limit, then a purchase", 10000, []model.Entry{bill("2027-05-17", 8500), cafe("2027-05-18", 500)}, ok, 0, true},
		{"a purchase over the limit on top of a bill", 10000, []model.Entry{bill("2027-05-17", 9600), cafe("2027-05-18", 500)}, over, 1, true},
		{"a purchase, then a bill over the limit", 10000, []model.Entry{cafe("2027-05-17", 8500), bill("2027-05-18", 9000)}, near, 0, true},
		{"a purchase over the limit, then a bill", 10000, []model.Entry{cafe("2027-05-17", 11000), bill("2027-05-18", 15000)}, over, 1, true},
		{"a timed purchase and an untimed bill in one day", 10000, []model.Entry{cafe("2027-05-18", 7500), untimed("reference-a", bill("2027-05-18", 3000))}, ok, 0, true},
		{"both untimed in one day, the bill's key first", 10000, []model.Entry{untimed("reference-b", cafe("2027-05-18", 7500)), untimed("reference-a", bill("2027-05-18", 3000))}, ok, 0, true},
		{"both untimed in one day, the purchase's key first", 10000, []model.Entry{untimed("reference-a", cafe("2027-05-18", 7500)), untimed("reference-b", bill("2027-05-18", 3000))}, ok, 0, true},
		{"an untimed bill, then a purchase the next day", 10000, []model.Entry{untimed("reference-a", bill("2027-05-17", 3000)), cafe("2027-05-18", 7500)}, over, 1, true},
		{"a refund after the bill", 10000, []model.Entry{cafe("2027-05-17", 11000), bill("2027-05-18", 3000), back(cafe("2027-05-19", 4000))}, ok, 0, true},
		{"a later bill paid back", 10000, []model.Entry{cafe("2027-05-17", 11000), bill("2027-05-18", 9000), back(bill("2027-05-19", 9000))}, over, 1, true},
		{"an earlier bill paid back", 10000, []model.Entry{bill("2027-05-17", 9000), back(bill("2027-05-18", 9000)), cafe("2027-05-19", 8500)}, near, 0, true},
		{"over before the week, then a bill in it", 10000, []model.Entry{cafe("2027-05-10", 11000), bill("2027-05-18", 500)}, over, 1, false},
		{"a bill over the limit, then purchases over it", 10000, []model.Entry{bill("2027-05-17", 15000), cafe("2027-05-18", 30000)}, over, 3, true},
		{"a purchase over the limit, a bill over it, then a purchase", 10000, []model.Entry{cafe("2027-05-17", 11000), bill("2027-05-18", 15000), cafe("2027-05-19", 500)}, over, 1, true},
		{"a purchase over the limit, a bill near it, then a purchase", 10000, []model.Entry{cafe("2027-05-17", 11000), bill("2027-05-18", 9000), cafe("2027-05-19", 500)}, over, 1, true},
		{"purchases brought under the limit by a refund, with a bill over it", 10000, []model.Entry{cafe("2027-05-17", 11000), bill("2027-05-18", 15000), cafe("2027-05-19", 500), back(cafe("2027-05-20", 2000))}, near, 0, true},
		{"a bill and a purchase far over the limit only together", 10000, []model.Entry{bill("2027-05-17", 9500), cafe("2027-05-18", 9500)}, over, 1, true},
		{"a bill and a purchase over the limit together, then purchases over it alone", 10000, []model.Entry{bill("2027-05-17", 9500), cafe("2027-05-18", 9500), cafe("2027-05-19", 600)}, over, 1, true},
		{"a bill, then a purchase over the limit alone", 10000, []model.Entry{bill("2027-05-17", 5000), cafe("2027-05-18", 11000)}, over, 1, true},
		{"a bill and a purchase over the limit alone, then a refund", 10000, []model.Entry{bill("2027-05-17", 5000), cafe("2027-05-18", 11000), back(cafe("2027-05-19", 2000))}, over, 1, true},
		{"a purchase near the limit, a bill near it, then a purchase", 10000, []model.Entry{cafe("2027-05-17", 8500), bill("2027-05-18", 9000), cafe("2027-05-19", 500)}, over, 1, true},
		{"no limit, a bill alone", 0, []model.Entry{cafe("2027-04-01", 10000), bill("2027-05-18", 25000)}, "", 0, false},
		{"no limit, a bill past the line, then a purchase", 0, []model.Entry{cafe("2027-04-01", 10000), bill("2027-05-17", 16000), cafe("2027-05-18", 500)}, "", 0, true},
		{"no limit, a purchase past the line on top of a bill", 0, []model.Entry{cafe("2027-04-01", 10000), bill("2027-05-17", 9000), cafe("2027-05-18", 7000)}, "", 1, true},
		{"no limit, a purchase past the line, a bill past it, then a purchase", 0, []model.Entry{cafe("2027-04-01", 10000), cafe("2027-05-17", 40000), bill("2027-05-18", 20000), cafe("2027-05-19", 500)}, "", 3, true},
		{"no limit, a bill under a day's budget past the line, then a purchase", 0, []model.Entry{cafe("2027-04-01", 10000), bill("2027-05-17", 15500), cafe("2027-05-18", 1000)}, "", 1, true},
		{"no limit, a bill and a purchase far past the line only together", 0, []model.Entry{cafe("2027-04-01", 10000), bill("2027-05-17", 14000), cafe("2027-05-18", 14000)}, "", 1, true},
		{"no limit, a purchase, then a bill past the line", 0, []model.Entry{cafe("2027-04-01", 10000), cafe("2027-05-17", 5000), bill("2027-05-18", 20000)}, "", 0, true},
	} {
		h := coachHome(t, friday, c.entries...)
		h.spendIn("Harbour Insurance", model.CategoryEatingOut)
		h.spendIn("Harbour Gym", model.CategoryEatingOut)
		if c.limit > 0 {
			h.setLimit(model.CategoryEatingOut, c.limit, model.LimitMonth)
		}
		got := lineFor(h.coachFor(h.alex), model.CategoryEatingOut)
		if got == nil || got.State != c.state || got.Step != c.step || got.Spent != c.spent {
			t.Errorf("%s: %+v, want state %q, step %d, spent %v", c.name, got, c.state, c.step, c.spent)
		}
		if c.limit == 0 {
			continue
		}
		if got != nil && (got.Share > 1) != (c.state == over) {
			t.Errorf("%s: share %v in state %q", c.name, got.Share, got.State)
		}
		h.spendIn("Tidewater Cafe", model.CategoryHealth)
		h.spendIn("Harbour Insurance", model.CategoryHealth)
		h.spendIn("Harbour Gym", model.CategoryHealth)
		h.setLimit(model.CategoryHealth, c.limit, model.LimitMonth)
		got = lineFor(h.coachFor(h.alex), model.CategoryHealth)
		if got == nil || got.State != c.state || got.Step != c.step || got.Spent != c.spent {
			t.Errorf("%s, in health: %+v, want state %q, step %d, spent %v", c.name, got, c.state, c.step, c.spent)
		}
	}
}

func TestCoachJudgesATranslatedLimitAsItStoodBeforeALaterBill(t *testing.T) {
	t.Parallel()
	// At 500/450 these amounts round so that a share of the whole comes out a cent above the limit.
	debit := purchaseAt("2027-05-19", "Harbour Insurance", "6300", 9001)
	debit.Kind = model.EntryDebit
	for _, c := range []struct {
		spent model.Cents
		state model.LimitState
	}{{10003, model.LimitCaution}, {10103, model.LimitOver}} {
		h := coachHome(t, friday, cafe("2027-05-18", c.spent), debit)
		h.spendIn("Harbour Insurance", model.CategoryEatingOut)
		h.setLimit(model.CategoryEatingOut, 10003, model.LimitWeek)
		h.View = New(h.store, func() time.Time { return h.now }, WithFX(dayRates{day: "2027-05-21"}))
		usd := "USD"
		h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Currency: &usd}))
		if got := lineFor(h.coachFor(h.sam), model.CategoryEatingOut); got == nil || got.State != c.state {
			t.Errorf("%d spent: %+v, want %s", c.spent, got, c.state)
		}
	}
}

func TestCoachLeavesOutALimitALookBackCutsWhenOnlyBillsPassIt(t *testing.T) {
	t.Parallel()
	debit := purchaseAt("2027-05-18", "Harbour Insurance", "6300", 15000)
	debit.Kind = model.EntryDebit
	seen := []model.Entry{debit, cafe("2027-05-19", 500)}
	for _, hidden := range [][]model.Entry{nil, {cafe("2027-05-03", 9000)}} {
		h := coachHome(t, friday, slices.Concat(seen, hidden)...)
		h.spendIn("Harbour Insurance", model.CategoryEatingOut)
		h.setLimit(model.CategoryEatingOut, 10000, model.LimitMonth)
		h.limit(h.sam, model.LookBackPeriod)
		if got := h.coachFor(h.sam).Lines; len(got) != 0 {
			t.Errorf("%d hidden: %+v", len(hidden), got)
		}
	}
}

func TestCoachTellsALimitALookBackCutsWhenPurchasesPassIt(t *testing.T) {
	t.Parallel()
	debit := purchaseAt("2027-05-18", "Harbour Insurance", "6300", 15000)
	debit.Kind = model.EntryDebit
	seen := []model.Entry{debit, cafe("2027-05-19", 11000)}
	want := model.CoachLine{Category: model.CategoryEatingOut, Set: true, First: "2027-05-01", State: model.LimitOver, Share: 1.1, Step: 1, Spent: true}
	for _, hidden := range [][]model.Entry{nil, {cafe("2027-05-03", 9000)}} {
		h := coachHome(t, friday, slices.Concat(seen, hidden)...)
		h.spendIn("Harbour Insurance", model.CategoryEatingOut)
		h.setLimit(model.CategoryEatingOut, 10000, model.LimitMonth)
		h.limit(h.sam, model.LookBackPeriod)
		if got := h.coachFor(h.sam).Lines; len(got) != 1 || got[0] != want {
			t.Errorf("%d hidden: %+v, want %+v", len(hidden), got, want)
		}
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

func TestALookBackThatHidesNothingChangesNoFigure(t *testing.T) {
	t.Parallel()
	daily := func(first model.Date) (out []model.Entry) {
		for d := first; d <= "2027-05-21"; d = d.AddDays(1) {
			out = append(out, cafe(d, 1000))
		}
		return out
	}
	home := func(t *testing.T, back model.LookBack, entries ...model.Entry) *home {
		h, conn := oneAccount(t, friday, 100000)
		h.must(h.store.SetMerchantCategory(t.Context(), "Tidewater Cafe", ptr(model.CategoryEatingOut)))
		h.read(conn, counted("main", 100000, entries...))
		h.weeklyBudget(7000)
		h.limit(h.sam, back)
		return h
	}
	debit := cafe("2027-05-10", 900)
	debit.Kind, debit.Creditor.Name = model.EntryDebit, "Northwind Power"
	for _, c := range []struct {
		name        string
		entries     []model.Entry
		back        model.LookBack
		week, month model.Cents // the usual ones of eating out, -1 for none
		quiet       int
		fourth      int
	}{
		{"since the first of April, a year", daily("2027-04-01"), model.LookBackYear, 7000, 30000, 0, 0},
		{"since the fifth of April, a year", daily("2027-04-05"), model.LookBackYear, 7000, -1, 0, 0},
		{"since a Wednesday, a month", daily("2027-04-28"), model.LookBackMonth, 7000, -1, 0, 0},
		{"since the tenth of May, a month", daily("2027-05-10"), model.LookBackMonth, 7000, -1, 0, 0},
		{"four visits in the first week, a year", daily("2027-05-18"), model.LookBackYear, -1, -1, 0, 0},
		{"five weeks before the fourth visit, a year", append(daily("2027-05-18"), purchaseAt("2027-04-17", "Fern Books", "5942", 500)), model.LookBackYear, -1, -1, 0, 1},
		{"only a bill, a year", []model.Entry{debit}, model.LookBackYear, -1, -1, 11, 0},
	} {
		h := home(t, c.back, c.entries...)
		limits, coach := h.limits(h.sam), *h.coachFor(h.sam)
		if want := h.limits(h.alex); !reflect.DeepEqual(limits, want) {
			t.Errorf("%s: limits %+v, the admin's %+v", c.name, limits, want)
		}
		if want := *h.coachFor(h.alex); !reflect.DeepEqual(coach, want) {
			t.Errorf("%s: coach %+v, the admin's %+v", c.name, coach, want)
		}
		for _, u := range limits.Unset {
			if u.ID == model.CategoryEatingOut && (deref(u.Usual.Week) != c.week || deref(u.Usual.Month) != c.month) {
				t.Errorf("%s: usual week %d and month %d, want %d and %d", c.name, deref(u.Usual.Week), deref(u.Usual.Month), c.week, c.month)
			}
		}
		if line := lineFor(&coach, model.CategoryEatingOut); line != nil && line.Step != 0 {
			t.Errorf("%s: step %d", c.name, line.Step)
		}
		fourth := 0
		for _, m := range coach.Marks {
			if m.Kind == model.MarkFourth {
				fourth++
			}
		}
		if coach.Quiet != c.quiet || fourth != c.fourth {
			t.Errorf("%s: %d quiet days and %d fourth visits, want %d and %d", c.name, coach.Quiet, fourth, c.quiet, c.fourth)
		}

		h = home(t, c.back, append(slices.Clone(c.entries), cafe("2026-03-01", 700))...)
		if got := h.limits(h.sam); !reflect.DeepEqual(got, limits) {
			t.Errorf("%s: limits %+v with an older purchase, %+v without", c.name, got, limits)
		}
		if got := *h.coachFor(h.sam); !reflect.DeepEqual(got, coach) {
			t.Errorf("%s: coach %+v with an older purchase, %+v without", c.name, got, coach)
		}
	}
}

func TestCoachCountsNoQuietDaysWithoutAPurchaseInSight(t *testing.T) {
	t.Parallel()
	for _, entries := range [][]model.Entry{nil, {cafe("2027-03-01", 700)}} {
		h := coachHome(t, friday, entries...)
		h.limit(h.sam, model.LookBackMonth)
		if got := h.coachFor(h.sam); got.Quiet != 0 || got.Since != "" {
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
