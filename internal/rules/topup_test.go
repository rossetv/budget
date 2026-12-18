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

func TestANewWeekdayReplacesTheOldOne(t *testing.T) {
	h := newHistory(t)
	h.weekly(firstWednesday, "07:10", slices.Repeat([]model.Cents{45000}, 20)...)
	h.weekly("2026-07-24", "07:10", 45000, 45000, 45000, 45000)
	b := h.asOf("2026-08-15 12:00")
	if w := b.Week(0); w.Start != "2026-08-14" || w.TopUp == nil {
		t.Errorf("the week starts on %s with %v, want Friday 14 August and a budget", w.Start, w.TopUp)
	}
}
