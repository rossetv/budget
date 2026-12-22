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
	rows, err := tx.QueryContext(ctx, `SELECT id, name, icon, income, allowance FROM categories ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var c model.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Icon, &c.Income, &c.Allowance); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func merchants(ctx context.Context, tx *sql.Tx) ([]model.Merchant, error) {
	out := []model.Merchant{}
	rows, err := tx.QueryContext(ctx, `SELECT merchant, custom, coalesce(category, 0), income_category FROM merchants ORDER BY merchant`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var m model.Merchant
		var income sql.NullInt64
		if err := rows.Scan(&m.Merchant, &m.Custom, &m.CategoryID, &income); err != nil {
			return nil, err
		}
		if income.Valid {
			m.IncomeCategoryID = &income.Int64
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

// categoryFor gives ErrNoCategory for an id that is none, and ErrWrongList for one from the other list than
// the flow's: money in takes an income category, spending and refunds a spending one.
func categoryFor(ctx context.Context, tx *sql.Tx, id int64, flow model.Flow) error {
	var income bool
	err := tx.QueryRowContext(ctx, `SELECT income FROM categories WHERE id = ?`, id).Scan(&income)
	if errors.Is(err, sql.ErrNoRows) {
		return model.ErrNoCategory
	}
	if err != nil {
		return err
	}
	if income != (flow == model.FlowIncome) {
		return model.ErrWrongList
	}
	return nil
}

// columnOf is the merchants column that holds the default for this flow.
func columnOf(flow model.Flow) string {
	if flow == model.FlowIncome {
		return "income_category"
	}
	return "category"
}

func (s *Store) AddCategory(ctx context.Context, name, icon string) error {
	return s.addCategory(ctx, name, icon, false)
}

// AddIncomeCategory adds a category for money in, ErrNameTaken when another has that name.
func (s *Store) AddIncomeCategory(ctx context.Context, name, icon string) error {
	return s.addCategory(ctx, name, icon, true)
}

func (s *Store) addCategory(ctx context.Context, name, icon string, income bool) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if err := nameTaken(ctx, tx, name, 0); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO categories (name, icon, income) VALUES (?, ?, ?)`, name, icon, income)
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
		_, err := tx.ExecContext(ctx, `DELETE FROM merchants WHERE merchant = ? AND custom = '' AND category IS NULL AND income_category IS NULL`, key)
		return err
	})
}

// SetMerchantCategory makes a category the merchant's for its purchases from now on. The ones already there
// keep what they show.
func (s *Store) SetMerchantCategory(ctx context.Context, merchant string, category *int64) error {
	return s.setDefault(ctx, merchant, category, model.FlowSpending)
}

// SetPayerCategory does the same for the money in from a payer, on the income list.
func (s *Store) SetPayerCategory(ctx context.Context, merchant string, category *int64) error {
	return s.setDefault(ctx, merchant, category, model.FlowIncome)
}

func (s *Store) setDefault(ctx context.Context, merchant string, category *int64, flow model.Flow) error {
	key := model.MerchantKey(merchant)
	if key == "" {
		return model.ErrNotFound
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		if category != nil {
			if err := categoryFor(ctx, tx, *category, flow); err != nil {
				return err
			}
		}
		if err := pinMerchant(ctx, tx, key, flow); err != nil {
			return err
		}
		return rememberCategory(ctx, tx, key, flow, optionalID(category))
	})
}

// pinMerchant gives every entry of the merchant of this flow's list that has no row of its own a row holding
// the category it shows now, so that a change of the merchant's category reaches only what is bought later.
func pinMerchant(ctx context.Context, tx *sql.Tx, key string, flow model.Flow) error {
	accounts, err := accounts(ctx, tx, nil, nil)
	if err != nil {
		return err
	}
	entries, err := list(ctx, tx, scanEntry, `SELECT `+entryColumns+` FROM entries`)
	if err != nil {
		return err
	}
	var shown sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT `+columnOf(flow)+` FROM merchants WHERE merchant = ?`, key).Scan(&shown); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	for _, e := range entries {
		if (e.Flow() == model.FlowIncome) != (flow == model.FlowIncome) || model.MerchantKey(model.MerchantOf(e, accounts)) != key {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry_categories (account, key, category, source) VALUES (?, ?, ?, 'pin')
			ON CONFLICT (account, key) DO NOTHING`, e.Account, e.Key, shown); err != nil {
			return err
		}
	}
	return nil
}

func rememberCategory(ctx context.Context, tx *sql.Tx, key string, flow model.Flow, category any) error {
	column := columnOf(flow)
	if _, err := tx.ExecContext(ctx, `INSERT INTO merchants (merchant, `+column+`) VALUES (?, ?)
		ON CONFLICT (merchant) DO UPDATE SET `+column+` = excluded.`+column, key, category); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM merchants WHERE merchant = ? AND custom = '' AND category IS NULL AND income_category IS NULL`, key)
	return err
}

// SetPurchaseCategory sets the category of the purchase Entry.ID names, 0 for none, and makes it the
// category of the merchant's purchases from now on. The merchant's other purchases keep what they show.
func (s *Store) SetPurchaseCategory(ctx context.Context, id string, category int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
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
		flow := e.Flow()
		if category != 0 {
			if err := categoryFor(ctx, tx, category, flow); err != nil {
				return err
			}
		}
		key := model.MerchantKey(model.MerchantOf(e, accounts))
		if key != "" {
			if err := pinMerchant(ctx, tx, key, flow); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry_categories (account, key, category, source, rule_id) VALUES (?, ?, ?, 'hand', NULL)
			ON CONFLICT (account, key) DO UPDATE SET category = excluded.category, source = 'hand', rule_id = NULL`, e.Account, e.Key, optionalID(&category)); err != nil {
			return err
		}
		if key == "" {
			return nil
		}
		return rememberCategory(ctx, tx, key, flow, optionalID(&category))
	})
}

// SetPurchaseCategoryOnly sets the category of the purchase Entry.ID names as Claude's pick, 0 for none. Only
// that purchase's own row is written: the merchant's category and its other purchases stay as they are.
func (s *Store) SetPurchaseCategoryOnly(ctx context.Context, id string, category int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		e, err := entryByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if category != 0 {
			if err := categoryFor(ctx, tx, category, e.Flow()); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO entry_categories (account, key, category, source, rule_id) VALUES (?, ?, ?, 'claude', NULL)
			ON CONFLICT (account, key) DO UPDATE SET category = excluded.category, source = 'claude', rule_id = NULL`, e.Account, e.Key, optionalID(&category))
		return err
	})
}

// ClearPurchaseCategory removes the purchase's own category row, so that it follows its merchant's again.
func (s *Store) ClearPurchaseCategory(ctx context.Context, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		e, err := entryByID(ctx, tx, id)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM entry_categories WHERE account = ? AND key = ?`, e.Account, e.Key)
		return err
	})
}

func entryByID(ctx context.Context, tx *sql.Tx, id string) (model.Entry, error) {
	entries, err := list(ctx, tx, scanEntry, `SELECT `+entryColumns+` FROM entries`)
	if err != nil {
		return model.Entry{}, err
	}
	i := slices.IndexFunc(entries, func(e model.Entry) bool { return e.ID() == id })
	if i < 0 {
		return model.Entry{}, model.ErrNotFound
	}
	return entries[i], nil
}
