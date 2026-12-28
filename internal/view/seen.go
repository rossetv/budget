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

// readEntries are one person's entries of some accounts, each whole.
type readEntries struct {
	accounts map[string]bool
	rows     []model.SeenEntry
}

// entries is Store.SeenEntries, which reads a person's entries once for a request that asks for them again. A
// span that starts later is cut from the whole account, as the store cuts it.
func (v *View) entries(ctx context.Context, s *sight, reader model.Person, spans []model.AccountSpan) ([]model.SeenEntry, error) {
	since := map[string]model.Date{}
	for _, span := range spans {
		// The widest of two spans of one account holds; the empty day sorts first.
		if day, ok := since[span.Account]; !ok || span.Since < day {
			since[span.Account] = span.Since
		}
	}
	read := s.read[reader.ID]
	for account := range since {
		if read.accounts[account] {
			continue
		}
		read = readEntries{accounts: map[string]bool{}}
		var whole []model.AccountSpan
		for account := range since {
			read.accounts[account] = true
			whole = append(whole, model.AccountSpan{Account: account})
		}
		var err error
		if read.rows, err = v.store.SeenEntries(ctx, reader, whole); err != nil {
			return nil, err
		}
		s.read[reader.ID] = read
		break
	}
	var out []model.SeenEntry
	for _, e := range read.rows {
		if day, ok := since[e.Account]; ok && e.Day() >= day {
			out = append(out, e)
		}
	}
	return out, nil
}
