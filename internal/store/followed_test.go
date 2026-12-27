package store

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// idsOf gives the ids of the stored entries of this status.
func idsOf(t *testing.T, s *Store, status string) (out []string) {
	t.Helper()
	for _, e := range ledger(t, s).Entries {
		if e.Status == status {
			out = append(out, e.ID())
		}
	}
	return out
}

// dayGiven is an entry the bank gave a day, without which one pending entry goes on as the next like it.
func dayGiven(e model.Entry) model.Entry {
	e.Raw = []byte(`{"booking_date":"` + string(e.BookingDate) + `"}`)
	return e
}

func at(shop string, e model.Entry) model.Entry {
	e.Creditor.Name = shop
	return e
}

func dinner(reference, status string, amount model.Cents, day model.Date) model.Entry {
	return dayGiven(meal(reference, status, amount, day, "Dinner"))
}

func TestAPendingPurchaseIsFollowedToTheEntryItBecame(t *testing.T) {
	t.Parallel()
	hold, booked := dinner("", "PDNG", 2000, "2026-03-01"), dinner("final", "BOOK", 2000, "2026-03-02")
	later := dinner("", "PDNG", 2000, "2026-03-02")
	for name, c := range map[string]struct {
		hold  model.Entry
		reads [][]model.Entry
	}{
		"books as its twin":                            {hold, [][]model.Entry{{booked}}},
		"books with a tip under its own reference":     {dinner("ref", "PDNG", 2000, "2026-03-01"), [][]model.Entry{{dinner("ref", "BOOK", 2300, "2026-03-02")}}},
		"listed beside its booking":                    {hold, [][]model.Entry{{hold, booked}, {booked}}},
		"another of that day and amount takes its key": {hold, [][]model.Entry{{booked, at("Zebra Shop", hold)}}},
		"one of another day arrives afterwards":        {hold, [][]model.Entry{{booked}, {booked, later}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, c.hold)
			old := idsOf(t, s, "PDNG")[0]
			for _, entries := range c.reads {
				read(t, s, id, entries...)
			}
			if got, want := s.Followed(old), idsOf(t, s, "BOOK")[0]; got != want {
				t.Errorf("followed to %q, want %q", got, want)
			}
		})
	}
}

// An id that is not followed stays as it is, and then names nothing: never another purchase.
func TestAPendingPurchaseIsNotFollowedWhereItIsNotCertain(t *testing.T) {
	t.Parallel()
	hold := dinner("", "PDNG", 2000, "2026-03-01")
	first, second := dinner("first", "BOOK", 2000, "2026-03-02"), dinner("second", "BOOK", 2000, "2026-03-03")
	tipped := dinner("tipped", "BOOK", 2300, "2026-03-02")
	for name, reads := range map[string][][]model.Entry{
		"either of two bookings":                              {{first, second}},
		"a similar booking as it goes":                        {{tipped}},
		"a similar booking while it is listed, and then goes": {{hold, tipped}, {tipped}},
		"it goes, and another shop books the same amount":     {nil, {at("Kestrel Market", first)}},
		"its booking comes after it has gone":                 {nil, {first}},
		"another pending one like it, a day on":               {{dinner("", "PDNG", 2000, "2026-03-02")}},
		"another shop takes its key":                          {{at("Zebra Shop", hold)}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, hold)
			old := idsOf(t, s, "PDNG")[0]
			for _, entries := range reads {
				read(t, s, id, entries...)
			}
			if got := s.Followed(old); got != old {
				t.Errorf("followed to %q", got)
			}
			for _, e := range ledger(t, s).Entries {
				if e.ID() == old {
					t.Errorf("the old id names %+v", e)
				}
			}
		})
	}
}

func TestOneOfTwoAlikePendingPurchasesIsNotFollowed(t *testing.T) {
	t.Parallel()
	hold := dinner("", "PDNG", 2000, "2026-03-01")
	s, id := connected(t)
	read(t, s, id, hold, hold)
	old := idsOf(t, s, "PDNG")
	read(t, s, id, hold, dinner("first", "BOOK", 2000, "2026-03-02"))
	for _, was := range old {
		if got := s.Followed(was); got != was {
			t.Errorf("followed %q to %q", was, got)
		}
	}
}

func TestAnIDGivenOutAgainNamesItsNewPurchase(t *testing.T) {
	t.Parallel()
	hold, booked := dinner("", "PDNG", 2000, "2026-03-01"), dinner("final", "BOOK", 2000, "2026-03-02")
	s, id := connected(t)
	read(t, s, id, hold)
	old := idsOf(t, s, "PDNG")[0]
	read(t, s, id, booked)
	read(t, s, id, booked, hold)
	if got := s.Followed(old); got != old || got != idsOf(t, s, "PDNG")[0] {
		t.Errorf("followed to %q", got)
	}
}

func TestAFollowedIDIsForgottenAfterAFortnight(t *testing.T) {
	t.Parallel()
	booked := dinner("final", "BOOK", 2000, "2026-03-02")
	s, id := connected(t)
	read(t, s, id, dinner("", "PDNG", 2000, "2026-03-01"))
	old := idsOf(t, s, "PDNG")[0]
	read(t, s, id, booked)
	later := func(days int) string {
		r := readOf(t, s, id, booked)
		r.At = noon.AddDate(0, 0, days)
		must(t, noKeys(s.SaveRead(t.Context(), r)))
		return s.Followed(old)
	}
	if later(13) == old {
		t.Error("forgotten within the fortnight")
	}
	if later(15) != old {
		t.Error("still followed after it")
	}
}

func TestAGoalBoughtWithAPendingPurchaseNamesItAsThePageDoes(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, dinner("", "PDNG", 2000, "2026-03-01"))
	hold := ledger(t, s).Entries[0]
	bought(t, s, hold)
	tiedTo(t, s, hold)
}

func TestAReferenceTheBankSharesLeadsNowhere(t *testing.T) {
	t.Parallel()
	old := []model.Entry{dinner("CARD", "BOOK", 500, "2026-02-27"), at("Corner Grocer", dinner("CARD", "BOOK", 600, "2026-02-28"))}
	s, id := connected(t)
	read(t, s, id, append(old, dinner("CARD", "PDNG", 2000, "2026-03-01"))...)
	hold := idsOf(t, s, "PDNG")[0]
	must(t, s.SetNote(t.Context(), hold, "birthday"))
	other := at("Zebra Shop", dinner("CARD", "BOOK", 9900, "2026-03-02"))
	read(t, s, id, append(old, other)...)
	if got := s.Followed(hold); got != hold {
		t.Errorf("followed to %q", got)
	}
	if note := noteOf(t, s, 9900, "2026-03-02"); note != "" {
		t.Errorf("the other shop's purchase has the note %q", note)
	}
}
