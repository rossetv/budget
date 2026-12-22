package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
)

// StreamSecret gives the install's 32-byte key for naming regular payments. The first call makes it; two calls
// at once settle on the same one.
func (s *Store) StreamSecret(ctx context.Context) ([]byte, error) {
	const read = `SELECT secret FROM stream_secret WHERE id = 1`
	var secret []byte
	err := s.db.QueryRowContext(ctx, read).Scan(&secret)
	if !errors.Is(err, sql.ErrNoRows) {
		return secret, err
	}
	fresh := make([]byte, 32)
	if _, err := rand.Read(fresh); err != nil {
		return nil, err
	}
	// Another call may have inserted since the read; the first row stays and is read back.
	if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO stream_secret (id, secret) VALUES (1, ?)`, fresh); err != nil {
		return nil, err
	}
	err = s.db.QueryRowContext(ctx, read).Scan(&secret)
	return secret, err
}
