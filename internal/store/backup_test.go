package store

import (
	"bytes"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func backups(t *testing.T, s *Store) []string {
	t.Helper()
	var names []string
	for _, f := range get[[]os.DirEntry](t)(os.ReadDir(filepath.Join(s.dir, backupFolder))) {
		names = append(names, f.Name())
	}
	return names
}

func TestACopyPutInPlaceOfTheDatabaseHasTheData(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	get[model.Person](t)(s.Claim(t.Context(), "alex@example.com"))
	sam := add(t, s, "Sam", "2222")
	must(t, s.SavePicture(t.Context(), sam.ID, []byte("picture")))
	read(t, s, id, entry("a", "BOOK", 100), entry("", "PDNG", 200))
	must(t, s.Backup(t.Context(), "2026-03-02"))
	people, entries := get[[]model.Person](t)(s.People(t.Context())), brief(t, s)

	copied := get[[]byte](t)(os.ReadFile(filepath.Join(s.dir, "backups", "budget-2026-03-02.db")))
	dir := t.TempDir()
	lost := open(t, dir)
	get[model.Person](t)(lost.Claim(t.Context(), "somebody@example.com"))
	must(t, lost.Close())
	must(t, os.WriteFile(filepath.Join(dir, databaseFile), copied, 0o600))

	restored := open(t, dir)
	equal(t, get[[]model.Person](t)(restored.People(t.Context())), people)
	equal(t, brief(t, restored), entries)
	equal(t, string(get[[]byte](t)(restored.Picture(t.Context(), sam.ID))), "picture")
	// A copy comes without the session, so the bank must be approved again.
	equal(t, ledger(t, restored).Connections[0].Ended, true)
	read(t, restored, id, entry("a", "BOOK", 100), entry("b", "BOOK", 300))
	equal(t, len(brief(t, restored)), 2)
}

func TestTheSessionsAreInNoCopy(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	session := approval("secret-approval-id", account(main, "Main", "EUR"))
	session.Accounts[0].UID = "secret-account-uid"
	get[int64](t)(s.SaveApproval(t.Context(), id, exampleBank, session))
	read(t, s, id, entry("a", "BOOK", 100))
	must(t, s.Backup(t.Context(), "2026-03-02"))

	holding := 0
	must(t, filepath.WalkDir(s.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		for _, secret := range []string{session.ID, session.Accounts[0].UID} {
			if bytes.Contains(data, []byte(secret)) {
				holding++
				if d.Name() != "session.json" {
					t.Errorf("%s holds part of the session", path)
				}
			}
		}
		return err
	}))
	equal(t, holding, 2)
}

func TestTheNewestFourteenCopiesAreKept(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	folder := filepath.Join(s.dir, backupFolder)
	must(t, os.Mkdir(folder, 0o700))
	must(t, os.WriteFile(filepath.Join(folder, "budget-before-the-move.db"), nil, 0o600))
	first := model.Date("2026-02-20")
	for i := range 16 {
		must(t, s.Backup(t.Context(), first.AddDays(i)))
	}
	must(t, s.Backup(t.Context(), first.AddDays(15)))

	var want []string
	for i := 2; i < 16; i++ {
		want = append(want, "budget-"+string(first.AddDays(i))+".db")
	}
	equal(t, backups(t, s), append(want, "budget-before-the-move.db"))
}

func TestACopyThatFailsRemovesNoOlderOneAndCanBeMadeLater(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	first := model.Date("2026-02-20")
	for i := range 14 {
		must(t, s.Backup(t.Context(), first.AddDays(i)))
	}
	before := backups(t, s)
	must(t, s.Close())
	if s.Backup(t.Context(), first.AddDays(14)) == nil {
		t.Fatal("a copy of a closed database was made")
	}
	equal(t, backups(t, s), before)

	// As a crash in the middle of a copy leaves it.
	must(t, os.WriteFile(filepath.Join(dir, backupFolder, "unfinished.db"), []byte("half a copy"), 0o600))
	must(t, open(t, dir).Backup(t.Context(), first.AddDays(14)))
	equal(t, backups(t, s), append(before[1:], "budget-2026-03-06.db"))
}

func TestAnUpdateKeepsACopyOfTheOldFormFirstAndNotWhenThereIsNothingToUpdate(t *testing.T) {
	t.Parallel()
	fresh := t.TempDir()
	_ = open(t, fresh).Close()
	open(t, fresh)
	if _, err := os.Stat(filepath.Join(fresh, backupFolder)); err == nil {
		t.Error("a new or current database was copied")
	}

	dir := versionOne(t, ``)
	s := open(t, dir)
	name := filepath.Join(dir, backupFolder, "budget-version-1.db")
	copied := get[[]byte](t)(os.ReadFile(name))
	if !strings.HasPrefix(string(copied), "SQLite format 3") {
		t.Fatal("the copy is no database")
	}
	// the copy holds the old form: opening it updates it again, from version one
	again := t.TempDir()
	must(t, os.WriteFile(filepath.Join(again, databaseFile), copied, 0o600))
	var have int
	must(t, open(t, again).db.QueryRow(`PRAGMA user_version`).Scan(&have))
	if have != len(versions) {
		t.Errorf("the copy was at version %d", have)
	}
	// it is the newest copy from before an update, so the daily ones do not push it out
	first := model.Date("2026-03-01")
	for i := range 20 {
		must(t, s.Backup(t.Context(), first.AddDays(i)))
	}
	if _, err := os.Stat(name); err != nil {
		t.Errorf("the copy was thinned out: %v", err)
	}
}

// expire makes a folder of copies, each written the given number of days after a fixed instant, has
// the app thin it out, and returns what is left. The daily copies are written on days 1 to dailies.
func expire(t *testing.T, dailies int, others map[string]int) []string {
	t.Helper()
	s := open(t, t.TempDir())
	folder := filepath.Join(s.dir, backupFolder)
	must(t, os.Mkdir(folder, 0o700))
	start := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	written := func(name string, day int) {
		at := start.AddDate(0, 0, day)
		must(t, os.Chtimes(filepath.Join(folder, name), at, at))
	}
	first := model.Date("2026-03-02")
	for i := range dailies {
		name := backupName(first.AddDays(i))
		must(t, os.WriteFile(filepath.Join(folder, name), nil, 0o600))
		written(name, i+1)
	}
	for name, day := range others {
		if strings.HasSuffix(name, "/") {
			must(t, os.Mkdir(filepath.Join(folder, name), 0o700))
		} else {
			must(t, os.WriteFile(filepath.Join(folder, name), nil, 0o600))
		}
		written(name, day)
	}
	// that day's copy is there, so this only thins out
	must(t, s.Backup(t.Context(), first.AddDays(dailies-1)))
	return slices.DeleteFunc(backups(t, s), func(name string) bool {
		_, other := others[name]
		_, folder := others[name+"/"]
		return !other && !folder
	})
}

func TestACopyFromBeforeAnUpdateGoesOnceOlderThanTheOldestDailyCopyKept(t *testing.T) {
	t.Parallel()
	// 15 daily copies, so the oldest one kept is from day 2
	left := expire(t, 15, map[string]int{
		"budget-version-1.db":     -30,
		"budget-version-2.db":     1,
		"budget-version-3.db":     3,
		"budget-version-4.db":     4,
		"budget-version-05.db":    -30,
		"budget-version-6.db.old": -30,
		"budget-version-7.db/":    -30,
		"budget-version-own.db":   -30,
	})
	equal(t, left, []string{
		"budget-version-05.db", "budget-version-3.db", "budget-version-4.db", "budget-version-6.db.old",
		"budget-version-7.db", "budget-version-own.db",
	})
}

func TestTheNewestCopyFromBeforeAnUpdateStaysHoweverOld(t *testing.T) {
	t.Parallel()
	// newest by the file's time, which after a copy was put back need not be the highest version
	left := expire(t, 14, map[string]int{"budget-version-4.db": -10, "budget-version-9.db": -40})
	equal(t, left, []string{"budget-version-4.db"})
}

func TestNoCopyFromBeforeAnUpdateGoesWhileThereAreFewerThanFourteenDailyCopies(t *testing.T) {
	t.Parallel()
	left := expire(t, 13, map[string]int{"budget-version-1.db": -40, "budget-version-2.db": -30})
	equal(t, left, []string{"budget-version-1.db", "budget-version-2.db"})
}

func TestAnUpdateThatCannotBeCopiedDoesNotStart(t *testing.T) {
	t.Parallel()
	dir := versionOne(t, ``)
	must(t, os.WriteFile(filepath.Join(dir, backupFolder), nil, 0o600))
	if s, err := Open(t.Context(), dir); err == nil {
		_ = s.Close()
		t.Fatal("it updated without a copy")
	}
	db := get[*sql.DB](t)(sql.Open("sqlite", filepath.Join(dir, databaseFile)))
	defer func() { _ = db.Close() }()
	var have int
	must(t, db.QueryRow(`PRAGMA user_version`).Scan(&have))
	if have != 1 {
		t.Errorf("the database went to version %d", have)
	}
}

func TestACopyBeforeAnUpdateOfADatabaseLeftByACrashHoldsTheDataBeforeTheCrash(t *testing.T) {
	t.Parallel()
	dir := versionOne(t, ``)
	// A transaction that spills to the file is cut off by copying the files while it runs.
	db := get[*sql.DB](t)(sql.Open("sqlite", filepath.Join(dir, databaseFile)))
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	_, err := db.Exec(`PRAGMA cache_size = 1`)
	must(t, err)
	tx := get[*sql.Tx](t)(db.Begin())
	_, err = tx.Exec(`CREATE TABLE junk (b TEXT)`)
	must(t, err)
	for range 200 {
		_, err = tx.Exec(`INSERT INTO junk VALUES (?)`, strings.Repeat("x", 500))
		must(t, err)
	}
	crashed := t.TempDir()
	for _, name := range []string{databaseFile, databaseFile + "-journal"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		must(t, err)
		must(t, os.WriteFile(filepath.Join(crashed, name), data, 0o600))
	}
	must(t, tx.Rollback())
	if _, err := os.Stat(filepath.Join(crashed, databaseFile+"-journal")); err != nil {
		t.Fatal("no journal was left")
	}
	open(t, crashed)
	copied := get[[]byte](t)(os.ReadFile(filepath.Join(crashed, backupFolder, "budget-version-1.db")))
	again := t.TempDir()
	must(t, os.WriteFile(filepath.Join(again, databaseFile), copied, 0o600))
	var junk int
	must(t, open(t, again).db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name = 'junk'`).Scan(&junk))
	if junk != 0 {
		t.Error("the copy holds what the cut-off transaction wrote")
	}
}
