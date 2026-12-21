package view

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

func (v *View) Regular(_ context.Context, _ model.Person) (model.RegularPage, error) {
	return model.RegularPage{}, model.ErrNotBuilt
}
