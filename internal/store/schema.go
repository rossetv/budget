package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// versions holds the statements that lead from each schema version to the next. A published one
// is never edited: a change to the schema is a new one at the end.
var versions = []string{`
CREATE TABLE installation (
	id           INTEGER PRIMARY KEY CHECK (id = 1),
	time_zone    TEXT NOT NULL DEFAULT '',
	bank_country TEXT NOT NULL DEFAULT '',
	bank_name    TEXT NOT NULL DEFAULT '',
	main         TEXT NOT NULL DEFAULT ''
) STRICT;
INSERT INTO installation (id) VALUES (1);

-- Times are microseconds since 1970, and 0 when there is none.
CREATE TABLE sync (
	id           INTEGER PRIMARY KEY CHECK (id = 1),
	last_success INTEGER NOT NULL DEFAULT 0,
	last_try     INTEGER NOT NULL DEFAULT 0,
	next_try     INTEGER NOT NULL DEFAULT 0,
	failures     INTEGER NOT NULL DEFAULT 0,
	ended        INTEGER NOT NULL DEFAULT 0,
	balance      INTEGER NOT NULL DEFAULT 0
) STRICT;
INSERT INTO sync (id) VALUES (1);

-- AUTOINCREMENT is what keeps a removed person's id from being given again.
CREATE TABLE people (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	admin           INTEGER NOT NULL DEFAULT 0 CHECK (admin IN (0, 1)),
	name            TEXT NOT NULL,
	email           TEXT NOT NULL UNIQUE CHECK (email <> ''),
	look_back       TEXT NOT NULL CHECK (look_back IN ('week', '1m', '3m', '12m', 'all')),
	colour          INTEGER NOT NULL UNIQUE,
	picture         BLOB,
	picture_version TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE UNIQUE INDEX one_admin ON people (admin) WHERE admin = 1;

-- Only what belongs to a member. The rest is the admin's.
CREATE TABLE ways (
	kind   TEXT NOT NULL,
	last4  TEXT NOT NULL,
	person INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
	PRIMARY KEY (kind, last4),
	CHECK (kind = 'card' AND last4 GLOB '[0-9][0-9][0-9][0-9]' OR kind IN ('debit', 'transfer') AND last4 = '')
) STRICT;

CREATE TABLE entries (
	id               INTEGER PRIMARY KEY,
	account          TEXT NOT NULL,
	reference        TEXT NOT NULL,
	status           TEXT NOT NULL,
	credit           INTEGER NOT NULL,
	amount           INTEGER NOT NULL CHECK (amount >= 0),
	currency         TEXT NOT NULL,
	code             TEXT NOT NULL,
	booking_date     TEXT NOT NULL,
	value_date       TEXT NOT NULL,
	creditor_name    TEXT NOT NULL,
	creditor_iban    TEXT NOT NULL,
	creditor_other   TEXT NOT NULL,
	debtor_name      TEXT NOT NULL,
	debtor_iban      TEXT NOT NULL,
	debtor_other     TEXT NOT NULL,
	card_last4       TEXT NOT NULL,
	card_network     TEXT NOT NULL,
	text             TEXT NOT NULL, -- a JSON list
	exchange         TEXT NOT NULL, -- JSON, null without one
	raw              BLOB,
	-- Without a reference a booked entry would be stored again at each read.
	CHECK (status <> 'BOOK' OR reference <> '')
) STRICT;
CREATE UNIQUE INDEX entry_key ON entries (account, reference) WHERE reference <> '';

-- Entries of the accounts that are not shown: no shop, name or text.
CREATE TABLE traces (
	account      TEXT NOT NULL,
	reference    TEXT NOT NULL,
	credit       INTEGER NOT NULL,
	amount       INTEGER NOT NULL,
	currency     TEXT NOT NULL,
	booking_date TEXT NOT NULL,
	PRIMARY KEY (account, reference)
) STRICT;
`}

var errNewer = errors.New("the database was written by a newer version of the app")

// migrate brings the database to the last version, or leaves it as it was.
func (s *Store) migrate(ctx context.Context, versions []string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var have int
		if err := tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&have); err != nil {
			return err
		}
		if have > len(versions) {
			return errNewer
		}
		for i := have; i < len(versions); i++ {
			if _, err := tx.ExecContext(ctx, versions[i]); err != nil {
				return fmt.Errorf("schema version %d: %w", i+1, err)
			}
		}
		if have == len(versions) {
			return nil
		}
		_, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, len(versions)))
		return err
	})
}
