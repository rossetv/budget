package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
)

// reader is a transaction, or the database itself for a read that takes no lock against writers.
type reader interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// purchaseKey finds the account and key of the purchase Entry.ID names.
func purchaseKey(ctx context.Context, q reader, id string) (account, key string, err error) {
	rows, err := q.QueryContext(ctx, `SELECT `+entryColumns+` FROM entries`)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		e, err := scanEntry(rows.Scan)
		if err != nil {
			return "", "", err
		}
		if e.ID() == id {
			return e.Account, e.Key, nil
		}
	}
	if err := rows.Err(); err != nil {
		return "", "", err
	}
	return "", "", model.ErrNotFound
}

// SetExcluded records a person's choice to leave the purchase Entry.ID names out of the figures, or to count it.
func (s *Store) SetExcluded(ctx context.Context, id string, excluded bool) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		e, err := setExcluded(ctx, tx, id, excluded)
		if err != nil {
			return err
		}
		// From now on it is this person who left it out or counts it, not the goal it was picked for.
		_, err = tx.ExecContext(ctx, `UPDATE goal_purchases SET left_out = 0 WHERE account = ? AND key = ?`, e.Account, e.Key)
		return err
	})
}

func setExcluded(ctx context.Context, tx *sql.Tx, id string, excluded bool) (model.Entry, error) {
	e, err := entryByID(ctx, tx, countedEntries, id)
	if err != nil {
		return e, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO exclusions (account, key, excluded) VALUES (?, ?, ?)
		ON CONFLICT (account, key) DO UPDATE SET excluded = excluded.excluded`, e.Account, e.Key, excluded)
	return e, err
}

func (s *Store) SetNote(ctx context.Context, id, text string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		if text == "" {
			_, err = tx.ExecContext(ctx, `DELETE FROM notes WHERE account = ? AND key = ?`, account, key)
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO notes (account, key, text) VALUES (?, ?, ?)
			ON CONFLICT (account, key) DO UPDATE SET text = excluded.text`, account, key, text)
		return err
	})
}

func (s *Store) SetReceipt(ctx context.Context, id string, data []byte) (version string, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		version, err = putReceipt(ctx, tx, account, key, data)
		return err
	})
	if err != nil {
		return "", err
	}
	return version, nil
}

// ReplaceReceipt is SetReceipt for a receipt that may take the place of no other than the one of version was,
// empty for none. With another there it changes nothing and gives ErrChanged. replaced says it took one's place.
func (s *Store) ReplaceReceipt(ctx context.Context, id, was string, data []byte) (replaced bool, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		var now string
		switch err := tx.QueryRowContext(ctx, `SELECT version FROM receipts WHERE account = ? AND key = ?`, account, key).Scan(&now); {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		case now != was:
			return model.ErrChanged
		default:
			replaced = true
		}
		_, err = putReceipt(ctx, tx, account, key, data)
		return err
	})
	return replaced && err == nil, err
}

func putReceipt(ctx context.Context, tx *sql.Tx, account, key string, data []byte) (version string, err error) {
	sum := sha256.Sum256(data)
	version = hex.EncodeToString(sum[:6])
	_, err = tx.ExecContext(ctx, `INSERT INTO receipts (account, key, image, version, kind) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (account, key) DO UPDATE SET image = excluded.image, version = excluded.version, kind = excluded.kind`,
		account, key, data, version, receipt.Kind(data))
	return version, err
}

func (s *Store) RemoveReceipt(ctx context.Context, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM receipts WHERE account = ? AND key = ?`, account, key)
		return err
	})
}

func (s *Store) Receipt(ctx context.Context, id string) (data []byte, version string, err error) {
	account, key, err := purchaseKey(ctx, s.db, id)
	if err != nil {
		return nil, "", err
	}
	err = s.db.QueryRowContext(ctx, `SELECT image, version FROM receipts WHERE account = ? AND key = ?`, account, key).
		Scan(&data, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", model.ErrNotFound
	}
	return data, version, err
}

func (s *Store) Attachments(ctx context.Context) (map[[2]string]model.Attachment, error) {
	out := map[[2]string]model.Attachment{}
	for _, q := range []struct {
		sql string
		set func(a *model.Attachment, v string)
	}{
		{`SELECT account, key, text FROM notes`, func(a *model.Attachment, v string) { a.Note = v }},
		{`SELECT account, key, version FROM receipts`, func(a *model.Attachment, v string) { a.Receipt = v }},
	} {
		rows, err := s.db.QueryContext(ctx, q.sql)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var account, key, v string
			if err := rows.Scan(&account, &key, &v); err != nil {
				_ = rows.Close()
				return nil, err
			}
			a := out[[2]string{account, key}]
			q.set(&a, v)
			out[[2]string{account, key}] = a
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, err
		}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT account, key, kind FROM receipts`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var account, key, kind string
		if err := rows.Scan(&account, &key, &kind); err != nil {
			return nil, err
		}
		a := out[[2]string{account, key}]
		a.ReceiptKind = kind
		out[[2]string{account, key}] = a
	}
	return out, rows.Err()
}
