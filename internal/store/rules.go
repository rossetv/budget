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

// CreateRule keeps the rule at the position it names, or last when it names none.
func (s *Store) CreateRule(ctx context.Context, r model.CategoryRule) (model.CategoryRule, error) {
	key, ok := model.NewRuleKey(r.Contains)
	if !ok || (r.Band == model.BandAny) != (r.Amount == nil) || (r.Band != model.BandAny && r.Band != model.BandUnder && r.Band != model.BandOver) {
		return model.CategoryRule{}, errBadRule
	}
	r.Key = key
	if r.Created == 0 {
		r.Created = time.Now().Unix()
	}
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := categoryFor(ctx, tx, r.Category, model.FlowSpending); err != nil {
			return err
		}
		if r.Position <= 0 {
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(position), 0) + 1 FROM category_rules`).Scan(&r.Position); err != nil {
				return err
			}
		}
		var amount any
		if r.Amount != nil {
			amount = int64(*r.Amount)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO category_rules (position, contains, key, band, amount_minor, category_id, past, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, r.Position, r.Contains, r.Key, r.Band, amount, r.Category, r.Past, r.Created)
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

// ReorderRules numbers the rules 1..n in the order of ids, which must name every rule once.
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
		return changeOne(ctx, tx, `DELETE FROM category_rules WHERE id = ?`, id)
	})
}

// ApplyRule gives each purchase, named by Entry.ID, the rule's category, unless a person picked its category
// or a rule that comes earlier in the order put it. It gives the ids it changed.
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
		position := map[int64]int{}
		for _, r := range all {
			position[r.ID] = r.Position
		}
		entries, err := list(ctx, tx, scanEntry, `SELECT `+entryColumns+` FROM entries`)
		if err != nil {
			return err
		}
		byID := map[string]model.Entry{}
		for _, e := range entries {
			byID[e.ID()] = e
		}
		for _, id := range ids {
			e, ok := byID[id]
			if !ok || slices.Contains(changed, id) {
				continue
			}
			var source string
			var by sql.NullInt64
			err := tx.QueryRowContext(ctx, `SELECT source, rule_id FROM entry_categories WHERE account = ? AND key = ?`, e.Account, e.Key).Scan(&source, &by)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			switch {
			case errors.Is(err, sql.ErrNoRows), source == model.SourcePin:
			case source == model.SourceRule && by.Valid && by.Int64 != ruleID:
				if p, kept := position[by.Int64]; kept && p <= rule.Position {
					continue
				}
			default:
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO entry_categories (account, key, category, source, rule_id) VALUES (?, ?, ?, 'rule', ?)
				ON CONFLICT (account, key) DO UPDATE SET category = excluded.category, source = 'rule', rule_id = excluded.rule_id`,
				e.Account, e.Key, rule.Category, ruleID); err != nil {
				return err
			}
			changed = append(changed, id)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return changed, nil
}
