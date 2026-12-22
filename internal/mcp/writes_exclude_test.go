package mcp

import (
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

type exclusionsAnswer struct {
	Changed   []string         `json:"changed"`
	Unchanged []string         `json:"unchanged"`
	Failed    []failedPurchase `json:"failed"`
}

// shopTotal is the count of counted purchases from one shop in spending_totals.
func shopTotal(t *testing.T, h *home, shop string) int {
	t.Helper()
	var out totals
	call(t, h.claude(h.alex.Email), "spending_totals", map[string]any{"group_by": "merchant", "from": "2027-05-01"}, &out)
	for _, g := range out.Groups {
		if g.Untrusted.Label == shop {
			return g.Count
		}
	}
	return 0
}

func TestExcludingATransactionTakesItOutOfTheTotalsAndCountingItBringsItBack(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude(h.alex.Email)
	id := h.idOf("Harbour Bakery")
	if shopTotal(t, h, "Harbour Bakery") != 1 {
		t.Fatal("the bakery is not counted to begin with")
	}
	var out exclusionsAnswer
	call(t, alex, "set_exclusions", map[string]any{"changes": []map[string]any{{"id": id, "excluded": true}}}, &out)
	if len(out.Changed) != 1 || shopTotal(t, h, "Harbour Bakery") != 0 {
		t.Fatalf("excluding: %+v, counted %d", out, shopTotal(t, h, "Harbour Bakery"))
	}
	var again exclusionsAnswer
	call(t, alex, "set_exclusions", map[string]any{"changes": []map[string]any{{"id": id, "excluded": true}}}, &again)
	if len(again.Changed) != 0 || len(again.Unchanged) != 1 {
		t.Errorf("excluding twice: %+v", again)
	}
	var back exclusionsAnswer
	call(t, alex, "set_exclusions", map[string]any{"changes": []map[string]any{{"id": id, "excluded": false}}}, &back)
	if len(back.Changed) != 1 || shopTotal(t, h, "Harbour Bakery") != 1 {
		t.Errorf("counting again: %+v, counted %d", back, shopTotal(t, h, "Harbour Bakery"))
	}
}

func TestATransactionInAnotherCurrencyCannotBeSwitchedAndTheRestOfTheCallGoesThrough(t *testing.T) {
	t.Parallel()
	foreign := shop(bought("2027-05-04", "1111", 1000), "Overseas Kiosk")
	foreign.Currency = "GBP"
	h := newHome(t, foreign)
	alex := h.claude(h.alex.Email)
	var out exclusionsAnswer
	call(t, alex, "set_exclusions", map[string]any{"changes": []map[string]any{
		{"id": h.idOf("Overseas Kiosk"), "excluded": false}, {"id": h.idOf("Harbour Bakery"), "excluded": true}, {"id": "no-such", "excluded": true},
	}}, &out)
	if len(out.Changed) != 1 || len(out.Failed) != 2 {
		t.Fatalf("answer: %+v", out)
	}
	if out.Failed[0].Why != "In another currency, so it can't be added to the totals." || out.Failed[1].Why != "No such transaction." {
		t.Errorf("reasons: %+v", out.Failed)
	}
}

func TestSettingExclusionsNamingOneTwiceChangesNothing(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.idOf("Harbour Bakery")
	var out refusal
	_, failed := call(t, h.claude(h.alex.Email), "set_exclusions", map[string]any{"changes": []map[string]any{{"id": id, "excluded": true}, {"id": id, "excluded": false}}}, &out)
	if !failed || out.Error.Code != model.ProblemBadRequest || shopTotal(t, h, "Harbour Bakery") != 1 {
		t.Errorf("answer %+v failed %v", out, failed)
	}
}

func TestExcludingATransactionBeyondTheLookBackIsNotFoundAndStaysAsItWas(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	old := h.idOf("Winter Market")
	var out exclusionsAnswer
	call(t, h.claude(h.sam.Email), "set_exclusions", map[string]any{"changes": []map[string]any{{"id": old, "excluded": true}}}, &out)
	if len(out.Failed) != 1 || out.Failed[0].Why != "No such transaction." || len(out.Changed) != 0 {
		t.Fatalf("answer: %+v", out)
	}
	l, err := h.view.Purchase(t.Context(), h.alex, old)
	h.must(err)
	if l.Purchases[0].Excluded {
		t.Error("the transaction beyond the look-back was excluded")
	}
}

func TestLeavingOutAPrivatePurchaseSaysWhyOnlyToWhoSeesIt(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.samsOwn()
	why := func(email, id string) string {
		var out exclusionsChanged
		call(t, h.claude(email), "set_exclusions", map[string]any{"changes": []map[string]any{{"id": id, "excluded": true}}}, &out)
		if len(out.Changed) != 0 || len(out.Unchanged) != 0 || len(out.Failed) != 1 {
			t.Fatalf("%s: %+v", email, out)
		}
		return out.Failed[0].Why
	}
	if got := why("sam@example.com", id); !strings.Contains(got, "does not count in the shared budget") {
		t.Errorf("the owner is told %q", got)
	}
	if hidden, never := why("alex@example.com", id), why("alex@example.com", "no-such-purchase"); hidden != never {
		t.Errorf("a hidden purchase %q can be told from none %q", hidden, never)
	}
}
