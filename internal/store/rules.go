package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

var errBadRule = errors.New("a rule needs some text to look for, and an amount exactly when its band is under or over")

const ruleColumns = `id, position, contains, key, band, amount_minor, category_id, past, created_at`

func scanRule(scan func(...any) error) (model.CategoryRule, error) {
	var r model.CategoryRule
	var amount sql.NullInt64
	if err := scan(&r.ID, &r.Position, &r.Contains, &r.Key, &r.Band, &amount, &r.Category, &r.Past, &r.Created); err != nil {
		return r, err
	}
	if amount.Valid {
		c := model.Cents(amount.Int64)
		r.Amount = &c
	}
	return r, nil
}

func rules(ctx context.Context, tx *sql.Tx) ([]model.CategoryRule, error) {
	return list(ctx, tx, scanRule, `SELECT `+ruleColumns+` FROM category_rules ORDER BY position, id`)
}

func (s *Store) Rules(ctx context.Context) ([]model.CategoryRule, error) {
	var out []model.CategoryRule
	err := s.write(ctx, func(tx *sql.Tx) error {
		var err error
		out, err = rules(ctx, tx)
		return err
	})
	return out, err
}

// checkRule gives the rule with the key of its text.
func checkRule(r model.CategoryRule) (model.CategoryRule, error) {
	key, ok := model.NewRuleKey(r.Contains)
	if !ok || (r.Band == model.BandAny) != (r.Amount == nil) || (r.Band != model.BandAny && r.Band != model.BandUnder && r.Band != model.BandOver) {
		return model.CategoryRule{}, errBadRule
	}
	r.Key = key
	return r, nil
}

func amountValue(c *model.Cents) any {
	if c == nil {
		return nil
	}
	return int64(*c)
}

// CreateRule puts the rule last, whatever position it names, so that positions stay 1..n.
func (s *Store) CreateRule(ctx context.Context, r model.CategoryRule) (model.CategoryRule, error) {
	r, err := checkRule(r)
	if err != nil {
		return model.CategoryRule{}, err
	}
	if r.Created == 0 {
		r.Created = time.Now().Unix()
	}
	err = s.write(ctx, func(tx *sql.Tx) error {
		if err := categoryFor(ctx, tx, r.Category, model.FlowSpending); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(position), 0) + 1 FROM category_rules`).Scan(&r.Position); err != nil {
			return err
		}
		all, err := rules(ctx, tx)
		if err != nil {
			return err
		}
		r.ID = 0
		if err := model.Shadowing(all, r); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO category_rules (position, contains, key, band, amount_minor, category_id, past, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, r.Position, r.Contains, r.Key, r.Band, amountValue(r.Amount), r.Category, r.Past, r.Created)
		if err != nil {
			return err
		}
		r.ID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return model.CategoryRule{}, err
	}
	return r, nil
}

// UpdateRule changes the words, amount, category and past of the rule with r's id, which keeps its place.
func (s *Store) UpdateRule(ctx context.Context, r model.CategoryRule) (model.CategoryRule, error) {
	r, err := checkRule(r)
	if err != nil {
		return model.CategoryRule{}, err
	}
	err = s.write(ctx, func(tx *sql.Tx) error {
		all, err := rules(ctx, tx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(all, func(o model.CategoryRule) bool { return o.ID == r.ID })
		if i < 0 {
			return model.ErrNotFound
		}
		was := all[i]
		r.Position, r.Created = was.Position, was.Created
		if err := categoryFor(ctx, tx, r.Category, model.FlowSpending); err != nil {
			return err
		}
		if err := model.Shadowing(all, r); err != nil {
			return err
		}
		return changeOne(ctx, tx, `UPDATE category_rules SET contains = ?, key = ?, band = ?, amount_minor = ?, category_id = ?, past = ? WHERE id = ?`,
			r.Contains, r.Key, r.Band, amountValue(r.Amount), r.Category, r.Past, r.ID)
	})
	if err != nil {
		return model.CategoryRule{}, err
	}
	return r, nil
}

// ReorderRules numbers the rules 1..n in the order of ids, which must name every rule once. It refuses an
// order that model.Reordering does.
func (s *Store) ReorderRules(ctx context.Context, ids []int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		all, err := rules(ctx, tx)
		if err != nil {
			return err
		}
		if len(ids) != len(all) {
			return model.ErrNotFound
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if seen[id] || !slices.ContainsFunc(all, func(r model.CategoryRule) bool { return r.ID == id }) {
				return model.ErrNotFound
			}
			seen[id] = true
		}
		if err := model.Reordering(all, ids); err != nil {
			return err
		}
		for i, id := range ids {
			if _, err := tx.ExecContext(ctx, `UPDATE category_rules SET position = ? WHERE id = ?`, i+1, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteRule removes the rule only: the categories it put stay, with the rule's id remembered.
func (s *Store) DeleteRule(ctx context.Context, id int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if err := changeOne(ctx, tx, `DELETE FROM category_rules WHERE id = ?`, id); err != nil {
			return err
		}
		left, err := rules(ctx, tx)
		if err != nil {
			return err
		}
		for i, r := range left {
			if _, err := tx.ExecContext(ctx, `UPDATE category_rules SET position = ? WHERE id = ?`, i+1, r.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// ApplyRule gives each money-out purchase the rule matches, named by Entry.ID, the rule's category, wherever
// model.Classify says it would change: never a hand pick, never what an earlier rule put, never what is already
// there. Ids that name no entry of an account that counts, or one the rule does not match, are left alone. It gives the ids it changed.
func (s *Store) ApplyRule(ctx context.Context, ruleID int64, ids []string) ([]string, error) {
	var changed []string
	err := s.write(ctx, func(tx *sql.Tx) error {
		changed = nil
		all, err := rules(ctx, tx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(all, func(r model.CategoryRule) bool { return r.ID == ruleID })
		if i < 0 {
			return model.ErrNotFound
		}
		rule := all[i]
		wanted := map[string]bool{}
		for _, id := range ids {
			wanted[id] = true
		}
		if len(wanted) == 0 {
			return nil
		}
		taken, err := entriesNamed(ctx, tx, wanted)
		if err != nil {
			return err
		}
		accts, err := accounts(ctx, tx, nil, nil)
		if err != nil {
			return err
		}
		known, err := merchants(ctx, tx)
		if err != nil {
			return err
		}
		for _, e := range taken {
			name := model.MerchantOf(e, accts)
			if custom := merchantNamed(known, name).Custom; custom != "" {
				name = custom
			}
			if e.Flow() != model.FlowSpending || !rule.Matches(name, e.Amount) {
				continue
			}
			var category sql.NullInt64
			var source string
			var by sql.NullInt64
			err := tx.QueryRowContext(ctx, `SELECT category, source, rule_id FROM entry_categories WHERE account = ? AND key = ?`, e.Account, e.Key).Scan(&category, &source, &by)
			if errors.Is(err, sql.ErrNoRows) {
				source = model.SourceNone
			} else if err != nil {
				return err
			}
			if model.Classify(rule, all, category.Int64, source, by.Int64) != model.OutcomeChange {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO entry_categories (account, key, category, source, rule_id) VALUES (?, ?, ?, 'rule', ?)
				ON CONFLICT (account, key) DO UPDATE SET category = excluded.category, source = 'rule', rule_id = excluded.rule_id`,
				e.Account, e.Key, rule.Category, ruleID); err != nil {
				return err
			}
			changed = append(changed, e.ID())
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return changed, nil
}

// entriesNamed reads the entries of accounts that count whose Entry.ID is wanted. An id is a digest of the account and key, so it
// cannot be looked up in the table: the rows are read one at a time and only the wanted ones are kept.
func entriesNamed(ctx context.Context, tx *sql.Tx, wanted map[string]bool) ([]model.Entry, error) {
	rows, err := tx.QueryContext(ctx, countedEntries)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []model.Entry
	for rows.Next() {
		e, err := scanEntry(rows.Scan)
		if err != nil {
			return nil, err
		}
		if wanted[e.ID()] {
			out = append(out, e)
		}
	}
	return out, rows.Err()
}
