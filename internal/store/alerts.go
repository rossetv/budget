package store

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

func (s *Store) HasSentAlert(_ context.Context, _ int64, _ model.AlertKind, _, _ string) (bool, error) {
	return false, model.ErrNotBuilt
}

func (s *Store) MarkAlertSent(_ context.Context, _ int64, _ model.AlertKind, _, _ string) error {
	return model.ErrNotBuilt
}

func (s *Store) PruneSentAlerts(_ context.Context, _ model.Date) error {
	return model.ErrNotBuilt
}
