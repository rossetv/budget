package store

import (
	"context"
	"database/sql"

	"github.com/rossetv/budget/internal/model"
)

func (s *Store) SaveRates(ctx context.Context, r model.DayRates, overwrite bool) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if overwrite {
			if _, err := tx.ExecContext(ctx, `DELETE FROM rate_days WHERE day = ?`, r.Day); err != nil {
				return err
			}
		}
		result, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO rate_days (day) VALUES (?)`, r.Day)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return err
		}
		for code, perUnit := range r.PerUnit {
			if _, err := tx.ExecContext(ctx, `INSERT INTO rates (day, currency, per_unit) VALUES (?, ?, ?)`, r.Day, code, perUnit); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) RatesOn(ctx context.Context, day model.Date) (r model.DayRates, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		var found sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT max(day) FROM rates WHERE day <= ?`, day).Scan(&found); err != nil {
			return err
		}
		if !found.Valid {
			return model.ErrNotFound
		}
		r = model.DayRates{Day: model.Date(found.String), PerUnit: map[string]float64{}}
		_, err := list(ctx, tx, func(scan func(...any) error) (struct{}, error) {
			var code string
			var perUnit float64
			err := scan(&code, &perUnit)
			r.PerUnit[code] = perUnit
			return struct{}{}, err
		}, `SELECT currency, per_unit FROM rates WHERE day = ?`, r.Day)
		return err
	})
	return r, err
}

func (s *Store) RateDays(ctx context.Context, from, to model.Date) (days []model.Date, err error) {
	err = s.write(ctx, func(tx *sql.Tx) (err error) {
		days, err = list(ctx, tx, func(scan func(...any) error) (d model.Date, err error) {
			return d, scan(&d)
		}, `SELECT day FROM rate_days WHERE day >= ? AND day <= ? ORDER BY day`, from, to)
		return err
	})
	return days, err
}

func (s *Store) RatesBetween(ctx context.Context, from, to model.Date) (days []model.DayRates, err error) {
	err = s.write(ctx, func(tx *sql.Tx) error {
		_, err := list(ctx, tx, func(scan func(...any) error) (struct{}, error) {
			var day model.Date
			var code string
			var perUnit float64
			if err := scan(&day, &code, &perUnit); err != nil {
				return struct{}{}, err
			}
			if n := len(days); n == 0 || days[n-1].Day != day {
				days = append(days, model.DayRates{Day: day, PerUnit: map[string]float64{}})
			}
			days[len(days)-1].PerUnit[code] = perUnit
			return struct{}{}, nil
		}, `SELECT day, currency, per_unit FROM rates WHERE day >= ? AND day <= ? ORDER BY day`, from, to)
		return err
	})
	if days == nil {
		days = []model.DayRates{}
	}
	return days, err
}
