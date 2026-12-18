package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

const (
	backupFolder = "backups"
	backupsKept  = 14
)

// Backup makes the day's copy of the database in backups/, unless there is one, and then keeps the
// newest 14. It may run while the app does, as often as the caller likes. To put a copy back, stop
// the app and put the copy in the place of budget.db.
func (s *Store) Backup(ctx context.Context, day model.Date) error {
	s.backup.Lock()
	defer s.backup.Unlock()
	folder := filepath.Join(s.dir, backupFolder)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	path := filepath.Join(folder, backupName(day))
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		err = s.copyTo(ctx, path)
	}
	if err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	return removeOldBackups(folder)
}

// backUpBeforeUpdate keeps a copy of the database as version it is, named for that version and never
// thinned out, when the update is about to change its form. A new or current database has none.
func (s *Store) backUpBeforeUpdate(ctx context.Context, versions []string) error {
	var have int
	if err := s.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&have); err != nil {
		return err
	}
	if have == 0 || have >= len(versions) {
		return nil
	}
	s.backup.Lock()
	defer s.backup.Unlock()
	folder := filepath.Join(s.dir, backupFolder)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	return s.copyTo(ctx, filepath.Join(folder, fmt.Sprintf("budget-version-%d.db", have)))
}

func backupName(day model.Date) string { return "budget-" + string(day) + ".db" }

func (s *Store) copyTo(ctx context.Context, path string) (err error) {
	unfinished := filepath.Join(filepath.Dir(path), "unfinished.db")
	discard := func() error {
		for _, p := range []string{unfinished, unfinished + "-journal"} {
			if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		return nil
	}
	// SQLite copies only into an empty file, and a crash may have left one half written.
	if err := discard(); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, discard())
		}
	}()
	if err := private(unfinished); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, unfinished); err != nil {
		return err
	}
	return moveInto(path, unfinished)
}

func removeOldBackups(folder string) error {
	files, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	var names []string
	for _, f := range files {
		day, _ := strings.CutPrefix(strings.TrimSuffix(f.Name(), ".db"), "budget-")
		if _, err := model.ParseDate(day); err == nil && f.Name() == backupName(model.Date(day)) {
			names = append(names, f.Name())
		}
	}
	slices.Sort(names)
	for _, name := range names[:max(0, len(names)-backupsKept)] {
		if err := os.Remove(filepath.Join(folder, name)); err != nil {
			return err
		}
	}
	return nil
}
