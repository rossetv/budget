package store

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	shown = "hash-shown"
	other = "hash-other"
)

var noon = time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func get[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		must(t, err)
		return v
	}
}

func wantErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got the error %v, want %v", got, want)
	}
}

func equal[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestOnlyTheOwnerCanReadWhatIsStored(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "data")
	must(t, os.Mkdir(dir, 0o700))
	must(t, os.WriteFile(filepath.Join(dir, databaseFile), nil, 0o644))
	s := open(t, dir)
	must(t, s.SaveSession(t.Context(), model.Session{ID: "approval"}))
	must(t, s.Backup(t.Context(), "2026-03-02"))

	// SQLite's side file is there only during a change.
	tx, err := s.db.Begin()
	must(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`UPDATE installation SET main = 'x'`)
	must(t, err)

	files := 0
	must(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s has mode %v", d.Name(), info.Mode())
		}
		if !d.IsDir() {
			files++
		}
		return nil
	}))
	equal(t, files, 4)
}

func TestALaterVersionKeepsTheData(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	get[model.Person](t)(s.Claim(t.Context(), "alex@example.com"))

	later := append(versions[:len(versions):len(versions)], `ALTER TABLE people ADD COLUMN nickname TEXT NOT NULL DEFAULT 'none'`)
	must(t, s.migrate(t.Context(), later))
	must(t, s.migrate(t.Context(), later))

	var email, nickname string
	must(t, s.db.QueryRow(`SELECT email, nickname FROM people`).Scan(&email, &nickname))
	equal(t, email+" "+nickname, "alex@example.com none")
}

func TestAVersionThatFailsLeavesTheDatabaseAsItWas(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	bad := append(versions[:len(versions):len(versions)], `DROP TABLE traces; DROP TABLE missing;`)
	if s.migrate(t.Context(), bad) == nil {
		t.Fatal("a schema change that failed was accepted")
	}
	get[[]model.Trace](t)(open(t, dir).Traces(t.Context(), ""))
}

func TestADatabaseFromANewerVersionIsRefusedUntouched(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	_, err := s.db.Exec(`PRAGMA user_version = 99`)
	must(t, err)
	must(t, s.Close())
	before := get[[]byte](t)(os.ReadFile(filepath.Join(dir, databaseFile)))

	_, err = Open(t.Context(), dir)
	wantErr(t, err, errNewer)
	if !bytes.Equal(before, get[[]byte](t)(os.ReadFile(filepath.Join(dir, databaseFile)))) {
		t.Error("the file was changed")
	}
}

func TestTheInstallationKeepsTheShownAccountApart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	must(t, s.SetMain(t.Context(), shown))
	must(t, s.UpdateInstallation(t.Context(), func(i *model.Installation) {
		i.TimeZone = "Europe/Dublin"
		i.Bank = model.BankID{Country: "IE", Name: "Example Bank"}
		i.Main = other
	}))
	must(t, s.Close())

	equal(t, get[model.Installation](t)(open(t, dir).Installation(t.Context())), model.Installation{
		TimeZone: "Europe/Dublin", Bank: model.BankID{Country: "IE", Name: "Example Bank"}, Main: shown,
	})
}

func TestChoosingAnotherAccountForgetsTheLastFiguresButNotARefusal(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	must(t, s.SetMain(t.Context(), shown))
	stood := model.Sync{LastSuccess: noon, LastTry: noon.Add(time.Hour), NextTry: noon.Add(7 * time.Hour), Failures: 2, Ended: true, Balance: -1250}
	must(t, s.SaveSync(t.Context(), shown, stood))

	must(t, s.SetMain(t.Context(), shown))
	equal(t, get[model.Sync](t)(s.Sync(t.Context())), stood)
	must(t, s.SetMain(t.Context(), other))
	stood.LastSuccess, stood.Balance = time.Time{}, 0
	equal(t, get[model.Sync](t)(s.Sync(t.Context())), stood)
}

func TestTheSessionIsKeptAcrossRestarts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := open(t, dir)
	_, err := s.Session(t.Context())
	wantErr(t, err, model.ErrNotFound)

	must(t, s.SaveSession(t.Context(), model.Session{ID: "an earlier approval with a much longer id"}))
	latest := model.Session{ID: "approval", ValidUntil: noon, Accounts: []model.Account{
		{UID: "uid", Hash: shown, Holder: "Alex Example", Name: "Main", IBAN: "IE29AIBK93115212345678", Currency: "EUR"},
	}}
	must(t, s.SaveSession(t.Context(), latest))
	equal(t, get[model.Session](t)(open(t, dir).Session(t.Context())), latest)
}
