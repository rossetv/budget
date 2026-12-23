package main

import (
	"context"
	"math"
	"time"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/prices"
)

const (
	unit = 100_000_000
	// How long ago the counts were typed: long enough for purchases and a sale to have come since.
	countedAgo = 60
)

// holding is a made-up holding of shares. Its moves may be dated after its count was typed.
type holding struct {
	in      model.AssetInput
	moves   []model.ShareMove
	noCount bool // the units are only those of the purchases
}

func sharesHistory(ctx context.Context, h *household) error {
	fund := h.boughtFund()
	ids, err := h.keepShares(ctx, append([]holding{fund}, h.otherShares()...))
	if err != nil {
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
	if err := h.store.SetAssetViewers(ctx, admin, ids[0], []int64{member.ID}); err != nil {
		return err
	}
	return h.saveHistory(ctx)
}

func sharesFirstTime(ctx context.Context, h *household) error {
	fund := h.boughtFund()
	fund.moves, fund.in.Counted = nil, 42*unit
	if _, err := h.keepShares(ctx, []holding{fund}); err != nil {
		return err
	}
	return h.saveHistory(ctx)
}

// sharesComing leaves the price history unfetched, and the source down so that it stays so.
func sharesComing(ctx context.Context, h *household) error {
	if _, err := h.keepShares(ctx, []holding{h.boughtFund()}); err != nil {
		return err
	}
	h.noPrices.Store(true)
	return nil
}

// daysAgo is a day counted back from the household's today.
func (h *household) daysAgo(n int) model.Date {
	return model.DateOf(h.start.In(devbank.Zone)).AddDays(-n)
}

// closeOn is the pretend source's close of a listed symbol on day, or on the working day before, in whole cents.
func (h *household) closeOn(symbol string, day model.Date) model.Micros {
	var price model.Micros
	for _, l := range listed {
		if l.Symbol != symbol {
			continue
		}
		made := madeUp(l.close, workingDayBefore(day.AddDays(1)), workingDayBefore(model.DateOf(h.start.UTC())))
		price, _ = micros(made["4. close"]) // madeUp writes a number
	}
	return (price + 5_000) / 10_000 * 10_000
}

// move is a purchase or a sale at the close of its day.
func (h *household) move(kind model.MoveKind, symbol string, ago int, units model.Units) model.ShareMove {
	day := h.daysAgo(ago)
	return model.ShareMove{Kind: kind, Day: day, Units: units, Price: h.closeOn(symbol, day)}
}

// boughtFund is a fund bought about monthly for three years, with units typed that have no date.
func (h *household) boughtFund() holding {
	const symbol = "EXWE.DEX"
	fund := holding{in: model.AssetInput{
		Kind: model.AssetShares, Name: "Example World ETF", Symbol: symbol, Exchange: "Frankfurt", Currency: "EUR", Counted: 4 * unit,
	}}
	const months, last = 35, 20
	for i := months - 1; i >= 0; i-- {
		ago := last + 30*i
		m := h.move(model.MoveBuy, symbol, ago, 0)
		// About 250 euros' worth, to four decimals of a unit.
		m.Units = model.Units(math.Round(250e10/float64(m.Price))) * (unit / 10_000)
		if i%7 == 3 {
			m.Fee = 1_00
		}
		fund.moves = append(fund.moves, m)
		if ago >= countedAgo {
			fund.in.Counted += m.Units
		}
	}
	fund.moves = append(fund.moves,
		// Before the first purchase, so what it made is not known.
		h.move(model.MoveSell, symbol, last+30*months+10, 2*unit),
		// More than the first purchases, which are then all sold.
		h.move(model.MoveSell, symbol, 35, 6*unit+unit/2),
	)
	return fund
}

// otherShares are Alex's alone: one in dollars, one priced by hand and one with no typed count.
func (h *household) otherShares() []holding {
	buy := func(symbol string, ago int, units model.Units) model.ShareMove {
		return h.move(model.MoveBuy, symbol, ago, units)
	}
	typed := func(ago int, units model.Units, price model.Micros) model.ShareMove {
		return model.ShareMove{Kind: model.MoveBuy, Day: h.daysAgo(ago), Units: units, Price: price}
	}
	shares := func(name, symbol, exchange, currency string, counted model.Units) model.AssetInput {
		return model.AssetInput{Kind: model.AssetShares, Name: name, Symbol: symbol, Exchange: exchange, Currency: currency, Counted: counted}
	}
	byHand := shares("Example Co-op Shares", "", "", "EUR", 30*unit)
	byHand.Price = 52_500_000
	return []holding{
		{in: shares("Example Bond Index Inc", "EXBI", "New York", "USD", 20*unit), moves: []model.ShareMove{
			buy("EXBI", 400, 5*unit), buy("EXBI", 210, 4*unit), buy("EXBI", 90, 3*unit),
		}},
		{in: byHand, moves: []model.ShareMove{typed(500, 10*unit, 45_000_000), typed(130, 8*unit, 50_000_000)}},
		{in: shares("Example Bond Fund", "EXBF.AMS", "Amsterdam", "EUR", unit), noCount: true, moves: []model.ShareMove{
			buy("EXBF.AMS", 300, 3*unit), buy("EXBF.AMS", 150, 2*unit+unit/4), buy("EXBF.AMS", 25, unit+unit/2),
		}},
	}
}

// keepShares connects the bank and keeps the holdings for Alex, their counts typed some time ago, with the price
// source's key and latest prices. It gives their ids.
func (h *household) keepShares(ctx context.Context, all []holding) ([]string, error) {
	if err := h.connect(ctx, h.start, devbank.First()); err != nil {
		return nil, err
	}
	admin, err := h.store.PersonByEmail(ctx, alex)
	if err != nil {
		return nil, err
	}
	if err := h.severalRates(ctx); err != nil {
		return nil, err
	}
	h.clock.set(h.start.AddDate(0, 0, -countedAgo))
	ids := []string{}
	for _, one := range all {
		checked, err := h.view.CheckAsset(ctx, admin, one.in)
		if err != nil {
			return nil, err
		}
		id, err := h.store.AddAsset(ctx, admin, checked)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}

	lookedUp := h.start.Add(-time.Minute)
	h.clock.set(lookedUp)
	if err := h.store.SetPriceKey(ctx, model.PriceKey{Key: priceKey, State: model.KeyWorking, LookedUp: lookedUp}); err != nil {
		return nil, err
	}
	for _, one := range all {
		for _, l := range listed {
			if l.Symbol != one.in.Symbol {
				continue
			}
			price, err := micros(l.close)
			if err != nil {
				return nil, err
			}
			row := model.PriceRow{Listing: l.Listing, Price: price, Day: workingDayBefore(model.DateOf(lookedUp.UTC())), AskedAt: lookedUp, AnsweredAt: lookedUp}
			if err := h.store.SavePrice(ctx, row); err != nil {
				return nil, err
			}
		}
	}

	for i, one := range all {
		if len(one.moves) == 0 {
			continue
		}
		if _, err := h.view.AddMoves(ctx, admin, ids[i], one.moves, false, false); err != nil {
			return nil, err
		}
		if one.noCount {
			if _, err := h.view.ClearCount(ctx, admin, ids[i], false); err != nil {
				return nil, err
			}
		}
	}
	return ids, nil
}

// saveHistory keeps every holding's price history, as the pretend source answers it, with no lookup spent.
func (h *household) saveHistory(ctx context.Context) error {
	now := h.clock.now()
	due, err := h.store.HistoryDue(ctx, now)
	if err != nil {
		return err
	}
	source := prices.NewSource(h.bankAddress)
	for _, look := range due {
		series := func(of func(context.Context, string, string, string, time.Time) ([]prices.Close, error)) (closes []model.Close, err error) {
			got, err := of(ctx, priceKey, look.Listing.Symbol, look.Listing.Currency, now)
			for _, c := range got {
				closes = append(closes, model.Close{Day: c.Day, Price: model.Micros(c.Price)})
			}
			return closes, err
		}
		daily, err := series(source.DailySeries)
		if err != nil {
			return err
		}
		weekly, err := series(source.Weekly)
		if err != nil {
			return err
		}
		monthly, err := series(source.Monthly)
		if err != nil {
			return err
		}
		if err := h.store.SaveDaily(ctx, look.Listing.Symbol, now, daily); err != nil {
			return err
		}
		if err := h.store.SaveWeekly(ctx, look, weekly, now); err != nil {
			return err
		}
		if err := h.store.SaveMonthly(ctx, look, monthly, now); err != nil {
			return err
		}
	}
	return nil
}
