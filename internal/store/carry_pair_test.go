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

func TestOnlyAnExactTwinIsRememberedForAHold(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	bread, tipped := bakery("bread", 2000, "2026-03-01"), meal("tipped", "BOOK", 2300, "2026-03-01", "Dinner")
	read(t, s, id, pairHold)
	read(t, s, id, pairHold, bread, tipped)
	attached(t, s, holdOf(t, s), "one")

	read(t, s, id, bread, tipped)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "bread"))), 0)
	equal(t, len(receiptsOn(t, s, entryKeyed(t, s, "tipped"))), 0)
	equal(t, count(t, s, `SELECT count(*) FROM receipts WHERE parked IS NOT NULL`), 1)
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
