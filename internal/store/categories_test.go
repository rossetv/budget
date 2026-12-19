package store

import (
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestCategoriesStartWithTheBuiltInsAndCanBeChanged(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	ctx := t.Context()
	equal(t, get[[]model.Category](t)(s.Categories(ctx)), model.DefaultCategories)

	must(t, s.AddCategory(ctx, "Pets", "paw"))
	cats := get[[]model.Category](t)(s.Categories(ctx))
	if len(cats) != len(model.DefaultCategories)+1 || cats[len(cats)-1].Name != "Pets" || cats[len(cats)-1].Icon != "paw" {
		t.Fatalf("Pets was not added: %+v", cats[len(cats)-1])
	}
	pets := cats[len(cats)-1].ID
	wantErr(t, s.AddCategory(ctx, "groceries", "cart"), model.ErrNameTaken)

	// A renamed built-in keeps its id, so a merchant category code still finds it.
	must(t, s.RenameCategory(ctx, model.CategoryGroceries, "Food", "cup"))
	if c := categoryNamed(t, s, "Food"); c.ID != model.CategoryGroceries || c.Icon != "cup" {
		t.Errorf("renamed to %+v", c)
	}
	must(t, s.RenameCategory(ctx, model.CategoryGroceries, "Food", "tag")) // its own name is fine
	wantErr(t, s.RenameCategory(ctx, pets, "food", "paw"), model.ErrNameTaken)
	wantErr(t, s.RenameCategory(ctx, 999, "Nothing", "tag"), model.ErrNotFound)

	must(t, s.RemoveCategory(ctx, model.CategoryEatingOut))
	wantErr(t, s.RemoveCategory(ctx, model.CategoryEatingOut), model.ErrNotFound)
	if slices.ContainsFunc(get[[]model.Category](t)(s.Categories(ctx)), func(c model.Category) bool { return c.ID == model.CategoryEatingOut }) {
		t.Error("a removed category is still listed")
	}
}

func categoryNamed(t *testing.T, s *Store, name string) model.Category {
	t.Helper()
	for _, c := range get[[]model.Category](t)(s.Categories(t.Context())) {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no category %q", name)
	return model.Category{}
}

func TestAMerchantsNameAndCategoryGoByItsPlainName(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	ctx := t.Context()
	cat := model.CategoryShopping

	must(t, s.RenameMerchant(ctx, "Kestrel Market", "Corner shop"))
	must(t, s.SetMerchantCategory(ctx, "  KESTREL MARKET ", &cat))
	list := ledger(t, s).Merchants
	if len(list) != 1 || list[0] != (model.Merchant{Merchant: "kestrel market", Custom: "Corner shop", CategoryID: cat}) {
		t.Fatalf("merchants are %+v", list)
	}
	must(t, s.RenameMerchant(ctx, "Kestrel Market", ""))
	if got := ledger(t, s).Merchants; len(got) != 1 || got[0].Custom != "" || got[0].CategoryID != cat {
		t.Fatalf("merchants are %+v", got)
	}

	// Removing the category leaves the merchant without a default, and its name stays.
	must(t, s.RemoveCategory(ctx, cat))
	if got := ledger(t, s).Merchants; len(got) != 1 || got[0].CategoryID != 0 {
		t.Fatalf("merchants are %+v", got)
	}
	must(t, s.SetMerchantCategory(ctx, "Kestrel Market", nil))
	if got := ledger(t, s).Merchants; len(got) != 0 {
		t.Fatalf("an empty merchant rule was kept: %+v", got)
	}
	wantErr(t, s.SetMerchantCategory(ctx, "Kestrel Market", &cat), model.ErrNoCategory)
	wantErr(t, s.RenameMerchant(ctx, "   ", "x"), model.ErrNotFound)
}

func TestAPurchaseHasACategoryOfItsOwn(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", "BOOK", 100))
	ctx := t.Context()
	e := onlyEntry(t, s)
	cat := model.CategoryGroceries

	must(t, s.SetPurchaseCategory(ctx, e.ID(), &cat))
	if got := onlyEntry(t, s).Category; got == nil || *got != cat {
		t.Fatalf("category is %v", got)
	}
	zero := int64(0)
	must(t, s.SetPurchaseCategory(ctx, e.ID(), &zero))
	if got := onlyEntry(t, s).Category; got == nil || *got != 0 {
		t.Fatalf("uncategorised is %v, want a pointer to 0", got)
	}
	must(t, s.SetPurchaseCategory(ctx, e.ID(), nil))
	if got := onlyEntry(t, s).Category; got != nil {
		t.Fatalf("removed choice is %v", got)
	}
	wantErr(t, s.SetPurchaseCategory(ctx, "no such purchase", &cat), model.ErrNotFound)
	unknown := int64(999)
	wantErr(t, s.SetPurchaseCategory(ctx, e.ID(), &unknown), model.ErrNoCategory)

	// Removing the category leaves the purchase explicitly uncategorised.
	must(t, s.SetPurchaseCategory(ctx, e.ID(), &cat))
	must(t, s.RemoveCategory(ctx, cat))
	if got := onlyEntry(t, s).Category; got == nil || *got != 0 {
		t.Fatalf("after removing its category it is %v", got)
	}
}

func TestAPendingPurchasesCategoryLastsWhileItIsReadAgainAndWhenItBooks(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	pending := entry("", "PDNG", 100)
	read(t, s, id, pending)
	e := onlyEntry(t, s)
	cat := model.CategoryGroceries
	must(t, s.SetPurchaseCategory(ctx, e.ID(), &cat))

	// Still pending, under the same temporary key.
	read(t, s, id, pending)
	if got := onlyEntry(t, s); got.Key == "" || got.Category == nil || *got.Category != cat {
		t.Fatalf("pending after another read: %+v", got)
	}

	// Booked with a real reference and the next day, as the bank sends it.
	booked := pending
	booked.Reference, booked.Status, booked.BookingDate = "final", model.StatusBooked, "2026-03-02"
	read(t, s, id, booked)
	if got := onlyEntry(t, s); got.Key != "final" || got.Status != model.StatusBooked || got.Category == nil || *got.Category != cat {
		t.Fatalf("booked: %+v", got)
	}
}

func onlyEntry(t *testing.T, s *Store) model.Entry {
	t.Helper()
	var list []model.Entry
	for _, e := range ledger(t, s).Entries {
		if e.Account == main {
			list = append(list, e)
		}
	}
	if len(list) != 1 {
		t.Fatalf("%d entries, want 1", len(list))
	}
	return list[0]
}
