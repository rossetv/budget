package mcp

import (
	"context"
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func (t *tools) meRead(s *sdk.Server) {
	read(s, "who_am_i", "The signed-in person's own details: name and email (untrusted, as typed), role (admin or member), lookBack, currency (empty until chosen), timeZone (empty follows the device), and ways: the ways of paying that count as this person's, each a card with its last4 and network or one of direct debit, bank transfer and other. For the admin, unassignedWaysAreYours is true: a way of paying assigned to nobody counts as the admin's, so ways lists those seen within their look-back (plus cards seen only before tracking began), and unassignedWaysAreYours covers any other way assigned to nobody, a card that appears later included. Nothing about anyone else.", t.whoAmI)
}

type myWay struct {
	Way     string `json:"way"` // as a purchase's way: card, direct debit, bank transfer or other
	Last4   string `json:"last4,omitempty"`
	Network string `json:"network,omitempty"` // empty until the card is used
	// Untrusted holds the card's name, when it has one.
	Untrusted *wayText `json:"untrusted,omitempty"`
}

type me struct {
	Role                   string  `json:"role"`
	LookBack               string  `json:"lookBack"`
	Currency               string  `json:"currency"`
	TimeZone               string  `json:"timeZone"`
	Ways                   []myWay `json:"ways"`
	UnassignedWaysAreYours bool    `json:"unassignedWaysAreYours,omitempty"`
	Untrusted              meText  `json:"untrusted"`
}

// meText is what the person typed.
type meText struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (t *tools) whoAmI(ctx context.Context, _ struct{}) (any, string, error) {
	got, err := t.view.Me(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	p := got.Person
	out := me{Role: "member", LookBack: string(p.LookBack), Currency: p.Currency, TimeZone: p.TimeZone, Ways: []myWay{},
		UnassignedWaysAreYours: p.Admin, Untrusted: meText{Name: shortened(p.Name), Email: shortened(p.Email)}}
	if p.Admin {
		out.Role = "admin"
	}
	for _, w := range got.Ways {
		row := myWay{Way: kinds[w.Kind]}
		if w.Kind == model.WayCard {
			row.Last4, row.Network = w.Last4, w.Network
			if w.Name != "" {
				row.Untrusted = &wayText{CardName: shortened(w.Name)}
			}
		}
		out.Ways = append(out.Ways, row)
	}
	noun := "ways"
	if len(out.Ways) == 1 {
		noun = "way"
	}
	return out, fmt.Sprintf("Signed in as %s, with %d %s of paying assigned.", out.Role, len(out.Ways), noun), nil
}
