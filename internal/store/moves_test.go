package store

import (
	"errors"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

const heldRows = `SELECT m.asset, m.id, m.kind, m.day, m.units, m.price, m.fee, m.created, a.units, a.counted_on, a.set_on, a.created
	FROM assets a LEFT JOIN share_moves m ON m.asset = a.id ORDER BY a.id, m.id`

func boughtUnits(day model.Date, units model.Units) model.ShareMove {
	return model.ShareMove{Kind: model.MoveBuy, Day: day, Units: units, Price: 10_000_000, Fee: 150}
}

// holding gives Alex shares with these purchases, and their ledger.
func holding(t *testing.T, s *Store, p model.Person, moves ...model.ShareMove) (string, model.ShareLedger) {
	t.Helper()
	id := get[string](t)(s.AddAsset(t.Context(), p, typed("Fund")))
	must(t, s.EditLedger(t.Context(), p, id, false, func(l *model.ShareLedger) error {
		l.Moves = append(l.Moves, moves...)
		return nil
	}))
	return id, shareLedger(t, s, p, id)
}

func shareLedger(t *testing.T, s *Store, p model.Person, id string) model.ShareLedger {
	t.Helper()
	return get[map[string]model.ShareLedger](t)(s.Ledgers(t.Context(), p))[id]
}

func TestALedgerKeepsSeveralMovesAddedAtOnce(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	id := get[string](t)(s.AddAsset(t.Context(), alex, typed("Fund")))
	sale := model.ShareMove{Kind: model.MoveSell, Day: "2027-01-05", Units: 1e8, Price: 12_000_000}
	var given *model.ShareLedger
	must(t, s.EditLedger(t.Context(), alex, id, false, func(l *model.ShareLedger) error {
		equal(t, *l, model.ShareLedger{Counted: 2e8, CountedOn: "2027-02-01"})
		l.Moves = append(l.Moves, sale, boughtUnits("2027-01-04", 3e8))
		given = l
		return nil
	}))
	sale.ID = given.Moves[0].ID
	first := boughtUnits("2027-01-04", 3e8)
	first.ID = given.Moves[1].ID
	if sale.ID == "" || first.ID == "" || sale.ID == first.ID {
		t.Fatalf("the new moves have the ids %q and %q", sale.ID, first.ID)
	}
	equal(t, shareLedger(t, s, alex, id), model.ShareLedger{Counted: 2e8, CountedOn: "2027-02-01", Moves: []model.ShareMove{first, sale}})
}

func TestALedgersDryRunChangesNothing(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	id, _ := holding(t, s, alex, boughtUnits("2027-01-04", 3e8), boughtUnits("2027-01-05", 1e8))
	before := rows(t, s.db, heldRows)
	must(t, s.EditLedger(t.Context(), alex, id, true, func(l *model.ShareLedger) error {
		l.Moves[0].Units = 5e8
		l.Moves = append(l.Moves[:1], boughtUnits("2027-01-06", 1e8))
		l.Counted, l.CountedOn = 0, ""
		return nil
	}))
	equal(t, rows(t, s.db, heldRows), before)
}

func TestALedgerEditThatFailsSavesNothing(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	id, _ := holding(t, s, alex, boughtUnits("2027-01-04", 3e8))
	before := rows(t, s.db, heldRows)
	refused := &model.FieldError{Field: "units"}
	err := s.EditLedger(t.Context(), alex, id, false, func(l *model.ShareLedger) error {
		l.Moves = append(l.Moves, boughtUnits("2027-01-05", 1e8))
		l.Counted = 9e8
		return refused
	})
	var field *model.FieldError
	if !errors.As(err, &field) || field != refused {
		t.Fatalf("got the error %v", err)
	}
	equal(t, rows(t, s.db, heldRows), before)

	// The same when the store is what refuses one of them.
	for _, bad := range []model.ShareMove{boughtUnits("2027-01-05", 0), {ID: "made-up", Kind: model.MoveBuy, Day: "2027-01-05", Units: 1}} {
		err = s.EditLedger(t.Context(), alex, id, false, func(l *model.ShareLedger) error {
			l.Moves[0].Fee = 0
			l.Moves = append(l.Moves, boughtUnits("2027-01-05", 1e8), bad)
			l.Counted = 9e8
			return nil
		})
		if err == nil {
			t.Fatalf("%+v was taken", bad)
		}
		equal(t, rows(t, s.db, heldRows), before)
	}
}

func TestALedgersMovesAreChangedAndRemoved(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	id, was := holding(t, s, alex, boughtUnits("2027-01-04", 3e8), boughtUnits("2027-01-05", 1e8), boughtUnits("2027-01-06", 2e8))
	const made = `SELECT id, created FROM share_moves WHERE day <> '2027-01-05' ORDER BY id`
	before := rows(t, s.db, made)
	changed := was.Moves[0]
	changed.Price = 11_000_000
	must(t, s.EditLedger(t.Context(), alex, id, false, func(l *model.ShareLedger) error {
		l.Moves = []model.ShareMove{changed, l.Moves[2]}
		return nil
	}))
	equal(t, shareLedger(t, s, alex, id).Moves, []model.ShareMove{changed, was.Moves[2]})
	equal(t, rows(t, s.db, made), before)
}

func TestALedgerNeverTouchesAnotherHoldingsMoves(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	id := get[string](t)(s.AddAsset(t.Context(), alex, typed("Fund")))
	_, mine := holding(t, s, alex, boughtUnits("2027-01-04", 3e8))
	_, theirs := holding(t, s, sam, boughtUnits("2027-01-04", 3e8))
	before := rows(t, s.db, heldRows)
	for _, other := range []model.ShareMove{mine.Moves[0], theirs.Moves[0]} {
		other.Units = 1
		wantErr(t, s.EditLedger(t.Context(), alex, id, false, func(l *model.ShareLedger) error {
			l.Moves = append(l.Moves, other)
			return nil
		}), model.ErrNotFound)
	}
	equal(t, rows(t, s.db, heldRows), before)
}

func TestOnlyAHoldingsOwnerEditsItsLedgerAndAViewerReadsIt(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	jamie := add(t, s, "Jamie", "3333")
	id, was := holding(t, s, alex, boughtUnits("2027-01-04", 3e8))
	must(t, s.SetAssetViewers(t.Context(), alex, id, []int64{sam.ID}))
	cash := get[string](t)(s.AddAsset(t.Context(), alex, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "EUR", SetOn: "2027-02-01"}))
	before := rows(t, s.db, heldRows)
	for name, c := range map[string]struct {
		who model.Person
		id  string
	}{
		"a viewer":          {sam, id},
		"a stranger":        {jamie, id},
		"a missing holding": {alex, "made-up"},
		"cash":              {alex, cash},
	} {
		err := s.EditLedger(t.Context(), c.who, c.id, false, func(l *model.ShareLedger) error {
			t.Errorf("%s was given the ledger", name)
			l.Moves = nil
			return nil
		})
		if !errors.Is(err, model.ErrNotFound) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	equal(t, rows(t, s.db, heldRows), before)
	equal(t, get[map[string]model.ShareLedger](t)(s.Ledgers(t.Context(), sam)), map[string]model.ShareLedger{id: was})
	equal(t, get[map[string]model.ShareLedger](t)(s.Ledgers(t.Context(), jamie)), map[string]model.ShareLedger{})
}

func TestALedgersCountIsSetAndClearedWithoutMovingTheHoldingsDays(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	id := get[string](t)(s.AddAsset(t.Context(), alex, typed("Fund")))
	const days = `SELECT set_on, created, first_asked, first_listed_in, first_price, first_day FROM assets`
	before := rows(t, s.db, days)
	for _, count := range []model.ShareLedger{{Counted: 5e8, CountedOn: "2027-03-01"}, {}} {
		must(t, s.EditLedger(t.Context(), alex, id, false, func(l *model.ShareLedger) error {
			*l = count
			return nil
		}))
		equal(t, shareLedger(t, s, alex, id), count)
	}
	equal(t, rows(t, s.db, `SELECT units, counted_on FROM assets`), "<nil> \n")
	equal(t, rows(t, s.db, days), before)
}
