package mcp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

// fiveHundred gives 500 tenge to the euro, from a day over three days old.
type fiveHundred struct{}

func (fiveHundred) Wake() {}
func (fiveHundred) Rate(_ context.Context, from, to string, _ model.Date) (model.Rate, error) {
	if from != "EUR" || to != "KZT" {
		return model.Rate{}, model.ErrNoRate
	}
	return model.Rate{Value: 500, Day: "2027-05-01"}, nil
}

// served starts the tools again over a view with the given options, for the same household.
func (h *home) served(opts ...view.Option) {
	h.t.Helper()
	v := view.New(h.store, func() time.Time { return noon }, opts...)
	srv := httptest.NewServer(New(v, h.find, access.New(team, audiences), slog.New(slog.NewTextHandler(h.log, nil))))
	h.t.Cleanup(srv.Close)
	h.url = srv.URL
}

func TestClaudeGetsBothAmountsTheRateAndItsDay(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	code := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Currency: &code}))
	h.served(view.WithFX(fiveHundred{}))

	var f figures
	said, failed := call(t, h.claude("sam@example.com"), "get_budget", nil, &f)
	if failed || f.Balance == nil || f.Balance.Currency != "KZT" || f.Balance.Amount != "250000" ||
		f.Balance.InAccount == nil || f.Balance.InAccount.Currency != "EUR" || f.Balance.InAccount.Amount != "500.00" {
		t.Fatalf("balance %+v", f.Balance)
	}
	if f.Rate == nil || f.Rate.Rate != 500 || f.Rate.Day != "2027-05-01" || f.Rate.From != "EUR" || f.Rate.To != "KZT" {
		t.Errorf("rate %+v", f.Rate)
	}
	if !strings.Contains(said, "500 KZT") || !strings.Contains(said, "2027-05-01") {
		t.Errorf("the sentence leaves out the rate or its day: %s", said)
	}

	var list purchases
	call(t, h.claude("sam@example.com"), "list_purchases", map[string]any{"from": "2027-05-03"}, &list)
	grocer := list.Purchases[len(list.Purchases)-1]
	if grocer.Amount.Amount != "9995" || grocer.Amount.InAccount == nil || grocer.Amount.InAccount.Amount != "19.99" || grocer.Rate == nil || grocer.Rate.Rate != 500 {
		t.Errorf("the purchase %+v rate %+v", grocer.Amount, grocer.Rate)
	}
	if list.Total == nil || list.Total.InAccount == nil || list.Total.InAccount.Currency != "EUR" {
		t.Errorf("total %+v", list.Total)
	}

	var admin figures
	call(t, h.claude("alex@example.com"), "get_budget", nil, &admin)
	if admin.Balance.Currency != "EUR" || admin.Balance.InAccount != nil || admin.Rate != nil {
		t.Errorf("Alex, who chose nothing, got %+v and %+v", admin.Balance, admin.Rate)
	}
}

func TestAnAnswerForSomeoneWhoChoseNothingHasNothingNew(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.served(view.WithFX(fiveHundred{}))
	for tool, args := range map[string]map[string]any{"get_budget": nil, "get_period": nil, "list_purchases": {"from": "2027-05-03"}} {
		var raw json.RawMessage
		call(t, h.claude("sam@example.com"), tool, args, &raw)
		for _, word := range []string{"inAccount", `"rate"`, "trackingBegan"} {
			if strings.Contains(string(raw), word) {
				t.Errorf("%s holds %s for a person with nothing chosen", tool, word)
			}
		}
	}
}

func TestClaudeIsNeverGivenWhatTrackingLeavesOut(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")
	var december purchases
	call(t, alex, "list_purchases", map[string]any{"from": "2026-12-01", "to": "2026-12-31"}, &december)
	old := december.Purchases[0].ID
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackFrom = "2027-05-03" }))

	var all purchases
	said, _ := call(t, alex, "list_purchases", map[string]any{"from": "2026-01-01"}, &all)
	for _, p := range all.Purchases {
		if p.Date < "2027-05-03" {
			t.Errorf("a purchase of %s is given", p.Date)
		}
	}
	if all.VisibleFrom != "2027-05-03" || !strings.Contains(said, "Tracking began on 2027-05-03") {
		t.Errorf("from %q: %s", all.VisibleFrom, said)
	}
	var f figures
	call(t, alex, "get_budget", nil, &f)
	if f.TrackFrom != "2027-05-03" || !f.Reach.Limited {
		t.Errorf("tracking began %q, limited %v", f.TrackFrom, f.Reach.Limited)
	}
	var r refusal
	for tool, args := range map[string]map[string]any{
		"get_period":     {"ago": 5},
		"list_purchases": {"from": "2026-12-01", "to": "2026-12-31"},
	} {
		if _, failed := call(t, alex, tool, args, &r); !failed || r.Error.Code != model.ProblemOutOfReach || r.Error.VisibleFrom != "2027-05-03" ||
			!strings.Contains(r.Error.Message, "Tracking began") {
			t.Errorf("%s: %+v", tool, r)
		}
	}
	var hidden, never refusal
	call(t, alex, "get_purchase", map[string]any{"id": old}, &hidden)
	call(t, alex, "get_purchase", map[string]any{"id": "no-such-purchase"}, &never)
	if hidden != never || hidden.Error.Code != model.ProblemOutOfReach {
		t.Errorf("a hidden purchase %+v can be told from none %+v", hidden, never)
	}
}
