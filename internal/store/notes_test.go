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
