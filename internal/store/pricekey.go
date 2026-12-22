package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/rossetv/budget/internal/model"
)

// The price key is a secret, so it is in no database and no daily copy.
const priceKeyFile = "price-key.json"

// PriceKey gives the zero value when there is no key.
func (s *Store) PriceKey(context.Context) (model.PriceKey, error) {
	var k model.PriceKey
	data, err := os.ReadFile(filepath.Join(s.dir, priceKeyFile))
	if errors.Is(err, fs.ErrNotExist) {
		return k, nil
	}
	if err != nil {
		return k, err
	}
	// Not the decoder's error, which may quote the file.
	if json.Unmarshal(data, &k) != nil {
		return model.PriceKey{}, errors.New("the stored price key cannot be read")
	}
	return k, nil
}

func (s *Store) SetPriceKey(ctx context.Context, k model.PriceKey) error {
	data, err := json.Marshal(k)
	if err != nil {
		return err
	}
	// The transaction keeps two writers apart.
	return s.write(ctx, func(*sql.Tx) error {
		path := filepath.Join(s.dir, priceKeyFile)
		unfinished := path + ".tmp"
		if err := private(unfinished); err != nil {
			return err
		}
		if err := os.WriteFile(unfinished, data, 0o600); err != nil {
			return errors.Join(err, os.Remove(unfinished))
		}
		return moveInto(path, unfinished)
	})
}

func (s *Store) RemovePriceKey(ctx context.Context) error {
	return s.write(ctx, func(*sql.Tx) error {
		path := filepath.Join(s.dir, priceKeyFile)
		// A write that was cut short may have left the key in the unfinished file.
		for _, p := range []string{path, path + ".tmp"} {
			if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		return flush(s.dir)
	})
}
