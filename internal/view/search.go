package view

import (
	"cmp"
	"context"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// MinShown is the "20 or more" chip's round amount in the shown currency.
func MinShown(c model.Currency) model.Cents {
	units := int64(20)
	if c.Code == "KZT" {
		units = 10000
	}
	return model.Cents(units * pow10(c.Decimals).Int64())
}

// Search finds purchases of every account the person may see, newest first (those of exactly a whole number
// searched for before the rest), a page at a time: all of those of their own accounts, else the shared budget's
// since tracking began and those of the accounts that do not count, no older than the person's look-back. The total
// is what counts as spending among every match (money in, what is left out and what has no rate add nothing), the
// count is every match; each household person has a share, those with nothing too. A row with no payer is in the
// total and count but in no person's share.
func (v *View) Search(ctx context.Context, p model.Person, q model.SearchQuery) (model.SearchResult, error) {
	s, list, err := v.scan(ctx, p, inRange("", ""), every)
	if err != nil {
		return model.SearchResult{}, err
	}
	// The shared list has the counted accounts, but their owner also sees what it leaves out.
	unshared := func(a seenAccount) bool { return !a.Counts || a.Mine }
	others, currency, err := v.beyond(ctx, s, list.Currency, unshared, func(model.Entry) bool { return true })
	if err != nil {
		return model.SearchResult{}, err
	}
	rows := list.Purchases
	shared := map[string]bool{}
	for _, pu := range rows {
		shared[pu.ID] = true
	}
	for _, pu := range others {
		// Beside the budget's own rows none of nothing is listed; a foreign one has no amount but shows what was paid.
		if !shared[pu.ID] && (pu.Amount != 0 || pu.Kind == model.KindForeign) {
			rows = append(rows, pu)
		}
	}
	seen, err := v.seen(ctx, s)
	if err != nil {
		return model.SearchResult{}, err
	}
	byHash := s.searchNames(seen)
	for i, pu := range rows {
		if name, ok := byHash[pu.AccountHash]; ok {
			rows[i].Account = name
		}
	}
	slices.SortStableFunc(rows, func(a, b model.Purchase) int {
		return cmp.Or(cmp.Compare(b.Date, a.Date), cmp.Compare(b.Time, a.Time))
	})

	out := model.SearchResult{
		Currency: currency, Rows: []model.Purchase{},
		Persons: make([]model.PersonShare, len(s.people)), Page: max(q.Page, 0),
	}
	at := map[int64]int{}
	for i, one := range s.people {
		out.Persons[i].Person = one.ID
		at[one.ID] = i
	}
	f := Filter{Text: q.Text, Persons: q.Persons, Categories: q.Categories}
	if q.Min {
		lowest := MinShown(currency)
		f.Min = &lowest
	}
	from := out.Page * model.PageSize
	var all, unpaid, exact, rest []model.Purchase
	paid := make([][]model.Purchase, len(s.people))
	for _, pu := range rows {
		f.shownDecimals, f.ownDecimals = currency.Decimals, s.money.rules.Currency().Decimals
		if pu.Currency != nil {
			// Its amount cannot be compared with the least one asked for.
			if q.Min {
				continue
			}
			f.shownDecimals = pu.Currency.Decimals
		}
		if pu.Private && pu.Paid != nil {
			f.ownDecimals = pu.Rate.From.Decimals
		}
		if !f.matches(pu) {
			continue
		}
		if _, is := f.amount(pu); is {
			exact = append(exact, pu)
		} else {
			rest = append(rest, pu)
		}
		out.Older = out.Older || pu.Date < s.ledger.Installation.TrackFrom
		counted := pu.Currency == nil && !pu.Excluded && (pu.As == model.FlowSpending || pu.As == model.FlowRefund)
		i, ok := at[pu.By]
		if ok {
			out.Persons[i].Count++
		}
		if !counted {
			continue
		}
		all = append(all, pu)
		if ok {
			paid[i] = append(paid[i], pu)
		} else {
			unpaid = append(unpaid, pu)
		}
	}
	matched := append(exact, rest...)
	out.Count = len(matched)
	out.Rows = append(out.Rows, matched[min(from, out.Count):min(from+model.PageSize, out.Count)]...)
	out.Total = s.once(all)
	var shares []*model.Cents
	for i := range paid {
		if len(paid[i]) > 0 {
			out.Persons[i].Total = s.once(paid[i])
			shares = append(shares, &out.Persons[i].Total)
		}
	}
	addUp(out.Total-s.once(unpaid), shares)
	out.More = from+len(out.Rows) < out.Count
	return out, nil
}

// searchNames gives what a search calls each account, by its hash: the owner's name as they typed it, else the
// short name, with the ending where two share it, the whole label where even that does not tell them apart, and
// then the bank's name, as for one account at each of two banks.
func (s *sight) searchNames(accounts []seenAccount) map[string]string {
	short, ended, whole := map[string]int{}, map[string]int{}, map[string]int{}
	names := make([]string, len(accounts))
	for i, a := range accounts {
		names[i], _ = s.called(a.Account, s.short(a.Account))
		short[names[i]]++
	}
	for i, a := range accounts {
		if ending := a.Ending(); a.Given == "" && short[names[i]] > 1 && ending != "" {
			names[i] += " ending " + ending
		}
		ended[names[i]]++
	}
	for i, a := range accounts {
		if a.Given == "" && ended[names[i]] > 1 {
			names[i] = a.Name
		}
		whole[names[i]]++
	}
	byHash := map[string]string{}
	for i, a := range accounts {
		if a.Given == "" && whole[names[i]] > 1 {
			names[i] += " (" + a.Approval.Bank.Name + ")"
		}
		byHash[a.Hash] = names[i]
	}
	return byHash
}
