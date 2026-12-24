package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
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
		e, err := entryByID(ctx, tx, countedEntries, id)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO exclusions (account, key, excluded) VALUES (?, ?, ?)
			ON CONFLICT (account, key) DO UPDATE SET excluded = excluded.excluded`, e.Account, e.Key, excluded)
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

// ListReceipts gives the receipts of the purchase Entry.ID names, oldest first.
func (s *Store) ListReceipts(ctx context.Context, id string) ([]model.StoredReceipt, error) {
	var out []model.StoredReceipt
	err := s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		out, err = list(ctx, tx, scanReceipt, `SELECT `+receiptColumns+` FROM receipts WHERE account = ? AND key = ? ORDER BY id`, account, key)
		return err
	})
	return out, err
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
	switch r, err = find(`account = ? AND key = ? AND (sent = ? AND sent <> '' OR image = ?) ORDER BY id LIMIT 1`, account, key, sent, n.Image); {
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
	at := n.At
	if at.IsZero() {
		at = time.Now()
	}
	kind := receipt.Kind(n.Image)
	res, err := tx.ExecContext(ctx, `INSERT INTO receipts (account, key, kind, name, image, size, sent, added_at, added_by, via)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, nullif(?, 0), ?)`,
		account, key, kind, receiptName(n.Name, kind), n.Image, size, sent, at.UTC().Format(time.RFC3339), n.By, n.Via)
	if err != nil {
		return r, false, err
	}
	added, err := res.LastInsertId()
	if err != nil {
		return r, false, err
	}
	r, err = find(`account = ? AND key = ? AND id = ?`, account, key, added)
	return r, false, err
}

const maxReceiptName = 80

// receiptName is the name kept: it goes on the page and into the name of a download.
func receiptName(name, kind string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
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
	case name != "":
		return name
	case kind == receipt.KindPhoto:
		return "Photo"
	}
	return "Receipt"
}

// dropSameFiles removes the later of any two same files, for a purchase that two have become. No cap holds here:
// nothing a person added is lost for being too many.
func dropSameFiles(ctx context.Context, tx *sql.Tx, account, key string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM receipts WHERE account = ?1 AND key = ?2 AND EXISTS (SELECT 1 FROM receipts AS first
		WHERE first.account = ?1 AND first.key = ?2 AND first.id < receipts.id
			AND (first.image = receipts.image OR first.sent = receipts.sent AND first.sent <> ''))`, account, key)
	return err
}

// The methods below know one receipt a purchase, and see the newest. None of them replaces one.

func (s *Store) SetReceipt(ctx context.Context, id string, data []byte) (version string, err error) {
	r, _, err := s.AddReceipt(ctx, id, model.NewReceipt{Image: data})
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(r.ID, 10), nil
}

// ReplaceReceipt adds a receipt where the newest is the one of version was, empty for none, and gives ErrChanged
// otherwise. replaced says there was one.
func (s *Store) ReplaceReceipt(ctx context.Context, id, was string, data []byte) (replaced bool, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		var newest int64
		switch err := tx.QueryRowContext(ctx, `SELECT id FROM receipts WHERE account = ? AND key = ? ORDER BY id DESC LIMIT 1`, account, key).Scan(&newest); {
		case errors.Is(err, sql.ErrNoRows):
			if was != "" {
				break
			}
		case err != nil:
			return err
		case strconv.FormatInt(newest, 10) != was:
			return model.ErrChanged
		default:
			replaced = true
		}
		_, _, err = addReceipt(ctx, tx, account, key, model.NewReceipt{Image: data})
		return err
	})
	return replaced && err == nil, err
}

// RemoveReceipt removes the newest receipt only; no error when there is none.
func (s *Store) RemoveReceipt(ctx context.Context, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		account, key, err := purchaseKey(ctx, tx, id)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM receipts WHERE id =
			(SELECT id FROM receipts WHERE account = ? AND key = ? ORDER BY id DESC LIMIT 1)`, account, key)
		return err
	})
}

func (s *Store) Receipt(ctx context.Context, id string) (data []byte, version string, err error) {
	account, key, err := purchaseKey(ctx, s.db, id)
	if err != nil {
		return nil, "", err
	}
	var newest int64
	err = s.db.QueryRowContext(ctx, `SELECT image, id FROM receipts WHERE account = ? AND key = ? ORDER BY id DESC LIMIT 1`, account, key).
		Scan(&data, &newest)
	if err != nil {
		return nil, "", missing(err)
	}
	return data, strconv.FormatInt(newest, 10), nil
}

// receiptsOf reads every purchase's receipts, by account and key, without the images: one read, not a join, so
// that a purchase with several is never listed twice.
func receiptsOf(ctx context.Context, q reader) (map[[2]string][]model.StoredReceipt, error) {
	rows, err := q.QueryContext(ctx, `SELECT account, key, `+receiptColumns+` FROM receipts WHERE key IS NOT NULL ORDER BY id`)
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

func setReceipts(a *model.Attachment, receipts []model.StoredReceipt) {
	if len(receipts) == 0 {
		return
	}
	newest := receipts[len(receipts)-1]
	a.Receipts, a.Receipt, a.ReceiptKind = receipts, strconv.FormatInt(newest.ID, 10), newest.Kind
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
		setReceipts(&a, of)
		out[k] = a
	}
	return out, nil
}
