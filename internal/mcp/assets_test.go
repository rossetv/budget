package mcp

import (
	"context"
	"log/slog"
	"maps"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

func fmtID(n int64) string { return strconv.FormatInt(n, 10) }

// priced starts the tools again with exchange rates and a price source.
func (h *home) priced(p model.Prices) {
	h.t.Helper()
	v := view.New(h.store, func() time.Time { return noon }, view.WithFX(fiveHundred{}))
	srv := httptest.NewServer(New(v, h.find, Changes{Store: h.store, Prices: p}, access.New(team, audiences), slog.New(slog.DiscardHandler)))
	h.t.Cleanup(srv.Close)
	h.url = srv.URL
}

// source finds one share quoted in pence, or gives its error.
type source struct {
	model.Prices
	err error
}

func (s source) Search(context.Context, string) ([]model.Listing, error) {
	return []model.Listing{{Symbol: "EXBD.LON", Name: "Example Bond Fund", Exchange: "London", Currency: "GBX"}}, s.err
}

func (s source) KeepShown(context.Context) error { return nil }

// askers is a source that notes whom each search and shown price was for.
type askers struct {
	source
	whom chan int64
}

func (a askers) Search(ctx context.Context, term string) ([]model.Listing, error) {
	a.whom <- model.Asker(ctx)
	return a.source.Search(ctx, term)
}

func (a askers) KeepShown(ctx context.Context) error {
	a.whom <- model.Asker(ctx)
	return nil
}

func TestSearchingAndAddingSharesSayWhomTheyAreFor(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	p := askers{whom: make(chan int64, 8)}
	h.priced(p)
	sam := h.claude("sam@example.com")
	call(t, sam, "find_ticker", map[string]any{"text": "exbd"}, new(any))
	var added thingChanged
	said, failed := call(t, sam, "add_asset", map[string]any{"kind": "shares", "name": "Example Bond Fund", "symbol": "EXBF.AMS", "currency": "EUR", "units": "2"}, &added)
	if failed {
		t.Fatalf("adding said %s", said)
	}
	if n := len(p.whom); n != 2 {
		t.Fatalf("asked %d times", n)
	}
	if searched, kept := <-p.whom, <-p.whom; searched == 0 || kept != searched {
		t.Errorf("searched for %d, kept for %d", searched, kept)
	}
}

func TestAThingKeptByHandIsAddedChangedAndRemovedByItsKeeperAlone(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.priced(source{})
	sam, alex := h.claude("sam@example.com"), h.claude("alex@example.com")

	var added thingChanged
	said, failed := call(t, sam, "add_asset", map[string]any{"kind": "shares", "name": "Example World", "currency": "EUR", "units": "2.5", "price": "10.125"}, &added)
	if failed || added.After == nil || added.After.Units != "2.5" || added.After.Price == nil || added.After.Price.Amount != "10.125" || added.After.Worth.Amount != "25.31" {
		t.Fatalf("add: %s %+v", said, added.After)
	}
	id := added.After.ID

	var r refusal
	_, failed = call(t, sam, "change_asset", map[string]any{"id": id, "units": "0"}, &r)
	if !failed || r.Error.Field != "units" {
		t.Errorf("no units at all: %+v", r)
	}
	var changed thingChanged
	call(t, sam, "change_asset", map[string]any{"id": id, "units": "4"}, &changed)
	if changed.Before == nil || changed.Before.Units != "2.5" || changed.After.Units != "4" || changed.After.Worth.Amount != "40.50" || changed.After.Untrusted.Name != "Example World" {
		t.Errorf("change: %+v %+v", changed.Before, changed.After)
	}

	var list accountsAnswer
	call(t, alex, "list_accounts", nil, &list)
	if len(list.Things) != 0 {
		t.Errorf("the admin is shown Sam's: %+v", list.Things)
	}
	for tool, args := range map[string]map[string]any{"change_asset": {"id": id, "units": "1"}, "remove_asset": {"id": id}} {
		if _, failed := call(t, alex, tool, args, &r); !failed || r.Error.Code != model.ProblemNotFound {
			t.Errorf("%s by another: %v %+v", tool, failed, r)
		}
	}
	var removed thingChanged
	call(t, sam, "remove_asset", map[string]any{"id": id}, &removed)
	call(t, sam, "list_accounts", nil, &list)
	if removed.Before == nil || removed.Before.Units != "4" || len(list.Things) != 0 {
		t.Errorf("remove: %+v, left %+v", removed.Before, list.Things)
	}
}

func TestATickerSearchGivesPoundsForPenceAndKeepsARefusedKeyFromAMember(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.priced(source{})
	var found tickersAnswer
	call(t, h.claude("sam@example.com"), "find_ticker", map[string]any{"text": "exbd"}, &found)
	if len(found.Listings) != 1 || found.Listings[0].Symbol != "EXBD.LON" || found.Listings[0].Currency != "GBP" {
		t.Errorf("found %+v", found)
	}

	h.priced(source{err: model.ErrKeyRefused})
	for email, want := range map[string]model.ProblemCode{"sam@example.com": "no-price-key", "alex@example.com": "key-refused"} {
		var r refusal
		if _, failed := call(t, h.claude(email), "find_ticker", map[string]any{"text": "exbd"}, &r); !failed || r.Error.Code != want {
			t.Errorf("%s: %+v, want %s", email, r, want)
		}
	}
}

func TestAFieldThatDoesNotFitTheKindIsRefusedAndCashNeedsItsAmount(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.priced(source{})
	sam := h.claude("sam@example.com")
	shares := map[string]any{"kind": "shares", "name": "Example World", "currency": "EUR", "units": "1", "price": "2"}
	cash := map[string]any{"kind": "cash", "name": "Jar", "currency": "EUR", "amount": "0"}
	with := func(base map[string]any, field string, value any) map[string]any {
		out := maps.Clone(base)
		if out[field] = value; value == nil {
			delete(out, field)
		}
		return out
	}
	for _, c := range []struct {
		args  map[string]any
		field string
	}{
		{with(shares, "amount", "5"), "amount"},
		{with(cash, "units", "3"), "units"},
		{with(cash, "price", "3"), "price"},
		{with(cash, "symbol", "EXBD.LON"), "symbol"},
		{with(shares, "exchange", "London"), "exchange"},
		{with(cash, "amount", nil), "amount"},
		{with(with(cash, "kind", "other"), "amount", nil), "amount"},
	} {
		var r refusal
		if _, failed := call(t, sam, "add_asset", c.args, &r); !failed || r.Error.Field != c.field {
			t.Errorf("add %v: %+v", c.args, r)
		}
	}
	var jar, holding thingChanged
	if _, failed := call(t, sam, "add_asset", cash, &jar); failed || jar.After.Amount.Amount != "0.00" {
		t.Fatalf("an amount of nothing: %+v", jar)
	}
	call(t, sam, "add_asset", shares, &holding)
	for _, c := range []struct{ id, field string }{{jar.After.ID, "units"}, {holding.After.ID, "amount"}} {
		var r refusal
		if _, failed := call(t, sam, "change_asset", map[string]any{"id": c.id, c.field: "4"}, &r); !failed || r.Error.Field != c.field {
			t.Errorf("change %s: %+v", c.field, r)
		}
	}
}
