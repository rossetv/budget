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
	set_up       INTEGER NOT NULL DEFAULT 0
) STRICT;
INSERT INTO installation (id) VALUES (1);

-- AUTOINCREMENT keeps the id of a disconnected bank from being given again.
-- Times are microseconds since 1970, and 0 when there is none.
CREATE TABLE connections (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	bank_country TEXT NOT NULL,
	bank_name    TEXT NOT NULL,
	access_ends  INTEGER NOT NULL,
	last_try     INTEGER NOT NULL DEFAULT 0,
	next_try     INTEGER NOT NULL DEFAULT 0,
	failures     INTEGER NOT NULL DEFAULT 0,
	ended        INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE accounts (
	hash         TEXT PRIMARY KEY,
	holder       TEXT NOT NULL,
	name         TEXT NOT NULL,
	kind         TEXT NOT NULL,
	iban         TEXT NOT NULL,
	other_id     TEXT NOT NULL,
	currency     TEXT NOT NULL,
	counts       INTEGER NOT NULL DEFAULT 0,
	ticks        INTEGER NOT NULL DEFAULT 0,
	last_read    INTEGER NOT NULL DEFAULT 0,
	balance_read INTEGER NOT NULL DEFAULT 0,
	balance      INTEGER NOT NULL DEFAULT 0,
	booked       INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Two approvals can reach one account.
CREATE TABLE reached (
	connection INTEGER NOT NULL REFERENCES connections (id) ON DELETE CASCADE,
	account    TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	state      TEXT NOT NULL,
	PRIMARY KEY (connection, account)
) STRICT;

-- AUTOINCREMENT is what keeps a removed person's id from being given again.
CREATE TABLE people (
	id              INTEGER PRIMARY KEY AUTOINCREMENT,
	admin           INTEGER NOT NULL DEFAULT 0 CHECK (admin IN (0, 1)),
	name            TEXT NOT NULL,
	email           TEXT NOT NULL UNIQUE CHECK (email <> ''),
	look_back       TEXT NOT NULL CHECK (look_back IN ('period', '1m', '3m', '12m', 'all')),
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
	CHECK (kind = 'card' AND last4 GLOB '[0-9][0-9][0-9][0-9]' OR kind IN ('debit', 'transfer', 'other') AND last4 = '')
) STRICT;

CREATE TABLE entries (
	id               INTEGER PRIMARY KEY,
	account          TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	key              TEXT NOT NULL,
	reference        TEXT NOT NULL,
	status           TEXT NOT NULL,
	credit           INTEGER NOT NULL,
	amount           INTEGER NOT NULL CHECK (amount >= 0),
	currency         TEXT NOT NULL,
	kind             TEXT NOT NULL,
	booking_date     TEXT NOT NULL CHECK (booking_date <> ''),
	transaction_date TEXT NOT NULL,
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
	UNIQUE (account, key)
) STRICT;

-- Entries read while their account was left out: no shop, name, text or account number.
CREATE TABLE traces (
	account      TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	key          TEXT NOT NULL,
	reference    TEXT NOT NULL,
	credit       INTEGER NOT NULL,
	amount       INTEGER NOT NULL,
	currency     TEXT NOT NULL,
	booking_date TEXT NOT NULL,
	day          TEXT NOT NULL,
	named        TEXT NOT NULL,
	other        TEXT NOT NULL,
	PRIMARY KEY (account, key)
) STRICT;

CREATE TABLE budget (
	id       INTEGER PRIMARY KEY CHECK (id = 1),
	matched  INTEGER NOT NULL DEFAULT 1,
	pick     TEXT NOT NULL DEFAULT '',
	amount   INTEGER NOT NULL DEFAULT 0,
	currency TEXT NOT NULL DEFAULT '',
	every    TEXT NOT NULL DEFAULT '',
	day      INTEGER NOT NULL DEFAULT 0,
	CHECK (matched = 1 OR amount > 0 AND currency <> '' AND every IN ('day', 'week', 'month'))
) STRICT;
INSERT INTO budget (id) VALUES (1);

-- What was worked out from entries and must outlast them. The other account may be gone.
CREATE TABLE moves (
	account TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	key     TEXT NOT NULL,
	other   TEXT NOT NULL,
	PRIMARY KEY (account, key)
) STRICT;
CREATE TABLE periods (
	first    TEXT PRIMARY KEY,
	last     TEXT NOT NULL CHECK (last >= first),
	every    TEXT NOT NULL CHECK (every IN ('day', 'week', 'month')),
	day      INTEGER NOT NULL,
	budget   INTEGER, -- null without one
	currency TEXT NOT NULL,
	matched  INTEGER NOT NULL
) STRICT;
`, `
ALTER TABLE installation ADD COLUMN track_from TEXT NOT NULL DEFAULT '';
ALTER TABLE installation ADD COLUMN tracking_asked INTEGER NOT NULL DEFAULT 0;
UPDATE installation SET tracking_asked = set_up;
ALTER TABLE people ADD COLUMN currency TEXT NOT NULL DEFAULT '';

-- first is empty for the budget that holds from the beginning.
CREATE TABLE budgets (
	first    TEXT PRIMARY KEY,
	matched  INTEGER NOT NULL DEFAULT 1,
	pick     TEXT NOT NULL DEFAULT '',
	amount   INTEGER NOT NULL DEFAULT 0,
	currency TEXT NOT NULL DEFAULT '',
	every    TEXT NOT NULL DEFAULT '',
	day      INTEGER NOT NULL DEFAULT 0,
	CHECK (matched = 1 OR amount > 0 AND currency <> '' AND every IN ('day', 'week', 'month'))
) STRICT;
INSERT INTO budgets (first, matched, pick, amount, currency, every, day)
	SELECT coalesce((SELECT date(max(last), '+1 day') FROM periods), ''), matched, pick, amount, currency, every, day FROM budget;
DROP TABLE budget;

-- A day the source answered for without rates is in rate_days only.
CREATE TABLE rate_days (day TEXT PRIMARY KEY) STRICT;
CREATE TABLE rates (
	day      TEXT NOT NULL REFERENCES rate_days (day) ON DELETE CASCADE,
	currency TEXT NOT NULL,
	per_unit REAL NOT NULL,
	PRIMARY KEY (day, currency)
) STRICT;
`, `
-- The built-in categories keep their ids, so that a merchant category code still names its category after
-- a rename, and a removed one is never given again.
CREATE TABLE categories (
	id   INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (name <> ''),
	icon TEXT NOT NULL CHECK (icon <> '')
) STRICT;
INSERT INTO categories (id, name, icon) VALUES
	(1, 'Groceries', 'cart'),
	(2, 'Eating out', 'fork'),
	(3, 'Transport', 'bus'),
	(4, 'Shopping', 'bag'),
	(5, 'Bills & utilities', 'bolt'),
	(6, 'Entertainment', 'play'),
	(7, 'Health & beauty', 'heart'),
	(8, 'Travel', 'plane'),
	(9, 'Home', 'house'),
	(10, 'Cash', 'cash'),
	(11, 'Fees & charges', 'receipt'),
	(12, 'Other', 'tag');

-- A merchant's custom name, empty for the bank's own, and its default category.
CREATE TABLE merchants (
	merchant TEXT PRIMARY KEY,
	custom   TEXT NOT NULL DEFAULT '',
	category INTEGER REFERENCES categories (id) ON DELETE SET NULL
) STRICT;

-- A purchase's own category. A row with a null category says uncategorised; no row follows the merchant and
-- the bank's code.
CREATE TABLE entry_categories (
	account  TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	key      TEXT NOT NULL,
	category INTEGER REFERENCES categories (id) ON DELETE SET NULL,
	PRIMARY KEY (account, key)
) STRICT;

-- The bank's ISO 18245 merchant category code, which gives a purchase its category when nothing else does.
ALTER TABLE entries ADD COLUMN merchant_code TEXT NOT NULL DEFAULT '';
`, `
ALTER TABLE people ADD COLUMN time_zone TEXT NOT NULL DEFAULT '';
ALTER TABLE installation DROP COLUMN time_zone;
`, `
-- A purchase's note and receipt photo, keyed like its own category. The version is a short hash of the image.
CREATE TABLE notes (
	account TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	key     TEXT NOT NULL,
	text    TEXT NOT NULL,
	PRIMARY KEY (account, key)
) STRICT;
CREATE TABLE receipts (
	account TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	key     TEXT NOT NULL,
	image   BLOB NOT NULL,
	version TEXT NOT NULL,
	PRIMARY KEY (account, key)
) STRICT;
`, `
-- What a pending purchase that left the bank's list had, kept a while for the purchase it books as. The
-- category is the one it showed: its own where has_category, else its merchant's. Null note and image: none.
CREATE TABLE parked (
	id           INTEGER PRIMARY KEY,
	account      TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	reference    TEXT NOT NULL,
	merchant     TEXT NOT NULL,
	content      TEXT NOT NULL,
	credit       INTEGER NOT NULL,
	currency     TEXT NOT NULL,
	amount       INTEGER NOT NULL,
	day          TEXT NOT NULL,
	has_category INTEGER NOT NULL,
	category     INTEGER REFERENCES categories (id) ON DELETE SET NULL,
	note         TEXT,
	image        BLOB,
	version      TEXT,
	parked_at    INTEGER NOT NULL
) STRICT;
`, `
-- A person's choice to leave a purchase out of the figures (1) or put it in (0), keyed like its own category.
CREATE TABLE exclusions (
	account  TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	key      TEXT NOT NULL,
	excluded INTEGER NOT NULL CHECK (excluded IN (0, 1)),
	PRIMARY KEY (account, key)
) STRICT;

-- Money in has categories of its own: income marks them, and allowance the one a matched top-up takes.
ALTER TABLE categories ADD COLUMN income INTEGER NOT NULL DEFAULT 0;
ALTER TABLE categories ADD COLUMN allowance INTEGER NOT NULL DEFAULT 0;
-- A name already taken, whatever its case, gets the first free suffix: (income), (income 2), and so on.
WITH RECURSIVE pick (n, name) AS (
	SELECT 0, 'Budget allowance'
	UNION ALL SELECT n + 1, 'Budget allowance (income' || CASE WHEN n = 0 THEN '' ELSE ' ' || (n + 1) END || ')' FROM pick
		WHERE EXISTS (SELECT 1 FROM categories WHERE categories.name = pick.name COLLATE NOCASE))
INSERT INTO categories (name, icon, income, allowance)
	SELECT name, 'house', 1, 1 FROM pick WHERE NOT EXISTS (SELECT 1 FROM categories WHERE categories.name = pick.name COLLATE NOCASE) ORDER BY n LIMIT 1;
WITH RECURSIVE pick (n, name) AS (
	SELECT 0, 'Salary'
	UNION ALL SELECT n + 1, 'Salary (income' || CASE WHEN n = 0 THEN '' ELSE ' ' || (n + 1) END || ')' FROM pick
		WHERE EXISTS (SELECT 1 FROM categories WHERE categories.name = pick.name COLLATE NOCASE))
INSERT INTO categories (name, icon, income, allowance)
	SELECT name, 'cash', 1, 0 FROM pick WHERE NOT EXISTS (SELECT 1 FROM categories WHERE categories.name = pick.name COLLATE NOCASE) ORDER BY n LIMIT 1;
WITH RECURSIVE pick (n, name) AS (
	SELECT 0, 'Interest'
	UNION ALL SELECT n + 1, 'Interest (income' || CASE WHEN n = 0 THEN '' ELSE ' ' || (n + 1) END || ')' FROM pick
		WHERE EXISTS (SELECT 1 FROM categories WHERE categories.name = pick.name COLLATE NOCASE))
INSERT INTO categories (name, icon, income, allowance)
	SELECT name, 'star', 1, 0 FROM pick WHERE NOT EXISTS (SELECT 1 FROM categories WHERE categories.name = pick.name COLLATE NOCASE) ORDER BY n LIMIT 1;
WITH RECURSIVE pick (n, name) AS (
	SELECT 0, 'Gifts'
	UNION ALL SELECT n + 1, 'Gifts (income' || CASE WHEN n = 0 THEN '' ELSE ' ' || (n + 1) END || ')' FROM pick
		WHERE EXISTS (SELECT 1 FROM categories WHERE categories.name = pick.name COLLATE NOCASE))
INSERT INTO categories (name, icon, income, allowance)
	SELECT name, 'gift', 1, 0 FROM pick WHERE NOT EXISTS (SELECT 1 FROM categories WHERE categories.name = pick.name COLLATE NOCASE) ORDER BY n LIMIT 1;
WITH RECURSIVE pick (n, name) AS (
	SELECT 0, 'Other income'
	UNION ALL SELECT n + 1, 'Other income (income' || CASE WHEN n = 0 THEN '' ELSE ' ' || (n + 1) END || ')' FROM pick
		WHERE EXISTS (SELECT 1 FROM categories WHERE categories.name = pick.name COLLATE NOCASE))
INSERT INTO categories (name, icon, income, allowance)
	SELECT name, 'tag', 1, 0 FROM pick WHERE NOT EXISTS (SELECT 1 FROM categories WHERE categories.name = pick.name COLLATE NOCASE) ORDER BY n LIMIT 1;

-- A payer's default income category, apart from the shop default.
ALTER TABLE merchants ADD COLUMN income_category INTEGER REFERENCES categories (id) ON DELETE SET NULL;
ALTER TABLE parked ADD COLUMN excluded INTEGER;
`, `
-- A limit on one category's spending, per week (the budget period) or calendar month.
CREATE TABLE category_limits (
	category_id  INTEGER PRIMARY KEY REFERENCES categories (id) ON DELETE CASCADE,
	amount_minor INTEGER NOT NULL CHECK (amount_minor > 0),
	every        TEXT NOT NULL CHECK (every IN ('week', 'month'))
) STRICT;

-- Category rules, first in position wins. Position has no unique index so that a reorder can pass through
-- equal values. Key is the merchant key of contains; amount_minor is null exactly when band is any.
CREATE TABLE category_rules (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	position     INTEGER NOT NULL,
	contains     TEXT NOT NULL,
	key          TEXT NOT NULL,
	band         TEXT NOT NULL CHECK (band IN ('any', 'under', 'over')),
	amount_minor INTEGER CHECK ((band = 'any') = (amount_minor IS NULL)),
	category_id  INTEGER NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
	past         INTEGER NOT NULL CHECK (past IN (0, 1)),
	created_at   INTEGER NOT NULL
) STRICT;

-- Where a purchase's own category came from: a person's pick, a remembered merchant pin, or a rule. rule_id
-- is set only for a rule, and is not a foreign key: a deleted rule's id stays.
ALTER TABLE entry_categories ADD COLUMN source TEXT NOT NULL DEFAULT 'hand' CHECK (source IN ('hand', 'pin', 'rule'));
ALTER TABLE entry_categories ADD COLUMN rule_id INTEGER;
ALTER TABLE parked ADD COLUMN source TEXT NOT NULL DEFAULT 'hand' CHECK (source IN ('hand', 'pin', 'rule'));
ALTER TABLE parked ADD COLUMN rule_id INTEGER;

-- Regular payments a person has left out of the list, by stream id.
CREATE TABLE regular_left_out (
	stream TEXT PRIMARY KEY,
	at     INTEGER NOT NULL
) STRICT;

-- A phone or browser that takes alerts. kinds is a bitmask; server_key is the public key it subscribed with.
CREATE TABLE push_devices (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	person_id  INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
	endpoint   TEXT NOT NULL UNIQUE,
	p256dh     TEXT NOT NULL,
	auth       TEXT NOT NULL,
	kinds      INTEGER NOT NULL,
	server_key TEXT NOT NULL,
	created_at INTEGER NOT NULL
) STRICT;

-- An alert already sent, so that it is not sent twice; day is empty for the kinds sent once per subject.
CREATE TABLE sent_alerts (
	person_id INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
	kind      INTEGER NOT NULL,
	subject   TEXT NOT NULL,
	day       TEXT NOT NULL,
	PRIMARY KEY (person_id, kind, subject, day)
) STRICT;

-- The last IANA zone a device of the person sent, for alerts that need their local day.
ALTER TABLE people ADD COLUMN last_zone TEXT;
`, `
-- The key that names regular payments, made once. It lives here so that it travels with a backup.
CREATE TABLE stream_secret (
	id     INTEGER PRIMARY KEY CHECK (id = 1),
	secret BLOB NOT NULL CHECK (length(secret) = 32)
) STRICT;
`, `
-- A category Claude picked is told from a person's: source takes 'claude'. A CHECK cannot be widened in place,
-- so the column is swapped for a wider one.
ALTER TABLE entry_categories ADD COLUMN source_new TEXT NOT NULL DEFAULT 'hand' CHECK (source_new IN ('hand', 'pin', 'rule', 'claude'));
UPDATE entry_categories SET source_new = source;
ALTER TABLE entry_categories DROP COLUMN source;
ALTER TABLE entry_categories RENAME COLUMN source_new TO source;
ALTER TABLE parked ADD COLUMN source_new TEXT NOT NULL DEFAULT 'hand' CHECK (source_new IN ('hand', 'pin', 'rule', 'claude'));
UPDATE parked SET source_new = source;
ALTER TABLE parked DROP COLUMN source;
ALTER TABLE parked RENAME COLUMN source_new TO source;
`, `
-- A receipt's kind is told once, as it is saved, so reading the attachments never loads the images.
ALTER TABLE receipts ADD COLUMN kind TEXT NOT NULL DEFAULT '' CHECK (kind IN ('', 'photo', 'pdf'));
UPDATE receipts SET kind = CASE
	WHEN substr(image, 1, 2) = x'ffd8' THEN 'photo'
	WHEN substr(image, 1, 5) = x'255044462d' THEN 'pdf'
	ELSE '' END;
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
