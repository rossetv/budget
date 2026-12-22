package mcp

import (
	"context"
	"fmt"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func (t *tools) regularWrites(s *sdk.Server) {
	write(s, "set_regular_payment_left_out", "Leave a regular payment out of what is still to come and what is free to spend, or bring it back: stream is its id from list_regular_payments, left_out true to leave it out and false to bring it back. It is only a setting for the list: no purchase changes. The answer says whether it was left out before and after."+shared, false, t.setLeftOut)
}

type leftOutIn struct {
	Stream  string `json:"stream" jsonschema:"the regular payment's stream id, from list_regular_payments"`
	LeftOut bool   `json:"left_out" jsonschema:"true to leave it out, false to bring it back"`
}

type leftOutChanged struct {
	Stream    string `json:"stream"`
	Before    bool   `json:"before"`
	After     bool   `json:"after"`
	Untrusted struct {
		Name string `json:"name"`
	} `json:"untrusted"`
}

// setLeftOut takes only a stream in the person's own lists, so that nothing else is stored.
func (t *tools) setLeftOut(ctx context.Context, in leftOutIn) (any, string, error) {
	page, err := t.view.Regular(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	var found *model.RegularPayment
	for _, list := range [][]model.RegularPayment{page.Coming, page.Later, page.Stopped} {
		if i := slices.IndexFunc(list, func(p model.RegularPayment) bool { return p.Stream == in.Stream }); i >= 0 && in.Stream != "" {
			found = &list[i]
			break
		}
	}
	if found == nil {
		return nil, "", model.ErrNotFound
	}
	out := leftOutChanged{Stream: in.Stream, Before: found.LeftOut, After: in.LeftOut}
	out.Untrusted.Name = shortened(found.Name)
	if found.LeftOut == in.LeftOut {
		return out, "It was already so; nothing changed.", nil
	}
	if err := t.store.SetLeftOut(ctx, in.Stream, in.LeftOut); err != nil {
		return nil, "", err
	}
	return out, fmt.Sprintf("Left out is now %t.", in.LeftOut), nil
}
