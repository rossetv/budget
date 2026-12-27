package store

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func TestAPurchaseKeepsANoteAndAReceipt(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", model.StatusBooked, 100))
	ctx := t.Context()
	e := onlyEntry(t, s)
	k := [2]string{e.Account, e.Key}

	must(t, s.SetNote(ctx, e.ID(), "Anniversary dinner"))
	r := attached(t, s, e, "one")
	if got := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx))[k]; got.Note != "Anniversary dinner" || len(got.Receipts) != 1 || got.Receipts[0].ID != r.ID {
		t.Fatalf("attachments are %+v", got)
	}
	equal(t, newestImage(t, s, e), "one")

	must(t, s.SetNote(ctx, e.ID(), ""))
	must(t, s.DeleteReceipt(ctx, e.ID(), r.ID))
	if got := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx)); len(got) != 0 {
		t.Fatalf("attachments left: %+v", got)
	}
	_, _, err := s.GetReceipt(ctx, e.ID(), r.ID)
	wantErr(t, err, model.ErrNotFound)
}

func TestANoteOrReceiptForAnUnknownPurchaseIsNotFound(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	ctx := t.Context()
	wantErr(t, s.SetNote(ctx, "nope", "x"), model.ErrNotFound)
	_, _, err := s.AddReceipt(ctx, "nope", model.NewReceipt{Image: []byte("x")})
	wantErr(t, err, model.ErrNotFound)
	_, err = s.ListReceipts(ctx, "nope")
	wantErr(t, err, model.ErrNotFound)
	wantErr(t, s.DeleteReceipt(ctx, "nope", 1), model.ErrNotFound)
	_, _, err = s.GetReceipt(ctx, "nope", 1)
	wantErr(t, err, model.ErrNotFound)
}

func TestANoteAndReceiptOfAPendingPurchaseGoToItsBookedMatch(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	pending := entry("", "PDNG", 100)
	stray := entry("", "PDNG", 777)
	read(t, s, id, pending, stray)
	for _, e := range ledger(t, s).Entries {
		if e.Account != main {
			continue
		}
		if e.Amount == 100 {
			must(t, s.SetNote(ctx, e.ID(), "kept"))
			attached(t, s, e, "photo")
		} else {
			must(t, s.SetNote(ctx, e.ID(), "lost"))
		}
	}

	booked := pending
	booked.Reference, booked.Status, booked.BookingDate = "final", model.StatusBooked, "2026-03-02"
	read(t, s, id, booked)

	e := onlyEntry(t, s)
	got := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx))
	if len(got) != 1 || got[[2]string{e.Account, "final"}].Note != "kept" || len(got[[2]string{e.Account, "final"}].Receipts) != 1 {
		t.Fatalf("attachments are %+v", got)
	}
	equal(t, newestImage(t, s, e), "photo")
}

func TestARenamedKeyKeepsItsNoteAndReceipt(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	// A reference that a second, different entry also carries stops being a key, so the first is re-keyed.
	first := entry("dup", model.StatusBooked, 100)
	read(t, s, id, first)
	e := onlyEntry(t, s)
	must(t, s.SetNote(ctx, e.ID(), "hello"))
	attached(t, s, e, "photo")

	read(t, s, id, first, entry("dup", model.StatusBooked, 200))

	att := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx))
	for _, after := range ledger(t, s).Entries {
		if after.Account != main || after.Amount != 100 {
			continue
		}
		if after.Key == e.Key {
			t.Fatal("the entry was not re-keyed")
		}
		if got := att[[2]string{after.Account, after.Key}]; got.Note != "hello" || len(got.Receipts) != 1 {
			t.Fatalf("attachments are %+v", att)
		}
	}
}

func TestRemovingAnAccountRemovesItsNotesAndReceipts(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	read(t, s, id, entry("shop", model.StatusBooked, 100))
	e := onlyEntry(t, s)
	must(t, s.SetNote(ctx, e.ID(), "hello"))
	attached(t, s, e, "photo")

	must(t, s.Disconnect(ctx, id, nothingKept))
	if got := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx)); len(got) != 0 {
		t.Fatalf("attachments left: %+v", got)
	}
}

func TestAttachmentsTellAPhotoFromAPDF(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("one", model.StatusBooked, 100), entry("two", model.StatusBooked, 200), entry("three", model.StatusBooked, 300))
	want := map[model.Cents]string{100: "photo", 200: "pdf", 300: ""}
	bodies := map[model.Cents]string{100: "\xff\xd8\xff\xe0 jpeg", 200: "%PDF-1.4\n%%EOF", 300: ""}
	got := map[model.Cents]string{}
	for _, e := range ledger(t, s).Entries {
		if e.Account != main {
			continue
		}
		if bodies[e.Amount] != "" {
			attached(t, s, e, bodies[e.Amount])
		}
	}
	atts := get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))
	for _, e := range ledger(t, s).Entries {
		if e.Account == main {
			got[e.Amount] = kinds(atts[[2]string{e.Account, e.Key}].Receipts)
		}
	}
	for amount, kind := range want {
		if got[amount] != kind {
			t.Errorf("the purchase of %d has kind %q, want %q", amount, got[amount], kind)
		}
	}
}

func TestAPDFReceiptOfAPendingPurchaseGoesToItsBookedMatch(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	pending := entry("", "PDNG", 100)
	read(t, s, id, pending)
	pdf := []byte("%PDF-1.4\n%%EOF")
	attached(t, s, onlyEntry(t, s), string(pdf))

	booked := pending
	booked.Reference, booked.Status, booked.BookingDate = "final", model.StatusBooked, "2026-03-02"
	read(t, s, id, booked)

	e := onlyEntry(t, s)
	equal(t, newestImage(t, s, e), string(pdf))
	if got := kinds(attachmentOf(t, s, e).Receipts); got != "pdf" {
		t.Errorf("kind is %q after booking", got)
	}
}

func TestAParkedPhotoAndPDFReceiptKeepTheirKindWhenTheirPurchaseIsBooked(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"), meal("", "PDNG2", 3000, "2026-03-01", "Lunch"))
	attached(t, s, byAmount(t, s, 2000), "\xff\xd8\xff\xe0x")
	attached(t, s, byAmount(t, s, 3000), "%PDF-1.4\n%%EOF")
	read(t, s, id) // both holds are dropped and parked
	read(t, s, id, meal("a", "BOOK", 2000, "2026-03-03", "Dinner"), meal("b", "BOOK2", 3000, "2026-03-04", "Lunch"))
	if got := kinds(attachmentOf(t, s, byAmount(t, s, 2000)).Receipts); got != "photo" {
		t.Errorf("the photo's kind is %q", got)
	}
	if got := kinds(attachmentOf(t, s, byAmount(t, s, 3000)).Receipts); got != "pdf" {
		t.Errorf("the PDF's kind is %q", got)
	}
}

func TestAPrivateRowTakesANoteAndAReceiptButIsNotExcluded(t *testing.T) {
	t.Parallel()
	s, counted, private := shopOnBoth(t)
	ctx := t.Context()

	wantErr(t, s.SetExcluded(ctx, private.ID(), true), model.ErrNotFound)
	must(t, s.SetExcluded(ctx, counted.ID(), true))
	equal(t, ledger(t, s).Exclusions, map[[2]string]bool{{main, "shared"}: true})

	must(t, s.SetNote(ctx, private.ID(), "Present"))
	r := attached(t, s, private, "one")
	equal(t, newestImage(t, s, private), "one")
	must(t, s.DeleteReceipt(ctx, private.ID(), r.ID))
}

func TestAReceiptsNameKeepsNoCharacterThatIsNotSeen(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", model.StatusBooked, 100))
	e := onlyEntry(t, s)
	for i, c := range []struct{ name, kept string }{
		{"Till\u202e\u200b slip", "Till slip"},
		{"\u200b\u2066\ufeff", "Receipt"},
		// The two joiners shape emoji and Persian words.
		{"\U0001F469\u200d\U0001F373 \u0645\u06cc\u200c\u062e\u0631\u0645", "\U0001F469\u200d\U0001F373 \u0645\u06cc\u200c\u062e\u0631\u0645"},
		{"\u200d \u200c\ufe0f", "Receipt"},
	} {
		r, _, err := s.AddReceipt(t.Context(), e.ID(), model.NewReceipt{Image: []byte{byte(i)}, Name: c.name})
		must(t, err)
		equal(t, r.Name, c.kept)
	}
}

func TestAPurchasesReceiptsAreListedWhileAWriteIsUnderWay(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", model.StatusBooked, 100))
	ctx := t.Context()
	e := onlyEntry(t, s)
	attached(t, s, e, "one")
	other, err := Open(ctx, s.dir)
	must(t, err)
	t.Cleanup(func() { _ = other.Close() })

	must(t, other.write(ctx, func(*sql.Tx) error {
		got, err := s.ListReceipts(ctx, e.ID())
		if len(got) != 1 {
			t.Errorf("listed %+v, %v", got, err)
		}
		return nil
	}))
}

func TestAReceiptIsStampedByTheStoresClock(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", model.StatusBooked, 100))
	day := time.Date(2027, 3, 4, 12, 0, 0, 0, time.UTC)
	s.SetClock(func() time.Time { return day })
	if r := attached(t, s, onlyEntry(t, s), "one"); !r.At.Equal(day) {
		t.Errorf("stamped %v", r.At)
	}
}

func TestANoteKeptWithCharactersThatAreNowDroppedCanBeChanged(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("final", "BOOK", 2300, "2026-03-02", "Dinner"))
	purchase := byAmount(t, s, 2300).ID()
	const kept = "with\u202e Sam"
	must(t, s.SetNote(t.Context(), purchase, kept))
	must(t, s.SetNote(t.Context(), purchase, "with Robin", kept))
	var stale *model.StaleError
	if err := s.SetNote(t.Context(), purchase, "alone", kept); !errors.As(err, &stale) || stale.Now != "with Robin" {
		t.Errorf("over another's note the answer is %v", err)
	}
}
