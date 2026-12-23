package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// addDaily adds a daily series to one asset's closes. Where those end before it begins, days are missing
// between, which the weekly and monthly series are fetched again to fill.
func addDaily(ctx context.Context, tx *sql.Tx, asset string, closes []model.Close) error {
	if len(closes) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE assets SET weekly_at = 0, monthly_at = 0
		WHERE id = ? AND (SELECT max(day) FROM closes WHERE asset = assets.id) < ?`, asset, closes[0].Day); err != nil {
		return err
	}
	return addCloses(ctx, tx, asset, closes)
}

func addCloses(ctx context.Context, tx *sql.Tx, asset string, closes []model.Close) error {
	add, err := tx.PrepareContext(ctx, `INSERT INTO closes (asset, day, price) VALUES (?, ?, ?)
		ON CONFLICT (asset, day) DO UPDATE SET price = excluded.price`)
	if err != nil {
		return err
	}
	defer func() { _ = add.Close() }()
	for _, c := range closes {
		if _, err := add.ExecContext(ctx, asset, c.Day, c.Price); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SaveDaily(ctx context.Context, symbol string, round time.Time, closes []model.Close) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		assets, err := list(ctx, tx, func(scan func(...any) error) (id string, err error) {
			return id, scan(&id)
		}, `SELECT id FROM assets WHERE symbol = ? AND created <= ?`, symbol, toMicros(round))
		if err != nil {
			return err
		}
		for _, asset := range assets {
			if err := addDaily(ctx, tx, asset, closes); err != nil {
				return err
			}
		}
		if len(closes) == 0 {
			return nil
		}
		// The shared row keeps a price newer than these closes, which a holding made since it was answered
		// cannot see. Without their last as its own, it would fare differently for others holding the symbol.
		last := closes[len(closes)-1]
		_, err = tx.ExecContext(ctx, `UPDATE assets SET first_listed_in = p.listed_in, first_price = @price, first_day = @day
			FROM prices p
			WHERE p.symbol = assets.symbol AND assets.symbol = @symbol AND p.day > @day
				AND assets.created > p.answered_at AND assets.created <= @round
				AND coalesce(assets.first_day, '') <= @day`,
			sql.Named("price", last.Price), sql.Named("day", last.Day), sql.Named("symbol", symbol),
			sql.Named("round", toMicros(round)))
		return err
	})
}

func (s *Store) HistoryDue(ctx context.Context, round time.Time) (due []model.HistoryLook, err error) {
	err = s.write(ctx, func(tx *sql.Tx) (err error) {
		due, err = list(ctx, tx, func(scan func(...any) error) (h model.HistoryLook, err error) {
			var made int64
			err = scan(&h.Asset, &h.Listing.Symbol, &h.Listing.Currency, &made, &h.Weekly, &h.Monthly)
			h.Made = fromMicros(made)
			return h, err
		}, // A symbol's row is used only as Assets would, or one added since a round would learn that it had been asked.
			`SELECT a.id, a.symbol, coalesce(nullif(p.listed_in, ''), a.first_listed_in, '') AS listed, a.created,
				a.weekly_at = 0, a.monthly_at = 0
			FROM assets a LEFT JOIN prices p ON p.symbol = a.symbol AND p.answered_at >= a.created
			WHERE a.symbol IS NOT NULL AND (a.weekly_at = 0 OR a.monthly_at = 0) AND a.closes_asked < ? AND listed <> ''
			ORDER BY a.closes_asked, a.created, a.id`, toMicros(round))
		return err
	})
	return due, err
}

// The asset a history was asked for: one removed or given another symbol meanwhile no longer matches.
const sameHolding = ` WHERE id = ? AND symbol = ? AND created = ?`

func (s *Store) SaveWeekly(ctx context.Context, h model.HistoryLook, closes []model.Close, at time.Time) error {
	return s.saveSeries(ctx, `UPDATE assets SET weekly_at = ?`, h, closes, at)
}

func (s *Store) SaveMonthly(ctx context.Context, h model.HistoryLook, closes []model.Close, at time.Time) error {
	return s.saveSeries(ctx, `UPDATE assets SET monthly_at = ?`, h, closes, at)
}

func (s *Store) saveSeries(ctx context.Context, set string, h model.HistoryLook, closes []model.Close, at time.Time) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, set+sameHolding, toMicros(at), h.Asset, h.Listing.Symbol, toMicros(h.Made))
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return addCloses(ctx, tx, h.Asset, closes)
	})
}

func (s *Store) MarkHistoryTried(ctx context.Context, h model.HistoryLook, at time.Time) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE assets SET closes_asked = ?`+sameHolding, toMicros(at), h.Asset, h.Listing.Symbol, toMicros(h.Made))
		return err
	})
}

// visibleAsset finds an asset for its owner or for someone it is shared with.
const visibleAsset = ` FROM assets WHERE id = @asset
	AND (owner = @person OR EXISTS (SELECT 1 FROM asset_viewers WHERE asset = @asset AND person = @person))`

// Closes gives the holding's closes, oldest first, to its owner and to those it is shared with.
func (s *Store) Closes(ctx context.Context, person model.Person, asset string) (closes []model.Close, err error) {
	err = s.write(ctx, func(tx *sql.Tx) (err error) {
		var one int
		err = tx.QueryRowContext(ctx, `SELECT 1`+visibleAsset, sql.Named("asset", asset), sql.Named("person", person.ID)).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		closes, err = list(ctx, tx, func(scan func(...any) error) (c model.Close, err error) {
			return c, scan(&c.Day, &c.Price)
		}, `SELECT day, price FROM closes WHERE asset = ? ORDER BY day`, asset)
		return err
	})
	return closes, err
}

// HasHistory says whether both the weekly and the monthly closes of the holding were saved.
func (s *Store) HasHistory(ctx context.Context, person model.Person, asset string) (has bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT weekly_at <> 0 AND monthly_at <> 0`+visibleAsset,
		sql.Named("asset", asset), sql.Named("person", person.ID)).Scan(&has)
	if errors.Is(err, sql.ErrNoRows) {
		return false, model.ErrNotFound
	}
	return has, err
}
