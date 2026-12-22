package store

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestThePriceKeyIsReplacedRemovedAndInNoDatabaseCopy(t *testing.T) {
	t.Parallel()
	const first, second = "examplekeyone", "examplekeytwo"
	s := open(t, t.TempDir())
	path := filepath.Join(s.dir, priceKeyFile)
	must(t, s.SetPriceKey(t.Context(), model.PriceKey{Key: first, State: model.KeyUntried}))
	want := model.PriceKey{Key: second, State: model.KeyWorking, LookedUp: noon}
	must(t, s.SetPriceKey(t.Context(), want))
	if got := get[model.PriceKey](t)(s.PriceKey(t.Context())); got != want {
		t.Fatalf("got %+v", got)
	}
	if mode := get[fs.FileInfo](t)(os.Stat(path)).Mode().Perm(); mode != 0o600 {
		t.Fatalf("mode %o", mode)
	}
	must(t, s.Backup(t.Context(), "2026-03-02"))
	for _, name := range []string{databaseFile, filepath.Join(backupFolder, backupName("2026-03-02"))} {
		data := get[[]byte](t)(os.ReadFile(filepath.Join(s.dir, name)))
		if bytes.Contains(data, []byte("examplekey")) {
			t.Errorf("%s holds the key", name)
		}
	}
	// As a write cut short would leave it.
	must(t, os.WriteFile(path+".tmp", []byte(second), 0o600))
	must(t, s.RemovePriceKey(t.Context()))
	if got := get[model.PriceKey](t)(s.PriceKey(t.Context())); got != (model.PriceKey{}) {
		t.Fatalf("still %+v", got)
	}
	for _, p := range []string{path, path + ".tmp"} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s is left: %v", p, err)
		}
	}
	must(t, s.RemovePriceKey(t.Context()))
}
