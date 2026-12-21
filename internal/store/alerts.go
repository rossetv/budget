package store

import (
	"context"
	"database/sql"

	"github.com/rossetv/budget/internal/model"
)

func (s *Store) HasSentAlert(ctx context.Context, person int64, kind model.AlertKind, subject, day string) (sent bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sent_alerts WHERE person_id = ? AND kind = ? AND subject = ? AND day = ?)`,
		person, kind, subject, day).Scan(&sent)
	return sent, err
}

func (s *Store) MarkAlertSent(ctx context.Context, person int64, kind model.AlertKind, subject, day string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO sent_alerts (person_id, kind, subject, day) VALUES (?, ?, ?, ?)`,
			person, kind, subject, day)
		return err
	})
}

// PruneSentAlerts forgets alerts of days before the one given. Those with no day are sent once per subject
// and have nothing to age them by, so they stay.
func (s *Store) PruneSentAlerts(ctx context.Context, before model.Date) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM sent_alerts WHERE day <> '' AND day < ?`, string(before))
		return err
	})
}
