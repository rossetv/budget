package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// beforeOwners is a database as the version before accounts had owners left it, with the given statements run.
func beforeOwners(t *testing.T, statements ...string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, databaseFile)
	must(t, private(path))
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	must(t, err)
	must(t, (&Store{dir: dir, db: old}).migrate(t.Context(), versions[:11]))
	for _, q := range statements {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	must(t, old.Close())
	return dir
}

// rows writes out what a query finds, one line a row.
func rows(t *testing.T, db *sql.DB, query string) string {
	t.Helper()
	found, err := db.Query(query)
	must(t, err)
	defer func() { _ = found.Close() }()
	columns, err := found.Columns()
	must(t, err)
	var all strings.Builder
	for found.Next() {
		values := make([]any, len(columns))
		into := make([]any, len(columns))
		for i := range values {
			into[i] = &values[i]
		}
		must(t, found.Scan(into...))
		fmt.Fprintln(&all, values...)
	}
	must(t, found.Err())
	return all.String()
}

const oldEntry = `INSERT INTO entries (account, key, reference, status, credit, amount, currency, kind, booking_date, transaction_date, value_date,
	creditor_name, creditor_iban, creditor_other, debtor_name, debtor_iban, debtor_other, card_last4, card_network, text, exchange)
	VALUES ('%s', '%s', 'r', '%s', 0, 500, 'EUR', 'card', '2026-03-01', '', '', 'Corner Shop', '', '', '', '', '', '', '', '[]', 'null')`

func TestGivingAccountsOwnersChangesNothingAlreadyThere(t *testing.T) {
	t.Parallel()
	dir := beforeOwners(t,
		`INSERT INTO people (admin, name, email, look_back, colour) VALUES (1, 'Alex', 'alex@example.test', 'all', 0), (0, 'Jamie', 'jamie@example.test', 'all', 1)`,
		`DELETE FROM people WHERE name = 'Jamie'`,
		`INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency, counts, ticks, last_read, balance_read, balance, booked) VALUES
			('counted', 'Alex', 'Current, EUR', 'current', '', '', 'EUR', 1, 1, 100, 100, 4200, 1),
			('never', 'Sam', 'Savings, EUR', 'savings', '', '', 'EUR', 0, 0, 100, 100, 0, 0),
			('once', 'Sam', 'Old, EUR', '', '', '', 'EUR', 0, 2, 90, 90, 700, 0)`,
		fmt.Sprintf(oldEntry, "counted", "a", "BOOK"),
		fmt.Sprintf(oldEntry, "once", "hold", "PDNG"),
		`INSERT INTO traces (account, key, reference, credit, amount, currency, booking_date, day, named, other) VALUES
			('never', 't', 'r', 1, 500, 'EUR', '2026-03-01', '2026-03-01', '', ''),
			('once', 'u', 'r', 0, 500, 'EUR', '2026-02-01', '2026-02-01', '', '')`,
		`INSERT INTO notes (account, key, text) VALUES ('counted', 'a', 'birthday'), ('once', 'hold', 'deposit')`,
		`INSERT INTO moves (account, key, other) VALUES ('once', 'u', 'a')`,
	)
	// The columns that were there: the step may add to accounts but must leave these as they are.
	kept := []string{
		`SELECT * FROM entries ORDER BY id`, `SELECT * FROM traces ORDER BY account, key`, `SELECT * FROM notes ORDER BY account, key`,
		`SELECT * FROM moves ORDER BY account, key`, `SELECT hash, holder, name, kind, currency, counts, ticks, last_read, balance, booked FROM accounts ORDER BY hash`,
	}
	old, err := sql.Open("sqlite", "file:"+filepath.Join(dir, databaseFile))
	must(t, err)
	var was []string
	for _, q := range kept {
		was = append(was, rows(t, old, q))
	}
	must(t, old.Close())

	s := open(t, dir)
	for i, q := range kept {
		equal(t, rows(t, s.db, q), was[i])
	}
	equal(t, rows(t, s.db, `SELECT hash, balance_read, catch_up, owner, traced_from, stopped FROM accounts ORDER BY hash`),
		"counted 100 0 <nil> <nil> <nil>\nnever 0 1 <nil> <nil> <nil>\nonce 0 1 <nil> <nil> <nil>\n")
}

func TestAccountsAlreadyThereTakeACardOrLoanKindFromTheirLabelOnly(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, currency, kind, want string }{
		{"Card, EUR, ending 1234", "EUR", "", "card"},
		{"Everyday, Card, EUR (2)", "EUR", "", "card"},
		{"Loan", "", "", "loan"},
		{"Home, Loan, ending 1234 (12)", "", "", "loan"},
		// The bank's own text said the word, in its own letter case, so the label added none.
		{"CARD, EUR, ending 1234", "EUR", "", "card"},
		{"card, EUR", "EUR", "", "card"},
		{"LOAN, EUR (2)", "EUR", "", "loan"},
		{"Card, Current, EUR", "EUR", "current", "current"},
		{"Card, Cash, EUR", "EUR", "", ""},
		{"Car loan, EUR", "EUR", "", ""},
		{"Card (spare), EUR", "EUR", "", ""},
		{"Everyday, card, EUR", "EUR", "", ""},
	}
	var statements []string
	for i, c := range cases {
		statements = append(statements, fmt.Sprintf(`INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency)
			VALUES ('%02d', 'Alex', '%s', '%s', '', '', '%s')`, i, c.name, c.kind, c.currency))
	}
	s := open(t, beforeOwners(t, statements...))
	for i, c := range cases {
		var got string
		must(t, s.db.QueryRow(`SELECT kind FROM accounts WHERE hash = ?`, fmt.Sprintf("%02d", i)).Scan(&got))
		if got != c.want {
			t.Errorf("%q is %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRemovingAPersonTakesWhatIsTheirsAndLeavesTheirAccounts(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	for _, q := range []string{
		`INSERT INTO people (id, admin, name, email, look_back, colour) VALUES (1, 1, 'Alex', 'alex@example.test', 'all', 0), (2, 0, 'Sam', 'sam@example.test', 'all', 1)`,
		`INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency, owner) VALUES ('h', 'Sam', 'Main', 'current', '', '', 'EUR', 2)`,
		`INSERT INTO account_viewers (account, person) VALUES ('h', 2)`,
		`INSERT INTO assets (id, owner, kind, name, currency, set_on, created) VALUES ('a', 2, 'cash', 'Jar', 'EUR', '2026-03-01', 1), ('b', 1, 'cash', 'Tin', 'EUR', '2026-03-01', 1)`,
		`INSERT INTO asset_viewers (asset, person) VALUES ('a', 1), ('b', 2)`,
		`INSERT INTO plan_lines (id, person, incoming, name, amount, currency, varies, every, monthday, by_hand, created, place) VALUES ('l', 2, 0, 'Rent', 100, 'EUR', 0, 'month', 1, 0, 1, 1)`,
		`INSERT INTO plan_ticks (line, due, paid) VALUES ('l', '2026-03-01', 1)`,
		`INSERT INTO plan_viewers (owner, person) VALUES (2, 1), (1, 2)`,
		`DELETE FROM people WHERE id = 2`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	equal(t, rows(t, s.db, `SELECT hash, owner FROM accounts`), "h <nil>\n")
	equal(t, rows(t, s.db, `SELECT id FROM assets`), "b\n")
	for _, table := range []string{"account_viewers", "asset_viewers", "plan_lines", "plan_ticks", "plan_viewers"} {
		equal(t, rows(t, s.db, `SELECT * FROM `+table), "")
	}
}

func TestAPlanLineHoldsOnlyTheDayItsRhythmNeeds(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	_, err := s.db.Exec(`INSERT INTO people (id, admin, name, email, look_back, colour) VALUES (1, 1, 'Alex', 'alex@example.test', 'all', 0)`)
	must(t, err)
	needs := map[string]string{
		"week": "weekday", "2weeks": "start", "4weeks": "start", "month": "monthday", "3months": "start", "year": "start", "once": "start",
	}
	for every, needed := range needs {
		// Every mix of the three fields: only the one the rhythm needs may be taken.
		for mix := range 8 {
			values := []any{nil, nil, nil}
			var set []string
			for i, f := range []string{"weekday", "monthday", "start"} {
				if mix&(1<<i) != 0 {
					values[i], set = []any{1, 1, "2026-03-01"}[i], append(set, f)
				}
			}
			_, err := s.db.Exec(`INSERT INTO plan_lines (id, person, incoming, name, amount, currency, varies, every, weekday, monthday, start, created, place)
				VALUES (?, 1, 0, 'Rent', 100, 'EUR', 0, ?, ?, ?, ?, 1, 1)`, append([]any{fmt.Sprint(every, mix), every}, values...)...)
			if fits := strings.Join(set, " ") == needed; (err == nil) != fits {
				t.Errorf("a %s line with %v set: %v", every, set, err)
			}
		}
	}
}
