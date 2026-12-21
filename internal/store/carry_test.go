package store

import (
	"context"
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

func noteOf(t *testing.T, s *Store, amount model.Cents, day model.Date) string {
	t.Helper()
	for _, e := range ledger(t, s).Entries {
		if e.Account == main && e.Amount == amount && e.BookingDate == day {
			return get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))[[2]string{e.Account, e.Key}].Note
		}
	}
	t.Fatalf("no entry of %d on %s", amount, day)
	return ""
}

func TestAnUnchangedPendingPurchaseKeepsItsNoteWhenAnAlikeOneMovesADay(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-10", "Dinner"), meal("", "PDNG", 2000, "2026-03-11", "Dinner"))
	for day, note := range map[model.Date]string{"2026-03-10": "first", "2026-03-11": "second"} {
		must(t, s.SetNote(t.Context(), entryOn(t, s, 2000, day).ID(), note))
	}
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-12", "Dinner"), meal("", "PDNG", 2000, "2026-03-11", "Dinner"))
	if a, b := noteOf(t, s, 2000, "2026-03-11"), noteOf(t, s, 2000, "2026-03-12"); a != "second" || b != "first" {
		t.Fatalf("notes are %q and %q, want second and first", a, b)
	}
}

func entryOn(t *testing.T, s *Store, amount model.Cents, day model.Date) model.Entry {
	t.Helper()
	for _, e := range ledger(t, s).Entries {
		if e.Account == main && e.Amount == amount && e.BookingDate == day {
			return e
		}
	}
	t.Fatalf("no entry of %d on %s", amount, day)
	return model.Entry{}
}

func TestACancelledPurchaseDoesNotTakeAMovedOnesNoteWithIt(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-11", "Dinner"), meal("", "PDNG", 2000, "2026-03-10", "Lunch"))
	must(t, s.SetNote(t.Context(), entryOn(t, s, 2000, "2026-03-11").ID(), "kept"))
	must(t, s.SetNote(t.Context(), entryOn(t, s, 2000, "2026-03-10").ID(), "cancelled"))
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-10", "Dinner"))
	if got := noteOf(t, s, 2000, "2026-03-10"); got != "kept" {
		t.Fatalf("note is %q, want kept", got)
	}
}

func TestANoteSurvivesTheBankRewritingTheTextOnBooking(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	pending := meal("", "PDNG", 1850, "2026-03-01", "PENDING CARD")
	pending.Creditor = model.Party{}
	read(t, s, id, pending)
	annotate(t, s, byAmount(t, s, 1850), "birthday")
	read(t, s, id)
	read(t, s, id, meal("final", "BOOK", 1850, "2026-03-03", "Corner Bakery 123"))
	hasAll(t, s, byAmount(t, s, 1850), "birthday")
}

func TestAmbiguousSameAmountPurchasesAfterARewriteTakeNothing(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	pending := meal("", "PDNG", 1850, "2026-03-01", "PENDING CARD")
	pending.Creditor = model.Party{}
	read(t, s, id, pending)
	annotate(t, s, byAmount(t, s, 1850), "birthday")
	read(t, s, id)
	a, b := meal("a", "BOOK", 1850, "2026-03-03", "Corner Bakery 123"), meal("b", "BOOK", 1850, "2026-03-04", "Harbour Cafe 9")
	read(t, s, id, a, b)
	atts := get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))
	for _, e := range ledger(t, s).Entries {
		if e.Account == main && (atts[[2]string{e.Account, e.Key}] != model.Attachment{} || e.Category != nil) {
			t.Fatalf("%s took %+v and %v from an ambiguous match", e.Key, atts[[2]string{e.Account, e.Key}], e.Category)
		}
	}
}

func attachmentOf(t *testing.T, s *Store, e model.Entry) model.Attachment {
	t.Helper()
	return get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))[[2]string{e.Account, e.Key}]
}

func TestAPendingPurchaseStillOnThePageNeverTakesADroppedHoldsThings(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 300, "2026-03-01", "Coffee"), meal("", "PDNG", 320, "2026-03-01", "Coffee"))
	attach(t, s, byAmount(t, s, 300), "client")
	read(t, s, id, meal("", "PDNG", 320, "2026-03-01", "Coffee"))
	if att := attachmentOf(t, s, byAmount(t, s, 320)); att != (model.Attachment{}) {
		t.Fatalf("the other hold took %+v", att)
	}
}

func TestABookedPurchaseNeverTakesADroppedHoldsThingsEvenWhenIdentical(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	monday := meal("mon", "BOOK", 300, "2026-03-02", "Coffee")
	read(t, s, id, monday, meal("", "PDNG", 300, "2026-03-03", "Coffee"))
	attach(t, s, entryOn(t, s, 300, "2026-03-03"), "client")
	read(t, s, id, monday)
	if att := attachmentOf(t, s, byAmount(t, s, 300)); att != (model.Attachment{}) {
		t.Fatalf("the booked purchase took %+v", att)
	}
}

func TestLooseMatchesPairTheClosestAmountsFirst(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"), meal("", "PDNG", 2100, "2026-03-01", "Dinner"))
	must(t, s.SetNote(t.Context(), byAmount(t, s, 2000).ID(), "twenty"))
	must(t, s.SetNote(t.Context(), byAmount(t, s, 2100).ID(), "twenty-one"))
	read(t, s, id, meal("a", "BOOK", 2090, "2026-03-02", "Dinner and tip"), meal("b", "BOOK", 2400, "2026-03-02", "Dinner and tip"))
	if a, b := attachmentOf(t, s, byAmount(t, s, 2090)).Note, attachmentOf(t, s, byAmount(t, s, 2400)).Note; a != "twenty-one" || b != "twenty" {
		t.Fatalf("notes are %q and %q, want twenty-one and twenty", a, b)
	}
}

func entryKeyed(t *testing.T, s *Store, key string) model.Entry {
	t.Helper()
	for _, e := range ledger(t, s).Entries {
		if e.Account == main && e.Key == key {
			return e
		}
	}
	t.Fatalf("no entry keyed %s", key)
	return model.Entry{}
}

func TestAStoredBookedTwinNeverTakesTheNoteOfThePendingPurchaseReadAgain(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	old, hold := meal("old", "BOOK", 300, "2026-03-01", "Coffee"), meal("", "PDNG", 300, "2026-03-02", "Coffee")
	read(t, s, id, old, hold)
	must(t, s.SetNote(t.Context(), entryOn(t, s, 300, "2026-03-02").ID(), "today"))
	read(t, s, id, old, hold)
	if got := attachmentOf(t, s, entryKeyed(t, s, "old")).Note; got != "" {
		t.Fatalf("the booked twin took %q", got)
	}
	if got := noteOf(t, s, 300, "2026-03-02"); got != "today" {
		t.Fatalf("the pending purchase has %q, want today", got)
	}
}

func TestMerchantMatchesAreMadeBeforeTheSameAmountFallback(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	blind := meal("", "PDNG", 1850, "2026-03-01", "PENDING CARD")
	blind.Creditor = model.Party{}
	dinner := meal("", "PDNG", 1850, "2026-03-01", "Dinner")
	dinner.Creditor = model.Party{Name: "AAA Grill"}
	read(t, s, id, blind, dinner)
	for _, e := range ledger(t, s).Entries {
		if e.Account == main && e.Status != model.StatusBooked {
			note := "a"
			if e.Creditor.Name == "" {
				note = "b"
			}
			must(t, s.SetNote(t.Context(), e.ID(), note))
		}
	}
	read(t, s, id)
	bakery := meal("t2", "BOOK", 1850, "2026-03-03", "Corner Bakery")
	bakery.Creditor = model.Party{Name: "Corner Bakery"}
	t1 := meal("t1", "BOOK", 1850, "2026-03-03", "Dinner incl. service")
	t1.Creditor = model.Party{Name: "AAA Grill"}
	read(t, s, id, t1, bakery)
	if a, b := attachmentOf(t, s, entryKeyed(t, s, "t1")).Note, attachmentOf(t, s, entryKeyed(t, s, "t2")).Note; a != "a" || b != "b" {
		t.Fatalf("notes are %q and %q, want a and b", a, b)
	}
}

func TestTwoHoldsThatFitOnePurchaseByAmountAloneLeaveItUntouched(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	x, y := meal("", "PDNG", 1850, "2026-03-01", "PENDING CARD"), meal("", "PDNG", 1850, "2026-03-01", "OTHER HOLD")
	x.Creditor, y.Creditor = model.Party{}, model.Party{}
	read(t, s, id, x, y)
	for i, e := range ledger(t, s).Entries {
		if e.Account == main {
			must(t, s.SetNote(t.Context(), e.ID(), string(rune('x'+i%2))))
		}
	}
	bakery := meal("t", "BOOK", 1850, "2026-03-03", "Corner Bakery")
	bakery.Creditor = model.Party{Name: "Corner Bakery"}
	read(t, s, id, bakery)
	if got := attachmentOf(t, s, entryKeyed(t, s, "t")).Note; got != "" {
		t.Fatalf("the purchase took %q from two holds", got)
	}
}

func TestAParkedNoteReachesAPurchaseWhoseKeyADroppedHoldLeftBehind(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2050, "2026-03-01", "Dinner"))
	attach(t, s, byAmount(t, s, 2050), "q")
	read(t, s, id)
	other := meal("", "PDNG", 2000, "2026-03-01", "Dinner")
	other.Creditor = model.Party{Name: "Other Cafe"}
	read(t, s, id, other)
	attach(t, s, byAmount(t, s, 2000), "c")
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	att := get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))
	e := byAmount(t, s, 2000)
	if got := att[[2]string{e.Account, e.Key}].Note; got != "q" {
		t.Fatalf("note is %q, want q", got)
	}
}

func TestAHoldListedBesideItsBookedTwinLeavesItEverythingBeforeItGoes(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	hold, twin := meal("", "PDNG", 2000, "2026-03-01", "Dinner"), meal("final", "BOOK", 2000, "2026-03-01", "Dinner")
	read(t, s, id, hold)
	annotate(t, s, byAmount(t, s, 2000), "birthday")
	read(t, s, id, hold, twin)
	read(t, s, id, twin)
	hasAll(t, s, entryKeyed(t, s, "final"), "birthday")
}

func TestAHoldBookedUnderAnotherNameKeepsTheCategoryItsMerchantGaveIt(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	groceries := model.CategoryGroceries
	must(t, s.SetMerchantCategory(t.Context(), "Harbour Grill", &groceries))
	read(t, s, id, meal("r1", "PDNG", 2000, "2026-03-01", "Dinner"))
	booked := meal("r1", "BOOK", 2300, "2026-03-02", "HRBR GRL 0042")
	booked.Creditor = model.Party{Name: "HRBR GRL"}
	read(t, s, id, booked)
	if got := entryKeyed(t, s, "r1").Category; got == nil || *got != groceries {
		t.Fatalf("category is %v, want groceries", got)
	}
}

func TestAHoldBookedUnderItsReferenceKeepsEverythingAtAnyAmount(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("r1", "PDNG", 1000, "2026-03-01", "Deposit"))
	annotate(t, s, byAmount(t, s, 1000), "birthday")
	read(t, s, id)
	read(t, s, id, meal("r1", "BOOK", 6000, "2026-03-03", "Dinner for six"))
	hasAll(t, s, entryKeyed(t, s, "r1"), "birthday")
}

func TestANamelessHoldWithAReferenceKeepsEverythingAcrossAGap(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	hold := meal("r1", "PDNG", 1850, "2026-03-01", "")
	hold.Creditor = model.Party{}
	read(t, s, id, hold)
	annotate(t, s, byAmount(t, s, 1850), "birthday")
	read(t, s, id)
	read(t, s, id, meal("r1", "BOOK", 2100, "2026-03-03", "Corner Bakery 123"))
	hasAll(t, s, entryKeyed(t, s, "r1"), "birthday")
}

func TestAReferenceTheBankGivesAgainWeeksLaterTakesNothing(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("r1", "PDNG", 2000, "2026-03-01", "Dinner"))
	annotate(t, s, byAmount(t, s, 2000), "cancelled")
	read(t, s, id)
	fuel := meal("r1", "BOOK", 9999, "2026-03-12", "Fuel Stop 7")
	fuel.Creditor = model.Party{Name: "Fuel Stop"}
	read(t, s, id, fuel)
	e := entryKeyed(t, s, "r1")
	if att := attachmentOf(t, s, e); att != (model.Attachment{}) || e.Category != nil {
		t.Fatalf("the later purchase took %+v and %v", att, e.Category)
	}
}

func TestAHoldWithoutAReferenceBookedUnderAnotherNameKeepsItsMerchantsCategory(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	groceries := model.CategoryGroceries
	must(t, s.SetMerchantCategory(t.Context(), "Harbour Grill", &groceries))
	read(t, s, id, meal("", "PDNG", 1850, "2026-03-01", "Dinner"))
	booked := meal("final", "BOOK", 1850, "2026-03-02", "HRBR GRL 0042")
	booked.Creditor = model.Party{Name: "HRBR GRL"}
	read(t, s, id, booked)
	if got := entryKeyed(t, s, "final").Category; got == nil || *got != groceries {
		t.Fatalf("category is %v, want groceries", got)
	}
}

func bakery(reference string, amount model.Cents, day model.Date) model.Entry {
	e := meal(reference, "BOOK", amount, day, "Corner Bakery 123")
	e.Creditor = model.Party{Name: "Corner Bakery"}
	return e
}

func TestAHoldThatBookedWithATipLeavesItsCategoryOffAnotherShopsPurchase(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	eatingOut, groceries := model.CategoryEatingOut, model.CategoryGroceries
	must(t, s.SetMerchantCategory(t.Context(), "Harbour Grill", &eatingOut))
	must(t, s.SetMerchantCategory(t.Context(), "Corner Bakery", &groceries))
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	tipped := meal("final", "BOOK", 2300, "2026-03-02", "Dinner incl. service")
	read(t, s, id, tipped)
	read(t, s, id, tipped, bakery("bread", 2000, "2026-03-03"))
	if got := entryKeyed(t, s, "bread").Category; got != nil {
		t.Fatalf("the bakery's purchase has category %v of its own, want it to follow groceries", *got)
	}
}

func TestACancelledHoldLeavesItsMerchantsCategoryOffAnotherShopsPurchase(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	eatingOut := model.CategoryEatingOut
	must(t, s.SetMerchantCategory(t.Context(), "Harbour Grill", &eatingOut))
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	read(t, s, id)
	read(t, s, id, bakery("bread", 2000, "2026-03-03"))
	if got := entryKeyed(t, s, "bread").Category; got != nil {
		t.Fatalf("the bakery's purchase has category %v of its own, want none", *got)
	}
}

func TestAHoldDroppedAsAnotherShopsPurchaseOfItsAmountArrivesLeavesThatShopsCategory(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	eatingOut, groceries := model.CategoryEatingOut, model.CategoryGroceries
	must(t, s.SetMerchantCategory(t.Context(), "Harbour Grill", &eatingOut))
	must(t, s.SetMerchantCategory(t.Context(), "Corner Bakery", &groceries))
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	read(t, s, id, bakery("bread", 2000, "2026-03-02"))
	if got := entryKeyed(t, s, "bread").Category; got != nil {
		t.Fatalf("the bakery's purchase has category %v of its own, want it to follow groceries", *got)
	}
}

func TestAReceiptAndTheAttachmentsAreReadWhileAnotherProcessWrites(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", model.StatusBooked, 100))
	e := onlyEntry(t, s)
	get[string](t)(s.SetReceipt(t.Context(), e.ID(), []byte("photo")))
	writer, err := open(t, s.dir).db.BeginTx(t.Context(), nil)
	must(t, err)
	defer func() { _ = writer.Rollback() }()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, _, err := s.Receipt(ctx, e.ID()); err != nil {
		t.Fatalf("reading the receipt: %v", err)
	}
	if _, err := s.Attachments(ctx); err != nil {
		t.Fatalf("reading the attachments: %v", err)
	}
}

func TestACancelledHoldsThingsStayOffAnotherHoldThatBooksUnderItsOwnReference(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	other := meal("b1", "PDNG", 2100, "2026-03-01", "Dinner")
	read(t, s, id, meal("a1", "PDNG", 2000, "2026-03-01", "Dinner"), other)
	attach(t, s, byAmount(t, s, 2000), "cancelled")
	read(t, s, id, other)
	read(t, s, id, meal("b1", "BOOK", 2100, "2026-03-02", "Dinner"))
	e := entryKeyed(t, s, "b1")
	if att := attachmentOf(t, s, e); att != (model.Attachment{}) || e.Category != nil {
		t.Fatalf("the other purchase took %+v and %v", att, e.Category)
	}
}

func TestAPurchaseOwnNameBelongsToThatPurchaseAndFollowsAHoldToItsBooking(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"), meal("other", "BOOK", 700, "2026-03-01", "Lunch"))
	hold, other := byAmount(t, s, 2000), byAmount(t, s, 700)
	must(t, s.SetName(ctx, hold.ID(), "Birthday dinner"))
	wantErr(t, s.SetName(ctx, "nope", "x"), model.ErrNotFound)
	read(t, s, id, meal("other", "BOOK", 700, "2026-03-01", "Lunch"))
	read(t, s, id, meal("other", "BOOK", 700, "2026-03-01", "Lunch"), meal("final", "BOOK", 2300, "2026-03-03", "Dinner incl. service"))
	names := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx))
	if got := names[[2]string{hold.Account, byAmount(t, s, 2300).Key}].Name; got != "Birthday dinner" {
		t.Errorf("the booked purchase is named %q", got)
	}
	if got := names[[2]string{other.Account, other.Key}].Name; got != "" {
		t.Errorf("another purchase is named %q", got)
	}
}
