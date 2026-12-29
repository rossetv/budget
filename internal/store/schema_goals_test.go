package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// The tables that held rows before goals came, to be found as they were after it.
var beforeGoalsTables = []string{
	`SELECT * FROM people ORDER BY id`, `SELECT hash, holder, name, kind, iban, other_id, currency, counts, ticks, last_read, balance_read, balance, booked,
		owner, catch_up, traced_from, stopped, given_name, icon, full_refused, shown_balance, shown_booked, shown_read FROM accounts ORDER BY hash`, `SELECT * FROM exclusions ORDER BY account, key`,
	`SELECT * FROM categories ORDER BY id`, `SELECT id, account, reference, amount, day, excluded FROM parked ORDER BY id`,
}

const goalRows = `
INSERT INTO people (admin, name, email, look_back, colour) VALUES (1, 'Alex', 'alex@example.test', 'all', 0), (0, 'Jamie', 'jamie@example.test', 'all', 1);
INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency) VALUES ('counted', 'Alex', 'Current, EUR', 'current', '', '', 'EUR');
INSERT INTO exclusions (account, key, excluded) VALUES ('counted', 'a', 1);
INSERT INTO parked (account, reference, merchant, content, credit, currency, amount, day, has_category, parked_at, excluded)
	VALUES ('counted', 'r', 'corner shop', '', 0, 'EUR', 500, '2026-03-01', 0, 1, 1);`

func TestSchemaGoalsLeavesWhatWasThere(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, databaseFile)
	must(t, private(path))
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	must(t, err)
	must(t, (&Store{dir: dir, db: old}).migrate(t.Context(), versions[:14]))
	_, err = old.Exec(goalRows)
	must(t, err)
	var was []string
	for _, q := range beforeGoalsTables {
		was = append(was, rows(t, old, q))
	}
	must(t, old.Close())

	db := open(t, dir).db
	if got := rows(t, db, `SELECT count(*) FROM goals`); got != "0\n" {
		t.Fatalf("goals holds %q", got)
	}
	for i, q := range beforeGoalsTables {
		if got := rows(t, db, q); got != was[i] {
			t.Errorf("%s gave\n%swas\n%s", q, got, was[i])
		}
	}
}

// goalsDB is a database with two people, a category, two goals and money in the first.
func goalsDB(t *testing.T) *sql.DB {
	t.Helper()
	db := open(t, t.TempDir()).db
	_, err := db.Exec(goalRows + `
INSERT INTO goals (name, price, currency, category, added) VALUES ('Desk', 20000, 'EUR', 1, 1), ('Tent', 9000, 'EUR', NULL, 2);
INSERT INTO goal_owners (goal, person) VALUES (1, 2);
INSERT INTO goal_moves (goal, day, kind, amount, person, person_name) VALUES (1, '2026-03-02', 'put-in', 500, 2, 'Jamie');
INSERT INTO goal_tokens (person, token, at, kind, asked, goal) VALUES (1, 'once', 1, 'put-in', 'a', 1);
INSERT INTO goal_moves (goal, day, kind, amount, first_day, last_day) VALUES
	(1, '2026-03-02', 'saved', 100, '2026-03-02', '2026-03-08'), (1, '2026-03-09', 'saved', 100, '2026-03-09', '2026-03-15');
INSERT INTO goal_purchases (goal, account, key) VALUES (1, 'counted', 'a');`)
	must(t, err)
	return db
}

func TestSchemaGoalMoneyOutlivesThePersonAndTheCategory(t *testing.T) {
	t.Parallel()
	db := goalsDB(t)
	_, err := db.Exec(`DELETE FROM people WHERE id = 2; DELETE FROM categories WHERE id = 1`)
	must(t, err)
	if got := rows(t, db, `SELECT person, person_name, amount FROM goal_moves WHERE kind = 'put-in'`); got != "<nil> Jamie 500\n" {
		t.Errorf("the move became %q", got)
	}
	if got := rows(t, db, `SELECT * FROM goal_owners`); got != "" {
		t.Errorf("the owner stayed: %q", got)
	}
	if got := rows(t, db, `SELECT category FROM goals WHERE id = 1`); got != "<nil>\n" {
		t.Errorf("the category became %q", got)
	}
	if _, err := db.Exec(`DELETE FROM goals WHERE id = 1`); err == nil {
		t.Error("a goal with money was deleted")
	}
}

func TestSchemaGoalsRefuseBadRows(t *testing.T) {
	t.Parallel()
	db := goalsDB(t)
	for name, q := range map[string]string{
		"a purchase linked twice": `INSERT INTO goal_purchases (goal, account, key) VALUES (2, 'counted', 'a')`,
		"a second purchase":       `INSERT INTO goal_purchases (goal, account, key) VALUES (1, 'counted', 'b')`,
		"a token again":           `INSERT INTO goal_tokens (person, token, at) VALUES (1, 'once', 1)`,
		"a void token's goal":     `INSERT INTO goal_tokens (person, token, at, goal) VALUES (2, 'once', 1, 1)`,
		"a price of nothing":      `INSERT INTO goals (name, price, currency, added) VALUES ('Kite', 0, 'EUR', 3)`,
		"an unknown kind":         `INSERT INTO goal_moves (goal, day, kind, amount) VALUES (1, '2026-03-02', 'found', -1)`,
		"money taken out upwards": `INSERT INTO goal_moves (goal, day, kind, amount) VALUES (1, '2026-03-02', 'taken-out', 1)`,
		"saved without a period":  `INSERT INTO goal_moves (goal, day, kind, amount) VALUES (1, '2026-03-02', 'saved', 1)`,
		"a backwards period":      `INSERT INTO goal_periods (first_day, last_day) VALUES ('2026-03-08', '2026-03-02')`,
		"a rate below nothing":    `INSERT INTO goal_rates (goal, from_day, amount, every) VALUES (1, '2026-03-09', -1, 'week')`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
}
