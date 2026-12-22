package store

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestAHandPickSurvivesItsBookingUnderANewKeyAndStaysHand(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	must(t, s.SetPurchaseCategory(t.Context(), byAmount(t, s, 2000).ID(), model.CategoryShopping))
	read(t, s, id)
	read(t, s, id, meal("final", "BOOK", 2300, "2026-03-02", "Dinner incl. service"))
	c, source, rule := sourceOf(t, s, byAmount(t, s, 2300))
	if c != model.CategoryShopping || source != "hand" || rule != 0 {
		t.Fatalf("booked entry has %d, %q, %d; want shopping, hand, none", c, source, rule)
	}
}

func TestARuleAndAPinKeepTheirSourceAcrossAReadAndAParkedBooking(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"), meal("", "PDNG", 700, "2026-03-01", "Lunch"))
	put(t, s, byAmount(t, s, 2000), model.CategoryShopping, "rule", 7)
	put(t, s, byAmount(t, s, 700), model.CategoryTransport, "pin", nil)

	// Read again, unchanged: both are kept in place.
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"), meal("", "PDNG", 700, "2026-03-01", "Lunch"))
	if c, source, rule := sourceOf(t, s, byAmount(t, s, 2000)); c != model.CategoryShopping || source != "rule" || rule != 7 {
		t.Fatalf("kept rule row is %d, %q, %d", c, source, rule)
	}
	if _, source, rule := sourceOf(t, s, byAmount(t, s, 700)); source != "pin" || rule != 0 {
		t.Fatalf("kept pin row is %q, %d", source, rule)
	}

	// The holds leave the list and book under new keys: the rows go through the parked table.
	read(t, s, id)
	read(t, s, id, meal("a", "BOOK", 2000, "2026-03-02", "Dinner"), meal("b", "BOOK", 700, "2026-03-02", "Lunch"))
	if c, source, rule := sourceOf(t, s, byAmount(t, s, 2000)); c != model.CategoryShopping || source != "rule" || rule != 7 {
		t.Fatalf("booked rule row is %d, %q, %d", c, source, rule)
	}
	if _, source, _ := sourceOf(t, s, byAmount(t, s, 700)); source != "pin" {
		t.Fatalf("booked pin row is %q", source)
	}
}

func TestSaveReadNamesTheNewEntriesWithNoCategoryRowAfterTheCarry(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	hold := byAmount(t, s, 2000)
	must(t, s.SetPurchaseCategory(t.Context(), hold.ID(), model.CategoryShopping))
	read(t, s, id)

	r := readOf(t, s, id, meal("final", "BOOK", 2300, "2026-03-02", "Dinner incl. service"), meal("x", "BOOK", 500, "2026-03-02", "Coffee"))
	fresh, err := s.SaveRead(t.Context(), r)
	must(t, err)
	coffee := byAmount(t, s, 500)
	equal(t, fresh, []model.EntryKey{{Account: coffee.Account, Key: coffee.Key}})

	// Read again: nothing in it is new.
	fresh, err = s.SaveRead(t.Context(), r)
	must(t, err)
	equal(t, len(fresh), 0)
}

func TestPicksWriteHandAndPinsWritePin(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "BOOK", 2000, "2026-03-01", "Dinner"), meal("", "BOOK", 700, "2026-03-02", "Lunch"))
	put(t, s, byAmount(t, s, 2000), model.CategoryTransport, "rule", 3)
	must(t, s.SetPurchaseCategory(t.Context(), byAmount(t, s, 2000).ID(), model.CategoryShopping))
	if _, source, rule := sourceOf(t, s, byAmount(t, s, 2000)); source != "hand" || rule != 0 {
		t.Fatalf("a pick wrote %q, %d", source, rule)
	}
	if _, source, _ := sourceOf(t, s, byAmount(t, s, 700)); source != "pin" {
		t.Fatalf("the merchant's other purchase got %q", source)
	}
}
