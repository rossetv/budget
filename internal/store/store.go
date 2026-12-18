// Package store keeps the app's own copy of the bank's entries, its people, settings and
// pictures in one SQLite file, the bank session in a file of its own, and daily copies.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/rossetv/budget/internal/model"
)

const databaseFile = "budget.db"

// Store implements model.Store. Several processes may have the same folder open.
type Store struct {
	dir     string
	db      *sql.DB
	session sync.Mutex
	backup  sync.Mutex
}

var _ model.Store = (*Store)(nil)

// Open opens the data folder, creating what is missing.
func Open(ctx context.Context, dir string) (*Store, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, databaseFile)
	if err := private(path); err != nil {
		return nil, err
	}
	// The journal mode stays SQLite's default and not WAL, whose side file outlives a crash and
	// would be played into a copy put back in place of the database.
	query := url.Values{
		"_txlock": {"immediate"},
		// Temporary files would land outside the data folder.
		"_pragma": {"busy_timeout(10000)", "foreign_keys(1)", "temp_store(memory)"},
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: query.Encode()}).String())
	if err != nil {
		return nil, err
	}
	// One connection makes callers queue, where several would poll for SQLite's lock.
	db.SetMaxOpenConns(1)
	s := &Store{dir: dir, db: db}
	if err := s.migrate(ctx, versions); err != nil {
		return nil, errors.Join(fmt.Errorf("open the database: %w", err), db.Close())
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

// private creates an empty file only its owner can read, or makes an existing one so. SQLite
// gives its side files the same mode.
func private(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return os.Chmod(path, 0o600)
	}
	if err != nil {
		return err
	}
	return f.Close()
}

// moveInto puts a finished file in the place of another, so that a crash leaves the one or the other.
func moveInto(path, finished string) error {
	if err := flush(finished); err != nil {
		return err
	}
	if err := os.Rename(finished, path); err != nil {
		return err
	}
	return flush(filepath.Dir(path))
}

func flush(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

func (s *Store) write(ctx context.Context, do func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := do(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// changeOne runs a statement that must reach a row, and gives ErrNotFound when it does not.
func changeOne(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return model.ErrNotFound
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func installation(ctx context.Context, q querier) (i model.Installation, err error) {
	err = q.QueryRowContext(ctx, `SELECT time_zone, bank_country, bank_name, main FROM installation`).
		Scan(&i.TimeZone, &i.Bank.Country, &i.Bank.Name, &i.Main)
	return i, err
}

func (s *Store) Installation(ctx context.Context) (model.Installation, error) {
	return installation(ctx, s.db)
}

// UpdateInstallation must not be given a change that calls the store: it would wait for itself.
func (s *Store) UpdateInstallation(ctx context.Context, change func(*model.Installation)) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		i, err := installation(ctx, tx)
		if err != nil {
			return err
		}
		change(&i)
		_, err = tx.ExecContext(ctx, `UPDATE installation SET time_zone = ?, bank_country = ?, bank_name = ?`,
			i.TimeZone, i.Bank.Country, i.Bank.Name)
		return err
	})
}

func (s *Store) SetMain(ctx context.Context, hash string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		err := changeOne(ctx, tx, `UPDATE installation SET main = ?1 WHERE main <> ?1`, hash)
		if errors.Is(err, model.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE sync SET last_success = 0, balance = 0`)
		return err
	})
}

func (s *Store) Sync(ctx context.Context) (model.Sync, error) {
	var y model.Sync
	var success, try, next int64
	err := s.db.QueryRowContext(ctx, `SELECT last_success, last_try, next_try, failures, ended, balance FROM sync`).
		Scan(&success, &try, &next, &y.Failures, &y.Ended, &y.Balance)
	y.LastSuccess, y.LastTry, y.NextTry = fromMicros(success), fromMicros(try), fromMicros(next)
	return y, err
}

func (s *Store) SaveSync(ctx context.Context, account string, y model.Sync) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if err := stillShown(ctx, tx, account); err != nil {
			return err
		}
		return saveSync(ctx, tx, y)
	})
}

// stillShown gives ErrNotShown when the admin chose another account while this one was read.
func stillShown(ctx context.Context, tx *sql.Tx, account string) error {
	i, err := installation(ctx, tx)
	if err == nil && i.Main != account {
		return model.ErrNotShown
	}
	return err
}

func saveSync(ctx context.Context, tx *sql.Tx, y model.Sync) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE sync SET last_success = ?, last_try = ?, next_try = ?, failures = ?, ended = ?, balance = ?`,
		toMicros(y.LastSuccess), toMicros(y.LastTry), toMicros(y.NextTry), y.Failures, y.Ended, y.Balance)
	return err
}

func toMicros(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMicro()
}

func fromMicros(n int64) time.Time {
	if n == 0 {
		return time.Time{}
	}
	return time.UnixMicro(n).UTC()
}
