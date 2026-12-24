package store

import (
	"bytes"
	"testing"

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
	first := get[string](t)(s.SetReceipt(ctx, e.ID(), []byte("one")))
	if got := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx))[k]; got.Note != "Anniversary dinner" || got.Receipt != first {
		t.Fatalf("attachments are %+v", got)
	}
	image, version, err := s.Receipt(ctx, e.ID())
	must(t, err)
	if !bytes.Equal(image, []byte("one")) || version != first {
		t.Fatalf("receipt is %q %q", image, version)
	}
	if second := get[string](t)(s.SetReceipt(ctx, e.ID(), []byte("two"))); second == first {
		t.Fatal("the version did not change with the bytes")
	}

	must(t, s.SetNote(ctx, e.ID(), ""))
	must(t, s.RemoveReceipt(ctx, e.ID()))
	if got := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx)); len(got) != 0 {
		t.Fatalf("attachments left: %+v", got)
	}
	_, _, err = s.Receipt(ctx, e.ID())
	wantErr(t, err, model.ErrNotFound)
}

func TestAReceiptReplacesNoneButTheOneItWasToldOf(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", model.StatusBooked, 100))
	ctx, e := t.Context(), onlyEntry(t, s).ID()
	put := func(was, data string) bool {
		t.Helper()
		return get[bool](t)(s.ReplaceReceipt(ctx, e, was, []byte(data)))
	}
	holds := func(data string) string {
		t.Helper()
		image, version, err := s.Receipt(ctx, e)
		must(t, err)
		if string(image) != data {
			t.Fatalf("the receipt is %q, want %q", image, data)
		}
		return version
	}

	if put("", "one") {
		t.Error("the first receipt says it replaced one")
	}
	one := holds("one")
	for _, was := range []string{"", "another"} {
		replaced, err := s.ReplaceReceipt(ctx, e, was, []byte("two"))
		wantErr(t, err, model.ErrChanged)
		if replaced {
			t.Error("it says it replaced the receipt that it left")
		}
	}
	holds("one")
	if !put(one, "two") {
		t.Error("it does not say it replaced one")
	}
	two := holds("two")
	must(t, s.RemoveReceipt(ctx, e))
	if put(two, "three") {
		t.Error("with the receipt gone it says it replaced one")
	}
	_, err := s.ReplaceReceipt(ctx, "nope", "", []byte("x"))
	wantErr(t, err, model.ErrNotFound)
}

func TestANoteOrReceiptForAnUnknownPurchaseIsNotFound(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	ctx := t.Context()
	wantErr(t, s.SetNote(ctx, "nope", "x"), model.ErrNotFound)
	_, err := s.SetReceipt(ctx, "nope", []byte("x"))
	wantErr(t, err, model.ErrNotFound)
	wantErr(t, s.RemoveReceipt(ctx, "nope"), model.ErrNotFound)
	_, _, err = s.Receipt(ctx, "nope")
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
			get[string](t)(s.SetReceipt(ctx, e.ID(), []byte("photo")))
		} else {
			must(t, s.SetNote(ctx, e.ID(), "lost"))
		}
	}

	booked := pending
	booked.Reference, booked.Status, booked.BookingDate = "final", model.StatusBooked, "2026-03-02"
	read(t, s, id, booked)

	e := onlyEntry(t, s)
	got := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx))
	if len(got) != 1 || got[[2]string{e.Account, "final"}].Note != "kept" || got[[2]string{e.Account, "final"}].Receipt == "" {
		t.Fatalf("attachments are %+v", got)
	}
	image, _, err := s.Receipt(ctx, e.ID())
	must(t, err)
	if string(image) != "photo" {
		t.Fatalf("receipt is %q", image)
	}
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
	get[string](t)(s.SetReceipt(ctx, e.ID(), []byte("photo")))

	read(t, s, id, first, entry("dup", model.StatusBooked, 200))

	att := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx))
	for _, after := range ledger(t, s).Entries {
		if after.Account != main || after.Amount != 100 {
			continue
		}
		if after.Key == e.Key {
			t.Fatal("the entry was not re-keyed")
		}
		if got := att[[2]string{after.Account, after.Key}]; got.Note != "hello" || got.Receipt == "" {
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
	get[string](t)(s.SetReceipt(ctx, e.ID(), []byte("photo")))

	must(t, s.Disconnect(ctx, id, nothingKept))
	if got := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx)); len(got) != 0 {
		t.Fatalf("attachments left: %+v", got)
	}
}

func TestAttachmentsTellAPhotoFromAPDF(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("one", model.StatusBooked, 100), entry("two", model.StatusBooked, 200), entry("three", model.StatusBooked, 300))
	ctx := t.Context()
	want := map[model.Cents]string{100: "photo", 200: "pdf", 300: ""}
	bodies := map[model.Cents]string{100: "\xff\xd8\xff\xe0 jpeg", 200: "%PDF-1.4\n%%EOF", 300: ""}
	got := map[model.Cents]string{}
	for _, e := range ledger(t, s).Entries {
		if e.Account != main {
			continue
		}
		if bodies[e.Amount] != "" {
			get[string](t)(s.SetReceipt(ctx, e.ID(), []byte(bodies[e.Amount])))
		}
	}
	atts := get[map[[2]string]model.Attachment](t)(s.Attachments(ctx))
	for _, e := range ledger(t, s).Entries {
		if e.Account == main {
			got[e.Amount] = atts[[2]string{e.Account, e.Key}].ReceiptKind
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
	ctx := t.Context()
	pending := entry("", "PDNG", 100)
	read(t, s, id, pending)
	pdf := []byte("%PDF-1.4\n%%EOF")
	get[string](t)(s.SetReceipt(ctx, onlyEntry(t, s).ID(), pdf))

	booked := pending
	booked.Reference, booked.Status, booked.BookingDate = "final", model.StatusBooked, "2026-03-02"
	read(t, s, id, booked)

	e := onlyEntry(t, s)
	stored, _, err := s.Receipt(ctx, e.ID())
	must(t, err)
	if !bytes.Equal(stored, pdf) {
		t.Fatalf("receipt is %q", stored)
	}
	if got := attachmentOf(t, s, e).ReceiptKind; got != "pdf" {
		t.Errorf("kind is %q after booking", got)
	}
}

func TestAParkedPhotoAndPDFReceiptKeepTheirKindWhenTheirPurchaseIsBooked(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"), meal("", "PDNG2", 3000, "2026-03-01", "Lunch"))
	get[string](t)(s.SetReceipt(ctx, byAmount(t, s, 2000).ID(), []byte{0xff, 0xd8, 0xff, 0xe0, 'x'}))
	get[string](t)(s.SetReceipt(ctx, byAmount(t, s, 3000).ID(), []byte("%PDF-1.4\n%%EOF")))
	read(t, s, id) // both holds are dropped and parked
	read(t, s, id, meal("a", "BOOK", 2000, "2026-03-03", "Dinner"), meal("b", "BOOK2", 3000, "2026-03-04", "Lunch"))
	if got := attachmentOf(t, s, byAmount(t, s, 2000)).ReceiptKind; got != "photo" {
		t.Errorf("the photo's kind is %q", got)
	}
	if got := attachmentOf(t, s, byAmount(t, s, 3000)).ReceiptKind; got != "pdf" {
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
	version := get[string](t)(s.SetReceipt(ctx, private.ID(), []byte("one")))
	_, got, err := s.Receipt(ctx, private.ID())
	must(t, err)
	equal(t, got, version)
	must(t, s.RemoveReceipt(ctx, private.ID()))
}
