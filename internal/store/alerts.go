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

// onceWindowDays is how long after its first day a window of a limit or a period can still be running: a
// month, and then more for a period that a change of budget lengthened.
const onceWindowDays = 62

// PruneSentAlerts forgets alerts of days before the one given. Of those sent once per subject, it forgets the
// limit and late top-up ones whose window began so long before that it is over, since their subject carries the
// window's first day and can never come up again. The regular payment ones have no date and stay, so that a
// price change is not told twice.
func (s *Store) PruneSentAlerts(ctx context.Context, before model.Date) error {
	over := string(before.AddDays(-onceWindowDays))
	return s.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sent_alerts WHERE day <> '' AND day < ?`, string(before)); err != nil {
			return err
		}
		// The seeded marker sorts after any date, so it stays.
		_, err := tx.ExecContext(ctx, `DELETE FROM sent_alerts WHERE day = '' AND (
			(kind = ? AND subject < ?) OR
			(kind = ? AND substr(subject, instr(subject, '|') + 1, 10) < ?))`,
			model.AlertLateTopUp, over, model.AlertLimit, over)
		return err
	})
}
