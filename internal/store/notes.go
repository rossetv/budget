package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"math/big"
	"strings"
	"time"
	"unicode"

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

// SetNote writes the note. was, where given, is the note the writer was looking at: should the stored one be
// neither that nor text, nothing is written and the answer is a *model.StaleError.
func (s *Store) SetNote(ctx context.Context, id, text string, was ...string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(was) > 0 {
			var now string
			if err := tx.QueryRowContext(ctx, `SELECT text FROM notes WHERE account = ? AND key = ?`, account, key).Scan(&now); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if err := model.CheckStale(now, model.NoteLine(was[0]), text); err != nil {
				return err
			}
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

// ListReceipts gives the receipts of the purchase Entry.ID names, oldest first.
func (s *Store) ListReceipts(ctx context.Context, id string) ([]model.StoredReceipt, error) {
	// Read-only, so that it does not wait for a writer's lock; one transaction, so that the key still holds.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	account, key, err := purchaseKey(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return list(ctx, tx, scanReceipt, `SELECT `+receiptColumns+` FROM receipts WHERE account = ? AND key = ? ORDER BY seq`, account, key)
}

// GetReceipt gives one receipt of a purchase with its image; ErrNotFound for one that is not on it.
func (s *Store) GetReceipt(ctx context.Context, id string, receiptID int64) (r model.StoredReceipt, image []byte, err error) {
	account, key, err := purchaseKey(ctx, s.db, id)
	if err != nil {
		return r, nil, err
	}
	r, err = scanReceipt(func(columns ...any) error {
		return s.db.QueryRowContext(ctx, `SELECT `+receiptColumns+`, image FROM receipts WHERE account = ? AND key = ? AND id = ?`,
			account, key, receiptID).Scan(append(columns, &image)...)
	})
	if err != nil {
		return model.StoredReceipt{}, nil, missing(err)
	}
	return r, image, nil
}

// AddReceipt adds a receipt to a purchase. A file the purchase holds already is not added again: that receipt
// is given, with already true. ErrReceiptsFull when the purchase holds model.MaxReceipts.
func (s *Store) AddReceipt(ctx context.Context, id string, n model.NewReceipt) (r model.StoredReceipt, already bool, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		if n.At.IsZero() {
			n.At = s.now()
		}
		r, already, err = addReceipt(ctx, tx, account, key, n)
		return err
	})
	if err != nil {
		return model.StoredReceipt{}, false, err
	}
	return r, already, nil
}

// DeleteReceipt removes one receipt of a purchase; ErrNotFound for one that is not on it.
func (s *Store) DeleteReceipt(ctx context.Context, id string, receiptID int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		return changeOne(ctx, tx, `DELETE FROM receipts WHERE account = ? AND key = ? AND id = ?`, account, key, receiptID)
	})
}

// HasReceiptSent says whether the purchase holds a receipt that was sent as the file of this model.SentHash.
func (s *Store) HasReceiptSent(ctx context.Context, id, hash string) (has bool, err error) {
	account, key, err := purchaseKey(ctx, s.db, id)
	if err != nil {
		return false, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM receipts WHERE account = ? AND key = ? AND sent = ? AND sent <> '')`,
		account, key, hash).Scan(&has)
	return has, err
}

const receiptColumns = `id, kind, name, size, added_at, added_by, via`

func scanReceipt(scan func(...any) error) (r model.StoredReceipt, err error) {
	var at string
	var by sql.NullInt64
	if err := scan(&r.ID, &r.Kind, &r.Name, &r.Size, &at, &by, &r.Via); err != nil {
		return r, err
	}
	r.By = by.Int64
	if at != "" {
		r.At, err = time.Parse(time.RFC3339, at)
	}
	return r, err
}

func addReceipt(ctx context.Context, tx *sql.Tx, account, key string, n model.NewReceipt) (r model.StoredReceipt, already bool, err error) {
	sent, size := "", len(n.Image)
	if n.Sent != nil {
		sent, size = model.SentHash(n.Sent), len(n.Sent)
	}
	find := func(where string, args ...any) (model.StoredReceipt, error) {
		return scanReceipt(tx.QueryRowContext(ctx, `SELECT `+receiptColumns+` FROM receipts WHERE `+where, args...).Scan)
	}
	// Looked for before the cap, so that sending a file again is answered as there also when the purchase is full.
	switch r, err = find(`account = ? AND key = ? AND (sent = ? AND sent <> '' OR image = ?) ORDER BY seq LIMIT 1`, account, key, sent, n.Image); {
	case err == nil:
		return r, true, nil
	case !errors.Is(err, sql.ErrNoRows):
		return r, false, err
	}
	var held int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM receipts WHERE account = ? AND key = ?`, account, key).Scan(&held); err != nil {
		return r, false, err
	}
	if held >= model.MaxReceipts {
		return r, false, model.ErrReceiptsFull
	}
	kind := receipt.Kind(n.Image)
	added, err := receiptID()
	if err != nil {
		return r, false, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO receipts (id, account, key, kind, name, image, size, sent, added_at, added_by, via)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, nullif(?, 0), ?)`,
		added, account, key, kind, receiptName(n.Name, kind), n.Image, size, sent, n.At.UTC().Format(time.RFC3339), n.By, n.Via)
	if err != nil {
		return r, false, err
	}
	r, err = find(`account = ? AND key = ? AND id = ?`, account, key, added)
	return r, false, err
}

// receiptID draws a new receipt's id, in the range the schema's migration draws from.
func receiptID() (int64, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1<<53-1))
	if err != nil {
		return 0, err
	}
	return n.Int64() + 1, nil
}

const maxReceiptName = 80

// receiptName is the name kept: it goes on the page and into the name of a download.
func receiptName(name, kind string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		// The joiners are format characters too, but emoji and some scripts are written with them.
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) && r != '\u200c' && r != '\u200d' {
			return -1
		}
		return r
	}, name))
	if n := len(name) - len(".pdf"); kind == receipt.KindPDF && n >= 0 && strings.EqualFold(name[n:], ".pdf") {
		name = name[:n]
	}
	if runes := []rune(name); len(runes) > maxReceiptName {
		name = string(runes[:maxReceiptName])
	}
	switch name = strings.TrimSpace(name); {
	case strings.ContainsFunc(name, seen):
		return name
	case kind == receipt.KindPhoto:
		return "Photo"
	}
	return "Receipt"
}

// seen says whether a character shows by itself.
func seen(r rune) bool {
	return unicode.IsGraphic(r) && !unicode.IsSpace(r) && !unicode.Is(unicode.Mn, r)
}

// dropSameFiles removes the later of any two same files, for a purchase that two have become. No cap holds here:
// nothing a person added is lost for being too many.
func dropSameFiles(ctx context.Context, tx *sql.Tx, account, key string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM receipts WHERE account = ?1 AND key = ?2 AND EXISTS (SELECT 1 FROM receipts AS first
		WHERE first.account = ?1 AND first.key = ?2 AND first.seq < receipts.seq
			AND (first.image = receipts.image OR first.sent = receipts.sent AND first.sent <> ''))`, account, key)
	return err
}

// receiptsOf reads every purchase's receipts, by account and key, without the images: one read, not a join, so
// that a purchase with several is never listed twice.
func receiptsOf(ctx context.Context, q reader) (map[[2]string][]model.StoredReceipt, error) {
	rows, err := q.QueryContext(ctx, `SELECT account, key, `+receiptColumns+` FROM receipts WHERE key IS NOT NULL ORDER BY seq`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[[2]string][]model.StoredReceipt{}
	for rows.Next() {
		var k [2]string
		r, err := scanReceipt(func(columns ...any) error {
			return rows.Scan(append([]any{&k[0], &k[1]}, columns...)...)
		})
		if err != nil {
			return nil, err
		}
		out[k] = append(out[k], r)
	}
	return out, rows.Err()
}

func (s *Store) Attachments(ctx context.Context) (map[[2]string]model.Attachment, error) {
	out := map[[2]string]model.Attachment{}
	rows, err := s.db.QueryContext(ctx, `SELECT account, key, text FROM notes`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var account, key, text string
		if err := rows.Scan(&account, &key, &text); err != nil {
			return nil, err
		}
		out[[2]string{account, key}] = model.Attachment{Note: text}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The database has one connection, which these rows hold until closed.
	if err := rows.Close(); err != nil {
		return nil, err
	}
	receipts, err := receiptsOf(ctx, s.db)
	if err != nil {
		return nil, err
	}
	for k, of := range receipts {
		a := out[k]
		a.Receipts = of
		out[k] = a
	}
	return out, nil
}
