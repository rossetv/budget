package main

import "context"

// swipeEdges is the household of swipe with what is hard to show about its accounts and things.
func swipeEdges(ctx context.Context, h *household) error {
	return swipeHome(ctx, h)
}
