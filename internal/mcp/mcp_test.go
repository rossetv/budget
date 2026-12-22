package mcp

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/store"
	"github.com/rossetv/budget/internal/view"
)

const askBudget = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_budget","arguments":{}}}`

// post sends one call as Claude would, with the given proof, and gives the status and body.
func (h *home) post(proof string) (int, string) {
	h.t.Helper()
	req, err := http.NewRequestWithContext(h.t.Context(), http.MethodPost, h.url, strings.NewReader(askBudget))
	h.must(err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := (&http.Client{Transport: proved{proof}}).Do(req)
	h.must(err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	h.must(err)
	return resp.StatusCode, string(body)
}

func TestOnlyAProofForClaudesPartForOneOfThePeopleIsLetIn(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	for what, p := range map[string]string{
		"no proof":                      "",
		"a proof for the site":          proof(t, "alex@example.com", access.Site),
		"a proof for the bank's return": proof(t, "alex@example.com", access.Connect),
		"an address that is nobody's":   proof(t, "nobody@example.com", access.MCP),
		"a proof that is not signed":    "e30.e30.",
	} {
		if status, body := h.post(p); status != http.StatusForbidden || body != "" {
			t.Errorf("%s: %d %q, want 403 and nothing", what, status, body)
		}
	}
	if strings.Contains(h.log.String(), "tool=") {
		t.Errorf("a tool ran for a refused request:\n%s", h.log)
	}
	if status, body := h.post(proof(t, "alex@example.com", access.MCP)); status != http.StatusOK || !strings.Contains(body, `"balance"`) {
		t.Errorf("the admin's own proof: %d %s", status, body)
	}
}

func TestSomeoneRemovedLosesClaudeAtTheNextCall(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	sam := h.claude("sam@example.com")
	var f figures
	if _, failed := call(t, sam, "get_budget", nil, &f); failed {
		t.Fatal("refused while still one of the people")
	}
	h.must(h.store.RemovePerson(t.Context(), h.sam.ID))
	if _, err := sam.CallTool(t.Context(), &sdk.CallToolParams{Name: "get_budget"}); err == nil {
		t.Error("the session kept answering after the person was removed")
	}
}

func TestReadToolsOnlyReadAndWriteToolsSayTheyChangeThings(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	list, err := h.claude("alex@example.com").ListTools(t.Context(), nil)
	h.must(err)
	destructive := []string{"delete_category", "change_budget", "set_tracking_start", "set_counted_accounts", "delete_category_rule", "attach_receipt", "remove_receipt", "remove_asset", "remove_plan_line"}
	for _, tool := range list.Tools {
		if !slices.Contains(toolNames, tool.Name) {
			t.Errorf("%s is offered but is not in toolNames", tool.Name)
		}
		a := tool.Annotations
		if a == nil || a.DestructiveHint == nil || a.OpenWorldHint == nil || *a.OpenWorldHint != (tool.Name == "refresh_from_bank" || tool.Name == "find_ticker") ||
			a.IdempotentHint && !slices.Contains(readNames, tool.Name) {
			t.Errorf("%s has incomplete annotations: %+v", tool.Name, a)
			continue
		}
		switch {
		case slices.Contains(readNames, tool.Name):
			if !a.ReadOnlyHint || *a.DestructiveHint {
				t.Errorf("read tool %s is not marked as only reading: %+v", tool.Name, a)
			}
		default:
			if a.ReadOnlyHint || *a.DestructiveHint != slices.Contains(destructive, tool.Name) {
				t.Errorf("write tool %s is marked wrongly: readOnly %v destructive %v", tool.Name, a.ReadOnlyHint, *a.DestructiveHint)
			}
		}
	}
	for _, name := range readNames {
		if !slices.ContainsFunc(list.Tools, func(tool *sdk.Tool) bool { return tool.Name == name }) {
			t.Errorf("read tool %s is not offered", name)
		}
	}
}

func TestAMemberIsNotToldWhatOnlyTheAdminHears(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var admin, member figures
	call(t, h.claude("alex@example.com"), "get_budget", nil, &admin)
	call(t, h.claude("sam@example.com"), "get_budget", nil, &member)
	if len(admin.Access) != 1 || admin.Access[0].DaysLeft != 3 {
		t.Errorf("the admin is not told the bank's access ends in 3 days: %+v", admin.Access)
	}
	if len(member.Access) != 0 {
		t.Errorf("the member is told of the bank's access: %+v", member.Access)
	}
}

func TestWhatIsPastTheLookBackIsOutOfReachAndSaysHowFarBackTheyCanSee(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var december purchases
	call(t, h.claude("alex@example.com"), "list_purchases", map[string]any{"from": "2026-12-01", "to": "2026-12-31"}, &december)
	if len(december.Purchases) != 1 {
		t.Fatalf("the admin's December: %+v", december.Purchases)
	}
	old := december.Purchases[0].ID

	sam := h.claude("sam@example.com")
	outOfReach := func(what string, tool string, args map[string]any) refusal {
		t.Helper()
		var r refusal
		_, failed := call(t, sam, tool, args, &r)
		if !failed || r.Error.Code != model.ProblemOutOfReach || r.Error.VisibleFrom != "2027-04-05" {
			t.Errorf("%s: %+v, want out of reach from 2027-04-05", what, r)
		}
		return r
	}
	existing := outOfReach("an old purchase", "get_purchase", map[string]any{"id": old})
	made := outOfReach("a purchase that never was", "get_purchase", map[string]any{"id": "no-such-purchase"})
	if existing != made {
		t.Errorf("an old purchase %+v and none at all %+v can be told apart", existing, made)
	}
	// Sam's periods end at the one of their first purchase in reach, so that asking past it says nothing of
	// what is stored before the look-back.
	var past refusal
	if _, failed := call(t, sam, "get_period", map[string]any{"ago": 10}, &past); !failed || past.Error.Code != model.ProblemNotFound || past.Error.VisibleFrom != "2027-04-05" {
		t.Errorf("an old period: %+v, want not found, visible from 2027-04-05", past)
	}
	outOfReach("December", "list_purchases", map[string]any{"from": "2026-12-01", "to": "2026-12-31"})

	var since purchases
	call(t, sam, "list_purchases", map[string]any{"from": "2026-12-01"}, &since)
	if since.VisibleFrom != "2027-04-05" || len(since.Purchases) != 4 {
		t.Errorf("from December on, a member gets %d purchases, visible from %q", len(since.Purchases), since.VisibleFrom)
	}
}

// Claude asked by each person: what is left, an earlier month, the IBAN of a transfer.
func TestClaudeAnswersWhatEachPersonAsks(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex, sam := h.claude("alex@example.com"), h.claude("sam@example.com")

	var left figures
	said, _ := call(t, sam, "get_budget", nil, &left)
	if left.Balance == nil || left.Balance.money != (money{Amount: "500.00", Currency: "EUR"}) || left.Balance.Kind != "available" {
		t.Errorf("balance %+v", left.Balance)
	}
	if left.Freshness.AgeSeconds != 480 || !strings.Contains(said, "8 minutes ago") {
		t.Errorf("the age is not said: %+v, %q", left.Freshness, said)
	}
	if *left.Budget != (money{Amount: "300.00", Currency: "EUR"}) || *left.BudgetLeft != (money{Amount: "0.00", Currency: "EUR"}) || *left.Extra != (money{Amount: "500.00", Currency: "EUR"}) {
		t.Errorf("budget %+v, left %+v, extra %+v", left.Budget, left.BudgetLeft, left.Extra)
	}

	var r refusal
	if _, failed := call(t, sam, "list_purchases", map[string]any{"from": "2026-12-01", "to": "2026-12-31"}, &r); !failed {
		t.Error("the member is given December")
	}
	var december purchases
	call(t, alex, "list_purchases", map[string]any{"from": "2026-12-01", "to": "2026-12-31"}, &december)
	if *december.Total != (money{Amount: "30.00", Currency: "EUR"}) || december.Purchases[0].Untrusted.Shop != "Winter Market" {
		t.Errorf("the admin's December: %+v", december)
	}

	var lastWeek figures
	call(t, alex, "get_period", map[string]any{"ago": 1}, &lastWeek)
	if len(lastWeek.Days) != 1 || lastWeek.Days[0].Purchases[0].IBAN != rentIBAN || lastWeek.Days[0].Purchases[0].Way != "bank transfer" {
		t.Errorf("last week's transfer: %+v", lastWeek.Days)
	}
}

func TestThePurchasesSayWhoPaidAndHow(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var week figures
	call(t, h.claude("sam@example.com"), "get_period", nil, &week)
	if len(week.Days) != 2 {
		t.Fatalf("days %+v", week.Days)
	}
	grocer := week.Days[1].Purchases[0]
	if grocer.PaidBy != "Sam" || !grocer.PaidByYou || grocer.Card == nil || grocer.Card.Last4 != "2222" ||
		grocer.Amount != (money{Amount: "19.99", Currency: "EUR"}) || grocer.Time != "13:00" {
		t.Errorf("Sam's purchase: %+v", grocer)
	}
	if bakery := week.Days[0].Purchases[1]; bakery.PaidBy != "Alex" || bakery.PaidByYou {
		t.Errorf("Alex's purchase: %+v", bakery)
	}
}

func TestTheLogHoldsNoFiguresNamesOrAddresses(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")
	var week figures
	call(t, alex, "get_period", nil, &week)
	var one onePurchase
	call(t, alex, "get_purchase", map[string]any{"id": week.Days[0].Purchases[0].ID}, &one)
	if one.Purchase.Untrusted.Shop != canaryShop {
		t.Fatalf("the canary was not read: %+v", one.Purchase)
	}
	for _, tool := range []string{"get_budget", "list_purchases", "what_is_not_counted", "list_categories", "list_merchants"} {
		var out map[string]any
		call(t, alex, tool, nil, &out)
	}
	for tool, args := range map[string]map[string]any{
		"find_purchases":  {"text": "canarywharf", "merchant": canaryShop, "min": "900"},
		"spending_totals": {"group_by": "merchant"},
	} {
		var out map[string]any
		call(t, alex, tool, args, &out)
	}
	h.post(proof(t, "nobody@example.com", access.MCP))

	log := h.log.String()
	if !strings.Contains(log, "tool=get_purchase") {
		t.Fatalf("the calls were not logged:\n%s", log)
	}
	for _, secret := range []string{canaryShop, "987.65", "98765", rentIBAN, "Sample Lettings", "example.com", "Alex", "500.00"} {
		if strings.Contains(log, secret) {
			t.Errorf("the log holds %q:\n%s", secret, log)
		}
	}
}

func TestAmountsKeepTheirCurrencysDecimals(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		cents model.Cents
		code  string
		want  string
	}{
		{-5, "EUR", "-0.05"},
		{123456, "EUR", "1234.56"},
		{1234, "JPY", "1234"},
		{1234, "KWD", "1.234"},
		{5, "KWD", "0.005"},
	} {
		if got := amount(c.cents, model.CurrencyOf(c.code)); got.Amount != c.want || got.Currency != c.code {
			t.Errorf("%d %s gives %+v, want %s", c.cents, c.code, got, c.want)
		}
	}
}

func TestARefusedCallLogsItsProblemCodeAndAnInternalOneItsError(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")
	var r refusal
	call(t, alex, "list_purchases", map[string]any{"from": "not a day"}, &r)
	call(t, alex, "get_purchase", map[string]any{"id": "no-such-purchase"}, &r)
	call(t, h.claude("sam@example.com"), "get_purchase", map[string]any{"id": "no-such-purchase"}, &r)
	log := h.log.String()
	for _, code := range []string{"problem=bad-request", "problem=not-found", "problem=out-of-reach"} {
		if !strings.Contains(log, code) {
			t.Errorf("the log lacks %s:\n%s", code, log)
		}
	}
	if strings.Contains(log, "level=ERROR") {
		t.Errorf("a refusal that is the caller's is logged as an error:\n%s", log)
	}

	h.shut.Store(true)
	h.must(h.store.Close())
	if _, failed := call(t, alex, "get_budget", nil, &r); !failed || r.Error.Code != model.ProblemInternal {
		t.Fatalf("a closed store gave %+v", r)
	}
	log = h.log.String()
	if !strings.Contains(log, "level=ERROR") || !strings.Contains(log, "problem=internal") {
		t.Errorf("the internal error is not logged:\n%s", log)
	}
	for _, secret := range []string{canaryShop, "987.65", rentIBAN, "Sample Lettings", "example.com", "Alex"} {
		if strings.Contains(log, secret) {
			t.Errorf("the log holds %q:\n%s", secret, log)
		}
	}
}

// crowd adds n card purchases on one day, each from a shop with a long name.
func (h *home) crowd(day model.Date, n int, shopName string) {
	h.t.Helper()
	ctx := h.t.Context()
	l, err := h.store.Ledger(ctx)
	h.must(err)
	var entries []model.Entry
	for i := range n {
		e := shop(bought(day, "1111", model.Cents(100+i)), shopName)
		entries = append(entries, e)
	}
	h.must(noKeys(h.store.SaveRead(ctx, model.Read{Connection: l.Connections[0].ID, At: noon.Add(-5 * time.Minute), Accounts: []model.AccountRead{{
		Account: "main", Ticks: l.Accounts[0].Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 50000}, Entries: entries,
	}}})))
}

func TestALongListStopsAtAWholeDayAndGivesNoTotal(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.crowd("2027-05-04", 200, "Corner Grocer") // 202 that day, 100 and one more the day before
	h.crowd("2027-05-03", 100, "Corner Grocer")
	alex := h.claude("alex@example.com")

	var week figures
	call(t, alex, "get_period", nil, &week)
	got := 0
	for _, d := range week.Days {
		got += len(d.Purchases)
	}
	if !week.Truncated || len(week.Days) != 1 || got != 202 {
		t.Errorf("the week gave %d days and %d purchases, truncated %v; want the first whole day only", len(week.Days), got, week.Truncated)
	}

	var list map[string]any
	call(t, alex, "list_purchases", map[string]any{"from": "2027-05-03", "to": "2027-05-04"}, &list)
	if list["truncated"] != true || list["total"] != nil || len(list["purchases"].([]any)) != maxPurchases {
		t.Errorf("the list: truncated %v, total %v, %d purchases", list["truncated"], list["total"], len(list["purchases"].([]any)))
	}
}

func TestBankTextIsCutToAFewHundredCharacters(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", 1000)
	got := purchaseOf(model.Purchase{Name: long, BankText: long + "x"}, model.CurrencyOf("EUR"), nil, 0, model.Currency{})
	for _, s := range []string{got.Untrusted.Shop, got.Untrusted.BankText} {
		if n := len([]rune(s)); n != maxText || !utf8.ValidString(s) {
			t.Errorf("text of %d characters, valid %v; want %d", n, utf8.ValidString(s), maxText)
		}
	}
	if short := purchaseOf(model.Purchase{Name: "Corner Grocer"}, model.CurrencyOf("EUR"), nil, 0, model.Currency{}); short.Untrusted.Shop != "Corner Grocer" {
		t.Errorf("a short name was changed: %q", short.Untrusted.Shop)
	}
}

func TestBeforeSetupNothingCountsAndNothingSaysEverythingIs(t *testing.T) {
	t.Parallel()
	for _, state := range []model.PageState{model.StateNew, model.StateLoading} {
		page := model.PeriodPage{State: state}
		said := countedSaid(page)
		if strings.Contains(said, "Every account that counts is in the figures") || said != stateSaid(page) {
			t.Errorf("state %s says %q", state, said)
		}
	}
}

func TestWhatIsNotCountedSaysWhenTrackingBegan(t *testing.T) {
	t.Parallel()
	page := model.PeriodPage{State: model.StateLive, TrackFrom: "2027-05-03"}
	for _, missing := range [][]string{nil, {"Current account"}} {
		page.Missing = missing
		if said := countedSaid(page); !strings.Contains(said, "Tracking began on 2027-05-03") {
			t.Errorf("missing %v says %q", missing, said)
		}
	}
	if !slices.ContainsFunc(neverSpending, func(s string) bool { return strings.Contains(s, "before the day tracking began") }) {
		t.Errorf("the start is not among %q", neverSpending)
	}
	if said := countedSaid(model.PeriodPage{State: model.StateLive}); strings.Contains(said, "Tracking") {
		t.Errorf("no start, yet %q", said)
	}
}

func TestAnUnreadBalanceIsSaidPlainlyAndNeverAsARefusal(t *testing.T) {
	t.Parallel()
	next := noon.Add(15 * time.Minute)
	page := model.PeriodPage{State: model.StateLive, Freshness: model.Freshness{NextTry: &next}}
	_, said := (&tools{}).figures(t.Context(), page, false)
	for _, wrong := range []string{"refused", "bank has not been read", "none gave a balance"} {
		if strings.Contains(said, wrong) {
			t.Errorf("%q in %q", wrong, said)
		}
	}
	for _, right := range []string{"No balance has been read yet", "not asked again before 2027-05-05 11:15"} {
		if !strings.Contains(said, right) {
			t.Errorf("%q missing from %q", right, said)
		}
	}
}

func TestWithNoAccountCountingTheListOfPurchasesSaysSoAndGivesNoTotal(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	h := &home{t: t, store: s, view: view.New(s, func() time.Time { return noon }), log: &syncBuffer{}}
	h.alex, err = s.Claim(ctx, "alex@example.com")
	h.must(err)
	srv := httptest.NewServer(New(h.view, h.find, Changes{}, access.New(team, audiences), slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	h.url = srv.URL

	var out purchases
	said, failed := call(t, h.claude("alex@example.com"), "list_purchases", nil, &out)
	if failed || out.Total != nil || !strings.HasPrefix(said, "No account counts yet, so there are no figures.") || strings.Contains(said, "  ") {
		t.Errorf("failed %v, total %+v, said %q", failed, out.Total, said)
	}
}

func TestAPeriodNothingIsStoredForStillSaysHowFarBackThePersonCanSee(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	year := model.LookBackYear
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{LookBack: &year}))
	var r refusal
	_, failed := call(t, h.claude("sam@example.com"), "get_period", map[string]any{"ago": 40}, &r)
	if !failed || r.Error.Code != model.ProblemNotFound || r.Error.VisibleFrom != "2026-05-05" || !strings.Contains(r.Error.Message, "2026-05-05") {
		t.Errorf("%+v", r)
	}
	var admin refusal
	call(t, h.claude("alex@example.com"), "get_period", map[string]any{"ago": 40}, &admin)
	if admin.Error.Code != model.ProblemNotFound || admin.Error.VisibleFrom != "" {
		t.Errorf("someone with no limit is told a limit: %+v", admin)
	}
}

// postRaw sends one body to the server at url as Alex's Claude and gives the status and body.
func (h *home) postRaw(url, body string) (int, string) {
	h.t.Helper()
	req, err := http.NewRequestWithContext(h.t.Context(), http.MethodPost, url, strings.NewReader(body))
	h.must(err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := (&http.Client{Transport: proved{proof(h.t, "alex@example.com", access.MCP)}}).Do(req)
	h.must(err)
	defer func() { _ = resp.Body.Close() }()
	got, err := io.ReadAll(resp.Body)
	h.must(err)
	return resp.StatusCode, string(got)
}

func TestAToolNobodyOffersIsRefusedAndTheNextCallStillWorks(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	_, body := h.postRaw(h.url, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"move_money","arguments":{"amount":50}}}`)
	if !strings.Contains(body, `"error"`) {
		t.Errorf("an unknown tool was not answered with an error: %s", body)
	}
	if status, body := h.post(proof(t, "alex@example.com", access.MCP)); status != http.StatusOK || !strings.Contains(body, "budgetLeft") {
		t.Errorf("the call after it gave %d %s", status, body)
	}
}

func TestAPanicInAToolIsAnsweredAndTheNextCallIsServed(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	log := &syncBuffer{}
	// Without a view every tool fails by a nil dereference.
	srv := httptest.NewServer(New(nil, h.find, Changes{}, access.New(team, audiences), slog.New(slog.NewTextHandler(log, nil))))
	t.Cleanup(srv.Close)
	for range 2 {
		status, body := h.postRaw(srv.URL, askBudget)
		if status == http.StatusOK && !strings.Contains(body, `"error"`) && !strings.Contains(body, `"isError":true`) {
			t.Errorf("a panic was answered as success: %s", body)
		}
	}
	if status, _ := h.postRaw(srv.URL, `{"jsonrpc":"2.0","id":1,"method":"ping"}`); status != http.StatusOK {
		t.Errorf("the server did not go on after a panic: %d", status)
	}
	if !strings.Contains(log.String(), "mcp panic") {
		t.Errorf("the panic was not logged:\n%s", log.String())
	}
	if strings.Contains(log.String(), "example.com") {
		t.Errorf("the log holds an address:\n%s", log.String())
	}
}

// noKeys drops the new entries SaveRead names, for a test that needs only its error.
func noKeys(_ []model.EntryKey, err error) error { return err }
