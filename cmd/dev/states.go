package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
)

// state is something the app can show, and how the household got there.
type state struct {
	name string
	as   string // who opens it unless the command line says
	open string
	then string // what to do on the page to see it, if opening it is not enough
	seed func(context.Context, *household) error
}

var states = []state{
	{"usual", alex, "/", "", usual},
	{"refresh", alex, "/", "yesterday's figures are there, and today's arrive as the page asks the bank", refresh},

	{"pace", sam, "/", "", now(devbank.First)},
	{"fast", sam, "/", "", now(fast)},
	{"extra", sam, "/", "", now(extra)},
	{"gone", sam, "/", "", now(gone)},
	{"monday", sam, "/", "", now(firstDay)},
	{"hours", sam, "/", "the bank is slow, so the old figures stay for about a minute", hours},
	{"limit", sam, "/", "", limit},
	{"soon", alex, "/", "renew Example Bank from Settings", soon},
	{"slow", sam, "/", "the first read takes about a minute", slow},
	{"purchases", alex, "/", "", now(purchases)},
	{"categorised", alex, "/", "open a purchase to see its category and the categories to choose from", categorised},
	{"computer", sam, "/", "make the window wide", now(devbank.First)},
	{"no-budget", sam, "/", "", now(devbank.First().NoTopUps)},
	{"day", sam, "/", "", now(daily)},
	{"month", alex, "/", "", month},
	{"settings-many", alex, "/", "open Settings: 25 cards, 6 of them used only before tracking began", manyCards},
	{"short", sam, "/", "", short},
	{"tenge", sam, "/", "", inTenge(usual, 60)},
	{"tenge-long", sam, "/", "", inTenge(rich, 60)},
	{"tenge-earlier", sam, "/", "step back a week, where the source had no rate: it stays in euros", inTenge(now(earlierWeeks), 1)},
	{"tenge-earlier-1", sam, "/", "step back 1 week, where the source had no rate: it stays in euros", inTenge(now(earlierWeeks), 1)},
	{"no-rate", sam, "/", "", noRate},
	{"by-hand", alex, "/", "", byHand},
	{"plain", sam, "/", "", plain("USD")},
	{"booked", sam, "/", "", plain("USD")},
	{"yen", sam, "/", "", plain("JPY")},
	{"two-accounts", sam, "/", "", twoBanks},
	{"two-banks-refused", sam, "/", "", twoBanksRefused},
	{"closed", alex, "/", "", closed},
	{"pending", alex, "/", "", noBalance},

	{"earlier", sam, "/", "step back a week", now(earlierWeeks)},
	{"earlier-1", sam, "/", "step back 1 week, to one with money left over", now(earlierWeeks)},
	{"earlier-2", sam, "/", "step back 2 weeks, to one that passed its budget", now(earlierWeeks)},
	{"earlier-3", sam, "/", "step back 3 weeks, to one with nothing spent", now(earlierWeeks)},
	{"earlier-4", sam, "/", "step back 4 weeks, to one without a top-up", now(earlierWeeks)},
	{"earlier-5", alex, "/", "step back 5 weeks, to one that spent its budget exactly", now(earlierWeeks)},
	{"earlier-month", alex, "/", "step back a month", month},

	{"new-admin", alex, "/", "", settledIn},
	{"new-member", sam, "/", "", settledIn},
	{"disconnected-admin", alex, "/", "", disconnected},
	{"disconnected-member", sam, "/", "", disconnected},
	{"disconnected-unread-admin", alex, "/", "", disconnectedUnread},
	{"disconnected-unread-member", sam, "/", "", disconnectedUnread},
	{"reconnect-admin", alex, "/", "renew Sample Savings from the line about it", reconnect},

	{"menu", alex, "/", "open the menu", usual},
	{"details", sam, "/", "open a purchase", now(purchases)},
	{"debit", alex, "/", "open the direct debit", now(purchases)},
	{"transfer", alex, "/", "open the bank transfer", now(purchases)},
	{"refund", alex, "/", "open the money back", now(purchases)},
	{"settings", alex, "/", "open Settings from the menu, where another bank can be connected", withSample},
	{"updated", alex, "/", "open Settings, then the budgets: the days before this Monday are single days with no budget", updated},
	{"settings-by-hand", alex, "/", "open Settings from the menu", settingsByHand},
	{"sam", alex, "/", "open Sam in Settings", usual},
	{"ticking", alex, "/", "open Sam in Settings and tick a card", usual},
	{"ticked", alex, "/", "open Sam in Settings", ticked},
	{"saved", alex, "/", "open Sam in Settings, tick a card and save", usual},
	{"bottom", alex, "/", "open Sam in Settings and scroll down", ticked},
	{"alex", alex, "/", "open Alex in Settings", ticked},
	{"profile-admin", alex, "/", "open the profile from the menu", usual},
	{"profile-member", sam, "/", "open the profile from the menu", usual},

	{"setup", alex, "/setup", "nothing is set up or connected; the code is in the log", fresh},
	{"setup-claim", alex, "/setup", "the code is in the log", fresh},
	{"setup-admin", alex, "/setup", "", claimed},
	{"setup-people", alex, "/setup", "", movedIn},
	{"banks", alex, "/setup", "go on to the choice of bank", movedIn},
	{"setup-bank", alex, "/setup", "", bankChosen},
	{"bank", alex, "/setup", "go on to the bank's own page", bankChosen},
	{"setup-accounts", alex, "/setup", "", approved},
	{"setup-tracking", alex, "/setup", "", trackingStep},
	{"setup-budget-found", alex, "/setup", "", budgetStep(devbank.First)},
	{"setup-budget-several", alex, "/setup", "", budgetStep(devbank.First)},
	{"setup-budget-outside", alex, "/setup", "", budgetStep(devbank.First().NoTopUps)},
	{"setup-budget-none", alex, "/setup", "", budgetStepPlain},
	{"setup-done", alex, "/setup?connect=done", "", usual},
}

// otherNames are those of the approved pictures, where they differ.
var otherNames = map[string]string{
	"home": "usual", "small": "alex",
	"newA": "new-admin", "newS": "new-member", "oldA": "disconnected-admin", "oldS": "disconnected-member",
	"aprofile": "profile-admin", "sprofile": "profile-member",
}

// find takes the name of a picture as well, such as week-fast or screen-menu.
func find(name string) (state, bool) {
	short := strings.TrimPrefix(strings.TrimPrefix(name, "week-"), "screen-")
	if other, ok := otherNames[short]; ok {
		short = other
	}
	for _, s := range states {
		if s.name == short {
			return s, true
		}
	}
	return state{}, false
}

func fresh(context.Context, *household) error { return nil }

func claimed(ctx context.Context, h *household) error {
	_, err := h.store.Claim(ctx, alex)
	return err
}

func movedIn(ctx context.Context, h *household) error { return h.moveIn(ctx) }

// settledIn has gone through setup, and no bank is connected.
func settledIn(ctx context.Context, h *household) error { return inTurn(ctx, h.moveIn, h.settle) }

func bankChosen(ctx context.Context, h *household) error {
	if err := h.moveIn(ctx); err != nil {
		return err
	}
	_, err := h.choose(ctx, devbank.Example, 0)
	return err
}

// approved has both of Example Bank's accounts approved, and neither counts.
func approved(ctx context.Context, h *household) error {
	h.bank.Serve(devbank.First().At(h.clock.now()))
	return inTurn(ctx, h.moveIn, h.approveExample)
}

// budgetStep has the current account counting, and setup waits for the budget.
func budgetStep(what func() devbank.Ledger) func(context.Context, *household) error {
	return func(ctx context.Context, h *household) error {
		h.bank.Serve(what().At(h.start))
		return inTurn(ctx, h.moveIn, h.approveExample, h.countMain, h.trackEverything)
	}
}

// budgetStepPlain has the one account at Sample Savings, which counts by itself, and nothing that
// comes regularly.
func budgetStepPlain(ctx context.Context, h *household) error {
	h.bank.Serve(devbank.Plain("USD").At(h.start))
	return inTurn(ctx, h.moveIn, h.approveSample, h.trackEverything)
}

// now connects the bank and reads it at once.
func now(what func() devbank.Ledger) func(context.Context, *household) error {
	return func(ctx context.Context, h *household) error { return h.connect(ctx, h.start, what()) }
}

// yesterday was the first read, and the bank has moved on since.
func yesterday(ctx context.Context, h *household) error {
	y, m, d := h.start.In(devbank.Zone).Date()
	if err := h.connect(ctx, time.Date(y, m, d-1, 12, 30, 0, 0, devbank.Zone), devbank.First()); err != nil {
		return err
	}
	h.bank.Serve(devbank.Later().At(h.start))
	return nil
}

func usual(ctx context.Context, h *household) error {
	if err := yesterday(ctx, h); err != nil {
		return err
	}
	h.clock.set(h.start)
	return h.read(ctx)
}

func refresh(ctx context.Context, h *household) error {
	if err := yesterday(ctx, h); err != nil {
		return err
	}
	h.bank.SlowDown(devbank.Example, 500*time.Millisecond)
	return nil
}

func ticked(ctx context.Context, h *household) error {
	if err := usual(ctx, h); err != nil {
		return err
	}
	p, err := h.store.PersonByEmail(ctx, sam)
	if err != nil {
		return err
	}
	return h.store.ChangePerson(ctx, p.ID, model.PersonChange{Pays: []model.WayOwner{
		{Way: model.Way{Kind: model.WayCard, Last4: "3333"}, Person: p.ID},
		{Way: model.Way{Kind: model.WayDebit}, Person: p.ID},
	}})
}

// slowRead makes a whole read, of about eight calls, take a minute or so.
const slowRead = 7 * time.Second

func hours(ctx context.Context, h *household) error {
	if err := h.connect(ctx, h.start.Add(-5*time.Hour), devbank.First()); err != nil {
		return err
	}
	h.bank.SlowDown(devbank.Example, slowRead)
	return nil
}

func limit(ctx context.Context, h *household) error {
	if err := h.connect(ctx, h.start.Add(-5*time.Hour), devbank.First()); err != nil {
		return err
	}
	h.clock.set(h.start.Add(-10 * time.Minute))
	h.bank.Refuse(devbank.Example, 0)
	return h.read(ctx)
}

// soon has an approval of 180 days that was given 175 days ago.
func soon(ctx context.Context, h *household) error {
	h.clock.set(h.start.AddDate(0, 0, -175))
	if err := approved(ctx, h); err != nil {
		return err
	}
	h.clock.set(h.start)
	h.bank.Serve(devbank.First().At(h.start))
	return inTurn(ctx, h.countMain, h.settle)
}

// slow has the current account just ticked, and its first read under way.
func slow(ctx context.Context, h *household) error {
	if err := inTurn(ctx, func(ctx context.Context) error { return approved(ctx, h) }, h.settle); err != nil {
		return err
	}
	h.bank.SlowDown(devbank.Example, slowRead)
	return h.reader.Count(ctx, []string{devbank.Main}, visitor)
}

func disconnected(ctx context.Context, h *household) error {
	if err := h.connect(ctx, h.start.Add(-19*time.Hour), devbank.First()); err != nil {
		return err
	}
	h.clock.set(h.start.Add(-18 * time.Hour))
	h.bank.EndAccess(devbank.Example)
	return h.read(ctx)
}

func disconnectedUnread(ctx context.Context, h *household) error {
	if err := approved(ctx, h); err != nil {
		return err
	}
	h.bank.EndAccess(devbank.Example)
	return inTurn(ctx, h.countMain, h.settle)
}

// withSample has Sample Savings connected beside Example Bank, its account in dollars left out.
func withSample(ctx context.Context, h *household) error {
	if err := usual(ctx, h); err != nil {
		return err
	}
	h.bank.Serve(devbank.Plain("USD").At(h.start))
	return h.approveSample(ctx)
}

// reconnect has the approval of Sample Savings ended, with nothing behind it that counts.
func reconnect(ctx context.Context, h *household) error {
	if err := withSample(ctx, h); err != nil {
		return err
	}
	h.bank.EndAccess(devbank.Sample)
	h.clock.set(h.start.Add(time.Minute + time.Second))
	return h.read(ctx)
}

// updated is an installation from before there was a list of budgets: the days up to last Sunday are kept as single
// days without a budget, and the one budget, typed in, begins this Monday.
func updated(ctx context.Context, h *household) error {
	if err := usual(ctx, h); err != nil {
		return err
	}
	today := model.DateOf(h.start.In(devbank.Zone))
	monday := today.AddDays(-((int(today.Weekday()) + 6) % 7))
	return h.store.ChangeBudgets(ctx, func(model.Ledger) (model.BudgetPlan, error) {
		plan := model.BudgetPlan{Budgets: []model.BudgetItem{{First: monday, Budget: model.Budget{
			Amount: 300_00, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1},
		}}}}
		for d := monday.AddDays(-98); d < monday; d = d.AddDays(1) {
			plan.Periods = append(plan.Periods, model.KeptPeriod{First: d, Last: d, Rhythm: model.Rhythm{Every: model.Daily}, Currency: "EUR", Matched: true})
		}
		return plan, nil
	})
}

func settingsByHand(ctx context.Context, h *household) error {
	if err := withSample(ctx, h); err != nil {
		return err
	}
	return h.reader.ChangeBudgets(ctx, model.BudgetEdit{Op: model.BudgetOpChange, Input: model.BudgetInput{
		Amount: 1800_00, Rhythm: model.Rhythm{Every: model.Monthly, Day: 20},
	}})
}

// twoBanksAt has an account counting at each bank, both in euro, read at this moment.
func twoBanksAt(ctx context.Context, h *household, at time.Time) error {
	h.clock.set(at)
	h.bank.Serve(devbank.First().At(at))
	h.bank.Serve(devbank.Plain("EUR").At(at))
	return inTurn(ctx, h.moveIn, h.approveExample,
		h.approveSample, func(ctx context.Context) error { return h.count(ctx, devbank.Main, devbank.Everyday) },
		h.settle)
}

func twoBanks(ctx context.Context, h *household) error { return twoBanksAt(ctx, h, h.start) }

// twoBanksRefused has Sample Savings refuse for two hours, while Example Bank gives what is new.
func twoBanksRefused(ctx context.Context, h *household) error {
	if err := twoBanksAt(ctx, h, h.start.Add(-3*time.Hour)); err != nil {
		return err
	}
	h.clock.set(h.start)
	h.bank.Serve(devbank.Later().At(h.start))
	h.bank.Refuse(devbank.Sample, 2*time.Hour)
	return h.read(ctx)
}

// closed has both of Example Bank's accounts counting, and the pocket closed since. The bank was read
// after that, and approved again, which lists the pocket without a way to read it.
func closed(ctx context.Context, h *household) error {
	h.bank.Serve(devbank.First().At(h.start))
	if err := inTurn(ctx, h.moveIn, h.approveExample,
		func(ctx context.Context) error { return h.count(ctx, devbank.Main, devbank.Pocket) }, h.settle); err != nil {
		return err
	}
	h.bank.Close(devbank.Pocket)
	h.clock.set(h.start.Add(time.Minute + time.Second))
	if err := h.read(ctx); err != nil {
		return err
	}
	return h.renew(ctx, devbank.Example)
}

// plain is a household at Sample Savings alone, whose budget is set by hand.
func plain(currency string) func(context.Context, *household) error {
	return func(ctx context.Context, h *household) error {
		h.bank.Serve(devbank.Plain(currency).At(h.start))
		return inTurn(ctx, h.moveIn, h.approveSample, h.weekly(250_00), h.settle)
	}
}

// noBalance is a household at Sample Savings alone, whose entries are read and whose balance the bank
// does not give, so that nothing can be added up yet.
func noBalance(ctx context.Context, h *household) error {
	h.noBalances.Store(true)
	h.bank.Serve(devbank.Plain("EUR").At(h.start))
	return inTurn(ctx, h.moveIn, h.approveSample, h.settle)
}

// manyCards has 25 cards at Example Bank: 14 used lately, 6 only before tracking began 8 weeks ago, and 5
// never, which belong to Sam.
func manyCards(ctx context.Context, h *household) error {
	if err := h.connect(ctx, h.start, devbank.First().WithCards()); err != nil {
		return err
	}
	people, err := h.store.People(ctx)
	if err != nil {
		return err
	}
	var pays []model.WayOwner
	for _, last4 := range devbank.Cards[20:] {
		pays = append(pays, model.WayOwner{Way: model.Way{Kind: model.WayCard, Last4: last4}, Person: people[1].ID})
	}
	if err := h.store.ChangePerson(ctx, people[1].ID, model.PersonChange{Pays: pays}); err != nil {
		return err
	}
	return h.reader.SetTracking(ctx, model.DateOf(h.start.In(devbank.Zone)).AddDays(-56))
}

// trackingStep has the current account counting, and setup waits for where to track from.
func trackingStep(ctx context.Context, h *household) error {
	h.bank.Serve(devbank.First().At(h.start))
	return inTurn(ctx, h.moveIn, h.approveExample, h.countMain)
}

// short has a second budget begin tomorrow, so that this week is cut short and ends today.
func short(ctx context.Context, h *household) error {
	if err := usual(ctx, h); err != nil {
		return err
	}
	first := model.DateOf(h.start.In(devbank.Zone)).AddDays(1)
	return h.reader.ChangeBudgets(ctx, model.BudgetEdit{Op: model.BudgetOpAdd, Input: model.BudgetInput{
		First: first, Amount: 250_00, Rhythm: model.Rhythm{Every: model.Weekly, Day: 1},
	}})
}

// inTenge is a state where Sam sees amounts in tenge, at the made-up rates of the days up to today.
func inTenge(seed func(context.Context, *household) error, days int) func(context.Context, *household) error {
	return func(ctx context.Context, h *household) error {
		if err := seed(ctx, h); err != nil {
			return err
		}
		if err := h.saveRates(ctx, days); err != nil {
			return err
		}
		return h.sees(ctx, "KZT")
	}
}

// noRate is a state where Sam chose dollars and the source never has a rate.
func noRate(ctx context.Context, h *household) error {
	h.noRates.Store(true)
	if err := usual(ctx, h); err != nil {
		return err
	}
	return h.sees(ctx, "USD")
}

// rich is a household whose balance, and so whatever is made of it, runs into millions of tenge.
func rich(ctx context.Context, h *household) error {
	return h.connect(ctx, h.start, devbank.First().WithBalance(1_550_000_00))
}

// byHand is Alex alone, with one account and no pockets, and a budget set by hand from Fridays.
func byHand(ctx context.Context, h *household) error {
	h.bank.Serve(devbank.Plain("USD").At(h.start))
	return inTurn(ctx, h.alone, h.approveSample, h.weekly(170_00), h.settle)
}

// month has the admin pick the pay that comes monthly from outside as the budget.
func month(ctx context.Context, h *household) error {
	if err := h.connect(ctx, h.start, devbank.First()); err != nil {
		return err
	}
	l, err := h.store.Ledger(ctx)
	if err != nil {
		return err
	}
	for _, t := range figures(l, h.clock.now().In(devbank.Zone)).Budget().Transfers {
		if t.Every == model.Monthly {
			return h.reader.ChangeBudgets(ctx, model.BudgetEdit{Op: model.BudgetOpChange, Input: model.BudgetInput{Matched: true, Pick: t.ID}})
		}
	}
	return errors.New("the monthly pay was not found")
}

// Made-up entries to repeat, by the start of their reference.
const (
	furniture   = "6b9ad1f8"
	moneyBack   = "6b87fc95"
	cash        = "6b955c62"
	fee         = "6b77b3e7"
	inPounds    = "6b7b3b6d"
	inTheBank   = "6b9ff4e0"
	sameAmount  = 0
	extraBefore = 385_80
)

// in2027 is a moment of the made-up weeks. The last one runs from Friday 30 April to Thursday 6 May.
func in2027(month time.Month, day, hour, minute int) time.Time {
	return time.Date(2027, month, day, hour, minute, 0, 0, devbank.Zone)
}

func fast() devbank.Ledger {
	return devbank.First().Until(in2027(time.May, 3, 12, 30)).
		Again(furniture, in2027(time.May, 1, 15, 10), 110_00).
		WithBalance(113_03)
}

func extra() devbank.Ledger {
	return devbank.First().
		Again(furniture, in2027(time.May, 2, 11, 20), 150_00).
		WithBalance(187_33)
}

func gone() devbank.Ledger {
	return devbank.First().
		Again(furniture, in2027(time.May, 2, 11, 20), 177_33).
		WithBalance(0)
}

func firstDay() devbank.Ledger { return devbank.First().Until(in2027(time.April, 30, 9, 50)) }

// daily has the pocket send 40 each morning.
func daily() devbank.Ledger { return devbank.First().Daily(40_00) }

// purchases has one of each kind in this week.
func purchases() devbank.Ledger {
	return devbank.First().
		Again(fee, in2027(time.May, 1, 3, 15), sameAmount).
		Again(inPounds, in2027(time.May, 1, 19, 30), sameAmount).
		Again(cash, in2027(time.May, 2, 12, 0), sameAmount).
		Again(moneyBack, in2027(time.May, 3, 10, 20), sameAmount).
		Again(inTheBank, in2027(time.May, 3, 16, 3), sameAmount).
		WithBalance(122_25 + extraBefore)
}

// The names the categorised state gives its long merchant and category, and the merchant's default.
const (
	longMerchant            = "The Old Town Artisanal Grocery"
	longCategory            = "Specialist kitchenware & tools"
	merchantDefaultCategory = "Household & cleaning"
)

// extraCategories bring the twelve built-in ones up to forty, using the product's drawings.
var extraCategories = []string{
	"Pets", "Gifts", "Books", "Music", "Coffee", "Cycle repairs", "Streaming",
	"Phone & data", "Garden", "Diy & hardware", "Clothing", "Shoes", "Jewellery",
	"Sports", "Fitness", "Cinema", "Hobbies", "Childcare", "School & study",
	"Charity", "Insurance", "Bank charges", "Taxi", "Parking", "Car costs",
	merchantDefaultCategory, "Home improvements & repairs", longCategory,
}

// categorised has a week of purchases settled in each way a category can be: a renamed merchant, a
// purchase with a choice of its own, one following its merchant's default, one set aside as
// uncategorised, and a pending one among them, all with many categories to choose from.
func categorised(ctx context.Context, h *household) error {
	if err := now(purchases)(ctx, h); err != nil {
		return err
	}
	for i, name := range extraCategories {
		if err := h.store.AddCategory(ctx, name, model.CategoryIcons[i%len(model.CategoryIcons)]); err != nil {
			return err
		}
	}
	categories, err := h.store.Categories(ctx)
	if err != nil {
		return err
	}
	ids := make(map[string]int64, len(categories))
	for _, c := range categories {
		ids[c.Name] = c.ID
	}
	admin, err := h.store.PersonByEmail(ctx, alex)
	if err != nil {
		return err
	}
	page, err := h.view.Period(ctx, admin, 0)
	if err != nil {
		return err
	}
	bought := func(merchant string) (model.Purchase, error) {
		if page.Period != nil {
			for _, d := range page.Period.Days {
				for _, p := range d.Purchases {
					if p.Merchant == merchant {
						return p, nil
					}
				}
			}
		}
		return model.Purchase{}, errors.New("no purchase from " + merchant + " in this week")
	}
	corner, err := bought("Corner Grocer")
	if err != nil {
		return err
	}
	if err := h.store.RenameMerchant(ctx, "Corner Grocer", "Corner Shop"); err != nil {
		return err
	}
	own := ids[longCategory]
	if err := h.store.SetPurchaseCategory(ctx, corner.ID, &own); err != nil {
		return err
	}
	if _, err := bought("Pantry Lane"); err != nil {
		return err
	}
	if err := h.store.RenameMerchant(ctx, "Pantry Lane", longMerchant); err != nil {
		return err
	}
	defaultCategory := ids[merchantDefaultCategory]
	if err := h.store.SetMerchantCategory(ctx, "Pantry Lane", &defaultCategory); err != nil {
		return err
	}
	harbour, err := bought("Harbour Cafe")
	if err != nil {
		return err
	}
	none := int64(0)
	return h.store.SetPurchaseCategory(ctx, harbour.ID, &none)
}

func earlierWeeks() devbank.Ledger {
	return devbank.First().
		Again(furniture, in2027(time.April, 17, 11, 0), sameAmount).
		Without(in2027(time.April, 9, 8, 0), in2027(time.April, 16, 0, 30)).
		Without(in2027(time.April, 2, 0, 0), in2027(time.April, 2, 16, 0)).
		Again(furniture, in2027(time.March, 27, 11, 0), 89_47)
}
