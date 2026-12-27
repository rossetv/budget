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

func TestAPendingPurchaseIsFollowedToTheEntryItBecame(t *testing.T) {
	t.Parallel()
	hold := meal("", "PDNG", 2000, "2026-03-01", "Dinner")
	booked := meal("final", "BOOK", 2300, "2026-03-02", "Dinner incl. service")
	for name, reads := range map[string][][]model.Entry{
		"books at once":             {{booked}},
		"leaves and books later":    {nil, nil, {booked}},
		"listed beside its booking": {{hold, meal("final", "BOOK", 2000, "2026-03-02", "Dinner")}, {meal("final", "BOOK", 2000, "2026-03-02", "Dinner")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, hold)
			old := idsOf(t, s, "PDNG")[0]
			for _, entries := range reads {
				read(t, s, id, entries...)
			}
			if got, want := s.Followed(old), idsOf(t, s, "BOOK")[0]; got != want {
				t.Errorf("followed to %q, want %q", got, want)
			}
		})
	}
}

func TestAPendingPurchaseIsNotFollowedWhereItIsNotCertain(t *testing.T) {
	t.Parallel()
	hold := dayGiven(meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	first := meal("first", "BOOK", 2000, "2026-03-02", "Dinner")
	second := meal("second", "BOOK", 2100, "2026-03-02", "Supper")
	third := meal("third", "BOOK", 2200, "2026-03-03", "Supper")
	for name, reads := range map[string][][]model.Entry{
		"either of two bookings":                {{first, second}},
		"either of two, then a third":           {nil, {first, second}, {first, second, third}},
		"another pending one like it, a day on": {{dayGiven(meal("", "PDNG", 2000, "2026-03-02", "Dinner"))}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, hold)
			old := idsOf(t, s, "PDNG")[0]
			for _, entries := range reads {
				read(t, s, id, entries...)
			}
			for _, e := range ledger(t, s).Entries {
				if got := s.Followed(old); got == e.ID() && got != old {
					t.Errorf("followed to %+v", e)
				}
			}
		})
	}
}

func TestOneOfTwoAlikePendingPurchasesIsNotFollowed(t *testing.T) {
	t.Parallel()
	hold := meal("", "PDNG", 2000, "2026-03-01", "Dinner")
	s, id := connected(t)
	read(t, s, id, hold, hold)
	old := idsOf(t, s, "PDNG")
	read(t, s, id, hold, meal("first", "BOOK", 2000, "2026-03-02", "Dinner"))
	for _, was := range old {
		if got := s.Followed(was); got != was {
			t.Errorf("followed %q to %q", was, got)
		}
	}
}
