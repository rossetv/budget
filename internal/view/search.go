package view

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

func (v *View) Search(_ context.Context, _ model.Person, _ model.SearchQuery) (model.SearchResult, error) {
	return model.SearchResult{}, model.ErrNotBuilt
}
