package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// Assets gives the person's own things kept by hand and those they are ticked on, oldest first.
func (s *Store) Assets(ctx context.Context, person model.Person) ([]model.Asset, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.owner, a.kind, a.name, COALESCE(a.symbol, ''), COALESCE(a.exchange, ''),
			a.currency, COALESCE(a.units, 0), a.counted_on, COALESCE(a.price, 0), COALESCE(a.amount, 0), a.set_on, a.created,
			p.symbol, p.name, p.exchange, p.listed_in, COALESCE(p.price, 0), COALESCE(p.day, ''), p.asked_at, p.answered_at,
			COALESCE(a.first_listed_in, ''), COALESCE(a.first_price, 0), COALESCE(a.first_day, ''),
			COALESCE((SELECT group_concat(person) FROM asset_viewers WHERE asset = a.id AND a.owner = @person), '')
		FROM assets a
		LEFT JOIN prices p ON p.symbol = a.symbol AND p.answered_at >= a.created
		WHERE a.owner = @person OR EXISTS (SELECT 1 FROM asset_viewers WHERE asset = a.id AND person = @person)
		ORDER BY a.created, a.id`, sql.Named("person", person.ID))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var all []model.Asset
	for rows.Next() {
		var a model.Asset
		var q, first model.PriceRow
		var symbol, name, exchange, listed sql.NullString
		var asked, answered sql.NullInt64
		var created int64
		var viewers string
		if err := rows.Scan(&a.ID, &a.Owner, &a.Kind, &a.Name, &a.Symbol, &a.Exchange, &a.Currency, &a.Counted, &a.CountedOn,
			&a.Price,
			&a.Amount, &a.SetOn, &created, &symbol, &name, &exchange, &listed, &q.Price, &q.Day, &asked, &answered,
			&first.Currency, &first.Price, &first.Day, &viewers); err != nil {
			return nil, err
		}
		a.Created = fromMicros(created)
		if a.Viewers, err = ids(viewers); err != nil {
			return nil, err
		}
		// Its own first price stands while its day is the later one. The shared row is left as it is, or
		// others would learn who else holds the symbol.
		if first.Price != 0 && (!symbol.Valid || first.Day > q.Day) {
			first.Symbol = a.Symbol
			a.Quote = &first
		} else if symbol.Valid {
			q.Listing = model.Listing{Symbol: symbol.String, Name: name.String, Exchange: exchange.String, Currency: listed.String}
			q.AskedAt, q.AnsweredAt = fromMicros(asked.Int64), fromMicros(answered.Int64)
			a.Quote = &q
		}
		all = append(all, a)
	}
	return all, rows.Err()
}

// ids reads the ids group_concat joined, in order.
func ids(joined string) ([]int64, error) {
	var out []int64
	for one := range strings.SplitSeq(joined, ",") {
		if one == "" {
			continue
		}
		id, err := strconv.ParseInt(one, 10, 64)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	slices.Sort(out)
	return out, nil
}

// AddAsset keeps a thing for the person and gives its id. The input has been checked.
func (s *Store) AddAsset(ctx context.Context, person model.Person, a model.AssetInput) (string, error) {
	id := rand.Text()
	err := s.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO assets (id, owner, kind, name, symbol, exchange, currency, units, counted_on, price, amount, set_on, created)
			VALUES (@id, @owner, @kind, @name, NULLIF(@symbol, ''), NULLIF(@exchange, ''), @currency, NULLIF(@units, 0),
				CASE WHEN @kind = 'shares' THEN @seton ELSE '' END, NULLIF(@price, 0),
				CASE WHEN @kind = 'shares' THEN NULL ELSE @amount END, @seton, @created)`,
			assetArgs(person, id, a, s.now())...)
		return err
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func assetArgs(person model.Person, id string, a model.AssetInput, now time.Time) []any {
	return []any{
		sql.Named("id", id), sql.Named("owner", person.ID), sql.Named("kind", a.Kind), sql.Named("name", a.Name),
		sql.Named("symbol", a.Symbol), sql.Named("exchange", a.Exchange), sql.Named("currency", a.Currency),
		sql.Named("units", a.Counted), sql.Named("price", a.Price), sql.Named("amount", a.Amount),
		sql.Named("seton", a.SetOn), sql.Named("created", toMicros(now)),
	}
}

// samePrice is whether a changed asset keeps the price that was looked up for it.
const samePrice = `COALESCE(symbol, '') = @symbol AND (currency = @currency OR @symbol = '')`

// ChangeAsset keeps the day a typed price or a value was set on unless it changes, and the count's day unless
// the units change. Shares given another symbol or currency count as made now, so that no price from before is
// shown. Shares with purchases or sales keep their units, their currency and, unless the price is typed from
// now on, their symbol.
func (s *Store) ChangeAsset(ctx context.Context, person model.Person, id string, a model.AssetInput) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var kind model.AssetKind
		var symbol, currency string
		var units model.Units
		var moved bool
		err := tx.QueryRowContext(ctx, `SELECT kind, COALESCE(symbol, ''), currency, COALESCE(units, 0),
				EXISTS (SELECT 1 FROM share_moves WHERE asset = assets.id)
			FROM assets WHERE id = ? AND owner = ?`, id, person.ID).Scan(&kind, &symbol, &currency, &units, &moved)
		if errors.Is(err, sql.ErrNoRows) {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		if moved {
			if a.Kind != kind || a.Currency != currency || a.Symbol != symbol && a.Symbol != "" {
				return model.ErrTickerFixed
			}
			if a.Counted != units {
				return model.ErrUnitsFixed
			}
		}
		if a.Symbol != symbol || a.Currency != currency {
			if _, err := tx.ExecContext(ctx, `DELETE FROM closes WHERE asset = ?`, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE assets SET closes_asked = 0, weekly_at = 0, monthly_at = 0 WHERE id = ?`, id); err != nil {
				return err
			}
		}
		// The right-hand sides all read the row as it was.
		return changeOne(ctx, tx, `UPDATE assets SET
				set_on = CASE WHEN kind = @kind AND currency = @currency AND COALESCE(symbol, '') = @symbol
					AND COALESCE(price, 0) = @price AND (@kind = 'shares' OR amount = @amount) THEN set_on ELSE @seton END,
				counted_on = CASE WHEN @kind <> 'shares' THEN '' WHEN COALESCE(units, 0) = @units THEN counted_on ELSE @seton END,
				created = CASE WHEN `+samePrice+` THEN created ELSE @created END,
				first_asked = CASE WHEN `+samePrice+` THEN first_asked ELSE 0 END,
				first_listed_in = CASE WHEN `+samePrice+` THEN first_listed_in END,
				first_price = CASE WHEN `+samePrice+` THEN first_price END,
				first_day = CASE WHEN `+samePrice+` THEN first_day END,
				kind = @kind, name = @name, symbol = NULLIF(@symbol, ''), exchange = NULLIF(@exchange, ''), currency = @currency,
				units = NULLIF(@units, 0), price = NULLIF(@price, 0), amount = CASE WHEN @kind = 'shares' THEN NULL ELSE @amount END
			WHERE id = @id AND owner = @owner`, assetArgs(person, id, a, s.now())...)
	})
}

// RemoveAsset removes the person's own thing.
func (s *Store) RemoveAsset(ctx context.Context, person model.Person, id string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		return changeOne(ctx, tx, `DELETE FROM assets WHERE id = ? AND owner = ?`, id, person.ID)
	})
}

// SetAssetViewers ticks these people and no others.
func (s *Store) SetAssetViewers(ctx context.Context, person model.Person, id string, people []int64, was ...[]int64) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM assets WHERE id = ? AND owner = ?`, id, person.ID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return model.ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := stillTicked(ctx, tx, was, `SELECT person FROM asset_viewers WHERE asset = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM asset_viewers WHERE asset = ?`, id); err != nil {
			return err
		}
		for _, p := range people {
			if p == person.ID {
				return model.ErrNotFound
			}
			err := tx.QueryRowContext(ctx, `SELECT 1 FROM people WHERE id = ?`, p).Scan(&one)
			if errors.Is(err, sql.ErrNoRows) {
				return model.ErrNotFound
			}
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO asset_viewers (asset, person) VALUES (?, ?)`, id, p); err != nil {
				return err
			}
		}
		return nil
	})
}
