package view

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// unchanged is every answer an installation that never chose a start, a budget or a currency gets.
func unchanged(t *testing.T, h *home) map[string]string {
	t.Helper()
	out := map[string]string{}
	keep := func(name string, v any, err error) {
		text := fmt.Sprintf("%v", err)
		if err == nil {
			data, jerr := json.Marshal(v)
			if jerr != nil {
				t.Fatal(jerr)
			}
			text = string(data)
		}
		sum := sha256.Sum256([]byte(text))
		out[name] = hex.EncodeToString(sum[:])
	}
	for _, p := range []model.Person{h.alex, h.sam} {
		for ago := -1; ago < 20; ago++ {
			page, err := h.Period(t.Context(), p, ago)
			page.Coach = nil // the current period gains it
			keep(fmt.Sprintf("period %s %d", p.Name, ago), page, err)
		}
		list, err := h.Purchases(t.Context(), p, "", "")
		keep("purchases "+p.Name, list, err)
		profile, err := h.Profile(t.Context(), p)
		profile.Ways, profile.AccountCurrency = nil, model.Currency{} // these gain what the page shows more of
		keep("profile "+p.Name, profile, err)
	}
	return out
}

func TestAnInstallationThatChoseNothingGetsTheAnswersItAlwaysDid(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/answers.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]string
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	got := unchanged(t, withBankRows(t))
	if len(got) != len(want) {
		t.Errorf("%d answers, want %d", len(got), len(want))
	}
	for name, sum := range want {
		if got[name] != sum {
			t.Errorf("%s is not as it was", name)
		}
	}
}
