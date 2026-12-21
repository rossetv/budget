package view

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

func (v *View) Rules(_ context.Context, _ model.Person) ([]model.CategoryRule, error) {
	return nil, model.ErrNotBuilt
}

func (v *View) PreviewRule(_ context.Context, _ model.Person, _ model.RuleDraft) (model.RulePreview, error) {
	return model.RulePreview{}, model.ErrNotBuilt
}

func (v *View) CreateRule(_ context.Context, _ model.Person, _ model.RuleDraft) (model.CategoryRule, model.RulePreview, error) {
	return model.CategoryRule{}, model.RulePreview{}, model.ErrNotBuilt
}

func (v *View) CategoriseNew(_ context.Context, _ []model.EntryKey) error {
	return model.ErrNotBuilt
}
