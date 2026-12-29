package main

import (
	"context"
	"math"
	"time"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
)

// Two listings of the household called swipe, whose lines have a life of their own.
var (
	worldFund = model.Listing{Symbol: "HRWE.DEX", Name: "Harbour World ETF", Exchange: "Frankfurt", Currency: "EUR"}
	bondFund  = model.Listing{Symbol: "MPBF.AMS", Name: "Maple Bond Fund", Exchange: "Amsterdam", Currency: "EUR"}
	techShare = model.Listing{Symbol: "BRCH", Name: "Birch Tech Inc", Exchange: "New York", Currency: "USD"}
)

// lively is the pretend close of a listing some days before the last one traded.
func lively(l model.Listing, age float64) float64 {
	type wave struct{ size, days, turn float64 }
	way := map[string]struct {
		end, grows float64
		waves      []wave
	}{
		worldFund.Symbol: {138.20, 0.12, []wave{{0.034, 210, 0.9}, {0.016, 83, 2.4}, {0.010, 31, 0.3}, {0.005, 12.3, 1.1}, {0.004, 5.7, 0.2}, {0.003, 3.1, 2.0}}},
		bondFund.Symbol:  {52.10, 0.004, []wave{{0.012, 290, 3.9}, {0.004, 64, 0.7}, {0.0022, 19, 1.4}, {0.0012, 6.1, 0.5}}},
		techShare.Symbol: {184.68, 0.10, []wave{{0.085, 340, 1.2}, {0.045, 117, 5.0}, {0.022, 38, 1.3}, {0.011, 13.9, 2.9}, {0.009, 4.9, 0.8}}},
	}[l.Symbol]
	sum := 0.0
	for _, w := range way.waves {
		sum += w.size * (math.Sin(age/w.days*2*math.Pi+w.turn) - math.Sin(w.turn))
	}
	return way.end * (1 + sum) / (1 + way.grows*age/365)
}

func livelyOn(l model.Listing, day, last model.Date) float64 {
	from, _ := time.Parse(time.DateOnly, string(day))
	to, _ := time.Parse(time.DateOnly, string(last))
	return lively(l, to.Sub(from).Hours()/24)
}

// swipeHome is a household with something of every kind, for the home that swipes from the budget to all they have.
func swipeHome(ctx context.Context, h *household) error {
	read := h.start.Add(-4 * time.Minute)
	h.clock.set(read)
	h.noRates.Store(true)
	example, sample := devbank.Swipe()
	h.bank.Serve(example.Without(read, read.AddDate(1, 0, 0)))
	h.bank.Serve(sample.Without(read, read.AddDate(1, 0, 0)))
	approveSample := func(ctx context.Context) error { return h.approve(ctx, devbank.SampleBank) }
	if err := inTurn(ctx, h.moveIn, h.severalRates, h.approveExample, approveSample, h.countMain, h.settle); err != nil {
		return err
	}
	admin, err := h.store.PersonByEmail(ctx, alex)
	if err != nil {
		return err
	}
	member, err := h.store.PersonByEmail(ctx, sam)
	if err != nil {
		return err
	}
	for _, id := range []string{devbank.Savings, devbank.Dollars} {
		if err := h.store.SetViewers(ctx, admin, id, []int64{member.ID}); err != nil {
			return err
		}
	}
	if err := h.swipeAssets(ctx, admin, member.ID, read); err != nil {
		return err
	}
	return h.addPlan(ctx, admin)
}

func (h *household) swipeAssets(ctx context.Context, admin model.Person, member int64, lookedUp time.Time) error {
	last := workingDayBefore(model.DateOf(lookedUp.UTC()))
	price := func(l model.Listing, day model.Date) model.Micros {
		return model.Micros(math.Round(livelyOn(l, day, last)*100)) * 10_000
	}
	shares := func(l model.Listing, counted model.Units) model.AssetInput {
		return model.AssetInput{Kind: model.AssetShares, Name: l.Name, Symbol: l.Symbol, Exchange: l.Exchange, Currency: l.Currency, Counted: counted}
	}
	move := func(kind model.MoveKind, l model.Listing, day model.Date, units float64) model.ShareMove {
		day = workingDayBefore(day.AddDays(1))
		return model.ShareMove{Kind: kind, Day: day, Units: model.Units(math.Round(units*10_000)) * 10_000, Price: price(l, day)}
	}
	own := []struct {
		in    model.AssetInput
		moves []model.ShareMove
	}{
		{in: shares(worldFund, 0), moves: []model.ShareMove{
			move(model.MoveBuy, worldFund, "2024-11-12", 12), move(model.MoveBuy, worldFund, "2025-04-08", 14.5),
			move(model.MoveBuy, worldFund, "2025-09-16", 10), move(model.MoveBuy, worldFund, "2026-02-17", 13.6073),
			move(model.MoveBuy, worldFund, "2026-05-13", 10), move(model.MoveBuy, worldFund, "2026-08-19", 12),
			move(model.MoveSell, worldFund, "2026-10-07", 8), move(model.MoveBuy, worldFund, "2026-11-10", 5),
		}},
		{in: shares(bondFund, 0), moves: []model.ShareMove{
			move(model.MoveBuy, bondFund, "2025-10-21", 20), move(model.MoveBuy, bondFund, "2026-06-09", 22),
		}},
		{in: shares(techShare, 0), moves: []model.ShareMove{
			move(model.MoveBuy, techShare, "2026-03-11", 7), move(model.MoveBuy, techShare, "2026-09-23", 5),
		}},
		{in: model.AssetInput{Kind: model.AssetShares, Name: "Samplecoin", Currency: "EUR", Counted: 8_500_000, Price: 61_200_000_000}},
		{in: model.AssetInput{Kind: model.AssetOther, Name: "Company pension", Currency: "EUR", Amount: 24_300_00}},
		{in: model.AssetInput{Kind: model.AssetOther, Name: "Car", Currency: "EUR", Amount: 9_500_00}},
		{in: model.AssetInput{Kind: model.AssetCash, Name: "Cash, US dollars", Currency: "USD", Amount: 300_00}},
	}
	h.clock.set(lookedUp.AddDate(0, 0, -26))
	ids := []string{}
	for _, one := range own {
		// The purchases that follow give the units.
		if len(one.moves) > 0 {
			one.in.Counted = unit
		}
		checked, err := h.view.CheckAsset(ctx, admin, one.in)
		if err != nil {
			return err
		}
		id, err := h.store.AddAsset(ctx, admin, checked)
		if err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := h.store.SetAssetViewers(ctx, admin, ids[5], []int64{member}); err != nil {
		return err
	}
	h.clock.set(lookedUp)
	if err := h.store.SetPriceKey(ctx, model.PriceKey{Key: priceKey, State: model.KeyWorking, LookedUp: lookedUp}); err != nil {
		return err
	}
	for _, l := range []model.Listing{worldFund, bondFund, techShare} {
		row := model.PriceRow{Listing: l, Price: price(l, last), Day: last, AskedAt: lookedUp, AnsweredAt: lookedUp}
		if err := h.store.SavePrice(ctx, row); err != nil {
			return err
		}
	}
	for i, one := range own {
		if len(one.moves) == 0 {
			continue
		}
		if _, err := h.view.AddMoves(ctx, admin, ids[i], one.moves, false, false); err != nil {
			return err
		}
		if _, err := h.view.ClearCount(ctx, admin, ids[i], false); err != nil {
			return err
		}
	}
	return h.saveHistory(ctx)
}
