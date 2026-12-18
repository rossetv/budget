package store

import (
	"context"
	"errors"

	"github.com/rossetv/budget/internal/model"
)

var errNotBuilt = errors.New("not built yet")

// Placeholders for the model methods that are not built here yet.

func (s *Store) ChangeBudgets(context.Context, func(model.Ledger) (model.BudgetPlan, error)) error {
	return errNotBuilt
}

func (s *Store) SaveRates(context.Context, model.DayRates, bool) error { return errNotBuilt }

func (s *Store) RatesOn(context.Context, model.Date) (model.DayRates, error) {
	return model.DayRates{}, errNotBuilt
}

func (s *Store) RateDays(context.Context, model.Date, model.Date) ([]model.Date, error) {
	return nil, errNotBuilt
}
