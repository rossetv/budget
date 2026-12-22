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

// Search finds purchases of every account the person may see, newest first, a page at a time: all of those of
// their own accounts, else the shared budget's since tracking began and those of the accounts that do not count,
// no older than the person's look-back. The total is what counts as spending among every match (money in, what is left out
// and what has no rate add nothing), the count is every match; each household person has a share, those with
// nothing too. A row with no payer is in the total and count but in no person's share.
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
	// A private row says which account it is of by its id, one of the budget's only by the whole label.
	byID, byLabel := searchNames(seen)
	for i, pu := range rows {
		if pu.Private {
			rows[i].Account = byID[pu.AccountID]
		} else if name, ok := byLabel[pu.Account]; ok {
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
		if out.Count >= from && len(out.Rows) < model.PageSize {
			out.Rows = append(out.Rows, pu)
		}
		out.Count++
		out.Older = out.Older || pu.Date < s.ledger.Installation.TrackFrom
		counted := pu.Currency == nil && !pu.Excluded && (pu.As == model.FlowSpending || pu.As == model.FlowRefund)
		if counted {
			out.Total += pu.Amount
		}
		if i, ok := at[pu.By]; ok {
			out.Persons[i].Count++
			if counted {
				out.Persons[i].Total += pu.Amount
			}
		}
	}
	out.More = from+len(out.Rows) < out.Count
	return out, nil
}

// searchNames gives what a search calls each account, by its hash and by its label: the short name, with the
// ending where two share it, and the whole label where even that does not tell them apart.
func searchNames(accounts []seenAccount) (byID, byLabel map[string]string) {
	short, ended := map[string]int{}, map[string]int{}
	names := make([]string, len(accounts))
	for i, a := range accounts {
		names[i] = shortName(a.Account)
		short[names[i]]++
	}
	for i, a := range accounts {
		if number := a.Number(); short[names[i]] > 1 && number != "" {
			names[i] += " ending " + number[max(0, len(number)-numberEnding):]
		}
		ended[names[i]]++
	}
	byID, byLabel = map[string]string{}, map[string]string{}
	for i, a := range accounts {
		if ended[names[i]] > 1 {
			names[i] = a.Name
		}
		byID[a.Hash], byLabel[a.Name] = names[i], names[i]
	}
	return byID, byLabel
}
