package rules

import (
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// 4 March 2026 is a Wednesday.
const firstWednesday = model.Date("2026-03-04")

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
			h.weekly(firstWednesday, "07:10", 45000, 45000, 0, 45000, 45000, 0)
		}, "2026-04-09 12:00", []model.Cents{45000, 45000, 0, 45000, 45000, 0}},
		{"a few large transfers do not win over a long habit", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 45000, 45000, 45000)
			h.weekly(firstWednesday.AddDays(2), "09:00", 120000, 120000, 120000)
		}, "2026-04-08 12:00", []model.Cents{45000, 45000, 45000, 45000, 45000, 45000}},
	}
	for _, c := range cases {
		h := newHistory(t)
		c.build(h)
		b := h.asOf(c.asOf)
		if got := budgets(b); !slices.Equal(got, c.want) || b.Week(0).Start.Weekday() != time.Wednesday {
			t.Errorf("%s: got %v from %s, want %v", c.name, got, b.Week(0).Start.Weekday(), c.want)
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
		{"from someone else", func(h *history) {
			h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 45000)
			h.Traces = nil
		}},
	}
	for _, c := range cases {
		h := newHistory(t)
		c.build(h)
		b := h.asOf("2026-04-16 12:00")
		now := b.Now(52000)
		if b.Week(0).Start != "2026-04-13" || now.BudgetLeft != 0 || now.Extra != 52000 {
			t.Errorf("%s: the week starts on %s with %d of %d left", c.name, b.Week(0).Start, now.BudgetLeft, now.Balance)
		}
		for i, amount := range budgets(b) {
			if amount != 0 {
				t.Errorf("%s: week %d claims %d", c.name, i, amount)
			}
		}
	}
}

func TestAMovedTopUpKeepsTheBudgetsOfEarlierWeeks(t *testing.T) {
	const e = model.Cents(45000)
	// Four Wednesdays, the last on 25 March.
	cases := []struct {
		name  string
		build func(h *history)
		asOf  string
		day   time.Weekday
		want  []model.Cents
	}{
		{"another pocket, one week in", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-01", "09:00", e)
		}, "2026-04-01 12:00", time.Wednesday, []model.Cents{e, e, e, e, 0}},
		{"another pocket, two weeks in", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-01", "09:00", e, e)
		}, "2026-04-08 12:00", time.Wednesday, []model.Cents{e, e, e, e, e, e}},
		{"another pocket beside the old one", func(h *history) {
			h.weekly("2026-04-01", "07:10", 0, 46000)
			h.weeklyFrom("holidays", "2026-04-01", "07:10", e, e, 0)
		}, "2026-04-15 12:00", time.Wednesday, []model.Cents{e, e, e, e, 0, 46000, 0}},
		{"another pocket with a gap between its two", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-01", "09:00", e, 0, e)
		}, "2026-04-15 12:00", time.Wednesday, []model.Cents{e, e, e, e, 0, 0, 0}},
		{"another pocket, then a new amount from it", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-01", "09:00", e, e, 48000)
		}, "2026-04-15 12:00", time.Wednesday, []model.Cents{e, e, e, e, e, e, 48000}},
		{"another pocket and back", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-01", "09:00", e, e, e)
			h.weekly("2026-04-22", "07:10", e, e)
		}, "2026-04-29 12:00", time.Wednesday, []model.Cents{e, e, e, e, e, e, e, e, e}},
		{"a later weekday, one week in", func(h *history) {
			h.weekly("2026-04-03", "07:10", e)
		}, "2026-04-04 12:00", time.Wednesday, []model.Cents{e, e, e, e, 0}},
		{"a later weekday, where the pocket had sent something else before", func(h *history) {
			h.pocketIn("savings", "2026-03-13 09:00", 13000)
			h.weekly("2026-04-03", "07:10", e, e)
		}, "2026-04-10 12:00", time.Friday, []model.Cents{e, e, e, e, 0, e, e}},
		{"a later weekday, two weeks in", func(h *history) {
			h.weekly("2026-04-03", "07:10", e, e)
		}, "2026-04-10 12:00", time.Friday, []model.Cents{e, e, e, e, 0, e, e}},
		{"an earlier weekday, while the old day is not over", func(h *history) {
			h.weekly("2026-03-30", "07:10", e, e)
		}, "2026-04-08 06:00", time.Wednesday, []model.Cents{e, e, e, e, 0, 0}},
		{"an earlier weekday, once the old day is over", func(h *history) {
			h.weekly("2026-03-30", "07:10", e, e)
		}, "2026-04-09 12:00", time.Monday, []model.Cents{e, e, e, e, e, e}},
		{"an earlier weekday, but the old one comes back in the second week", func(h *history) {
			h.weekly("2026-03-30", "07:10", e, e)
			h.weekly("2026-04-08", "07:10", e)
		}, "2026-04-12 12:00", time.Wednesday, []model.Cents{e, e, e, e, 0, e}},
		{"another weekday and back", func(h *history) {
			h.weekly("2026-04-03", "07:10", e, e, e)
			h.weekly("2026-04-22", "07:10", e, e)
		}, "2026-05-02 12:00", time.Wednesday, []model.Cents{e, e, e, e, e, e, e, e, e}},
		{"a week that holds the last old one and the first new one", func(h *history) {
			h.weekly("2026-03-27", "07:10", 48000, 48000, 48000)
			h.weekly("2026-04-13", "07:10", 48000, 48000)
		}, "2026-04-25 12:00", time.Monday, []model.Cents{e, e, e, 48000, 48000, 48000, 48000, 48000}},
		{"another pocket, weekday and amount, after two weeks", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-03", "07:10", 52000, 52000)
		}, "2026-04-14 12:00", time.Wednesday, []model.Cents{e, e, e, e, 0, 0}},
		{"another pocket, weekday and amount, after three weeks", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-03", "07:10", 52000, 52000, 52000)
		}, "2026-04-17 12:00", time.Friday, []model.Cents{e, e, e, e, 0, 52000, 52000, 52000}},
		{"another pocket and weekday with the same amount, after two weeks", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-03", "07:10", e, e)
		}, "2026-04-14 12:00", time.Wednesday, []model.Cents{e, e, e, e, 0, 0}},
		{"another pocket, weekday and amount, and back", func(h *history) {
			h.weeklyFrom("holidays", "2026-04-03", "07:10", 52000, 52000, 52000)
			h.weekly("2026-04-22", "07:10", e, e, e)
		}, "2026-05-07 12:00", time.Wednesday, []model.Cents{e, e, e, e, 52000, 52000, 52000, e, e, e}},
		{"missing for a week", func(h *history) {
			h.weekly("2026-04-08", "07:10", e)
		}, "2026-04-08 12:00", time.Wednesday, []model.Cents{e, e, e, e, 0, e}},
		{"missing for three weeks, with an odd transfer and a small weekly one beside it", func(h *history) {
			h.weekly("2026-03-05", "09:00", 2000, 2000, 2000, 2000, 2000, 2000, 2000, 2000)
			h.weekly("2026-04-10", "07:10", e)
			h.weekly("2026-04-22", "07:10", e)
		}, "2026-04-23 12:00", time.Wednesday, []model.Cents{e, e, e, e, 0, 0, 0, e}},
	}
	for _, c := range cases {
		h := newHistory(t)
		h.weekly(firstWednesday, "07:10", e, e, e, e)
		before := budgets(h.asOf("2026-03-26 12:00"))
		c.build(h)
		b := h.asOf(c.asOf)
		got := budgets(b)
		if !slices.Equal(got, c.want) || b.Week(0).Start.Weekday() != c.day {
			t.Errorf("%s: got %v from %s, want %v", c.name, got, b.Week(0).Start.Weekday(), c.want)
		}
		if c.name != "a week that holds the last old one and the first new one" && !slices.Equal(got[:4], before) {
			t.Errorf("%s: the first weeks had %v and now have %v", c.name, before, got[:4])
		}
	}
}

func TestALongSettledTopUpIsNotReplacedByALargerTransferBesideIt(t *testing.T) {
	// What the rival stream brought in the first weeks, before it became large and weekly.
	for _, early := range [][]model.Cents{{2000000, 2000000}, {100000, 100000, 100000}} {
		h := newHistory(t)
		h.weekly(firstWednesday, "07:10", slices.Repeat([]model.Cents{45000}, 30)...)
		h.weekly(firstWednesday.AddDays(2), "07:10", early...)
		h.weekly(firstWednesday.AddDays(86), "07:10", slices.Repeat([]model.Cents{2000000}, 18)...)
		for _, amount := range budgets(h.asOf("2026-09-25 12:00")) {
			if amount != 45000 {
				t.Fatalf("after %v a week has the budget %d, want 45000", early, amount)
			}
		}
	}
}
