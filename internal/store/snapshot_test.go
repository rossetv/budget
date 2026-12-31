package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// loaded reads the ledger past what is kept.
func loaded(t *testing.T, s *Store) (l model.Ledger) {
	t.Helper()
	must(t, s.write(t.Context(), func(tx *sql.Tx) (err error) {
		l, err = s.ledger(t.Context(), tx)
		return err
	}))
	return l
}

// other is a second connection to the same database, as another process would have.
func other(t *testing.T, s *Store) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(s.dir, databaseFile)+"?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)")
	must(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func exec(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), query)
	must(t, err)
}

// reconnect has database/sql give up the connection, so that the next use opens another.
func reconnect(t *testing.T, s *Store) {
	t.Helper()
	conn, err := s.db.Conn(t.Context())
	must(t, err)
	wantErr(t, conn.Raw(func(any) error { return driver.ErrBadConn }), driver.ErrBadConn)
	_ = conn.Close()
}

// Each write is made with a ledger already kept, and the next read must be the one a fresh load gives.
func TestAWriteOfAnyKindIsSeenByTheNextRead(t *testing.T) {
	t.Parallel()
	const merchant = `INSERT INTO merchants (merchant, custom) VALUES ('shop', 'One')`
	for name, c := range map[string]struct {
		before string
		write  func(*testing.T, *Store)
	}{
		"insert": {write: func(t *testing.T, s *Store) { exec(t, s.db, merchant) }},
		"update": {merchant, func(t *testing.T, s *Store) { exec(t, s.db, `UPDATE merchants SET custom = 'Two'`) }},
		"upsert": {merchant, func(t *testing.T, s *Store) {
			exec(t, s.db, merchant+` ON CONFLICT (merchant) DO UPDATE SET custom = 'Two'`)
		}},
		"delete of every row":  {merchant, func(t *testing.T, s *Store) { exec(t, s.db, `DELETE FROM merchants`) }},
		"delete that cascades": {write: func(t *testing.T, s *Store) { exec(t, s.db, `DELETE FROM connections`) }},
		"a changed table": {merchant, func(t *testing.T, s *Store) {
			exec(t, s.db, `DROP TABLE merchants; CREATE TABLE merchants (merchant TEXT, custom TEXT, category INTEGER, income_category INTEGER)`)
		}},
		"a migration": {merchant, func(t *testing.T, s *Store) {
			must(t, s.migrate(t.Context(), append(versions[:len(versions):len(versions)], `UPDATE merchants SET custom = 'Two'`)))
		}},
		"a write through the store": {write: func(t *testing.T, s *Store) { must(t, s.AddCategory(t.Context(), "Garden", "home")) }},
		"another connection":        {write: func(t *testing.T, s *Store) { exec(t, other(t, s), merchant) }},
		"another connection changes a table": {merchant, func(t *testing.T, s *Store) {
			exec(t, other(t, s), `ALTER TABLE merchants RENAME COLUMN custom TO was; ALTER TABLE merchants ADD COLUMN custom TEXT NOT NULL DEFAULT ''`)
		}},
		"the session file": {write: func(t *testing.T, s *Store) { must(t, os.Remove(filepath.Join(s.dir, sessionFile))) }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, _ := connected(t)
			if c.before != "" {
				exec(t, s.db, c.before)
			}
			was := ledger(t, s)
			c.write(t, s)
			now := ledger(t, s)
			if reflect.DeepEqual(now, was) {
				t.Fatal("the write changed nothing that could be seen")
			}
			equal(t, now, loaded(t, s))
		})
	}
}

// A new connection counts from the start again, and can come to the very numbers the old one stood at.
func TestAWriteIsSeenThoughTheConnectionIsReplaced(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	reconnect(t, s)
	was := ledger(t, s)
	exec(t, other(t, s), `INSERT INTO merchants (merchant, custom) VALUES ('shop', 'One')`)
	reconnect(t, s)
	if now := ledger(t, s); len(now.Merchants) != len(was.Merchants)+1 {
		t.Fatalf("got the merchants %+v", now.Merchants)
	}
}

func TestTheLedgerIsReadAgainOnlyAfterAChange(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	ledger(t, s)
	first := s.last.Load()
	ledger(t, s)
	get[model.Installation](t)(s.Installation(t.Context()))
	_, _, err := s.ReadGoals(t.Context())
	must(t, err)
	if s.last.Load() != first {
		t.Fatal("an unchanged database was read again")
	}
	must(t, s.AddCategory(t.Context(), "Garden", "home"))
	ledger(t, s)
	if s.last.Load() == first {
		t.Fatal("a changed database was not read again")
	}
}

func TestARolledBackWriteIsNotSeen(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	was := ledger(t, s)
	refused := errors.New("refused")
	wantErr(t, s.write(t.Context(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE installation SET set_up = 1`); err != nil {
			return err
		}
		// Inside the transaction the write is there to be read, and must not be what is kept.
		l, err := s.ledger(t.Context(), tx)
		if err != nil || !l.Installation.SetUp {
			t.Errorf("inside the transaction: %v, %v", l.Installation, err)
		}
		return refused
	}), refused)
	equal(t, ledger(t, s), was)
}

// A read asked for while a transaction has written and not committed waits for it.
func TestAReadDuringAWriteSeesWhatWasCommitted(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	ledger(t, s)
	got := make(chan model.Ledger)
	must(t, s.write(t.Context(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE installation SET set_up = 1`); err != nil {
			return err
		}
		go func() {
			l, err := s.Ledger(context.Background())
			if err != nil {
				t.Error(err)
			}
			got <- l
		}()
		return nil
	}))
	if l := <-got; !l.Installation.SetUp {
		t.Fatal("the read gave the ledger from before the write")
	}
}

func TestReadersAtOnceSeeEveryCommitAndShareNothing(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	var writers, readers sync.WaitGroup
	done := make(chan struct{})
	for range 4 {
		readers.Go(func() {
			seen := 0
			for {
				select {
				case <-done:
					return
				default:
				}
				l, _, err := s.ReadGoals(context.Background())
				if err != nil {
					t.Error(err)
					return
				}
				if len(l.Categories) < seen {
					t.Errorf("%d categories after %d", len(l.Categories), seen)
					return
				}
				seen = len(l.Categories)
				for i := range l.Accounts {
					l.Accounts[i].Name = "written over"
				}
			}
		})
	}
	had := len(ledger(t, s).Categories)
	writers.Go(func() {
		for i := range 30 {
			if err := s.AddCategory(context.Background(), string(rune('A'+i)), "home"); err != nil {
				t.Error(err)
				return
			}
			l, err := s.Ledger(context.Background())
			if err != nil || len(l.Categories) != had+i+1 {
				t.Errorf("after write %d: %d categories, %v", i+1, len(l.Categories), err)
				return
			}
		}
	})
	writers.Wait()
	close(done)
	readers.Wait()
	equal(t, ledger(t, s), loaded(t, s))
}

// Every slice, map and pointer of a Ledger, those added later included, must be the caller's own.
func TestACloneOfALedgerSharesNothing(t *testing.T) {
	t.Parallel()
	var l model.Ledger
	fill(reflect.ValueOf(&l).Elem())
	clone := cloneLedger(l)
	equal(t, clone, l)
	apart(t, "Ledger", reflect.ValueOf(l), reflect.ValueOf(clone))
}

// fill puts one element in every slice and map and something behind every pointer.
func fill(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem())
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0))
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		value := reflect.New(v.Type().Elem()).Elem()
		fill(value)
		v.SetMapIndex(reflect.Zero(v.Type().Key()), value)
	case reflect.Array:
		for i := range v.Len() {
			fill(v.Index(i))
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				fill(v.Field(i))
			}
		}
	}
}

func apart(t *testing.T, path string, a, b reflect.Value) {
	t.Helper()
	switch a.Kind() {
	case reflect.Pointer:
		if a.Pointer() == b.Pointer() {
			t.Errorf("%s is shared", path)
		}
		apart(t, path, a.Elem(), b.Elem())
	case reflect.Slice:
		if a.Pointer() == b.Pointer() {
			t.Errorf("%s is shared", path)
		}
		apart(t, path+"[0]", a.Index(0), b.Index(0))
	case reflect.Map:
		if a.Pointer() == b.Pointer() {
			t.Errorf("%s is shared", path)
		}
		for _, k := range a.MapKeys() {
			apart(t, path+"[]", a.MapIndex(k), b.MapIndex(k))
		}
	case reflect.Array:
		for i := range a.Len() {
			apart(t, path, a.Index(i), b.Index(i))
		}
	case reflect.Interface, reflect.Chan, reflect.Func:
		t.Errorf("%s is of a kind cloneLedger was not written for", path)
	case reflect.Struct:
		for i := range a.NumField() {
			if f := a.Type().Field(i); f.IsExported() {
				apart(t, path+"."+f.Name, a.Field(i), b.Field(i))
			}
		}
	}
}
