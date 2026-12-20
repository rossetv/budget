package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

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
		holders := holdersOf(accounts)
		for _, read := range r.Accounts {
			a := accounts[slices.IndexFunc(accounts, func(a model.Account) bool { return a.Hash == read.Account })]
			if err := saveState(ctx, tx, r.Connection, a.Hash, read.State); err != nil {
				return err
			}
			if read.State != model.AccountOpen {
				continue
			}
			if err := saveAccountRead(ctx, tx, a, read, holders); err != nil {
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

func saveAccountRead(ctx context.Context, tx *sql.Tx, a model.Account, read model.AccountRead, holders []string) error {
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
		return carryCategories(ctx, tx, a.Hash, carried, entries, remaining)
	}
	return saveTraces(ctx, tx, a, entries, holders)
}

// categoryChoice is a pending entry's own category, kept while the entry is read again.
type categoryChoice struct {
	entry    model.Entry
	category *int64 // nil for uncategorised
	// hasCategory is false for an entry that carries only a note or a receipt.
	hasCategory bool
}

// carryCategories gives the pending entries' categories to the entries of the new read they became. Two
// entries are the same purchase when they agree on everything the bank says about it and are within a week:
// a pending entry is keyed by its contents, and when it books the bank may give it a new day and key.
func carryCategories(ctx context.Context, tx *sql.Tx, account string, carried []categoryChoice, entries []model.Entry, kept map[string]*int64) error {
	taken := make(map[string]bool, len(entries))
	used := make([]bool, len(carried))
	matched := make([]string, len(carried)) // the new key of each carried entry, empty while unmatched
	for _, e := range entries {
		if _, ok := kept[e.Key]; ok {
			taken[e.Key] = true
		}
	}
	for _, e := range entries {
		if taken[e.Key] {
			continue
		}
		best, gap := -1, 8
		for i, c := range carried {
			if used[i] || !samePurchase(c.entry, e) {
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
		if carried[best].hasCategory {
			if _, err := tx.ExecContext(ctx, `INSERT INTO entry_categories (account, key, category) VALUES (?, ?, ?)`,
				account, e.Key, optionalID(carried[best].category)); err != nil {
				return err
			}
		}
		matched[best] = e.Key
	}
	// Rows are moved, not rewritten, so that a receipt's bytes are not copied on every read.
	for i, c := range carried {
		for _, table := range []string{"notes", "receipts"} {
			var err error
			switch {
			case matched[i] == "":
				_, err = tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE account = ? AND key = ?`, account, c.entry.Key)
			case matched[i] != c.entry.Key:
				_, err = tx.ExecContext(ctx, `UPDATE OR REPLACE `+table+` SET key = ? WHERE account = ? AND key = ?`,
					matched[i], account, c.entry.Key)
			}
			if err != nil {
				return err
			}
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
