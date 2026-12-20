package mcp

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

// quietReader is the reader's three writes on the real store, with none of its bank reads: it has no bank
// to ask, so a tool that reached for one would not compile.
type quietReader struct {
	h     *home
	quiet atomic.Int32
}

func (r *quietReader) ChangeBudgets(ctx context.Context, e model.BudgetEdit) error {
	return r.h.store.ChangeBudgets(ctx, func(l model.Ledger) (model.BudgetPlan, error) { return rules.New(l, noon).Plan(e) })
}

func (r *quietReader) SetTracking(ctx context.Context, from model.Date) error {
	if from > "2027-05-05" {
		return model.ErrFuture
	}
	return r.h.store.UpdateInstallation(ctx, func(i *model.Installation) { i.TrackFrom, i.TrackingAsked = from, true })
}

func (r *quietReader) CountQuietly(ctx context.Context, accounts []string) error {
	r.quiet.Add(1)
	return r.h.store.Count(ctx, accounts, func(model.Ledger) model.Kept { return model.Kept{} })
}

type wakes struct{ n atomic.Int32 }

func (w *wakes) Wake() { w.n.Add(1) }

// houseWith serves the home again with a reader and a rate fetcher behind the write tools, and a second open account.
func houseWith(t *testing.T) (*home, *quietReader, *wakes) {
	t.Helper()
	h := newHome(t)
	r, w := &quietReader{h: h}, &wakes{}
	second := model.Account{Hash: "second", UID: "uid-second", Holder: "Alex Sample", Name: "Holiday", Kind: model.AccountCurrent,
		IBAN: "GB94BARC10201530093459", Currency: "EUR", State: model.AccountOpen}
	_, err := h.store.SaveApproval(t.Context(), 0, model.BankID{Country: "IE", Name: "Other Bank"},
		model.Session{ID: "s-2", ValidUntil: noon.AddDate(0, 0, 30), Accounts: []model.Account{second}})
	h.must(err)
	srv := httptest.NewServer(New(h.view, h.find, Changes{Store: h.store, Reader: r, Rates: w}, access.New(team, audiences), slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(srv.Close)
	h.url = srv.URL
	return h, r, w
}

type budgetsOut struct {
	Before, After []budgetRow
	Changes       int
}

func TestAMemberIsRefusedTheAdminsTools(t *testing.T) {
	h, r, w := houseWith(t)
	sam := h.claude("sam@example.com")
	before, err := h.view.Settings(t.Context())
	h.must(err)
	for tool, args := range map[string]map[string]any{
		"change_budget":        {"op": "add", "first": "2027-06-01", "amount": "100", "every": "weekly"},
		"set_tracking_start":   {"from": "2027-05-01"},
		"set_counted_accounts": {"accounts": []string{"second"}},
	} {
		var out refusal
		_, failed := call(t, sam, tool, args, &out)
		if !failed || out.Error.Code != ProblemAdminOnly {
			t.Errorf("%s: failed %v code %q, want refused as admin-only", tool, failed, out.Error.Code)
		}
	}
	after, err := h.view.Settings(t.Context())
	h.must(err)
	if len(after.Budgets.Entries) != len(before.Budgets.Entries) || after.TrackFrom != before.TrackFrom || r.quiet.Load() != 0 || w.n.Load() != 0 {
		t.Errorf("a refused member changed something: %+v", after.Budgets)
	}
	counted, err := h.view.Settings(t.Context())
	h.must(err)
	for _, a := range counted.Banks[len(counted.Banks)-1].Accounts {
		if a.Counts {
			t.Error("the second account counts after a member asked")
		}
	}
}

func TestTheAdminChangesBudgets(t *testing.T) {
	h, _, _ := houseWith(t)
	alex := h.claude("alex@example.com")
	var out budgetsOut
	said, failed := call(t, alex, "change_budget", map[string]any{"op": "add", "first": "2027-06-01", "amount": "250.50", "every": "weekly"}, &out)
	if failed || len(out.Before) != 1 || len(out.After) != 2 {
		t.Fatalf("add: failed %v, %d before and %d after (%s)", failed, len(out.Before), len(out.After), said)
	}
	if got := out.After[0]; got.First != "2027-06-01" || got.Amount == nil || got.Amount.Amount != "250.50" || got.Every != "weekly" {
		t.Errorf("the new budget came back as %+v", got)
	}
	call(t, alex, "change_budget", map[string]any{"op": "change", "first": "2027-06-01", "amount": "275", "every": "monthly"}, &out)
	if got := out.After[0]; got.Amount.Amount != "275.00" || got.Every != "monthly" || got.First != "2027-06-01" {
		t.Errorf("the changed budget came back as %+v", got)
	}
	_, failed = call(t, alex, "change_budget", map[string]any{"op": "remove", "first": "2027-06-01"}, &out)
	if failed || len(out.After) != 1 {
		t.Errorf("remove: failed %v, %d left", failed, len(out.After))
	}
}

func TestABudgetTheRulesRefuseIsRefusedPlainly(t *testing.T) {
	h, _, _ := houseWith(t)
	alex := h.claude("alex@example.com")
	cases := []struct {
		field string
		args  map[string]any
	}{
		{"amount", map[string]any{"op": "add", "first": "2027-06-01", "amount": "-5", "every": "weekly"}},
		{"amount", map[string]any{"op": "add", "first": "2027-06-01", "every": "weekly"}},
		{"every", map[string]any{"op": "add", "first": "2027-06-01", "amount": "5", "every": "yearly"}},
		{"first", map[string]any{"op": "add", "first": "June", "amount": "5", "every": "weekly"}},
		{"op", map[string]any{"op": "burn"}},
	}
	for _, c := range cases {
		var out refusal
		_, failed := call(t, alex, "change_budget", c.args, &out)
		if !failed || out.Error.Code != model.ProblemBadRequest || out.Error.Field != c.field {
			t.Errorf("%v: failed %v, problem %+v", c.args, failed, out.Error)
		}
	}
	var out refusal
	call(t, alex, "change_budget", map[string]any{"op": "remove", "first": "beginning"}, &out)
	if out.Error.Message == "" {
		t.Error("removing the only budget was not refused")
	}
}

func TestTheAdminMovesTheTrackingStart(t *testing.T) {
	h, _, _ := houseWith(t)
	alex := h.claude("alex@example.com")
	var out trackingChanged
	_, failed := call(t, alex, "set_tracking_start", map[string]any{"from": "2027-05-04"}, &out)
	if failed || out.After.From != "2027-05-04" || out.Before.From != "" || out.After.Hidden <= out.Before.Hidden {
		t.Errorf("failed %v, tracking %+v", failed, out)
	}
	_, failed = call(t, alex, "set_tracking_start", map[string]any{"from": ""}, &out)
	if failed || out.After.From != "" || out.Before.From != "2027-05-04" || out.After.Hidden != 0 {
		t.Errorf("clearing: failed %v, tracking %+v", failed, out)
	}
	for _, from := range []string{"2027-05-06", "last week"} {
		var bad refusal
		_, failed = call(t, alex, "set_tracking_start", map[string]any{"from": from}, &bad)
		if !failed || bad.Error.Field != "from" {
			t.Errorf("%q: failed %v, problem %+v", from, failed, bad.Error)
		}
	}
	s, err := h.view.Settings(t.Context())
	h.must(err)
	if s.TrackFrom != "" {
		t.Errorf("a refused start was kept: %q", s.TrackFrom)
	}
}

func TestTheAdminChoosesCountedAccountsWithoutAskingTheBank(t *testing.T) {
	h, r, _ := houseWith(t)
	alex := h.claude("alex@example.com")
	var out countedChanged
	said, failed := call(t, alex, "set_counted_accounts", map[string]any{"accounts": []string{"main", "second"}}, &out)
	if failed || len(out.Before) != 1 || len(out.After) != 2 || r.quiet.Load() != 1 {
		t.Fatalf("failed %v, %+v, quiet saves %d (%s)", failed, out, r.quiet.Load(), said)
	}
	var bad refusal
	for _, accounts := range [][]string{{}, {"nobody"}} {
		_, failed = call(t, alex, "set_counted_accounts", map[string]any{"accounts": accounts}, &bad)
		if !failed || bad.Error.Field != "accounts" {
			t.Errorf("%v: failed %v, problem %+v", accounts, failed, bad.Error)
		}
	}
}

func TestAnyoneChangesTheirOwnProfile(t *testing.T) {
	h, _, w := houseWith(t)
	sam := h.claude("sam@example.com")
	var out profileChanged
	_, failed := call(t, sam, "change_my_profile", map[string]any{"name": " Sammy ", "currency": "USD", "time_zone": "America/New_York"}, &out)
	if failed || out.Before.Name != "Sam" || out.After.Name != "Sammy" || out.After.Currency != "USD" || out.After.TimeZone != "America/New_York" || out.Before.TimeZone != "Europe/Dublin" {
		t.Fatalf("failed %v, profile %+v", failed, out)
	}
	if w.n.Load() != 1 {
		t.Errorf("rates were woken %d times for a new currency", w.n.Load())
	}
	call(t, sam, "change_my_profile", map[string]any{"time_zone": ""}, &out)
	if w.n.Load() != 1 || out.After.TimeZone != "" || out.After.Name != "Sammy" {
		t.Errorf("a time zone change woke rates or lost the rest: %+v", out)
	}
	people, err := h.store.People(t.Context())
	h.must(err)
	for _, p := range people {
		if p.ID == h.alex.ID && p.Name != "Alex" {
			t.Errorf("Alex was renamed %q", p.Name)
		}
	}
	for field, args := range map[string]map[string]any{
		"name": {"name": "  "}, "timeZone": {"time_zone": "Mars/Base"}, "currency": {"currency": "XYZ"},
	} {
		var bad refusal
		_, failed = call(t, sam, "change_my_profile", args, &bad)
		if !failed || bad.Error.Field != field {
			t.Errorf("%v: failed %v, problem %+v", args, failed, bad.Error)
		}
	}
}
