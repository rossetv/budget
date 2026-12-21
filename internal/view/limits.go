package view

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

func (v *View) Limits(_ context.Context, _ model.Person) (model.Limits, error) {
	return model.Limits{}, model.ErrNotBuilt
}
