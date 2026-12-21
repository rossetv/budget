package store

import (
	"context"
	"crypto/rand"
)

// StreamSecret gives the install's 32-byte key for naming regular payments. The first call makes it; two calls
// at once settle on the same one.
func (s *Store) StreamSecret(ctx context.Context) ([]byte, error) {
	fresh := make([]byte, 32)
	if _, err := rand.Read(fresh); err != nil {
		return nil, err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO stream_secret (id, secret) VALUES (1, ?)`, fresh); err != nil {
		return nil, err
	}
	var secret []byte
	err := s.db.QueryRowContext(ctx, `SELECT secret FROM stream_secret WHERE id = 1`).Scan(&secret)
	return secret, err
}
