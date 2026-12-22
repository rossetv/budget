package store

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestALimitIsSetReplacedAndRemoved(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	ctx := t.Context()
	equal(t, len(get[[]model.CategoryLimit](t)(s.Limits(ctx))), 0)

	must(t, s.SetLimit(ctx, model.CategoryLimit{Category: model.CategoryGroceries, Amount: 20000, Every: model.LimitWeek}))
	must(t, s.SetLimit(ctx, model.CategoryLimit{Category: model.CategoryGroceries, Amount: 50000, Every: model.LimitMonth}))
	want := []model.CategoryLimit{{Category: model.CategoryGroceries, Amount: 50000, Every: model.LimitMonth}}
	equal(t, get[[]model.CategoryLimit](t)(s.Limits(ctx)), want)

	must(t, s.RemoveLimit(ctx, model.CategoryGroceries))
	must(t, s.RemoveLimit(ctx, model.CategoryGroceries))
	equal(t, len(get[[]model.CategoryLimit](t)(s.Limits(ctx))), 0)
}

func TestALimitNeedsASpendingCategoryAndSaneValues(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	ctx := t.Context()
	all := get[[]model.Category](t)(s.Categories(ctx))
	var income int64
	for _, c := range all {
		if c.Income {
			income = c.ID
		}
	}
	wantErr(t, s.SetLimit(ctx, model.CategoryLimit{Category: income, Amount: 100, Every: model.LimitWeek}), model.ErrWrongList)
	wantErr(t, s.SetLimit(ctx, model.CategoryLimit{Category: 9999, Amount: 100, Every: model.LimitWeek}), model.ErrNoCategory)
	for _, l := range []model.CategoryLimit{
		{Category: model.CategoryGroceries, Amount: 0, Every: model.LimitWeek},
		{Category: model.CategoryGroceries, Amount: -5, Every: model.LimitWeek},
		{Category: model.CategoryGroceries, Amount: 100, Every: "year"},
	} {
		if s.SetLimit(ctx, l) == nil {
			t.Errorf("%+v was accepted", l)
		}
	}
	equal(t, len(get[[]model.CategoryLimit](t)(s.Limits(ctx))), 0)
}

func TestALimitGoesWithItsCategory(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	ctx := t.Context()
	must(t, s.AddCategory(ctx, "Pets", "paw"))
	cats := get[[]model.Category](t)(s.Categories(ctx))
	pets := cats[len(cats)-1].ID
	must(t, s.SetLimit(ctx, model.CategoryLimit{Category: pets, Amount: 100, Every: model.LimitWeek}))
	must(t, s.RemoveCategory(ctx, pets))
	equal(t, len(get[[]model.CategoryLimit](t)(s.Limits(ctx))), 0)
}
