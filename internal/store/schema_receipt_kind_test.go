package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigratingToReceiptKindsTellsStoredPDFsFromPhotos(t *testing.T) {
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
		`INSERT INTO receipts (account, key, image, version) VALUES
			('hash-main', 'pdf', x'255044462d312e340a', 'v1'),
			('hash-main', 'photo', x'ffd8ffe0', 'v2'),
			('hash-main', 'other', x'0102', 'v3')`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	must(t, old.Close())

	s := open(t, dir)
	rows, err := s.db.Query(`SELECT key, kind FROM receipts ORDER BY key`)
	must(t, err)
	defer func() { _ = rows.Close() }()
	got := map[string]string{}
	for rows.Next() {
		var k, kind string
		must(t, rows.Scan(&k, &kind))
		got[k] = kind
	}
	equal(t, got, map[string]string{"pdf": "pdf", "photo": "photo", "other": ""})
}
