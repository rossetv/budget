package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// The calls of one UTC day. The loop's share is apart from people's, so that no refusal a person meets
// depends on how many symbols are held.
const (
	loopLookups   = 15
	peopleLookups = 10
)

func (s *Store) HeldSymbols(ctx context.Context, round time.Time) (rows []model.PriceRow, err error) {
	err = s.write(ctx, func(tx *sql.Tx) (err error) {
		rows, err = list(ctx, tx, func(scan func(...any) error) (p model.PriceRow, err error) {
			var asked, answered int64
			err = scan(&p.Symbol, &p.Name, &p.Exchange, &p.Currency, &p.Price, &p.Day, &asked, &answered)
			p.AskedAt, p.AnsweredAt = fromMicros(asked), fromMicros(answered)
			return p, err
		}, `WITH of_assets AS (
				SELECT symbol, min(created) AS made, max(first_listed_in) AS listed_in FROM assets
				WHERE symbol IS NOT NULL AND created <= @round GROUP BY symbol
			), held AS (
				SELECT * FROM of_assets UNION ALL SELECT @probe, 0, 'USD' WHERE NOT EXISTS (SELECT 1 FROM of_assets)
			)
			SELECT h.symbol, coalesce(p.name, ''), coalesce(p.exchange, ''), coalesce(nullif(p.listed_in, ''), h.listed_in, ''),
				coalesce(p.price, 0), coalesce(p.day, ''), coalesce(p.asked_at, 0), coalesce(p.answered_at, 0)
			FROM held h LEFT JOIN prices p ON p.symbol = h.symbol
			WHERE coalesce(p.asked_at, 0) < @round
			-- A symbol never asked waits since it was first held, so that new ones do not push back older ones.
			ORDER BY coalesce(p.asked_at, h.made), h.symbol`,
			sql.Named("round", toMicros(round)), sql.Named("probe", model.ProbeSymbol))
		return err
	})
	return rows, err
}

func (s *Store) FirstLooks(ctx context.Context, round time.Time) (looks []model.FirstLook, err error) {
	err = s.write(ctx, func(tx *sql.Tx) (err error) {
		looks, err = list(ctx, tx, func(scan func(...any) error) (f model.FirstLook, err error) {
			var made int64
			err = scan(&f.Asset, &f.Owner, &f.Symbol, &made)
			f.Made = fromMicros(made)
			return f, err
		}, `SELECT id, owner, symbol, created FROM assets
			WHERE symbol IS NOT NULL AND created > ? AND first_asked = 0 ORDER BY created, id`, toMicros(round))
		return err
	})
	return looks, err
}

func (s *Store) SaveFirst(ctx context.Context, f model.FirstLook, p model.PriceRow, daily ...model.Close) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE assets SET first_asked = 1, first_listed_in = nullif(?, ''),
				first_price = nullif(?, 0), first_day = nullif(?, '')
			WHERE id = ? AND symbol = ? AND created = ? AND first_asked = 0`, p.Currency, p.Price, p.Day, f.Asset, f.Symbol, toMicros(f.Made))
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return addDaily(ctx, tx, f.Asset, daily)
	})
}

// SavePrice adds or changes the row of its symbol. What p leaves empty stays as it was, so a listing
// saved before its price never wipes one.
func (s *Store) SavePrice(ctx context.Context, p model.PriceRow) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO prices (symbol, name, exchange, listed_in, price, day, asked_at, answered_at)
			VALUES (?, ?, ?, ?, nullif(?, 0), nullif(?, ''), nullif(?, 0), nullif(?, 0))
			ON CONFLICT (symbol) DO UPDATE SET
				name = coalesce(nullif(excluded.name, ''), name),
				exchange = coalesce(nullif(excluded.exchange, ''), exchange),
				listed_in = coalesce(nullif(excluded.listed_in, ''), listed_in),
				price = coalesce(excluded.price, price),
				day = coalesce(excluded.day, day),
				asked_at = coalesce(excluded.asked_at, asked_at),
				answered_at = coalesce(excluded.answered_at, answered_at)`,
			p.Symbol, p.Name, p.Exchange, p.Currency, p.Price, p.Day, toMicros(p.AskedAt), toMicros(p.AnsweredAt))
		return err
	})
}

func (s *Store) MarkAsked(ctx context.Context, symbol string, at time.Time) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO prices (symbol, asked_at) VALUES (?, ?)
			ON CONFLICT (symbol) DO UPDATE SET asked_at = excluded.asked_at`, symbol, toMicros(at))
		return err
	})
}

// TakeLookup also forgets the earlier days, which nothing reads again.
func (s *Store) TakeLookup(ctx context.Context, day model.Date, forLoop bool) (taken bool, err error) {
	column, share := lookupShare(forLoop)
	err = s.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM price_lookups WHERE day < ?`, day); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO price_lookups (day) VALUES (?)`, day); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE price_lookups SET `+column+` = `+column+` + 1 WHERE day = ? AND `+column+` < ?`, day, share)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		taken = n == 1
		return err
	})
	return taken, err
}

func lookupShare(forLoop bool) (column string, share int) {
	if forLoop {
		return "by_loop", loopLookups
	}
	return "by_people", peopleLookups
}

func (s *Store) EndLookups(ctx context.Context, day model.Date) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO price_lookups (day, by_people, by_loop) VALUES (?, ?, ?)
			ON CONFLICT (day) DO UPDATE SET by_people = excluded.by_people, by_loop = excluded.by_loop`, day, peopleLookups, loopLookups)
		return err
	})
}

func (s *Store) LoopLookupsLeft(ctx context.Context, day model.Date) (left int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT ? - coalesce((SELECT by_loop FROM price_lookups WHERE day = ?), 0)`, loopLookups, day).Scan(&left)
	return left, err
}

func (s *Store) DropUnheld(ctx context.Context) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM prices
			WHERE symbol <> ? AND symbol NOT IN (SELECT symbol FROM assets WHERE symbol IS NOT NULL)`, model.ProbeSymbol)
		return err
	})
}
