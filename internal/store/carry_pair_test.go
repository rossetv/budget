package store

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

var (
	pairHold   = meal("", "PDNG", 2000, "2026-03-01", "Dinner")
	pairBooked = meal("final", "BOOK", 2000, "2026-03-02", "Dinner")
)

// paired is a bank that has listed a hold, then the hold beside the entry it booked as.
func paired(t *testing.T, others ...model.Entry) (*Store, int64) {
	t.Helper()
	s, id := connected(t)
	read(t, s, id, append(others, pairHold)...)
	read(t, s, id, append(others, pairHold, pairBooked)...)
	return s, id
}

func holdOf(t *testing.T, s *Store) model.Entry {
	t.Helper()
	return entryKeyed(t, s, byStatus(t, s, "PDNG"))
}

func TestWhatAPairedHoldWasGivenGoesToItsBookedEntryWhenItLeaves(t *testing.T) {
	t.Parallel()
	s, id := paired(t)
	want := []int64{attached(t, s, holdOf(t, s), "one").ID, attached(t, s, holdOf(t, s), "two").ID}
	must(t, s.SetNote(t.Context(), holdOf(t, s).ID(), "birthday"))
	must(t, s.SetPurchaseCategory(t.Context(), holdOf(t, s).ID(), model.CategoryShopping))

	read(t, s, id, pairBooked)
	booked := entryKeyed(t, s, "final")
	equal(t, receiptIDs(receiptsOn(t, s, booked)), want)
	equal(t, attachmentOf(t, s, booked).Note, "birthday")
	if booked.Category == nil || *booked.Category != model.CategoryShopping {
		t.Fatalf("category is %v, want shopping", booked.Category)
	}
	equal(t, count(t, s, `SELECT count(*) FROM parked`), 0)
	equal(t, count(t, s, `SELECT count(*) FROM booked_pairs`), 0)
}

func TestAPairedHoldsReceiptsJoinThoseOfItsBookedEntryTheSameFileOnce(t *testing.T) {
	t.Parallel()
	s, id := paired(t)
	booked := entryKeyed(t, s, "final")
	want := []int64{attached(t, s, booked, "both").ID, attached(t, s, booked, "booked").ID}
	attached(t, s, holdOf(t, s), "both")
	want = append(want, attached(t, s, holdOf(t, s), "hold").ID)

	read(t, s, id, pairBooked)
	equal(t, receiptIDs(receiptsOn(t, s, booked)), want)
	equal(t, count(t, s, `SELECT count(*) FROM receipts`), 3)
}

func TestAPairedHoldOverwritesNeitherNoteNorCategoryOfItsBookedEntry(t *testing.T) {
	t.Parallel()
	s, id := paired(t)
	booked := entryKeyed(t, s, "final")
	must(t, s.SetNote(t.Context(), booked.ID(), "booked"))
	must(t, s.SetPurchaseCategory(t.Context(), booked.ID(), model.CategoryTransport))
	must(t, s.SetNote(t.Context(), holdOf(t, s).ID(), "hold"))
	must(t, s.SetPurchaseCategory(t.Context(), holdOf(t, s).ID(), model.CategoryShopping))

	read(t, s, id, pairBooked)
	booked = entryKeyed(t, s, "final")
	equal(t, attachmentOf(t, s, booked).Note, "booked")
	if booked.Category == nil || *booked.Category != model.CategoryTransport {
		t.Fatalf("category is %v, want transport", booked.Category)
	}
}

func TestAPairNeverReachesLastWeeksIdenticalPurchase(t *testing.T) {
	t.Parallel()
	old := meal("before", "BOOK", 2000, "2026-02-23", "Dinner")
	s, id := paired(t, old)
	want := []int64{attached(t, s, holdOf(t, s), "tonight").ID}

	read(t, s, id, old, pairBooked)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "before"))), 0)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
}

func TestAPairedHoldsReceiptsStayOffALaterIdenticalBookedEntry(t *testing.T) {
	t.Parallel()
	s, id := paired(t)
	want := []int64{attached(t, s, holdOf(t, s), "one").ID}
	again := meal("again", "BOOK", 2000, "2026-03-02", "Dinner")

	read(t, s, id, pairHold, pairBooked, again)
	read(t, s, id, pairBooked, again)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "again"))), 0)
}

func TestAPairedHoldsReceiptsAreParkedWhereItsBookedEntryIsGone(t *testing.T) {
	t.Parallel()
	s, id := paired(t)
	attached(t, s, holdOf(t, s), "one")
	_, err := s.db.ExecContext(t.Context(), `DELETE FROM entries WHERE key = 'final'`)
	must(t, err)

	read(t, s, id)
	equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 1)
}

func TestAPairDoesNotOutliveItsHold(t *testing.T) {
	t.Parallel()
	s, id := paired(t)
	read(t, s, id, pairBooked)
	read(t, s, id, pairBooked, pairHold)
	attached(t, s, holdOf(t, s), "another night")

	read(t, s, id, pairBooked)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "final"))), 0)
	equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 1)
}

func TestAPairFollowsItsHoldToANewKey(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	first := meal("", "PDNG", 2000, "2026-03-01", "Dinner A")
	second := meal("", "PDNG", 2000, "2026-03-01", "Dinner B")
	booked := meal("final", "BOOK", 2000, "2026-03-02", "Dinner B")
	read(t, s, id, first, second)
	read(t, s, id, first, second, booked)
	read(t, s, id, second, booked)
	want := []int64{attached(t, s, holdOf(t, s), "one").ID}

	read(t, s, id, booked)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
}

func TestAPairEndsBesideAnotherHoldJustLikeIt(t *testing.T) {
	t.Parallel()
	s, id := paired(t)
	read(t, s, id, pairHold, pairHold, pairBooked)
	attached(t, s, holdOf(t, s), "whose")

	read(t, s, id, pairBooked)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "final"))), 0)
	equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 1)
}
