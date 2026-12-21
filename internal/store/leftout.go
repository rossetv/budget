package store

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

func (s *Store) LeftOut(_ context.Context) ([]string, error) {
	return nil, model.ErrNotBuilt
}

func (s *Store) SetLeftOut(_ context.Context, _ string, _ bool) error {
	return model.ErrNotBuilt
}
