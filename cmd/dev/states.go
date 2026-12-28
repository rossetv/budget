package main

import (
	"context"
	"errors"
	"strconv"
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
	{"every-kind", alex, "/", "open the list of every transaction", now(devbank.First().EveryKind)},
	{"budget-due", alex, "/", "the budget's top-up is due today and has not come", now(devbank.First().BudgetDue)},
	{"budget-late", alex, "/", "the budget's top-up was due yesterday and has not come", now(devbank.First().BudgetLate)},
	{"budget-here", alex, "/", "the budget's top-up came today", topUpToday},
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
	{"no-history", alex, "/", "the bank refuses the whole history, so only the last 90 days are there", noHistory},

	{"regular", alex, "/", "open Regular payments: a gym, StreamBox up from 11.99 to 13.99, a phone plan, a magazine that stopped and a library left out", regularPayments},
	{"regular-member", sam, "/", "open Regular payments: Sam sees back one month, so what stopped longer ago is named, with no month and no amount", regularPayments},
	{"limits", alex, "/", "open Limits: eating out at 82% of 120 a month, groceries at 34% of 300, fuel over 40 a week", limits},
	{"trends", alex, "/", "open Trends: eight months of spending, and one week over its budget", trends},
	{"search", alex, "/", "open Search and look for Harbour: two people bought there, and some purchases have notes", searchable},
	{"search-member", sam, "/", "open Search as Sam, who sees back one month", searchable},
	{"rules", alex, "/", "open Category rules: three rules, one of which put cafes under Eating out", categoryRules},
	{"alerts", alex, "/", "open account menu, Your profile, Alerts on this phone: this phone takes the first four kinds; nothing is ever sent", alerts},

	{"earlier", sam, "/", "step back a week", now(earlierWeeks)},
	{"earlier-1", sam, "/", "step back 1 week, to one with money left over", now(earlierWeeks)},
	{"earlier-2", sam, "/", "step back 2 weeks, to one that passed its budget", now(earlierWeeks)},
	{"earlier-3", sam, "/", "step back 3 weeks, to one with nothing spent", now(earlierWeeks)},
	{"earlier-4", sam, "/", "step back 4 weeks, to one without a top-up", now(earlierWeeks)},
	{"earlier-5", alex, "/", "step back 5 weeks, to one that spent its budget exactly", now(earlierWeeks)},
	{"earlier-month", alex, "/", "step back a month", month},

	{"insights", alex, "/", "open Trends from the menu", now(insights)},

	{"new-admin", alex, "/", "", settledIn},
	{"new-member", sam, "/", "", settledIn},
	{"disconnected-admin", alex, "/", "", disconnected},
	{"disconnected-member", sam, "/", "", disconnected},
	{"disconnected-unread-admin", alex, "/", "", disconnectedUnread},
	{"disconnected-unread-member", sam, "/", "", disconnectedUnread},
	{"reconnect-admin", alex, "/", "renew Sample Savings from the line about it", reconnect},

	{"menu", alex, "/", "open the menu", usual},
	{"details", sam, "/", "open a purchase", withNoteAndReceipt},
	{"receipts", alex, "/", "open a purchase: Pantry Lane has one receipt, Copper Kettle Inn two from Claude, City Trams three from Sam, " +
		"Corner Grocer ten, Harbour Cafe one with nothing noted", severalReceipts},
	{"debit", alex, "/", "open the direct debit", now(purchases)},
	{"transfer", alex, "/", "open the bank transfer", now(purchases)},
	{"refund", alex, "/", "open the refund", now(purchases)},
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

	{"several-accounts", alex, "/", "Alex's private and shared accounts, things kept by hand and a plan; -as sam or jamie shows what a member sees", severalAccounts},
	{"swipe", alex, "/", "swipe the blue part: the budget, net worth, savings and investments, with something of every kind; -as sam shows what a member sees", swipeHome},
	{"swipe-edges", alex, "/", "swipe with what is hard to show about accounts and things", swipeEdges},
	{"swipe-charts", alex, "/", "swipe with what is hard to draw in a graph", swipeCharts},
	{"one-account", alex, "/", "the budget's account and nothing else, so the home has no other view", oneAccount},
	{"several-no-key", alex, "/", "the same, with no key for share prices", severalNoKey},
	{"several-no-plan", alex, "/", "the same accounts with no plan, and ten payments that repeat", severalNoPlan},
	{"several-stale", alex, "/", "a week on: share prices not fetched, one bank to connect again and one that does not answer", severalStale},

	{"goals-usual", alex, "/", "open Goals from the menu: three goals, one late, one with a suggested amount, and last week's leftover. The same household for the menu, a goal's sheet, putting in, taking out, editing, removing, a new goal with a date too soon, and a save that fails once the server is stopped", saving(usualGoals)},
	{"goals-main-next", alex, "/", "the summer trip saves from next week, so next week's budget has its line", saving(mainNextGoals)},
	{"goals-add-buynow", alex, "/", "open Goals, New goal, and type Headphones and 95", saving(usualGoals)},
	{"goals-empty", alex, "/", "open Goals from the menu", saving(emptyGoals)},
	{"goals-nobudget", alex, "/", "open Goals from the menu", saving(noBudgetGoals)},
	{"goals-many", alex, "/", "open Goals from the menu; Garden shed has money from someone who has left", saving(manyGoals)},
	{"goals-kzt", alex, "/", "open Goals from the menu", inTengeForAlex},
	{"goals-later", alex, "/", "open Goals from the menu", saving(laterGoals)},
	{"goals-never", alex, "/", "open Goals from the menu", saving(neverGoals)},
	{"goals-twelve", alex, "/", "open Goals from the menu", saving(twelveGoals)},
	{"goals-full", alex, "/", "open Goals from the menu: from next week the goals take the whole budget; New goal has no room", saving(fullGoals)},
	{"goals-overspent", alex, "/", "open Goals from the menu", saving(overspentGoals)},
	{"goals-short", alex, "/", "open Goals from the menu: the balance is below what the goals hold", saving(shortGoals)},
	{"goals-long", alex, "/", "open Goals from the menu", saving(longGoals)},
	{"goals-people-five", alex, "/", "open Goals from the menu, then the washing machine", saving(fiveGoals)},
	{"goals-reached", alex, "/", "open Goals, then the standing desk, and put in 5", saving(reachedGoals)},
	{"shares-history", alex, "/", "open Accounts, then Example World ETF: three years of buying and selling; -as sam shows what somebody it is shared with sees", sharesHistory},
	{"shares-first-time", alex, "/", "open Accounts, then Example World ETF: 42 units, none with a date", sharesFirstTime},
	{"shares-coming", alex, "/", "open Accounts, then Example World ETF: its price history is on its way", sharesComing},

	{"piggy-thin", alex, "/", "the budget will not last, whatever the Extra", piggyNow(piggyThin)},
	{"piggy-fat", alex, "/", "Extra for 90 days of the budget", piggyNow(piggyFat)},
	{"piggy-last-day", alex, "/", "the last of the budget goes as the page asks the bank; -day 2027-05-07 is a Friday", piggyAsked(piggyLastDay)},
	{"piggy-new-life", alex, "/", "the new week's budget arrives as the page asks the bank; run piggy-last-day on the same -port first, on the day before", piggyAsked(piggyNewLife)},
	{"piggy-late", alex, "/", "the budget's top-up was due yesterday and arrives as the page asks the bank", piggyAsked(piggyLate)},
	{"piggy-over", alex, "/", "44.50 at Noodle House arrives and takes eating out over 40 a week", piggyAsked(piggyOver)},
	{"piggy-refund", alex, "/", "Noodle House gives the 44.50 back; run piggy-over on the same -port first", piggyAsked(piggyRefund)},
	{"piggy-huge", alex, "/", "96 arrives, over half of the 177.33 left", piggyAsked(piggyHuge)},
	{"piggy-bill", alex, "/", "a broadband direct debit of 96 arrives", piggyAsked(piggyBill)},
	{"piggy-near", alex, "/", "22 at the cinema arrives and takes entertainment near 60 a week", piggyAsked(piggyNear)},
	{"piggy-fourth", alex, "/", "a fourth coffee this week arrives", piggyAsked(piggyFourth)},
	{"piggy-quiet", alex, "/", "three days without spending, told once the bank is read today; reload after it", piggyAsked(piggyQuiet)},
	{"piggy-won", alex, "/", "last week left 41, and the new budget arrives; a trophy needs a device that has opened the app before", piggyAsked(piggyWon)},
	{"piggy-health", alex, "/", "96 at the pharmacy arrives, with no limit on health", piggyAsked(piggyHealth)},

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

// Every state remembers a category for each merchant that gave its bank's code, as a household that had
// sorted its purchases would. The categories are there before the first purchase is read, so purchases
// follow them; a twin goes through the state first to say which merchants there will be. One grocery
// purchase has a category of its own.
func init() {
	for i := range states {
		seed := states[i].seed
		states[i].seed = func(ctx context.Context, h *household) error {
			twin, err := h.twin(ctx)
			if err != nil {
				return err
			}
			remembered, err := merchantCategories(ctx, twin, seed)
			if err := errors.Join(err, twin.close()); err != nil {
				return err
			}
			for merchant, category := range remembered {
				if err := h.store.SetMerchantCategory(ctx, merchant, &category); err != nil {
					return err
				}
			}
			if err := seed(ctx, h); err != nil {
				return err
			}
			return ownCategory(ctx, h)
		}
	}
}

// merchantCategories is what the sample household files each merchant of the state under.
func merchantCategories(ctx context.Context, h *household, seed func(context.Context, *household) error) (map[string]int64, error) {
	if err := seed(ctx, h); err != nil {
		return nil, err
	}
	l, err := h.store.Ledger(ctx)
	if err != nil {
		return nil, err
	}
	found := map[string]int64{}
	for _, e := range l.Entries {
		if category := categoryOfCode(e.MerchantCode); category != 0 {
			found[model.MerchantKey(model.MerchantOf(e, l.Accounts))] = category
		}
	}
	return found, nil
}

// ownCategory files the latest grocery purchase under Home while the merchant stays under Groceries.
func ownCategory(ctx context.Context, h *household) error {
	l, err := h.store.Ledger(ctx)
	if err != nil {
		return err
	}
	var id string
	var latest model.Date
	for _, e := range l.Entries {
		if model.MerchantOf(e, l.Accounts) == "Green Basket" && !e.Credit && e.Day() >= latest {
			id, latest = e.ID(), e.Day()
		}
	}
	if id == "" {
		return nil
	}
	if err := h.store.SetPurchaseCategory(ctx, id, model.CategoryHome); err != nil {
		return err
	}
	groceries := model.CategoryGroceries
	return h.store.SetMerchantCategory(ctx, model.MerchantKey("Green Basket"), &groceries)
}

// categoryOfCode is the category the sample household files a merchant code under, or 0.
func categoryOfCode(code string) int64 {
	n, err := strconv.Atoi(code)
	switch {
	case err != nil:
		return 0
	case n >= 6010 && n <= 6012:
		return model.CategoryCash
	case n >= 5411 && n <= 5499:
		return model.CategoryGroceries
	case n >= 5811 && n <= 5814:
		return model.CategoryEatingOut
	case n == 5912 || n >= 8011 && n <= 8099 || n == 7991:
		return model.CategoryHealth
	case n >= 4111 && n <= 4131 || n == 5541 || n == 5542:
		return model.CategoryTransport
	case n == 4900 || n >= 4812 && n <= 4816:
		return model.CategoryBills
	case n >= 7832 && n <= 7841 || n >= 7911 && n <= 7999:
		return model.CategoryEntertainment
	case n >= 5200 && n <= 5261:
		return model.CategoryHome
	case n >= 5000 && n <= 5999:
		return model.CategoryShopping
	}
	return 0
}

// withNoteAndReceipt is the week of purchases, with a coffee that has a note and a receipt and a name of
// the household's own.
func withNoteAndReceipt(ctx context.Context, h *household) error {
	if err := now(purchases)(ctx, h); err != nil {
		return err
	}
	id, err := h.latestAt(ctx, "Harbour Cafe")
	if err != nil {
		return err
	}
	if err := h.store.RenameMerchant(ctx, model.MerchantKey("Harbour Cafe"), "Morning coffee"); err != nil {
		return err
	}
	if err := h.store.SetNote(ctx, id, "Anniversary breakfast, the table by the window"); err != nil {
		return err
	}
	_, err = h.addSample(ctx, id, sampleReceipt{name: "Photo", email: sam, via: model.ReceiptViaPerson})
	return err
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

// budgetStepPlain has the one account at Sample Savings counting, and nothing that comes
// regularly.
func budgetStepPlain(ctx context.Context, h *household) error {
	h.bank.Serve(devbank.Plain("USD").At(h.start))
	return inTurn(ctx, h.moveIn, h.approveSample, h.countEveryday, h.trackEverything)
}

// now connects the bank and reads it at once.
func now(what func() devbank.Ledger) func(context.Context, *household) error {
	return func(ctx context.Context, h *household) error { return h.connect(ctx, h.start, what()) }
}

// yesterday was the first read, and the bank has moved on since.
func yesterday(ctx context.Context, h *household) error {
	return h.sinceYesterday(ctx, devbank.First(), devbank.Later())
}

// sinceYesterday reads the first ledger as of yesterday and leaves the bank knowing the later one.
func (h *household) sinceYesterday(ctx context.Context, first, later devbank.Ledger) error {
	y, m, d := h.start.In(devbank.Zone).Date()
	if err := h.connect(ctx, time.Date(y, m, d-1, 12, 30, 0, 0, devbank.Zone), first); err != nil {
		return err
	}
	h.bank.Serve(later.At(h.start))
	return nil
}

func usual(ctx context.Context, h *household) error {
	if err := yesterday(ctx, h); err != nil {
		return err
	}
	h.clock.set(h.start)
	return h.read(ctx)
}

// oneAccount is usual without the pocket. The top-ups then come from outside, so the budget is set by hand.
func oneAccount(ctx context.Context, h *household) error {
	if err := h.sinceYesterday(ctx, devbank.First().Alone(), devbank.Later().Alone()); err != nil {
		return err
	}
	byHand := model.BudgetInput{Amount: 365_00, Rhythm: model.Rhythm{Every: model.Weekly, Day: 5}}
	if err := h.reader.ChangeBudgets(ctx, model.BudgetEdit{Op: model.BudgetOpChange, Input: byHand}); err != nil {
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
	return h.reader.Count(ctx, model.CountChoice{Accounts: []string{devbank.Main}, Confirmed: []string{devbank.Main}}, visitor)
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
	// Past the pull gap from the last read, which a slow seeding can leave well after the start.
	h.clock.set(h.clock.now().Add(time.Minute + time.Second))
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
		return inTurn(ctx, h.moveIn, h.approveSample, h.countEveryday, h.weekly(250_00), h.settle)
	}
}

// noBalance is a household at Sample Savings alone, whose entries are read and whose balance the bank
// does not give, so that nothing can be added up yet.
func noBalance(ctx context.Context, h *household) error {
	h.noBalances.Store(true)
	h.bank.Serve(devbank.Plain("EUR").At(h.start))
	return inTurn(ctx, h.moveIn, h.approveSample, h.countEveryday, h.settle)
}

// noHistory is a household at Sample Savings alone, which refuses to give all of an account's history.
func noHistory(ctx context.Context, h *household) error {
	h.bank.RefuseHistory(devbank.Sample)
	return plain("EUR")(ctx, h)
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
	return inTurn(ctx, h.alone, h.approveSample, h.countEveryday, h.weekly(170_00), h.settle)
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

// topUpToday has the week's top-up arrive on the day the state opens, so the row is marked as the budget's own.
// The sample ledger tops up four days before its last day, so it is placed four days on and cut at the end of today.
func topUpToday(ctx context.Context, h *household) error {
	y, m, d := h.start.In(devbank.Zone).Date()
	endOfToday := time.Date(y, m, d, 23, 59, 0, 0, devbank.Zone)
	return h.connect(ctx, h.start, devbank.First().At(h.start.AddDate(0, 0, 4)).Until(endOfToday))
}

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

// insights is thirteen weeks of purchases at many merchants, most of them more than once, with refunds, days
// with nothing spent, weeks over their budget and the latest weeks under it.
func insights() devbank.Ledger {
	return devbank.First().
		Again(inPounds, in2027(time.April, 20, 19, 30), sameAmount).
		Again(inPounds, in2027(time.May, 2, 13, 10), 18_90)
}

func earlierWeeks() devbank.Ledger {
	return devbank.First().
		Again(furniture, in2027(time.April, 17, 11, 0), sameAmount).
		Without(in2027(time.April, 9, 8, 0), in2027(time.April, 16, 0, 30)).
		Without(in2027(time.April, 2, 0, 0), in2027(time.April, 2, 16, 0)).
		Again(furniture, in2027(time.March, 27, 11, 0), 89_47)
}

// monthsOf is the household of eight months of spending, without the sample bank's own purchases.
func monthsOf() devbank.Ledger { return devbank.First().Quiet().WithMonths() }

// fileCafes remembers both cafes, which the bank gives no category for, under Eating out. It comes before the first
// read, as the purchases take the category their merchant has when they arrive.
func fileCafes(ctx context.Context, h *household) error {
	eating := model.CategoryEatingOut
	for _, cafe := range []string{"Station Cafe", "Pier Cafe"} {
		if err := h.store.SetMerchantCategory(ctx, model.MerchantKey(cafe), &eating); err != nil {
			return err
		}
	}
	return nil
}

// newest gives the id of the latest purchase at the merchant, by the card when it is not empty.
func newest(ctx context.Context, h *household, merchant, card string) (string, error) {
	l, err := h.store.Ledger(ctx)
	if err != nil {
		return "", err
	}
	var id string
	var latest model.Date
	for _, e := range l.Entries {
		if model.MerchantOf(e, l.Accounts) == merchant && !e.Credit && (card == "" || e.Card.Last4 == card) && e.Day() >= latest {
			id, latest = e.ID(), e.Day()
		}
	}
	if id == "" {
		return "", errors.New("no purchase at " + merchant)
	}
	return id, nil
}

// regularPayments has the gym, StreamBox, the phone plan, a magazine that stopped and a library, which is left out.
func regularPayments(ctx context.Context, h *household) error {
	if err := now(monthsOf)(ctx, h); err != nil {
		return err
	}
	admin, err := h.store.PersonByEmail(ctx, alex)
	if err != nil {
		return err
	}
	page, err := h.view.Regular(ctx, admin)
	if err != nil {
		return err
	}
	for _, group := range [][]model.RegularPayment{page.Coming, page.Later, page.Stopped} {
		for _, p := range group {
			if p.Name == "Lantern Library" {
				return h.store.SetLeftOut(ctx, p.Stream, true)
			}
		}
	}
	return errors.New("the library is not a regular payment")
}

// limits has eating out at 98 of 120 a month, groceries at 100.50 of 300 a month and fuel at 52 of 40 a week,
// all spent today so that the figures hold on any day.
func limits(ctx context.Context, h *household) error {
	if err := now(func() devbank.Ledger { return devbank.First().Quiet().Limited() })(ctx, h); err != nil {
		return err
	}
	for _, l := range []model.CategoryLimit{
		{Category: model.CategoryEatingOut, Amount: 120_00, Every: model.LimitMonth},
		{Category: model.CategoryGroceries, Amount: 300_00, Every: model.LimitMonth},
		{Category: model.CategoryTransport, Amount: 40_00, Every: model.LimitWeek},
	} {
		if err := h.store.SetLimit(ctx, l); err != nil {
			return err
		}
	}
	return nil
}

// trends has eight months of purchases under their categories, one week of them over its budget.
func trends(ctx context.Context, h *household) error {
	if err := fileCafes(ctx, h); err != nil {
		return err
	}
	return now(monthsOf)(ctx, h)
}

// searchable has purchases of two people over months, and a note on a few.
func searchable(ctx context.Context, h *household) error {
	if err := trends(ctx, h); err != nil {
		return err
	}
	for _, n := range []struct{ merchant, card, text string }{
		{"Harbour Deli", devbank.AlexCard, "Picnic lunch for the weekend away"},
		{"Harbour Deli", devbank.SamCard, "Cheese for Alex's birthday"},
		{"Station Cafe", "", "Coffee with the landlord"},
	} {
		id, err := newest(ctx, h, n.merchant, n.card)
		if err != nil {
			return err
		}
		if err := h.store.SetNote(ctx, id, n.text); err != nil {
			return err
		}
	}
	return nil
}

// categoryRules has three rules. The first puts every cafe under Eating out and was applied to the past ones, except
// a coffee a person filed under Groceries and Pier Cafe, which the bank has read since and whose merchant is
// remembered under Entertainment.
func categoryRules(ctx context.Context, h *household) error {
	// Remembered before the first read, so that its purchases follow it.
	entertainment := model.CategoryEntertainment
	if err := h.store.SetMerchantCategory(ctx, model.MerchantKey("Pier Cafe"), &entertainment); err != nil {
		return err
	}
	if err := now(monthsOf)(ctx, h); err != nil {
		return err
	}
	coffee, err := newest(ctx, h, "Station Cafe", "")
	if err != nil {
		return err
	}
	if err := h.store.SetPurchaseCategory(ctx, coffee, model.CategoryGroceries); err != nil {
		return err
	}
	cafe, err := h.store.CreateRule(ctx, model.CategoryRule{
		Contains: "cafe", Band: model.BandAny, Category: model.CategoryEatingOut, Past: true,
	})
	if err != nil {
		return err
	}
	l, err := h.store.Ledger(ctx)
	if err != nil {
		return err
	}
	var past []string
	for _, e := range l.Entries {
		if model.MerchantOf(e, l.Accounts) == "Station Cafe" {
			past = append(past, e.ID())
		}
	}
	if _, err := h.store.ApplyRule(ctx, cafe.ID, past); err != nil {
		return err
	}
	fuel, deli := model.Cents(40_00), model.Cents(10_00)
	for _, r := range []model.CategoryRule{
		{Contains: "fuel", Band: model.BandOver, Amount: &fuel, Category: model.CategoryTransport},
		{Contains: "deli", Band: model.BandUnder, Amount: &deli, Category: model.CategoryEatingOut},
	} {
		if _, err := h.store.CreateRule(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

// alerts has Alex's phone take the first four kinds of alert. Nothing is ever sent from here.
func alerts(ctx context.Context, h *household) error {
	if err := now(devbank.First)(ctx, h); err != nil {
		return err
	}
	admin, err := h.store.PersonByEmail(ctx, alex)
	if err != nil {
		return err
	}
	return h.store.SavePushDevice(ctx, model.PushDevice{
		Person: admin.ID, Endpoint: "https://fcm.googleapis.com/fcm/send/dev-sample",
		P256dh: "dev-sample-p256dh-key", Auth: "dev-sample-auth", Kinds: model.DefaultAlertKinds, ServerKey: "dev-sample-server-key",
	})
}
