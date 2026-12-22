package mcp

import (
	"context"
	"errors"
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func (t *tools) limitWrites(s *sdk.Server) {
	write(s, "set_category_limit", "Give a spending category a limit, or change its limit: amount is in major units, a decimal string such as \"150.00\", in the account's currency, and every is week or month. Income categories have no limit. The answer says the limit before (null when it had none) and after."+shared, false, t.setLimit)
	write(s, "remove_category_limit", "Take a category's limit away. The answer says the limit it had."+shared, false, t.removeLimit)
}

type limitSet struct {
	Every string `json:"every"`
	Limit money  `json:"limit"`
}

type limitChanged struct {
	Category  int64        `json:"category"`
	Before    *limitSet    `json:"before"`
	After     *limitSet    `json:"after"`
	Untrusted categoryName `json:"untrusted"`
}

type limitIn struct {
	Category int64  `json:"category" jsonschema:"the spending category's id, from list_categories"`
	Amount   string `json:"amount" jsonschema:"major units as a decimal string such as 150.00"`
	Every    string `json:"every" jsonschema:"week or month"`
}

type limitOut struct {
	Category int64 `json:"category" jsonschema:"the category's id, from list_category_limits"`
}

// limitOf finds one category's limit in the household's limits, with the account's currency.
func (t *tools) limitOf(ctx context.Context, category int64) (*limitSet, string, model.Currency, error) {
	page, err := t.view.Limits(ctx, t.me)
	if err != nil {
		return nil, "", model.Currency{}, err
	}
	for _, r := range page.Rows {
		if r.Category == category {
			return &limitSet{Every: string(r.Every), Limit: amount(r.Limit, page.Currency)}, r.Name, page.Currency, nil
		}
	}
	name := ""
	for _, c := range page.Unset {
		if c.ID == category {
			name = c.Name
		}
	}
	return nil, name, page.Currency, nil
}

func (t *tools) setLimit(ctx context.Context, in limitIn) (any, string, error) {
	if in.Category <= 0 {
		return nil, "", badInput{"category", "category is a spending category's id."}
	}
	if in.Every != string(model.LimitWeek) && in.Every != string(model.LimitMonth) {
		return nil, "", badInput{"every", "every is week or month."}
	}
	before, _, cur, err := t.limitOf(ctx, in.Category)
	if err != nil {
		return nil, "", err
	}
	decimals := cur.Decimals
	if cur.Code == "" {
		decimals = 2
	}
	c, err := cents("amount", &in.Amount, decimals)
	if err != nil {
		return nil, "", err
	}
	if *c <= 0 || *c > model.MaxBudget {
		return nil, "", badInput{"amount", "amount must be above nothing and not absurdly large."}
	}
	if err := t.store.SetLimit(ctx, model.CategoryLimit{Category: in.Category, Amount: *c, Every: model.LimitEvery(in.Every)}); err != nil {
		if errors.Is(err, model.ErrWrongList) {
			return nil, "", badInput{"category", "Income categories have no limit: choose a spending category."}
		}
		return nil, "", err
	}
	after, name, cur, err := t.limitOf(ctx, in.Category)
	if err != nil {
		return nil, "", err
	}
	if after == nil {
		return nil, "", model.ErrNotFound // the category went between the write and the read
	}
	out := limitChanged{Category: in.Category, Before: before, After: after, Untrusted: categoryName{shortened(name)}}
	return out, fmt.Sprintf("The limit is now %s a %s.", after.Limit, after.Every), nil
}

func (t *tools) removeLimit(ctx context.Context, in limitOut) (any, string, error) {
	before, name, _, err := t.limitOf(ctx, in.Category)
	if err != nil {
		return nil, "", err
	}
	if before == nil {
		return nil, "", badInput{"category", "That category has no limit."}
	}
	if err := t.store.RemoveLimit(ctx, in.Category); err != nil {
		return nil, "", err
	}
	return limitChanged{Category: in.Category, Before: before, Untrusted: categoryName{shortened(name)}}, "The limit is removed.", nil
}
