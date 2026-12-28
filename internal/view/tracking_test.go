package view

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

// Tuesday 4 May 2027, in a week from Monday 3 May.
const tuesday = "2027-05-04T11:30:00Z"

func (h *home) weekly(amount model.Cents) {
	h.t.Helper()
	edit := model.BudgetEdit{Op: model.BudgetOpChange, Input: model.BudgetInput{Amount: amount, Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}
	h.must(h.store.ChangeBudgets(h.t.Context(), func(l model.Ledger) (model.BudgetPlan, error) {
		return rules.New(l, h.here()).Plan(edit)
	}))
}

func (h *home) trackFrom(day model.Date) {
	h.t.Helper()
	h.must(h.store.UpdateInstallation(h.t.Context(), func(i *model.Installation) { i.TrackFrom = day }))
}

func (h *home) currency(p model.Person, code string) {
	h.t.Helper()
	h.must(h.store.ChangePerson(h.t.Context(), p.ID, model.PersonChange{Currency: &code}))
}

func named(e model.Entry, shop string) model.Entry {
	e.Creditor.Name = shop
	return e
}

// tracked has a purchase before the start of its second week and two before the start, one of them from a card
// that was used before it only.
func tracked(t *testing.T) *home {
	t.Helper()
	h, _ := oneAccount(t, tuesday, 100000,
		named(bought("2027-05-03", "1111", 2000), "Corner Grocer"),
		named(bought("2027-05-01", "1111", 900), "Harbour Bakery"),
		named(bought("2027-04-28", "1111", 1500), "Old Mill"),
		named(bought("2027-04-20", "3333", 700), "Long Ago Cafe"),
	)
	h.weekly(40000)
	h.trackFrom("2027-04-30")
	return h
}

func TestNothingBeforeTheTrackingStartShowsAnywhere(t *testing.T) {
	t.Parallel()
	h := tracked(t)
	before := h.period(h.alex, 0).Period.Now
	hidden := map[string]bool{"Old Mill": true, "Long Ago Cafe": true}
	for ago := range 2 {
		for _, d := range h.period(h.alex, ago).Period.Days {
			for _, p := range d.Purchases {
				if hidden[p.Name] {
					t.Errorf("%s is %d periods back", p.Name, ago)
				}
			}
		}
	}
	list := h.purchases(h.alex)
	if len(list.Purchases) != 2 || list.TrackFrom != "2027-04-30" || list.Since != "2027-04-30" {
		t.Errorf("the list holds %d purchases, tracked from %q, since %q", len(list.Purchases), list.TrackFrom, list.Since)
	}
	page := h.period(h.alex, 1)
	if page.Oldest != 1 || !page.Limited || page.TrackFrom != "2027-04-30" || page.Period.First != "2027-04-30" {
		t.Errorf("oldest %d limited %v from %q, begins %s", page.Oldest, page.Limited, page.TrackFrom, page.Period.First)
	}
	settings, err := h.Settings(t.Context())
	h.must(err)
	if len(settings.OlderWays) != 1 || settings.OlderWays[0].Last4 != "3333" || settings.OlderWays[0].Person == 0 || settings.TrackFrom != "2027-04-30" {
		t.Errorf("older ways %d from %q, want the card used only before the start listed", len(settings.OlderWays), settings.TrackFrom)
	}
	for _, w := range settings.Ways {
		if w.Last4 == "3333" {
			t.Errorf("a card used only before the start is listed: %+v", w)
		}
	}
	// What is gone comes back with the start, and the balance was never touched.
	h.trackFrom("")
	if got := h.period(h.alex, 0).Period.Now; asJSON(t, got) != asJSON(t, before) {
		t.Errorf("the balance moved: %+v, was %+v", got, before)
	}
	if n := len(h.purchases(h.alex).Purchases); n != 4 {
		t.Errorf("%d purchases after the start was removed, want 4", n)
	}
	if got, _ := h.Settings(t.Context()); len(got.OlderWays) != 0 {
		t.Errorf("%d older ways without a start", len(got.OlderWays))
	}
}

func TestGoingBackPastTheTrackingStartIsRefusedAndNamesIt(t *testing.T) {
	t.Parallel()
	h := tracked(t)
	var untracked *model.NotTrackedError
	if _, err := h.Period(t.Context(), h.alex, 2); !errors.As(err, &untracked) || untracked.From != "2027-04-30" || !errors.Is(err, model.ErrOutOfReach) {
		t.Errorf("two weeks back: %v", err)
	}
	// Sam looks back a month, which reaches past the start: the start is what stops him.
	if _, err := h.Period(t.Context(), h.sam, 2); !errors.As(err, &untracked) {
		t.Errorf("Sam, two weeks back: %v", err)
	}
	// A look-back of the current period alone stops sooner, and says so.
	h.limit(h.sam, model.LookBackPeriod)
	_, err := h.Period(t.Context(), h.sam, 1)
	h.refused("2027-05-03", err)
	if errors.As(err, &untracked) {
		t.Error("the look-back was taken for the start")
	}
	one := h.purchases(h.alex).Purchases[0]
	if _, err := h.Purchase(t.Context(), h.alex, one.ID); err != nil {
		t.Fatal(err)
	}
}

func TestAHiddenPurchaseAndOneThatNeverWasAreRefusedAlike(t *testing.T) {
	t.Parallel()
	h := tracked(t)
	h.trackFrom("")
	var old model.Purchase
	for _, p := range h.purchases(h.alex).Purchases {
		if p.Name == "Old Mill" {
			old = p
		}
	}
	h.trackFrom("2027-04-30")
	// Not the account's owner, who opens all of it.
	_, a := h.Purchase(t.Context(), h.sam, old.ID)
	_, b := h.Purchase(t.Context(), h.sam, "no such purchase")
	var untracked *model.NotTrackedError
	if !errors.As(a, &untracked) || a.Error() != b.Error() {
		t.Errorf("a hidden purchase gives %v, none at all %v", a, b)
	}
}

func TestACardUsedBeforeTheStartIsToldApartFromOneNeverUsed(t *testing.T) {
	t.Parallel()
	h := tracked(t)
	// Sam's 2222 was given by its digits and never used; card 3333 belongs to Alex and was used before the start only.
	profile, err := h.Profile(t.Context(), h.alex)
	h.must(err)
	var last4 []string
	for _, w := range profile.Ways {
		if w.Kind == model.WayCard {
			last4 = append(last4, w.Last4)
		}
	}
	if !slices.Equal(last4, []string{"1111", "2222"}) {
		t.Errorf("cards listed %v, want 1111 used since the start and 2222 never used", last4)
	}
	one := profile.Ways[0]
	if one.LastUsed != "2027-05-03" || one.LastShop != "Corner Grocer" || !slices.Equal(one.Shops, []string{"Corner Grocer", "Harbour Bakery"}) {
		t.Errorf("1111 last used %s at %q, shops %v", one.LastUsed, one.LastShop, one.Shops)
	}
	if never := profile.Ways[1]; never.LastUsed != "" || never.LastShop != "" || never.Shops == nil {
		t.Errorf("a card never used: %+v", never)
	}
}

func TestAMemberSeesOnlyTheirOwnCards(t *testing.T) {
	t.Parallel()
	h := tracked(t)
	profile, err := h.Profile(t.Context(), h.sam)
	h.must(err)
	if len(profile.Ways) != 1 || profile.Ways[0].Last4 != "2222" || len(profile.People) != 1 {
		t.Errorf("Sam sees %+v of %d people", profile.Ways, len(profile.People))
	}
}

func TestPreviewsChangeNothingAndCountWhatTheyWouldDo(t *testing.T) {
	t.Parallel()
	h := tracked(t)
	got, err := h.PreviewTracking(t.Context(), model.TrackingChange{From: "2027-05-02"})
	if err != nil || got.Hidden != 3 {
		t.Errorf("hiding all before 2 May: %+v, %v; want 3", got, err)
	}
	if got, _ := h.PreviewTracking(t.Context(), model.TrackingChange{}); got.Hidden != 0 {
		t.Errorf("tracking everything hides %d", got.Hidden)
	}
	if _, err := h.PreviewTracking(t.Context(), model.TrackingChange{From: "2027-05-05"}); !errors.Is(err, model.ErrFuture) {
		t.Errorf("a day after today: %v", err)
	}
	// The same budget again on another first day changes nothing before it.
	out, err := h.PreviewBudgets(t.Context(), model.BudgetEdit{Op: model.BudgetOpAdd,
		Input: model.BudgetInput{First: "2027-06-07", Amount: 50000, Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}})
	if err != nil || out.Changes != 0 || out.Span != nil {
		t.Errorf("a budget that begins later: %+v, %v", out, err)
	}
	if _, err := h.PreviewBudgets(t.Context(), model.BudgetEdit{Op: model.BudgetOpRemove, Was: "2027-01-01"}); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("removing a budget that is none: %v", err)
	}
	if n := len(h.purchases(h.alex).Purchases); n != 2 {
		t.Errorf("a preview changed what is stored: %d purchases", n)
	}
}

func TestSettingsListsTheBudgetsAndEachPersonsCurrency(t *testing.T) {
	t.Parallel()
	h := tracked(t)
	h.currency(h.sam, "KZT")
	s, err := h.Settings(t.Context())
	h.must(err)
	if len(s.Budgets.Entries) != 1 || s.Budgets.Current == nil || s.Budgets.Current.Phase != model.BudgetNow {
		t.Errorf("budgets %+v", s.Budgets)
	}
	if s.Budgets.Entries[0].Amount == nil || *s.Budgets.Entries[0].Amount != 40000 || s.Budgets.Entries[0].Currency.Code != "EUR" {
		t.Errorf("settings stays in the account's currency: %+v", s.Budgets.Entries[0])
	}
	if s.People[1].Currency != "KZT" {
		t.Errorf("Sam's currency in settings is %q", s.People[1].Currency)
	}
}

func TestSetupAsksWhereToTrackFromAndGivesTodayAndTheOldestEntry(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-03-02", "1111", 500))
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.SetUp = false }))
	got, err := h.Setup(t.Context())
	h.must(err)
	if got.Step != model.SetupTracking || got.Today != "2027-05-04" || got.Earliest != "2027-03-02" {
		t.Errorf("step %q today %q earliest %q", got.Step, got.Today, got.Earliest)
	}
}

// Rates

// fakeRates gives tenge per euro by day, the last on or before the day asked.
type fakeRates map[model.Date]float64

func (f fakeRates) Wake() {}

func (f fakeRates) Rate(_ context.Context, from, to string, day model.Date) (model.Rate, error) {
	if from != "EUR" || to != "KZT" {
		return model.Rate{}, model.ErrNoRate
	}
	var best model.Date
	for d := range f {
		if d <= day && d > best {
			best = d
		}
	}
	if best == "" {
		return model.Rate{}, model.ErrNoRate
	}
	return model.Rate{Value: f[best], Day: best}, nil
}

func (h *home) with(f model.Rates) {
	h.View = New(h.store, func() time.Time { return h.now }, WithFX(f))
}

// translated is Sam's household: 308.40 spent on Monday, 99 cents the week before, a budget of 400 a week.
func translated(t *testing.T, f model.Rates) *home {
	t.Helper()
	h, _ := oneAccount(t, tuesday, 100000,
		bought("2027-05-03", "2222", 30840),
		bought("2027-04-26", "2222", 99),
	)
	h.weekly(40000)
	h.currency(h.sam, "KZT")
	h.with(f)
	return h
}

func TestAPersonWhoChoseTengeSeesEveryAmountInTengeAndOthersDoNot(t *testing.T) {
	t.Parallel()
	h := translated(t, fakeRates{"2027-04-01": 480, "2027-05-02": 500, "2027-05-04": 503})
	page := h.period(h.sam, 0)
	p := page.Period
	if page.Currency != (model.Currency{Code: "KZT"}) || page.Rate == nil || page.Rate.Rate != 503 || page.Rate.Day != "" {
		t.Fatalf("currency %+v rate %+v", page.Currency, page.Rate)
	}
	if page.Rate.From.Code != "EUR" || page.Rate.To.Code != "KZT" || page.InAccount != nil {
		t.Errorf("rate %+v, in account %v", page.Rate, page.InAccount)
	}
	buy := p.Days[0].Purchases[0]
	if buy.Amount != 155125 || buy.Paid == nil || *buy.Paid != 30840 || buy.Rate != nil || buy.Original != nil && buy.Original.Currency == "" {
		t.Errorf("the purchase is %+v, paid %v", buy.Amount, buy.Paid)
	}
	if *p.Budget != 201200 || p.Spent != 155125 || p.Days[0].Total != 155125 || p.Now.Balance != 503000 {
		t.Errorf("budget %d spent %d day %d balance %d", *p.Budget, p.Spent, p.Days[0].Total, p.Now.Balance)
	}
	alex := h.period(h.alex, 0)
	if alex.Currency.Code != "EUR" || alex.Rate != nil || alex.Period.Spent != 30840 || alex.Period.Days[0].Purchases[0].Paid != nil {
		t.Errorf("Alex's page changed with Sam's choice: %+v", alex.Currency)
	}
}

func TestAnAmountIsTranslatedOnItsOwnAndRoundedAwayFromZero(t *testing.T) {
	t.Parallel()
	c := conv{mul: big.NewRat(1, 2)}
	for _, tc := range []struct{ in, want model.Cents }{{1, 1}, {-1, -1}, {3, 2}, {-3, -2}, {2, 1}, {0, 0}} {
		if got := c.cents(tc.in); got != tc.want {
			t.Errorf("%d comes to %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestAFinishedPeriodKeepsTheRateOfItsLastDay(t *testing.T) {
	t.Parallel()
	h := translated(t, fakeRates{"2027-04-20": 480, "2027-05-02": 500, "2027-05-04": 503})
	page := h.period(h.sam, 1)
	if page.Rate.Rate != 500 || page.Period.Last != "2027-05-02" {
		t.Errorf("last week at %+v, ends %s", page.Rate, page.Period.Last)
	}
	// 99 cents at 500 tenge to the euro is 495 tenge.
	if got := page.Period.Days[0].Purchases[0].Amount; got != 495 {
		t.Errorf("a purchase of last week is %d, want 495", got)
	}
	list, err := h.Purchases(t.Context(), h.sam, "", "")
	h.must(err)
	if list.Currency.Code != "KZT" || list.Purchases[0].Amount != 155125 || list.Purchases[0].Rate.Rate != 503 ||
		list.Purchases[1].Amount != 495 || list.Purchases[1].Rate.Rate != 500 {
		t.Errorf("each purchase is at its own period's rate: %+v", list.Purchases)
	}
}

func TestARateOlderThanThreeDaysNamesItsDay(t *testing.T) {
	t.Parallel()
	for day, want := range map[model.Date]model.Date{"2027-05-01": "", "2027-04-30": "2027-04-30"} {
		h := translated(t, fakeRates{day: 500})
		page := h.period(h.sam, 0)
		if page.Rate.Day != want || page.Rate.Rate != 500 {
			t.Errorf("a rate from %s is shown as %+v", day, page.Rate)
		}
	}
}

func TestWithNoRateTheAmountsStayAndThePageSaysWhy(t *testing.T) {
	t.Parallel()
	for name, f := range map[string]model.Rates{"none known": fakeRates{}, "no source at all": nil} {
		h := translated(t, f)
		page := h.period(h.sam, 0)
		if page.Currency.Code != "EUR" || page.Rate == nil || page.Rate.Why != model.RateNone || page.Rate.To.Code != "KZT" ||
			page.Period.Spent != 30840 || page.Period.Days[0].Purchases[0].Paid != nil {
			t.Errorf("%s: %+v", name, page.Rate)
		}
		list, err := h.Purchases(t.Context(), h.sam, "", "")
		h.must(err)
		if list.Currency.Code != "EUR" || list.Purchases[0].Amount != 30840 || list.Purchases[0].Rate.Why != model.RateNone {
			t.Errorf("%s: %+v", name, list.Purchases[0])
		}
		profile, err := h.Profile(t.Context(), h.sam)
		h.must(err)
		if profile.Rate == nil || profile.Rate.Why != model.RateNone {
			t.Errorf("%s: profile %+v", name, profile.Rate)
		}
	}
}

func TestOneMissingRateKeepsAWholeListInTheAccountsCurrency(t *testing.T) {
	t.Parallel()
	h := translated(t, fakeRates{"2027-05-03": 503}) // nothing for last week's last day, 2 May
	list, err := h.Purchases(t.Context(), h.sam, "", "")
	h.must(err)
	if list.Currency.Code != "EUR" || list.Purchases[0].Amount != 30840 || list.Purchases[1].Amount != 99 {
		t.Errorf("a list with one period unrated is mixed: %+v", list.Purchases)
	}
}

func TestAPersonWhoseCurrencyIsTheAccountsIsLeftAlone(t *testing.T) {
	t.Parallel()
	h := translated(t, fakeRates{"2027-05-04": 503})
	h.currency(h.sam, "EUR")
	same, other := h.period(h.sam, 0), h.period(h.alex, 0)
	same.Me, same.Limited = other.Me, other.Limited // Sam has a look-back and Alex none
	if a, b := asJSON(t, same), asJSON(t, other); a != b {
		t.Errorf("Sam, in the account's own currency, sees another page:\n%s\n%s", a, b)
	}
	profile, err := h.Profile(t.Context(), h.sam)
	h.must(err)
	if profile.Rate != nil || profile.AccountCurrency.Code != "EUR" {
		t.Errorf("profile %+v %+v", profile.Rate, profile.AccountCurrency)
	}
}

func TestClaudesPageHoldsBothAmountsAndThePageDoesNot(t *testing.T) {
	t.Parallel()
	h := translated(t, fakeRates{"2027-05-04": 503})
	both, err := h.PeriodBoth(t.Context(), h.sam, 0)
	h.must(err)
	if both.InAccount == nil || both.InAccount.Spent != 30840 || both.InAccount.Now.Balance != 100000 || both.Period.Spent != 155125 {
		t.Errorf("both: %+v / %+v", both.Period, both.InAccount)
	}
	plain, _ := h.PeriodBoth(t.Context(), h.alex, 0)
	if plain.InAccount != nil {
		t.Error("a person who chose nothing has amounts twice")
	}
	profile, err := h.Profile(t.Context(), h.sam)
	h.must(err)
	if profile.Rate == nil || profile.Rate.Rate != 503 || profile.AccountCurrency.Code != "EUR" {
		t.Errorf("profile %+v", profile.Rate)
	}
}

func TestPaceIsNotWorkedOutFromTranslatedFigures(t *testing.T) {
	t.Parallel()
	h := translated(t, fakeRates{"2027-05-04": 503})
	sam, alex := h.period(h.sam, 0).Period.Now, h.period(h.alex, 0).Period.Now
	if sam.Pace == nil || sam.Pace.Kind != alex.Pace.Kind || sam.Pace.Amount != (conv{mul: big.NewRat(503, 100)}).cents(alex.Pace.Amount) {
		t.Errorf("Sam's pace %+v, Alex's %+v", sam.Pace, alex.Pace)
	}
}

// moneyBack is a refund to the card, named after the shop.
func moneyBack(day model.Date, card string, amount model.Cents) model.Entry {
	e := bought(day, card, amount)
	e.Credit, e.Creditor, e.Debtor = true, model.Party{}, model.Party{Name: "Corner Grocer"}
	return e
}

func TestEveryFigureOfAnOverspentWeekAndOfMoneyBackIsTranslatedOnItsOwn(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000,
		bought("2027-05-03", "2222", 30840),
		bought("2027-04-27", "2222", 50000),
		moneyBack("2027-04-28", "2222", 1000),
	)
	h.weekly(40000)
	h.currency(h.sam, "KZT")
	h.with(fakeRates{"2027-05-02": 500, "2027-05-04": 503})

	last := h.period(h.sam, 1).Period
	if last.Spent != 245000 || last.LeftOver == nil || *last.LeftOver != -45000 || *last.Budget != 200000 {
		t.Errorf("last week: spent %d, left over %v, budget %v; want 245000, -45000, 200000", last.Spent, last.LeftOver, last.Budget)
	}
	if len(last.Days) != 2 || last.Days[0].Total != -5000 || last.Days[1].Total != 250000 || last.Days[0].Purchases[0].Amount != -5000 {
		t.Errorf("days %+v", last.Days)
	}
	if got := *h.period(h.sam, 1).Period.LeftOver; got != -45000 {
		t.Errorf("an overspent week is %d", got)
	}
	now := h.period(h.sam, 0).Period.Now
	if now.Balance != 503000 || now.BudgetLeft != 46075 || now.Extra != 456925 {
		t.Errorf("balance %d, budget left %d, extra %d; want 503000, 46075, 456925", now.Balance, now.BudgetLeft, now.Extra)
	}
}

func TestAMembersCardUsedOnlyBeforeTheStartIsLeftOutAndCounted(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000,
		bought("2027-05-03", "1111", 2000),
		bought("2027-04-20", "2222", 700),
	)
	h.trackFrom("2027-04-30")
	h.limit(h.sam, model.LookBackEverything) // with a limit it would tell of the purchase, so it is listed as unused
	profile, err := h.Profile(t.Context(), h.sam)
	h.must(err)
	if len(profile.Ways) != 0 {
		t.Errorf("Sam is shown %+v, a card used only before the start", profile.Ways)
	}
	settings, err := h.Settings(t.Context())
	h.must(err)
	if len(settings.OlderWays) != 1 {
		t.Errorf("%d older ways, want Sam's card counted", len(settings.OlderWays))
	}
	for _, w := range settings.Ways {
		if w.Last4 == "2222" {
			t.Errorf("listed as %+v", w)
		}
	}
}

// Not parallel: it counts allocations.
func TestATrackingStartDoesNotHaveTheFiguresWorkedOutTwice(t *testing.T) {
	var entries []model.Entry
	for i := range 600 {
		e := bought(model.Date("2027-04-01").AddDays(i%30), "1111", model.Cents(100+i))
		e.Exchange = &model.Exchange{Currency: "EUR", Rate: "0.850847"}
		entries = append(entries, e)
	}
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	// Naming the currency of each purchase is the costly part of working the figures out.
	for i := range 40 {
		h.must(h.store.SaveRates(t.Context(), model.DayRates{Day: model.Date("2027-03-30").AddDays(i), PerUnit: map[string]float64{"EUR": 502, "USD": 469, "GBP": 590}}, false))
	}
	look := func() float64 {
		return testing.AllocsPerRun(3, func() {
			_, err := h.look(t.Context(), h.alex)
			h.must(err)
		})
	}
	whole := look()
	h.trackFrom("2027-04-30")
	hidden := look()
	if hidden > whole*1.15 {
		t.Errorf("%.0f allocations with a start that hides purchases, %.0f without", hidden, whole)
	}
}
