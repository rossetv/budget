package mcp

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func buy(day, units, price string) map[string]any {
	return map[string]any{"kind": "buy", "day": day, "units": units, "price": price}
}

// fund gives Sam ten units of a fund priced by hand, and two Claudes: Sam's and the admin's.
func fund(t *testing.T) (h *home, sam, alex *sdk.ClientSession, id string) {
	t.Helper()
	h = newHome(t)
	h.priced(source{})
	sam, alex = h.claude("sam@example.com"), h.claude("alex@example.com")
	var added thingChanged
	said, failed := call(t, sam, "add_asset", map[string]any{"kind": "shares", "name": "Example World ETF", "currency": "EUR", "units": "10", "price": "12"}, &added)
	if failed {
		t.Fatalf("adding said %s", said)
	}
	return h, sam, alex, added.After.ID
}

func TestPurchasesAreAddedOnceAndAPreviewSavesNothing(t *testing.T) {
	t.Parallel()
	_, sam, _, id := fund(t)
	first := []any{buy("2027-01-05", "3", "10")}
	var tried, saved movesChanged
	call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": first, "preview": true}, &tried)
	var page sharesAnswer
	call(t, sam, "get_shares", map[string]any{"id": id}, &page)
	if !tried.Preview || len(tried.Added) != 1 || tried.Added[0].ID != "" || len(page.Moves) != 0 {
		t.Fatalf("a preview: %+v, kept %+v", tried, page.Moves)
	}
	call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": first}, &saved)
	said, _ := call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": []any{first[0], buy("2027-02-05", "2", "11")}}, &saved)
	if len(saved.AlreadyThere) != 1 || saved.AlreadyThere[0] != (knownRow{1, "buy", "2027-01-05", "3"}) || len(saved.Added) != 1 ||
		saved.Added[0].Row != 2 || saved.Added[0].ID == "" || !strings.Contains(said, "row 1") {
		t.Errorf("again with one more: %s %+v", said, saved)
	}
	var again movesChanged
	call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": first, "addEqual": true, "preview": true}, &again)
	if len(again.Added) != 1 || len(again.AlreadyThere) != 0 {
		t.Errorf("an equal one asked for: %+v", again)
	}
	// Both are before the day the ten were typed, so they are among the ten.
	if saved.UnitsBefore != "10" || saved.UnitsAfter != "10" || len(saved.CoveredByCount) != 1 || saved.Holding.UnitsWithoutDate != "5" ||
		saved.Holding.GrowthPercent != "+15.4" || saved.Holding.Paid.Amount != "52.00" {
		t.Errorf("figures: %+v %+v", saved, saved.Holding)
	}
}

func TestAMoveIsChangedAndRemovedAndTheCountSet(t *testing.T) {
	t.Parallel()
	_, sam, _, id := fund(t)
	var added movesChanged
	call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": []any{buy("2027-01-05", "3", "10")}}, &added)
	move := added.Added[0].ID
	var got movesChanged
	call(t, sam, "change_share_move", map[string]any{"id": id, "move": move, "units": "4"}, &got)
	if got.MoveBefore.Units != "3" || got.MoveAfter.Units != "4" || got.MoveAfter.Price.Amount != "10.00" || got.MoveAfter.Day != "2027-01-05" {
		t.Errorf("change: %+v %+v", got.MoveBefore, got.MoveAfter)
	}
	stored := func() sharesAnswer {
		var page sharesAnswer
		call(t, sam, "get_shares", map[string]any{"id": id}, &page)
		return page
	}
	for tool, args := range map[string]map[string]any{
		"change_share_move": {"id": id, "move": move, "units": "9", "preview": true},
		"set_share_count":   {"id": id, "units": "30", "preview": true},
	} {
		call(t, sam, tool, args, new(movesChanged))
		if page := stored(); page.Moves[0].Units != "4" || page.Own.Count.Units != "10" {
			t.Errorf("a preview of %s was saved: %+v %+v", tool, page.Moves, page.Own.Count)
		}
	}
	call(t, sam, "set_share_count", map[string]any{"id": id, "clear": true, "preview": true}, new(movesChanged))
	if count := stored().Own.Count; count == nil || count.Units != "10" {
		t.Errorf("a preview of clearing was saved: %+v", count)
	}
	got = movesChanged{}
	call(t, sam, "set_share_count", map[string]any{"id": id, "units": "20"}, &got)
	if got.CountBefore.Units != "10" || got.Holding.Count.Units != "20" || got.Holding.Count.Day != got.CountBefore.Day || got.UnitsAfter != "20" {
		t.Errorf("count: %+v %+v", got.CountBefore, got.Holding.Count)
	}
	got = movesChanged{}
	call(t, sam, "set_share_count", map[string]any{"id": id, "clear": true}, &got)
	if got.Holding.Count != nil || got.UnitsAfter != "4" {
		t.Errorf("cleared: %+v", got)
	}
	got = movesChanged{}
	call(t, sam, "remove_share_move", map[string]any{"id": id, "move": move, "preview": true}, &got)
	var page sharesAnswer
	call(t, sam, "get_shares", map[string]any{"id": id}, &page)
	if got.Removed.Units != "4" || got.UnitsAfter != "0" || len(page.Moves) != 1 {
		t.Errorf("a preview of removing: %+v, kept %+v", got, page.Moves)
	}
	call(t, sam, "remove_share_move", map[string]any{"id": id, "move": move}, &got)
	call(t, sam, "get_shares", map[string]any{"id": id}, &page)
	if len(page.Moves) != 0 {
		t.Errorf("removed, but kept %+v", page.Moves)
	}
}

func TestAChangedSaleSaysWhatItMadeBefore(t *testing.T) {
	t.Parallel()
	_, sam, _, id := fund(t)
	var added, got movesChanged
	call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": []any{buy("2027-01-05", "3", "10"),
		map[string]any{"kind": "sell", "day": "2027-02-01", "units": "1", "price": "14"}}}, &added)
	call(t, sam, "change_share_move", map[string]any{"id": id, "move": added.Added[1].ID, "price": "15"}, &got)
	was, now := got.MoveBefore, got.MoveAfter
	if was == nil || was.Made == nil || was.Made.Amount != "4.00" || was.MadeOn != "1" || now.Made.Amount != "5.00" {
		t.Errorf("before %+v, after %+v", was, now)
	}
}

func TestAViewerOfSharesIsToldNothingOfTheOwnersMoves(t *testing.T) {
	t.Parallel()
	h, sam, alex, id := fund(t)
	call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": []any{buy("2027-01-05", "3", "10")}}, new(movesChanged))
	h.must(h.store.SetAssetViewers(t.Context(), h.sam, id, []int64{h.alex.ID}))

	var owners, viewers map[string]json.RawMessage
	call(t, sam, "get_shares", map[string]any{"id": id}, &owners)
	call(t, alex, "get_shares", map[string]any{"id": id}, &viewers)
	if owners["own"] == nil || owners["moves"] == nil {
		t.Fatalf("the owner: %s", owners)
	}
	for _, key := range []string{"own", "moves"} {
		if viewers[key] != nil {
			t.Errorf("a viewer is told %s: %s", key, viewers[key])
		}
	}
	if s := string(viewers["holding"]); !strings.Contains(s, `"units":"10"`) || strings.Contains(s, "growth") {
		t.Errorf("a viewer's holding: %s", s)
	}
	var list accountsAnswer
	call(t, sam, "list_accounts", nil, &list)
	if len(list.Things) != 1 || list.Things[0].Growth != "+20.0" {
		t.Errorf("the owner's list: %+v", list.Things)
	}

	var r refusal
	for tool, args := range map[string]map[string]any{
		"add_share_moves":   {"id": id, "moves": []any{buy("2027-01-06", "1", "1")}},
		"change_share_move": {"id": id, "move": "x", "units": "1"},
		"remove_share_move": {"id": id, "move": "x"},
		"set_share_count":   {"id": id, "clear": true},
	} {
		if _, failed := call(t, alex, tool, args, &r); !failed || r.Error.Code != "forbidden" {
			t.Errorf("%s by a viewer: %+v", tool, r)
		}
	}
}

func TestOwnerAndViewerOfSharesAreToldOfAJumpInTheirPriceAndNoGrowthAcrossIt(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	sam, alex := h.claude("sam@example.com"), h.claude("alex@example.com")
	h.must(h.store.SetPriceKey(t.Context(), model.PriceKey{Key: "k", State: model.KeyWorking}))
	id, err := h.store.AddAsset(t.Context(), h.sam, model.AssetInput{Kind: model.AssetShares, Name: "Example Split ETF",
		Symbol: "EXSP.DEX", Currency: "EUR", Counted: 1e8, SetOn: "2027-04-10"})
	h.must(err)
	// The store stamps a holding by its own clock.
	later := time.Now().Add(time.Hour)
	h.must(h.store.SavePrice(t.Context(), model.PriceRow{Listing: model.Listing{Symbol: "EXSP.DEX", Currency: "EUR"},
		Price: 12_000_000, Day: "2027-03-31", AskedAt: later, AnsweredAt: later}))
	h.must(h.store.SaveDaily(t.Context(), "EXSP.DEX", later, []model.Close{{Day: "2027-01-04", Price: 100_000_000},
		{Day: "2027-03-31", Price: 12_000_000}}))
	call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": []any{buy("2027-01-05", "1", "101")}}, new(movesChanged))
	h.must(h.store.SetAssetViewers(t.Context(), h.sam, id, []int64{h.alex.ID}))

	for who, claude := range map[string]*sdk.ClientSession{"the owner": sam, "a viewer": alex} {
		var page sharesAnswer
		said, _ := call(t, claude, "get_shares", map[string]any{"id": id}, &page)
		if !slices.Equal(page.SuddenJumps, []model.Date{"2027-03-31"}) || !strings.Contains(said, "no growth") {
			t.Errorf("%s is told %q, jumps %v", who, said, page.SuddenJumps)
		}
		if page.Own != nil && (page.Own.GrowthPercent != "" || page.Own.Grown != nil) {
			t.Errorf("%s gets growth across it: %+v", who, page.Own)
		}
	}
}

func TestRenamingSharesWithPurchasesKeepsTheirCountAndUnitsCannotBeTyped(t *testing.T) {
	t.Parallel()
	_, sam, _, id := fund(t)
	// After the count, so that the units held are more than the count.
	call(t, sam, "set_share_count", map[string]any{"id": id, "day": "2027-01-01"}, new(movesChanged))
	call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": []any{buy("2027-01-05", "3", "10")}}, new(movesChanged))
	var changed thingChanged
	if said, failed := call(t, sam, "change_asset", map[string]any{"id": id, "name": "Example fund"}, &changed); failed {
		t.Fatalf("renaming: %s", said)
	}
	var page sharesAnswer
	call(t, sam, "get_shares", map[string]any{"id": id}, &page)
	if changed.After.Units != "13" || page.Own.Count.Units != "10" {
		t.Errorf("after renaming: %s held, count %+v", changed.After.Units, page.Own.Count)
	}
	for _, units := range []string{"13", "0"} {
		var r refusal
		if _, failed := call(t, sam, "change_asset", map[string]any{"id": id, "units": units}, &r); !failed || !strings.Contains(r.Error.Message, "set_share_count") {
			t.Errorf("units %s: %+v", units, r)
		}
	}
}

func TestARefusedMoveSaysWhichSaleOrRow(t *testing.T) {
	t.Parallel()
	_, sam, _, id := fund(t)
	// A sale after the day of the count has only what was held by then.
	call(t, sam, "set_share_count", map[string]any{"id": id, "day": "2027-01-01"}, new(movesChanged))
	for name, c := range map[string]struct {
		rows []any
		want []string
	}{
		"a short sale": {[]any{map[string]any{"kind": "sell", "day": "2027-05-05", "units": "25", "price": "1"}}, []string{"25 units on 2027-05-05", "10 to sell"}},
		"no price":     {[]any{buy("2027-01-05", "1", "1"), map[string]any{"kind": "buy", "day": "2027-01-05", "units": "1"}}, []string{"Row 2", "price of one is needed"}},
		"no units":     {[]any{buy("2027-01-05", "1", "1"), buy("2027-01-05", "0", "1")}, []string{"Row 2: units must be more than 0."}},
		"not a number": {[]any{buy("2027-01-05", "lots", "1")}, []string{"Row 1: units is a decimal number"}},
	} {
		var r refusal
		_, failed := call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": c.rows}, &r)
		for _, want := range c.want {
			if !failed || !strings.Contains(r.Error.Message, want) {
				t.Errorf("%s: %q lacks %q", name, r.Error.Message, want)
			}
		}
	}
}

// looked gives Sam ten units of a fund whose price is looked up: two closes around a weekend, and a later price.
func looked(t *testing.T) (sam *sdk.ClientSession, id string) {
	t.Helper()
	h := newHome(t)
	h.priced(source{})
	h.must(h.store.SetPriceKey(t.Context(), model.PriceKey{Key: "k", State: model.KeyWorking}))
	id, err := h.store.AddAsset(t.Context(), h.sam, model.AssetInput{Kind: model.AssetShares, Name: "Example World ETF",
		Symbol: "EXWE.DEX", Currency: "EUR", Counted: 10_0000_0000, SetOn: "2027-05-05"})
	h.must(err)
	// The store stamps a holding by its own clock.
	later := time.Now().Add(time.Hour)
	h.must(h.store.SavePrice(t.Context(), model.PriceRow{Listing: model.Listing{Symbol: "EXWE.DEX", Currency: "EUR"},
		Price: 14_000_000, Day: "2027-05-04", AskedAt: later, AnsweredAt: later}))
	h.must(h.store.SaveDaily(t.Context(), "EXWE.DEX", later,
		[]model.Close{{Day: "2027-01-08", Price: 11_000_000}, {Day: "2027-01-11", Price: 13_000_000}}))
	return h.claude("sam@example.com"), id
}

func unpricedBuy(day string) map[string]any {
	return map[string]any{"kind": "buy", "day": day, "units": "1"}
}

func TestAPriceLeftOutIsTheLastCloseByThatDayAndSaidToBeOne(t *testing.T) {
	t.Parallel()
	sam, id := looked(t)
	// A Saturday, the day of the latest price, and a row with its own.
	rows := []any{unpricedBuy("2027-01-09"), unpricedBuy("2027-05-04"), buy("2027-01-09", "2", "10.50")}
	var tried, saved movesChanged
	previewed, _ := call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": rows, "preview": true}, &tried)
	said, failed := call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": rows}, &saved)
	if failed || len(saved.Added) != 3 {
		t.Fatalf("adding said %s", said)
	}
	for _, c := range []movesChanged{tried, saved} {
		var got []string
		for _, a := range c.Added {
			if a.FilledPrice != nil {
				got = append(got, fmt.Sprintf("%d %s %s", a.Row, a.FilledPrice.Amount, a.FilledPriceDay))
			}
		}
		if want := []string{"1 11.00 2027-01-08", "2 14.00 2027-05-04"}; !slices.Equal(got, want) {
			t.Errorf("preview %t filled %q", c.Preview, got)
		}
	}
	for _, s := range []string{previewed, said} {
		for _, want := range []string{"not what was paid", "row 1, 11.00 EUR, the closing price of 2027-01-08", "row 2, 14.00 EUR, the closing price of 2027-05-04"} {
			if !strings.Contains(s, want) {
				t.Errorf("%q lacks %q", s, want)
			}
		}
		if strings.Contains(s, "row 3") {
			t.Errorf("a price given is called filled in: %q", s)
		}
	}
	var page sharesAnswer
	call(t, sam, "get_shares", map[string]any{"id": id}, &page)
	if i := slices.IndexFunc(page.Moves, func(m moveSeen) bool { return m.Day == "2027-01-09" && m.Units == "1" }); i < 0 || page.Moves[i].Price.Amount != "11.00" {
		t.Errorf("kept %+v", page.Moves)
	}
}

func TestAPriceLeftOutWithNoCloseByThatDayIsRefused(t *testing.T) {
	t.Parallel()
	sam, id := looked(t)
	var r refusal
	_, failed := call(t, sam, "add_share_moves", map[string]any{"id": id,
		"moves": []any{unpricedBuy("2027-01-09"), unpricedBuy("2027-01-07")}}, &r)
	if !failed || !strings.Contains(r.Error.Message, "Row 2") || !strings.Contains(r.Error.Message, "price of one is needed") {
		t.Errorf("got %+v", r)
	}
	var page sharesAnswer
	call(t, sam, "get_shares", map[string]any{"id": id}, &page)
	if len(page.Moves) != 0 {
		t.Errorf("kept %+v", page.Moves)
	}
}

func TestAPriceTypedForSharesFillsInFromItsDayAndIsNotCalledAClose(t *testing.T) {
	t.Parallel()
	_, sam, _, id := fund(t)
	said, failed := call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": []any{unpricedBuy("2027-05-05")}}, new(movesChanged))
	if failed || !strings.Contains(said, "row 1, 12.00 EUR, the price typed for the holding on 2027-05-05") || strings.Contains(said, "closing price") {
		t.Errorf("got %s", said)
	}
}

func TestSharesThatStandAtNothingAreRenamedAndPriced(t *testing.T) {
	t.Parallel()
	_, sam, _, id := fund(t)
	var added movesChanged
	call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": []any{buy("2027-01-05", "3", "10")}}, &added)
	call(t, sam, "set_share_count", map[string]any{"id": id, "clear": true}, new(movesChanged))
	call(t, sam, "remove_share_move", map[string]any{"id": id, "move": added.Added[0].ID}, new(movesChanged))
	for _, change := range []map[string]any{{"id": id, "name": "Example fund"}, {"id": id, "price": "13"}} {
		var changed thingChanged
		if said, failed := call(t, sam, "change_asset", change, &changed); failed || changed.After.Units != "0" {
			t.Errorf("%v: %s %+v", change, said, changed.After)
		}
	}
}

func TestASaleCoveredOnlyInPartSaysTheTotalMadeIsFromThePurchasesEntered(t *testing.T) {
	t.Parallel()
	_, sam, _, id := fund(t)
	var added movesChanged
	call(t, sam, "add_share_moves", map[string]any{"id": id, "moves": []any{buy("2027-01-05", "3", "10"),
		map[string]any{"kind": "sell", "day": "2027-02-01", "units": "5", "price": "14"}, buy("2027-03-01", "10", "11")}}, &added)
	var page sharesAnswer
	read, _ := call(t, sam, "get_shares", map[string]any{"id": id}, &page)
	if page.Own.UnitsWithoutDate != "0" || page.Own.Provisional {
		t.Fatalf("units without a date: %+v", page.Own)
	}
	for _, s := range []string{read, added.Holding.Why, page.Own.Why} {
		if !strings.Contains(s, "known only from those entered so far") {
			t.Errorf("no reason in %q", s)
		}
	}
}
