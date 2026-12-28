package main

import (
	"context"
	"time"

	"github.com/rossetv/budget/internal/devbank"
)

// swipeEdges is the household of swipe with what is hard to show about its accounts and things: a card read three
// times until the app knows it is paid off and over, an overdrawn account, one with no exchange rate, and a third
// bank whose access ended on 4 February.
func swipeEdges(ctx context.Context, h *household) error {
	read := h.start.Add(-4 * time.Minute)
	noon := func(month time.Month, day, year int) time.Time {
		return time.Date(year, month, day, 12, 0, 0, 0, devbank.Zone)
	}
	// Ninety days of access, the longest that bank gives, up to 4 February.
	third := noon(time.November, 6, 2026)
	first, second, last := noon(time.January, 12, 2027), noon(time.January, 22, 2027), time.Date(2027, time.February, 4, 8, 0, 0, 0, devbank.Zone)

	serve := func(at time.Time, step int) {
		h.clock.set(at)
		example, sample, savings := devbank.SwipeEdges(step)
		for _, l := range []devbank.Ledger{example, sample, savings} {
			h.bank.Serve(l.Without(at, at.AddDate(1, 0, 0)))
		}
	}
	h.noRates.Store(true)
	serve(third, 0)
	if err := inTurn(ctx, h.moveIn, h.severalRates, func(ctx context.Context) error { return h.approve(ctx, devbank.Sample) }); err != nil {
		return err
	}
	serve(first, 0)
	if err := inTurn(ctx, h.approveExample, func(ctx context.Context) error { return h.approve(ctx, devbank.SampleBank) }, h.countMain, h.settle); err != nil {
		return err
	}
	for _, then := range []struct {
		at   time.Time
		step int
	}{{second, 1}, {last, 1}, {read, 2}} {
		serve(then.at, then.step)
		if err := h.read(ctx); err != nil {
			return err
		}
	}

	admin, err := h.store.PersonByEmail(ctx, alex)
	if err != nil {
		return err
	}
	member, err := h.store.PersonByEmail(ctx, sam)
	if err != nil {
		return err
	}
	for _, id := range []string{devbank.Savings, devbank.Dollars} {
		if err := h.store.SetViewers(ctx, admin, id, []int64{member.ID}); err != nil {
			return err
		}
	}
	if err := h.swipeAssets(ctx, admin, member.ID, read); err != nil {
		return err
	}
	return h.addPlan(ctx, admin)
}
