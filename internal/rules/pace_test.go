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
		{"out on a day before the last", bought("2026-03-26", 30000), "2026-03-27", 25000, model.Pace{Kind: model.PaceRunsOut, RunsOut: "2026-03-30", DaysBefore: 2}},
		{"out at the end of a whole day", bought("2026-03-26", 30000), "2026-03-27", 20000, model.Pace{Kind: model.PaceRunsOut, RunsOut: "2026-03-29", DaysBefore: 3}},
		{"out tomorrow", bought("2026-03-26", 30000), "2026-03-27", 1, model.Pace{Kind: model.PaceRunsOut, RunsOut: "2026-03-28", DaysBefore: 4}},
		{"just enough", bought("2026-03-26", 30000), "2026-03-27", 40000, model.Pace{Kind: model.PaceUseExtra, Amount: 25000}},
		{"the first day, whatever was bought", bought("2026-03-25", 30000), "2026-03-25", 20000, model.Pace{Kind: model.PaceNewWeek}},
		{"nothing bought yet", nothing, "2026-03-28", 60000, model.Pace{Kind: model.PaceNewWeek}},
		{"only money back so far", func(h *history) {
			h.add(h.clock("2026-03-26 09:00"), model.Entry{Code: "CARD_REFUND", Credit: true, Amount: 800})
		}, "2026-03-28", 60000, model.Pace{Kind: model.PaceNewWeek}},
		{"more money back than bought", func(h *history) {
			h.buy("2026-03-26 08:00", 300)
			h.add(h.clock("2026-03-26 09:00"), model.Entry{Code: "CARD_REFUND", Credit: true, Amount: 800})
		}, "2026-03-28", 60000, model.Pace{Kind: model.PaceLeft, Amount: 60000}},
		{"all gone on the first day", nothing, "2026-03-25", 0, model.Pace{Kind: model.PaceSpent}},
		{"overdrawn", bought("2026-03-26", 30000), "2026-03-27", -200, model.Pace{Kind: model.PaceSpent}},
		{"no top-up known", noTopUp(bought("2026-03-24", 9000)), "2026-03-25", 39500, model.Pace{Kind: model.PaceLeft, Amount: 27500}},
		{"no top-up known and too fast", noTopUp(bought("2026-03-24", 9000)), "2026-03-25", 8000, model.Pace{Kind: model.PaceRunsOut, RunsOut: "2026-03-28", DaysBefore: 2}},
		{"half a cent rounds up", bought("2026-03-26", 2), "2026-03-28", 100, model.Pace{Kind: model.PaceLeft, Amount: 98}},
	}
	for _, c := range cases {
		h := usual(t)
		c.build(h)
		if got := *h.asOf(c.today + " 20:00").Now(c.balance).Pace; got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
