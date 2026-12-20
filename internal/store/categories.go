package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

func categories(ctx context.Context, tx *sql.Tx) ([]model.Category, error) {
	out := []model.Category{}
	rows, err := tx.QueryContext(ctx, `SELECT id, name, icon FROM categories ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var c model.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Icon); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func merchants(ctx context.Context, tx *sql.Tx) ([]model.Merchant, error) {
	out := []model.Merchant{}
	rows, err := tx.QueryContext(ctx, `SELECT merchant, custom, coalesce(category, 0) FROM merchants ORDER BY merchant`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var m model.Merchant
		if err := rows.Scan(&m.Merchant, &m.Custom, &m.CategoryID); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) Categories(ctx context.Context) ([]model.Category, error) {
	var out []model.Category
	err := s.write(ctx, func(tx *sql.Tx) error {
		var err error
		out, err = categories(ctx, tx)
		return err
	})
	return out, err
}

// nameTaken says whether another category has this name, ignoring case.
func nameTaken(ctx context.Context, tx *sql.Tx, name string, butNot int64) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM categories WHERE name = ? COLLATE NOCASE AND id <> ?`, name, butNot).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return model.ErrNameTaken
}

// categoryExists gives ErrNoCategory for an id that is none.
func categoryExists(ctx context.Context, tx *sql.Tx, id int64) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM categories WHERE id = ?`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return model.ErrNoCategory
	}
	return err
}

func (s *Store) AddCategory(ctx context.Context, name, icon string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if err := nameTaken(ctx, tx, name, 0); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO categories (name, icon) VALUES (?, ?)`, name, icon)
		return err
	})
}

func (s *Store) RenameCategory(ctx context.Context, id int64, name, icon string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var one int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM categories WHERE id = ?`, id).Scan(&one); errors.Is(err, sql.ErrNoRows) {
			return model.ErrNotFound
		} else if err != nil {
			return err
		}
		if err := nameTaken(ctx, tx, name, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE categories SET name = ?, icon = ? WHERE id = ?`, name, icon, id)
		return err
	})
}

func (s *Store) RemoveCategory(ctx context.Context, id int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		return changeOne(ctx, tx, `DELETE FROM categories WHERE id = ?`, id)
	})
}

func (s *Store) RenameMerchant(ctx context.Context, merchant, custom string) error {
	key := model.MerchantKey(merchant)
	if key == "" {
		return model.ErrNotFound
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO merchants (merchant, custom) VALUES (?, ?)
			ON CONFLICT (merchant) DO UPDATE SET custom = excluded.custom`, key, custom); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM merchants WHERE merchant = ? AND custom = '' AND category IS NULL`, key)
		return err
	})
}

// SetMerchantCategory makes a category the merchant's for its purchases from now on. The ones already there
// keep what they show.
func (s *Store) SetMerchantCategory(ctx context.Context, merchant string, category *int64) error {
	key := model.MerchantKey(merchant)
	if key == "" {
		return model.ErrNotFound
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		if category != nil {
			if err := categoryExists(ctx, tx, *category); err != nil {
				return err
			}
		}
		if err := pinMerchant(ctx, tx, key); err != nil {
			return err
		}
		return rememberCategory(ctx, tx, key, optionalID(category))
	})
}

// pinMerchant gives every entry of the merchant that has no row of its own a row holding the category it
// shows now, so that a change of the merchant's category reaches only what is bought later.
func pinMerchant(ctx context.Context, tx *sql.Tx, key string) error {
	accounts, err := accounts(ctx, tx, nil, nil)
	if err != nil {
		return err
	}
	entries, err := list(ctx, tx, scanEntry, `SELECT `+entryColumns+` FROM entries`)
	if err != nil {
		return err
	}
	var shown sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT category FROM merchants WHERE merchant = ?`, key).Scan(&shown); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	for _, e := range entries {
		if model.MerchantKey(model.MerchantOf(e, accounts)) != key {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry_categories (account, key, category) VALUES (?, ?, ?)
			ON CONFLICT (account, key) DO NOTHING`, e.Account, e.Key, shown); err != nil {
			return err
		}
	}
	return nil
}

func rememberCategory(ctx context.Context, tx *sql.Tx, key string, category any) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO merchants (merchant, category) VALUES (?, ?)
		ON CONFLICT (merchant) DO UPDATE SET category = excluded.category`, key, category); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM merchants WHERE merchant = ? AND custom = '' AND category IS NULL`, key)
	return err
}

// SetPurchaseCategory sets the category of the purchase Entry.ID names, 0 for none, and makes it the
// category of the merchant's purchases from now on. The merchant's other purchases keep what they show.
func (s *Store) SetPurchaseCategory(ctx context.Context, id string, category int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if category != 0 {
			if err := categoryExists(ctx, tx, category); err != nil {
				return err
			}
		}
		accounts, err := accounts(ctx, tx, nil, nil)
		if err != nil {
			return err
		}
		entries, err := list(ctx, tx, scanEntry, `SELECT `+entryColumns+` FROM entries`)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(entries, func(e model.Entry) bool { return e.ID() == id })
		if i < 0 {
			return model.ErrNotFound
		}
		e := entries[i]
		key := model.MerchantKey(model.MerchantOf(e, accounts))
		if key != "" {
			if err := pinMerchant(ctx, tx, key); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry_categories (account, key, category) VALUES (?, ?, ?)
			ON CONFLICT (account, key) DO UPDATE SET category = excluded.category`, e.Account, e.Key, optionalID(&category)); err != nil {
			return err
		}
		if key == "" {
			return nil
		}
		return rememberCategory(ctx, tx, key, optionalID(&category))
	})
}
