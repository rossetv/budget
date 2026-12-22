package view

import (
	"errors"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestCategoryUsesCountsWhatThePersonMaySee(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	all, err := h.CategoryUses(t.Context(), h.alex, model.CategoryGroceries)
	h.must(err)
	if all.Purchases != 2 || all.Limited || all.Limit || all.Rules != 0 {
		t.Errorf("Alex is told %+v, want both purchases and nothing else", all)
	}
	some, err := h.CategoryUses(t.Context(), h.sam, model.CategoryGroceries)
	h.must(err)
	if some.Purchases != 1 || !some.Limited {
		t.Errorf("Sam, who may not see January, is told %+v", some)
	}
	if _, err := h.CategoryUses(t.Context(), h.alex, 4000); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("an unknown category gives %v, want ErrNotFound", err)
	}
}
