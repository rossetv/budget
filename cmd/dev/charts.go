package main

import "context"

// swipeCharts is the household of swipe with what is hard to draw in a graph.
func swipeCharts(ctx context.Context, h *household) error {
	return swipeHome(ctx, h)
}
