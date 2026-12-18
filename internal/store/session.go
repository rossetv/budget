package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// The sessions are not in the database: bytes deleted from a copy of it can stay in the file.
const sessionFile = "session.json"

// session is what the bank needs to see to answer, for one connection.
type session struct {
	ID   string
	UIDs map[string]string // by Account.Hash
}

// sessions and saveSessions are called inside a transaction of the database, which keeps two writers apart.
func (s *Store) sessions() (map[int64]session, error) {
	all := map[int64]session{}
	data, err := os.ReadFile(filepath.Join(s.dir, sessionFile))
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(data, &all) != nil {
		return nil, errors.New("the stored bank sessions cannot be read")
	}
	return all, nil
}

func (s *Store) saveSessions(all map[int64]session) error {
	data, err := json.Marshal(all)
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, sessionFile)
	unfinished := path + ".tmp"
	if err := private(unfinished); err != nil {
		return err
	}
	if err := os.WriteFile(unfinished, data, 0o600); err != nil {
		return errors.Join(err, os.Remove(unfinished))
	}
	return moveInto(path, unfinished)
}
