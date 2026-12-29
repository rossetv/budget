package main

import (
	"context"
	"math"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// The listings of swipe-charts, each with a history that is hard to draw.
var (
	splitFund  = model.Listing{Symbol: "CDSF.DEX", Name: "Cedar Split Fund", Exchange: "Frankfurt", Currency: "EUR"}
	holedIndex = model.Listing{Symbol: "JNPR.DEX", Name: "Juniper Index", Exchange: "Frankfurt", Currency: "EUR"}
	newShare   = model.Listing{Symbol: "RWNC.DEX", Name: "Rowan Newco", Exchange: "Frankfurt", Currency: "EUR"}
	lateTrust  = model.Listing{Symbol: "ALDR.DEX", Name: "Alder Trust", Exchange: "Frankfurt", Currency: "EUR"}
	typoFund   = model.Listing{Symbol: "HZLF.DEX", Name: "Hazel Fund", Exchange: "Frankfurt", Currency: "EUR"}
)

// The day Cedar's price went to a tenth, and the stretch Juniper has no closes for.
const (
	splitOn            = model.Date("2026-10-14")
	holeFrom, holeUpTo = model.Date("2026-11-16"), model.Date("2026-12-21")
)

// chartClose is the pretend close of a listing on a day: a line with ups and downs that ends at about 130.
func chartClose(l model.Listing, day, last model.Date) model.Micros {
	from, _ := time.Parse(time.DateOnly, string(day))
	to, _ := time.Parse(time.DateOnly, string(last))
	age := to.Sub(from).Hours() / 24
	v := 130 * (1 + 0.04*math.Sin(age/29) + 0.015*math.Sin(age/6.7)) / (1 + 0.1*age/365)
	if l.Symbol == splitFund.Symbol && day < splitOn {
		v *= 10
	}
	return model.Micros(math.Round(v*100)) * 10_000
}

// chartHistory is a year and more of closes by the week, and the last hundred trading days by the day, oldest
// first, as the price source gives them.
func chartHistory(l model.Listing, last model.Date) (weekly, daily []model.Close) {
	close := func(day model.Date) model.Close { return model.Close{Day: day, Price: chartClose(l, day, last)} }
	holed := func(day model.Date) bool { return l.Symbol == holedIndex.Symbol && day >= holeFrom && day <= holeUpTo }
	day := last
	for range 100 {
		if !holed(day) {
			daily = append([]model.Close{close(day)}, daily...)
		}
		day = workingDayBefore(day)
	}
	for day.Weekday() != time.Friday {
		day = workingDayBefore(day)
	}
	for range 80 {
		weekly = append([]model.Close{close(day)}, weekly...)
		day = day.AddDays(-7)
	}
	return weekly, daily
}

// swipeCharts is the household of swipe with what is hard to draw in a graph: a fund split ten for one with
// purchases on both sides, a hole of five weeks, a single close, a purchase made after the last close and one typed
// at ten times the price.
func swipeCharts(ctx context.Context, h *household) error {
	if err := swipeHome(ctx, h); err != nil {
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
	read := h.clock.now()
	last := workingDayBefore(model.DateOf(read.UTC()))
	today := model.DateOf(read.UTC())
	buy := func(l model.Listing, day model.Date, units int) model.ShareMove {
		day = workingDayBefore(day.AddDays(1))
		return model.ShareMove{Kind: model.MoveBuy, Day: day, Units: model.Units(units) * unit, Price: chartClose(l, min(day, last), last)}
	}
	typed := func(l model.Listing, day model.Date, units int) model.ShareMove {
		m := buy(l, day, units)
		m.Price *= 10
		return m
	}
	sale := buy(splitFund, "2027-01-12", 1)
	sale.Kind = model.MoveSell
	own := []struct {
		listing model.Listing
		moves   []model.ShareMove
	}{
		{splitFund, []model.ShareMove{
			buy(splitFund, "2025-09-09", 3), buy(splitFund, "2026-05-12", 2), buy(splitFund, "2026-11-10", 15), sale,
		}},
		{holedIndex, []model.ShareMove{buy(holedIndex, "2026-03-03", 10), buy(holedIndex, "2027-01-05", 6)}},
		{newShare, []model.ShareMove{buy(newShare, last, 4)}},
		{lateTrust, []model.ShareMove{buy(lateTrust, "2026-09-15", 8), buy(lateTrust, today, 5)}},
		{typoFund, []model.ShareMove{buy(typoFund, "2026-04-14", 6), typed(typoFund, "2026-08-11", 1), buy(typoFund, "2026-12-01", 6)}},
	}

	h.clock.set(read.AddDate(0, 0, -26))
	ids := []string{}
	for _, one := range own {
		l := one.listing
		checked, err := h.view.CheckAsset(ctx, admin, model.AssetInput{
			Kind: model.AssetShares, Name: l.Name, Symbol: l.Symbol, Exchange: l.Exchange, Currency: l.Currency, Counted: unit,
		})
		if err != nil {
			return err
		}
		id, err := h.store.AddAsset(ctx, admin, checked)
		if err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := h.store.SetAssetViewers(ctx, admin, ids[0], []int64{member.ID}); err != nil {
		return err
	}
	h.clock.set(read)
	for i, one := range own {
		row := model.PriceRow{Listing: one.listing, Price: chartClose(one.listing, last, last), Day: last, AskedAt: read, AnsweredAt: read}
		if err := h.store.SavePrice(ctx, row); err != nil {
			return err
		}
		if _, err := h.view.AddMoves(ctx, admin, ids[i], one.moves, false, false); err != nil {
			return err
		}
		if _, err := h.view.ClearCount(ctx, admin, ids[i], false); err != nil {
			return err
		}
	}
	due, err := h.store.HistoryDue(ctx, read)
	if err != nil {
		return err
	}
	for _, look := range due {
		weekly, daily := chartHistory(look.Listing, last)
		if look.Listing.Symbol == newShare.Symbol {
			weekly, daily = nil, daily[len(daily)-1:]
		}
		if err := h.store.SaveDaily(ctx, look.Listing.Symbol, read, daily); err != nil {
			return err
		}
		if err := h.store.SaveWeekly(ctx, look, weekly, read); err != nil {
			return err
		}
		if err := h.store.SaveMonthly(ctx, look, nil, read); err != nil {
			return err
		}
	}
	return nil
}
