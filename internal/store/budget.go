package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rossetv/budget/internal/model"
)

func (s *Store) Ledger(ctx context.Context) (l model.Ledger, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		l, err = s.ledger(ctx, tx)
		return err
	})
	return l, err
}

func (s *Store) ledger(ctx context.Context, tx *sql.Tx) (l model.Ledger, err error) {
	if l.Installation, err = installation(ctx, tx); err != nil {
		return l, err
	}
	sessions, err := s.sessions()
	if err != nil {
		return l, err
	}
	if l.Connections, err = connections(ctx, tx, sessions); err != nil {
		return l, err
	}
	if l.Accounts, err = accounts(ctx, tx, l.Connections, sessions); err != nil {
		return l, err
	}
	if l.Entries, l.Traces, err = history(ctx, tx, l.Accounts); err != nil {
		return l, err
	}
	b := &l.Budget
	if err = tx.QueryRowContext(ctx, `SELECT matched, pick, amount, currency, every, day FROM budget`).
		Scan(&b.Matched, &b.Pick, &b.Amount, &b.Currency, &b.Every, &b.Day); err != nil {
		return l, err
	}
	l.Kept, err = kept(ctx, tx)
	return l, err
}

func kept(ctx context.Context, tx *sql.Tx) (k model.Kept, err error) {
	k.Moves, err = list(ctx, tx, func(scan func(...any) error) (m model.Move, err error) {
		return m, scan(&m.Account, &m.Key, &m.Other)
	}, `SELECT account, key, other FROM moves ORDER BY account, key`)
	if err != nil {
		return k, err
	}
	k.Periods, err = list(ctx, tx, func(scan func(...any) error) (p model.KeptPeriod, err error) {
		return p, scan(&p.First, &p.Last, &p.Every, &p.Day, &p.Budget, &p.Currency, &p.Matched)
	}, `SELECT first, last, every, day, budget, currency, matched FROM periods ORDER BY first`)
	return k, err
}

// saveKept adds the moves to those already there, and puts the periods in the place of the others.
func saveKept(ctx context.Context, tx *sql.Tx, k model.Kept) error {
	for _, m := range k.Moves {
		if _, err := tx.ExecContext(ctx, `INSERT INTO moves (account, key, other) VALUES (?, ?, ?)
			ON CONFLICT (account, key) DO UPDATE SET other = excluded.other WHERE moves.other = ''`, m.Account, m.Key, m.Other); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM periods`); err != nil {
		return err
	}
	for i, p := range k.Periods {
		if i > 0 && p.First != k.Periods[i-1].Last.AddDays(1) {
			return errors.New("the earlier periods do not follow each other")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO periods (first, last, every, day, budget, currency, matched) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			p.First, p.Last, p.Every, p.Day, p.Budget, p.Currency, p.Matched); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SetBudget(ctx context.Context, change func(model.Ledger) (model.Budget, model.Kept, error)) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		l, err := s.ledger(ctx, tx)
		if err != nil {
			return err
		}
		b, k, err := change(l)
		if err != nil {
			return err
		}
		if err := saveKept(ctx, tx, k); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE budget SET matched = ?, pick = ?, amount = ?, currency = ?, every = ?, day = ?`,
			b.Matched, b.Pick, b.Amount, b.Currency, b.Every, b.Day)
		return err
	})
}
