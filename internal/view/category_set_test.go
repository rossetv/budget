package view

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestAPurchaseSaysWhoSetItsCategory(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	ctx := t.Context()
	h.must(h.store.SetPurchaseCategoryOnly(ctx, h.id("Harbour Cafe"), model.CategoryEatingOut, model.SourceClaude))
	h.must(h.store.SetPurchaseCategory(ctx, h.id("Kestrel Market"), 0))
	for name, want := range map[string]Source{
		"Harbour Cafe":   SourceClaude,
		"Dock Cafe":      SourcePerson,
		"Quay Cafe":      SourceRule,
		"Pier Cafe":      SourceFrozen,
		"Kestrel Market": SourcePerson,
	} {
		if got := Source(h.row(name).CategorySet); got != want {
			t.Errorf("%s: set by %q, want %q", name, got, want)
		}
	}
}

func TestAnOwnRowWithNoCategoryStillSaysWhoSetIt(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	ctx := t.Context()
	h.must(h.store.SetPurchaseCategory(ctx, h.id("Dock Cafe"), 0))
	h.must(h.store.SetPurchaseCategoryOnly(ctx, h.id("Harbour Cafe"), 0, model.SourceClaude))
	for name, want := range map[string]Source{"Dock Cafe": SourcePerson, "Harbour Cafe": SourceClaude} {
		p := h.row(name)
		if p.CategoryID != 0 || Source(p.CategorySet) != want {
			t.Errorf("%s: category %d set by %q, want none set by %q", name, p.CategoryID, p.CategorySet, want)
		}
	}
}

func TestACategoryFromTheShopOrNoneSaysSo(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000,
		shop("2027-05-03", "1111", "Harbour Cafe", 500),
		shop("2027-05-03", "1111", "Pier Cafe", 600),
	)
	h.must(h.store.SetPurchaseCategoryOnly(t.Context(), h.id("Pier Cafe"), model.CategoryEatingOut, model.SourceClaude))
	h.must(h.store.SetMerchantCategory(t.Context(), "Pier Cafe", ptr(model.CategoryShopping)))
	h.must(h.store.ClearPurchaseCategory(t.Context(), h.id("Pier Cafe"))) // setting the default pinned it
	if p := h.row("Harbour Cafe"); p.CategorySet != "none" {
		t.Errorf("no category: %q", p.CategorySet)
	}
	if p := h.row("Pier Cafe"); p.CategorySet != "shop" || p.CategoryID != model.CategoryShopping {
		t.Errorf("the shop's default: category %d set by %q, want shop", p.CategoryID, p.CategorySet)
	}
}

func TestMoneyInFromAPayerTakingItsDefaultSaysShop(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, paidIn("2027-05-03", "Example Employer", 90000))
	gifts := h.incomeCategory("Gifts")
	h.must(h.store.SetPayerCategory(t.Context(), "Example Employer", &gifts))
	h.must(h.store.ClearPurchaseCategory(t.Context(), h.row("Example Employer").ID)) // setting the default pinned it
	if p := h.row("Example Employer"); p.CategoryID != gifts || p.CategorySet != "shop" {
		t.Errorf("payer default: category %d set by %q, want %d by shop", p.CategoryID, p.CategorySet, gifts)
	}
}

func TestATopUpWithNoOwnRowSaysNoneEvenWhileTheAllowanceShows(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, paidIn("2027-05-03", "Example Employer", 90000))
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	b := s.money.spending()[0]
	b.TopUp = true
	p := s.purchase(b)
	if p.Category != "Budget allowance" || p.CategorySet != "none" {
		t.Errorf("top-up shows %q set by %q, want the allowance set by none", p.Category, p.CategorySet)
	}
}

func TestAnOwnRowFromTheOtherFlowStillNamesItsSetter(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, paidIn("2027-05-03", "Example Employer", 90000))
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	b := s.money.spending()[0]
	b.CategorySource = model.SourceHand
	b.Category = ptr(model.CategoryGroceries)
	if p := s.purchase(b); p.CategoryID != 0 || p.CategorySet != "person" {
		t.Errorf("a spending category on income: category %d set by %q, want none set by person", p.CategoryID, p.CategorySet)
	}
}

func TestAReceiptSaysWhetherItIsAPhotoOrAPDF(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000,
		shop("2027-05-03", "1111", "Harbour Cafe", 500),
		shop("2027-05-03", "1111", "Pier Cafe", 600),
		shop("2027-05-03", "1111", "Dock Cafe", 700),
	)
	ctx := t.Context()
	get := func(name string) model.Purchase { return h.row(name) }
	if _, _, err := h.store.AddReceipt(ctx, h.id("Harbour Cafe"), model.NewReceipt{Image: []byte("\xff\xd8\xff photo")}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.store.AddReceipt(ctx, h.id("Pier Cafe"), model.NewReceipt{Image: []byte("%PDF-1.4 body")}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"Harbour Cafe": "photo", "Pier Cafe": "pdf", "Dock Cafe": ""} {
		var kind string
		for _, r := range get(name).Receipts {
			kind += r.Kind
		}
		if kind != want {
			t.Errorf("%s has receipts of kind %q, want %q", name, kind, want)
		}
	}
}
