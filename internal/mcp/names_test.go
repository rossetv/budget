package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// listed gives the account with that id as list_accounts shows it to the person.
func (h *home) listed(email, id string) accountLine {
	h.t.Helper()
	var out accountsAnswer
	call(h.t, h.claude(email), "list_accounts", nil, &out)
	for _, a := range out.Accounts {
		if a.ID == id {
			return a
		}
	}
	h.t.Fatalf("%s is not listed to %s: %+v", id, email, out)
	return accountLine{}
}

func TestTheOwnerRenamesAnAccountAndCanPutItBack(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")

	var got accountRenamed
	call(t, alex, "rename_account", map[string]any{"account": "main", "name": " Household pot ", "icon": "piggy"}, &got)
	want := accountRenamed{Account: "main", Changed: true,
		Before: accountNamed{Icon: "card", Untrusted: accountText{"Main"}},
		After:  accountNamed{Icon: "piggy", Untrusted: accountText{"Household pot"}}}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	// Someone who only sees it sees the owner's name and icon, and the bank's name beside them.
	if a := h.listed("sam@example.com", "main"); a.Icon != "piggy" || a.Untrusted.Name != "Household pot" || a.Untrusted.BankName != "Main" {
		t.Errorf("listed to a viewer: %+v", a)
	}

	call(t, alex, "rename_account", map[string]any{"account": "main", "name": got.Before.Untrusted.Name, "icon": got.Before.Icon}, &got)
	if a := h.listed("alex@example.com", "main"); got.After != want.Before || a.Untrusted.Name != "Main" || a.Untrusted.BankName != "" || a.Icon != "card" {
		t.Errorf("put back: %+v, listed %+v", got, a)
	}
}

func TestOnlyTheOwnerRenamesAnAccountAndOnlyOneWhoSeesItHearsThatItIsAnothers(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.samsOwn()
	var none refusal
	call(t, h.claude("alex@example.com"), "rename_account", map[string]any{"account": "no-such", "name": "Mine now"}, &none)
	rename := func(who, account string) refusal {
		var got refusal
		if _, failed := call(t, h.claude(who), "rename_account", map[string]any{"account": account, "name": "Mine now", "icon": "star"}, &got); !failed {
			t.Errorf("%s was not refused on %s", who, account)
		}
		return got
	}
	if got := rename("sam@example.com", "main"); got.Error.Code != model.ProblemForbidden || got.Error.Message != "Only its owner can change it." {
		t.Errorf("a viewer: %+v", got)
	}
	// The admin as a stranger to it must learn nothing from the answer.
	if got := rename("alex@example.com", "rainy"); got != none || got.Error.Code != model.ProblemNotFound {
		t.Errorf("a stranger: %+v, and for none %+v", got, none)
	}
	if a := h.listed("sam@example.com", "rainy"); a.Untrusted.Name != "Rainy day" || a.Icon != "card" {
		t.Errorf("changed all the same: %+v", a)
	}
}

func TestABadNameOrIconSavesNeither(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")
	for field, args := range map[string]map[string]any{
		"icon": {"account": "main", "name": "Household pot", "icon": "rocket"},
		"name": {"account": "main", "name": strings.Repeat("x", 31), "icon": "piggy"},
	} {
		var got refusal
		if _, failed := call(t, alex, "rename_account", args, &got); !failed || got.Error.Field != field {
			t.Errorf("%s: %+v", field, got)
		}
	}
	if a := h.listed("alex@example.com", "main"); a.Untrusted.Name != "Main" || a.Icon != "card" {
		t.Errorf("something was saved: %+v", a)
	}
}

func TestTheAdminNamesACardAndTheNameShowsWhereTheCardDoes(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")

	var got cardRenamed
	call(t, alex, "rename_card", map[string]any{"last4": "2222", "name": "Groceries card"}, &got)
	if want := (cardRenamed{Last4: "2222", Changed: true, Untrusted: cardNames{After: "Groceries card"}}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for tool, who := range map[string]string{"who_am_i": "sam@example.com", "get_period": "sam@example.com", "read_settings": "alex@example.com"} {
		var out map[string]any
		call(t, h.claude(who), tool, nil, &out)
		data, err := json.Marshal(out)
		h.must(err)
		if !strings.Contains(string(data), `"cardName":"Groceries card"`) {
			t.Errorf("%s does not name the card: %s", tool, data)
		}
	}

	call(t, alex, "rename_card", map[string]any{"last4": "2222", "name": ""}, &got)
	if want := (cardNames{Before: "Groceries card"}); got.Untrusted != want || !got.Changed {
		t.Errorf("cleared: %+v", got)
	}
}

func TestAMemberNamesNoCardAndNobodyNamesOneThatIsNotThere(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	for who, args := range map[string]map[string]any{
		"sam@example.com":  {"last4": "2222", "name": "Mine"},
		"alex@example.com": {"last4": "9999", "name": "Ghost"},
	} {
		var got refusal
		if _, failed := call(t, h.claude(who), "rename_card", args, &got); !failed {
			t.Errorf("%s was not refused: %+v", who, args)
		}
	}
	names, err := h.store.CardNames(t.Context())
	h.must(err)
	if len(names) != 0 {
		t.Errorf("saved: %v", names)
	}
}

func TestAStatementSaysItsTransactionsCouldNotBeRead(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	l, err := h.store.Ledger(t.Context())
	h.must(err)
	h.must(noKeys(h.store.SaveRead(t.Context(), model.Read{Connection: l.Accounts[0].Connection, At: noon, Accounts: []model.AccountRead{{
		Account: "main", Ticks: l.Accounts[0].Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 40000}, NoEntries: true,
	}}})))
	var out entriesAnswer
	said, _ := call(t, h.claude("alex@example.com"), "list_account_transactions", map[string]any{"account": "main"}, &out)
	if out.Trouble == nil || *out.Trouble != model.TroubleEntries || !strings.Contains(said, "could not be read") {
		t.Errorf("trouble %v, said %q", out.Trouble, said)
	}
}

func TestAGivenNameOfAnAccountARenewalDroppedReachesOnlyThoseWhoMaySeeIt(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	ctx := t.Context()
	l, err := h.store.Ledger(ctx)
	h.must(err)
	conn, main := l.Accounts[0].Connection, l.Accounts[0]
	approve := func(accounts ...model.Account) {
		_, err := h.store.SaveApproval(ctx, conn, model.BankID{Country: "IE", Name: "Example Bank"},
			model.Session{ID: "s-renewed", ValidUntil: noon.AddDate(0, 0, 30), Accounts: accounts})
		h.must(err)
	}
	approve(main, model.Account{Hash: "jar", UID: "uid-jar", Holder: "Sam Sample", Name: "Jar", Kind: model.AccountSavings,
		Currency: "EUR", State: model.AccountOpen})
	h.must(h.store.GiveAccount(ctx, h.alex, "jar", h.sam.ID))
	h.must(h.store.NameAccount(ctx, h.sam, "jar", "Secret trip"))
	approve(main)

	read := func(tool, who string) string {
		var out map[string]any
		call(t, h.claude(who), tool, nil, &out)
		data, err := json.Marshal(out)
		h.must(err)
		return string(data)
	}
	if got := read("list_accounts", "sam@example.com"); !strings.Contains(got, "Secret trip") {
		t.Errorf("the owner is not told their name for it: %s", got)
	}
	if got := read("read_settings", "alex@example.com"); strings.Contains(got, "Secret trip") {
		t.Errorf("the admin, who may not see it, is told its name: %s", got)
	}

	h.must(h.store.SetViewers(ctx, h.sam, "jar", []int64{h.alex.ID}))
	if got := read("read_settings", "alex@example.com"); !strings.Contains(got, "Secret trip") {
		t.Errorf("the admin, now ticked, is not given the owner's name: %s", got)
	}
}

func TestNamingACardByItsOwnLabelClearsItsName(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")
	for _, label := range []string{"Visa 2222", " Card 2222 "} {
		h.must(h.store.NameCard(t.Context(), "2222", "Groceries card"))
		var got cardRenamed
		call(t, alex, "rename_card", map[string]any{"last4": "2222", "name": label}, &got)
		names, err := h.store.CardNames(t.Context())
		h.must(err)
		if want := (cardNames{Before: "Groceries card"}); got.Untrusted != want || len(names) != 0 {
			t.Errorf("%q: answered %+v, stored %v", label, got, names)
		}
	}
}
