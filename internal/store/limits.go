package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/rossetv/budget/internal/model"
)

func (s *Store) Limits(ctx context.Context) ([]model.CategoryLimit, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT category_id, amount_minor, every FROM category_limits ORDER BY category_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var all []model.CategoryLimit
	for rows.Next() {
		var l model.CategoryLimit
		if err := rows.Scan(&l.Category, &l.Amount, &l.Every); err != nil {
			return nil, err
		}
		all = append(all, l)
	}
	return all, rows.Err()
}

func (s *Store) SetLimit(ctx context.Context, l model.CategoryLimit) error {
	if l.Amount <= 0 {
		return errors.New("a limit must be above zero")
	}
	if l.Every != model.LimitWeek && l.Every != model.LimitMonth {
		return fmt.Errorf("a limit runs every week or month, not %q", l.Every)
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		if err := categoryFor(ctx, tx, l.Category, model.FlowSpending); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO category_limits (category_id, amount_minor, every) VALUES (?, ?, ?)
			ON CONFLICT (category_id) DO UPDATE SET amount_minor = excluded.amount_minor, every = excluded.every`,
			l.Category, l.Amount, l.Every)
		return err
	})
}

func (s *Store) RemoveLimit(ctx context.Context, category int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM category_limits WHERE category_id = ?`, category)
	return err
}
