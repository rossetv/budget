package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"

	"github.com/rossetv/budget/internal/model"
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
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO exclusions (account, key, excluded) VALUES (?, ?, ?)
			ON CONFLICT (account, key) DO UPDATE SET excluded = excluded.excluded`, account, key, excluded)
		return err
	})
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

// SetName gives the purchase Entry.ID names a name of its own, shown in place of the bank's; empty text takes
// it back. ErrNotFound for an unknown id.
func (s *Store) SetName(ctx context.Context, id, name string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		if name == "" {
			_, err = tx.ExecContext(ctx, `DELETE FROM names WHERE account = ? AND key = ?`, account, key)
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO names (account, key, name) VALUES (?, ?, ?)
			ON CONFLICT (account, key) DO UPDATE SET name = excluded.name`, account, key, name)
		return err
	})
}

func (s *Store) SetReceipt(ctx context.Context, id string, jpeg []byte) (string, error) {
	sum := sha256.Sum256(jpeg)
	version := hex.EncodeToString(sum[:6])
	err := s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO receipts (account, key, image, version) VALUES (?, ?, ?, ?)
			ON CONFLICT (account, key) DO UPDATE SET image = excluded.image, version = excluded.version`,
			account, key, jpeg, version)
		return err
	})
	if err != nil {
		return "", err
	}
	return version, nil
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

func (s *Store) Receipt(ctx context.Context, id string) (jpeg []byte, version string, err error) {
	account, key, err := purchaseKey(ctx, s.db, id)
	if err != nil {
		return nil, "", err
	}
	err = s.db.QueryRowContext(ctx, `SELECT image, version FROM receipts WHERE account = ? AND key = ?`, account, key).
		Scan(&jpeg, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", model.ErrNotFound
	}
	return jpeg, version, err
}

func (s *Store) Attachments(ctx context.Context) (map[[2]string]model.Attachment, error) {
	out := map[[2]string]model.Attachment{}
	for _, q := range []struct {
		sql string
		set func(a *model.Attachment, v string)
	}{
		{`SELECT account, key, text FROM notes`, func(a *model.Attachment, v string) { a.Note = v }},
		{`SELECT account, key, version FROM receipts`, func(a *model.Attachment, v string) { a.Receipt = v }},
		{`SELECT account, key, name FROM names`, func(a *model.Attachment, v string) { a.Name = v }},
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
	return out, nil
}
