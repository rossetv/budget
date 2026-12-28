// Package store keeps the app's own copy of the bank's entries, its people, settings and
// pictures in one SQLite file, the bank sessions in a file of their own, and daily copies.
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

// SQLite's 2 MB is smaller than the file, read anew at every request; more costs about twice its size in
// memory, and a copy of the database as much again.
const cacheKiB = 16 << 10

// Store implements model.Store. Several processes may have the same folder open.
type Store struct {
	dir    string
	db     *sql.DB
	backup sync.Mutex
	now    func() time.Time
	due    func(time.Time, model.Ledger, model.GoalLedger) model.GoalWrites
	// followed is where the ids of purchases that booked went.
	followed successions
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
		// Temporary files would land outside the data folder, and a disconnected bank's entries would
		// stay readable in the file.
		"_pragma": {"busy_timeout(10000)", "foreign_keys(1)", "temp_store(memory)", "secure_delete(1)",
			// A negative size is in KiB, a positive one in pages.
			fmt.Sprintf("cache_size(%d)", -cacheKiB)},
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: query.Encode()}).String())
	if err != nil {
		return nil, err
	}
	// One connection makes callers queue, where several would poll for SQLite's lock.
	db.SetMaxOpenConns(1)
	s := &Store{dir: dir, db: db, now: time.Now}
	if err := s.backUpBeforeUpdate(ctx, versions); err != nil {
		return nil, errors.Join(fmt.Errorf("the database is not updated, as its copy could not be made: %w", err), db.Close())
	}
	if err := s.migrate(ctx, versions); err != nil {
		return nil, errors.Join(fmt.Errorf("open the database: %w", err), db.Close())
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

// SetClock puts another clock in place of the machine's, before the store is used. The program that opens
// the app on a day of its own needs what is added there to be of that day.
func (s *Store) SetClock(now func() time.Time) { s.now = now }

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
	err = q.QueryRowContext(ctx, `SELECT bank_country, bank_name, set_up, track_from, tracking_asked FROM installation`).
		Scan(&i.Bank.Country, &i.Bank.Name, &i.SetUp, &i.TrackFrom, &i.TrackingAsked)
	return i, err
}

func (s *Store) Installation(ctx context.Context) (model.Installation, error) {
	return installation(ctx, s.db)
}

func (s *Store) UpdateInstallation(ctx context.Context, change func(*model.Installation)) error {
	return s.recut(ctx, func(tx *sql.Tx) error {
		i, err := installation(ctx, tx)
		if err != nil {
			return err
		}
		change(&i)
		_, err = tx.ExecContext(ctx, `UPDATE installation SET bank_country = ?, bank_name = ?, set_up = ?, track_from = ?, tracking_asked = ?`,
			i.Bank.Country, i.Bank.Name, i.SetUp, i.TrackFrom, i.TrackingAsked)
		return err
	})
}

// list reads every row, as the one connection can't serve a second query meanwhile.
func list[T any](ctx context.Context, tx *sql.Tx, scan func(scan func(...any) error) (T, error), query string, args ...any) ([]T, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var all []T
	for rows.Next() {
		one, err := scan(rows.Scan)
		if err != nil {
			return nil, err
		}
		all = append(all, one)
	}
	return all, rows.Err()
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
