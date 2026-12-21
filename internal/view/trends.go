package view

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

func (v *View) Trends(_ context.Context, _ model.Person, _ model.TrendBy, _ int64) (model.Trends, error) {
	return model.Trends{}, model.ErrNotBuilt
}
