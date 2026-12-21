package mcp

import (
	"context"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

// refreshWait, with the budget read after it, stays under the time Cloudflare gives the app to answer.
var refreshWait = 60 * time.Second

func (t *tools) refreshes(s *sdk.Server) {
	yes := true
	tool := &sdk.Tool{Name: "refresh_from_bank", Description: "Ask every bank for fresh figures now, as pulling down on the budget page does, " +
		"then give the budget as get_budget does. It waits up to a minute; a bank still answering then goes on, and its figures show at the next call. " +
		"A bank that refused or failed lately is not asked again until the time it gave, and freshness says how old the figures are. " +
		"The person is not at the bank when Claude asks, so each call uses one of the few reads a day the bank allows without them: call it only when the person asks for fresh figures.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: false, DestructiveHint: &no, OpenWorldHint: &yes}}
	serveFor(s, tool, refreshWait+callTimeout, t.refresh)
}

// refresh answers with the figures once every bank has answered or failed, or as they stand when that
// takes too long; the read then goes on without the call. No visitor is passed, because the person is not
// the one at the bank.
func (t *tools) refresh(ctx context.Context, _ struct{}) (any, string, error) {
	read := make(chan error, 1)
	go func() { read <- t.reader.Refresh(context.WithoutCancel(ctx), model.Visitor{}) }()
	wait := time.NewTimer(refreshWait)
	defer wait.Stop()
	select {
	case err := <-read:
		if err != nil {
			return nil, "", err
		}
	case <-wait.C:
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	return t.budget(ctx, struct{}{})
}
