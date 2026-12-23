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

// traceOverlapDays is how far an ordinary read goes back over the one before it.
const traceOverlapDays = 14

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
// entry kept from when they counted leaves included. Both are in the order of their days.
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
	origins, err := list(ctx, tx, func(scan func(...any) error) (o struct {
		account, key, source string
		rule                 sql.NullInt64
	}, err error) {
		err = scan(&o.account, &o.key, &o.source, &o.rule)
		return o, err
	}, `SELECT account, key, source, rule_id FROM entry_categories`)
	if err != nil {
		return nil, nil, err
	}
	at := map[[2]string]int{}
	for i := range all {
		at[[2]string{all[i].Account, all[i].Key}] = i
		if category, ok := overrides[[2]string{all[i].Account, all[i].Key}]; ok {
			all[i].Category = category
		}
	}
	for _, o := range origins {
		if i, ok := at[[2]string{o.account, o.key}]; ok {
			all[i].CategorySource, all[i].CategoryRule = o.source, o.rule.Int64
		}
	}
	holders := holdersOf(accounts)
	derive := map[string]bool{}
	for _, a := range accounts {
		derive[a.Hash] = a.Counts || untraced(a)
	}
	for _, e := range all {
		switch {
		case inFigures[e.Account]:
			entries = append(entries, e)
		case derive[e.Account] && !have[[2]string{e.Account, e.Key}]:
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

// untraced says that entries of an account may still have no trace though they should: the read that traces
// what is stored is still to come. Of the entries saved by later reads, only those traced then are traces.
func untraced(a model.Account) bool { return a.CatchUp || a.LastRead.IsZero() }

func holdersOf(accounts []model.Account) []string {
	var names []string
	for _, a := range accounts {
		names = append(names, a.Holder)
	}
	return names
}

// traceOf keeps only an entry that can be one side of an own transfer, and is not older than the account's
// traces may be.
func traceOf(e model.Entry, a model.Account, holders []string) (model.Trace, bool) {
	if !movable(e) || e.BookingDate < a.TracedFrom {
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

func (s *Store) SaveRead(ctx context.Context, r model.Read) (fresh []model.EntryKey, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		fresh = nil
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
			if !read.NoBalance {
				if _, err := tx.ExecContext(ctx, `UPDATE accounts SET shown_read = ?1, shown_balance = ?2, shown_booked = ?3 WHERE hash = ?4`,
					toMicros(r.At), read.Amount, read.Booked, a.Hash); err != nil {
					return err
				}
			}
			if read.NoEntries {
				continue
			}
			keys, err := saveAccountRead(ctx, tx, a, read, accounts, r.At)
			if err != nil {
				return fmt.Errorf("save the entries: %w", err)
			}
			fresh = append(fresh, keys...)
			if _, err := tx.ExecContext(ctx, `UPDATE accounts SET last_read = ?1, catch_up = 0, full_refused = full_refused OR ?2 WHERE hash = ?3`,
				toMicros(r.At), read.FullRefused, a.Hash); err != nil {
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
	return fresh, err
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

func saveAccountRead(ctx context.Context, tx *sql.Tx, a model.Account, read model.AccountRead, accounts []model.Account, at time.Time) ([]model.EntryKey, error) {
	for _, e := range read.Entries {
		if e.Account != a.Hash {
			return nil, errors.New("an entry belongs to another account")
		}
		if e.BookingDate == "" {
			return nil, errors.New("an entry has no day")
		}
	}
	// A purchase's own category lasts while it does, including as a pending one books under a new key.
	before, err := holdsOf(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM entry_categories WHERE account = ? AND key IN
		(SELECT key FROM entries WHERE account = ? AND status <> ? AND booking_date >= ?)`, a.Hash, a.Hash, model.StatusBooked, read.From); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM entries WHERE account = ? AND status <> ? AND booking_date >= ?`,
		a.Hash, model.StatusBooked, read.From); err != nil {
		return nil, err
	}
	// A first read also keeps the traces of what was there before it, on an account that counts too, as
	// stopping it later must not trace anything older.
	if a.CatchUp || !a.Counts && a.LastRead.IsZero() {
		if err := traceKept(ctx, tx, a, holdersOf(accounts)); err != nil {
			return nil, err
		}
	}
	stored, err := storedKeys(ctx, tx, a.Hash)
	if err != nil {
		return nil, err
	}
	entries, renamed := assignKeys(read.Entries, stored)
	for old, key := range renamed {
		for _, table := range []string{"entries", "traces", "moves", "entry_categories", "notes", "receipts", "exclusions"} {
			if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET key = ? WHERE account = ? AND key = ?`, key, a.Hash, old); err != nil {
				return nil, err
			}
		}
	}
	if err := saveEntries(ctx, tx, entries); err != nil {
		return nil, err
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
	from := ordinaryFrom(a, before.entries, at)
	// A hold booked before what was read is still stored, so it must not be taken for one that left. One close
	// to it may have booked within what was read.
	var edge []model.Entry
	for _, h := range before.entries {
		resent := slices.ContainsFunc(entries, func(e model.Entry) bool { return e.Key == h.Key })
		if h.BookingDate < read.From && h.BookingDate.DaysTo(read.From) <= looseDays && !resent {
			edge = append(edge, h)
		}
	}
	before.entries = slices.DeleteFunc(before.entries, func(h model.Entry) bool { return h.BookingDate < read.From })
	taken, err := carry(ctx, tx, a.Hash, before, entries, isNew, accounts, at)
	if err != nil {
		return nil, err
	}
	if err := carryEdge(ctx, tx, a.Hash, edge, before, entries, isNew, taken, accounts, at); err != nil {
		return nil, err
	}
	if a.CatchUp {
		// This read asks for everything, and no later one may trace further back than an ordinary one would.
		if _, err := tx.ExecContext(ctx, `UPDATE accounts SET traced_from = ? WHERE hash = ?`, from, a.Hash); err != nil {
			return nil, err
		}
	}
	if !a.Counts {
		recent := slices.DeleteFunc(slices.Clone(entries), func(e model.Entry) bool { return e.BookingDate < from })
		return nil, saveTraces(ctx, tx, a, recent, holdersOf(accounts))
	}
	if a.LastRead.IsZero() {
		// What was saved while it did not count has never met a rule. What was there when it last stopped
		// had its turn while it counted.
		kept, err := list(ctx, tx, func(scan func(...any) error) (key string, err error) {
			err = scan(&key)
			return key, err
		}, `SELECT key FROM entries WHERE account = ?1 AND id > COALESCE((SELECT stopped FROM accounts WHERE hash = ?1), 0)`, a.Hash)
		if err != nil {
			return nil, err
		}
		for _, key := range kept {
			isNew[key] = true
		}
	}
	return uncategorised(ctx, tx, a.Hash, isNew)
}

// traceKept gives a trace to every stored entry that history would make one of, and leaves stored traces be.
func traceKept(ctx context.Context, tx *sql.Tx, a model.Account, holders []string) error {
	entries, err := list(ctx, tx, scanEntry, `SELECT `+entryColumns+` FROM entries WHERE account = ?
		AND NOT EXISTS (SELECT 1 FROM traces t WHERE t.account = entries.account AND t.key = entries.key)`, a.Hash)
	if err != nil {
		return err
	}
	return saveTraces(ctx, tx, a, entries, holders)
}

// ordinaryFrom is the first day an ordinary read covers: from a while before the last read, or before the
// oldest entry then still waiting. It is "" for an account never read, whose traces are of everything. A whole
// read brings older entries, and tracing those would change what past rows of the shared budget were taken for.
func ordinaryFrom(a model.Account, holds []model.Entry, at time.Time) model.Date {
	last := a.LastRead
	if last.IsZero() {
		if !a.CatchUp {
			return ""
		}
		last = at
	}
	from := model.DateOf(last.UTC())
	for _, h := range holds {
		from = min(from, h.BookingDate)
	}
	return from.AddDays(-traceOverlapDays)
}

// uncategorised gives the keys of isNew that have no category row of their own, in key order. carry has
// already given a hold's row to the entry it booked as, so that entry is not among them.
func uncategorised(ctx context.Context, tx *sql.Tx, account string, isNew map[string]bool) ([]model.EntryKey, error) {
	own, err := accountOverrides(ctx, tx, account)
	if err != nil {
		return nil, err
	}
	var out []model.EntryKey
	for key := range isNew {
		if _, ok := own[key]; !ok {
			out = append(out, model.EntryKey{Account: account, Key: key})
		}
	}
	slices.SortFunc(out, func(a, b model.EntryKey) int { return cmp.Compare(a.Key, b.Key) })
	return out, nil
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
