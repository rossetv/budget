package rules

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func TestTheTopUpIsLearntFromItsHistory(t *testing.T) {
	cases := []struct {
		name  string
		build func(h *history)
		asOf  string
		want  []model.Cents // the budget of every stored week, oldest first
	}{
		{"three weeks are enough, and earlier weeks are cut the same way", func(h *history) {
			h.buy("2026-02-19 12:00", 500)
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000)
		}, "2026-03-18 12:00", []model.Cents{0, 0, 45000, 45000, 45000}},
		{"a new amount counts from its first week", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 45000, 48000)
		}, "2026-04-01 12:00", []model.Cents{45000, 45000, 45000, 45000, 48000}},
		{"a new amount does not count while the old one still arrives", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000)
			h.pocketIn("savings", "2026-03-25 07:40", 45000)
			h.weekly(firstWednesday.AddDays(21), "07:10", 48000, 48000, 48000, 48000)
		}, "2026-04-15 12:00", []model.Cents{45000, 45000, 45000, 45000, 48000, 48000, 48000}},
		{"after a change, the old amount sent by hand is not the top-up", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 48000, 48000, 48000)
			h.pocketIn("savings", "2026-04-01 16:00", 45000)
		}, "2026-04-08 12:00", []model.Cents{45000, 45000, 45000, 48000, 48000, 48000}},
		{"a skipped week has no budget, whatever else the pocket sends that week", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 0, 45000)
			h.pocketIn("savings", "2026-03-27 09:00", 13000)
			h.pocketIn("savings", "2026-03-30 09:00", 45000)
		}, "2026-04-01 12:00", []model.Cents{45000, 45000, 45000, 0, 45000}},
		{"another pocket on the day does not stand in for it", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 0)
			h.pocketIn("holidays", "2026-03-25 07:10", 13000)
		}, "2026-03-25 12:00", []model.Cents{45000, 45000, 45000, 0}},
		{"a week paid twice counts once", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000)
			h.pocketIn("savings", "2026-03-11 15:00", 45000)
		}, "2026-03-18 12:00", []model.Cents{45000, 45000, 45000}},
		{"a stray transfer nearer the usual time does not displace the usual amount", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000)
			h.pocketIn("savings", "2026-03-25 09:40", 45000)
			h.pocketIn("savings", "2026-03-25 07:10", 6000)
		}, "2026-03-25 12:00", []model.Cents{45000, 45000, 45000, 45000}},
		{"of two new amounts the one nearest the usual time counts", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000)
			h.pocketIn("savings", "2026-03-25 12:00", 52000)
			h.pocketIn("savings", "2026-03-25 07:40", 48000)
		}, "2026-03-25 13:00", []model.Cents{45000, 45000, 45000, 48000}},
		{"of two weekly transfers on one day the one nearest the usual time counts", func(h *history) {
			h.weekly(firstWednesday, "15:00", 6000, 6000, 6000, 6000)
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 45000)
		}, "2026-03-25 16:00", []model.Cents{45000, 45000, 45000, 45000}},
		{"a small weekly transfer does not win when the top-up skips weeks", func(h *history) {
			h.weekly(firstWednesday.AddDays(1), "09:00", 2000, 2000, 2000, 2000, 2000, 2000)
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 0, 45000, 0)
		}, "2026-04-09 12:00", []model.Cents{45000, 45000, 45000, 0, 45000, 0}},
		{"a few larger transfers that brought less in all do not win", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 45000, 45000, 45000)
			h.weekly(firstWednesday.AddDays(2), "09:00", 80000, 80000, 80000)
		}, "2026-04-08 12:00", []model.Cents{45000, 45000, 45000, 45000, 45000, 45000}},
	}
	for _, c := range cases {
		h := newHistory(t)
		c.build(h)
		r := h.asOf(c.asOf)
		if got := budgets(r); !slices.Equal(got, c.want) || r.Period(0).First.Weekday() != time.Wednesday {
			t.Errorf("%s: got %v from %s, want %v", c.name, got, r.Period(0).First.Weekday(), c.want)
		}
	}
}

func TestNothingClaimsABudgetUntilATransferRepeatsWeekly(t *testing.T) {
	cases := []struct {
		name  string
		build func(h *history)
	}{
		{"twice", func(h *history) { h.weekly(firstWednesday, "07:10", 45000, 45000) }},
		{"every second week", func(h *history) { h.weekly(firstWednesday, "07:10", 45000, 0, 45000, 0, 45000, 0, 45000) }},
		{"another amount each week", func(h *history) { h.weekly(firstWednesday, "07:10", 45000, 12000, 8000, 31000) }},
		{"three times in two weeks", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000)
			h.weekly(firstWednesday.AddDays(7), "15:00", 45000)
		}},
		{"two days running and once more weeks later", func(h *history) {
			h.days("2026-03-03 08:00", "2026-03-04 08:00", "2026-04-10 08:00")
		}},
		{"two Mondays running and once more weeks later", func(h *history) {
			h.days("2026-02-23 08:00", "2026-03-02 08:00", "2026-04-13 08:00")
		}},
		{"two months running and once more two months later", func(h *history) {
			h.days("2026-01-16 08:00", "2026-02-16 08:00", "2026-04-16 08:00")
		}},
		{"from someone else", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 45000)
			h.Traces = nil
		}},
	}
	for _, c := range cases {
		h := newHistory(t)
		c.build(h)
		h.balance(52000)
		r := h.asOf("2026-04-16 12:00")
		now := r.Now()
		if r.Period(0).First != "2026-04-13" || now.BudgetLeft != 0 || now.Extra != 52000 {
			t.Errorf("%s: the week starts on %s with %d of %d left", c.name, r.Period(0).First, now.BudgetLeft, now.Balance)
		}
		for i, amount := range budgets(r) {
			if amount != 0 {
				t.Errorf("%s: week %d claims %d", c.name, i, amount)
			}
		}
	}
}

func TestADailyTopUpGivesDailyPeriods(t *testing.T) {
	h := newHistory(t)
	for i := range 5 {
		h.pocketIn("savings", string(model.Date("2026-06-01").AddDays(i))+" 06:00", 4000)
	}
	h.buy("2026-06-05 09:00", 1500)
	h.balance(9000)
	r := h.asOf("2026-06-05 12:00")
	p, now := r.Period(0), r.Now()
	if p.First != "2026-06-05" || p.Every != model.Daily || p.Budget == nil || *p.Budget != 4000 || now.BudgetLeft != 2500 || now.Pace != nil {
		t.Errorf("period %+v, now %+v", p, now)
	}
	if r.Budget().Rhythm != (model.Rhythm{Every: model.Daily}) {
		t.Errorf("rhythm %+v", r.Budget().Rhythm)
	}
}

func TestAMonthlyTopUpKeepsItsDayThroughWeekendsAndHolidays(t *testing.T) {
	h := newHistory(t)
	// Meant for the 28th: a Saturday in February and in March 2026, so once early and once late.
	for _, day := range []string{"2026-01-28", "2026-02-27", "2026-03-30", "2026-04-28"} {
		h.pocketIn("savings", day+" 07:00", 150000)
	}
	r := h.asOf("2026-05-02 12:00")
	if got, want := firsts(r), []model.Date{"2026-01-28", "2026-02-28", "2026-03-28", "2026-04-28"}; !slices.Equal(got, want) {
		t.Errorf("months start on %v, want %v", got, want)
	}
	if got := budgets(r); !slices.Equal(got, []model.Cents{150000, 150000, 150000, 150000}) {
		t.Errorf("budgets %v", got)
	}
	if rh := r.Budget().Rhythm; rh != (model.Rhythm{Every: model.Monthly, Day: 28}) {
		t.Errorf("rhythm %+v", rh)
	}
	// 28 June 2026 is a Sunday, so its top-up comes on the Friday before, and is Extra until the month begins.
	h.pocketIn("savings", "2026-05-28 07:00", 150000)
	h.pocketIn("savings", "2026-06-26 07:00", 150000)
	h.balance(170000)
	early := h.asOf("2026-06-26 18:00")
	if p := early.Period(0); p.First != "2026-05-28" || *p.Budget != 150000 || early.Now().BudgetLeft != 150000 || early.Now().Extra != 20000 {
		t.Errorf("on the 26th the month is %+v with %+v", p, early.Now())
	}
	if p := h.asOf("2026-06-28 18:00").Period(0); p.First != "2026-06-28" || *p.Budget != 150000 {
		t.Errorf("on the 28th the month is %+v", p)
	}
}

func TestAShiftCountsOnlyForTheSameAmountWithNoneOnTheDay(t *testing.T) {
	h := newHistory(t)
	h.weekly(firstWednesday, "07:10", 45000, 45000, 45000)
	h.pocketIn("savings", "2026-03-24 09:00", 6000)  // a stray the day before
	h.pocketIn("savings", "2026-03-26 09:00", 45000) // the usual amount, late
	h.pocketIn("savings", "2026-03-31 09:00", 45000) // early, the day before its own
	h.pocketIn("savings", "2026-04-01 07:10", 45000)
	r := h.asOf("2026-04-02 12:00")
	if got := budgets(r); !slices.Equal(got, []model.Cents{45000, 45000, 45000, 45000, 45000}) {
		t.Errorf("budgets %v", got)
	}
}

func TestATopUpThatMovesCountsFromTheFirstOfTwo(t *testing.T) {
	const e = model.Cents(45000)
	// Four Wednesdays, the last on 25 March.
	cases := []struct {
		name   string
		build  func(h *history)
		asOf   string
		firsts []model.Date
		want   []model.Cents
	}{
		{"another pocket, once", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-01", "09:00", e)
		}, "2026-04-02 12:00", nil, []model.Cents{e, e, e, e, 0}},
		{"another pocket, twice", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-01", "09:00", e, e)
		}, "2026-04-09 12:00", nil, []model.Cents{e, e, e, e, e, e}},
		{"another pocket, while the old one still comes", func(h *history) {
			h.weekly("2026-04-01", "07:10", e, e)
			h.weeklyFrom("holidays", "2026-04-01", "09:00", e, e)
		}, "2026-04-09 12:00", nil, []model.Cents{e, e, e, e, e, e}},
		{"two days later, which a weekend explains", func(h *history) {
			h.weekly("2026-04-03", "07:10", e, e)
		}, "2026-04-11 12:00", nil, []model.Cents{e, e, e, e, e, e}},
		{"another weekday, twice", func(h *history) {
			h.weekly("2026-04-04", "07:10", e, e)
		}, "2026-04-12 12:00", []model.Date{"2026-03-04", "2026-03-11", "2026-03-18", "2026-03-25", "2026-04-01", "2026-04-04", "2026-04-11"}, []model.Cents{e, e, e, e, 0, e, e}},
		{"another weekday, while the old one comes back between", func(h *history) {
			h.weekly("2026-03-28", "07:10", e, e)
			h.weekly("2026-04-01", "07:10", e)
		}, "2026-04-05 12:00", nil, []model.Cents{e, e, e, e, e}},
		{"someone else, twice", func(h *history) {
			h.paid("Sample Studio", "2026-04-01 09:00", e)
			h.paid("Sample Studio", "2026-04-08 09:00", e)
		}, "2026-04-09 12:00", nil, []model.Cents{e, e, e, e, 0, 0}},
		{"another pocket, twice, the second before the old one's shift is over", func(h *history) {
			h.weeklyFrom("holidays", "2026-03-26", "09:00", e, e)
		}, "2026-04-02 12:00", []model.Date{"2026-03-04", "2026-03-11", "2026-03-18", "2026-03-25", "2026-04-01"}, []model.Cents{e, e, e, e, 0}},
		{"another pocket, twice, once the old one's shift is over", func(h *history) {
			h.weeklyFrom("holidays", "2026-03-26", "09:00", e, e)
		}, "2026-04-04 12:00", []model.Date{"2026-03-04", "2026-03-11", "2026-03-18", "2026-03-25", "2026-03-26", "2026-04-02"}, []model.Cents{e, e, e, e, e, e}},
		{"the old one comes once after the new one took over", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-01", "09:00", e, e)
			h.weekly("2026-04-15", "07:10", e)
		}, "2026-04-16 12:00", nil, []model.Cents{e, e, e, e, e, e, 0}},
		{"two others, the first to run twice wins", func(h *history) {
			h.Accounts = append(h.Accounts, model.Account{Hash: "spare", Connection: 1, Holder: "Alex Example", Name: "Spare", OtherID: "S-3", Currency: "EUR", State: model.AccountOpen})
			h.weeklyFrom("spare", "2026-04-03", "09:00", e, e)
			h.weeklyFrom("holidays", "2026-04-01", "09:00", e, e)
		}, "2026-04-12 12:00", []model.Date{"2026-03-04", "2026-03-11", "2026-03-18", "2026-03-25", "2026-04-01", "2026-04-08"}, []model.Cents{e, e, e, e, e, e}},
		{"another pocket and amount, three times", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-01", "09:00", 52000, 52000, 52000)
		}, "2026-04-16 12:00", nil, []model.Cents{e, e, e, e, 52000, 52000, 52000}},
		{"another pocket and amount, after coming beside it", func(h *history) {
			h.weeklyFrom("holidays", "2026-03-25", "09:00", 30000, 30000, 30000, 30000)
		}, "2026-04-16 12:00", nil, []model.Cents{e, e, e, e, 0, 0, 0}},
	}
	for _, c := range cases {
		h := newHistory(t)
		h.weekly(firstWednesday, "07:10", e, e, e, e)
		c.build(h)
		r := h.asOf(c.asOf)
		if got := budgets(r); !slices.Equal(got, c.want) || c.firsts != nil && !slices.Equal(firsts(r), c.firsts) {
			t.Errorf("%s: got %v from %v, want %v", c.name, got, firsts(r), c.want)
		}
	}
}

func TestAPickFollowsItsAmountButNeverMoves(t *testing.T) {
	h := usual(t)
	h.weekly("2026-04-01", "07:10", 48000)
	h.weeklyFrom("holidays", "2026-04-08", "07:10", 48000, 48000)
	if got := budgets(h.asOf("2026-04-16 12:00")); !slices.Equal(got, []model.Cents{45000, 45000, 45000, 45000, 48000, 48000, 48000}) {
		t.Errorf("the app's own choice gives %v", got)
	}
	status := h.asOf("2026-04-16 12:00").Budget()
	savings := slices.IndexFunc(status.Transfers, func(t model.RegularTransfer) bool { return t.From == "Sample Savings" })
	if savings < 0 || status.Transfers[savings].InUse {
		t.Fatalf("transfers %+v", status.Transfers)
	}
	h.Budgets[0].Pick = status.Transfers[savings].ID
	if got := budgets(h.asOf("2026-04-16 12:00")); !slices.Equal(got, []model.Cents{45000, 45000, 45000, 45000, 48000, 0, 0}) {
		t.Errorf("the pick gives %v", got)
	}
	h.Budgets[0].Pick = "week/3/gone"
	if got := budgets(h.asOf("2026-04-16 12:00")); slices.ContainsFunc(got, func(c model.Cents) bool { return c != 0 }) {
		t.Errorf("a pick no longer found still has a budget: %v", got)
	}
}

func TestATopUpThatBecomesMonthlyCountsFromItsFirstMonth(t *testing.T) {
	const e = model.Cents(45000)
	h := newHistory(t)
	h.weekly("2026-01-07", "07:10", e, e, e, e)
	// The 28th of February and of March 2026 are Saturdays, too far from a Wednesday for a weekend to explain.
	h.pocketIn("savings", "2026-02-28 07:10", e)
	h.pocketIn("savings", "2026-03-28 07:10", e)
	r := h.asOf("2026-03-29 12:00")
	want := []model.Date{"2026-01-07", "2026-01-14", "2026-01-21", "2026-01-28", "2026-02-04", "2026-02-11", "2026-02-18", "2026-02-25", "2026-02-28", "2026-03-28"}
	if got := firsts(r); !slices.Equal(got, want) || r.Period(1).Last != "2026-03-27" || r.Period(2).Last != "2026-02-27" || r.Period(0).Every != model.Monthly {
		t.Errorf("periods start on %v", got)
	}
	if got := budgets(r); !slices.Equal(got, []model.Cents{e, e, e, e, 0, 0, 0, 0, e, e}) {
		t.Errorf("budgets %v", got)
	}
}

func TestRegularPaymentsAreListedAndOnlyTheOwnerCanBeChosen(t *testing.T) {
	h := newHistory(t)
	for _, day := range []string{"2026-01-28", "2026-02-27", "2026-03-30", "2026-04-28"} {
		h.paid("Sample Studio", day+" 09:00", 150000)
	}
	r := h.asOf("2026-05-02 12:00")
	status := r.Budget()
	if len(status.Transfers) != 1 || status.Transfers[0].Own || status.Transfers[0].Choice || status.Transfers[0].InUse || status.Amount != nil || status.Transfers[0].From != "Sample Studio" {
		t.Errorf("with only outside payments: %+v", status)
	}
	h.weekly("2026-04-01", "07:10", 45000, 45000, 45000, 45000)
	status = h.asOf("2026-05-02 12:00").Budget()
	if len(status.Transfers) != 2 || !status.Transfers[1].Choice || !status.Transfers[1].InUse || *status.Amount != 45000 || status.Transfers[1].Last != "2026-04-22" {
		t.Errorf("with one of the owner's own: %+v", status)
	}
	// What the page asks about when an account goes in or out of the budget.
	for i, want := range [][2]string{{"", "main"}, {"savings", "main"}} {
		if got := [2]string{status.Transfers[i].Account, status.Transfers[i].Into}; got != want {
			t.Errorf("transfer %d comes from and into %q, want %q", i, got, want)
		}
	}
}

func TestTheUsualAmountWithinTheShiftWinsOverAnotherOnTheDay(t *testing.T) {
	cases := []struct {
		name  string
		build func(h *history)
		asOf  string
		want  []model.Cents
	}{
		{"early, before a changed amount", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 45000)
			h.pocketIn("savings", "2026-03-30 07:10", 45000)
			h.pocketIn("savings", "2026-04-01 07:10", 46000)
		}, "2026-04-02 12:00", []model.Cents{45000, 45000, 45000, 45000, 45000}},
		{"late, after a small transfer on a holiday", func(h *history) {
			h.weekly("2026-03-02", "07:10", 60000, 60000, 60000, 60000)
			h.pocketIn("savings", "2026-03-30 09:00", 5000)
			h.pocketIn("savings", "2026-03-31 07:10", 60000)
		}, "2026-04-01 12:00", []model.Cents{60000, 60000, 60000, 60000, 60000}},
	}
	for _, c := range cases {
		h := newHistory(t)
		c.build(h)
		if got := budgets(h.asOf(c.asOf)); !slices.Equal(got, c.want) {
			t.Errorf("%s: budgets %v, want %v", c.name, got, c.want)
		}
	}
}

func TestATopUpThatMovesToAnotherWeekdayKeepsItsEarlierWeeks(t *testing.T) {
	const e = model.Cents(45000)
	h := usual(t)
	h.weekly("2026-04-04", "07:10", e, e, e, e, e)
	r := h.asOf("2026-05-03 12:00")
	wantFirsts := []model.Date{"2026-03-04", "2026-03-11", "2026-03-18", "2026-03-25", "2026-04-01", "2026-04-04", "2026-04-11", "2026-04-18", "2026-04-25", "2026-05-02"}
	if got := budgets(r); !slices.Equal(got, []model.Cents{e, e, e, e, 0, e, e, e, e, e}) || !slices.Equal(firsts(r), wantFirsts) {
		t.Errorf("budgets %v from %v", got, firsts(r))
	}
}

func TestAPickStillHoldsOnceItsTransferComesMostOftenOnAnotherDay(t *testing.T) {
	const e = model.Cents(45000)
	cases := []struct {
		name          string
		before, after []model.Date // Wednesdays come first
		asOf          string
	}{
		{"one a weekend cannot explain", []model.Date{"2026-04-04", "2026-04-11", "2026-04-18", "2026-04-25"}, []model.Date{"2026-05-02"}, "2026-05-03 12:00"},
		{"one a weekend can explain", []model.Date{"2026-03-30", "2026-04-06", "2026-04-13"}, []model.Date{"2026-04-20", "2026-04-27"}, "2026-04-28 12:00"},
	}
	for _, c := range cases {
		h := usual(t)
		for _, d := range c.before {
			h.pocketIn("savings", string(d)+" 07:10", e)
		}
		status := h.asOf(string(c.before[len(c.before)-1]) + " 12:00").Budget()
		wed := slices.IndexFunc(status.Transfers, func(t model.RegularTransfer) bool { return t.Day == 3 })
		if wed < 0 {
			t.Fatalf("%s: no Wednesday transfer in %+v", c.name, status.Transfers)
		}
		h.Budgets[0].Pick = status.Transfers[wed].ID
		for _, d := range c.after {
			h.pocketIn("savings", string(d)+" 07:10", e)
		}
		if got := budgets(h.asOf(c.asOf)); !slices.Contains(got, e) {
			t.Errorf("%s: the pick lost every budget: %v", c.name, got)
		}
	}
}

func TestWhatIsDatedAfterTodayIsNotYetKnown(t *testing.T) {
	h := newHistory(t)
	h.weekly(firstWednesday, "07:10", 45000, 45000, 45000)
	h.weeklyFrom("holidays", "2026-03-25", "07:10", 45000, 45000, 45000)
	for _, tr := range h.asOf("2026-03-19 12:00").Budget().Transfers {
		if tr.InUse != (tr.From == "Sample Savings") || tr.Last > "2026-03-19" {
			t.Errorf("as of 19 March: %+v", tr)
		}
	}
}

// days brings €100 from savings at each time.
func (h *history) days(at ...string) {
	for _, a := range at {
		h.pocketIn("savings", a, 10000)
	}
}

func TestTheUsualTimeOfTwoAmountsThatWeighTheSameIsAlwaysTheSame(t *testing.T) {
	h := newHistory(t)
	// €200 six times and €300 four times bring the same; the €200 usually comes in the morning.
	h.weekly(firstWednesday, "21:30", 20000)
	h.weekly(firstWednesday.AddDays(7), "07:00", 20000, 20000, 20000, 20000, 0, 0, 0, 20000)
	h.weekly(firstWednesday.AddDays(35), "20:00", 30000, 30000, 30000, 30000)
	want := []model.Cents{20000, 20000, 20000, 20000, 20000, 30000, 30000, 30000, 20000}
	g := rand.New(rand.NewPCG(1, 2))
	for range 20 {
		g.Shuffle(len(h.Entries), func(i, j int) { h.Entries[i], h.Entries[j] = h.Entries[j], h.Entries[i] })
		if got := budgets(h.asOf("2026-05-01 12:00")); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

// Every request works the figures out again, so ten years of a top-up that moves twice a year must still be quick.
func TestTenYearsOfTopUpsAreMatchedQuickly(t *testing.T) {
	h := newHistory(t)
	const weeks = 52 * 10
	for i := range weeks {
		monday := model.Date("2016-01-04").AddDays(7 * i)
		h.pocketIn("savings", string(monday)+" 09:00", 10000)
		h.pocketIn([]string{"savings", "holidays"}[i/26%2], string(monday.AddDays(2))+" 07:10", 45000)
		h.pocketIn("holidays", string(monday.AddDays(4))+" 09:00", 2000)
		h.pocketIn("holidays", string(monday.AddDays(6))+" 10:00", 5000)
	}
	// Loose enough for the race detector on a busy machine: matching that grows with the square of the history
	// takes several seconds even without it.
	const bound = 2 * time.Second
	start := time.Now()
	r := h.asOf("2025-12-23 12:00")
	if took := time.Since(start); took > bound {
		t.Errorf("working the figures out took %v", took)
	}
	start = time.Now()
	status := r.Budget()
	if took := time.Since(start); took > bound {
		t.Errorf("listing the transfers took %v", took)
	}
	if got := budgets(r); status.Amount == nil || *status.Amount != 45000 || len(got) != weeks+1 || slices.ContainsFunc(got[1:], func(c model.Cents) bool { return c != 45000 }) {
		t.Errorf("%d weeks, budget %+v, weeks without the top-up: %d", len(got), status.Amount, slices.IndexFunc(got[1:], func(c model.Cents) bool { return c != 45000 }))
	}
}
