package store

import (
	"context"
	"crypto/rand"
	"database/sql"

	"github.com/rossetv/budget/internal/model"
)

// EditLedger loads the ledger of the person's own shares, lets edit change it, and saves the difference unless
// dry, all in one transaction. A move without an ID is new and is given one, in a dry run too.
func (s *Store) EditLedger(ctx context.Context, person model.Person, asset string, dry bool, edit func(*model.ShareLedger) error) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		all, err := ledgers(ctx, tx, `a.owner = @person AND a.id = @asset`,
			sql.Named("person", person.ID), sql.Named("asset", asset))
		if err != nil {
			return err
		}
		l, ok := all[asset]
		if !ok {
			return model.ErrNotFound
		}
		counted, countedOn := l.Counted, l.CountedOn
		// Copied before edit, which may change the slice in place.
		was := make(map[string]model.ShareMove, len(l.Moves))
		for _, m := range l.Moves {
			was[m.ID] = m
		}
		if err := edit(&l); err != nil {
			return err
		}

		var added, changed []model.ShareMove
		for i := range l.Moves {
			m := &l.Moves[i]
			old, known := was[m.ID]
			switch {
			case m.ID == "":
				m.ID = rand.Text()
			case !known:
				// Another holding's, made up, or in the slice twice.
				return model.ErrNotFound
			default:
				delete(was, m.ID)
				if *m == old {
					continue
				}
			}
			checked, err := model.CheckMove(*m)
			if err != nil {
				return err
			}
			if known {
				changed = append(changed, checked)
			} else {
				added = append(added, checked)
			}
		}
		if dry {
			return nil
		}

		for id := range was {
			if _, err := tx.ExecContext(ctx, `DELETE FROM share_moves WHERE id = ?`, id); err != nil {
				return err
			}
		}
		for _, m := range changed {
			if _, err := tx.ExecContext(ctx, `UPDATE share_moves SET kind = ?, day = ?, units = ?, price = ?, fee = ? WHERE id = ?`,
				m.Kind, m.Day, m.Units, m.Price, m.Fee, m.ID); err != nil {
				return err
			}
		}
		created := toMicros(s.now())
		for _, m := range added {
			if _, err := tx.ExecContext(ctx, `INSERT INTO share_moves (id, asset, kind, day, units, price, fee, created)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, m.ID, asset, m.Kind, m.Day, m.Units, m.Price, m.Fee, created); err != nil {
				return err
			}
		}
		if l.Counted == counted && l.CountedOn == countedOn {
			return nil
		}
		// set_on and created stay: people the holding is shared with see them.
		_, err = tx.ExecContext(ctx, `UPDATE assets SET units = NULLIF(?, 0), counted_on = ? WHERE id = ?`, l.Counted, l.CountedOn, asset)
		return err
	})
}

// Ledgers gives, by asset id, the ledger of every holding of shares the person may see. That of somebody else's
// holding is only for working out the units held.
func (s *Store) Ledgers(ctx context.Context, person model.Person) (map[string]model.ShareLedger, error) {
	return ledgers(ctx, s.db, `a.owner = @person OR EXISTS (SELECT 1 FROM asset_viewers WHERE asset = a.id AND person = @person)`,
		sql.Named("person", person.ID))
}

type rowsQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func ledgers(ctx context.Context, q rowsQuerier, where string, args ...any) (map[string]model.ShareLedger, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.id, COALESCE(a.units, 0), a.counted_on,
			COALESCE(m.id, ''), COALESCE(m.kind, ''), COALESCE(m.day, ''), COALESCE(m.units, 0), COALESCE(m.price, 0), COALESCE(m.fee, 0)
		FROM assets a
		LEFT JOIN share_moves m ON m.asset = a.id
		WHERE a.kind = 'shares' AND (`+where+`)
		ORDER BY a.id, m.day, m.created, m.id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	all := map[string]model.ShareLedger{}
	for rows.Next() {
		var asset string
		var counted model.Units
		var countedOn model.Date
		var m model.ShareMove
		if err := rows.Scan(&asset, &counted, &countedOn, &m.ID, &m.Kind, &m.Day, &m.Units, &m.Price, &m.Fee); err != nil {
			return nil, err
		}
		l := all[asset]
		l.Counted, l.CountedOn = counted, countedOn
		if m.ID != "" {
			l.Moves = append(l.Moves, m)
		}
		all[asset] = l
	}
	return all, rows.Err()
}
