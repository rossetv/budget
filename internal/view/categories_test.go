package view

import (
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// shop is a card purchase at the named merchant, with the bank's category code when one is given.
func purchaseAt(day model.Date, name, code string, amount model.Cents) model.Entry {
	e := bought(day, "1111", amount)
	e.Creditor.Name, e.MerchantCode = name, code
	return e
}

func TestACategoryComesOnlyFromTheHousehold(t *testing.T) {
	t.Parallel()
	e := purchaseAt("2027-05-01", "Kestrel Market", "5411", 500)
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 10000, e)
	ctx := t.Context()

	purchaseOf := func() model.Purchase {
		t.Helper()
		list := h.purchases(h.alex)
		if len(list.Purchases) != 1 {
			t.Fatalf("%d purchases", len(list.Purchases))
		}
		return list.Purchases[0]
	}
	p := purchaseOf()
	if p.Name != "Kestrel Market" || p.Merchant != "Kestrel Market" || p.Category != "" || p.CategoryID != 0 {
		t.Fatalf("the bank's code decides nothing: %+v", p)
	}

	h.must(h.store.RenameMerchant(ctx, "Kestrel Market", "Corner shop"))
	if p = purchaseOf(); p.Name != "Corner shop" || p.Merchant != "Kestrel Market" || p.Category != "" {
		t.Fatalf("renamed: %+v", p)
	}

	eating := model.CategoryEatingOut
	h.must(h.store.SetPurchaseCategory(ctx, p.ID, eating))
	if p = purchaseOf(); p.Category != "Eating out" || p.CategoryID != eating {
		t.Fatalf("its own choice: %+v", p)
	}

	h.must(h.store.SetPurchaseCategory(ctx, p.ID, 0))
	if p = purchaseOf(); p.Category != "" || p.CategoryID != 0 {
		t.Fatalf("uncategorised on purpose: %+v", p)
	}

	// A category that is removed shows as none.
	h.must(h.store.SetPurchaseCategory(ctx, p.ID, eating))
	h.must(h.store.RemoveCategory(ctx, eating))
	if p = purchaseOf(); p.Category != "" || p.CategoryID != 0 {
		t.Fatalf("after its category was removed: %+v", p)
	}

	// The page and the profile list the categories there are,.
	h.must(h.store.AddCategory(ctx, "Pets", "paw"))
	page := h.period(h.alex, 0)
	if !slices.ContainsFunc(page.Categories, func(c model.Category) bool { return c.Name == "Pets" }) {
		t.Fatalf("the page's categories are %+v", page.Categories)
	}
	profile, err := h.Profile(ctx, h.alex)
	h.must(err)
	if len(profile.Categories) != len(page.Categories) {
		t.Errorf("the profile lists %d categories, the page %d", len(profile.Categories), len(page.Categories))
	}
}

func TestAPurchasesMerchantNameIsWhatTheBankGave(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 10000, purchaseAt("2027-05-01", "  Kestrel Market ", "5812", 500))
	p := h.purchases(h.alex).Purchases[0]
	if p.Name != "Kestrel Market" || p.Merchant != "Kestrel Market" || p.Category != "" {
		t.Errorf("got %+v", p)
	}
}
