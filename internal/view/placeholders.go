package view

import (
	"context"
	"errors"

	"github.com/rossetv/budget/internal/model"
)

var errNotBuilt = errors.New("not built yet")

// Placeholders for the model methods that are not built here yet.

func (v *View) PreviewBudgets(context.Context, model.BudgetEdit) (model.BudgetOutlook, error) {
	return model.BudgetOutlook{}, errNotBuilt
}

func (v *View) PreviewTracking(context.Context, model.TrackingChange) (model.TrackingPreview, error) {
	return model.TrackingPreview{}, errNotBuilt
}

func (v *View) PeriodBoth(ctx context.Context, p model.Person, ago int) (model.PeriodPage, error) {
	return v.Period(ctx, p, ago)
}
