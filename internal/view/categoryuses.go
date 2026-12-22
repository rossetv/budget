package view

import (
	"context"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// CategoryUses says what removing a category would take with it, counting only the purchases the person may see.
func (v *View) CategoryUses(ctx context.Context, p model.Person, category int64) (model.CategoryUses, error) {
	page, err := v.Rules(ctx, p)
	if err != nil {
		return model.CategoryUses{}, err
	}
	if !slices.ContainsFunc(page.Categories, func(c model.Category) bool { return c.ID == category }) {
		return model.CategoryUses{}, model.ErrNotFound
	}
	limits, err := v.store.Limits(ctx)
	if err != nil {
		return model.CategoryUses{}, err
	}
	counted, err := v.FindAll(ctx, p, Filter{CategoryID: category})
	if err != nil {
		return model.CategoryUses{}, err
	}
	private, _, err := v.Private(ctx, p, func(model.Entry) bool { return true })
	if err != nil {
		return model.CategoryUses{}, err
	}
	uses := model.CategoryUses{
		Purchases: len(counted.Purchases),
		Limited:   page.Limited,
		Limit:     slices.ContainsFunc(limits, func(l model.CategoryLimit) bool { return l.Category == category }),
	}
	for _, own := range private {
		if own.CategoryID == category {
			uses.Purchases++
		}
	}
	for _, rule := range page.Rules {
		if rule.Category == category {
			uses.Rules++
		}
	}
	return uses, nil
}
