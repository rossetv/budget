package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// samsOwn gives Sam an account that does not count and that nobody else sees, with one card purchase on it,
// and gives that purchase's id.
func (h *home) samsOwn() string {
	h.t.Helper()
	return h.samsOwnRead(noon.Add(-time.Minute), noon.AddDate(0, 0, 30))
}

// samsOwnRead is samsOwn with the account read at one time, and its bank's access ending at another.
func (h *home) samsOwnRead(read, ends time.Time, older ...model.Entry) string {
	h.t.Helper()
	ctx := h.t.Context()
	pocket := model.Account{Hash: "rainy", UID: "uid-rainy", Holder: "Sam Sample", Name: "Rainy day", Kind: model.AccountSavings,
		Currency: "EUR", State: model.AccountOpen}
	conn, err := h.store.SaveApproval(ctx, 0, model.BankID{Country: "IE", Name: "Sample Bank"},
		model.Session{ID: "s-2", ValidUntil: ends, Accounts: []model.Account{pocket}})
	h.must(err)
	h.must(h.store.GiveAccount(ctx, h.alex, "rainy", h.sam.ID))
	l, err := h.store.Ledger(ctx)
	h.must(err)
	e := shop(bought("2027-05-03", "2222", 700), "Quiet Florist")
	e.Account = "rainy"
	for _, a := range l.Accounts {
		if a.Hash == "rainy" {
			h.must(noKeys(h.store.SaveRead(ctx, model.Read{Connection: conn, At: read, Accounts: []model.AccountRead{{
				Account: "rainy", Ticks: a.Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 12345}, Entries: append([]model.Entry{e}, older...),
			}}})))
		}
	}
	got, err := h.view.AccountEntries(ctx, h.sam, "rainy", "")
	h.must(err)
	return got.Entries[0].ID
}

func TestAPrivateAccountIsListedToItsOwnerAloneAndNotEvenToTheAdmin(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.samsOwn()
	sam, alex := h.claude("sam@example.com"), h.claude("alex@example.com")

	var own accountsAnswer
	call(t, sam, "list_accounts", nil, &own)
	var rainy *accountLine
	for i := range own.Accounts {
		if own.Accounts[i].ID == "rainy" {
			rainy = &own.Accounts[i]
		}
	}
	if rainy == nil || !rainy.Mine || rainy.Counts || rainy.Balance == nil || rainy.Balance.Amount != "123.45" || len(rainy.SeenBy) != 0 {
		t.Fatalf("Sam's own account: %+v", own)
	}
	var entries entriesAnswer
	call(t, sam, "list_account_transactions", map[string]any{"account": "rainy"}, &entries)
	if len(entries.Transactions) != 1 || !entries.Transactions[0].Private || entries.Transactions[0].AccountID != "rainy" || entries.Transactions[0].Signed.Amount != "-7.00" {
		t.Fatalf("Sam's transactions: %+v", entries)
	}
	call(t, sam, "list_account_transactions", map[string]any{"account": "rainy", "before": "2027-05-03"}, &entries)
	if len(entries.Transactions) != 0 {
		t.Errorf("older than its only day: %+v", entries)
	}

	for _, tool := range []string{"list_accounts", "what_is_not_counted"} {
		var out map[string]any
		call(t, alex, tool, nil, &out)
		data, err := json.Marshal(out)
		h.must(err)
		for _, secret := range []string{"rainy", "Rainy", "Sample Bank", "123.45"} {
			if strings.Contains(string(data), secret) {
				t.Errorf("%s tells the admin %q: %s", tool, secret, data)
			}
		}
	}
	var hidden, never refusal
	call(t, alex, "list_account_transactions", map[string]any{"account": "rainy"}, &hidden)
	call(t, alex, "list_account_transactions", map[string]any{"account": "no-such"}, &never)
	if hidden != never || hidden.Error.Code != model.ProblemNotFound {
		t.Errorf("a hidden account %+v and none %+v", hidden, never)
	}
}

func TestAPrivatePurchaseTakesANoteAndACategoryFromWhoSeesItOnly(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.samsOwn()
	cat := h.newCategory("Flowers")
	sam, alex := h.claude("sam@example.com"), h.claude("alex@example.com")

	var done purchasesChanged
	call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": fmtID(cat)}}}, &done)
	if len(done.Changed) != 1 || done.Changed[0].After == nil || done.Changed[0].After.CategoryID != cat || done.Changed[0].After.Source != "claude" {
		t.Fatalf("the category: %+v", done)
	}
	var note noteAnswer
	call(t, sam, "set_purchase_note", map[string]any{"purchase_id": id, "note": "for the table"}, &note)
	var one onePurchase
	call(t, sam, "get_purchase", map[string]any{"id": id}, &one)
	if !one.Purchase.Private || one.Purchase.AccountID != "rainy" || one.Purchase.Untrusted.Note != "for the table" {
		t.Errorf("as Sam gets it: %+v", one.Purchase)
	}

	call(t, alex, "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": "none"}}}, &done)
	var r refusal
	_, failed := call(t, alex, "set_purchase_note", map[string]any{"purchase_id": id, "note": ""}, &r)
	call(t, sam, "get_purchase", map[string]any{"id": id}, &one)
	if len(done.Changed) != 0 || len(done.Failed) != 1 || !failed || one.Purchase.CategoryID != cat || one.Purchase.Untrusted.Note != "for the table" {
		t.Errorf("the admin reached it: %+v, %v, now %+v", done, failed, one.Purchase)
	}
}

func TestTheBudgetsListsPointElsewhereAndAStatementIsSearchedToItsStart(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var older []model.Entry
	for i := range 205 {
		day := model.DateOf(time.Date(2027, 5, 2, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -i))
		e := shop(bought(day, "2222", model.Cents(100+i)), "Corner Grocer")
		e.Account = "rainy"
		if i == 204 {
			e.Text = []string{"Quarterly Bulbs"}
		}
		older = append(older, e)
	}
	id := h.samsOwnRead(noon.Add(-time.Minute), noon.AddDate(0, 0, 30), older...)
	sam := h.claude("sam@example.com")

	for _, tool := range []string{"find_purchases", "list_purchases"} {
		args := map[string]any{"from": "2027-05-03", "to": "2027-05-03", "mine": true}
		if tool == "find_purchases" {
			args["text"] = "florist"
		}
		var out map[string]any
		said, _ := call(t, sam, tool, args, &out)
		if !strings.Contains(said, "shared budget") || tool == "find_purchases" && !strings.Contains(said, "list_account_transactions") {
			t.Errorf("%s: %q", tool, said)
		}
	}

	var got entriesAnswer
	call(t, sam, "list_account_transactions", map[string]any{"account": "rainy", "text": "FLORIST"}, &got)
	if len(got.Transactions) != 1 || got.Transactions[0].ID != id || got.More {
		t.Errorf("by shop: %+v", got)
	}
	call(t, sam, "list_account_transactions", map[string]any{"account": "rainy", "text": "bulbs"}, &got)
	if len(got.Transactions) != 1 || got.Transactions[0].Date != "2026-10-10" || got.More {
		t.Errorf("by the bank's text, past the first page: %+v", got.Transactions)
	}
	call(t, sam, "set_purchase_note", map[string]any{"purchase_id": id, "note": "for the table"}, &map[string]any{})
	call(t, sam, "list_account_transactions", map[string]any{"account": "rainy", "text": "the table"}, &got)
	if len(got.Transactions) != 1 || got.Transactions[0].ID != id {
		t.Errorf("by note: %+v", got.Transactions)
	}
	call(t, sam, "list_account_transactions", map[string]any{"account": "rainy"}, &got)
	if len(got.Transactions) != 200 || !got.More {
		t.Errorf("without text: %d, more %v", len(got.Transactions), got.More)
	}
}

func TestASearchOfAStatementGathersMatchesPageByPage(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var older []model.Entry
	for i := range 649 {
		day := model.DateOf(time.Date(2027, 5, 2, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -i))
		shopName := "Corner Grocer"
		if i%2 == 0 {
			shopName = "Harbour Bakery"
		}
		e := shop(bought(day, "2222", model.Cents(100+i)), shopName)
		e.Account = "rainy"
		older = append(older, e)
	}
	h.samsOwnRead(noon.Add(-time.Minute), noon.AddDate(0, 0, 30), older...)
	sam := h.claude("sam@example.com")

	// Half of each page of 200 matches, so it takes two of the three and more to fill one answer.
	args := map[string]any{"account": "rainy", "text": "bakery"}
	var first, rest entriesAnswer
	call(t, sam, "list_account_transactions", args, &first)
	if len(first.Transactions) != 200 || !first.More {
		t.Fatalf("the first answer: %d, more %v", len(first.Transactions), first.More)
	}
	args["before"] = first.Transactions[199].Date
	call(t, sam, "list_account_transactions", args, &rest)
	if len(rest.Transactions) != 125 || rest.More || rest.Transactions[0].Date >= first.Transactions[199].Date {
		t.Errorf("the rest: %d from %v, more %v", len(rest.Transactions), rest.Transactions[0].Date, rest.More)
	}
}

func TestAStatementAndTheAccountsSayHowOldTheyAreAndWhatIsWrong(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	gone := noon.AddDate(0, 0, -6)
	h.samsOwnRead(gone, gone)
	sam := h.claude("sam@example.com")

	var got entriesAnswer
	said, _ := call(t, sam, "list_account_transactions", map[string]any{"account": "rainy"}, &got)
	if got.Read == nil || !got.Read.Equal(gone) || got.Trouble == nil || *got.Trouble != model.TroubleEnded {
		t.Errorf("statement: read %v, trouble %v", got.Read, got.Trouble)
	}
	var all accountsAnswer
	saidAll, _ := call(t, sam, "list_accounts", nil, &all)
	for _, one := range []string{said, saidAll} {
		if !strings.Contains(one, "2027-04-29") || !strings.Contains(one, "6 days ago") || !strings.Contains(one, "ended") {
			t.Errorf("said %q", one)
		}
	}
}

func TestAnAccountSharedWithTheAdminHasItsCurrencyAndState(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.samsOwn()
	h.must(h.store.SetViewers(t.Context(), h.sam, "rainy", []int64{h.alex.ID}))
	var out notCounted
	call(t, h.claude("alex@example.com"), "what_is_not_counted", nil, &out)
	for _, a := range out.Accounts {
		if a.ID == "rainy" {
			if a.Currency != "EUR" || a.State != "open" {
				t.Errorf("Sam's shared account: %+v", a)
			}
			return
		}
	}
	t.Errorf("Sam's shared account is not listed: %+v", out.Accounts)
}

func TestSomeoneWhoMayOnlyLookIsToldThatTheOwnerChangesIt(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.priced(source{})
	sam, alex := h.claude("sam@example.com"), h.claude("alex@example.com")
	var jar thingChanged
	said, _ := call(t, sam, "add_asset", map[string]any{"kind": "cash", "name": "Jar", "currency": "EUR", "amount": "5"}, &jar)
	if jar.After == nil {
		t.Fatalf("add: %s", said)
	}
	var added planAdded
	said, _ = call(t, sam, "add_plan_lines", map[string]any{"lines": []map[string]any{{"name": "Rent", "amount": "10", "currency": "EUR", "every": "month", "monthday": 1}}}, &added)
	if len(added.Lines) != 1 {
		t.Fatalf("add: %s %+v", said, added)
	}

	changes := func(thing, line string) map[string]map[string]any {
		return map[string]map[string]any{
			"change_asset": {"id": thing, "amount": "1"}, "remove_asset": {"id": thing},
			"change_plan_line": {"id": line, "amount": "1"}, "remove_plan_line": {"id": line},
			"tick_plan_line":          {"id": line, "due": "2027-05-01", "mark": "not_paid"},
			"list_plan_line_payments": {"id": line, "due": "2027-05-01"},
		}
	}
	refused := func(tool string, args map[string]any) problem {
		var r refusal
		if _, failed := call(t, alex, tool, args, &r); !failed {
			t.Errorf("%s was not refused", tool)
		}
		return r.Error
	}
	never := changes("no-such", "no-such")
	for tool, args := range changes(jar.After.ID, added.Lines[0].ID) {
		if hidden, none := refused(tool, args), refused(tool, never[tool]); hidden != none || hidden.Code != model.ProblemNotFound {
			t.Errorf("%s: a hidden one %+v, none %+v", tool, hidden, none)
		}
	}
	h.must(h.store.SetAssetViewers(t.Context(), h.sam, jar.After.ID, []int64{h.alex.ID}))
	h.must(h.store.SetPlanViewers(t.Context(), h.sam, []int64{h.alex.ID}))
	for tool, args := range changes(jar.After.ID, added.Lines[0].ID) {
		if got := refused(tool, args); got.Code != model.ProblemForbidden || !strings.Contains(got.Message, "owner") {
			t.Errorf("%s of one shared to look at: %+v", tool, got)
		}
		if got := refused(tool, never[tool]); got.Code != model.ProblemNotFound {
			t.Errorf("%s of none: %+v", tool, got)
		}
	}
}

func TestAnAccountsFreshBalanceIsNotSaidToBeOldBecauseItsTransactionsAre(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.samsOwnRead(noon.AddDate(0, 0, -6), noon.AddDate(0, 0, 30))
	l, err := h.store.Ledger(t.Context())
	h.must(err)
	for _, a := range l.Accounts {
		if a.Hash == "rainy" {
			h.must(noKeys(h.store.SaveRead(t.Context(), model.Read{Connection: a.Connection, At: noon, Accounts: []model.AccountRead{{
				Account: "rainy", Ticks: a.Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 40000}, NoEntries: true,
			}}})))
		}
	}
	var out accountsAnswer
	said, _ := call(t, h.claude("sam@example.com"), "list_accounts", nil, &out)
	if !strings.Contains(said, "oldest bank balance in the sums was read") || strings.Contains(said, "days ago") {
		t.Errorf("said %q", said)
	}
}

func TestAStatementCutByALookBackSaysFromWhen(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var out entriesAnswer
	said, _ := call(t, h.claude("sam@example.com"), "list_account_transactions", map[string]any{"account": "main"}, &out)
	if out.Since == "" || !strings.Contains(said, "from "+string(out.Since)) {
		t.Errorf("Sam is told since %q: %q", out.Since, said)
	}
	var own entriesAnswer
	call(t, h.claude("alex@example.com"), "list_account_transactions", map[string]any{"account": "main"}, &own)
	if own.Since != "" {
		t.Errorf("the owner is told since %q", own.Since)
	}
}

func TestAStatementIsGivenInOnesOwnCurrencyBesideTheAccounts(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.samsOwn()
	h.chooseTenge()
	var got entriesAnswer
	call(t, h.claude("sam@example.com"), "list_account_transactions", map[string]any{"account": "rainy"}, &got)
	if got.Currency != "KZT" || len(got.Transactions) != 1 {
		t.Fatalf("%+v", got)
	}
	pairOf(t, "the amount", &got.Transactions[0].Amount, "3500", "7.00")
	pairOf(t, "the signed amount", &got.Transactions[0].Signed, "-3500", "-7.00")
}

func TestAMoveIsNamedByTheOtherAccountAndThatIsNoNameOfTheHouseholds(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	move := bought("2027-05-04", "", 2500)
	move.Account, move.Kind, move.Card, move.Text = "rainy", model.EntryTransfer, model.Card{}, []string{"Put by"}
	move.Creditor = model.Party{Name: "Alex Sample", IBAN: "GB33BUKB20201555555555"}
	h.samsOwnRead(noon.Add(-time.Minute), noon.AddDate(0, 0, 30), move)
	sam := h.claude("sam@example.com")
	row := func() entry {
		t.Helper()
		var got entriesAnswer
		call(t, sam, "list_account_transactions", map[string]any{"account": "rainy", "text": "put by"}, &got)
		if len(got.Transactions) != 1 {
			t.Fatalf("%+v", got.Transactions)
		}
		return got.Transactions[0]
	}
	if got := row().Untrusted; got.Shop != "To Main" || got.Merchant != "Put by" || got.CustomName != "" {
		t.Errorf("the move reads %+v", got)
	}
	h.must(h.store.RenameMerchant(t.Context(), "Put by", "Holiday jar"))
	if got := row().Untrusted; got.Shop != "Holiday jar" || got.CustomName != "Holiday jar" {
		t.Errorf("renamed, the move reads %+v", got)
	}
}

func TestTheNetWorthGivenIsTheOneTheAppShowsEachPerson(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.samsOwn()
	card := model.Account{Hash: "plastic", UID: "uid-plastic", Holder: "Alex Sample", Name: "Plastic", Kind: model.AccountCard,
		Currency: "EUR", State: model.AccountOpen}
	ctx := t.Context()
	conn, err := h.store.SaveApproval(ctx, 0, model.BankID{Country: "IE", Name: "Card Bank"},
		model.Session{ID: "s-3", ValidUntil: noon.AddDate(0, 0, 30), Accounts: []model.Account{card}})
	h.must(err)
	h.must(noKeys(h.store.SaveRead(ctx, model.Read{Connection: conn, At: noon, Accounts: []model.AccountRead{{
		Account: "plastic", State: model.AccountOpen, Balance: model.Balance{Amount: -41240, Booked: true},
	}}})))

	nets := map[string]string{}
	for email, person := range map[string]model.Person{"alex@example.com": h.alex, "sam@example.com": h.sam} {
		page, err := h.view.Accounts(ctx, person)
		h.must(err)
		var out accountsAnswer
		said, _ := call(t, h.claude(email), "list_accounts", nil, &out)
		want := [3]money{amount(*page.Have, page.Currency), amount(*page.Owed, page.Currency), amount(*page.Net, page.Currency)}
		if out.Have == nil || out.Owed == nil || out.Net == nil || [3]money{*out.Have, *out.Owed, *out.Net} != want {
			t.Fatalf("%s is told %v, %v, %v and the app shows %v", email, out.Have, out.Owed, out.Net, want)
		}
		if !strings.Contains(said, "net worth "+out.Net.String()) {
			t.Errorf("%s: said %q", email, said)
		}
		nets[email] = out.Net.Amount
		for _, a := range out.Accounts {
			if a.ID == "plastic" && (a.Owes == nil || a.Owes.Amount != "412.40" || a.Balance.Amount != "-412.40" || a.Worth != nil) {
				t.Errorf("the card: %+v", a)
			}
		}
	}
	if nets["alex@example.com"] == nets["sam@example.com"] {
		t.Errorf("both are given %v", nets)
	}
}
