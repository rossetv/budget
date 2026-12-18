package web

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

// Placeholders for the model methods that are not routed here yet.

func (f *fakeReader) SetTracking(context.Context, model.Date) error { return nil }

func (f *fakeReader) ChangeBudgets(context.Context, model.BudgetEdit) error { return nil }
