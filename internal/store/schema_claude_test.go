package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigratingToClaudePicksKeepsEveryRowAndWidensTheSource(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, databaseFile)
	must(t, private(path))
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	must(t, err)
	before := &Store{dir: dir, db: old}
	must(t, before.migrate(t.Context(), versions[:9]))
	for _, q := range []string{
		`INSERT INTO connections (id, bank_country, bank_name, access_ends) VALUES (1, 'IE', 'Example Bank', 0)`,
		`INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency, counts, last_read, balance_read) VALUES ('hash-main', 'Alex Example', 'Main', 'current', 'IE00', '', 'EUR', 1, 1, 1)`,
		`INSERT INTO entry_categories (account, key, category, source, rule_id) VALUES ('hash-main', 'k1', 2, 'hand', NULL), ('hash-main', 'k2', 3, 'pin', NULL), ('hash-main', 'k3', 4, 'rule', 7)`,
		`INSERT INTO parked (account, reference, merchant, content, credit, currency, amount, day, has_category, category, note, image, excluded, source, rule_id, parked_at)
			VALUES ('hash-main', 'r1', 'm', 'c', 0, 'EUR', 100, '2026-03-01', 1, 2, 'a note', x'0102', 1, 'rule', 7, 1)`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	must(t, old.Close())

	s := open(t, dir)
	rows, err := s.db.Query(`SELECT key, category, source, rule_id FROM entry_categories ORDER BY key`)
	must(t, err)
	defer func() { _ = rows.Close() }()
	type row struct {
		Key      string
		Category int64
		Source   string
		Rule     sql.NullInt64
	}
	var got []row
	for rows.Next() {
		var r row
		must(t, rows.Scan(&r.Key, &r.Category, &r.Source, &r.Rule))
		got = append(got, r)
	}
	equal(t, got, []row{{"k1", 2, "hand", sql.NullInt64{}}, {"k2", 3, "pin", sql.NullInt64{}}, {"k3", 4, "rule", sql.NullInt64{Int64: 7, Valid: true}}})

	var note, source string
	var image []byte
	var excluded, rule, category int64
	must(t, s.db.QueryRow(`SELECT note, r.image, excluded, source, rule_id, category FROM parked JOIN receipts AS r ON r.parked = parked.id`).Scan(&note, &image, &excluded, &source, &rule, &category))
	equal(t, []any{note, string(image), excluded, source, rule, category}, []any{"a note", "\x01\x02", int64(1), "rule", int64(7), int64(2)})

	for _, q := range []string{
		`INSERT INTO entry_categories (account, key, category, source) VALUES ('hash-main', 'k4', 2, 'claude')`,
		`INSERT INTO parked (account, reference, merchant, content, credit, currency, amount, day, has_category, source, parked_at)
			VALUES ('hash-main', 'r2', 'm', 'c', 0, 'EUR', 100, '2026-03-01', 1, 'claude', 1)`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatalf("claude refused: %v", err)
		}
	}
	if _, err := s.db.Exec(`INSERT INTO entry_categories (account, key, category, source) VALUES ('hash-main', 'k5', 2, 'robot')`); err == nil {
		t.Fatal("a source other than the four was accepted in entry_categories")
	}
	if _, err := s.db.Exec(`INSERT INTO parked (account, reference, merchant, content, credit, currency, amount, day, has_category, source, parked_at)
		VALUES ('hash-main', 'r3', 'm', 'c', 0, 'EUR', 100, '2026-03-01', 1, 'robot', 1)`); err == nil {
		t.Fatal("a source other than the four was accepted in parked")
	}
}
