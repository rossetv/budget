package rules

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestThePaceSaysWhatThisWeekLeadsTo(t *testing.T) {
	bought := func(day string, amount model.Cents) func(*history) {
		return func(h *history) { h.buy(day+" 12:00", amount) }
	}
	nothing := func(*history) {}
	noTopUp := func(then func(*history)) func(*history) {
		return func(h *history) {
			*h = *newHistory(h.t)
			then(h)
		}
	}
	// The week runs from Wednesday 25 to Tuesday 31 March 2026; without a top-up from Monday 23 to Sunday 29.
	cases := []struct {
		name    string
		build   func(*history)
		today   string
		balance model.Cents
		want    model.Pace
	}{
		{"less than the budget", bought("2026-03-26", 9000), "2026-03-27", 39500, model.Pace{Kind: model.PaceLeft, Amount: 27500}},
		{"a few cents past the budget", bought("2026-03-26", 19287), "2026-03-27", 32000, model.Pace{Kind: model.PaceUseExtra, Amount: 3}},
		{"into the extra", bought("2026-03-26", 24000), "2026-03-27", 60000, model.Pace{Kind: model.PaceUseExtra, Amount: 11000}},
		{"the budget already passed, only what is still to come", bought("2026-03-26", 48000), "2026-03-30", 31000, model.Pace{Kind: model.PaceUseExtra, Amount: 8000}},
		{"the last day of a passed budget", bought("2026-03-26", 48000), "2026-03-31", 3000, model.Pace{Kind: model.PaceLeft, Amount: 3000}},
		{"out on a day before the last", bought("2026-03-26", 30000), "2026-03-27", 25000, model.Pace{Kind: model.PaceRunsOut, RunsOut: "2026-03-30", DaysBefore: 2, Amount: 25000}},
		{"out at the end of a whole day", bought("2026-03-26", 30000), "2026-03-27", 20000, model.Pace{Kind: model.PaceRunsOut, RunsOut: "2026-03-29", DaysBefore: 3, Amount: 25000}},
		{"out tomorrow", bought("2026-03-26", 30000), "2026-03-27", 1, model.Pace{Kind: model.PaceRunsOut, RunsOut: "2026-03-28", DaysBefore: 4, Amount: 39999}},
		{"just enough", bought("2026-03-26", 30000), "2026-03-27", 40000, model.Pace{Kind: model.PaceUseExtra, Amount: 25000}},
		{"the first day, whatever was bought", bought("2026-03-25", 30000), "2026-03-25", 20000, model.Pace{Kind: model.PaceNewPeriod}},
		{"nothing bought yet, past the first day", nothing, "2026-03-28", 60000, model.Pace{Kind: model.PaceLeft, Amount: 60000}},
		{"only refunds so far", func(h *history) {
			h.add(h.clock("2026-03-26 09:00"), model.Entry{Kind: model.EntryCard, Credit: true, Amount: 800})
		}, "2026-03-28", 60000, model.Pace{Kind: model.PaceLeft, Amount: 60000}},
		{"more refunds than bought", func(h *history) {
			h.buy("2026-03-26 08:00", 300)
			h.add(h.clock("2026-03-26 09:00"), model.Entry{Kind: model.EntryCard, Credit: true, Amount: 800})
		}, "2026-03-28", 60000, model.Pace{Kind: model.PaceLeft, Amount: 60000}},
		{"all gone on the first day", nothing, "2026-03-25", 0, model.Pace{Kind: model.PaceSpent}},
		{"overdrawn", bought("2026-03-26", 30000), "2026-03-27", -200, model.Pace{Kind: model.PaceSpent}},
		{"no top-up known", noTopUp(bought("2026-03-24", 9000)), "2026-03-25", 39500, model.Pace{Kind: model.PaceLeft, Amount: 27500}},
		{"no top-up known and too fast", noTopUp(bought("2026-03-24", 9000)), "2026-03-25", 8000, model.Pace{Kind: model.PaceRunsOut, RunsOut: "2026-03-28", DaysBefore: 2, Amount: 0}},
		{"half a cent rounds up", bought("2026-03-26", 2), "2026-03-28", 100, model.Pace{Kind: model.PaceLeft, Amount: 98}},
	}
	for _, c := range cases {
		h := usual(t)
		c.build(h)
		h.balance(c.balance)
		if got := h.asOf(c.today + " 20:00").Now().Pace; got == nil || *got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestADayHasNoPaceButSaysWhenItsBudgetIsGone(t *testing.T) {
	byHand := func(h *history) {
		h.Budgets[0].Budget = model.Budget{Amount: 3500, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Daily}}
	}
	cases := []struct {
		name    string
		bought  model.Cents
		balance model.Cents
		left    model.Cents
		want    *model.Pace
	}{
		{"inside the budget", 1400, 9000, 2100, nil},
		{"past the budget", 4100, 9000, 0, &model.Pace{Kind: model.PaceBudgetGone}},
		{"nothing left", 4100, 0, 0, &model.Pace{Kind: model.PaceSpent}},
	}
	for _, c := range cases {
		h := usual(t)
		byHand(h)
		h.buy("2026-03-27 09:00", 900)
		h.buy("2026-03-28 09:00", c.bought)
		h.balance(c.balance)
		r := h.asOf("2026-03-28 20:00")
		now, p := r.Now(), r.Period(0)
		if p.First != "2026-03-28" || p.Last != p.First || p.Every != model.Daily || *p.Budget != 3500 || now.BudgetLeft != c.left || now.Extra != c.balance-c.left {
			t.Errorf("%s: %+v, left %d", c.name, p, now.BudgetLeft)
		}
		if (now.Pace == nil) != (c.want == nil) || c.want != nil && *now.Pace != *c.want {
			t.Errorf("%s: pace %+v, want %+v", c.name, now.Pace, c.want)
		}
	}
}

func TestAMonthIsCarriedForwardOverItsOwnDays(t *testing.T) {
	h := newHistory(t)
	h.Budgets[0].Budget = model.Budget{Amount: 200000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 31}}
	h.buy("2026-02-03 09:00", 50000)
	h.balance(240000)
	// February has 28 days, so its month runs from the 28th to 30 March.
	r := h.asOf("2026-03-07 12:00")
	p := r.Period(0)
	if p.First != "2026-02-28" || p.Last != "2026-03-30" || p.Next != "2026-03-31" || r.Period(1).First != "2026-01-31" {
		t.Fatalf("the month is %+v", p.Period)
	}
	h.buy("2026-03-01 09:00", 32000)
	r = h.asOf("2026-03-07 12:00")
	// 32000 in 8 days is 4000 a day, and 23 days are to come.
	if got := *r.Now().Pace; got != (model.Pace{Kind: model.PaceLeft, Amount: 240000 - 92000}) {
		t.Errorf("pace %+v", got)
	}
}
