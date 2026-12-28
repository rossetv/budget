package view

import (
	"context"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// seenAccount is an account a person may see, from the first day they may see it; empty Since is all of it.
type seenAccount struct {
	model.SeenAccount
	Since model.Date
}

// seen gives the accounts the person looking may see. Their own are whole; another's starts where their
// look-back does, and one that counts no earlier than the tracking start, as on the budget's own pages.
func (v *View) seen(ctx context.Context, s *sight) ([]seenAccount, error) {
	if s.seenAccounts != nil {
		return slices.Clone(s.seenAccounts), nil
	}
	accounts, err := v.store.SeenAccounts(ctx, s.me)
	if err != nil {
		return nil, err
	}
	seen := make([]seenAccount, 0, len(accounts))
	for _, a := range accounts {
		a.Name = s.name(a.Account)
		one := seenAccount{SeenAccount: a}
		switch {
		case a.Mine:
		case a.Counts:
			one.Since = s.money.from()
		default:
			one.Since = s.money.since
		}
		seen = append(seen, one)
	}
	s.seenAccounts = seen
	return slices.Clone(seen), nil
}

// spans asks the store for the entries of these accounts, each from its own first day.
func spans(accounts []seenAccount) []model.AccountSpan {
	all := make([]model.AccountSpan, len(accounts))
	for i, a := range accounts {
		all[i] = model.AccountSpan{Account: a.Hash, Since: a.Since}
	}
	return all
}
