package store

import (
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func meal(reference, status string, amount model.Cents, day model.Date, text string) model.Entry {
	e := entry(reference, status, amount)
	e.BookingDate = day
	e.Creditor = model.Party{Name: "Harbour Grill"}
	e.Text = []string{text}
	return e
}

func byAmount(t *testing.T, s *Store, amount model.Cents) model.Entry {
	t.Helper()
	for _, e := range ledger(t, s).Entries {
		if e.Account == main && e.Amount == amount {
			return e
		}
	}
	t.Fatalf("no entry of %d", amount)
	return model.Entry{}
}

// annotate gives a purchase a note, a receipt and a category of its own.
func annotate(t *testing.T, s *Store, e model.Entry, note string) {
	t.Helper()
	must(t, s.SetNote(t.Context(), e.ID(), note))
	get[string](t)(s.SetReceipt(t.Context(), e.ID(), []byte(note+" photo")))
	must(t, s.SetPurchaseCategory(t.Context(), e.ID(), model.CategoryEatingOut))
}

// attach gives a purchase a note and a receipt, but no category, which would pin the merchant's other purchases.
func attach(t *testing.T, s *Store, e model.Entry, note string) {
	t.Helper()
	must(t, s.SetNote(t.Context(), e.ID(), note))
	get[string](t)(s.SetReceipt(t.Context(), e.ID(), []byte(note+" photo")))
}

// hasAll fails unless the purchase has the note, a receipt made for it and its own category.
func hasAll(t *testing.T, s *Store, e model.Entry, note string) {
	t.Helper()
	att := get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))[[2]string{e.Account, e.Key}]
	jpeg, _, _ := s.Receipt(t.Context(), e.ID())
	if att.Note != note || string(jpeg) != note+" photo" || e.Category == nil || *e.Category != model.CategoryEatingOut {
		t.Fatalf("note %q, receipt %q, category %v; want %q, its photo and eating out", att.Note, jpeg, e.Category, note)
	}
}

func TestABookedPurchaseWithATipKeepsTheNoteReceiptAndCategory(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	annotate(t, s, byAmount(t, s, 2000), "birthday")
	read(t, s, id, meal("final", "BOOK", 2300, "2026-03-02", "Dinner incl. service"))
	hasAll(t, s, byAmount(t, s, 2300), "birthday")
}

func TestAPurchaseAlreadyStoredIsNeverTheTargetEvenWhenClosest(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("old", "BOOK", 2000, "2026-02-28", "Lunch"), meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	var pending model.Entry
	for _, e := range ledger(t, s).Entries {
		if e.Status != model.StatusBooked {
			pending = e
		} else {
			must(t, s.SetNote(t.Context(), e.ID(), "lunch with Sam"))
		}
	}
	attach(t, s, pending, "birthday")
	read(t, s, id, meal("old", "BOOK", 2000, "2026-02-28", "Lunch"), meal("final", "BOOK", 2300, "2026-03-02", "Dinner incl. service"))
	booked := byAmount(t, s, 2300)
	att := get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))[[2]string{booked.Account, booked.Key}]
	if att.Note != "birthday" || att.Receipt == "" {
		t.Fatalf("the booked purchase has %+v", att)
	}
	for _, e := range ledger(t, s).Entries {
		if e.Key == "old" {
			att := get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))[[2]string{e.Account, e.Key}]
			if att.Note != "lunch with Sam" || att.Receipt != "" {
				t.Fatalf("the stored purchase has %+v", att)
			}
		}
	}
}

func TestAHoldDroppedThenBookedLaterKeepsEverything(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	annotate(t, s, byAmount(t, s, 2000), "birthday")
	read(t, s, id)
	read(t, s, id, meal("final", "BOOK", 2300, "2026-03-03", "Dinner incl. service"))
	hasAll(t, s, byAmount(t, s, 2300), "birthday")
}

func TestWhatWasParkedMoreThanTwoWeeksAgoIsGone(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	annotate(t, s, byAmount(t, s, 2000), "birthday")
	read(t, s, id)
	late := readOf(t, s, id, meal("final", "BOOK", 2300, "2026-03-03", "Dinner incl. service"))
	late.At = noon.Add(15 * 24 * time.Hour)
	must(t, s.SaveRead(t.Context(), late))
	e := byAmount(t, s, 2300)
	att := get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))[[2]string{e.Account, e.Key}]
	if att != (model.Attachment{}) || e.Category != nil {
		t.Fatalf("an old hold gave %+v and %v", att, e.Category)
	}
}

func TestAPinnedCategorySurvivesTheMerchantsCategoryChanging(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	shopping, transport := model.CategoryShopping, model.CategoryTransport
	must(t, s.SetMerchantCategory(ctx, "Harbour Grill", &shopping))
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	must(t, s.SetPurchaseCategory(ctx, byAmount(t, s, 2000).ID(), shopping))
	must(t, s.SetMerchantCategory(ctx, "Harbour Grill", &transport))
	read(t, s, id, meal("final", "BOOK", 2300, "2026-03-02", "Dinner incl. service"))
	if got := byAmount(t, s, 2300).Category; got == nil || *got != shopping {
		t.Fatalf("category is %v, want the pinned one", got)
	}
}

func TestTwoPendingPurchasesBookAsTwoEachWithItsOwnNote(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"), meal("", "PDNG", 2100, "2026-03-01", "Drinks"))
	must(t, s.SetNote(t.Context(), byAmount(t, s, 2000).ID(), "dinner"))
	must(t, s.SetNote(t.Context(), byAmount(t, s, 2100).ID(), "drinks"))
	read(t, s, id, meal("a", "BOOK", 2150, "2026-03-02", "Drinks and tip"), meal("b", "BOOK", 2020, "2026-03-02", "Dinner and tip"))
	atts := get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))
	for amount, note := range map[model.Cents]string{2020: "dinner", 2150: "drinks"} {
		e := byAmount(t, s, amount)
		if got := atts[[2]string{e.Account, e.Key}].Note; got != note {
			t.Fatalf("%d has note %q, want %q", amount, got, note)
		}
	}
}
