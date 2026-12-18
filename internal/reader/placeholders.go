package reader

import (
	"context"
	"errors"

	"github.com/rossetv/budget/internal/model"
)

var errNotBuilt = errors.New("not built yet")

// Placeholders for the model methods that are not built here yet.

func (r *Reader) SetTracking(context.Context, model.Date) error { return errNotBuilt }

func (r *Reader) ChangeBudgets(context.Context, model.BudgetEdit) error { return errNotBuilt }
