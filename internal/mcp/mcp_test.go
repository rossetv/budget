package mcp

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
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

func TestEveryToolOnlyReads(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	list, err := h.claude("alex@example.com").ListTools(t.Context(), nil)
	h.must(err)
	var got []string
	for _, tool := range list.Tools {
		got = append(got, tool.Name)
		a := tool.Annotations
		if a == nil || !a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint {
			t.Errorf("%s is not marked as only reading: %+v", tool.Name, a)
		}
	}
	slices.Sort(got)
	want := slices.Sorted(slices.Values(toolNames))
	if !slices.Equal(got, want) {
		t.Errorf("tools %v, want only %v", got, want)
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
	outOfReach("an old period", "get_period", map[string]any{"ago": 10})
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
	if left.Balance == nil || left.Balance.money != (money{"500.00", "EUR"}) || left.Balance.Kind != "available" {
		t.Errorf("balance %+v", left.Balance)
	}
	if left.Freshness.AgeSeconds != 480 || !strings.Contains(said, "8 minutes ago") {
		t.Errorf("the age is not said: %+v, %q", left.Freshness, said)
	}
	if *left.Budget != (money{"300.00", "EUR"}) || *left.BudgetLeft != (money{"0.00", "EUR"}) || *left.Extra != (money{"500.00", "EUR"}) {
		t.Errorf("budget %+v, left %+v, extra %+v", left.Budget, left.BudgetLeft, left.Extra)
	}

	var r refusal
	if _, failed := call(t, sam, "list_purchases", map[string]any{"from": "2026-12-01", "to": "2026-12-31"}, &r); !failed {
		t.Error("the member is given December")
	}
	var december purchases
	call(t, alex, "list_purchases", map[string]any{"from": "2026-12-01", "to": "2026-12-31"}, &december)
	if *december.Total != (money{"30.00", "EUR"}) || december.Purchases[0].Untrusted.Shop != "Winter Market" {
		t.Errorf("the admin's December: %+v", december)
	}

	var lastWeek figures
	call(t, alex, "get_period", map[string]any{"ago": 1}, &lastWeek)
	if len(lastWeek.Days) != 1 || lastWeek.Days[0].Purchases[0].IBAN != rentIBAN || lastWeek.Days[0].Purchases[0].Kind != "bank transfer" {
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
		grocer.Amount != (money{"19.99", "EUR"}) || grocer.Time != "13:00" {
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
	for _, tool := range []string{"get_budget", "list_purchases", "what_is_not_counted"} {
		var out map[string]any
		call(t, alex, tool, nil, &out)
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
