package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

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
	if l.Budgets, err = budgets(ctx, tx); err != nil {
		return l, err
	}
	l.Budget = currentBudget(l.Budgets, model.DateOf(time.Now()))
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
		if i > 0 && p.First <= k.Periods[i-1].Last {
			return errors.New("the earlier periods overlap or are out of order")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO periods (first, last, every, day, budget, currency, matched) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			p.First, p.Last, p.Every, p.Day, p.Budget, p.Currency, p.Matched); err != nil {
			return err
		}
	}
	return nil
}

// currentBudget is the newest budget that has begun by today, for the callers of the single budget.
func currentBudget(items []model.BudgetItem, today model.Date) model.Budget {
	b := model.Budget{Matched: true}
	for _, item := range items {
		if item.First <= today {
			b = item.Budget
		}
	}
	return b
}

func budgets(ctx context.Context, tx *sql.Tx) ([]model.BudgetItem, error) {
	return list(ctx, tx, func(scan func(...any) error) (i model.BudgetItem, err error) {
		return i, scan(&i.First, &i.Matched, &i.Pick, &i.Amount, &i.Currency, &i.Every, &i.Day)
	}, `SELECT first, matched, pick, amount, currency, every, day FROM budgets ORDER BY first`)
}

func saveBudgets(ctx context.Context, tx *sql.Tx, items []model.BudgetItem) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM budgets`); err != nil {
		return err
	}
	for _, i := range items {
		if _, err := tx.ExecContext(ctx, `INSERT INTO budgets (first, matched, pick, amount, currency, every, day) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			i.First, i.Matched, i.Pick, i.Amount, i.Currency, i.Every, i.Day); err != nil {
			return err
		}
	}
	return nil
}

// SetBudget keeps one budget, from the day after the last kept period.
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
		var first model.Date
		if n := len(k.Periods); n > 0 {
			first = k.Periods[n-1].Last.AddDays(1)
		}
		return saveBudgets(ctx, tx, []model.BudgetItem{{First: first, Budget: b}})
	})
}

func (s *Store) ChangeBudgets(ctx context.Context, change func(model.Ledger) (model.BudgetPlan, error)) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		l, err := s.ledger(ctx, tx)
		if err != nil {
			return err
		}
		plan, err := change(l)
		if err != nil {
			return err
		}
		if err := saveBudgets(ctx, tx, plan.Budgets); err != nil {
			return err
		}
		if plan.Forget == nil {
			return nil
		}
		if f := plan.Forget; f != nil {
			// A period is forgotten when any of its days is inside the span; an empty end is no end.
			_, err = tx.ExecContext(ctx, `DELETE FROM periods WHERE (? = '' OR last >= ?) AND (? = '' OR first <= ?)`,
				f.From, f.From, f.To, f.To)
		}
		return err
	})
}
