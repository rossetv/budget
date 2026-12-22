package mcp

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// readSettings gives the sentence and the answer as text, which is all Claude gets.
func (h *home) readSettings(email string) (said, answer string, out settingsOut) {
	h.t.Helper()
	var raw json.RawMessage
	said, failed := call(h.t, h.claude(email), "read_settings", nil, &raw)
	if failed {
		h.t.Fatalf("read_settings was refused: %s", raw)
	}
	h.must(json.Unmarshal(raw, &out))
	return said, string(raw), out
}

func TestTheAdminReadsWhatSettingsTells(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	said, _, out := h.readSettings("alex@example.com")
	if len(out.Banks) != 1 || !out.Banks[0].Connected || out.Banks[0].AccessEnds != "2027-05-08" || out.Banks[0].Untrusted.Name != "Example Bank" ||
		len(out.Banks[0].Accounts) != 1 || !out.Banks[0].Accounts[0].Counts || out.Banks[0].Accounts[0].Owner != "Alex" {
		t.Errorf("banks %+v", out.Banks)
	}
	if !slices.Equal(out.People, []settingsPerson{{"Alex", true, "everything"}, {"Sam", false, "one month"}}) {
		t.Errorf("people %+v", out.People)
	}
	if !slices.ContainsFunc(out.Ways, func(w settingsWay) bool { return w.Last4 == "2222" && w.Person == "Sam" }) {
		t.Errorf("ways %+v", out.Ways)
	}
	if len(out.Budgets) != 1 || out.Budgets[0].Amount == nil || out.Budgets[0].Amount.Amount != "300.00" || out.TrackingStart != "" {
		t.Errorf("budgets %+v, tracking from %q", out.Budgets, out.TrackingStart)
	}
	if !strings.Contains(said, "may list more") {
		t.Errorf("said %q", said)
	}
}

func TestAMemberIsRefusedTheSettings(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var out refusal
	_, failed := call(t, h.claude("sam@example.com"), "read_settings", nil, &out)
	if !failed || out.Error.Code != ProblemAdminOnly {
		t.Errorf("failed %v, problem %+v", failed, out.Error)
	}
}

func TestAnAccountKeptFromTheAdminChangesNothingTheSettingsAnswer(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	said, answer, _ := h.readSettings("alex@example.com")
	h.samsOwn()
	all, err := h.view.Settings(t.Context())
	h.must(err)
	if len(all.Banks) != 2 {
		t.Fatalf("Settings lists no private account to leave out: %+v", all.Banks)
	}
	if saidNow, now, _ := h.readSettings("alex@example.com"); now != answer || saidNow != said {
		t.Errorf("another's private account shows:\n%s %s\nbefore:\n%s %s", saidNow, now, said, answer)
	}
}

func TestAPrivateAccountBesideASeenOneIsLeftOutOfItsBankAndStaysOutOnceTheBankDropsIt(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	ctx := t.Context()
	own := model.Account{Hash: "own", UID: "uid-own", Name: "Alex spare", Kind: model.AccountSavings, Currency: "EUR", State: model.AccountOpen}
	theirs := model.Account{Hash: "theirs", UID: "uid-theirs", Name: "Quillon pot", Kind: model.AccountSavings, Currency: "EUR", State: model.AccountOpen}
	bank := model.BankID{Country: "IE", Name: "Mixed Bank"}
	conn, err := h.store.SaveApproval(ctx, 0, bank, model.Session{ID: "s-3", ValidUntil: noon.AddDate(0, 0, 30), Accounts: []model.Account{own, theirs}})
	h.must(err)
	h.must(h.store.GiveAccount(ctx, h.alex, "theirs", h.sam.ID))

	check := func(when string, names ...string) {
		t.Helper()
		_, answer, out := h.readSettings("alex@example.com")
		var got []string
		for _, a := range out.Banks[len(out.Banks)-1].Accounts {
			got = append(got, a.Untrusted.Name)
		}
		if !slices.Equal(got, names) || len(names) == 1 && strings.Contains(answer, "Quillon") {
			t.Errorf("%s: the bank lists %q, want %q: %s", when, got, names, answer)
		}
	}
	check("approved", "Alex spare")
	_, err = h.store.SaveApproval(ctx, conn, bank, model.Session{ID: "s-4", ValidUntil: noon.AddDate(0, 0, 60), Accounts: []model.Account{own}})
	h.must(err)
	check("left out by a renewal", "Alex spare")
	h.must(h.store.SetViewers(ctx, h.sam, "theirs", []int64{h.alex.ID}))
	check("left out and shown to the admin", "Alex spare", "Quillon pot")
}

func TestTheSettingsAnswerHoldsNoSecretOrAddress(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	_, answer, _ := h.readSettings("alex@example.com")
	for _, secret := range []string{"@", "s-1", "uid-", "GB33BUKB", "Alex Sample"} {
		if strings.Contains(answer, secret) {
			t.Errorf("the answer holds %q: %s", secret, answer)
		}
	}
	var keys struct{ Banks []map[string]any }
	h.must(json.Unmarshal([]byte(answer), &keys))
	if _, ok := keys.Banks[0]["id"]; ok || len(keys.Banks) == 0 {
		t.Errorf("a bank comes with the id that disconnects it: %s", answer)
	}
}
