package main

import (
	"context"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
)

// The households of the piggy's scenes. Each is so much a week, on a day that follows the day it is, so
// that the days left are the same whenever it is opened.

// The merchant category codes their shops give.
const (
	grocer      = "5411"
	cafe        = "5812"
	coffeeShop  = "5814"
	bookshop    = "5942"
	pharmacy    = "5912"
	cinema      = "7832"
	broadbandCo = "4814"
)

type piggyHome struct {
	week   devbank.Week
	limits []model.CategoryLimit
}

func bought(back int, shop, code string, amount model.Cents) devbank.Spend {
	return devbank.Spend{Back: back, Shop: shop, Code: code, Amount: amount}
}

// spentWeeks are the twelve weeks before this one, each spending the whole budget, so that none leaves
// a trophy. own replaces the groceries of a week, counted back from 1, and they make up what it leaves of
// the budget.
func spentWeeks(day int, budget model.Cents, own map[int][]devbank.Spend) []devbank.Spend {
	var out []devbank.Spend
	shops := []string{"Orchard Stores", "Meadow Market", "Hillside Foods"}
	for k := 1; k <= 12; k++ {
		// The days of week k back, by their place in it from 0 to 6.
		back := func(place int) int { return day + 7*k - 1 - place }
		rest := budget
		for _, s := range own[k] {
			rest -= s.Amount
			out = append(out, s)
		}
		if rest <= 0 {
			continue
		}
		first := rest/2 - model.Cents(k*137%1100)
		out = append(out,
			bought(back(k*3%7), shops[k%3], grocer, first),
			bought(back((k*3+3)%7), shops[(k+1)%3], grocer, rest-first))
	}
	return out
}

// theLastDay is the week of 140 that ends today with all of it spent, its last 12 today.
var theLastDay = []devbank.Spend{
	bought(5, "Orchard Stores", grocer, 54_00),
	bought(3, "Meadow Market", grocer, 48_50),
	bought(1, "Hillside Foods", grocer, 25_50),
	bought(0, "Corner Bistro", cafe, 12_00),
}

// after is theLastDay as seen so many days later.
func after(days int) []devbank.Spend {
	out := slices.Clone(theLastDay)
	for i := range out {
		out[i].Back += days
	}
	return out
}

// home is a household of so much a week on the day-th day of the week, with this week's spends and then
// those of the weeks before.
func home(budget model.Cents, day int, balance model.Cents, own map[int][]devbank.Spend, this ...devbank.Spend) piggyHome {
	return piggyHome{week: devbank.Week{
		Budget: budget, Day: day, Balance: balance, Spends: append(this, spentWeeks(day, budget, own)...),
	}}
}

func (p piggyHome) limited(category int64, amount model.Cents) piggyHome {
	p.limits = append(slices.Clone(p.limits), model.CategoryLimit{Category: category, Amount: amount, Every: model.LimitWeek})
	return p
}

func piggyThin() piggyHome {
	return home(140_00, 4, 545_00, nil,
		bought(2, "Orchard Stores", grocer, 52_40), bought(1, "Meadow Market", grocer, 28_60), bought(0, "Corner Bistro", cafe, 14_00))
}

// piggyFat has Extra for 90 days of the budget, 20 a day.
func piggyFat() piggyHome {
	return home(140_00, 4, 1890_00, nil,
		bought(2, "Orchard Stores", grocer, 32_50), bought(1, "Meadow Market", grocer, 17_50))
}

func piggyLastDay() piggyHome {
	return home(140_00, 7, 186_40, nil, theLastDay...)
}

// piggyNewLife is the day after piggyLastDay: the new week's top-up is due today.
func piggyNewLife() piggyHome {
	return home(140_00, 1, 326_40, map[int][]devbank.Spend{1: after(1)})
}

// piggyLate is a day further on, the top-up due yesterday coming today.
func piggyLate() piggyHome {
	p := home(140_00, 2, 326_40, map[int][]devbank.Spend{1: after(2)})
	p.week.Late = 1
	return p
}

func piggyOver() piggyHome {
	return home(140_00, 3, 165_50, nil,
		bought(1, "Orchard Stores", grocer, 30_00), bought(0, "Noodle House", cafe, 44_50)).
		limited(model.CategoryEatingOut, 40_00)
}

// piggyRefund is piggyOver with the meal bought yesterday and given back today.
func piggyRefund() piggyHome {
	return home(140_00, 3, 210_00, nil,
		bought(1, "Orchard Stores", grocer, 30_00), bought(1, "Noodle House", cafe, 44_50), bought(0, "Noodle House", cafe, -44_50)).
		limited(model.CategoryEatingOut, 40_00)
}

// piggyAtOnce is a week of 250 with 177.33 left, and then one purchase of 96.
func piggyAtOnce(purchase devbank.Spend, own map[int][]devbank.Spend) piggyHome {
	return home(250_00, 4, 201_33, own,
		bought(2, "Orchard Stores", grocer, 48_17), bought(1, "Meadow Market", grocer, 24_50), purchase)
}

func piggyHuge() piggyHome {
	return piggyAtOnce(bought(0, "Lantern Books", bookshop, 96_00), nil)
}

func piggyBill() piggyHome {
	debit := bought(0, "Linkup Broadband", broadbandCo, 96_00)
	debit.Debit = true
	return piggyAtOnce(debit, nil)
}

// piggyHealth spends far more at the pharmacy than the little it usually does there.
func piggyHealth() piggyHome {
	// Weeks, days and amounts differ, so that the visits are no regular payment.
	usual := map[int][]devbank.Spend{
		2:  {bought(16, "Birch Pharmacy", pharmacy, 9_20)},
		5:  {bought(33, "Birch Pharmacy", pharmacy, 6_40)},
		11: {bought(79, "Birch Pharmacy", pharmacy, 12_10)},
	}
	return piggyAtOnce(bought(0, "Birch Pharmacy", pharmacy, 96_00), usual)
}

func piggyNear() piggyHome {
	return home(140_00, 4, 188_00, nil,
		bought(2, "Picture House", cinema, 30_00), bought(0, "Picture House", cinema, 22_00)).
		limited(model.CategoryEntertainment, 60_00)
}

// piggyFourth goes to the coffee shop a fourth time this week, having gone once a week before.
func piggyFourth() piggyHome {
	usual := map[int][]devbank.Spend{
		1: {bought(9, "Copper Kettle", coffeeShop, 4_60)},
		2: {bought(13, "Copper Kettle", coffeeShop, 2_90)},
		3: {bought(23, "Copper Kettle", coffeeShop, 5_20)},
		4: {bought(26, "Copper Kettle", coffeeShop, 3_10)},
	}
	return home(140_00, 4, 225_00, usual,
		bought(3, "Copper Kettle", coffeeShop, 3_40), bought(2, "Copper Kettle", coffeeShop, 3_80),
		bought(1, "Copper Kettle", coffeeShop, 3_60), bought(0, "Copper Kettle", coffeeShop, 4_20))
}

// piggyQuiet bought nothing yesterday, the day before or the one before that, and nothing today.
func piggyQuiet() piggyHome {
	return home(140_00, 6, 200_00, nil,
		bought(4, "Orchard Stores", grocer, 26_30), bought(4, "Corner Bistro", cafe, 13_70))
}

// piggyWon ended last week with 41 of its budget, and over its eating out limit.
func piggyWon() piggyHome {
	lastWeek := []devbank.Spend{bought(5, "Noodle House", cafe, 44_50), bought(3, "Orchard Stores", grocer, 54_50)}
	p := home(140_00, 1, 241_00, nil).limited(model.CategoryEatingOut, 40_00)
	p.week.Spends = append(lastWeek, slices.DeleteFunc(p.week.Spends, func(s devbank.Spend) bool { return s.Back <= 7 })...)
	return p
}

// piggyNow reads the household at once.
func piggyNow(what func() piggyHome) func(context.Context, *household) error {
	return func(ctx context.Context, h *household) error { return h.piggyRead(ctx, h.start, what()) }
}

// piggyAsked has read the household yesterday, so that what has happened since arrives as the page asks
// the bank.
func piggyAsked(what func() piggyHome) func(context.Context, *household) error {
	return func(ctx context.Context, h *household) error {
		y, m, d := h.start.In(devbank.Zone).Date()
		if err := h.piggyRead(ctx, time.Date(y, m, d-1, 12, 30, 0, 0, devbank.Zone), what()); err != nil {
			return err
		}
		h.bank.Serve(devbank.Budgeted(h.start, what().week))
		h.bank.SlowDown(devbank.Example, 500*time.Millisecond)
		return nil
	}
}

// piggyRead connects the bank and reads it at this moment of what the household then knows.
func (h *household) piggyRead(ctx context.Context, at time.Time, p piggyHome) error {
	for _, s := range p.week.Spends {
		if category := categoryOfCode(s.Code); category != 0 {
			if err := h.store.SetMerchantCategory(ctx, model.MerchantKey(s.Shop), &category); err != nil {
				return err
			}
		}
	}
	if err := h.connect(ctx, at, devbank.Budgeted(h.start, p.week).Until(at)); err != nil {
		return err
	}
	for _, l := range p.limits {
		if err := h.store.SetLimit(ctx, l); err != nil {
			return err
		}
	}
	return nil
}
