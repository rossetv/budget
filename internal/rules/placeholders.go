package rules

import (
	"errors"

	"github.com/rossetv/budget/internal/model"
)

var errNotBuilt = errors.New("not built yet")

// Placeholders for the model methods that are not built here yet.

func (r *Rules) Budgets() model.BudgetList { return model.BudgetList{Entries: []model.BudgetEntry{}} }

func (r *Rules) Plan(model.BudgetEdit) (model.BudgetPlan, error) {
	return model.BudgetPlan{}, errNotBuilt
}

func (r *Rules) Outlook(model.BudgetEdit) (model.BudgetOutlook, error) {
	return model.BudgetOutlook{}, errNotBuilt
}

func (r *Rules) Hidden(model.Date) int { return 0 }
