package view

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

// minShown is the "20 or more" chip's round amount in the shown currency.
func minShown(c model.Currency) model.Cents {
	units := int64(20)
	if c.Code == "KZT" {
		units = 10000
	}
	return model.Cents(units * pow10(c.Decimals).Int64())
}

// Search finds purchases since tracking began, or since the person's look-back, newest first, a page at a time.
// The total is what counts as spending among every match (money in and what is left out add nothing), the count
// is every match; each household person has a share, those with nothing too. A row with no payer is in the total
// and count but in no person's share.
func (v *View) Search(ctx context.Context, p model.Person, q model.SearchQuery) (model.SearchResult, error) {
	f := Filter{Text: q.Text, Persons: q.Persons, Categories: q.Categories}
	if q.Min {
		f.Bounds = func(shown model.Currency) (*model.Cents, *model.Cents, error) {
			m := minShown(shown)
			return &m, nil, nil
		}
	}
	all, err := v.FindAll(ctx, p, f)
	if err != nil {
		return model.SearchResult{}, err
	}
	people, err := v.store.People(ctx)
	if err != nil {
		return model.SearchResult{}, err
	}
	out := model.SearchResult{
		Currency: all.Currency, Rows: []model.Purchase{}, Count: len(all.Purchases),
		Persons: make([]model.PersonShare, len(people)), Page: max(q.Page, 0),
	}
	at := map[int64]int{}
	for i, one := range people {
		out.Persons[i].Person = one.ID
		at[one.ID] = i
	}
	for _, found := range all.Purchases {
		pu := found.Purchase
		counted := !pu.Excluded && (pu.As == model.FlowSpending || pu.As == model.FlowRefund)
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
	from := min(out.Page*model.PageSize, len(all.Purchases))
	to := min(from+model.PageSize, len(all.Purchases))
	for _, found := range all.Purchases[from:to] {
		out.Rows = append(out.Rows, found.Purchase)
	}
	out.More = to < len(all.Purchases)
	return out, nil
}
