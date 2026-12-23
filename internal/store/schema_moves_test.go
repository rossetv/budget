package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func TestTheUpgradeCountsSharesOnItsDayAndKeepsNames(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, databaseFile)
	must(t, private(path))
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	must(t, err)
	// The version before the one that added counted_on, which stays where it is when more are appended.
	must(t, (&Store{dir: dir, db: old}).migrate(t.Context(), versions[:13]))
	for _, q := range []string{
		`INSERT INTO people (admin, name, email, look_back, colour) VALUES (1, 'Alex', 'alex@example.test', 'all', 0)`,
		`INSERT INTO assets (id, owner, kind, name, currency, units, price, amount, set_on, created) VALUES
			('fund', 1, 'shares', 'Example World ETF', 'EUR', 4200000000, 10000000, NULL, '2026-02-01', 1),
			('drawer', 1, 'cash', 'Drawer', 'EUR', NULL, NULL, 500, '2026-02-01', 2)`,
		`INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency, counts, given_name, icon)
			VALUES ('hash-main', 'Alex Example', 'Main', 'current', 'IE00', '', 'EUR', 1, 'Bills', 'house')`,
		`INSERT INTO card_names (last4, name) VALUES ('1234', 'Blue card')`,
	} {
		_, err := old.Exec(q)
		must(t, err)
	}
	must(t, old.Close())

	// SQLite's day is UTC's, and midnight may fall while the upgrade runs.
	before := model.DateOf(time.Now().UTC())
	s := open(t, dir)
	after := model.DateOf(time.Now().UTC())
	all := assets(t, s, model.Person{ID: 1})
	if len(all) != 2 || all[0].Counted != 4200000000 || all[0].CountedOn != before && all[0].CountedOn != after || all[0].SetOn != "2026-02-01" {
		t.Errorf("the shares came through as %+v", all)
	}
	if len(all) == 2 && (all[1].CountedOn != "" || all[1].Amount != 500) {
		t.Errorf("the cash came through as %+v", all[1])
	}
	equal(t, given(t, s, main), "Bills/house")
	equal(t, get[map[string]string](t)(s.CardNames(t.Context())), map[string]string{"1234": "Blue card"})
}

// moved gives the holding a purchase and a close.
func moved(t *testing.T, s *Store, id string) {
	t.Helper()
	_, err := s.db.ExecContext(t.Context(), `INSERT INTO share_moves (id, asset, kind, day, units, price, fee, created)
		VALUES (?, ?, 'buy', '2027-01-04', 100000000, 5000000, 0, 1)`, "move-"+id, id)
	must(t, err)
	_, err = s.db.ExecContext(t.Context(), `INSERT INTO closes (asset, day, price) VALUES (?, '2027-01-04', 5000000)`, id)
	must(t, err)
}

const movesAndCloses = `SELECT (SELECT count(*) FROM share_moves), (SELECT count(*) FROM closes)`

func TestTheCountsDayMovesOnlyWhenUnitsAreTyped(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	in := typed("Fund")
	id := get[string](t)(s.AddAsset(t.Context(), alex, in))
	change := func(day model.Date, edit func(*model.AssetInput)) model.Date {
		t.Helper()
		edit(&in)
		in.SetOn = day
		must(t, s.ChangeAsset(t.Context(), alex, id, in))
		return assets(t, s, alex)[0].CountedOn
	}
	if got := assets(t, s, alex)[0].CountedOn; got != "2027-02-01" {
		t.Errorf("new shares are counted on %q", got)
	}
	if got := change("2027-03-01", func(a *model.AssetInput) { a.Name, a.Price = "Renamed", 11_000_000 }); got != "2027-02-01" {
		t.Errorf("a new name and price moved the count to %q", got)
	}
	if got := change("2027-04-01", func(a *model.AssetInput) { a.Counted = 5e8 }); got != "2027-04-01" {
		t.Errorf("typing units left the count on %q", got)
	}
	cash := model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "EUR", SetOn: "2027-02-01"}
	drawer := get[string](t)(s.AddAsset(t.Context(), alex, cash))
	if got := assets(t, s, alex)[1].CountedOn; got != "" {
		t.Errorf("new cash is counted on %q", got)
	}
	shares := typed("Drawer")
	shares.SetOn = "2027-05-01"
	must(t, s.ChangeAsset(t.Context(), alex, drawer, shares))
	if got := assets(t, s, alex)[1].CountedOn; got != "2027-05-01" {
		t.Errorf("cash made into shares is counted on %q", got)
	}
}

func TestAHoldingWithMovesKeepsItsUnitsCurrencyAndTicker(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	held := model.AssetInput{Kind: model.AssetShares, Name: "Fund", Symbol: "EXWE.DEX", Currency: "EUR", Counted: 2e8, SetOn: "2027-02-01"}
	id := get[string](t)(s.AddAsset(t.Context(), alex, held))
	moved(t, s, id)
	for name, c := range map[string]struct {
		want error
		edit func(*model.AssetInput)
	}{
		"units":    {model.ErrUnitsFixed, func(a *model.AssetInput) { a.Counted = 3e8 }},
		"currency": {model.ErrTickerFixed, func(a *model.AssetInput) { a.Currency = "USD" }},
		"ticker":   {model.ErrTickerFixed, func(a *model.AssetInput) { a.Symbol = "EXEM.DEX" }},
		"kind":     {model.ErrTickerFixed, func(a *model.AssetInput) { a.Kind, a.Symbol, a.Counted = model.AssetCash, "", 0 }},
		"typed price in another currency": {model.ErrTickerFixed, func(a *model.AssetInput) {
			a.Symbol, a.Price, a.Currency = "", 5_000_000, "USD"
		}},
	} {
		a := held
		c.edit(&a)
		if err := s.ChangeAsset(t.Context(), alex, id, a); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	wantErr(t, s.ChangeAsset(t.Context(), sam, id, held), model.ErrNotFound)
	equal(t, rows(t, s.db, `SELECT symbol, currency, units, counted_on FROM assets`), "EXWE.DEX EUR 200000000 2027-02-01\n")

	// A new name is still taken, and nothing kept for the holding goes.
	renamed := held
	renamed.Name, renamed.SetOn = "Renamed", "2027-03-01"
	must(t, s.ChangeAsset(t.Context(), alex, id, renamed))
	equal(t, rows(t, s.db, movesAndCloses), "1 1\n")
	renamed.Symbol, renamed.Price = "", 5_000_000
	must(t, s.ChangeAsset(t.Context(), alex, id, renamed))
	equal(t, rows(t, s.db, movesAndCloses), "1 0\n")
}

func TestAnotherTickerOrCurrencyDropsTheClosesAndWhenTheyWereAsked(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	held := model.AssetInput{Kind: model.AssetShares, Name: "Fund", Symbol: "EXWE.DEX", Currency: "EUR", Counted: 2e8, SetOn: "2027-02-01"}
	id := get[string](t)(s.AddAsset(t.Context(), alex, held))
	_, err := s.db.ExecContext(t.Context(), `INSERT INTO closes (asset, day, price) VALUES (?, '2027-01-04', 1)`, id)
	must(t, err)
	_, err = s.db.ExecContext(t.Context(), `UPDATE assets SET closes_asked = 1, weekly_at = 2, monthly_at = 3`)
	must(t, err)
	const state = `SELECT (SELECT count(*) FROM closes), closes_asked, weekly_at, monthly_at FROM assets`
	held.Counted = 3e8
	must(t, s.ChangeAsset(t.Context(), alex, id, held))
	equal(t, rows(t, s.db, state), "1 1 2 3\n")
	held.Symbol = "EXEM.DEX"
	must(t, s.ChangeAsset(t.Context(), alex, id, held))
	equal(t, rows(t, s.db, state), "0 0 0 0\n")

	_, err = s.db.ExecContext(t.Context(), `INSERT INTO closes (asset, day, price) VALUES (?, '2027-01-04', 1)`, id)
	must(t, err)
	_, err = s.db.ExecContext(t.Context(), `UPDATE assets SET closes_asked = 1, weekly_at = 2, monthly_at = 3`)
	must(t, err)
	held.Currency = "USD"
	must(t, s.ChangeAsset(t.Context(), alex, id, held))
	equal(t, rows(t, s.db, state), "0 0 0 0\n")
}

func TestRemovingAHoldingOrItsOwnerTakesItsMovesAndCloses(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	one := get[string](t)(s.AddAsset(t.Context(), alex, typed("Fund")))
	moved(t, s, one)
	moved(t, s, get[string](t)(s.AddAsset(t.Context(), sam, typed("Fund"))))
	must(t, s.RemoveAsset(t.Context(), alex, one))
	equal(t, rows(t, s.db, movesAndCloses), "1 1\n")
	must(t, s.RemovePerson(t.Context(), sam.ID))
	equal(t, rows(t, s.db, movesAndCloses), "0 0\n")
}
