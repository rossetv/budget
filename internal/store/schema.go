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
`, `
-- An account belongs to one person, and a null owner is the admin, who can never be removed. catch_up asks
-- the next read for the whole history again, which accounts that did not count have never had saved.
ALTER TABLE accounts ADD COLUMN owner INTEGER REFERENCES people (id) ON DELETE SET NULL;
ALTER TABLE accounts ADD COLUMN catch_up INTEGER NOT NULL DEFAULT 0;
-- traced_from is the first day an account may be given traces for, null for no limit. stopped is the highest
-- id of its booked entries when it last stopped counting, null if it never did: those up to it have met the rules.
ALTER TABLE accounts ADD COLUMN traced_from TEXT;
ALTER TABLE accounts ADD COLUMN stopped INTEGER;
-- balance_read 0 is an unknown balance: none was asked for while an account did not count.
UPDATE accounts SET balance_read = 0, catch_up = 1 WHERE counts = 0;

-- Banks give cards and loans no kind until now. It is read from the word the label puts before the
-- currency and the last digits, so that one a person named "Card" at a bank that gives it a type stays what
-- it is. The label writes "Card" after the bank's text, or leaves it out when that whole text is the word in
-- any letter case.
WITH numbered AS (
	SELECT hash, currency, CASE
		WHEN name GLOB '* ([0-9])' THEN substr(name, 1, length(name) - 4)
		WHEN name GLOB '* ([0-9][0-9])' THEN substr(name, 1, length(name) - 5)
		ELSE name END AS n
	FROM accounts WHERE kind = ''),
ended AS (
	SELECT hash, currency, CASE WHEN n GLOB '*, ending ????' THEN substr(n, 1, length(n) - 13) ELSE n END AS n FROM numbered),
worded AS (
	SELECT hash, ', ' || CASE WHEN currency <> '' AND substr(n, -length(currency) - 2) = ', ' || currency
		THEN substr(n, 1, length(n) - length(currency) - 2) ELSE n END AS n FROM ended)
UPDATE accounts SET kind = CASE WHEN worded.n GLOB '*, Card' OR lower(worded.n) = ', card' THEN 'card' ELSE 'loan' END
	FROM worded WHERE accounts.hash = worded.hash AND (worded.n GLOB '*, Card' OR lower(worded.n) = ', card'
		OR worded.n GLOB '*, Loan' OR lower(worded.n) = ', loan');

-- Who else sees an account that does not count; the rows of one that counts mean nothing.
CREATE TABLE account_viewers (
	account TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	person  INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
	PRIMARY KEY (account, person)
) STRICT;

-- A thing kept by hand. units are in hundred-millionths of a share, price in millionths of the currency,
-- amount in minor units. created is when it was added, or its shares were given another symbol or currency. first_*
-- is what its own look gave on that day, before the first daily round after it: nobody else's holding is shown it.
CREATE TABLE assets (
	id       TEXT PRIMARY KEY,
	owner    INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
	kind     TEXT NOT NULL CHECK (kind IN ('shares', 'cash', 'other')),
	name     TEXT NOT NULL,
	symbol   TEXT,
	exchange TEXT,
	currency TEXT NOT NULL,
	units    INTEGER,
	price    INTEGER,
	amount   INTEGER,
	set_on   TEXT NOT NULL,
	created  INTEGER NOT NULL,
	first_asked     INTEGER NOT NULL DEFAULT 0 CHECK (first_asked IN (0, 1)),
	first_listed_in TEXT,
	first_price     INTEGER,
	first_day       TEXT
) STRICT;
CREATE TABLE asset_viewers (
	asset  TEXT NOT NULL REFERENCES assets (id) ON DELETE CASCADE,
	person INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
	PRIMARY KEY (asset, person)
) STRICT;

-- What the daily round gave, which every holder sees. listed_in is the currency as the price source writes it, pence
-- (GBX) included; price is in millionths; answered_at is when the last round that gave a price began.
CREATE TABLE prices (
	symbol      TEXT PRIMARY KEY,
	name        TEXT NOT NULL DEFAULT '',
	exchange    TEXT NOT NULL DEFAULT '',
	listed_in   TEXT NOT NULL DEFAULT '',
	price       INTEGER,
	day         TEXT,
	asked_at    INTEGER,
	answered_at INTEGER
) STRICT;
CREATE TABLE price_lookups (
	day       TEXT PRIMARY KEY,
	by_people INTEGER NOT NULL DEFAULT 0,
	by_loop   INTEGER NOT NULL DEFAULT 0
) STRICT;

-- account is the account's stable id and no foreign key, so that a bank linked again finds its lines.
-- weekday counts from Monday as 1, monthday 31 is the last day, and words are the bank's own for the payment.
CREATE TABLE plan_lines (
	id       TEXT PRIMARY KEY,
	person   INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
	incoming INTEGER NOT NULL CHECK (incoming IN (0, 1)),
	name     TEXT NOT NULL,
	amount   INTEGER NOT NULL,
	currency TEXT NOT NULL,
	varies   INTEGER NOT NULL CHECK (varies IN (0, 1)),
	every    TEXT NOT NULL CHECK (every IN ('week', '2weeks', '4weeks', 'month', '3months', 'year', 'once')),
	weekday  INTEGER CHECK (weekday BETWEEN 1 AND 7),
	monthday INTEGER CHECK (monthday BETWEEN 1 AND 31),
	start    TEXT,
	section  TEXT NOT NULL DEFAULT '',
	grp      TEXT NOT NULL DEFAULT '',
	account  TEXT NOT NULL DEFAULT '',
	by_hand  INTEGER NOT NULL DEFAULT 0 CHECK (by_hand IN (0, 1)),
	words    TEXT NOT NULL DEFAULT '',
	created  INTEGER NOT NULL,
	-- When it last changed in when it falls due or where its payments are looked for, or NULL: no day before is late.
	changed  INTEGER,
	place    INTEGER NOT NULL,
	CHECK (CASE every
		WHEN 'week' THEN weekday IS NOT NULL AND monthday IS NULL AND start IS NULL
		WHEN 'month' THEN weekday IS NULL AND monthday IS NOT NULL AND start IS NULL
		ELSE weekday IS NULL AND monthday IS NULL AND start IS NOT NULL END)
) STRICT;
CREATE TABLE plan_viewers (
	owner  INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
	person INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
	PRIMARY KEY (owner, person)
) STRICT;
CREATE TABLE plan_ticks (
	line   TEXT NOT NULL REFERENCES plan_lines (id) ON DELETE CASCADE,
	due    TEXT NOT NULL,
	paid   INTEGER NOT NULL CHECK (paid IN (0, 1)),
	amount INTEGER,
	-- The currency the amount was given in: the line's may change afterwards.
	currency TEXT NOT NULL DEFAULT '',
	-- The account of the payment the amount was picked from, which not everyone shown the plan may see.
	account TEXT NOT NULL DEFAULT '',
	-- That payment's day, for the same reason: a look-back may end after it.
	day TEXT NOT NULL DEFAULT '',
	-- The line's words before this tick taught it others, and those: both NULL for one that taught none.
	was    TEXT,
	taught TEXT,
	-- The due day it was first for, or NULL while that is due: it goes back there when the line's days do.
	said   TEXT,
	PRIMARY KEY (line, due)
) STRICT;
`, `
ALTER TABLE accounts ADD COLUMN given_name TEXT NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN icon TEXT NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN full_refused INTEGER NOT NULL DEFAULT 0;
-- The newest balance the bank gave, with entries or without; shown_read 0 is unknown.
ALTER TABLE accounts ADD COLUMN shown_balance INTEGER NOT NULL DEFAULT 0;
ALTER TABLE accounts ADD COLUMN shown_booked INTEGER NOT NULL DEFAULT 0;
ALTER TABLE accounts ADD COLUMN shown_read INTEGER NOT NULL DEFAULT 0;
UPDATE accounts SET shown_balance = balance, shown_booked = booked, shown_read = balance_read;

-- By digits, not by way, so that a name outlasts the card changing hands.
CREATE TABLE card_names (
	last4 TEXT PRIMARY KEY CHECK (last4 GLOB '[0-9][0-9][0-9][0-9]'),
	name  TEXT NOT NULL
) STRICT;
`, `
-- counted_on is the day units, the count a person typed, was true: '' for what is not shares. The count there
-- already is taken as true on the day of the upgrade.
ALTER TABLE assets ADD COLUMN counted_on TEXT NOT NULL DEFAULT '';
UPDATE assets SET counted_on = date('now') WHERE kind = 'shares';
ALTER TABLE assets ADD COLUMN closes_asked INTEGER NOT NULL DEFAULT 0;
ALTER TABLE assets ADD COLUMN weekly_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE assets ADD COLUMN monthly_at INTEGER NOT NULL DEFAULT 0;

-- Purchases and sales of shares, apart from the typed count. units, price and fee are as in assets.
CREATE TABLE share_moves (
	id      TEXT PRIMARY KEY,
	asset   TEXT NOT NULL REFERENCES assets (id) ON DELETE CASCADE,
	kind    TEXT NOT NULL CHECK (kind IN ('buy', 'sell')),
	day     TEXT NOT NULL,
	units   INTEGER NOT NULL,
	price   INTEGER NOT NULL,
	fee     INTEGER NOT NULL,
	created INTEGER NOT NULL
) STRICT;
CREATE INDEX share_moves_of_asset ON share_moves (asset, day);
-- One holding's own closing prices: price is in millionths of its currency.
CREATE TABLE closes (
	asset TEXT NOT NULL REFERENCES assets (id) ON DELETE CASCADE,
	day   TEXT NOT NULL,
	price INTEGER NOT NULL,
	PRIMARY KEY (asset, day)
) STRICT;
`, `
-- Things the household saves up for. A goal is never deleted: removed is the day it was taken off. target,
-- bought and removed are days, empty for none.
CREATE TABLE goals (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	name     TEXT NOT NULL CHECK (name <> ''),
	price    INTEGER NOT NULL CHECK (price > 0),
	currency TEXT NOT NULL CHECK (currency <> ''),
	target   TEXT NOT NULL DEFAULT '',
	category INTEGER REFERENCES categories (id) ON DELETE SET NULL,
	note     TEXT NOT NULL DEFAULT '',
	added    INTEGER NOT NULL,
	bought   TEXT NOT NULL DEFAULT '',
	removed  TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE TABLE goal_owners (
	goal   INTEGER NOT NULL REFERENCES goals (id) ON DELETE CASCADE,
	person INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
	PRIMARY KEY (goal, person)
) STRICT;

-- The money of goals, only ever added to: what a goal holds is the sum. Nothing may delete a row, so no key
-- cascades. person_name outlives the person. A saved or leftover row names the period it came from.
CREATE TABLE goal_moves (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	goal        INTEGER NOT NULL REFERENCES goals (id),
	day         TEXT NOT NULL CHECK (day <> ''),
	kind        TEXT NOT NULL CHECK (kind IN ('saved', 'put-in', 'leftover', 'taken-out', 'released', 'returned')),
	amount      INTEGER NOT NULL,
	person      INTEGER REFERENCES people (id) ON DELETE SET NULL,
	person_name TEXT NOT NULL DEFAULT '',
	first_day   TEXT NOT NULL DEFAULT '',
	last_day    TEXT NOT NULL DEFAULT '',
	CHECK (CASE WHEN kind IN ('saved', 'put-in', 'leftover') THEN amount > 0 ELSE amount < 0 END),
	CHECK ((kind IN ('saved', 'leftover')) = (first_day <> '') AND (first_day = '') = (last_day = '') AND first_day <= last_day)
) STRICT;

-- What a goal saves each period from a day on, the latest row winning among those of one day. An amount of 0
-- is off, or paused where resume says what to go back to.
CREATE TABLE goal_rates (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	goal     INTEGER NOT NULL REFERENCES goals (id),
	from_day TEXT NOT NULL CHECK (from_day <> ''),
	amount   INTEGER NOT NULL CHECK (amount >= 0),
	resume   INTEGER NOT NULL DEFAULT 0 CHECK (resume >= 0 AND (resume = 0 OR amount = 0)),
	every    TEXT NOT NULL CHECK (every IN ('day', 'week', 'month'))
) STRICT;

-- What became of each save sent with a token of the person's own. It is held where goal names the goal it added or
-- changed, with the move and the rate it left, and has its kind and a digest of what was asked, which tells a copy of
-- it from another save; without a goal it is void, and saves nothing any more.
CREATE TABLE goal_tokens (
	person INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
	token  TEXT NOT NULL CHECK (token <> ''),
	at     INTEGER NOT NULL,
	kind   TEXT NOT NULL DEFAULT '',
	asked  TEXT NOT NULL DEFAULT '',
	goal   INTEGER REFERENCES goals (id),
	move   INTEGER REFERENCES goal_moves (id),
	rate   INTEGER REFERENCES goal_rates (id),
	PRIMARY KEY (person, token),
	CHECK (CASE WHEN goal IS NULL THEN kind = '' AND asked = '' AND move IS NULL AND rate IS NULL ELSE kind <> '' AND asked <> '' END)
) STRICT;

-- The periods whose saving is done with, whether or not anything was taken.
CREATE TABLE goal_periods (
	first_day TEXT PRIMARY KEY CHECK (first_day <> ''),
	last_day  TEXT NOT NULL CHECK (first_day <= last_day)
) STRICT;

-- The purchase a bought goal became, keyed like its exclusion, and carried with it while parked. left_out says
-- that the goal left it out, where it counted before, so that it counts again once the goal has another or none.
CREATE TABLE goal_purchases (
	goal     INTEGER PRIMARY KEY REFERENCES goals (id) ON DELETE CASCADE,
	account  TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	key      TEXT NOT NULL,
	left_out INTEGER NOT NULL DEFAULT 0 CHECK (left_out IN (0, 1)),
	UNIQUE (account, key)
) STRICT;
ALTER TABLE parked ADD COLUMN goal INTEGER REFERENCES goals (id) ON DELETE SET NULL;
ALTER TABLE parked ADD COLUMN goal_left_out INTEGER NOT NULL DEFAULT 0 CHECK (goal_left_out IN (0, 1));
`, `
-- A receipt is on a purchase (key) or waits with a parked hold. parked has no cascade, so that no receipt goes
-- with a parked row unless it is deleted by name. size and sent are of the file as it was sent.
CREATE TABLE receipts_new (
	-- seq orders them and never leaves the store: id is what people are shown, random so that it tells nothing
	-- of receipts they may not see, and below 2^53 so that the page can read it.
	seq      INTEGER PRIMARY KEY AUTOINCREMENT,
	id       INTEGER NOT NULL UNIQUE,
	account  TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	key      TEXT,
	parked   INTEGER REFERENCES parked (id),
	kind     TEXT NOT NULL CHECK (kind IN ('', 'photo', 'pdf')),
	name     TEXT NOT NULL,
	size     INTEGER NOT NULL,
	sent     TEXT NOT NULL DEFAULT '',
	added_at TEXT NOT NULL DEFAULT '',
	added_by INTEGER,
	via      TEXT NOT NULL DEFAULT '' CHECK (via IN ('', 'person', 'claude')),
	-- Last: SQLite walks a whole image to reach a column stored after it, and every page reads those.
	image    BLOB NOT NULL,
	CHECK ((key IS NULL) <> (parked IS NULL))
) STRICT;
INSERT INTO receipts_new (id, account, key, kind, name, image, size)
	SELECT 1 + abs(random() % 9007199254740991), account, key, kind, 'Receipt', image, length(image) FROM receipts ORDER BY account, key;
INSERT INTO receipts_new (id, account, parked, kind, name, image, size)
	SELECT 1 + abs(random() % 9007199254740991), account, id, CASE WHEN substr(image, 1, 2) = x'ffd8' THEN 'photo' WHEN substr(image, 1, 5) = x'255044462d' THEN 'pdf' ELSE '' END,
		'Receipt', image, length(image) FROM parked WHERE image IS NOT NULL ORDER BY id;
-- The old images go only if the new table holds as many, of as many bytes: else all of this is rolled back.
CREATE TABLE receipts_gate (ok INTEGER NOT NULL CHECK (ok = 1)) STRICT;
INSERT INTO receipts_gate SELECT
	(SELECT count(*) FROM receipts_new) = (SELECT count(*) FROM receipts) + (SELECT count(image) FROM parked)
	AND (SELECT total(length(image)) FROM receipts_new) = (SELECT total(length(image)) FROM receipts) + (SELECT total(length(image)) FROM parked);
DROP TABLE receipts_gate;
DROP TABLE receipts;
ALTER TABLE receipts_new RENAME TO receipts;
CREATE INDEX receipts_of_purchase ON receipts (account, key);
CREATE INDEX receipts_of_parked ON receipts (parked);
ALTER TABLE parked DROP COLUMN image;
ALTER TABLE parked DROP COLUMN version;
-- The booked entry, near in amount or alike in it, that gets what is parked if the hold's own does not come in time.
ALTER TABLE parked ADD COLUMN booked INTEGER REFERENCES entries (id) ON DELETE SET NULL;
-- What no purchase came for stays parked: these keep it out of the way of every read.
CREATE INDEX parked_by_age ON parked (account, parked_at);
CREATE INDEX parked_by_booked ON parked (booked);

-- A hold and the booked entries that arrived while it was listed and may be what it booked as. The hold has no foreign key: every read deletes it and writes it anew.
CREATE TABLE booked_pairs (
	account TEXT NOT NULL REFERENCES accounts (hash) ON DELETE CASCADE,
	key     TEXT NOT NULL,
	entry   INTEGER NOT NULL REFERENCES entries (id) ON DELETE CASCADE,
	PRIMARY KEY (account, key, entry)
) STRICT;
`, `
-- The sign of a card's booked balance that means money is owed, as learnt from how it moves: 0 while not known,
-- 1 or -1 after one move, which is not yet believed, and 2 or -2 once another has agreed.
ALTER TABLE accounts ADD COLUMN owed_sign INTEGER NOT NULL DEFAULT 0 CHECK (owed_sign BETWEEN -2 AND 2);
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
