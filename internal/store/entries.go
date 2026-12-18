package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/rossetv/budget/internal/model"
)

// Entries gives the oldest day first.
func (s *Store) Entries(ctx context.Context, account string) ([]model.Entry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT account, reference, status, credit, amount, currency, code, booking_date, value_date,
			creditor_name, creditor_iban, creditor_other, debtor_name, debtor_iban, debtor_other,
			card_last4, card_network, text, exchange
		FROM entries WHERE account = ? ORDER BY booking_date, id`, account)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var entries []model.Entry
	for rows.Next() {
		var e model.Entry
		var text, exchange []byte
		if err := rows.Scan(&e.Account, &e.Reference, &e.Status, &e.Credit, &e.Amount, &e.Currency, &e.Code, &e.BookingDate, &e.ValueDate,
			&e.Creditor.Name, &e.Creditor.IBAN, &e.Creditor.OtherID, &e.Debtor.Name, &e.Debtor.IBAN, &e.Debtor.OtherID,
			&e.Card.Last4, &e.Card.Network, &text, &exchange); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal(text, &e.Text), json.Unmarshal(exchange, &e.Exchange)); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func (s *Store) Traces(ctx context.Context, main string) ([]model.Trace, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT account, reference, credit, amount, currency, booking_date FROM traces WHERE account <> ?1
		UNION ALL
		SELECT account, reference, credit, amount, currency, booking_date FROM entries AS e
		WHERE account <> ?1 AND status = 'BOOK' AND NOT EXISTS
			(SELECT 1 FROM traces AS t WHERE t.account = e.account AND t.reference = e.reference)
		ORDER BY booking_date, account, reference`, main)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var traces []model.Trace
	for rows.Next() {
		var t model.Trace
		if err := rows.Scan(&t.Account, &t.Reference, &t.Credit, &t.Amount, &t.Currency, &t.BookingDate); err != nil {
			return nil, err
		}
		traces = append(traces, t)
	}
	return traces, rows.Err()
}

// The last line keeps a booked entry from going back to pending, where a later read could remove it.
const upsertEntry = `
INSERT INTO entries (account, reference, status, credit, amount, currency, code, booking_date, value_date,
	creditor_name, creditor_iban, creditor_other, debtor_name, debtor_iban, debtor_other,
	card_last4, card_network, text, exchange, raw)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (account, reference) WHERE reference <> '' DO UPDATE SET
	status = excluded.status, credit = excluded.credit, amount = excluded.amount, currency = excluded.currency, code = excluded.code,
	booking_date = excluded.booking_date, value_date = excluded.value_date,
	creditor_name = excluded.creditor_name, creditor_iban = excluded.creditor_iban, creditor_other = excluded.creditor_other,
	debtor_name = excluded.debtor_name, debtor_iban = excluded.debtor_iban, debtor_other = excluded.debtor_other,
	card_last4 = excluded.card_last4, card_network = excluded.card_network,
	text = excluded.text, exchange = excluded.exchange, raw = excluded.raw
WHERE entries.status <> 'BOOK' OR excluded.status = 'BOOK'`

func (s *Store) SaveRead(ctx context.Context, account string, r model.Read) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if err := stillShown(ctx, tx, account); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM entries WHERE account = ? AND status <> 'BOOK'`, account); err != nil {
			return err
		}
		if err := saveEntries(ctx, tx, account, r.Entries); err != nil {
			return fmt.Errorf("save the entries: %w", err)
		}
		if err := saveTraces(ctx, tx, r.Traces); err != nil {
			return fmt.Errorf("save the other accounts' entries: %w", err)
		}
		return saveSync(ctx, tx, model.Sync{LastSuccess: r.At, LastTry: r.At, Balance: r.Balance})
	})
}

func saveEntries(ctx context.Context, tx *sql.Tx, account string, entries []model.Entry) error {
	upsert, err := tx.PrepareContext(ctx, upsertEntry)
	if err != nil {
		return err
	}
	defer func() { _ = upsert.Close() }()
	for _, e := range entries {
		if e.Account != account {
			return errors.New("an entry belongs to another account")
		}
		text, err := json.Marshal(e.Text)
		if err != nil {
			return err
		}
		exchange, err := json.Marshal(e.Exchange)
		if err != nil {
			return err
		}
		if _, err := upsert.ExecContext(ctx, e.Account, e.Reference, e.Status, e.Credit, e.Amount, e.Currency, e.Code, e.BookingDate, e.ValueDate,
			e.Creditor.Name, e.Creditor.IBAN, e.Creditor.OtherID, e.Debtor.Name, e.Debtor.IBAN, e.Debtor.OtherID,
			e.Card.Last4, e.Card.Network, string(text), string(exchange), []byte(e.Raw)); err != nil {
			return err
		}
	}
	return nil
}

func saveTraces(ctx context.Context, tx *sql.Tx, traces []model.Trace) error {
	upsert, err := tx.PrepareContext(ctx, `INSERT INTO traces (account, reference, credit, amount, currency, booking_date)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (account, reference) DO UPDATE SET
		credit = excluded.credit, amount = excluded.amount, currency = excluded.currency, booking_date = excluded.booking_date`)
	if err != nil {
		return err
	}
	defer func() { _ = upsert.Close() }()
	for _, t := range traces {
		// Only the reference ties a trace to its other side.
		if t.Reference == "" {
			continue
		}
		if _, err := upsert.ExecContext(ctx, t.Account, t.Reference, t.Credit, t.Amount, t.Currency, t.BookingDate); err != nil {
			return err
		}
	}
	return nil
}
