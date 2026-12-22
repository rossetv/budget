package store

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestTheLedgerSaysWhereEachOwnCategoryCameFrom(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("a", "BOOK", 2000, "2026-03-01", "Dinner"), meal("b", "BOOK", 700, "2026-03-01", "Lunch"),
		meal("c", "BOOK", 300, "2026-03-01", "Coffee"), meal("d", "BOOK", 100, "2026-03-01", "Snack"))
	put(t, s, byAmount(t, s, 2000), model.CategoryShopping, "rule", 7)
	put(t, s, byAmount(t, s, 700), model.CategoryTransport, "pin", nil)
	put(t, s, byAmount(t, s, 300), model.CategoryShopping, "hand", nil)

	l, err := s.Ledger(t.Context())
	must(t, err)
	got := map[model.Cents][2]any{}
	for _, e := range l.Entries {
		got[e.Amount] = [2]any{e.CategorySource, e.CategoryRule}
	}
	want := map[model.Cents][2]any{2000: {"rule", int64(7)}, 700: {"pin", int64(0)}, 300: {"hand", int64(0)}, 100: {"", int64(0)}}
	for amount, w := range want {
		if got[amount] != w {
			t.Errorf("%d: source and rule %v, want %v", amount, got[amount], w)
		}
	}
}
