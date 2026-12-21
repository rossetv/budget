package store

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

func (s *Store) Limits(_ context.Context) ([]model.CategoryLimit, error) {
	return nil, model.ErrNotBuilt
}

func (s *Store) SetLimit(_ context.Context, _ model.CategoryLimit) error {
	return model.ErrNotBuilt
}

func (s *Store) RemoveLimit(_ context.Context, _ int64) error {
	return model.ErrNotBuilt
}
