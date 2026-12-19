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

func TestACategoryComesFromTheBankThenTheMerchantThenThePurchase(t *testing.T) {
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
	if p.Name != "Kestrel Market" || p.Merchant != "Kestrel Market" || p.Category != "Groceries" || p.CategoryID != model.CategoryGroceries ||
		p.OwnCategory || p.MerchantCategoryID != 0 {
		t.Fatalf("from the bank's code: %+v", p)
	}

	h.must(h.store.RenameMerchant(ctx, "Kestrel Market", "Corner shop"))
	p = purchaseOf()
	if p.Name != "Corner shop" || p.Merchant != "Kestrel Market" || p.Category != "Groceries" {
		t.Fatalf("renamed: %+v", p)
	}

	shopping := model.CategoryShopping
	h.must(h.store.SetMerchantCategory(ctx, "  KESTREL MARKET ", &shopping))
	p = purchaseOf()
	if p.Category != "Shopping" || p.CategoryID != shopping || p.MerchantCategoryID != shopping || p.OwnCategory {
		t.Fatalf("the merchant's default: %+v", p)
	}

	eating := model.CategoryEatingOut
	h.must(h.store.SetPurchaseCategory(ctx, p.ID, &eating))
	p = purchaseOf()
	if p.Category != "Eating out" || p.CategoryID != eating || p.MerchantCategoryID != shopping || !p.OwnCategory {
		t.Fatalf("its own choice: %+v", p)
	}

	none := int64(0)
	h.must(h.store.SetPurchaseCategory(ctx, p.ID, &none))
	if p = purchaseOf(); p.Category != "" || p.CategoryID != 0 || !p.OwnCategory || p.MerchantCategoryID != shopping {
		t.Fatalf("uncategorised on purpose: %+v", p)
	}

	h.must(h.store.SetPurchaseCategory(ctx, p.ID, nil))
	if p = purchaseOf(); p.Category != "Shopping" || p.CategoryID != shopping || p.OwnCategory {
		t.Fatalf("following the merchant again: %+v", p)
	}

	// A category that is removed leaves the bank's code to say what it can, and a removed built-in names none.
	h.must(h.store.RemoveCategory(ctx, shopping))
	if p = purchaseOf(); p.Category != "Groceries" || p.MerchantCategoryID != 0 {
		t.Fatalf("after the merchant's category was removed: %+v", p)
	}
	h.must(h.store.RemoveCategory(ctx, model.CategoryGroceries))
	if p = purchaseOf(); p.Category != "" || p.CategoryID != 0 {
		t.Fatalf("after the bank's category was removed: %+v", p)
	}

	// The page and the profile list the categories there are, and a renamed built-in keeps the bank's mapping.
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
	if p.Name != "Kestrel Market" || p.Merchant != "Kestrel Market" || p.Category != "Eating out" {
		t.Errorf("got %+v", p)
	}
}
