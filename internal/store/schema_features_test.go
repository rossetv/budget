package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigratingKeepsEntryCategoriesAsHandPicks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, databaseFile)
	must(t, private(path))
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	must(t, err)
	before := &Store{dir: dir, db: old}
	must(t, before.migrate(t.Context(), versions[:len(versions)-1]))
	for _, q := range []string{
		`INSERT INTO connections (id, bank_country, bank_name, access_ends) VALUES (1, 'IE', 'Example Bank', 0)`,
		`INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency, counts, last_read, balance_read) VALUES ('hash-main', 'Alex Example', 'Main', 'current', 'IE00', '', 'EUR', 1, 1, 1)`,
		`INSERT INTO entry_categories (account, key, category) VALUES ('hash-main', 'k1', 2)`,
		`INSERT INTO parked (account, reference, merchant, content, credit, currency, amount, day, has_category, category, parked_at)
			VALUES ('hash-main', 'r1', 'm', 'c', 0, 'EUR', 100, '2026-03-01', 1, 2, 1)`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	must(t, old.Close())

	s := open(t, dir)
	for _, table := range []string{"entry_categories", "parked"} {
		var source string
		var rule sql.NullInt64
		must(t, s.db.QueryRow(`SELECT source, rule_id FROM `+table).Scan(&source, &rule))
		equal(t, source, "hand")
		equal(t, rule.Valid, false)
	}
}

func TestRemovingACategoryRemovesItsLimitAndRules(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	for _, q := range []string{
		`INSERT INTO category_limits (category_id, amount_minor, every) VALUES (2, 5000, 'week')`,
		`INSERT INTO category_rules (position, contains, key, band, category_id, past, created_at) VALUES (1, 'Bakery', 'bakery', 'any', 2, 0, 1)`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	must(t, s.RemoveCategory(t.Context(), 2))
	for _, table := range []string{"category_limits", "category_rules"} {
		var n int
		must(t, s.db.QueryRow(`SELECT count(*) FROM `+table).Scan(&n))
		equal(t, n, 0)
	}
}

func TestARuleHasAnAmountOnlyWithABand(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	for _, q := range []string{
		`INSERT INTO category_rules (position, contains, key, band, amount_minor, category_id, past, created_at) VALUES (1, 'a', 'a', 'any', 100, 2, 0, 1)`,
		`INSERT INTO category_rules (position, contains, key, band, category_id, past, created_at) VALUES (1, 'a', 'a', 'over', 2, 0, 1)`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Fatalf("accepted %s", q)
		}
	}
}
