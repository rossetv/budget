package store

import (
	"slices"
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

func TestWhatOneOfTwoHoldsHadGoesToTheOneBookingWhenBothLeave(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id)
	read(t, s, id, pairHold, pairHold, pairBooked)
	want := []int64{attached(t, s, pendingOn(t, s, "2026-03-01")[1], "second").ID}

	read(t, s, id, pairBooked)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
}

func TestAPairedHoldKeepsItsPairBesideAnotherJustLikeIt(t *testing.T) {
	t.Parallel()
	s, id := paired(t)
	read(t, s, id, pairHold, pairHold, pairBooked)
	want := []int64{attached(t, s, holdOf(t, s), "whose").ID}

	read(t, s, id, pairBooked)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
	equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 0)
}

// pendingOn gives the main account's pending entries of a day, in the order the bank listed them.
func pendingOn(t *testing.T, s *Store, day model.Date) (out []model.Entry) {
	t.Helper()
	for _, e := range ledger(t, s).Entries {
		if e.Account == main && e.Status != model.StatusBooked && e.BookingDate == day {
			out = append(out, e)
		}
	}
	return out
}

func coffee(reference, status string, day model.Date) model.Entry {
	return meal(reference, status, 300, day, "Coffee")
}

func TestAReceiptGoesToItsOwnDaysBookingThoughAnotherDaysCameFirst(t *testing.T) {
	t.Parallel()
	holdMon, holdTue := coffee("", "PDNG", "2026-03-02"), coffee("", "PDNG", "2026-03-03")
	mon, tue := coffee("mon", "BOOK", "2026-03-02"), coffee("tue", "BOOK", "2026-03-03")
	monOnTue := coffee("mon", "BOOK", "2026-03-03")
	for name, reads := range map[string]struct {
		before, after [][]model.Entry // the receipt is added between them
		day           model.Date      // of its hold
		want          string
	}{
		"added once Monday's is booked": {
			[][]model.Entry{{holdMon}, {holdMon, holdTue}, {holdTue, mon}}, [][]model.Entry{{mon, tue}}, "2026-03-03", "tue"},
		"added before Monday's is booked": {
			[][]model.Entry{{holdMon, holdTue}}, [][]model.Entry{{holdTue, mon}, {mon, tue}}, "2026-03-03", "tue"},
		"Monday's booking comes with Tuesday's hold": {
			[][]model.Entry{{holdMon}, {holdTue, monOnTue}}, [][]model.Entry{{monOnTue, tue}}, "2026-03-03", "tue"},
		"Tuesday's comes both ways beside Monday's hold": {
			[][]model.Entry{{holdMon}}, [][]model.Entry{{holdMon, holdTue, tue}, {mon, tue}}, "2026-03-02", "mon"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			for _, entries := range reads.before {
				read(t, s, id, entries...)
			}
			want := []int64{attached(t, s, pendingOn(t, s, reads.day)[0], "one").ID}
			for _, entries := range reads.after {
				read(t, s, id, entries...)
			}
			equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, reads.want))), want)
		})
	}
}

func TestTheReceiptsOfAHoldDatedAnewAtEveryReadGoToItsBookedEntry(t *testing.T) {
	t.Parallel()
	booked := coffee("final", "BOOK", "2026-03-01")
	for name, addAt := range map[string][]int{"added last": {2}, "added at every read": {0, 1, 2}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			var want []int64
			for i, entries := range [][]model.Entry{
				{coffee("", "PDNG", "2026-03-01")}, {coffee("", "PDNG", "2026-03-02"), booked}, {coffee("", "PDNG", "2026-03-03"), booked},
			} {
				read(t, s, id, entries...)
				if slices.Contains(addAt, i) {
					want = append(want, attached(t, s, holdOf(t, s), string(rune('a'+i))).ID)
				}
			}
			read(t, s, id, booked)
			equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
		})
	}
}

func TestAReceiptOfAHoldThatCameWithItsBookedEntryGoesToItAsTheHoldLeaves(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id)
	read(t, s, id, pairHold, pairBooked)
	want := []int64{attached(t, s, holdOf(t, s), "one").ID}

	read(t, s, id, pairBooked)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
	equal(t, count(t, s, `SELECT count(*) FROM parked`), 0)
}

func TestAReadOfEverythingGivesAListedHoldsReceiptToNoOlderPurchase(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, pairHold)
	want := []int64{attached(t, s, holdOf(t, s), "tonight").ID}
	_, err := s.db.ExecContext(t.Context(), `UPDATE accounts SET catch_up = 1`)
	must(t, err)
	old := meal("before", "BOOK", 2000, "2026-02-23", "Dinner")

	read(t, s, id, old, pairHold)
	equal(t, receiptIDs(receiptsOn(t, s, holdOf(t, s))), want)
	read(t, s, id, old)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "before"))), 0)
}

func TestTwoHoldsJustAlikeBesideTheirTwoBookedEntriesLeaveEachOneReceipt(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	again := meal("again", "BOOK", 2000, "2026-03-02", "Dinner")
	read(t, s, id, pairHold, pairHold)
	read(t, s, id, pairHold, pairHold, pairBooked, again)
	for i, h := range pendingOn(t, s, "2026-03-01") {
		attached(t, s, h, string(rune('a'+i)))
	}

	read(t, s, id, pairBooked, again)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "final"))), 1)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "again"))), 1)
}

func TestOfTwoHoldsLeavingTheOneNoBookedEntryIsRememberedForTakesTheNewOne(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	holdMon, holdTue := coffee("", "PDNG", "2026-03-02"), coffee("", "PDNG", "2026-03-03")
	mon, tue := coffee("mon", "BOOK", "2026-03-02"), coffee("tue", "BOOK", "2026-03-02")
	read(t, s, id, holdMon)
	read(t, s, id, holdMon, mon)
	read(t, s, id, holdMon, holdTue, mon)
	onMon := []int64{attached(t, s, pendingOn(t, s, "2026-03-02")[0], "mon").ID}
	onTue := []int64{attached(t, s, pendingOn(t, s, "2026-03-03")[0], "tue").ID}

	read(t, s, id, mon, tue)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "mon"))), onMon)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "tue"))), onTue)
}

func TestABookingWithTheHoldsReferenceComesBeforeARememberedTwin(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	first := meal("a1", "BOOK", 2000, "2026-03-01", "Dinner")
	read(t, s, id)
	read(t, s, id, meal("b1", "PDNG", 2000, "2026-03-01", "Dinner"), first)
	want := []int64{attached(t, s, holdOf(t, s), "one").ID}

	read(t, s, id, first, meal("b1", "BOOK", 2300, "2026-03-02", "Dinner incl. service"))
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "b1"))), want)
}

// spent is a booked entry of the merchant, the day after pairHold.
func spent(reference, merchant string, amount model.Cents, text string) model.Entry {
	e := meal(reference, "BOOK", amount, "2026-03-02", text)
	e.Creditor.Name = merchant
	return e
}

// readAfter reads the bank so many days after noon.
func readAfter(t *testing.T, s *Store, connection int64, days int, entries ...model.Entry) {
	t.Helper()
	r := readOf(t, s, connection, entries...)
	r.At = noon.AddDate(0, 0, days)
	must(t, noKeys(s.SaveRead(t.Context(), r)))
}

func threeOn(t *testing.T, s *Store, e model.Entry) []int64 {
	t.Helper()
	return []int64{attached(t, s, e, "one").ID, attached(t, s, e, "two").ID, attached(t, s, e, "three").ID}
}

func TestAHoldsReceiptsReachABookedEntryThatDiffersALittle(t *testing.T) {
	t.Parallel()
	for name, booked := range map[string]model.Entry{
		"a tip":        spent("final", "Harbour Grill", 2200, "Dinner"),
		"another text": spent("final", "Harbour Grill", 2000, "Card 0042"),
		"another name": spent("final", "Quay Kitchen", 2000, "Dinner"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, pairHold)
			read(t, s, id, pairHold, booked)
			want := threeOn(t, s, holdOf(t, s))

			// Its own booking may still come.
			readAfter(t, s, id, 1, booked)
			readAfter(t, s, id, 7, booked)
			equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 3)
			readAfter(t, s, id, 8, booked)
			equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
		})
	}
}

func TestAHoldDroppedBeforeItBooksLosesNothingToTheShopsOtherBooking(t *testing.T) {
	t.Parallel()
	for name, note := range map[string]string{"which has a note": "with Sam", "which has none": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			hold, other := meal("", "PDNG", 1000, "2026-03-01", "Dinner"), meal("other", "BOOK", 900, "2026-03-01", "Dinner")
			own := meal("own", "BOOK", 1000, "2026-03-01", "Dinner")
			read(t, s, id, hold)
			read(t, s, id, hold, other)
			want := threeOn(t, s, holdOf(t, s))
			must(t, s.SetNote(t.Context(), holdOf(t, s).ID(), "birthday"))
			must(t, s.SetNote(t.Context(), entryKeyed(t, s, "other").ID(), note))

			readAfter(t, s, id, 1, other)
			readAfter(t, s, id, 3, other, own)
			readAfter(t, s, id, 17, other, own)
			equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "own"))), want)
			equal(t, attachmentOf(t, s, entryKeyed(t, s, "own")).Note, "birthday")
			equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "other"))), 0)
			equal(t, attachmentOf(t, s, entryKeyed(t, s, "other")).Note, note)
		})
	}
}

func TestTwoPurchasesJustAlikeOnADayKeepAReceiptEachInAnyOrderOfTheBank(t *testing.T) {
	t.Parallel()
	hold := coffee("", "PDNG", "2026-03-02")
	a, b := coffee("a", "BOOK", "2026-03-02"), coffee("b", "BOOK", "2026-03-02")
	for name, booked := range map[string][]model.Entry{"a first": {a, b}, "b first": {b, a}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, hold, hold)
			for i, h := range pendingOn(t, s, "2026-03-02") {
				attached(t, s, h, string(rune('a'+i)))
			}

			read(t, s, id, append([]model.Entry{hold}, booked...)...)
			read(t, s, id, booked...)
			equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "a"))), 1)
			equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "b"))), 1)
		})
	}
}

func TestARememberedTwinOfTheDayComesBeforeANewOneOfTheNext(t *testing.T) {
	t.Parallel()
	byBank := func(reference, status string, day model.Date) model.Entry {
		e := coffee(reference, status, day)
		e.TransactionDate = day
		return e
	}
	holdMon, holdTue := byBank("", "PDNG", "2026-03-02"), byBank("", "PDNG", "2026-03-03")
	mon, tue := byBank("mon", "BOOK", "2026-03-02"), byBank("tue", "BOOK", "2026-03-03")
	s, id := connected(t)
	read(t, s, id, holdMon)
	read(t, s, id, holdTue, mon, holdMon)
	want := threeOn(t, s, pendingOn(t, s, "2026-03-02")[0])

	read(t, s, id, holdTue, tue, mon)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "mon"))), want)
}

func TestANoteItsBookedEntryHasNoRoomForIsKept(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, pairHold)
	must(t, s.SetNote(t.Context(), holdOf(t, s).ID(), "birthday"))
	read(t, s, id, pairHold, pairBooked)
	must(t, s.SetNote(t.Context(), holdOf(t, s).ID(), "with Sam"))
	want := threeOn(t, s, holdOf(t, s))

	read(t, s, id, pairBooked)
	equal(t, attachmentOf(t, s, entryKeyed(t, s, "final")).Note, "birthday")
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
	// It is set aside, so an alike purchase does not get it.
	read(t, s, id, pairBooked, meal("again", "BOOK", 2000, "2026-03-03", "Dinner"))
	equal(t, attachmentOf(t, s, entryKeyed(t, s, "again")).Note, "")
	equal(t, rowsOf(t, s.db, `SELECT note FROM parked`), []string{"with Sam"})
}

func TestAHoldsOwnBookingOnTheLastDayOfTheWaitStillWins(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	tipped := spent("tipped", "Harbour Grill", 2200, "Dinner")
	read(t, s, id, pairHold)
	read(t, s, id, pairHold, tipped)
	want := threeOn(t, s, holdOf(t, s))

	readAfter(t, s, id, 1, tipped)
	readAfter(t, s, id, 8, tipped, pairBooked)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
}

func TestAHoldsReceiptsAreNotGuessedOntoABookedEntryThatDiffersALittle(t *testing.T) {
	t.Parallel()
	tipped, named := spent("tipped", "Harbour Grill", 2200, "Dinner"), spent("named", "Quay Kitchen", 2000, "Dinner")
	otherHold := meal("", "PDNG", 2100, "2026-03-01", "Dinner")
	for name, beside := range map[string][]model.Entry{
		"two of its shop":                      {tipped, spent("text", "Harbour Grill", 2000, "Card 0042")},
		"two of its amount":                    {named, spent("bread", "Corner Bakery", 2000, "Bread")},
		"another hold of the shop is as near":  {tipped, otherHold},
		"another hold of the amount is listed": {named, meal("", "PDNG", 2000, "2026-03-01", "Lunch")},
		"more than the usual tip":              {spent("much", "Harbour Grill", 2700, "Dinner")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, pairHold)
			read(t, s, id, append(beside, pairHold)...)
			for _, h := range pendingOn(t, s, "2026-03-01") {
				if h.Amount == pairHold.Amount && h.Text[0] == "Dinner" {
					attached(t, s, h, "one")
				}
			}

			readAfter(t, s, id, 1, beside...)
			equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 1)
			readAfter(t, s, id, 17, beside...)
			equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 1)
		})
	}
}

func TestAReadOfEverythingRemembersNoEntryThatDiffersALittle(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	tipped := spent("tipped", "Harbour Grill", 2200, "Dinner")
	read(t, s, id, pairHold, tipped)
	attached(t, s, holdOf(t, s), "one")

	read(t, s, id, tipped)
	equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 1)
}

func TestAnExactTwinComesBeforeOneThatDiffersALittle(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	tipped := spent("tipped", "Harbour Grill", 2200, "Dinner")
	read(t, s, id, pairHold)
	read(t, s, id, pairHold, tipped)
	want := threeOn(t, s, holdOf(t, s))
	read(t, s, id, pairHold, tipped, pairBooked)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
	want = append(want, attached(t, s, holdOf(t, s), "late").ID)

	read(t, s, id, tipped, pairBooked)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
}

func TestParkedReceiptsGoToTheirOwnBookingThoughAnotherOfTheAmountWaits(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	named := spent("named", "Quay Kitchen", 2000, "Lunch")
	read(t, s, id, pairHold)
	read(t, s, id, pairHold, named)
	want := threeOn(t, s, holdOf(t, s))

	readAfter(t, s, id, 1, named)
	readAfter(t, s, id, 3, named, pairBooked)
	readAfter(t, s, id, 17, named, pairBooked)
	equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "named"))), 0)
}

func TestABookedEntryThatWasAnotherHoldsIsNotGivenAtTheEndOfTheWait(t *testing.T) {
	t.Parallel()
	named := spent("named", "Quay Kitchen", 2000, "Lunch")
	elsewhere := func(merchant string) model.Entry {
		e := meal("", "PDNG", 2000, "2026-03-01", "Lunch")
		e.Creditor.Name = merchant
		return e
	}
	for name, test := range map[string]struct {
		other model.Entry
		stays bool
	}{
		"its own, which leaves later":         {elsewhere("Quay Kitchen"), true},
		"one that it fits no better, at once": {elsewhere("Corner Bakery"), false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, pairHold, test.other)
			read(t, s, id, pairHold, test.other, named)
			for _, h := range pendingOn(t, s, "2026-03-01") {
				if h.Creditor.Name == "Harbour Grill" {
					attached(t, s, h, "one")
				}
			}

			if test.stays {
				readAfter(t, s, id, 1, test.other, named)
			}
			readAfter(t, s, id, 2, named)
			readAfter(t, s, id, 17, named)
			equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "named"))), 0)
			equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 1)
		})
	}
}

func TestAnEntryThatAHoldWhichLeftMayHaveBeenIsNotGuessedForAnother(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	first := meal("", "PDNG", 2100, "2026-03-01", "Lunch")
	tipped := spent("tipped", "Harbour Grill", 2300, "Lunch")
	read(t, s, id, pairHold, first)
	read(t, s, id, pairHold, first, tipped)
	read(t, s, id, pairHold, tipped)
	attached(t, s, holdOf(t, s), "one")

	read(t, s, id, tipped)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "tipped"))), 0)
}

func TestAReadOfEverythingEndsTheTrustInAnEntryThatDiffersALittle(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	// Its own booking, a day before the bank's date for the hold, is passed over by a read of everything.
	tipped, own := spent("tipped", "Harbour Grill", 2200, "Dinner"), meal("own", "BOOK", 2000, "2026-02-28", "Dinner")
	read(t, s, id, pairHold)
	read(t, s, id, pairHold, tipped)
	_, err := s.db.ExecContext(t.Context(), `UPDATE accounts SET catch_up = 1`)
	must(t, err)
	read(t, s, id, pairHold, tipped, own)
	attached(t, s, holdOf(t, s), "one")

	read(t, s, id, tipped, own)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "tipped"))), 0)
}

func TestTheEndOfTheWaitInOneAccountLeavesAnothersReceipts(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main, savings}}, nothingKept))
	hold, named := pairHold, spent("named", "Quay Kitchen", 2000, "Dinner")
	hold.Account, named.Account = savings, savings
	read(t, s, id, hold)
	read(t, s, id, hold, named)
	var want []int64
	for _, e := range ledger(t, s).Entries {
		if e.Status != model.StatusBooked {
			want = threeOn(t, s, e)
		}
	}
	readAfter(t, s, id, 1, named)

	late := readOf(t, s, id, named)
	late.At = noon.AddDate(0, 0, 17)
	both := late.Accounts
	late.Accounts = slices.DeleteFunc(slices.Clone(both), func(a model.AccountRead) bool { return a.Account == savings })
	must(t, noKeys(s.SaveRead(t.Context(), late)))
	equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 3)
	late.Accounts = slices.DeleteFunc(slices.Clone(both), func(a model.AccountRead) bool { return a.Account == main })
	must(t, noKeys(s.SaveRead(t.Context(), late)))
	for _, e := range ledger(t, s).Entries {
		equal(t, receiptIDs(receiptsOn(t, s, e)), want)
	}
}

func TestAReceiptGoesToTheNearestDayOfTwoBookingsJustAlike(t *testing.T) {
	t.Parallel()
	holdMon, holdTue := coffee("", "PDNG", "2026-03-02"), coffee("", "PDNG", "2026-03-03")
	mon, tue := coffee("mon", "BOOK", "2026-03-02"), coffee("tue", "BOOK", "2026-03-03")
	for name, last := range map[string][]model.Entry{
		"both leave":            {tue, mon},
		"Monday's leaves first": {tue, holdTue, mon},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, holdTue, holdMon)
			read(t, s, id, tue, holdTue, mon, holdMon)
			want := threeOn(t, s, pendingOn(t, s, "2026-03-02")[0])

			read(t, s, id, last...)
			equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "mon"))), want)
		})
	}
}

func TestAHoldWithOnlyABookingDateIsNotTheOneOfTheDayBefore(t *testing.T) {
	t.Parallel()
	byBank := func(day model.Date) model.Entry {
		e := coffee("", "PDNG", day)
		e.Raw = []byte(`{"booking_date": "` + string(day) + `"}`)
		return e
	}
	holdMon, holdTue := byBank("2026-03-02"), byBank("2026-03-03")
	mon, tue := coffee("mon", "BOOK", "2026-03-02"), coffee("tue", "BOOK", "2026-03-03")
	for name, reads := range map[string][3][]model.Entry{
		"booked after it leaves": {{mon, holdTue}, {mon}, {mon, tue}},
		"booked beside it":       {{mon, holdTue}, {mon, tue, holdTue}, {mon, tue}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, holdMon)
			read(t, s, id, reads[0]...)
			want := threeOn(t, s, holdOf(t, s))
			read(t, s, id, reads[1]...)
			read(t, s, id, reads[2]...)
			equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "tue"))), want)
		})
	}
}

func TestAHoldWithAnotherReferenceTakesNoPair(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	first, second := meal("a1", "PDNG", 2000, "2026-03-01", "Dinner"), meal("b1", "PDNG", 2000, "2026-03-01", "Dinner")
	read(t, s, id, first)
	read(t, s, id, first, pairBooked)
	read(t, s, id, second, pairBooked)
	attached(t, s, holdOf(t, s), "one")

	read(t, s, id, pairBooked)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "final"))), 0)
}

func TestAHoldDatedAnewTakesNothingFromAnotherOfItsShopThatLeaves(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"), meal("", "PDNG", 2200, "2026-03-01", "Dinner"))
	attached(t, s, byAmount(t, s, 2000), "one")

	read(t, s, id, meal("", "PDNG", 2200, "2026-03-02", "Dinner"))
	equal(t, len(receiptsOn(t, s, byAmount(t, s, 2200))), 0)
}

func TestANewHoldJustLikeTheOneThatLeftDoesNotTakeItsPair(t *testing.T) {
	t.Parallel()
	byBank := func(day model.Date) model.Entry {
		e := coffee("", "PDNG", day)
		e.TransactionDate = day
		return e
	}
	mon := coffee("mon", "BOOK", "2026-03-02")
	for name, reads := range map[string]struct {
		first model.Entry
		then  []model.Entry
	}{
		"the bank dated both":  {byBank("2026-03-02"), []model.Entry{byBank("2026-03-03")}},
		"two came for the one": {coffee("", "PDNG", "2026-03-02"), []model.Entry{coffee("", "PDNG", "2026-03-03"), coffee("", "PDNG", "2026-03-03")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, reads.first)
			read(t, s, id, reads.first, mon)
			read(t, s, id, append(reads.then, mon)...)
			attached(t, s, pendingOn(t, s, "2026-03-03")[0], "tuesday")

			read(t, s, id, mon)
			equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "mon"))), 0)
			equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 1)
		})
	}
}

func TestPairsOfTwoAccountsNeverCross(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main, savings}}, nothingKept))
	hold, booked := pairHold, pairBooked
	hold.Account, booked.Account = savings, savings
	read(t, s, id, pairHold, hold)
	read(t, s, id, pairHold, pairBooked, hold, booked)
	of := func(account, status string) model.Entry {
		for _, e := range ledger(t, s).Entries {
			if e.Account == account && e.Status == status {
				return e
			}
		}
		t.Fatalf("no entry of %s that is %s", account, status)
		return model.Entry{}
	}
	onMain := []int64{attached(t, s, of(main, "PDNG"), "main").ID}
	onSavings := []int64{attached(t, s, of(savings, "PDNG"), "savings").ID}

	read(t, s, id, pairBooked, hold, booked)
	equal(t, receiptIDs(receiptsOn(t, s, of(main, "BOOK"))), onMain)
	equal(t, len(receiptsOn(t, s, of(savings, "BOOK"))), 0)
	read(t, s, id, pairBooked, booked)
	equal(t, receiptIDs(receiptsOn(t, s, of(main, "BOOK"))), onMain)
	equal(t, receiptIDs(receiptsOn(t, s, of(savings, "BOOK"))), onSavings)
}

func TestAGoalsPurchaseReachesTheBookedEntryListedBesideIt(t *testing.T) {
	t.Parallel()
	for name, booked := range map[string]model.Entry{
		"its twin":           pairBooked,
		"one with a tip":     spent("final", "Harbour Grill", 2200, "Dinner"),
		"under another name": spent("final", "Quay Kitchen", 2000, "Dinner"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, pairHold)
			read(t, s, id, pairHold, booked)
			must(t, s.SetNote(t.Context(), entryKeyed(t, s, "final").ID(), "booked"))
			// Its note finds no room, so what is left of the hold is set aside, without the goal.
			must(t, s.SetNote(t.Context(), holdOf(t, s).ID(), "hold"))
			bought(t, s, holdOf(t, s))

			readAfter(t, s, id, 1, booked)
			readAfter(t, s, id, 8, booked)
			tiedTo(t, s, entryKeyed(t, s, "final"))
			equal(t, rowsOf(t, s.db, `SELECT note || ' ' || (goal IS NULL) FROM parked`), []string{"hold 1"})
		})
	}
}

func TestAGoalIsFreeOnceItsPurchaseIsSetAside(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, pairHold)
	threeOn(t, s, holdOf(t, s))
	bought(t, s, holdOf(t, s))

	readAfter(t, s, id, 1)
	equal(t, goals(t, s).Goals[0].PaidFrom, main)
	readAfter(t, s, id, 16)
	equal(t, goals(t, s).Goals[0].PaidFrom, "")
	equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 3)
}

func TestAGoalWaitsForItsOwnAccountsReadWhereABookedEntryIsRemembered(t *testing.T) {
	t.Parallel()
	tipped := spent("final", "Harbour Grill", 2200, "Dinner")
	for name, remembered := range map[string]bool{"remembered": true, "gone since": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, pairHold)
			read(t, s, id, pairHold, tipped)
			want := threeOn(t, s, holdOf(t, s))
			bought(t, s, holdOf(t, s))
			readAfter(t, s, id, 1, tipped)
			if !remembered {
				_, err := s.db.ExecContext(t.Context(), `DELETE FROM entries WHERE key = 'final'`)
				must(t, err)
			}

			other := readOf(t, s, id)
			other.At = noon.AddDate(0, 0, 20)
			other.Accounts = slices.DeleteFunc(other.Accounts, func(a model.AccountRead) bool { return a.Account == main })
			must(t, noKeys(s.SaveRead(t.Context(), other)))
			if !remembered {
				equal(t, goals(t, s).Goals[0].PaidFrom, "")
				return
			}
			readAfter(t, s, id, 21, tipped)
			tiedTo(t, s, entryKeyed(t, s, "final"))
			equal(t, receiptIDs(receiptsOn(t, s, entryKeyed(t, s, "final"))), want)
		})
	}
}
