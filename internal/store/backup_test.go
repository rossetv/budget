package store

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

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
	s, _, sam := household(t)
	must(t, s.SetMain(t.Context(), shown))
	must(t, s.SavePicture(t.Context(), sam.ID, []byte("picture")))
	read(t, s, entry("a", "BOOK", 100), entry("", "PDNG", 200))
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
	equal(t, get[model.Sync](t)(restored.Sync(t.Context())), get[model.Sync](t)(s.Sync(t.Context())))
	read(t, restored, entry("a", "BOOK", 100), entry("b", "BOOK", 300))
	equal(t, len(brief(t, restored)), 2)
}

func TestTheSessionIsInNoCopy(t *testing.T) {
	t.Parallel()
	s := showing(t, shown)
	session := model.Session{ID: "secret-approval-id", Accounts: []model.Account{{UID: "secret-account-uid", Hash: shown}}}
	must(t, s.SaveSession(t.Context(), session))
	read(t, s, entry("a", "BOOK", 100))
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
