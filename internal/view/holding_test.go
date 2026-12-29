package view

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/growth"
	"github.com/rossetv/budget/internal/model"
)

const unit = model.Units(1e8)

// heldFund is a household whose Alex keeps 42 units of a fund with a price history, counted on 10 April 2027.
func heldFund(t *testing.T) (*home, string) {
	t.Helper()
	h := newHome(t, "2027-04-20T12:00:00Z")
	h.must(h.store.SetPriceKey(t.Context(), model.PriceKey{Key: "k", State: model.KeyWorking}))
	id := h.addShares("EXWE.DEX", "EUR", 42*unit)
	h.price("EXWE.DEX", "EUR", model.Close{Day: "2026-03-31", Price: 8_000_000}, model.Close{Day: "2026-12-31", Price: 9_000_000},
		model.Close{Day: "2027-03-31", Price: 10_000_000})
	return h, id
}

// addShares adds a holding counted on 10 April 2027, at a typed price of 10 when it has no symbol.
func (h *home) addShares(symbol, currency string, units model.Units) string {
	h.t.Helper()
	in := model.AssetInput{Kind: model.AssetShares, Name: "Example World ETF", Symbol: symbol, Currency: currency, Counted: units, SetOn: "2027-04-10"}
	if symbol == "" {
		in.Price = 10_000_000
	}
	id, err := h.store.AddAsset(h.t.Context(), h.alex, in)
	h.must(err)
	return id
}

// price gives the symbol its price and closes as a round would, after the holdings of it were added.
func (h *home) price(symbol, listedIn string, closes ...model.Close) {
	h.t.Helper()
	// The store stamps a holding by its own clock.
	later := time.Now().Add(time.Hour)
	last := closes[len(closes)-1]
	h.must(h.store.SavePrice(h.t.Context(), model.PriceRow{
		Listing: model.Listing{Symbol: symbol, Currency: listedIn}, Price: last.Price, Day: last.Day, AskedAt: later, AnsweredAt: later,
	}))
	h.must(h.store.SaveDaily(h.t.Context(), symbol, later, closes))
}

func buy(day model.Date, units model.Units, price model.Micros) model.ShareMove {
	return model.ShareMove{Kind: model.MoveBuy, Day: day, Units: units, Price: price}
}

func sell(day model.Date, units model.Units, price model.Micros) model.ShareMove {
	return model.ShareMove{Kind: model.MoveSell, Day: day, Units: units, Price: price}
}

func (h *home) addMoves(id string, moves ...model.ShareMove) model.HoldingChange {
	h.t.Helper()
	c, err := h.AddMoves(h.t.Context(), h.alex, id, moves, false, false)
	h.must(err)
	return c
}

func (h *home) page(p model.Person, id string) model.HoldingPage {
	h.t.Helper()
	page, err := h.Holding(h.t.Context(), p, id)
	h.must(err)
	return page
}

func (h *home) json(v any) string {
	h.t.Helper()
	b, err := json.Marshal(v)
	h.must(err)
	return string(b)
}

func periodKeys(of []model.SharePeriod) (keys []string) {
	for _, p := range of {
		keys = append(keys, p.Key)
	}
	return keys
}

func TestAViewerOfAHoldingIsToldNothingOfItsPurchasesAndSales(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	h.must(h.store.SetAssetViewers(t.Context(), h.alex, id, []int64{h.sam.ID}))
	seen := func() (string, string) {
		list, err := h.Assets(t.Context(), h.sam)
		h.must(err)
		return h.json(list), h.json(h.page(h.sam, id))
	}
	list, page := seen()
	// As many units are held at the end as before.
	h.addMoves(id, buy("2026-04-01", 4*unit, 7_000_000), sell("2026-05-01", 2*unit, 9_000_000),
		buy("2027-04-12", unit, 9_000_000), sell("2027-04-13", unit, 11_000_000))
	if gotList, gotPage := seen(); gotList != list || gotPage != page {
		t.Errorf("a viewer can tell:\n%s\n%s\nwas\n%s\n%s", gotList, gotPage, list, page)
	}
	if strings.Contains(page, `"growth"`) || strings.Contains(page, `"money"`) || !strings.Contains(page, `"own":null`) ||
		!strings.Contains(page, `"history":"coming"`) || !strings.Contains(page, `["2027-03-31",10000000]`) {
		t.Errorf("a viewer gets %s", page)
	}
	owner := h.page(h.alex, id)
	if !slices.Equal(periodKeys(owner.Years), []string{"2027"}) || owner.Years[0].Money == nil || owner.Own == nil || len(owner.Own.Moves) != 4 ||
		owner.Asset.Growth == nil || *owner.Asset.Growth == nil {
		t.Errorf("the owner gets %s", h.json(owner))
	}
}

func TestAHoldingsCountIsExplainedByEarlierPurchasesAndLaterMovesChangeTheTotal(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	before := h.page(h.alex, id)
	if before.Asset.Units != 42*unit || *before.Asset.Worth != 42000 || *before.Asset.Growth != nil {
		t.Fatalf("before any move: %s", h.json(before.Asset))
	}
	check := func(c model.HoldingChange, held, dated model.Units, inCount int) {
		t.Helper()
		if c.Held != held || c.Own.Dated != dated || c.Own.Undated != held-dated || len(c.InCount) != inCount {
			t.Errorf("got %s", h.json(c))
		}
	}
	check(h.addMoves(id, buy("2026-04-01", 20*unit, 8_000_000)), 42*unit, 20*unit, 1)
	check(h.addMoves(id, buy("2027-04-12", 180_000_000, 10_000_000)), 4380_000_000, 2180_000_000, 0)
	check(h.addMoves(id, sell("2027-04-15", 5*unit, 10_000_000)), 3880_000_000, 1680_000_000, 0)
	check(h.addMoves(id, sell("2026-05-01", 5*unit, 9_000_000)), 3880_000_000, 1180_000_000, 1)
	page := h.page(h.alex, id)
	if page.Asset.Units != 3880_000_000 || *page.Asset.Worth != 38800 || page.Own.Count.Units != 42*unit ||
		page.Own.Moves[0].Day != "2027-04-15" || *page.Own.Worth != 38800 || *page.Own.UndatedWorth != 27000 {
		t.Errorf("the page shows %s", h.json(page))
	}
}

func TestADryRunOnAHoldingAnswersAsSavingDoesAndChangesNothing(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	h.addMoves(id, buy("2026-04-01", 20*unit, 8_000_000))
	stored := h.json(h.page(h.alex, id))
	answer := func(dry bool) string {
		c, err := h.AddMoves(t.Context(), h.alex, id, []model.ShareMove{sell("2027-04-15", 5*unit, 10_000_000)}, false, dry)
		h.must(err)
		return strings.ReplaceAll(h.json(c), c.Added[0], "new")
	}
	tried := answer(true)
	if got := h.json(h.page(h.alex, id)); got != stored {
		t.Errorf("a dry run changed the holding to %s", got)
	}
	if saved := answer(false); saved != tried {
		t.Errorf("saving answers\n%s\nthe dry run answered\n%s", saved, tried)
	}
}

func TestAHoldingGivenOneBadRowSavesNoneAndNamesIt(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	for field, bad := range map[string]model.ShareMove{
		"moves.1.units": buy("2027-04-01", 0, 1),
		"moves.1.day":   buy("2027-04-21", unit, 1),
	} {
		_, err := h.AddMoves(t.Context(), h.alex, id, []model.ShareMove{buy("2027-04-20", unit, 1), bad}, false, false)
		var f *model.FieldError
		if !errors.As(err, &f) || f.Field != field {
			t.Errorf("want %s refused, got %v", field, err)
		}
	}
	var f *model.FieldError
	if _, err := h.SetCount(t.Context(), h.alex, id, unit, "2027-04-21", false); !errors.As(err, &f) || f.Field != "day" {
		t.Errorf("a count of a day to come gives %v", err)
	}
	many := slices.Repeat([]model.ShareMove{buy("2027-04-01", unit, 1)}, maxMoves+1)
	if _, err := h.AddMoves(t.Context(), h.alex, id, many, false, false); !errors.As(err, &f) || f.Field != "moves" {
		t.Errorf("too many moves give %v", err)
	}
	huge := buy("2027-04-01", model.MaxFigure, 0)
	if _, err := h.AddMoves(t.Context(), h.alex, id, []model.ShareMove{huge}, false, false); !errors.Is(err, growth.ErrTooLarge) {
		t.Errorf("more units than can be counted give %v", err)
	}
	if own := h.page(h.alex, id).Own; len(own.Moves) != 0 || own.Count.Day != "2027-04-10" {
		t.Errorf("a refused request saved %s", h.json(own))
	}
}

func TestAHoldingSkipsKnownRowsOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	h.addMoves(id, buy("2026-04-01", unit, 8_000_000))
	rows := []model.ShareMove{buy("2026-05-01", unit, 8_000_000), buy("2026-05-01", unit, 8_000_000), buy("2026-04-01", unit, 7_000_000)}
	c, err := h.AddMoves(t.Context(), h.alex, id, rows, true, false)
	h.must(err)
	want := []model.KnownMove{{Row: 2, Kind: model.MoveBuy, Day: "2026-04-01", Units: unit}}
	if len(c.Added) != 2 || !slices.Equal(c.Known, want) || len(c.Own.Moves) != 3 {
		t.Errorf("got %s", h.json(c))
	}
	if c = h.addMoves(id, rows[2]); len(c.Added) != 1 || len(c.Known) != 0 {
		t.Errorf("without asking: %s", h.json(c))
	}
}

func TestARemovalFromAHoldingThatLeavesALaterSaleShortNamesThatSale(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	bought := h.addMoves(id, buy("2027-04-12", 5*unit, 10_000_000)).Added[0]
	h.addMoves(id, sell("2027-04-15", 45*unit, 10_000_000))
	_, err := h.RemoveMove(t.Context(), h.alex, id, bought, false)
	var short *growth.ShortSaleError
	if !errors.As(err, &short) || short.Sale.Day != "2027-04-15" || short.Held != 42*unit {
		t.Errorf("got %v", err)
	}
	if _, err := h.ChangeMove(t.Context(), h.alex, id, bought, buy("2027-04-16", 5*unit, 10_000_000), false); !errors.As(err, &short) {
		t.Errorf("moving the purchase past the sale gives %v", err)
	}
}

func TestAHoldingNamesTheSaleThatAChangedCountOrPurchaseAlters(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	bought := h.addMoves(id, buy("2026-04-01", 5*unit, 8_000_000)).Added[0]
	sold := h.addMoves(id, sell("2027-04-15", 5*unit, 10_000_000)).Added[0]
	c, err := h.ChangeMove(t.Context(), h.alex, id, bought, buy("2026-04-01", 5*unit, 9_000_000), true)
	h.must(err)
	if len(c.ChangedSales) != 1 || c.ChangedSales[0].ID != sold || *c.ChangedSales[0].Was != 1000 || *c.ChangedSales[0].Made != 500 {
		t.Errorf("a dearer purchase: %s", h.json(c))
	}
	// Counted on a day before the purchase, those units are sold ahead of it, so what the sale made is not known.
	c, err = h.SetCount(t.Context(), h.alex, id, 10*unit, "2026-03-01", false)
	h.must(err)
	if len(c.ChangedSales) != 1 || c.ChangedSales[0].Made != nil || *c.ChangedSales[0].Was != 1000 || c.Held != 10*unit || c.Was != 37*unit {
		t.Errorf("another count: %s", h.json(c))
	}
	var short *growth.ShortSaleError
	h.addMoves(id, sell("2027-04-16", 8*unit, 10_000_000))
	if _, err := h.ClearCount(t.Context(), h.alex, id, false); !errors.As(err, &short) || short.Sale.Day != "2027-04-16" {
		t.Errorf("clearing the count gives %v", err)
	}
}

func TestAHoldingWithNoPriceHistoryHasNoChartButKeepsItsPurchases(t *testing.T) {
	t.Parallel()
	for name, setUp := range map[string]func(h *home) string{
		"a typed price": func(h *home) string { return h.addShares("", "EUR", 42*unit) },
		"prices in another currency": func(h *home) string {
			id := h.addShares("EXUS.DEX", "EUR", 42*unit)
			h.price("EXUS.DEX", "USD", model.Close{Day: "2027-03-31", Price: 10_000_000})
			return id
		},
		"no price key": func(h *home) string {
			id := h.addShares("EXNK.DEX", "EUR", 42*unit)
			h.price("EXNK.DEX", "EUR", model.Close{Day: "2027-03-31", Price: 10_000_000})
			h.must(h.store.RemovePriceKey(h.t.Context()))
			return id
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, _ := heldFund(t)
			id := setUp(h)
			h.addMoves(id, buy("2026-04-01", 4*unit, 8_000_000))
			page := h.page(h.alex, id)
			if page.History != model.HistoryNone || len(page.Closes)+len(page.Years)+len(page.Months)+len(page.Own.Line)+len(page.Own.Steps)+len(page.Jumps) != 0 ||
				len(page.Own.Moves) != 1 {
				t.Errorf("got %s", h.json(page))
			}
			if name == "a typed price" && (*page.Own.Moves[0].Grown != 800 || *page.Asset.Price != 10_000_000) {
				t.Errorf("at the typed price: %s", h.json(page))
			}
		})
	}
}

func TestAPartChangeOfAMoveOrCountIsMadeToWhatIsStored(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	ctx := t.Context()
	bought := h.addMoves(id, buy("2026-04-01", unit, 8_000_000)).Added[0]
	// Changed by somebody else since the caller read it.
	_, err := h.ChangeMove(ctx, h.alex, id, bought, buy("2026-04-01", unit, 9_000_000), false)
	h.must(err)
	_, err = h.SetCount(ctx, h.alex, id, 50*unit, "2027-04-01", false)
	h.must(err)

	var move model.ShareMove
	_, err = h.PatchMove(ctx, h.alex, id, bought, func(m *model.ShareMove) error {
		move = *m
		m.Units = 2 * unit
		return nil
	}, false)
	h.must(err)
	var count model.TypedCount
	_, err = h.PatchCount(ctx, h.alex, id, func(c *model.TypedCount) error {
		count = *c
		c.Units = 60 * unit
		return nil
	}, false)
	h.must(err)
	if move.Price != 9_000_000 || count != (model.TypedCount{Units: 50 * unit, Day: "2027-04-01"}) {
		t.Errorf("the changes were given %+v and %+v", move, count)
	}
	own := h.page(h.alex, id).Own
	if own.Moves[0].Price != 9_000_000 || own.Moves[0].Units != 2*unit || *own.Count != (model.TypedCount{Units: 60 * unit, Day: "2027-04-01"}) {
		t.Errorf("stored %s", h.json(own))
	}
}

func TestNobodyButTheOwnerChangesAHoldingOrLearnsOfItsMoves(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	ctx := t.Context()
	move := h.addMoves(id, buy("2026-04-01", unit, 1)).Added[0]
	if _, err := h.Holding(ctx, h.sam, id); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a holding not shared: %v", err)
	}
	h.must(h.store.SetAssetViewers(ctx, h.alex, id, []int64{h.sam.ID}))
	in := model.AssetInput{Kind: model.AssetShares, Name: "Mine", Currency: "EUR", Symbol: "EXWE.DEX", Counted: unit}
	_, add := h.AddMoves(ctx, h.sam, id, []model.ShareMove{buy("2027-04-01", 0, 1)}, true, true)
	_, change := h.ChangeMove(ctx, h.sam, id, move, buy("2027-04-01", unit, 1), true)
	_, remove := h.RemoveMove(ctx, h.sam, id, "no such move", true)
	_, count := h.SetCount(ctx, h.sam, id, unit, "2027-04-01", true)
	_, clearing := h.ClearCount(ctx, h.sam, id, true)
	_, check := h.CheckChange(ctx, h.sam, id, in)
	for i, err := range []error{add, change, remove, count, clearing, check} {
		if !errors.Is(err, model.ErrNotFound) {
			t.Errorf("change %d by a viewer gives %v", i, err)
		}
	}
	cash, err := h.store.AddAsset(ctx, h.alex, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "EUR", SetOn: "2027-04-20"})
	h.must(err)
	if _, err := h.Holding(ctx, h.alex, cash); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a page for cash: %v", err)
	}
}

func TestAHoldingWithMovesKeepsItsCountWhenItIsChanged(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	h.with(dayRates{day: "2027-04-20"})
	in := model.AssetInput{Kind: model.AssetShares, Name: "Renamed", Currency: "EUR", Symbol: "EXWE.DEX"}
	var f *model.FieldError
	if _, err := h.CheckChange(t.Context(), h.alex, id, in); !errors.As(err, &f) || f.Field != "units" {
		t.Errorf("no units and no moves: %v", err)
	}
	h.addMoves(id, buy("2027-04-12", unit, 1))
	got, err := h.CheckChange(t.Context(), h.alex, id, in)
	h.must(err)
	if got.Counted != 42*unit {
		t.Errorf("the count becomes %d", got.Counted)
	}
	h.must(h.store.ChangeAsset(t.Context(), h.alex, id, got))
	in.Counted = 43 * unit
	if _, err := h.CheckChange(t.Context(), h.alex, id, in); !errors.Is(err, model.ErrUnitsFixed) {
		t.Errorf("typed units: %v", err)
	}
}

func TestAHoldingWithNoMovesKeepsACountAboveZero(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	for _, dry := range []bool{true, false} {
		_, zero := h.SetCount(t.Context(), h.alex, id, 0, "2027-04-20", dry)
		_, clearing := h.ClearCount(t.Context(), h.alex, id, dry)
		for _, err := range []error{zero, clearing} {
			var f *model.FieldError
			if !errors.As(err, &f) || f.Field != "units" {
				t.Errorf("dry %t: got %v", dry, err)
			}
		}
	}
	if got := h.page(h.alex, id); got.Asset.Units != 42*unit {
		t.Errorf("got %s", h.json(got))
	}
}

func TestTheLastPurchaseOfAHoldingWithNoCountCanBeRemoved(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	bought := h.addMoves(id, buy("2027-04-12", unit, 1)).Added[0]
	_, err := h.ClearCount(t.Context(), h.alex, id, false)
	h.must(err)
	c, err := h.RemoveMove(t.Context(), h.alex, id, bought, false)
	h.must(err)
	if c.Held != 0 {
		t.Errorf("got %s", h.json(c))
	}
}

func TestAHoldingThatStandsAtNothingCanStillBeChangedAndCounted(t *testing.T) {
	t.Parallel()
	h, _ := heldFund(t)
	h.with(dayRates{day: "2027-04-20"})
	id := h.addShares("", "EUR", unit)
	bought := h.addMoves(id, buy("2027-04-12", unit, 1)).Added[0]
	_, err := h.ClearCount(t.Context(), h.alex, id, false)
	h.must(err)
	_, err = h.RemoveMove(t.Context(), h.alex, id, bought, false)
	h.must(err)
	in := model.AssetInput{Kind: model.AssetShares, Name: "Renamed", Currency: "EUR", Price: 11_000_000}
	in, err = h.CheckChange(t.Context(), h.alex, id, in)
	h.must(err)
	h.must(h.store.ChangeAsset(t.Context(), h.alex, id, in))
	if got := h.page(h.alex, id).Asset; got.Name != "Renamed" || *got.Price != 11_000_000 || got.Units != 0 {
		t.Errorf("got %s", h.json(got))
	}
	c, err := h.SetCount(t.Context(), h.alex, id, 3*unit, "2027-04-20", false)
	h.must(err)
	if c.Held != 3*unit {
		t.Errorf("got %s", h.json(c))
	}
}

func TestOnlySharesAtNothingAlreadyMayBeKeptAtNothing(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	cash, err := h.store.AddAsset(t.Context(), h.alex, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "EUR", SetOn: "2027-04-10"})
	h.must(err)
	for _, of := range []string{id, cash} {
		_, err := h.CheckChange(t.Context(), h.alex, of, model.AssetInput{Kind: model.AssetShares, Name: "x", Currency: "EUR", Price: 1})
		var f *model.FieldError
		if !errors.As(err, &f) || f.Field != "units" {
			t.Errorf("%s: got %v", of, err)
		}
	}
}

func TestAHoldingTooLargeToSumStillOpensAndCanBeRepaired(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T12:00:00Z")
	id, err := h.store.AddAsset(t.Context(), h.alex, model.AssetInput{Kind: model.AssetShares, Name: "Huge", Currency: "EUR",
		Counted: model.MaxFigure, Price: model.MaxFigure, SetOn: "2027-04-10"})
	h.must(err)
	page := h.page(h.alex, id)
	if page.Own.Paid != nil || page.Own.Worth != nil || page.Own.Undated != model.MaxFigure || *page.Asset.Why != model.WhyTooLarge {
		t.Errorf("before: %s", h.json(page))
	}
	c, err := h.SetCount(t.Context(), h.alex, id, unit, "2027-04-20", false)
	h.must(err)
	if c.Was != model.MaxFigure || c.Held != unit || c.Own.Worth == nil {
		t.Errorf("the repair answers %s", h.json(c))
	}
	if page = h.page(h.alex, id); page.Own.Worth == nil || page.Asset.Worth == nil {
		t.Errorf("after: %s", h.json(page))
	}
	repaired := h.json(page)
	for _, dry := range []bool{true, false} {
		if _, err := h.SetCount(t.Context(), h.alex, id, model.MaxFigure, "2027-04-20", dry); !errors.Is(err, growth.ErrTooLarge) {
			t.Errorf("back to too large, dry %t: %v", dry, err)
		}
		if got := h.json(h.page(h.alex, id)); got != repaired {
			t.Errorf("a refused count, dry %t, left %s", dry, got)
		}
	}
}

func TestAMoveThatMakesAHoldingTooLargeToSumCanBeRemovedOrChanged(t *testing.T) {
	t.Parallel()
	for name, repair := range map[string]func(h *home, id, move string) (model.HoldingChange, error){
		"removed": func(h *home, id, move string) (model.HoldingChange, error) {
			return h.RemoveMove(h.t.Context(), h.alex, id, move, false)
		},
		"changed": func(h *home, id, move string) (model.HoldingChange, error) {
			return h.ChangeMove(h.t.Context(), h.alex, id, move, buy("2027-04-12", unit, 10_000_000), false)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, _ := heldFund(t)
			id := h.addShares("", "EUR", 42*unit)
			large := buy("2027-04-12", 2e15, 10_000_000)
			large.Fee = 150
			large.ID = h.addMoves(id, large).Added[0]
			h.must(h.store.ChangeAsset(t.Context(), h.alex, id, model.AssetInput{Kind: model.AssetShares, Name: "Example World ETF",
				Currency: "EUR", Counted: 42 * unit, Price: model.MaxFigure, SetOn: "2027-04-10", HasMoves: true}))
			if own := h.page(h.alex, id).Own; own.Worth != nil {
				t.Fatalf("not too large to sum: %s", h.json(own))
			}

			c, err := repair(h, id, large.ID)
			h.must(err)
			if b := c.Before; b == nil || b.ShareMove != large || b.Paid != nil || b.Worth != nil || b.Grown != nil || b.Made != nil {
				t.Errorf("before the repair: %s", h.json(c.Before))
			}
			own := h.page(h.alex, id).Own
			if own.Worth == nil || h.json(own) != h.json(c.Own) {
				t.Errorf("stored %s, answered %s", h.json(own), h.json(c.Own))
			}
		})
	}
}

func TestAHoldingTooLargeToSumStillSaysWhichUnitsEachSaleTook(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T12:00:00Z")
	in := model.AssetInput{Kind: model.AssetShares, Name: "Huge", Currency: "EUR", Counted: 45e14, Price: 10_000_000, SetOn: "2027-04-10"}
	id, err := h.store.AddAsset(t.Context(), h.alex, in)
	h.must(err)
	const lot = model.Units(1e14)
	moves := []model.ShareMove{
		buy("2027-03-01", 5*lot, 5_000_000), sell("2027-03-02", 4*lot, 30_000_000), sell("2027-03-02", 4*lot, 25_000_000),
		buy("2027-04-01", 10*lot, 20_000_000), buy("2027-04-01", 20*lot, 10_000_000), sell("2027-04-02", 10*lot, 15_000_000),
	}
	for i := range moves {
		moves[i].Fee = model.Cents(i + 1)
	}
	h.addMoves(id, moves...)
	in.Price, in.HasMoves = model.MaxFigure, true
	h.must(h.store.ChangeAsset(t.Context(), h.alex, id, in))

	own := h.page(h.alex, id).Own
	if own.Paid != nil || own.Made != nil {
		t.Fatalf("not too large to sum: %s", h.json(own))
	}
	// Newest first; of one day the cheaper is taken first.
	want := []struct {
		move         int
		left, madeOn model.Units
	}{{5, 0, 10 * lot}, {3, 10 * lot, 0}, {4, 10 * lot, 0}, {1, 0, lot}, {2, 0, 4 * lot}, {0, 0, 0}}
	for i, w := range want {
		got, sent := own.Moves[i], moves[w.move]
		sent.ID = got.ID
		if got.ShareMove != sent || got.Left != w.left || got.MadeOn != w.madeOn || got.Paid != nil || got.Made != nil {
			t.Errorf("move %d is %s", i, h.json(got))
		}
	}

	// Of purchases alike but for their fees, the cheaper fee is taken first, whatever ids they were given.
	in.Price, in.HasMoves = 10_000_000, false
	id, err = h.store.AddAsset(t.Context(), h.alex, in)
	h.must(err)
	alike := []model.ShareMove{sell("2027-04-02", 5*lot/2, 10_000_000)}
	for fee := model.Cents(6); fee > 0; fee-- {
		m := buy("2027-04-01", lot, 10_000_000)
		m.Fee = fee
		alike = append(alike, m)
	}
	h.addMoves(id, alike...)
	in.Price, in.HasMoves = model.MaxFigure, true
	h.must(h.store.ChangeAsset(t.Context(), h.alex, id, in))
	own = h.page(h.alex, id).Own
	if own.Paid != nil {
		t.Fatalf("not too large to sum: %s", h.json(own))
	}
	left := map[model.Cents]model.Units{}
	for _, m := range own.Moves {
		if m.Kind == model.MoveBuy {
			left[m.Fee] = m.Left
		}
	}
	if want := (map[model.Cents]model.Units{1: 0, 2: 0, 3: lot / 2, 4: lot, 5: lot, 6: lot}); !maps.Equal(left, want) {
		t.Errorf("left by fee %v, want %v", left, want)
	}
}

func TestTheMovesOfAHoldingTooLargeToSumAreGivenWhateverTheFeesComeTo(t *testing.T) {
	t.Parallel()
	var l model.ShareLedger
	for i := range 1100 {
		l.Moves = append(l.Moves, model.ShareMove{ID: strconv.Itoa(i), Kind: model.MoveBuy, Day: "2027-04-01", Units: 1, Fee: model.MaxFigure})
	}
	own, err := holdingSight{figured: growth.Input{Today: "2027-04-20"}}.unsummed(l, nil)
	if err != nil || len(own.Moves) != 1100 || own.Moves[0].Fee != model.MaxFigure {
		t.Errorf("%d moves, %v", len(own.Moves), err)
	}
}

func TestAHoldingTooLargeToSumHasNoStepsOnItsLine(t *testing.T) {
	t.Parallel()
	l := model.ShareLedger{Moves: []model.ShareMove{{ID: "a", Kind: model.MoveBuy, Day: "2027-04-01", Units: 1, Fee: 5}}}
	h := holdingSight{history: model.HistoryReady, figured: growth.Input{Today: "2027-04-20"}}
	own, err := h.unsummed(l, nil)
	if err != nil || len(own.Steps) != 0 {
		t.Errorf("steps %v, %v", own.Steps, err)
	}
}

// splitFund is a fund split 10 for 1 on 31 January 2027, which Alex shares with Sam.
func splitFund(t *testing.T) (*home, string) {
	t.Helper()
	h := newHome(t, "2027-04-20T12:00:00Z")
	h.must(h.store.SetPriceKey(t.Context(), model.PriceKey{Key: "k", State: model.KeyWorking}))
	id := h.addShares("EXSP.DEX", "EUR", 2*unit)
	h.price("EXSP.DEX", "EUR", model.Close{Day: "2026-03-31", Price: 100_000_000}, model.Close{Day: "2026-12-31", Price: 120_000_000},
		model.Close{Day: "2027-01-31", Price: 12_000_000}, model.Close{Day: "2027-03-31", Price: 13_000_000})
	h.must(h.store.SetAssetViewers(t.Context(), h.alex, id, []int64{h.sam.ID}))
	return h, id
}

func TestAViewerOfASplitHoldingGetsItsJumpsAndNothingOfTheOwners(t *testing.T) {
	t.Parallel()
	h, id := splitFund(t)
	before := h.json(h.page(h.sam, id))
	h.addMoves(id, buy("2026-04-01", unit, 105_000_000), buy("2027-02-01", unit, 12_500_000))
	after := h.json(h.page(h.sam, id))
	if after != before || !strings.Contains(after, `"jumps":["2027-01-31"]`) || !strings.Contains(after, `"own":null`) ||
		strings.Contains(after, `"steps"`) {
		t.Errorf("a viewer gets %s, was %s", after, before)
	}
}

func TestASplitTakesTheGrowthOfAHoldingFromThePageAndTheList(t *testing.T) {
	t.Parallel()
	h, id := splitFund(t)
	h.addMoves(id, buy("2026-04-01", unit, 105_000_000), buy("2027-02-01", unit, 12_500_000))
	listed := func() *int64 {
		list, err := h.Assets(t.Context(), h.alex)
		h.must(err)
		return *list.Assets[0].Growth
	}
	page := h.page(h.alex, id)
	if page.Own.Growth != nil || page.Own.Grown != nil || *page.Asset.Growth != nil || listed() != nil {
		t.Errorf("across the split: %s, listed %v", h.json(page), listed())
	}
	if got := h.json(page.Own); !strings.Contains(got, `"steps":[["2026-04-01",10500],["2027-02-01",11750]]`) ||
		strings.Contains(got, `"jumps"`) {
		t.Errorf("the owner gets %s", got)
	}
	// The oldest units go first, so that none from before the split are left.
	h.addMoves(id, sell("2027-02-02", unit, 12_500_000))
	page = h.page(h.alex, id)
	if got := listed(); got == nil || page.Own.Growth == nil || *got != *page.Own.Growth || **page.Asset.Growth != *got || *got != 400 {
		t.Errorf("after the split: %s, listed %v", h.json(page), got)
	}
}

func TestASaleAcrossASplitIsGivenNoMadeRatherThanALoss(t *testing.T) {
	t.Parallel()
	h, id := splitFund(t)
	change := h.addMoves(id, buy("2026-04-01", unit, 105_000_000), sell("2027-02-01", unit, 12_500_000))
	for _, own := range []*model.OwnShares{&change.Own, h.page(h.alex, id).Own} {
		if own.Made != nil || own.Moves[0].Made != nil || !strings.Contains(h.json(own), `"made":null`) {
			t.Errorf("got %s", h.json(own))
		}
	}
}

func TestAHoldingWhoseLineIsTooLargeToSumDoesNotFailTheList(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T12:00:00Z")
	h.must(h.store.SetPriceKey(t.Context(), model.PriceKey{Key: "k", State: model.KeyWorking}))
	id := h.addShares("EXBG.DEX", "EUR", 40_000_000*unit)
	h.price("EXBG.DEX", "EUR", model.Close{Day: "2027-03-31", Price: 1_000_000})
	h.addMoves(id, buy("2027-01-05", 40_000_000*unit, 1_000_000))
	// Today's worth fits, that at an earlier close does not.
	h.price("EXBG.DEX", "EUR", model.Close{Day: "2027-01-31", Price: model.MaxFigure}, model.Close{Day: "2027-03-31", Price: 1_000_000})
	list, err := h.Assets(t.Context(), h.alex)
	h.must(err)
	if got := list.Assets[0]; got.Growth == nil || *got.Growth != nil {
		t.Errorf("listed %s", h.json(got))
	}
	h.page(h.alex, id)
}

func TestASplitHoldingInAnotherCurrencyHasNoGainAndKeepsItsSteps(t *testing.T) {
	t.Parallel()
	h, id := splitFund(t)
	h.with(dayRates{day: "2027-04-10"})
	currency := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Currency: &currency}))
	h.addMoves(id, buy("2026-04-01", unit, 105_000_000))
	own := h.page(h.alex, id).Theirs.Own
	if own.Grown != nil || own.Growth != nil || !slices.Equal(own.Steps, []model.PaidPoint{{Day: "2026-04-01", Paid: 52_500}}) {
		t.Errorf("theirs is %s", h.json(own))
	}
	// One bought before the split and one after: what both cost and are worth is known, what both grew is not.
	got, err := h.AddMoves(t.Context(), h.alex, id, []model.ShareMove{buy("2026-05-01", unit, 105_000_000),
		buy("2027-04-12", unit, 12_500_000)}, false, true)
	h.must(err)
	if added := got.Theirs.Added; added.Grown != nil || added.Paid == nil || added.Worth == nil {
		t.Errorf("added %s", h.json(added))
	}
}

func TestAHoldingsKeptHistoryShowsWithARefusedPriceKey(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	h.must(h.store.SetPriceKey(t.Context(), model.PriceKey{Key: "k", State: model.KeyRefused}))
	if page := h.page(h.alex, id); page.History != model.HistoryComing || len(page.Closes) != 3 {
		t.Errorf("got %s", h.json(page))
	}
}

func TestAHoldingsUnitsTakeInAMoveOfADayNotYetReachedByTheReader(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	h.must(h.store.SetAssetViewers(t.Context(), h.alex, id, []int64{h.sam.ID}))
	h.addMoves(id, buy("2027-04-20", unit, 10_000_000))
	h.now = moment(t, "2027-04-19T12:00:00Z")
	if got := h.page(h.sam, id).Asset.Units; got != 43*unit {
		t.Errorf("a viewer holds %d", got)
	}
}

func TestAHoldingShowsNoCloseLaterThanItsPrice(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	h.must(h.store.SaveDaily(t.Context(), "EXWE.DEX", time.Now().Add(time.Hour), []model.Close{{Day: "2027-04-02", Price: 12_000_000}}))
	page := h.page(h.alex, id)
	if last := page.Closes[len(page.Closes)-1]; last.Day != "2027-03-31" || *page.Own.Worth != *page.Asset.Worth {
		t.Errorf("got %s", h.json(page))
	}
}

func TestAHoldingsChangedPurchaseSaysItIsInTheCount(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	bought := h.addMoves(id, buy("2026-04-01", unit, 8_000_000)).Added[0]
	c, err := h.ChangeMove(t.Context(), h.alex, id, bought, buy("2026-05-01", unit, 8_000_000), true)
	h.must(err)
	if !slices.Equal(c.InCount, []string{bought}) {
		t.Errorf("got %s", h.json(c))
	}
}

func TestAHoldingSaysWhetherItsPurchasesCoverTheCount(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	for _, c := range []struct {
		bought model.Units
		want   string
	}{{20 * unit, `"count":{"units":4200000000,"day":"2027-04-10","covered":false}`},
		{22 * unit, `"count":{"units":4200000000,"day":"2027-04-10","covered":true}`}} {
		h.addMoves(id, buy("2026-04-01", c.bought, 7_000_000))
		if got := h.json(h.page(h.alex, id)); !strings.Contains(got, c.want) {
			t.Errorf("page = %s, want %s", got, c.want)
		}
	}
}

// tradedFund is heldFund with a purchase part sold since, seen by Alex in the currency given, at a rate ten days old:
// a euro is 500 tenge, or 10/9 dollars.
func tradedFund(t *testing.T, currency string) (*home, string) {
	t.Helper()
	h, id := heldFund(t)
	h.with(dayRates{day: "2027-04-10"})
	first := buy("2026-04-01", 10*unit, 8_000_000)
	first.Fee = 30
	h.addMoves(id, first, sell("2027-01-05", 4*unit, 9_000_000))
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Currency: &currency}))
	return h, id
}

func TestAHoldingsMoneyIsAlsoGivenInThePersonsCurrency(t *testing.T) {
	t.Parallel()
	h, id := tradedFund(t, "KZT")
	got := h.page(h.alex, id)
	if got.Theirs == nil || got.Theirs.Currency != model.Shown("KZT") {
		t.Fatalf("theirs is %+v", got.Theirs)
	}
	own := got.Theirs.Own
	figures := []model.Cents{*own.Paid, *own.Grown, *own.UndatedWorth, *own.Worth, *own.Made}
	if want := []model.Cents{24090, 5910, 180000, 210000, 1940}; !slices.Equal(figures, want) {
		t.Errorf("paid, grown, undated, worth and made are %v, want %v", figures, want)
	}
	sold, bought := own.Moves[0], own.Moves[1]
	if *sold.InAll != 18000 || *sold.Made != 1940 || *bought.InAll != 40150 || *bought.Paid != 24090 || *bought.Worth != 30000 {
		t.Errorf("the moves are %+v and %+v", sold, bought)
	}
	// What was typed stays as it was, as does the answer in the holding's currency.
	if bought.Price != 8_000_000 || bought.Fee != 30 || *got.Own.Paid != 4818 || got.Own.Moves[1].InAll != nil {
		t.Errorf("the holding's own are %+v", got.Own)
	}
	if got.Theirs.Bought["2026"] != 40150 {
		t.Errorf("the purchases of 2026 come to %v", got.Theirs.Bought)
	}
	for i, p := range got.Own.Line {
		if of := own.Line[i]; of.Worth != 5*p.Worth || of.Paid != 5*p.Paid {
			t.Errorf("the line has %+v for %+v", of, p)
		}
	}
	money := 0
	for i, p := range got.Years {
		if p.Money != nil {
			money++
			if of := got.Theirs.Years[i].Money; *of != 5**p.Money {
				t.Errorf("%s did %d, shown as %d", p.Key, *p.Money, *of)
			}
		}
	}
	if money == 0 || len(got.Theirs.Months) != len(got.Months) {
		t.Errorf("the periods are %+v", got.Theirs)
	}
}

func TestAHoldingsShownGainIsTheShownWorthLessTheShownPaid(t *testing.T) {
	t.Parallel()
	h, id := tradedFund(t, "USD")
	own := h.page(h.alex, id).Theirs.Own
	// 48.18 paid and 60.00 worth are 53.53 and 66.67 dollars, while the gain of 11.82 would be 13.13 on its own.
	bought := own.Moves[1]
	if *own.Paid != 5353 || *own.Grown != 1314 || *bought.Worth != 6667 || *bought.Grown != 1314 {
		t.Errorf("paid %d and grown %d, a purchase worth %d grown %d", *own.Paid, *own.Grown, *bought.Worth, *bought.Grown)
	}
}

func TestAHoldingsTriedChangeIsGivenInThePersonsCurrencyToo(t *testing.T) {
	t.Parallel()
	h, id := tradedFund(t, "KZT")
	later := buy("2027-04-15", unit, 9_000_000)
	later.Fee = 10
	got, err := h.AddMoves(t.Context(), h.alex, id, []model.ShareMove{later}, false, true)
	h.must(err)
	added := got.Theirs.Added
	if added.InAll != 4550 || *added.Paid != 4550 || *added.Worth != 5000 || *added.Grown != 450 {
		t.Errorf("the purchase adds %d, %d, %d, %d", added.InAll, *added.Paid, *added.Worth, *added.Grown)
	}
	got, err = h.AddMoves(t.Context(), h.alex, id, []model.ShareMove{buy("2026-03-01", 2*unit, 5_000_000)}, false, true)
	h.must(err)
	if sales := got.Theirs.ChangedSales; len(sales) != 1 || *sales[0].Was != 1940 || *sales[0].Made != 4970 {
		t.Errorf("the sales changed are %+v", sales)
	}
}

func TestAHoldingIsOnlyInItsOwnCurrencyWhereThereIsNothingToTranslate(t *testing.T) {
	t.Parallel()
	for name, currency := range map[string]string{"the holding's own currency": "EUR", "no rate": "CHF"} {
		h, id := tradedFund(t, currency)
		tried, err := h.AddMoves(t.Context(), h.alex, id, []model.ShareMove{buy("2027-04-15", unit, 9_000_000)}, false, true)
		h.must(err)
		if said := h.json(h.page(h.alex, id)) + h.json(tried); strings.Contains(said, "theirs") || strings.Contains(said, "in_all\":0") {
			t.Errorf("with %s the answers are %s", name, said)
		}
	}
	h, id := tradedFund(t, "KZT")
	currency := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Currency: &currency}))
	h.must(h.store.SetAssetViewers(t.Context(), h.alex, id, []int64{h.sam.ID}))
	if said := h.json(h.page(h.sam, id)); strings.Contains(said, "theirs") {
		t.Errorf("a viewer is told %s", said)
	}
}

func TestAHoldingsShownPartsAddUpToItsShownWorthAtAnyRate(t *testing.T) {
	t.Parallel()
	h, id := tradedFund(t, "USD")
	for _, rate := range []oneRate{1.0001, 1.0002, 1.11, 1.2345, 540.37} {
		h.with(rate)
		page := h.page(h.alex, id)
		own := page.Theirs.Own
		if parts := *own.Paid + *own.Grown + *own.UndatedWorth; parts != *page.Asset.Worth || *own.Worth != *page.Asset.Worth {
			t.Errorf("at %v the parts %d, %d and %d come to %d, and the worth is %d", rate, *own.Paid, *own.Grown, *own.UndatedWorth, parts, *page.Asset.Worth)
		}
	}
}

func TestAHoldingsShownRunningPeriodGrewWhatItsShownFiguresSay(t *testing.T) {
	t.Parallel()
	h, id := heldFund(t)
	h.with(dayRates{day: "2027-04-10"})
	bought := buy("2027-01-05", 10*unit, 8_000_000)
	// Paid and grown each end on a fraction of a cent in dollars.
	bought.Fee = 33
	h.addMoves(id, bought)
	dollars := "USD"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Currency: &dollars}))
	got := h.page(h.alex, id)
	// All that is held was bought this year, so what the year did is what has grown, in the dollars too.
	this := got.Theirs.Years[0]
	if this.Key != "2027" || this.Money == nil || *this.Money != *got.Theirs.Own.Grown {
		t.Errorf("%s did %v, and the holding has grown %d", this.Key, *this.Money, *got.Theirs.Own.Grown)
	}
}
