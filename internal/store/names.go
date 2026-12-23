package store

import (
	"context"
	"database/sql"

	"github.com/rossetv/budget/internal/model"
)

func (s *Store) NameAccount(ctx context.Context, person model.Person, account, name string) error {
	return s.changeOwned(ctx, person, account, `given_name`, name)
}

func (s *Store) SetAccountIcon(ctx context.Context, person model.Person, account, icon string) error {
	return s.changeOwned(ctx, person, account, `icon`, icon)
}

// changeOwned sets a column of an account of the person's; column is never from outside.
func (s *Store) changeOwned(ctx context.Context, person model.Person, account, column, value string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		return changeOne(ctx, tx, `UPDATE accounts SET `+column+` = @value WHERE hash = @account AND `+ownedBy,
			sql.Named("value", value), sql.Named("account", account), sql.Named("person", person.ID))
	})
}

func (s *Store) NameCard(ctx context.Context, last4, name string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if name == "" {
			_, err := tx.ExecContext(ctx, `DELETE FROM card_names WHERE last4 = ?`, last4)
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO card_names (last4, name) VALUES (?, ?)
			ON CONFLICT (last4) DO UPDATE SET name = excluded.name`, last4, name)
		return err
	})
}

func (s *Store) CardNames(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT last4, name FROM card_names`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	names := map[string]string{}
	for rows.Next() {
		var last4, name string
		if err := rows.Scan(&last4, &name); err != nil {
			return nil, err
		}
		names[last4] = name
	}
	return names, rows.Err()
}
