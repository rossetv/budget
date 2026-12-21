package store

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

func (s *Store) Rules(_ context.Context) ([]model.CategoryRule, error) {
	return nil, model.ErrNotBuilt
}

func (s *Store) CreateRule(_ context.Context, _ model.CategoryRule) (model.CategoryRule, error) {
	return model.CategoryRule{}, model.ErrNotBuilt
}

func (s *Store) ReorderRules(_ context.Context, _ []int64) error {
	return model.ErrNotBuilt
}

func (s *Store) DeleteRule(_ context.Context, _ int64) error {
	return model.ErrNotBuilt
}

func (s *Store) ApplyRule(_ context.Context, _ int64, _ []string) ([]string, error) {
	return nil, model.ErrNotBuilt
}
