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
	all := get[[]model.Category](t)(s.Categories(ctx))
	equal(t, all[:len(model.DefaultCategories)], model.DefaultCategories)
	var income []string
	for _, c := range all[len(model.DefaultCategories):] {
		if !c.Income || c.Allowance != (c.Name == "Budget allowance") {
			t.Fatalf("%+v is not a plain income category", c)
		}
		income = append(income, c.Name)
	}
	equal(t, income, []string{"Budget allowance", "Salary", "Interest", "Gifts", "Other income"})

	must(t, s.AddCategory(ctx, "Pets", "paw"))
	cats := get[[]model.Category](t)(s.Categories(ctx))
	if len(cats) != len(all)+1 || cats[len(cats)-1].Name != "Pets" || cats[len(cats)-1].Icon != "paw" {
		t.Fatalf("Pets was not added: %+v", cats[len(cats)-1])
	}
	pets := cats[len(cats)-1].ID
	wantErr(t, s.AddCategory(ctx, "groceries", "cart"), model.ErrNameTaken)

	// A renamed built-in keeps its id.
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

	must(t, s.SetPurchaseCategory(ctx, e.ID(), cat))
	if got := onlyEntry(t, s).Category; got == nil || *got != cat {
		t.Fatalf("category is %v", got)
	}
	must(t, s.SetPurchaseCategory(ctx, e.ID(), 0))
	if got := onlyEntry(t, s).Category; got == nil || *got != 0 {
		t.Fatalf("uncategorised is %v, want a pointer to 0", got)
	}
	wantErr(t, s.SetPurchaseCategory(ctx, "no such purchase", cat), model.ErrNotFound)
	wantErr(t, s.SetPurchaseCategory(ctx, e.ID(), 999), model.ErrNoCategory)

	// Removing the category leaves the purchase explicitly uncategorised.
	must(t, s.SetPurchaseCategory(ctx, e.ID(), cat))
	must(t, s.RemoveCategory(ctx, cat))
	if got := onlyEntry(t, s).Category; got == nil || *got != 0 {
		t.Fatalf("after removing its category it is %v", got)
	}
}

// shownBy says the category a purchase shows: its own, else the one remembered for its merchant.
func shownBy(l model.Ledger, reference string) int64 {
	for _, e := range l.Entries {
		if e.Reference != reference {
			continue
		}
		if e.Category != nil {
			return *e.Category
		}
		for _, m := range l.Merchants {
			if m.Merchant == model.MerchantKey(model.MerchantOf(e, l.Accounts)) {
				return m.CategoryID
			}
		}
	}
	return 0
}

func TestAPickNeverChangesWhatAPurchaseAlreadyThereShows(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	pick := func(reference string, category int64) {
		t.Helper()
		for _, e := range ledger(t, s).Entries {
			if e.Reference == reference {
				must(t, s.SetPurchaseCategory(ctx, e.ID(), category))
				return
			}
		}
		t.Fatalf("no purchase %q", reference)
	}
	refund := entry("R", "BOOK", 100)
	refund.Credit, refund.Creditor, refund.Debtor = true, model.Party{}, model.Party{Name: "CORNER  bakery"}

	// B has a choice of its own; the merchant's remembered category moves on without it.
	read(t, s, id, entry("B", "BOOK", 100), entry("X", "BOOK", 100))
	pick("B", model.CategoryEatingOut)
	pick("X", model.CategoryShopping)
	// A and the refund R follow what is remembered.
	read(t, s, id, entry("A", "BOOK", 100), refund, entry("C", "BOOK", 100))
	before := map[string]int64{}
	for _, r := range []string{"A", "B", "R", "X"} {
		before[r] = shownBy(ledger(t, s), r)
	}
	if before["A"] != model.CategoryShopping || before["R"] != model.CategoryShopping || before["B"] != model.CategoryEatingOut {
		t.Fatalf("set up wrongly: %v", before)
	}

	pick("C", model.CategoryHealth)

	l := ledger(t, s)
	for r, want := range before {
		if got := shownBy(l, r); got != want {
			t.Errorf("%s shows %d after a pick on C, showed %d", r, got, want)
		}
	}
	if got := shownBy(l, "C"); got != model.CategoryHealth {
		t.Errorf("C shows %d, want the pick", got)
	}
	read(t, s, id, entry("D", "BOOK", 100))
	if got := shownBy(ledger(t, s), "D"); got != model.CategoryHealth {
		t.Errorf("a purchase added afterwards shows %d, want the pick", got)
	}

	// Picking none makes the next new purchase uncategorised, and the earlier ones still show theirs.
	pick("D", 0)
	read(t, s, id, entry("E", "BOOK", 100))
	l = ledger(t, s)
	if got := shownBy(l, "E"); got != 0 {
		t.Errorf("after picking none a new purchase shows %d", got)
	}
	if got := shownBy(l, "C"); got != model.CategoryHealth {
		t.Errorf("C shows %d after a pick of none on D", got)
	}
}

func TestAPickOnAPurchaseWithNoMerchantLeavesMerchantsAlone(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	nameless := entry("N", "BOOK", 100)
	nameless.Creditor = model.Party{}
	read(t, s, id, nameless, entry("B", "BOOK", 100))
	must(t, s.SetPurchaseCategory(ctx, onlyNamed(t, s, "N").ID(), model.CategoryHealth))
	if got := onlyNamed(t, s, "N").Category; got == nil || *got != model.CategoryHealth {
		t.Fatalf("category is %v", got)
	}
	if l := ledger(t, s); len(l.Merchants) != 0 || onlyNamed(t, s, "B").Category != nil {
		t.Errorf("a nameless pick touched merchants %v or another purchase", l.Merchants)
	}
}

func onlyNamed(t *testing.T, s *Store, reference string) model.Entry {
	t.Helper()
	for _, e := range ledger(t, s).Entries {
		if e.Reference == reference {
			return e
		}
	}
	t.Fatalf("no purchase %q", reference)
	return model.Entry{}
}

func TestAPendingPurchasesCategoryLastsWhileItIsReadAgainAndWhenItBooks(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	pending := entry("", "PDNG", 100)
	read(t, s, id, pending)
	e := onlyEntry(t, s)
	cat := model.CategoryGroceries
	must(t, s.SetPurchaseCategory(ctx, e.ID(), cat))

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
