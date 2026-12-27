package view

import (
	"context"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// SeesMerchant says whether a row the person may see, on the budget's list or on an account's statement, is of
// this shop or payer.
func (v *View) SeesMerchant(ctx context.Context, p model.Person, merchant string) (bool, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return false, err
	}
	want := model.MerchantKey(merchant)
	if slices.ContainsFunc(s.money.spending(), func(b model.Spending) bool {
		return model.MerchantKey(model.MerchantOf(b.Entry, s.ledger.Accounts)) == want
	}) {
		return true, nil
	}
	rest, _, err := v.beyond(ctx, s, s.money.rules.Currency(), func(seenAccount) bool { return true }, func(model.Entry) bool { return true })
	return slices.ContainsFunc(rest, func(row model.Purchase) bool { return model.MerchantKey(row.Merchant) == want }), err
}
