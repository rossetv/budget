package store

import (
	"errors"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func ruleFor(contains string, category int64) model.CategoryRule {
	return model.CategoryRule{Contains: contains, Band: model.BandAny, Category: category}
}

func sourceOf(t *testing.T, s *Store, e model.Entry) (category int64, source string, rule int64) {
	t.Helper()
	var c, r *int64
	err := s.db.QueryRowContext(t.Context(), `SELECT category, source, rule_id FROM entry_categories WHERE account = ? AND key = ?`, e.Account, e.Key).Scan(&c, &source, &r)
	if err != nil {
		return 0, "", 0
	}
	if c != nil {
		category = *c
	}
	if r != nil {
		rule = *r
	}
	return category, source, rule
}

func put(t *testing.T, s *Store, e model.Entry, category int64, source string, rule any) {
	t.Helper()
	_, err := s.db.ExecContext(t.Context(), `INSERT INTO entry_categories (account, key, category, source, rule_id) VALUES (?, ?, ?, ?, ?)`, e.Account, e.Key, category, source, rule)
	must(t, err)
}

func TestRulesKeepAnOrderAndOnlyTakeSpendingCategories(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	ctx := t.Context()
	a := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor(" Corner  BAKERY ", model.CategoryGroceries)))
	b := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("bus", model.CategoryEatingOut)))
	c := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("rail", model.CategoryEatingOut)))
	if a.Key != "corner bakery" || a.Position != 1 || b.Position != 2 || c.Position != 3 {
		t.Fatalf("created %+v %+v %+v", a, b, c)
	}

	income := categoryNamed(t, s, "Salary").ID
	_, err := s.CreateRule(ctx, ruleFor("pay", income))
	wantErr(t, err, model.ErrWrongList)
	_, err = s.CreateRule(ctx, ruleFor("pay", 9999))
	wantErr(t, err, model.ErrNoCategory)
	if _, err := s.CreateRule(ctx, ruleFor("  ", model.CategoryGroceries)); err == nil {
		t.Error("a rule with no text was kept")
	}
	over := ruleFor("x", model.CategoryGroceries)
	over.Band = model.BandOver
	if _, err := s.CreateRule(ctx, over); err == nil {
		t.Error("an over rule with no amount was kept")
	}

	must(t, s.ReorderRules(ctx, []int64{c.ID, a.ID, b.ID}))
	got := get[[]model.CategoryRule](t)(s.Rules(ctx))
	ids := []int64{}
	for i, r := range got {
		ids = append(ids, r.ID)
		if r.Position != i+1 {
			t.Errorf("position %d for %+v", i+1, r)
		}
	}
	equal(t, ids, []int64{c.ID, a.ID, b.ID})

	for _, bad := range [][]int64{{a.ID, b.ID}, {a.ID, b.ID, c.ID, 99}, {a.ID, a.ID, b.ID}, {a.ID, b.ID, 99}} {
		wantErr(t, s.ReorderRules(ctx, bad), model.ErrNotFound)
	}
	equal(t, get[[]model.CategoryRule](t)(s.Rules(ctx)), got)
}

func TestAMoveMayNotLeaveARuleNothingToTake(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	ctx := t.Context()
	narrow := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("corner bakery", model.CategoryGroceries)))
	other := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("bus", model.CategoryEatingOut)))
	wide := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("bakery", model.CategoryEatingOut)))
	was := get[[]model.CategoryRule](t)(s.Rules(ctx))

	err := s.ReorderRules(ctx, []int64{wide.ID, narrow.ID, other.ID})
	var dead *model.RuleExistsError
	if !errors.As(err, &dead) || err.Error() != `Rule 1, "corner bakery", would never match.` {
		t.Fatalf("the move gave %v", err)
	}
	equal(t, get[[]model.CategoryRule](t)(s.Rules(ctx)), was)

	// One already left with nothing holds no other move back, and can be moved to where it matches again.
	_, err = s.db.ExecContext(ctx, `UPDATE category_rules SET position = CASE id WHEN ? THEN 1 WHEN ? THEN 3 ELSE position END`, wide.ID, narrow.ID)
	must(t, err)
	must(t, s.ReorderRules(ctx, []int64{other.ID, wide.ID, narrow.ID}))
	must(t, s.ReorderRules(ctx, []int64{other.ID, narrow.ID, wide.ID}))
}

func TestApplyingARuleNeverChangesAHandPick(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	read(t, s, id, entry("a", model.StatusBooked, 100), entry("b", model.StatusBooked, 200), entry("c", model.StatusBooked, 300))
	byRef := func(amount model.Cents) model.Entry { return byAmount(t, s, amount) }
	hand, pin, none := byRef(100), byRef(200), byRef(300)
	put(t, s, hand, model.CategoryShopping, model.SourceHand, nil)
	put(t, s, pin, model.CategoryShopping, model.SourcePin, nil)

	r := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("bakery", model.CategoryGroceries)))
	changed := get[[]string](t)(s.ApplyRule(ctx, r.ID, []string{hand.ID(), pin.ID(), none.ID(), "unknown"}))
	slices.Sort(changed)
	want := []string{pin.ID(), none.ID()}
	slices.Sort(want)
	equal(t, changed, want)

	cat, src, _ := sourceOf(t, s, hand)
	equal(t, [2]any{cat, src}, [2]any{int64(model.CategoryShopping), model.SourceHand})
	for _, e := range []model.Entry{pin, none} {
		cat, src, rule := sourceOf(t, s, e)
		equal(t, [3]any{cat, src, rule}, [3]any{int64(model.CategoryGroceries), model.SourceRule, r.ID})
	}
	equal(t, len(get[[]string](t)(s.ApplyRule(ctx, r.ID, []string{pin.ID(), none.ID()}))), 0)
	_, err := s.ApplyRule(ctx, 99, nil)
	wantErr(t, err, model.ErrNotFound)
}

func TestARuleOverwritesALowerOnesResultButNotAHigherOnes(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	read(t, s, id, entry("a", model.StatusBooked, 100), entry("b", model.StatusBooked, 200), entry("c", model.StatusBooked, 300))
	fromHigh, fromLow, fromGone := byAmount(t, s, 100), byAmount(t, s, 200), byAmount(t, s, 300)
	high := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("bakery", model.CategoryGroceries)))
	mid := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("corner", model.CategoryEatingOut)))
	low := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("r b", model.CategoryShopping)))
	gone := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("akery", model.CategoryShopping)))
	put(t, s, fromHigh, model.CategoryGroceries, model.SourceRule, high.ID)
	put(t, s, fromLow, model.CategoryShopping, model.SourceRule, low.ID)
	put(t, s, fromGone, model.CategoryShopping, model.SourceRule, gone.ID)
	must(t, s.DeleteRule(ctx, gone.ID))
	_, src, _ := sourceOf(t, s, fromGone)
	equal(t, src, model.SourceRule) // deleting leaves the category

	changed := get[[]string](t)(s.ApplyRule(ctx, mid.ID, []string{fromHigh.ID(), fromLow.ID(), fromGone.ID()}))
	slices.Sort(changed)
	want := []string{fromLow.ID(), fromGone.ID()}
	slices.Sort(want)
	equal(t, changed, want)
	cat, _, by := sourceOf(t, s, fromHigh)
	equal(t, [2]int64{cat, by}, [2]int64{model.CategoryGroceries, high.ID})
	cat, _, by = sourceOf(t, s, fromLow)
	equal(t, [2]int64{cat, by}, [2]int64{model.CategoryEatingOut, mid.ID})
	wantErr(t, s.DeleteRule(ctx, gone.ID), model.ErrNotFound)
}

func TestRulePositionsStayOneToNWhateverIsAskedOrDeleted(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	ctx := t.Context()
	first := ruleFor("bus", model.CategoryEatingOut)
	first.Position = 5
	a := get[model.CategoryRule](t)(s.CreateRule(ctx, first))
	second := ruleFor("rail", model.CategoryEatingOut)
	second.Position = 5
	b := get[model.CategoryRule](t)(s.CreateRule(ctx, second))
	c := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("tram", model.CategoryEatingOut)))
	equal(t, [3]int{a.Position, b.Position, c.Position}, [3]int{1, 2, 3})

	must(t, s.DeleteRule(ctx, a.ID))
	got := get[[]model.CategoryRule](t)(s.Rules(ctx))
	equal(t, [2]any{got[0].ID, got[0].Position}, [2]any{b.ID, 1})
	equal(t, [2]any{got[1].ID, got[1].Position}, [2]any{c.ID, 2})
}

func TestApplyingARuleLeavesWhatIsAlreadyInItsCategoryAndWhatItDoesNotTake(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	pinned, other, back := entry("a", model.StatusBooked, 100), entry("b", model.StatusBooked, 200), entry("c", model.StatusBooked, 300)
	other.Creditor.Name = "Harbour Grill"
	back.Credit, back.Kind, back.Card = true, model.EntryTransfer, model.Card{}
	back.Debtor = model.Party{Name: "Corner Bakery"}
	read(t, s, id, pinned, other, back)
	pinned, other, back = byAmount(t, s, 100), byAmount(t, s, 200), byAmount(t, s, 300)
	put(t, s, pinned, model.CategoryGroceries, model.SourcePin, nil)

	r := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("bakery", model.CategoryGroceries)))
	changed := get[[]string](t)(s.ApplyRule(ctx, r.ID, []string{pinned.ID(), other.ID(), back.ID()}))
	equal(t, len(changed), 0)
	cat, src, by := sourceOf(t, s, pinned)
	equal(t, [3]any{cat, src, by}, [3]any{int64(model.CategoryGroceries), model.SourcePin, int64(0)})
	for _, e := range []model.Entry{other, back} {
		_, src, _ := sourceOf(t, s, e)
		equal(t, src, "")
	}
}

func TestARuleIsNeverAppliedToAnAccountThatDoesNotCount(t *testing.T) {
	t.Parallel()
	s, counted, private := shopOnBoth(t)
	ctx := t.Context()
	r := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("bakery", model.CategoryGroceries)))
	equal(t, get[[]string](t)(s.ApplyRule(ctx, r.ID, []string{counted.ID(), private.ID()})), []string{counted.ID()})
	_, src, _ := sourceOf(t, s, private)
	equal(t, src, "")
}

func TestAnIdenticalRuleIsNotKeptAndAChangedOneKeepsItsPlace(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	ctx := t.Context()
	a := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("cafe", model.CategoryEatingOut)))
	b := get[model.CategoryRule](t)(s.CreateRule(ctx, ruleFor("bus", model.CategoryEatingOut)))

	var twin *model.RuleExistsError
	if _, err := s.CreateRule(ctx, ruleFor("  CAFE ", model.CategoryGroceries)); !errors.As(err, &twin) || twin.Rule != a.ID {
		t.Errorf("a second rule for the same words: %v", err)
	}
	b.Contains = "cafe"
	if _, err := s.UpdateRule(ctx, b); !errors.As(err, &twin) {
		t.Errorf("changed into a twin: %v", err)
	}
	a.Contains, a.Category = "coffee", model.CategoryGroceries
	get[model.CategoryRule](t)(s.UpdateRule(ctx, a))
	got := get[[]model.CategoryRule](t)(s.Rules(ctx))
	equal(t, [3]any{got[0].ID, got[0].Position, got[0].Key}, [3]any{a.ID, 1, "coffee"})
	a.ID = 9999
	_, err := s.UpdateRule(ctx, a)
	wantErr(t, err, model.ErrNotFound)
}
