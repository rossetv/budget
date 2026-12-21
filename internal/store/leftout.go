package store

import (
	"context"
	"time"
)

func (s *Store) LeftOut(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT stream FROM regular_left_out ORDER BY stream`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var all []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		all = append(all, id)
	}
	return all, rows.Err()
}

// SetLeftOut is idempotent both ways: leaving out a stream already out, or taking back one that is not, changes nothing.
func (s *Store) SetLeftOut(ctx context.Context, stream string, out bool) error {
	if out {
		_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO regular_left_out (stream, at) VALUES (?, ?)`, stream, toMicros(time.Now()))
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM regular_left_out WHERE stream = ?`, stream)
	return err
}
