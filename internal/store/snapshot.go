package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"

	"github.com/rossetv/budget/internal/model"
)

// Reading the whole ledger costs most of a page, so the last one read is kept. Nothing that writes has to say
// so: before each use the stamp of what it was read from is taken again and compared.

// stamp changes with everything a ledger is read from. It can change without the ledger changing, as after a
// write that was rolled back, never the other way round.
type stamp struct {
	// connection counts the connections opened: the counters below belong to one and start again on the next.
	connection int64
	others     int64  // PRAGMA data_version: another connection, or another process, has committed
	rows       int64  // total_changes(): this connection has written a row
	schema     int64  // PRAGMA schema_version: a table has changed, which writes no row that is counted
	sessions   string // the session file, which is not in the database
}

type snapshot struct {
	stamp  stamp
	ledger model.Ledger // shared: it leaves the store only as a clone
}

// connector opens the database's connections and counts them.
type connector struct {
	driver driver.Driver
	name   string
	opened atomic.Int64
}

func (c *connector) Connect(context.Context) (driver.Conn, error) {
	c.opened.Add(1)
	return c.driver.Open(c.name)
}

func (c *connector) Driver() driver.Driver { return c.driver }

// openDatabase is sql.Open, with the connections counted.
func openDatabase(name string) (*sql.DB, *connector, error) {
	// Opens nothing: it is how the registered driver is had.
	db, err := sql.Open("sqlite", name)
	if err != nil {
		return nil, nil, err
	}
	c := &connector{driver: db.Driver(), name: name}
	if err := db.Close(); err != nil {
		return nil, nil, err
	}
	return sql.OpenDB(c), c, nil
}

// stampNow must be asked inside the transaction that reads what it stamps. That one holds the only connection
// and, being immediate, keeps other processes from committing meanwhile.
func (s *Store) stampNow(ctx context.Context, tx *sql.Tx) (at stamp, err error) {
	at.connection = s.connections.opened.Load()
	if err := tx.QueryRowContext(ctx, `SELECT d.data_version, total_changes(), v.schema_version
		FROM pragma_data_version AS d, pragma_schema_version AS v`).Scan(&at.others, &at.rows, &at.schema); err != nil {
		return at, err
	}
	data, err := os.ReadFile(filepath.Join(s.dir, sessionFile))
	if errors.Is(err, fs.ErrNotExist) {
		return at, nil
	}
	// The mark tells an empty file, which cannot be read, from none.
	at.sessions = "=" + string(data)
	return at, err
}

// unchanged is ledger for a transaction that has written nothing, from memory where nothing it is read from has
// changed. What it gives is shared, so only a clone of it may leave the store.
func (s *Store) unchanged(ctx context.Context, tx *sql.Tx) (model.Ledger, error) {
	at, err := s.stampNow(ctx, tx)
	if err != nil {
		return model.Ledger{}, err
	}
	if last := s.last.Load(); last != nil && last.stamp == at {
		return last.ledger, nil
	}
	// The old one can be collected while the new one is read.
	s.last.Store(nil)
	l, err := s.ledger(ctx, tx)
	if err != nil {
		return model.Ledger{}, err
	}
	s.last.Store(&snapshot{at, l})
	return l, nil
}

// cloneLedger copies everything a caller could write to, so that no caller can change what the next one reads.
func cloneLedger(l model.Ledger) model.Ledger {
	l.Connections = slices.Clone(l.Connections)
	l.Accounts = slices.Clone(l.Accounts)
	for i := range l.Accounts {
		a := &l.Accounts[i]
		a.Viewers = slices.Clone(a.Viewers)
	}
	l.Entries = slices.Clone(l.Entries)
	for i := range l.Entries {
		e := &l.Entries[i]
		e.Text = slices.Clone(e.Text)
		e.Exchange = clonePointer(e.Exchange)
		e.Raw = slices.Clone(e.Raw)
		e.Category = clonePointer(e.Category)
	}
	l.Traces = slices.Clone(l.Traces)
	l.Budgets = slices.Clone(l.Budgets)
	l.Kept.Moves = slices.Clone(l.Kept.Moves)
	l.Kept.Periods = slices.Clone(l.Kept.Periods)
	for i := range l.Kept.Periods {
		p := &l.Kept.Periods[i]
		p.Budget = clonePointer(p.Budget)
	}
	l.Categories = slices.Clone(l.Categories)
	l.Merchants = slices.Clone(l.Merchants)
	for i := range l.Merchants {
		m := &l.Merchants[i]
		m.IncomeCategoryID = clonePointer(m.IncomeCategoryID)
	}
	l.Exclusions = maps.Clone(l.Exclusions)
	return l
}

func clonePointer[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
