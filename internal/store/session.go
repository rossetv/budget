package store

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/rossetv/budget/internal/model"
)

// The session is not in the database: bytes deleted from a copy of it can stay in the file.
const sessionFile = "session.json"

func (s *Store) Session(context.Context) (model.Session, error) {
	var session model.Session
	data, err := os.ReadFile(filepath.Join(s.dir, sessionFile))
	if errors.Is(err, fs.ErrNotExist) {
		return session, model.ErrNotFound
	}
	if err != nil {
		return session, err
	}
	if json.Unmarshal(data, &session) != nil {
		return model.Session{}, errors.New("the stored bank session cannot be read")
	}
	return session, nil
}

func (s *Store) SaveSession(_ context.Context, session model.Session) error {
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	s.session.Lock()
	defer s.session.Unlock()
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
