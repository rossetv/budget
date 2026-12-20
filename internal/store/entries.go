package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const entryColumns = `account, key, reference, status, credit, amount, currency, kind, booking_date, transaction_date, value_date,
	creditor_name, creditor_iban, creditor_other, debtor_name, debtor_iban, debtor_other, card_last4, card_network, text, exchange, merchant_code`

func scanEntry(scan func(...any) error) (e model.Entry, err error) {
	var text, exchange []byte
	if err := scan(&e.Account, &e.Key, &e.Reference, &e.Status, &e.Credit, &e.Amount, &e.Currency, &e.Kind,
		&e.BookingDate, &e.TransactionDate, &e.ValueDate,
		&e.Creditor.Name, &e.Creditor.IBAN, &e.Creditor.OtherID, &e.Debtor.Name, &e.Debtor.IBAN, &e.Debtor.OtherID,
		&e.Card.Last4, &e.Card.Network, &text, &exchange, &e.MerchantCode); err != nil {
		return e, err
	}
	return e, errors.Join(json.Unmarshal(text, &e.Text), json.Unmarshal(exchange, &e.Exchange))
}

const traceColumns = `account, key, reference, credit, amount, currency, booking_date, day, named, other`

func scanTrace(scan func(...any) error) (t model.Trace, err error) {
	err = scan(&t.Account, &t.Key, &t.Reference, &t.Credit, &t.Amount, &t.Currency, &t.BookingDate, &t.Day, &t.Named, &t.Other)
	return t, err
}

// history gives the entries of the accounts in the figures, and the traces of all others, those that an
// earlier entry of theirs leaves included. Both are in the order of their days.
func history(ctx context.Context, tx *sql.Tx, accounts []model.Account) (entries []model.Entry, traces []model.Trace, err error) {
	inFigures := map[string]bool{}
	for _, a := range accounts {
		inFigures[a.Hash] = a.InFigures()
	}
	stored, err := list(ctx, tx, scanTrace, `SELECT `+traceColumns+` FROM traces`)
	if err != nil {
		return nil, nil, err
	}
	have := map[[2]string]bool{}
	for _, t := range stored {
		have[[2]string{t.Account, t.Key}] = true
		if !inFigures[t.Account] {
			traces = append(traces, t)
		}
	}
	all, err := list(ctx, tx, scanEntry, `SELECT `+entryColumns+` FROM entries ORDER BY booking_date, id`)
	if err != nil {
		return nil, nil, err
	}
	overrides, err := entryOverrides(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	for i := range all {
		if category, ok := overrides[[2]string{all[i].Account, all[i].Key}]; ok {
			all[i].Category = category
		}
	}
	holders := holdersOf(accounts)
	for _, e := range all {
		switch {
		case inFigures[e.Account]:
			entries = append(entries, e)
		case !have[[2]string{e.Account, e.Key}]:
			a := accounts[slices.IndexFunc(accounts, func(a model.Account) bool { return a.Hash == e.Account })]
			if t, ok := traceOf(e, a, holders); ok {
				traces = append(traces, t)
			}
		}
	}
	slices.SortFunc(traces, func(a, b model.Trace) int {
		return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.Account, b.Account), cmp.Compare(a.Key, b.Key))
	})
	return entries, traces, nil
}

func holdersOf(accounts []model.Account) []string {
	var names []string
	for _, a := range accounts {
		names = append(names, a.Holder)
	}
	return names
}

// traceOf keeps only an entry that can be one side of an own transfer.
func traceOf(e model.Entry, a model.Account, holders []string) (model.Trace, bool) {
	if !movable(e) {
		return model.Trace{}, false
	}
	other := a.OtherSide(e)
	named := model.NamedNobody
	if other.Name != "" {
		named = model.NamedSomeone
		if slices.ContainsFunc(holders, func(h string) bool { return model.SameName(h, other.Name) }) {
			named = model.NamedOwner
		}
	}
	return model.Trace{
		Account: e.Account, Key: e.Key, Reference: e.Reference, Credit: e.Credit, Amount: e.Amount, Currency: e.Currency,
		BookingDate: e.BookingDate, Day: e.Day(), Named: named, Other: model.MarkNumber(e.Account, other.Number()),
	}, true
}

func (s *Store) SaveRead(ctx context.Context, r model.Read) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		accounts, err := s.accountsOf(ctx, tx, r)
		if err != nil {
			return err
		}
		for _, read := range r.Accounts {
			a := accounts[slices.IndexFunc(accounts, func(a model.Account) bool { return a.Hash == read.Account })]
			if err := saveState(ctx, tx, r.Connection, a.Hash, read.State); err != nil {
				return err
			}
			if read.State != model.AccountOpen {
				continue
			}
			if err := saveAccountRead(ctx, tx, a, read, accounts, r.At); err != nil {
				return fmt.Errorf("save the entries: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE accounts SET last_read = ?1 WHERE hash = ?2`, toMicros(r.At), a.Hash); err != nil {
				return err
			}
			if read.NoBalance {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE accounts SET balance_read = ?1, balance = ?2, booked = ?3 WHERE hash = ?4`,
				toMicros(r.At), read.Amount, read.Booked, a.Hash); err != nil {
				return err
			}
		}
		return saveTry(ctx, tx, r.Connection, model.Try{LastTry: r.At})
	})
}

// accountsOf gives ErrNotShown when the read no longer fits what is stored.
func (s *Store) accountsOf(ctx context.Context, tx *sql.Tx, r model.Read) ([]model.Account, error) {
	sessions, err := s.sessions()
	if err != nil {
		return nil, err
	}
	all, err := connections(ctx, tx, sessions)
	if err != nil {
		return nil, err
	}
	accounts, err := accounts(ctx, tx, all, sessions)
	if err != nil {
		return nil, err
	}
	for _, read := range r.Accounts {
		i := slices.IndexFunc(accounts, func(a model.Account) bool { return a.Hash == read.Account })
		if i < 0 || accounts[i].Connection != r.Connection || accounts[i].Ticks != read.Ticks {
			return nil, model.ErrNotShown
		}
	}
	return accounts, nil
}

func saveAccountRead(ctx context.Context, tx *sql.Tx, a model.Account, read model.AccountRead, accounts []model.Account, at time.Time) error {
	for _, e := range read.Entries {
		if e.Account != a.Hash {
			return errors.New("an entry belongs to another account")
		}
		if e.BookingDate == "" {
			return errors.New("an entry has no day")
		}
	}
	var carried []categoryChoice
	remaining := map[string]*int64{}
	var pendingBefore []model.Entry
	if a.Counts {
		// A purchase's own category lasts while it does, including as a pending one books under a new key.
		pending, err := list(ctx, tx, scanEntry, `SELECT `+entryColumns+` FROM entries WHERE account = ? AND status <> ? ORDER BY id`,
			a.Hash, model.StatusBooked)
		if err != nil {
			return err
		}
		overrides, err := accountOverrides(ctx, tx, a.Hash)
		if err != nil {
			return err
		}
		attached, err := attachedKeys(ctx, tx, a.Hash)
		if err != nil {
			return err
		}
		pendingBefore = pending
		for _, e := range pending {
			category, ok := overrides[e.Key]
			if ok || attached[e.Key] {
				carried = append(carried, categoryChoice{entry: e, category: category, hasCategory: ok})
				delete(overrides, e.Key)
			}
		}
		remaining = overrides
		if _, err := tx.ExecContext(ctx, `DELETE FROM entry_categories WHERE account = ? AND key IN
			(SELECT key FROM entries WHERE account = ? AND status <> ?)`, a.Hash, a.Hash, model.StatusBooked); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM entries WHERE account = ? AND status <> ?`, a.Hash, model.StatusBooked); err != nil {
			return err
		}
	}
	stored, err := storedKeys(ctx, tx, a.Hash)
	if err != nil {
		return err
	}
	entries, renamed := assignKeys(read.Entries, stored)
	for old, key := range renamed {
		for _, table := range []string{"entries", "traces", "moves", "entry_categories", "notes", "receipts"} {
			if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET key = ? WHERE account = ? AND key = ?`, key, a.Hash, old); err != nil {
				return err
			}
		}
		if category, ok := remaining[old]; ok {
			delete(remaining, old)
			remaining[key] = category
		}
	}
	if a.Counts {
		if err := saveEntries(ctx, tx, entries); err != nil {
			return err
		}
		isNew := make(map[string]bool, len(entries))
		for _, e := range entries {
			isNew[e.Key] = true
		}
		for _, k := range stored {
			delete(isNew, k.key)
		}
		for _, key := range renamed {
			delete(isNew, key)
		}
		// A pending purchase sent again unchanged is still on the page, so it is no target for what another
		// purchase had; only its own things stay with it.
		for _, e := range entries {
			if isNew[e.Key] && slices.ContainsFunc(pendingBefore, func(p model.Entry) bool { return resent(p, e) }) {
				delete(isNew, e.Key)
			}
		}
		return carryCategories(ctx, tx, a.Hash, carried, entries, remaining, isNew, accounts, at)
	}
	return saveTraces(ctx, tx, a, entries, holdersOf(accounts))
}

// categoryChoice is a pending entry's own category, kept while the entry is read again.
type categoryChoice struct {
	entry    model.Entry
	category *int64 // nil for uncategorised
	// hasCategory is false for an entry that carries only a note or a receipt.
	hasCategory bool
}

// A loose match carries a purchase onto one the bank gives in another amount, text or day, as a booked tip
// does. It looks only at entries new in the read, never at one already stored, and at the same merchant.
const (
	looseDays  = 7
	looseShare = 30 // percent of the amount
	parkedDays = 14
)

// profile is what a loose match compares.
type profile struct {
	merchant string
	credit   bool
	currency string
	amount   model.Cents
	day      model.Date
}

func profileOf(e model.Entry, accounts []model.Account) profile {
	return profile{merchant: model.MerchantKey(model.MerchantOf(e, accounts)), credit: e.Credit, currency: e.Currency, amount: e.Amount, day: e.Day()}
}

// looseGap says how far target is from p, and whether it is near enough.
func (p profile) looseGap(target profile) (amount model.Cents, days int, ok bool) {
	amount = max(p.amount-target.amount, target.amount-p.amount)
	days = absDays(p.day.DaysTo(target.day))
	ok = p.merchant != "" && p.merchant == target.merchant && p.credit == target.credit &&
		p.currency == target.currency && days <= looseDays && amount*100 <= p.amount*looseShare
	return amount, days, ok
}

// carryCategories gives the pending entries' categories, notes and receipts to the entries of the new read
// they became. Two entries are the same purchase when they agree on everything the bank says about it and
// are within a week: a pending entry is keyed by its contents, and when it books the bank may give it a new
// day and key. Failing that, a purchase new in this read that is close in amount and day and of the same
// merchant takes them. What no entry takes is parked for a few days, since the bank may drop a hold before
// it books the purchase, and its reference may serve another purchase meanwhile.
func carryCategories(ctx context.Context, tx *sql.Tx, account string, carried []categoryChoice, entries []model.Entry, kept map[string]*int64,
	isNew map[string]bool, accounts []model.Account, at time.Time) error {
	taken := make(map[string]bool, len(entries))
	used := make([]bool, len(carried))
	matched := make([]string, len(carried)) // the new key of each carried entry, empty while unmatched
	for _, e := range entries {
		if _, ok := kept[e.Key]; ok {
			taken[e.Key] = true
		}
	}
	give := func(c categoryChoice, key string) error {
		if !c.hasCategory {
			return nil
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO entry_categories (account, key, category) VALUES (?, ?, ?)`,
			account, key, optionalID(c.category))
		return err
	}
	// A purchase new in the read may take what any pending entry had; one already on the page only its own
	// re-sent pending entry's, which goes first so that a moved twin cannot take it.
	for _, own := range []bool{true, false} {
		for _, e := range entries {
			if taken[e.Key] || !own && !isNew[e.Key] {
				continue
			}
			best, gap := -1, 8
			for i, c := range carried {
				if used[i] || !samePurchase(c.entry, e) || own != resent(c.entry, e) {
					continue
				}
				d := absDays(c.entry.Day().DaysTo(e.Day()))
				if d < gap {
					best, gap = i, d
				}
			}
			if best < 0 {
				continue
			}
			used[best], taken[e.Key] = true, true
			if err := give(carried[best], e.Key); err != nil {
				return err
			}
			matched[best] = e.Key
		}
	}
	targets := map[string]profile{}
	for _, e := range entries {
		if isNew[e.Key] && !taken[e.Key] {
			targets[e.Key] = profileOf(e, accounts)
		}
	}
	parked, err := loadParked(ctx, tx, account, at)
	if err != nil {
		return err
	}
	// What is still to place: the pending entries no entry matched exactly, then what earlier reads parked.
	type claim struct {
		p       profile
		carried int // an index of carried, or -1
		parked  int // an index of parked, or -1
		key     string
	}
	var claims []claim
	for i, c := range carried {
		if matched[i] == "" {
			claims = append(claims, claim{p: profileOf(c.entry, accounts), carried: i, parked: -1})
		}
	}
	for j, k := range parked {
		claims = append(claims, claim{p: k.p, carried: -1, parked: j})
	}
	// Same merchant first, from the best fit, so that the order of the read decides nothing.
	type pair struct {
		claim  int
		key    string
		amount model.Cents
		days   int
	}
	var pairs []pair
	for i, c := range claims {
		for k, t := range targets {
			if amount, days, ok := c.p.looseGap(t); ok {
				pairs = append(pairs, pair{i, k, amount, days})
			}
		}
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(a.amount, b.amount), cmp.Compare(a.days, b.days), cmp.Compare(a.claim, b.claim), cmp.Compare(a.key, b.key))
	})
	for _, q := range pairs {
		if claims[q.claim].key == "" && !taken[q.key] {
			claims[q.claim].key, taken[q.key] = q.key, true
		}
	}
	// The bank often rewrites the text when it books, so the merchant differs: of what is left, a purchase and
	// an entry of exactly the same amount, nearby, go together only when each is the other's only fit; with
	// more than one either way it cannot be told which, and none is placed.
	fits := make(map[int][]string)
	claimsOf := map[string]int{}
	for i, c := range claims {
		if c.key != "" {
			continue
		}
		for k, t := range targets {
			if !taken[k] && t.credit == c.p.credit && t.currency == c.p.currency && t.amount == c.p.amount && absDays(c.p.day.DaysTo(t.day)) <= looseDays {
				fits[i] = append(fits[i], k)
				claimsOf[k]++
			}
		}
	}
	for i, keys := range fits {
		if len(keys) == 1 && claimsOf[keys[0]] == 1 {
			claims[i].key, taken[keys[0]] = keys[0], true
		}
	}
	for _, c := range claims {
		if c.key == "" {
			continue
		}
		if c.carried >= 0 {
			matched[c.carried] = c.key
			if err := give(carried[c.carried], c.key); err != nil {
				return err
			}
		}
	}
	// Rows are moved, not rewritten, so that a receipt's bytes are not copied on every read. One entry's old
	// key can be another's new one, so every row first leaves its key for one of its own, and only then goes
	// to its final key. A target keeps what it has: the row left over is then removed.
	temp := func(i int) string { return fmt.Sprintf("\x00carry/%d", i) }
	for i, c := range carried {
		for _, table := range []string{"notes", "receipts"} {
			if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET key = ? WHERE account = ? AND key = ?`, temp(i), account, c.entry.Key); err != nil {
				return err
			}
		}
	}
	// Only now are the target keys free of a dropped entry's rows, which a parked note could not displace.
	for _, c := range claims {
		if c.key != "" && c.carried < 0 {
			if err := parked[c.parked].give(ctx, tx, account, c.key); err != nil {
				return err
			}
		}
	}
	for i, c := range carried {
		if matched[i] == "" {
			if err := park(ctx, tx, account, c, temp(i), profileOf(c.entry, accounts), at); err != nil {
				return err
			}
		}
		for _, table := range []string{"notes", "receipts"} {
			if matched[i] != "" {
				if _, err := tx.ExecContext(ctx, `UPDATE OR IGNORE `+table+` SET key = ? WHERE account = ? AND key = ?`,
					matched[i], account, temp(i)); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE account = ? AND key = ?`, account, temp(i)); err != nil {
				return err
			}
		}
	}
	return nil
}

// park keeps what a pending entry had, to hand to the purchase it books as if that is not in this read. Its
// note and receipt are at from.
func park(ctx context.Context, tx *sql.Tx, account string, c categoryChoice, from string, p profile, at time.Time) error {
	if p.merchant == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO parked (account, merchant, credit, currency, amount, day, has_category, category, note, image, version, parked_at)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8,
			(SELECT text FROM notes WHERE account = ?1 AND key = ?9),
			(SELECT image FROM receipts WHERE account = ?1 AND key = ?9),
			(SELECT version FROM receipts WHERE account = ?1 AND key = ?9), ?10)`,
		account, p.merchant, p.credit, p.currency, p.amount, p.day, c.hasCategory, optionalID(c.category), from, toMicros(at))
	return err
}

// parkedChoice is what an earlier read parked, to hand to the purchase it books as.
type parkedChoice struct {
	id          int64
	p           profile
	hasCategory bool
	category    sql.NullInt64
}

// loadParked drops what was parked more than a few days ago and gives what is left of the account's.
func loadParked(ctx context.Context, tx *sql.Tx, account string, at time.Time) ([]parkedChoice, error) {
	if _, err := tx.ExecContext(ctx, `DELETE FROM parked WHERE parked_at < ?`, toMicros(at.AddDate(0, 0, -parkedDays))); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, merchant, credit, currency, amount, day, has_category, category FROM parked WHERE account = ? ORDER BY id`, account)
	if err != nil {
		return nil, err
	}
	var all []parkedChoice
	for rows.Next() {
		var k parkedChoice
		if err := rows.Scan(&k.id, &k.p.merchant, &k.p.credit, &k.p.currency, &k.p.amount, &k.p.day, &k.hasCategory, &k.category); err != nil {
			_ = rows.Close()
			return nil, err
		}
		all = append(all, k)
	}
	return all, errors.Join(rows.Err(), rows.Close())
}

// give moves what was parked onto the entry at key.
func (k parkedChoice) give(ctx context.Context, tx *sql.Tx, account, key string) error {
	if k.hasCategory {
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry_categories (account, key, category) VALUES (?, ?, ?)`, account, key, k.category); err != nil {
			return err
		}
	}
	for _, q := range []string{
		`INSERT OR IGNORE INTO notes (account, key, text) SELECT account, ?2, note FROM parked WHERE id = ?1 AND note IS NOT NULL`,
		`INSERT OR IGNORE INTO receipts (account, key, image, version) SELECT account, ?2, image, version FROM parked WHERE id = ?1 AND image IS NOT NULL`,
		`DELETE FROM parked WHERE id = ?1`,
	} {
		if _, err := tx.ExecContext(ctx, q, k.id, key); err != nil {
			return err
		}
	}
	return nil
}

// attachedKeys gives the keys of one account that have a note or a receipt.
func attachedKeys(ctx context.Context, tx *sql.Tx, account string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT key FROM notes WHERE account = ?1 UNION SELECT key FROM receipts WHERE account = ?1`, account)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		out[key] = true
	}
	return out, rows.Err()
}

func absDays(n int) int { return max(n, -n) }

// resent says whether e is the pending entry p sent again unchanged.
func resent(p, e model.Entry) bool {
	return p.Key == e.Key && p.BookingDate == e.BookingDate && samePurchase(p, e)
}

func samePurchase(a, b model.Entry) bool {
	return a.Credit == b.Credit && a.Amount == b.Amount && a.Currency == b.Currency && content(a) == content(b)
}

// optionalID writes a category choice for SQL: nil for uncategorised, otherwise the id.
func optionalID(category *int64) any {
	if category == nil || *category == 0 {
		return nil
	}
	return *category
}

// entryOverrides reads every purchase's own category, by account and key. A nil value is uncategorised.
func entryOverrides(ctx context.Context, tx *sql.Tx) (map[[2]string]*int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT account, key, category FROM entry_categories`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[[2]string]*int64{}
	for rows.Next() {
		var account, key string
		var category sql.NullInt64
		if err := rows.Scan(&account, &key, &category); err != nil {
			return nil, err
		}
		var id int64
		if category.Valid {
			id = category.Int64
		}
		out[[2]string{account, key}] = &id
	}
	return out, rows.Err()
}

// accountOverrides reads the own categories of one account, by key.
func accountOverrides(ctx context.Context, tx *sql.Tx, account string) (map[string]*int64, error) {
	all, err := entryOverrides(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := map[string]*int64{}
	for k, v := range all {
		if k[0] == account {
			out[k[1]] = v
		}
	}
	return out, nil
}

// The last line keeps a booked entry from going back to pending, where a later read could remove it.
const upsertEntry = `INSERT INTO entries (` + entryColumns + `, raw)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (account, key) DO UPDATE SET
	reference = excluded.reference, status = excluded.status, credit = excluded.credit, amount = excluded.amount,
	currency = excluded.currency, kind = excluded.kind,
	booking_date = excluded.booking_date, transaction_date = excluded.transaction_date, value_date = excluded.value_date,
	creditor_name = excluded.creditor_name, creditor_iban = excluded.creditor_iban, creditor_other = excluded.creditor_other,
	debtor_name = excluded.debtor_name, debtor_iban = excluded.debtor_iban, debtor_other = excluded.debtor_other,
	card_last4 = excluded.card_last4, card_network = excluded.card_network,
	text = excluded.text, exchange = excluded.exchange, merchant_code = excluded.merchant_code, raw = excluded.raw
WHERE entries.status <> 'BOOK' OR excluded.status = 'BOOK'`

func saveEntries(ctx context.Context, tx *sql.Tx, entries []model.Entry) error {
	upsert, err := tx.PrepareContext(ctx, upsertEntry)
	if err != nil {
		return err
	}
	defer func() { _ = upsert.Close() }()
	for _, e := range entries {
		text, err := json.Marshal(e.Text)
		if err != nil {
			return err
		}
		exchange, err := json.Marshal(e.Exchange)
		if err != nil {
			return err
		}
		if _, err := upsert.ExecContext(ctx, e.Account, e.Key, e.Reference, e.Status, e.Credit, e.Amount, e.Currency, e.Kind,
			e.BookingDate, e.TransactionDate, e.ValueDate,
			e.Creditor.Name, e.Creditor.IBAN, e.Creditor.OtherID, e.Debtor.Name, e.Debtor.IBAN, e.Debtor.OtherID,
			e.Card.Last4, e.Card.Network, string(text), string(exchange), e.MerchantCode, []byte(e.Raw)); err != nil {
			return err
		}
	}
	return nil
}

func saveTraces(ctx context.Context, tx *sql.Tx, a model.Account, entries []model.Entry, holders []string) error {
	upsert, err := tx.PrepareContext(ctx, `INSERT INTO traces (`+traceColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (account, key) DO UPDATE SET reference = excluded.reference, credit = excluded.credit,
			amount = excluded.amount, currency = excluded.currency, booking_date = excluded.booking_date,
			day = excluded.day, named = excluded.named, other = excluded.other`)
	if err != nil {
		return err
	}
	defer func() { _ = upsert.Close() }()
	for _, e := range entries {
		t, ok := traceOf(e, a, holders)
		if !ok {
			continue
		}
		if _, err := upsert.ExecContext(ctx, t.Account, t.Key, t.Reference, t.Credit, t.Amount, t.Currency,
			t.BookingDate, t.Day, t.Named, t.Other); err != nil {
			return err
		}
	}
	return nil
}
