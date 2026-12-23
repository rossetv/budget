package mcp

import (
	"cmp"
	"context"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

const onlyTheName = " It never changes a figure, a tick or who sees anything. The answer gives the values before and after, so that it can be put back."

func (t *tools) nameWrites(s *sdk.Server) {
	write(s, "rename_account", "Give an account this person owns a name of its own, an icon, or both, by its id from list_accounts; give only what changes. "+
		"name is 1 to 30 characters; empty, or the bank's own name, goes back to the bank's name. icon is one of "+strings.Join(model.AccountIcons, ", ")+
		"; empty goes back to "+model.AccountIcons[0]+". Only the owner may: for anyone else there is no such account. Everyone who sees the account sees its name and icon. "+
		"Only the name or icon changes."+onlyTheName, false, t.renameAccount)
	write(s, "rename_card", "Admin only. Give a card a name of its own, by its last four digits; empty, or the card's own label (\"Card 1111\", or its network and digits such as \"Mastercard 1111\"), goes back to none. The name is 1 to 30 characters, "+
		"and everyone who is shown the card sees it. Only the name changes."+onlyTheName, false, t.renameCard)
}

type accountRename struct {
	Account string  `json:"account" jsonschema:"the account's id from list_accounts"`
	Name    *string `json:"name,omitempty" jsonschema:"1 to 30 characters; empty goes back to the bank's own name"`
	Icon    *string `json:"icon,omitempty" jsonschema:"one of the icons the description lists; empty goes back to the card"`
}

type accountNamed struct {
	Icon      string      `json:"icon"`
	Untrusted accountText `json:"untrusted"`
}

type accountRenamed struct {
	Account string       `json:"account"`
	Changed bool         `json:"changed"`
	Before  accountNamed `json:"before"`
	After   accountNamed `json:"after"`
}

func (t *tools) renameAccount(ctx context.Context, in accountRename) (any, string, error) {
	if in.Account == "" || len(in.Account) > 200 {
		return nil, "", badInput{"account", "account is an account's id from list_accounts."}
	}
	if in.Name == nil && in.Icon == nil {
		return nil, "", badInput{"name", "Give a name, an icon or both."}
	}
	row, err := t.view.Account(ctx, t.me, in.Account)
	if err != nil {
		return nil, "", err
	}
	if !row.Mine {
		return nil, "", model.ErrNotFound
	}
	// Both are checked before either is saved.
	bank := cmp.Or(row.BankName, row.Name)
	name, icon := row.Name, row.Icon
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == bank {
			name = ""
		}
		if name != "" {
			if name, err = model.CheckName(name); err != nil {
				return nil, "", err
			}
		}
	}
	if in.Icon != nil {
		if *in.Icon != "" && !model.ValidAccountIcon(*in.Icon) {
			return nil, "", badInput{"icon", "icon is one of " + strings.Join(model.AccountIcons, ", ") + "."}
		}
		icon = cmp.Or(*in.Icon, model.AccountIcons[0])
	}
	after := cmp.Or(name, bank)
	out := accountRenamed{Account: row.ID, Changed: after != row.Name || icon != row.Icon,
		Before: accountNamed{row.Icon, accountText{shortened(row.Name)}}, After: accountNamed{icon, accountText{shortened(after)}}}
	if !out.Changed {
		return out, "Nothing changed: it already shows that.", nil
	}
	if in.Name != nil {
		if err := t.store.NameAccount(ctx, t.me, row.ID, name); err != nil {
			return nil, "", err
		}
	}
	if in.Icon != nil {
		if err := t.store.SetAccountIcon(ctx, t.me, row.ID, *in.Icon); err != nil {
			return nil, "", err
		}
	}
	return out, "The account's name and icon are now as under after.", nil
}

type cardRename struct {
	Last4 string `json:"last4" jsonschema:"the card's last four digits"`
	Name  string `json:"name" jsonschema:"1 to 30 characters; empty, or the card's own label, takes the card's name away"`
}

type cardNames struct {
	Before string `json:"before"` // empty when it had none
	After  string `json:"after"`
}

type cardRenamed struct {
	Last4     string    `json:"last4"`
	Changed   bool      `json:"changed"`
	Untrusted cardNames `json:"untrusted"`
}

func (t *tools) renameCard(ctx context.Context, in cardRename) (any, string, error) {
	if err := t.adminOnly(); err != nil {
		return nil, "", err
	}
	name := strings.TrimSpace(in.Name)
	if name != "" {
		var err error
		if name, err = model.CheckName(name); err != nil {
			return nil, "", err
		}
		l, err := t.store.Ledger(ctx)
		if err != nil {
			return nil, "", err
		}
		if model.IsCardLabel(name, in.Last4, l.Entries) {
			name = ""
		}
	}
	names, err := t.store.CardNames(ctx)
	if err != nil {
		return nil, "", err
	}
	st, err := t.view.Settings(ctx)
	if err != nil {
		return nil, "", err
	}
	before := names[in.Last4]
	// A name can still be taken from a card that is no longer listed.
	if before == "" && !slices.ContainsFunc(st.Ways, func(w model.OwnedWay) bool { return w.Kind == model.WayCard && w.Last4 == in.Last4 }) &&
		!slices.ContainsFunc(st.OlderWays, func(w model.OlderWay) bool { return w.Last4 == in.Last4 }) {
		return nil, "", badInput{"last4", "No card here ends in those digits: read_settings lists the cards."}
	}
	out := cardRenamed{Last4: in.Last4, Changed: before != name, Untrusted: cardNames{shortened(before), name}}
	if !out.Changed {
		return out, "Nothing changed: the card already has that name, or none.", nil
	}
	if err := t.store.NameCard(ctx, in.Last4, name); err != nil {
		return nil, "", err
	}
	return out, "The card's name is now as under untrusted.after.", nil
}
