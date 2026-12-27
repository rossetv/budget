package view

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

// goalHome is savingHome with the saving of each period that has begun recorded: €830 is Extra, today is
// Tuesday 4 May 2027 and next week starts on the 10th.
func goalHome(t *testing.T, earlier ...model.Entry) *home {
	t.Helper()
	h := savingHome(t, append(earlier, bought("2027-05-03", "1111", 3000))...)
	h.store.SetClock(func() time.Time { return h.now })
	h.store.SettleGoalsWith(func(_ time.Time, l model.Ledger, g model.GoalLedger) model.GoalWrites {
		return rules.NewWithGoals(l, h.now, nil, g).Due()
	})
	return h
}

func thing(name string, price model.Cents) model.NewGoal {
	return model.NewGoal{GoalDetails: model.GoalDetails{Name: name, Price: price}}
}

// AddGoal and MoveGoalMoney send a token of their own where a test gives none.
func (h *home) AddGoal(ctx context.Context, p model.Person, g model.NewGoal) (model.GoalChange, error) {
	g.Token = cmp.Or(g.Token, rand.Text())
	return h.View.AddGoal(ctx, p, g)
}

func (h *home) MoveGoalMoney(ctx context.Context, p model.Person, id int64, in model.GoalMoneyInput) (model.GoalChange, error) {
	in.Token = cmp.Or(in.Token, rand.Text())
	return h.View.MoveGoalMoney(ctx, p, id, in)
}

func (h *home) add(p model.Person, g model.NewGoal) model.GoalRow {
	h.t.Helper()
	c, err := h.AddGoal(h.t.Context(), p, g)
	h.must(err)
	return *c.After
}

func (h *home) goals(p model.Person) model.GoalsPage {
	h.t.Helper()
	page, err := h.Goals(h.t.Context(), p)
	h.must(err)
	return page
}

func (h *home) move(p model.Person, id int64, kind model.GoalMoneyKind, amount model.Cents) model.GoalChange {
	h.t.Helper()
	c, err := h.MoveGoalMoney(h.t.Context(), p, id, model.GoalMoneyInput{Kind: kind, Amount: amount})
	h.must(err)
	return c
}

func (h *home) saving(p model.Person, id int64, in model.GoalSavingInput) model.GoalRow {
	h.t.Helper()
	c, err := h.SetGoalSaving(h.t.Context(), p, id, in)
	h.must(err)
	return *c.After
}

func refusedField(t *testing.T, err error, field string) {
	t.Helper()
	var bad *model.FieldError
	if !errors.As(err, &bad) || bad.Field != field {
		t.Errorf("got %v, want %s refused", err, field)
	}
}

func TestGoalsAGoalForAMemberWhoIsNotTheAdmin(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	ctx := t.Context()
	added := h.add(h.alex, thing("Canoe", 52000))
	id := added.ID

	edit := model.GoalEdit{Was: added.GoalDetails, GoalDetails: added.GoalDetails}
	edit.Name, edit.Owners = "Red canoe", []int64{h.sam.ID, h.alex.ID}
	changed, err := h.ChangeGoal(ctx, h.sam, id, edit)
	h.must(err)
	if changed.Before.Name != "Canoe" || changed.After.Name != "Red canoe" || len(changed.After.Owners) != 2 {
		t.Errorf("before %+v, after %+v", changed.Before.GoalDetails, changed.After.GoalDetails)
	}
	amount, yes, no := model.Cents(2000), true, false
	if row := h.saving(h.sam, id, model.GoalSavingInput{Amount: &amount}); row.Saving != 2000 || row.Saved != 0 {
		t.Errorf("saving %+v", row)
	}
	if row := h.saving(h.sam, id, model.GoalSavingInput{Paused: &yes}); row.Saving != 0 || row.Resume != 2000 || row.State != model.GoalPaused {
		t.Errorf("paused %+v", row)
	}
	if row := h.saving(h.sam, id, model.GoalSavingInput{Paused: &no}); row.Saving != 2000 || row.Resume != 0 {
		t.Errorf("resumed %+v", row)
	}
	put := h.move(h.sam, id, model.AskPutIn, 10000)
	out := h.move(h.sam, id, model.AskTakeOut, 4000)
	if put.Before.Saved != 0 || put.After.Saved != 10000 || out.After.Saved != 6000 {
		t.Errorf("saved %d, %d, %d", put.Before.Saved, put.After.Saved, out.After.Saved)
	}
	if first := out.After.History[0]; first.Kind != model.MoveTakenOut || first.Amount != -4000 || first.Person != h.sam.ID || first.Name != "Sam" {
		t.Errorf("history %+v", first)
	}
	bought, err := h.MarkGoalBought(ctx, h.sam, id, model.GoalBoughtInput{})
	h.must(err)
	if bought.After.State != model.GoalBought || bought.After.Saved != 0 || bought.After.History[0].Kind != model.MoveReleased {
		t.Errorf("bought %+v", bought.After)
	}
	_, err = h.GoalPurchases(ctx, h.sam, id)
	h.must(err)
	gone, err := h.RemoveGoal(ctx, h.sam, id, model.GoalRemoval{})
	h.must(err)
	if gone.Before == nil || gone.After != nil || len(h.goals(h.sam).Goals) != 0 {
		t.Errorf("removed %+v", gone)
	}

	stranger := model.Person{ID: 99}
	if _, err := h.Goals(ctx, stranger); !errors.Is(err, ErrNobody) {
		t.Errorf("a stranger's page: %v", err)
	}
	if _, err := h.AddGoal(ctx, stranger, thing("Canoe", 100)); !errors.Is(err, ErrNobody) {
		t.Errorf("a stranger's goal: %v", err)
	}
}

func TestGoalsANewGoalIsItsMakersAndItsCategoryIsGuessedOnlyWhenClear(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	_, err := h.store.CreateRule(t.Context(), model.CategoryRule{Contains: "kayak", Key: "kayak", Band: model.BandAny, Category: model.CategoryEntertainment})
	h.must(err)
	row := h.add(h.sam, thing("Washing machine", 52000))
	if !slices.Equal(row.Owners, []int64{h.sam.ID}) || row.Category != model.CategoryHome {
		t.Errorf("owners %v, category %d", row.Owners, row.Category)
	}
	for name, want := range map[string]int64{
		"Sea kayak":            model.CategoryEntertainment,
		"Car for the holiday":  0,
		"Carpet":               0,
		"Travel to the north":  model.CategoryTravel,
		"New headphones":       model.CategoryShopping,
		"Phone for the car":    0,
		"Something altogether": 0,
	} {
		if got := h.add(h.alex, thing(name, 100)).Category; got != want {
			t.Errorf("%s: category %d, want %d", name, got, want)
		}
	}
}

func TestGoalsWhatAGoalMayBeSaidToBe(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	ctx := t.Context()
	long := "An astonishingly long name for one canoe" // 40
	row := h.add(h.alex, thing(long, model.MaxBudget))
	for field, g := range map[string]model.NewGoal{
		"name":     thing(long+"!", 100),
		"price":    thing("Canoe", model.MaxBudget+1),
		"note":     {GoalDetails: model.GoalDetails{Name: "Canoe", Price: 100, Note: string(make([]rune, 201))}},
		"category": {GoalDetails: model.GoalDetails{Name: "Canoe", Price: 100, Category: 9999}},
		"owners":   {GoalDetails: model.GoalDetails{Name: "Canoe", Price: 100, Owners: []int64{99}}},
		"target":   {GoalDetails: model.GoalDetails{Name: "Canoe", Price: 100, Target: "2027-02-30"}},
	} {
		_, err := h.AddGoal(ctx, h.alex, g)
		refusedField(t, err, field)
	}
	_, err := h.AddGoal(ctx, h.alex, thing(" ", 100))
	refusedField(t, err, "name")
	_, err = h.AddGoal(ctx, h.alex, thing("Canoe", 0))
	refusedField(t, err, "price")

	edit := model.GoalEdit{Was: row.GoalDetails, GoalDetails: row.GoalDetails}
	edit.Owners = nil
	_, err = h.ChangeGoal(ctx, h.alex, row.ID, edit)
	refusedField(t, err, "owners")
}

func TestGoalsASecondChangeOfTheSameDetailsIsToldTheyHaveChanged(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	row := h.add(h.alex, thing("Canoe", 52000))
	first := model.GoalEdit{Was: row.GoalDetails, GoalDetails: row.GoalDetails}
	first.Price = 60000
	second := model.GoalEdit{Was: row.GoalDetails, GoalDetails: row.GoalDetails}
	second.Name = "Kayak"
	_, err := h.ChangeGoal(t.Context(), h.alex, row.ID, first)
	h.must(err)
	if _, err := h.ChangeGoal(t.Context(), h.sam, row.ID, second); !errors.Is(err, model.ErrChanged) {
		t.Errorf("the second change gave %v", err)
	}
	if got := h.goals(h.alex).Goals[0]; got.Name != "Canoe" || got.Price != 60000 {
		t.Errorf("%+v", got.GoalDetails)
	}
	// Sent again as its answer never came, the first is not told of its own change.
	_, err = h.ChangeGoal(t.Context(), h.alex, row.ID, first)
	h.must(err)
}

// A lost answer is asked for again after the budget's currency, Extra and the goal itself have changed.
func TestGoalsACopyOfASaveSucceedsAndCountsOnce(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	ctx := t.Context()
	h.with(dayRates{day: "2027-05-04"})
	g := thing("Canoe", 100000)
	g.Token, g.First, g.Currency = rand.Text(), 1000, "EUR"
	first := h.add(h.alex, g)
	// All of Extra: a copy finds none left.
	all := model.GoalMoneyInput{Kind: model.AskPutIn, Amount: 82000, Currency: "EUR", Token: rand.Text()}
	for i := range 2 {
		c, err := h.MoveGoalMoney(ctx, h.alex, first.ID, all)
		h.must(err)
		if c.After.Saved != 83000 || c.Replay != (i == 1) || c.Stored.Amount != 82000 {
			t.Errorf("saved %d, %+v", c.After.Saved, c.GoalTry)
		}
	}
	h.must(h.store.ChangePerson(ctx, h.alex.ID, model.PersonChange{Currency: new("GBP")}))
	again, err := h.AddGoal(ctx, h.alex, g)
	h.must(err)
	if again.After.ID != first.ID || !again.Replay || again.Stored.Currency.Code != "GBP" || again.Stored.Amount == 1000 {
		t.Errorf("a copy gave %+v", again.GoalTry)
	}
	if page := h.goals(h.alex); page.Extra != 0 || len(page.Goals) != 1 {
		t.Errorf("extra %d of %d goals", page.Extra, len(page.Goals))
	}
}

func TestGoalsATokenThatHoldsAnotherSaveIsRefusedWithWhatItStored(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	ctx := t.Context()
	first := thing("Lamp", 3000)
	first.Token, first.First, first.Currency = rand.Text(), 3000, "EUR"
	lamp := h.add(h.alex, first)
	tent := h.add(h.alex, thing("Tent", 90000))
	put := model.GoalMoneyInput{Kind: model.AskPutIn, Amount: 3300, Currency: "EUR", Token: rand.Text()}
	_, err := h.MoveGoalMoney(ctx, h.alex, tent.ID, put)
	h.must(err)
	before := h.goals(h.alex)

	for what, change := range map[string]func(*model.NewGoal){
		"a note":           func(g *model.NewGoal) { g.Note = "red" },
		"no name":          func(g *model.NewGoal) { g.Name = " " },
		"another currency": func(g *model.NewGoal) { g.Currency = "GBP" },
	} {
		g := first
		change(&g)
		got, err := h.AddGoal(ctx, h.alex, g)
		if !errors.Is(err, model.ErrTokenUsed) || got.Stored.Name != "Lamp" || got.Stored.Amount != 3000 || got.After.ID != lamp.ID {
			t.Errorf("added again with %s: %+v, %v", what, got.GoalTry, err)
		}
	}
	elsewhere, more := lamp.ID, put
	more.Amount = 4000
	for what, ask := range map[string]func() (model.GoalChange, error){
		"another amount": func() (model.GoalChange, error) { return h.MoveGoalMoney(ctx, h.alex, tent.ID, more) },
		"another goal":   func() (model.GoalChange, error) { return h.MoveGoalMoney(ctx, h.alex, elsewhere, put) },
	} {
		got, err := ask()
		if !errors.Is(err, model.ErrTokenUsed) || got.Stored.Amount != 3300 || got.After.ID != tent.ID || got.Before.Saved != 3300 {
			t.Errorf("put in again with %s: %+v, %v", what, got.GoalTry, err)
		}
	}
	if after := h.goals(h.alex); !reflect.DeepEqual(after, before) {
		t.Errorf("changed all the same: %+v, was %+v", after, before)
	}
}

func TestGoalsASaveNeedsATokenLongEnoughToBeNew(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	id := h.add(h.alex, thing("Canoe", 90000)).ID
	for _, token := range []string{"", "short", strings.Repeat("a", model.MaxPick+1)} {
		g := thing("Tent", 100)
		g.Token = token
		_, err := h.View.AddGoal(t.Context(), h.alex, g)
		refusedField(t, err, "token")
		_, err = h.View.MoveGoalMoney(t.Context(), h.alex, id, model.GoalMoneyInput{Kind: model.AskPutIn, Amount: 100, Token: token})
		refusedField(t, err, "token")
		_, err = h.SettleGoalToken(t.Context(), h.alex, token)
		refusedField(t, err, "token")
	}
}

func TestGoalsALeftoverTakenAndABoughtGoalAskedForAgainCountOnce(t *testing.T) {
	t.Parallel()
	h, _ := limited(t)
	ctx := t.Context()
	one, two := h.add(h.alex, thing("Canoe", 90000)), h.add(h.alex, thing("Tent", 90000))
	before := h.goals(h.alex)
	offer := before.Leftover
	if offer == nil {
		t.Fatal("no leftover is offered")
	}
	got := h.move(h.alex, one.ID, model.AskLeftover, offer.Amount)
	if got.Stored.Kind != "leftover" || got.Stored.Amount != offer.Amount {
		t.Errorf("stored %+v", got.Stored)
	}
	if _, err := h.MoveGoalMoney(ctx, h.alex, two.ID, model.GoalMoneyInput{Kind: model.AskLeftover, Amount: offer.Amount}); !errors.Is(err, model.ErrNoLeftover) {
		t.Errorf("taken again for another goal: %v", err)
	}
	was := &model.GoalBoughtWas{State: one.State}
	for range 2 {
		got, err := h.MarkGoalBought(ctx, h.alex, one.ID, model.GoalBoughtInput{Was: was})
		h.must(err)
		if released := got.After.History; len(released) != 2 || released[0].Kind != model.MoveReleased {
			t.Errorf("bought: %+v", released)
		}
	}
	if after := h.goals(h.alex); after.Saved != before.Saved || after.Extra != before.Extra {
		t.Errorf("saved %d and Extra %d, were %d and %d", after.Saved, after.Extra, before.Saved, before.Extra)
	}
}

func TestGoalsTwoPeopleCannotPutInMoreThanThereIs(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	one, two := h.add(h.alex, thing("Canoe", 90000)), h.add(h.alex, thing("Tent", 90000))
	h.move(h.alex, one.ID, model.AskPutIn, 50000)
	in := model.GoalMoneyInput{Kind: model.AskPutIn, Amount: 50000}
	if _, err := h.MoveGoalMoney(t.Context(), h.sam, two.ID, in); !errors.Is(err, model.ErrNotEnough) {
		t.Errorf("more than Extra gave %v", err)
	}
	small := h.add(h.alex, thing("Paddle", 1000))
	in.Amount = 1001
	if _, err := h.MoveGoalMoney(t.Context(), h.sam, small.ID, in); !errors.Is(err, model.ErrNotEnough) {
		t.Errorf("more than is needed gave %v", err)
	}
	g := thing("Boat", 90000)
	g.First = 33001
	if _, err := h.AddGoal(t.Context(), h.sam, g); !errors.Is(err, model.ErrNotEnough) {
		t.Errorf("buying now more than Extra gave %v", err)
	}
	g = thing("Boat", 100)
	g.First = 101
	if _, err := h.AddGoal(t.Context(), h.sam, g); !errors.Is(err, model.ErrNotEnough) {
		t.Errorf("a first amount above the price gave %v", err)
	}
}

func TestGoalsAllOfWhatIsShownCanBeGivenInAnotherCurrency(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	// Extra is €829.95, and shows a penny under that, as what the other parts leave of the balance.
	h.goal(5, 0, "2027-05-03", 5)
	h.with(dayRates{day: "2027-05-04"})
	h.currency(h.sam, "GBP")
	page := h.goals(h.sam)
	if page.Extra != 69162 {
		t.Fatalf("extra %d", page.Extra)
	}
	row := h.add(h.sam, thing("Canoe", 90000))
	if c := h.move(h.sam, row.ID, model.AskPutIn, page.Extra); c.After.Saved != 69163 || h.goals(h.alex).Extra != 0 {
		t.Errorf("saved %d", c.After.Saved)
	}
	if c := h.move(h.sam, row.ID, model.AskTakeOut, 69163); c.After.Saved != 0 {
		t.Errorf("left in it %d", c.After.Saved)
	}
	// A price in pounds, then the whole of it as shown.
	tent := h.add(h.sam, thing("Tent", 10001))
	if c := h.move(h.sam, tent.ID, model.AskPutIn, tent.Price); c.After.State != model.GoalDone {
		t.Errorf("%+v", c.After)
	}
}

func TestGoalsAmountsOfferedAreRoundInTheCurrencyShownAndWithinTheRoom(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	h.with(dayRates{day: "2027-05-04"})
	h.currency(h.sam, "GBP")
	got, err := h.SuggestGoalPlan(t.Context(), h.sam, model.GoalPlanAsk{Name: "Canoe", Price: 500000})
	h.must(err)
	if got.Currency.Code != "GBP" || len(got.Options) != 3 {
		t.Fatalf("%+v", got)
	}
	for _, o := range got.Options {
		if o.Amount%100 != 0 || o.Amount > got.Room || o.Finish == "" {
			t.Errorf("offered %+v within %d", o, got.Room)
		}
	}
	row := h.add(h.sam, thing("Tent", 500000))
	if s := row.Suggested; s == nil || s.Amount%100 != 0 || s.Amount != got.Options[1].Amount || row.Saving != 0 || row.Finish != "" {
		t.Errorf("suggested %+v for %+v", row.Suggested, row)
	}
	dated := thing("Boat", 50000)
	dated.Target = "2027-09-01"
	if s := h.add(h.sam, dated).Suggested; s == nil || s.Amount%100 != 0 || s.Finish > dated.Target {
		t.Errorf("towards a date, suggested %+v", s)
	}
}

func TestGoalsSavingStartsNextWeekAndTakesAtMostTheWholeBudget(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	g := thing("Washing machine", 52000)
	g.Saving = 2000
	row := h.add(h.alex, g)
	page := h.goals(h.alex)
	if row.Saving != 2000 || row.Finish != "2027-11-01" || row.Periods != 26 || page.First != "2027-05-10" ||
		page.NextBudget == nil || *page.NextBudget != 18000 || page.Saved != 0 || page.Saving != 2000 || *page.Budget != 20000 {
		t.Errorf("%+v, %+v", row, page)
	}
	if now := h.period(h.alex, 0).Period; *now.Budget != 20000 {
		t.Errorf("this week's budget %d", *now.Budget)
	}

	// The rest of the budget, however much is asked for, by amount or by date.
	other := h.add(h.alex, thing("Canoe", 500000))
	amount, soon := model.Cents(99999), model.Date("2027-05-11")
	if got := h.saving(h.alex, other.ID, model.GoalSavingInput{Amount: &amount}); got.Saving != 18000 {
		t.Errorf("asked for more than there is, saves %d", got.Saving)
	}
	if got := h.saving(h.alex, other.ID, model.GoalSavingInput{Target: &soon}); got.Saving != 18000 || got.Target != soon {
		t.Errorf("by a date too soon, saves %d towards %s", got.Saving, got.Target)
	}
	later := model.Date("2027-05-31")
	if got := h.saving(h.alex, row.ID, model.GoalSavingInput{Target: &later}); got.Saving != 2000 || got.Finish > "2027-11-01" {
		t.Errorf("by a date, with no room to grow: %+v", got)
	}

	yes, no := true, false
	h.saving(h.alex, row.ID, model.GoalSavingInput{Paused: &yes})
	all := model.Cents(20000)
	h.saving(h.alex, other.ID, model.GoalSavingInput{Amount: &all})
	if _, err := h.SetGoalSaving(t.Context(), h.sam, row.ID, model.GoalSavingInput{Paused: &no}); !errors.Is(err, model.ErrNoRoom) {
		t.Errorf("resuming without room gave %v", err)
	}
	third := thing("Tent", 100)
	third.Saving = 100
	if _, err := h.AddGoal(t.Context(), h.alex, third); !errors.Is(err, model.ErrNoRoom) {
		t.Errorf("adding with saving and no room gave %v", err)
	}
}

func TestGoalsSavingStartsAfterTheDaysAlreadySavedFor(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	h.goal(90000, 2500, "2027-05-03", 0)
	// The week to the 9th is saved for, so days that begin in it save nothing more.
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{
			{Budget: model.Budget{Amount: 20000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}},
			{First: "2027-05-05", Budget: model.Budget{Amount: 3000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Daily}}},
		}}, nil
	}))
	page := h.goals(h.alex)
	if page.First != "2027-05-10" || page.Then != [2]model.Date{"2027-05-11", "2027-05-12"} {
		t.Errorf("saving starts %s, then %v", page.First, page.Then)
	}
	plan, err := h.SuggestGoalPlan(t.Context(), h.alex, model.GoalPlanAsk{Name: "Kite", Price: 9000})
	h.must(err)
	if plan.First != "2027-05-10" {
		t.Errorf("a new goal would start %s", plan.First)
	}
}

func TestGoalsTheComingPeriodsOfAMonthlyBudgetToStart(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		from  model.Date
		later [2]model.Date
	}{
		{"on the last day of a shorter month", "2027-04-30", [2]model.Date{"2027-05-31", "2027-06-30"}},
		{"part way through a month", "2027-04-28", [2]model.Date{"2027-04-30", "2027-05-31"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h, _ := oneAccount(t, "2027-04-27T20:00:00Z", 100000)
			h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
				return model.BudgetPlan{Budgets: []model.BudgetItem{
					{Budget: model.Budget{Amount: 20000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}},
					{First: c.from, Budget: model.Budget{Amount: 80000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 31}}},
				}}, nil
			}))
			if page := h.goals(h.alex); page.First != c.from || page.Then != c.later {
				t.Errorf("saving starts %s, then %v", page.First, page.Then)
			}
		})
	}
}

func TestGoalsReachingThePricePausesTheSavingHoweverItIsReached(t *testing.T) {
	t.Parallel()
	// price edits the goal to cost this much.
	price := func(h *home, row model.GoalRow, to model.Cents) {
		edit := model.GoalEdit{Was: row.GoalDetails, GoalDetails: row.GoalDetails}
		edit.Price = to
		_, err := h.ChangeGoal(t.Context(), h.alex, row.ID, edit)
		h.must(err)
	}
	for name, c := range map[string]struct {
		first model.Cents
		reach func(h *home, row model.GoalRow)
	}{
		"by its first money": {30000, func(*home, model.GoalRow) {}},
		"by putting in":      {29000, func(h *home, row model.GoalRow) { h.move(h.alex, row.ID, model.AskPutIn, 1000) }},
		"by the leftover":    {29000, func(h *home, row model.GoalRow) { h.move(h.alex, row.ID, model.AskLeftover, 1000) }},
		"by a lowered price": {29000, func(h *home, row model.GoalRow) { price(h, row, 29000) }},
		"by saving":          {29000, func(h *home, _ model.GoalRow) { h.now = h.now.AddDate(0, 0, 7) }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := goalHome(t, bought("2027-04-27", "1111", 3000))
			g := thing("Canoe", 30000)
			g.Saving, g.First = 1000, c.first
			row := h.add(h.alex, g)
			c.reach(h, row)
			page := h.goals(h.alex)
			row = page.Goals[0]
			if row.State != model.GoalDone || page.Saving != 0 {
				t.Fatalf("reached: %+v, all saving %d", row, page.Saving)
			}
			price(h, row, row.Price+5000)
			if row = h.goals(h.alex).Goals[0]; row.State != model.GoalPaused || row.Saving != 0 || row.Resume != 1000 {
				t.Errorf("dearer: %+v", row)
			}
			price(h, row, row.Price-5000)
			out := h.move(h.alex, row.ID, model.AskTakeOut, 5000).After
			if out.State != model.GoalPaused || out.Resume != 1000 || h.goals(h.alex).Saving != 0 {
				t.Errorf("after taking out: %+v", out)
			}
			if again := h.saving(h.alex, row.ID, model.GoalSavingInput{Paused: new(bool)}); again.Saving != 1000 {
				t.Errorf("resumed: %+v", again)
			}
		})
	}
}

func TestGoalsAReachedGoalTakesNothingMoreAsItsPriceIsSaved(t *testing.T) {
	t.Parallel()
	h := goalHome(t, bought("2027-04-27", "1111", 18000)) // €20 were left
	h.add(h.alex, thing("Tent", 90000))
	g := thing("Canoe", 3000)
	g.First = 3000
	row := h.add(h.alex, g)
	if _, err := h.SetGoalSaving(t.Context(), h.alex, row.ID, model.GoalSavingInput{Amount: new(model.Cents(500))}); !errors.Is(err, model.ErrPriceSaved) {
		t.Errorf("a saving gave %v", err)
	}
	for _, in := range []model.GoalMoneyInput{{Kind: model.AskPutIn, Amount: 500}, {Kind: model.AskLeftover, Amount: 2000}, {Kind: model.AskLeftover, Amount: 2500}} {
		if _, err := h.MoveGoalMoney(t.Context(), h.alex, row.ID, in); !errors.Is(err, model.ErrPriceSaved) {
			t.Errorf("%s of %d gave %v", in.Kind, in.Amount, err)
		}
	}
}

// priced is an edit of the price alone, as the person was shown the goal.
func priced(row model.GoalRow, to model.Cents) model.GoalEdit {
	edit := model.GoalEdit{Was: row.GoalDetails, GoalDetails: row.GoalDetails}
	edit.Price = to
	return edit
}

func TestGoalsAPriceLoweredBelowWhatIsSavedGivesTheRestBackToExtra(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	g := thing("Canoe", 30000)
	g.First, g.Saving = 20000, 1000
	row := h.add(h.alex, g)
	before := h.goals(h.alex)
	c, err := h.ChangeGoal(t.Context(), h.alex, row.ID, priced(row, 15000))
	h.must(err)
	after := h.goals(h.alex)
	if c.Back != 5000 || c.After.State != model.GoalDone || c.After.Saved != 15000 || after.Saving != 0 {
		t.Errorf("back %d, %+v", c.Back, c.After)
	}
	if after.Extra != before.Extra+5000 || after.Extra+after.Saved != before.Extra+before.Saved {
		t.Errorf("extra %d and saved %d, before %d and %d", after.Extra, after.Saved, before.Extra, before.Saved)
	}
	if last := c.After.History[0]; last.Kind != model.MoveTakenOut || last.Amount != -5000 {
		t.Errorf("the history says %+v", last)
	}
}

func TestGoalsALowerPriceSentAgainGivesNothingMoreBack(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	g := thing("Canoe", 30000)
	g.First = 20000
	row := h.add(h.alex, g)
	edit := priced(row, 15000)
	edit.Token = rand.Text()
	for i := range 2 {
		c, err := h.ChangeGoal(t.Context(), h.alex, row.ID, edit)
		h.must(err)
		if c.Back != 5000 || c.Replay != (i == 1) || c.After.Saved != 15000 {
			t.Errorf("back %d, saved %d, %+v", c.Back, c.After.Saved, c.GoalTry)
		}
	}
	// Another who chose the same from the same page, and a retry without a token.
	edit.Token = ""
	c, err := h.ChangeGoal(t.Context(), h.sam, row.ID, edit)
	h.must(err)
	if c.Back != 0 || c.After.Saved != 15000 || h.goals(h.alex).Extra != 68000 {
		t.Errorf("back %d, saved %d", c.Back, c.After.Saved)
	}
}

func TestGoalsAPriceIsNotLoweredOnASavedAmountThatHasChanged(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	g := thing("Canoe", 30000)
	g.First = 20000
	row := h.add(h.alex, g)
	h.move(h.sam, row.ID, model.AskPutIn, 1000)
	edit := priced(row, 15000)
	edit.WasSaved = new(model.Cents(20000))
	if _, err := h.ChangeGoal(t.Context(), h.alex, row.ID, edit); !errors.Is(err, model.ErrChanged) {
		t.Errorf("lowered gave %v", err)
	}
	if got := h.goals(h.alex).Goals[0]; got.Price != 30000 || got.Saved != 21000 {
		t.Errorf("written all the same: %+v", got)
	}
	// A price that stays above what is saved gives nothing back, so what is saved does not matter.
	edit.Price = 25000
	_, err := h.ChangeGoal(t.Context(), h.alex, row.ID, edit)
	h.must(err)
}

// £1 is €1.20, so €100.05 saved shows as £83.38, itself €100.06.
func TestGoalsAPriceInAnotherCurrencyGivesBackToTheCent(t *testing.T) {
	t.Parallel()
	h := seenInPounds(t)
	g := thing("Canoe", 90000)
	g.First = 10005
	h.add(h.alex, g)
	before := h.goals(h.sam)
	row := before.Goals[0]

	c, err := h.ChangeGoal(t.Context(), h.sam, row.ID, priced(row, row.Saved))
	h.must(err)
	if c.Back != 0 || c.After.Own.Price != 10005 || c.After.Own.Saved != 10005 || c.After.State != model.GoalDone {
		t.Errorf("at what is shown as saved: back %d, %+v", c.Back, *c.After.Own)
	}

	c, err = h.ChangeGoal(t.Context(), h.sam, row.ID, priced(*c.After, 4000))
	h.must(err)
	after := h.goals(h.sam)
	// €52.05 is £43.38.
	if c.Back != 4338 || c.After.Own.Price != 4800 || c.After.Own.Saved != 4800 || after.Own.Extra != before.Own.Extra+5205 {
		t.Errorf("back %d, %+v, extra %d after %d", c.Back, *c.After.Own, after.Own.Extra, before.Own.Extra)
	}
}

// overfull gives Alex a goal that holds 20000, more than its price, as one can from before prices gave anything back.
func (h *home) overfull(price model.Cents) {
	h.t.Helper()
	h.goal(30000, 0, "2027-05-10", 20000)
	_, err := h.store.ChangeGoals(h.t.Context(), func(_ model.Ledger, g model.GoalLedger) (model.GoalWrites, error) {
		goal := g.Goals[0]
		goal.Price, goal.Owners = price, []int64{h.alex.ID}
		return model.GoalWrites{Change: []model.Goal{goal}}, nil
	})
	h.must(err)
}

func TestGoalsOnlyAChangeOfPriceGivesBackWhatAGoalHoldsOverIt(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	h.overfull(15000)
	row := h.goals(h.alex).Goals[0]
	edit := priced(row, row.Price)
	edit.Name = "Kayak"
	c, err := h.ChangeGoal(t.Context(), h.alex, row.ID, edit)
	h.must(err)
	if c.Back != 0 || c.After.Saved != 20000 {
		t.Errorf("renamed: back %d, saved %d", c.Back, c.After.Saved)
	}
	c, err = h.ChangeGoal(t.Context(), h.alex, row.ID, priced(*c.After, 18000))
	h.must(err)
	if c.Back != 2000 || c.After.Saved != 18000 {
		t.Errorf("dearer: back %d, saved %d", c.Back, c.After.Saved)
	}
}

// Today is 4 May 2027. A budget of 200 a week makes 20 the balanced amount.
func TestGoalsAGoalFarOffIsOfferedAnAmountThatBringsItWithinFiveYears(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		price  model.Cents
		target model.Date
		want   model.Cents
	}{
		"with no date, the balanced amount":                      {90000, "", 2000},
		"with a date, what meets it":                             {90000, "2028-05-04", 1800},
		"with a date already gone, the balanced amount":          {90000, "2027-04-01", 2000},
		"with a date too soon, the balanced amount":              {90000, "2027-05-20", 2000},
		"with a date over five years off, the balanced amount":   {90000, "2035-05-04", 2000},
		"where the balanced amount is too little, the least":     {900000, "", 3500},
		"where neither the date nor balanced will do, the least": {900000, "2027-12-01", 3500},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := goalHome(t)
			g := thing("Canoe", c.price)
			g.Saving = 200
			id := h.add(h.alex, g).ID
			// Stored as it is, since a date already gone is one that has passed since it was set.
			_, err := h.store.ChangeGoals(t.Context(), func(_ model.Ledger, l model.GoalLedger) (model.GoalWrites, error) {
				goal := l.Goals[0]
				goal.Target = c.target
				return model.GoalWrites{Change: []model.Goal{goal}}, nil
			})
			h.must(err)
			row := h.goals(h.alex).Goals[0]
			if row.ID != id || row.Finish <= "2032-05-04" || row.Nearer != c.want {
				t.Fatalf("finish %s, nearer %d, want %d", row.Finish, row.Nearer, c.want)
			}
			if got := h.saving(h.alex, row.ID, model.GoalSavingInput{Amount: &row.Nearer}); got.Finish > "2032-05-04" || got.Nearer != 0 {
				t.Errorf("finish %s, nearer %d", got.Finish, got.Nearer)
			}
		})
	}
	h := goalHome(t)
	if beyond := h.add(h.alex, thing("Island", 100000000)); beyond.Nearer != 0 {
		t.Errorf("nothing within room brings it back, yet %d", beyond.Nearer)
	}
}

func TestGoalsWhatAWeekJustBegunSavesIsInTheHistoryBeforeItIsRecorded(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	g := thing("Canoe", 90000)
	g.Saving, g.First = 2000, 5000
	id := h.add(h.alex, g).ID
	h.now = time.Date(2027, 5, 11, 12, 0, 0, 0, time.UTC)
	before := h.goals(h.alex).Goals[0]
	if len(before.History) != 2 || before.History[0] != (model.GoalEntry{Day: "2027-05-10", Kind: model.MoveSaved, Amount: 2000, Every: model.Weekly}) || before.Saved != 7000 {
		t.Errorf("saved %d, history %+v", before.Saved, before.History)
	}
	h.move(h.alex, id, model.AskPutIn, 100) // which records it
	all, err := h.GoalMoves(t.Context(), h.alex, id)
	h.must(err)
	if len(all.History) != 3 || !slices.Equal(all.History[1:], before.History) {
		t.Errorf("once recorded %+v, before %+v", all.History, before.History)
	}
}

func TestGoalsASavingIsToldByTheLengthOfThePeriodItCameFrom(t *testing.T) {
	t.Parallel()
	of := func(first model.Date, every model.Length, day int) model.BudgetItem {
		return model.BudgetItem{First: first, Budget: model.Budget{Amount: 20000, Currency: "EUR", Rhythm: model.Rhythm{Every: every, Day: day}}}
	}
	week := of("", model.Weekly, 1)
	for name, c := range map[string]struct {
		first, later []model.BudgetItem // later replaces first once the saving is recorded
		days         int                // from Tuesday 4 May to when the history is read
		want         []model.Length     // newest first
	}{
		"a week, its budget since made monthly from the start": {later: []model.BudgetItem{of("", model.Monthly, 1)}, days: 7, want: []model.Length{model.Weekly}},
		"a week cut to one day, then a month": {
			first: []model.BudgetItem{week, of("2027-05-11", model.Monthly, 1)},
			days:  7,
			want:  []model.Length{model.Monthly, model.Weekly},
		},
		"a day": {first: []model.BudgetItem{of("", model.Daily, 0)}, days: 1, want: []model.Length{model.Daily, model.Daily}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := goalHome(t)
			budgets := func(items []model.BudgetItem) {
				if items != nil {
					h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
						return model.BudgetPlan{Budgets: items}, nil
					}))
				}
			}
			budgets(c.first)
			h.goal(90000, 2500, "2027-05-04", 0)
			h.now = h.now.AddDate(0, 0, c.days)
			budgets(c.later)
			var got []model.Length
			for _, entry := range h.goals(h.alex).Goals[0].History {
				got = append(got, entry.Every)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("saved from periods of %q, want %q", got, c.want)
			}
		})
	}
}

// limited is a goal home where Sam sees the current week only, with a canoe that had money in it in April.
func limited(t *testing.T) (*home, int64) {
	t.Helper()
	// Last week has €170 left over.
	h := goalHome(t, bought("2027-04-27", "1111", 3000))
	h.goal(90000, 0, "2027-04-20", 5000)
	h.limit(h.sam, model.LookBackPeriod)
	return h, h.goals(h.alex).Goals[0].ID
}

func TestGoalsALookBackShortensTheHistoryAndNotWhatIsSaved(t *testing.T) {
	t.Parallel()
	h, id := limited(t)
	h.move(h.alex, id, model.AskPutIn, 100)
	all, some := h.goals(h.alex).Goals[0], h.goals(h.sam).Goals[0]
	if len(all.History) != 2 || len(some.History) != 1 || some.Saved != 5100 || some.History[0].Day != "2027-05-04" {
		t.Errorf("Alex %+v, Sam %+v", all.History, some)
	}
}

func TestGoalsAPageHoldsTheLatestOfALongHistoryAndTheGoalAllOfIt(t *testing.T) {
	t.Parallel()
	h, id := limited(t)
	h.with(dayRates{day: "2027-05-04"})
	h.currency(h.sam, "GBP")
	if h.goals(h.alex).Goals[0].MoreHistory {
		t.Error("a short history is said to go on")
	}
	// With the one of April there are 46, of which Sam may see 45.
	_, err := h.store.ChangeGoals(t.Context(), func(model.Ledger, model.GoalLedger) (w model.GoalWrites, err error) {
		for i := range 45 {
			w.Moves = append(w.Moves, model.GoalMove{Goal: id, Day: "2027-05-03", Kind: model.MovePutIn, Amount: model.Cents(600 + 60*i)})
		}
		return w, nil
	})
	h.must(err)
	for _, c := range []struct {
		who          model.Person
		first, saved model.Cents // the newest move and the sum, as shown
		all          int
	}{{h.alex, 3240, 91400, 46}, {h.sam, 2700, 76167, 45}} {
		row := h.goals(c.who).Goals[0]
		if len(row.History) != 40 || !row.MoreHistory || row.History[0].Amount != c.first || row.Saved != c.saved {
			t.Errorf("%s: %d of the history, more %v, newest %+v, saved %d", c.who.Name, len(row.History), row.MoreHistory, row.History[0], row.Saved)
		}
		got, err := h.GoalMoves(t.Context(), c.who, id)
		h.must(err)
		if len(got.History) != c.all || !slices.Equal(got.History[:40], row.History) || got.Currency != row.Currency {
			t.Errorf("%s: %d in all in %s", c.who.Name, len(got.History), got.Currency.Code)
		}
	}
	if _, err := h.GoalMoves(t.Context(), h.alex, 99); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a goal that is not there gave %v", err)
	}
}

func TestGoalsTheLeftoverIsOfferedOnceAndNotPastALookBack(t *testing.T) {
	t.Parallel()
	h, id := limited(t)
	offer := h.goals(h.alex).Leftover
	if offer == nil || offer.Amount != 17000 || !h.goals(h.alex).Waiting {
		t.Fatalf("offered %+v", offer)
	}
	if got := h.goals(h.sam).Leftover; got != nil {
		t.Errorf("Sam is offered %+v", got)
	}
	take := model.GoalMoneyInput{Kind: model.AskLeftover, Amount: offer.Amount}
	if _, err := h.MoveGoalMoney(t.Context(), h.sam, id, take); !errors.Is(err, model.ErrNoLeftover) {
		t.Errorf("Sam taking it gave %v", err)
	}
	// A goal that needs less than the offer takes what it needs, and that was the offer.
	small := h.add(h.alex, thing("Tent", 700))
	c := h.move(h.alex, small.ID, model.AskLeftover, offer.Amount)
	if c.After.Saved != 700 || c.After.History[0].Kind != model.MoveLeftover || h.goals(h.alex).Leftover != nil {
		t.Errorf("%+v", c.After)
	}
	if _, err := h.MoveGoalMoney(t.Context(), h.alex, id, take); !errors.Is(err, model.ErrNoLeftover) {
		t.Errorf("taking it again gave %v", err)
	}
}

// purchaseOf is the id of the one purchase of this amount that Alex sees.
func (h *home) purchaseOf(amount model.Cents) string {
	h.t.Helper()
	list, err := h.Purchases(h.t.Context(), h.alex, "2027-01-01", "")
	h.must(err)
	for _, p := range list.Purchases {
		if p.Amount == amount {
			return p.ID
		}
	}
	h.t.Fatalf("no purchase of %d", amount)
	return ""
}

// shopping is a goal home with a purchase from April and one from this week, and Sam seeing this week only.
func shopping(t *testing.T) (h *home, old, recent string, first, second int64) {
	t.Helper()
	h = goalHome(t)
	h.now = h.now.Add(time.Hour)
	l, err := h.store.Ledger(t.Context())
	h.must(err)
	h.read(l.Connections[0].ID, counted("main", 100000, bought("2027-04-20", "1111", 700), bought("2027-05-03", "1111", 3000)))
	old, recent = h.purchaseOf(700), h.purchaseOf(3000)
	h.limit(h.sam, model.LookBackPeriod)
	return h, old, recent, h.add(h.alex, thing("Canoe", 3000)).ID, h.add(h.alex, thing("Tent", 700)).ID
}

func listed(t *testing.T, h *home, p model.Person, id int64) []string {
	t.Helper()
	list, err := h.GoalPurchases(t.Context(), p, id)
	h.must(err)
	var out []string
	for _, one := range list.Purchases {
		out = append(out, one.ID)
	}
	return out
}

func TestGoalsAPurchaseThePersonMayNotSeeIsNeitherListedNorPickedNorToldOf(t *testing.T) {
	t.Parallel()
	h, old, recent, canoe, tent := shopping(t)
	ctx := t.Context()
	if got := listed(t, h, h.sam, canoe); !slices.Equal(got, []string{recent}) {
		t.Errorf("Sam may pick %v", got)
	}
	_, hidden := h.MarkGoalBought(ctx, h.sam, canoe, model.GoalBoughtInput{Purchase: old})
	_, unknown := h.MarkGoalBought(ctx, h.sam, canoe, model.GoalBoughtInput{Purchase: "no such purchase"})
	if !errors.Is(hidden, model.ErrNotFound) || !errors.Is(unknown, model.ErrNotFound) {
		t.Errorf("hidden %v, unknown %v", hidden, unknown)
	}
	_, err := h.MarkGoalBought(ctx, h.alex, tent, model.GoalBoughtInput{Purchase: old})
	h.must(err)
	// Tied to another goal, and still no more than not found to who cannot see it.
	if _, err := h.MarkGoalBought(ctx, h.sam, canoe, model.GoalBoughtInput{Purchase: old}); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a hidden taken one gave %v", err)
	}
	if got := h.goals(h.sam).Goals[1]; got.Purchase != "" {
		t.Errorf("Sam is told of %s", got.Purchase)
	}
	// Sam is told that there is one, and can neither replace it nor take it off.
	if all, some := h.goals(h.alex).Goals, h.goals(h.sam).Goals; !some[1].PurchaseHidden || some[0].PurchaseHidden || all[1].PurchaseHidden {
		t.Errorf("hidden from Sam %v and %v, from Alex %v", some[1].PurchaseHidden, some[0].PurchaseHidden, all[1].PurchaseHidden)
	}
	for _, purchase := range []string{"", recent, old, "no such purchase"} {
		if _, err := h.MarkGoalBought(ctx, h.sam, tent, model.GoalBoughtInput{Purchase: purchase}); !errors.Is(err, model.ErrPurchaseHidden) {
			t.Errorf("Sam picking %q gave %v", purchase, err)
		}
	}
	if _, err := h.GoalPurchases(ctx, h.sam, tent); !errors.Is(err, model.ErrPurchaseHidden) {
		t.Errorf("Sam listing what to pick gave %v", err)
	}
	if got := h.goals(h.alex).Goals[1].Purchase; got != old {
		t.Errorf("the tent's purchase is %q", got)
	}
}

// shownSaving is what a planner drawn from the row is sent back with.
func shownSaving(row model.GoalRow) *model.GoalSavingWas {
	was := &model.GoalSavingWas{Target: row.Target, Saving: row.Saving, Resume: row.Resume}
	if row.Own != nil {
		was.Saving, was.Resume = row.Own.Saving, row.Own.Resume
	}
	return was
}

func TestGoalsASavingChosenFromWhatIsNoLongerSoIsRefusedUnlessItAsksForWhatIs(t *testing.T) {
	t.Parallel()
	yes := true
	day, other := model.Date("2027-12-01"), model.Date("2028-06-01")
	amount := func(c model.Cents) *model.Cents { return &c }
	for name, c := range map[string]struct {
		theirs, mine model.GoalSavingInput
		held         bool // mine comes to what theirs left
	}{
		"another amount":                  {theirs: model.GoalSavingInput{Amount: amount(2000)}, mine: model.GoalSavingInput{Amount: amount(3000)}},
		"another date":                    {theirs: model.GoalSavingInput{Target: &day}, mine: model.GoalSavingInput{Target: &other}},
		"a date, now with another amount": {theirs: model.GoalSavingInput{Target: &day}, mine: model.GoalSavingInput{Amount: amount(1000), Target: &day}},
		"a pause of what is now more":     {theirs: model.GoalSavingInput{Amount: amount(2000)}, mine: model.GoalSavingInput{Paused: &yes}},
		"an amount for one now paused":    {theirs: model.GoalSavingInput{Paused: &yes}, mine: model.GoalSavingInput{Amount: amount(3000)}},
		"the same amount":                 {theirs: model.GoalSavingInput{Amount: amount(2000)}, mine: model.GoalSavingInput{Amount: amount(2000)}, held: true},
		"the same, cut to what there is":  {theirs: model.GoalSavingInput{Amount: amount(99999)}, mine: model.GoalSavingInput{Amount: amount(99999)}, held: true},
		"the same date":                   {theirs: model.GoalSavingInput{Target: &day}, mine: model.GoalSavingInput{Target: &day}, held: true},
		"a pause of one now paused":       {theirs: model.GoalSavingInput{Paused: &yes}, mine: model.GoalSavingInput{Paused: &yes}, held: true},
		"turned off, as it is now":        {theirs: model.GoalSavingInput{Amount: amount(0)}, mine: model.GoalSavingInput{Amount: amount(0)}, held: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := goalHome(t)
			g := thing("Canoe", 90000)
			g.Saving = 1000
			row := h.add(h.alex, g)
			c.theirs.Was, c.mine.Was = shownSaving(row), shownSaving(row)
			theirs := h.saving(h.alex, row.ID, c.theirs)
			_, err := h.SetGoalSaving(t.Context(), h.sam, row.ID, c.mine)
			if c.held && err != nil || !c.held && !errors.Is(err, model.ErrChanged) {
				t.Errorf("got %v", err)
			}
			if now := h.goals(h.alex).Goals[0]; !reflect.DeepEqual(now, theirs) {
				t.Errorf("it was %+v and is %+v", theirs, now)
			}
		})
	}
}

// Five pounds are six euros, so that amounts a cent apart can look the same.
func TestGoalsASavingIsComparedInTheBudgetsCurrency(t *testing.T) {
	t.Parallel()
	h := seenInPounds(t)
	h.goal(90000, 1005, "2027-05-10", 0)
	row := h.goals(h.sam).Goals[0]
	theirs := model.Cents(1006)
	if now := h.saving(h.alex, row.ID, model.GoalSavingInput{Amount: &theirs}); now.Saving != 1006 || h.goals(h.sam).Goals[0].Saving != row.Saving {
		t.Fatalf("now %+v, which does not look like %+v", now, row)
	}
	mine := model.Cents(1500)
	if _, err := h.SetGoalSaving(t.Context(), h.sam, row.ID, model.GoalSavingInput{Amount: &mine, Was: shownSaving(row)}); !errors.Is(err, model.ErrChanged) {
		t.Errorf("got %v", err)
	}
	h.saving(h.sam, row.ID, model.GoalSavingInput{Amount: &mine, Was: shownSaving(h.goals(h.sam).Goals[0])})
}

func TestGoalsAPickMadeFromWhatIsNoLongerSoIsRefusedUnlessItAsksForWhatIs(t *testing.T) {
	t.Parallel()
	h, old, recent, canoe, _ := shopping(t)
	mark := func(purchase string, was model.GoalBoughtWas) error {
		_, err := h.MarkGoalBought(t.Context(), h.alex, canoe, model.GoalBoughtInput{Purchase: purchase, Was: &was})
		return err
	}
	open := model.GoalBoughtWas{State: h.goals(h.alex).Goals[0].State}
	h.must(mark(recent, open))
	for _, purchase := range []string{"", old} {
		if err := mark(purchase, open); !errors.Is(err, model.ErrChanged) {
			t.Errorf("%q from a sheet drawn before it was bought gave %v", purchase, err)
		}
	}
	h.must(mark(recent, open)) // sent again
	with := model.GoalBoughtWas{State: model.GoalBought, Purchase: recent}
	h.must(mark("", with))
	if err := mark(old, with); !errors.Is(err, model.ErrChanged) {
		t.Errorf("replacing one that is gone gave %v", err)
	}
	h.must(mark("", with))
	if got := h.goals(h.alex).Goals[0]; got.State != model.GoalBought || got.Purchase != "" {
		t.Errorf("%+v", got)
	}
}

func TestGoalsAGoalIsRemovedOnlyWithTheAmountThePersonWasTold(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	g := thing("Canoe", 30000)
	g.First = 5000
	id := h.add(h.alex, g).ID
	told := model.GoalRemoval{Was: &model.GoalRemovedWas{Saved: 5000}}
	h.move(h.alex, id, model.AskPutIn, 100)
	if _, err := h.RemoveGoal(t.Context(), h.sam, id, told); !errors.Is(err, model.ErrChanged) {
		t.Errorf("told of less than it holds, removing gave %v", err)
	}
	if page := h.goals(h.alex); len(page.Goals) != 1 || page.Saved != 5100 {
		t.Fatalf("%+v", page)
	}
	told.Was.Saved = 5100
	_, err := h.RemoveGoal(t.Context(), h.sam, id, told)
	h.must(err)
}

func TestGoalsAPurchaseIsPickedLaterAndBelongsToOneGoal(t *testing.T) {
	t.Parallel()
	h, old, recent, canoe, tent := shopping(t)
	ctx := t.Context()
	h.move(h.alex, canoe, model.AskPutIn, 3000)
	c, err := h.MarkGoalBought(ctx, h.alex, canoe, model.GoalBoughtInput{})
	h.must(err)
	if c.After.Purchase != "" || c.After.Saved != 0 || c.After.Bought != "2027-05-04" {
		t.Errorf("bought %+v", c.After)
	}
	c, err = h.MarkGoalBought(ctx, h.alex, canoe, model.GoalBoughtInput{Purchase: recent})
	h.must(err)
	if c.After.Purchase != recent || len(c.After.History) != 2 {
		t.Errorf("picked later %+v", c.After)
	}
	if spent := h.period(h.alex, 0).Period.Spent; spent != 0 {
		t.Errorf("this week's spending %d still has the canoe", spent)
	}
	// It stays among those to pick for its own goal only.
	if got := listed(t, h, h.alex, canoe); !slices.Equal(got, []string{recent, old}) {
		t.Errorf("the canoe may be %v", got)
	}
	if got := listed(t, h, h.alex, tent); !slices.Equal(got, []string{old}) {
		t.Errorf("the tent may be %v", got)
	}
	if _, err := h.MarkGoalBought(ctx, h.alex, tent, model.GoalBoughtInput{Purchase: recent}); !errors.Is(err, model.ErrPurchaseTaken) {
		t.Errorf("taking the canoe's gave %v", err)
	}
	if _, err := h.MoveGoalMoney(ctx, h.alex, canoe, model.GoalMoneyInput{Kind: model.AskPutIn, Amount: 1}); !errors.Is(err, model.ErrBought) {
		t.Errorf("putting into a bought goal gave %v", err)
	}
	// Another pick, or none, counts the earlier one again, in this week and in one long over.
	spent := func(when string, thisWeek, inApril model.Cents) {
		t.Helper()
		if now, then := h.period(h.alex, 0).Period.Spent, h.period(h.alex, 2).Period.Spent; now != thisWeek || then != inApril {
			t.Errorf("%s: spent %d this week and %d in April, want %d and %d", when, now, then, thisWeek, inApril)
		}
	}
	spent("the recent one picked", 0, 700)
	_, err = h.MarkGoalBought(ctx, h.alex, canoe, model.GoalBoughtInput{Purchase: old})
	h.must(err)
	spent("the old one picked in its place", 3000, 0)
	c, err = h.MarkGoalBought(ctx, h.alex, canoe, model.GoalBoughtInput{})
	h.must(err)
	spent("none picked", 3000, 700)
	if got := listed(t, h, h.alex, tent); c.After.Purchase != "" || !slices.Equal(got, []string{recent, old}) {
		t.Errorf("after undoing %+v the tent may be %v", c.After, got)
	}
}

func TestGoalsAPurchaseOnAnAccountMadePrivateIsHiddenFromWhoCannotSeeTheAccount(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	ctx := t.Context()
	pot := account("pot", "Pot", "IE29AIBK93115212341111")
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), pot)
	h.count("main", "pot")
	h.now = h.now.Add(time.Hour)
	entry := bought("2027-04-20", "1111", 700)
	entry.Account = "pot"
	h.read(conn, counted("pot", 5000, entry))
	h.limit(h.sam, model.LookBackEverything)
	bike, mine := h.add(h.alex, thing("Bike", 700)).ID, h.purchaseOf(700)
	_, err := h.MarkGoalBought(ctx, h.alex, bike, model.GoalBoughtInput{Purchase: mine})
	h.must(err)
	check := func(when string, p model.Person, hidden bool) {
		t.Helper()
		row := h.goals(p).Goals[0]
		if row.PurchaseHidden != hidden || (row.Purchase == mine) == hidden {
			t.Errorf("%s %s is told of %q, hidden %v", when, p.Name, row.Purchase, row.PurchaseHidden)
		}
		if _, err := h.GoalPurchases(ctx, p, bike); errors.Is(err, model.ErrPurchaseHidden) != hidden {
			t.Errorf("%s %s listing what to pick gave %v", when, p.Name, err)
		}
		if !hidden {
			return
		}
		for _, purchase := range []string{"", mine} {
			if _, err := h.MarkGoalBought(ctx, p, bike, model.GoalBoughtInput{Purchase: purchase}); !errors.Is(err, model.ErrPurchaseHidden) {
				t.Errorf("%s %s picking %q gave %v", when, p.Name, purchase, err)
			}
		}
	}
	check("while it counts,", h.sam, false)
	h.count("main")
	check("private,", h.sam, true)
	check("private,", h.alex, false)
	h.must(h.store.SetViewers(ctx, h.alex, "pot", []int64{h.sam.ID}))
	check("shared by name,", h.sam, false)

	h.must(h.store.GiveAccount(ctx, h.alex, "pot", h.sam.ID))
	h.limit(h.sam, model.LookBackPeriod)
	check("given away,", h.alex, true)
	check("given away,", h.sam, false)
	_, err = h.MarkGoalBought(ctx, h.sam, bike, model.GoalBoughtInput{})
	h.must(err)
	if row := h.goals(h.alex).Goals[0]; row.Purchase != "" || row.PurchaseHidden {
		t.Errorf("taken off by its owner, it is %q, hidden %v", row.Purchase, row.PurchaseHidden)
	}
}

// potBought is a household where Alex marked a goal bought with an entry of a second account that counts.
func potBought(t *testing.T, entry model.Entry) (h *home, conn, goal int64) {
	t.Helper()
	h = goalHome(t)
	conn = h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("pot", "Pot", "IE29AIBK93115212341111"))
	h.count("main", "pot")
	h.now = h.now.Add(time.Hour)
	entry.Account = "pot"
	h.read(conn, counted("pot", 5000, entry))
	goal = h.add(h.alex, thing("Bike", entry.Amount)).ID
	_, err := h.MarkGoalBought(t.Context(), h.alex, goal, model.GoalBoughtInput{Purchase: h.purchaseOf(entry.Amount)})
	h.must(err)
	return h, conn, goal
}

func TestGoalsAPurchaseOnAnAccountSharedByNameIsHiddenOnlyPastTheLookBack(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		day    model.Date
		hidden bool
	}{"yesterday": {"2027-05-03", false}, "before the look-back": {"2027-03-20", true}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, _, bike := potBought(t, bought(c.day, "1111", 700))
			ctx, mine := t.Context(), h.goals(h.alex).Goals[0].Purchase
			h.count("main")
			h.must(h.store.SetViewers(ctx, h.alex, "pot", []int64{h.sam.ID}))
			h.limit(h.sam, model.LookBackMonth)

			if opened, err := h.Purchase(ctx, h.sam, mine); (err != nil || len(opened.Purchases) != 1) != c.hidden {
				t.Errorf("Sam opens %d purchases: %v", len(opened.Purchases), err)
			}
			if row := h.goals(h.sam).Goals[0]; row.PurchaseHidden != c.hidden || (row.Purchase == mine) == c.hidden {
				t.Errorf("Sam is told of %q, hidden %v", row.Purchase, row.PurchaseHidden)
			}
			if _, err := h.MarkGoalBought(ctx, h.sam, bike, model.GoalBoughtInput{Purchase: h.purchaseOf(3000)}); errors.Is(err, model.ErrPurchaseHidden) != c.hidden || err != nil && !c.hidden {
				t.Errorf("Sam picking another gave %v", err)
			}
		})
	}
}

func TestGoalsAPurchaseThatWaitsToBeBookedIsNotTakenOffByWhoCannotSeeIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		day     model.Date
		private bool
		limit   model.LookBack
	}{
		"on a private account": {"2027-05-03", true, model.LookBackEverything},
		"past the look-back":   {"2027-04-30", false, model.LookBackPeriod},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			hold := bought(c.day, "1111", 700)
			hold.Status, hold.Reference = model.StatusPending, "hold"
			h, conn, bike := potBought(t, hold)
			ctx := t.Context()
			h.limit(h.sam, c.limit)
			if c.private {
				h.count("main")
			}
			refused := func(when string) {
				t.Helper()
				if row := h.goals(h.sam).Goals[0]; !row.PurchaseHidden || row.Purchase != "" {
					t.Errorf("%s Sam is told of %q, hidden %v", when, row.Purchase, row.PurchaseHidden)
				}
				if _, err := h.GoalPurchases(ctx, h.sam, bike); !errors.Is(err, model.ErrPurchaseHidden) {
					t.Errorf("%s Sam listing what to pick gave %v", when, err)
				}
				for _, purchase := range []string{"", h.purchaseOf(3000), "no such purchase"} {
					if _, err := h.MarkGoalBought(ctx, h.sam, bike, model.GoalBoughtInput{Purchase: purchase}); !errors.Is(err, model.ErrPurchaseHidden) {
						t.Errorf("%s Sam picking %q gave %v", when, purchase, err)
					}
				}
			}
			refused("while it is held,")
			h.now = h.now.Add(time.Hour)
			h.read(conn, counted("pot", 5000))
			refused("once the bank drops it,")
			if row := h.goals(h.alex).Goals[0]; row.PurchaseHidden || row.Purchase != "" {
				t.Errorf("Alex is told of %q, hidden %v", row.Purchase, row.PurchaseHidden)
			}

			h.now = h.now.Add(time.Hour)
			booked := bought(c.day, "1111", 700)
			booked.Account = "pot"
			h.read(conn, counted("pot", 5000, booked))
			refused("booked,")
			mine := h.goals(h.alex).Goals[0].Purchase
			if mine == "" {
				t.Fatal("the booked purchase is not tied to its goal")
			}
			opened, err := h.Purchase(ctx, h.alex, mine)
			h.must(err)
			if got := opened.Purchases; len(got) != 1 || got[0].Amount != 700 || got[0].Pending {
				t.Errorf("tied to %+v", got)
			}
		})
	}
}

func TestGoalsAPurchaseThatTheBankDroppedCanBeTakenOffBeforeItIsBooked(t *testing.T) {
	t.Parallel()
	hold := bought("2027-05-03", "1111", 700)
	hold.Status, hold.Reference = model.StatusPending, "hold"
	h, conn, bike := potBought(t, hold)
	h.now = h.now.Add(time.Hour)
	h.read(conn, counted("pot", 5000))
	_, err := h.MarkGoalBought(t.Context(), h.alex, bike, model.GoalBoughtInput{Was: &model.GoalBoughtWas{State: model.GoalBought}})
	h.must(err)

	h.now = h.now.Add(time.Hour)
	booked := bought("2027-05-03", "1111", 700)
	booked.Account = "pot"
	h.read(conn, counted("pot", 5000, booked))
	if got, spent := h.goals(h.alex).Goals[0].Purchase, h.period(h.alex, 0).Period.Spent; got != "" || spent != 3700 {
		t.Errorf("once booked it is tied to %q and %d is spent", got, spent)
	}
}

func TestGoalsAPurchaseFromBeforeTheTrackingStartIsLockedOnlyForWhoIsLimited(t *testing.T) {
	t.Parallel()
	h, old, recent, _, tent := shopping(t)
	ctx := t.Context()
	pick := func(p model.Person, purchase, was string) error {
		_, err := h.MarkGoalBought(ctx, p, tent, model.GoalBoughtInput{Purchase: purchase, Was: &model.GoalBoughtWas{State: model.GoalBought, Purchase: was}})
		return err
	}
	for _, next := range []string{recent, ""} {
		h.trackFrom("")
		_, err := h.MarkGoalBought(ctx, h.alex, tent, model.GoalBoughtInput{Purchase: old})
		h.must(err)
		h.trackFrom("2027-05-01")
		if got := h.goals(h.alex).Goals[1]; got.PurchaseHidden || got.Purchase != old {
			t.Errorf("the admin is told of %q, hidden %v", got.Purchase, got.PurchaseHidden)
		}
		if got := listed(t, h, h.alex, tent); !slices.Equal(got, []string{recent}) {
			t.Errorf("the admin may pick %v", got)
		}
		if err := pick(h.sam, next, ""); !errors.Is(err, model.ErrPurchaseHidden) || !h.goals(h.sam).Goals[1].PurchaseHidden {
			t.Errorf("Sam picking %q gave %v", next, err)
		}
		h.must(pick(h.alex, old, old))
		h.must(pick(h.alex, next, old))
		if got := h.goals(h.alex).Goals[1].Purchase; got != next {
			t.Errorf("the purchase is %q, want %q", got, next)
		}
	}
}

func TestGoalsARefundAndAPurchaseOfNothingCannotBePicked(t *testing.T) {
	t.Parallel()
	refund := bought("2027-05-03", "1111", 500)
	refund.Credit = true
	h := goalHome(t, refund, bought("2027-05-03", "1111", 0))
	if got := listed(t, h, h.alex, h.add(h.alex, thing("Canoe", 3000)).ID); !slices.Equal(got, []string{h.purchaseOf(3000)}) {
		t.Errorf("offered %v", got)
	}
}

func TestGoalsRemovingAGoalReturnsItsMoney(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	g := thing("Canoe", 30000)
	g.First, g.Saving = 20000, 1000
	row := h.add(h.alex, g)
	c, err := h.RemoveGoal(t.Context(), h.sam, row.ID, model.GoalRemoval{})
	h.must(err)
	page := h.goals(h.alex)
	if c.Before.Saved != 20000 || c.After != nil || len(page.Goals) != 0 || page.Extra != 83000 || page.Saved != 0 || page.Saving != 0 || *page.NextBudget != *page.Budget {
		t.Errorf("%+v, %+v", c, page)
	}
	if _, err := h.RemoveGoal(t.Context(), h.sam, row.ID, model.GoalRemoval{}); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("removing it again gave %v", err)
	}
}

func TestGoalsAGoalInAnotherCurrencyThanTheBudgetCanOnlyBeRemoved(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	_, err := h.store.ChangeGoals(t.Context(), func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) {
		return model.GoalWrites{
			Add:   &model.Goal{GoalDetails: model.GoalDetails{Name: "Canoe", Price: 9000, Owners: []int64{h.alex.ID}}, Currency: "USD", Added: h.now},
			Moves: []model.GoalMove{{Day: "2027-05-03", Kind: model.MovePutIn, Amount: 500}},
		}, nil
	})
	h.must(err)
	h.with(dayRates{day: "2027-05-04"})
	h.currency(h.alex, "GBP")
	page := h.goals(h.alex)
	row := page.Goals[0]
	if !row.Dormant || row.Currency.Code != "USD" || row.Price != 9000 || row.Saved != 500 || page.Saved != 0 || row.Presets == nil || len(row.Presets) != 0 {
		t.Errorf("%+v, saved %d", row, page.Saved)
	}
	if _, err := h.MoveGoalMoney(t.Context(), h.alex, row.ID, model.GoalMoneyInput{Kind: model.AskTakeOut, Amount: 100}); !errors.Is(err, model.ErrOtherCurrency) {
		t.Errorf("taking out gave %v", err)
	}
	if _, err := h.MoveGoalMoney(t.Context(), h.alex, row.ID, model.GoalMoneyInput{Kind: model.AskPutIn, Amount: 100}); !errors.Is(err, model.ErrOtherCurrency) {
		t.Errorf("putting in gave %v", err)
	}
	if _, err := h.MarkGoalBought(t.Context(), h.alex, row.ID, model.GoalBoughtInput{}); !errors.Is(err, model.ErrOtherCurrency) {
		t.Errorf("buying gave %v", err)
	}
	_, err = h.RemoveGoal(t.Context(), h.alex, row.ID, model.GoalRemoval{})
	h.must(err)
}

// recounted changes the budget's currency between the reading of a request and its transaction.
type recounted struct{ model.GoalStore }

func (s recounted) SaveGoalOnce(ctx context.Context, ask model.GoalAsk, change func(model.Ledger, model.GoalLedger) (model.GoalWrites, error)) (*model.GoalTry, error) {
	return s.GoalStore.SaveGoalOnce(ctx, ask, func(l model.Ledger, g model.GoalLedger) (model.GoalWrites, error) {
		l.Accounts = slices.Clone(l.Accounts)
		for i := range l.Accounts {
			l.Accounts[i].Currency = "USD"
		}
		return change(l, g)
	})
}

// One who still sees the price from before chooses the one the goal has by now.
func TestGoalsAnEditThatKeepsTheGoalsPriceMovesNothing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		seen                    func(*testing.T, ...model.Entry) *home
		price, typed, typedPast model.Cents
	}{
		"in the budget's currency": {goalHome, 15000, 15000, 30000},
		// €100.05 shows as £83.38, itself €100.06.
		"in another, which does not come back to the cent": {seenInPounds, 10005, 8338, 25000},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := c.seen(t)
			h.overfull(c.price)
			person := h.sam
			row := h.goals(person).Goals[0]
			edit := priced(row, c.typed)
			edit.Was.Price = c.typedPast
			got, err := h.ChangeGoal(t.Context(), person, row.ID, edit)
			h.must(err)
			if after := h.goals(person).Goals[0]; got.Back != 0 || after.Saved != row.Saved || after.Price != row.Price {
				t.Errorf("back %d, %+v", got.Back, after)
			}
		})
	}
}

// A token stored before an edit could say what was saved must still be answered when it is sent again.
func TestGoalsAnEditThatSaysNothingSavedIsToldFromOthersAsItAlwaysWas(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	row := h.add(h.alex, thing("Canoe", 9000))
	var last string
	h.View.goals = asked{h.View.goals, &last}
	edit := priced(row, 8000)
	edit.Token = "a-made-up-token-of-an-edit"
	_, err := h.ChangeGoal(t.Context(), h.alex, row.ID, edit)
	h.must(err)
	details := func(price int) string {
		return fmt.Sprintf(`"name":"Canoe","price":%d,"target":"","category":%d,"note":"","owners":[%d]`, price, row.Category, h.alex.ID)
	}
	sent := fmt.Sprintf(`[%d,{%s,"was":{%s},"currency":"","token":"a-made-up-token-of-an-edit"}]`, row.ID, details(8000), details(9000))
	if want := fmt.Sprintf("%x", sha256.Sum256([]byte(sent))); last != want {
		t.Errorf("told by %s, not %s", last, want)
	}
}

// asked keeps what the store was given to tell a save by.
type asked struct {
	model.GoalStore
	last *string
}

func (s asked) SaveGoalOnce(ctx context.Context, ask model.GoalAsk, change func(model.Ledger, model.GoalLedger) (model.GoalWrites, error)) (*model.GoalTry, error) {
	*s.last = ask.Asked
	return s.GoalStore.SaveGoalOnce(ctx, ask, change)
}

func TestGoalsNothingTypedIsKeptToTellASaveBy(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	var last string
	h.View.goals = asked{h.View.goals, &last}
	canoe := thing("Canoe", 9000)
	canoe.Note = "for the lake"
	row := h.add(h.alex, canoe)
	if last == "" || strings.Contains(last, "Canoe") || strings.Contains(last, "lake") {
		t.Errorf("adding it kept %q", last)
	}
	added, paused := last, true
	h.saving(h.alex, row.ID, model.GoalSavingInput{Paused: &paused, Token: rand.Text()})
	if last == "" || last == added {
		t.Errorf("a pause is told from adding by %q", last)
	}
}

func TestGoalsMoneyTypedForAnotherBudgetCurrencyIsNotMoved(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	row := h.add(h.alex, thing("Canoe", 9000))
	h.View.goals = recounted{h.View.goals}
	in := model.GoalMoneyInput{Kind: model.AskPutIn, Amount: 100}
	if _, err := h.MoveGoalMoney(t.Context(), h.alex, row.ID, in); !errors.Is(err, model.ErrChanged) {
		t.Errorf("got %v", err)
	}
}

func TestGoalsALeftoverFromPastALookBackIsNotInTheHistory(t *testing.T) {
	t.Parallel()
	h, id := limited(t)
	h.move(h.alex, id, model.AskLeftover, 17000)
	all, some := h.goals(h.alex).Goals[0], h.goals(h.sam).Goals[0]
	if len(all.History) != 2 || len(some.History) != 0 || some.Saved != 22000 {
		t.Errorf("Alex %+v, Sam %+v saved %d", all.History, some.History, some.Saved)
	}
}

func TestGoalsANameGuessesNoCategoryFromAShopPastALookBack(t *testing.T) {
	t.Parallel()
	h := goalHome(t, named(bought("2027-04-20", "1111", 700), "Pier Outfitters"))
	h.must(h.store.SetMerchantCategory(t.Context(), "Pier Outfitters", ptr(model.CategoryShopping)))
	h.limit(h.sam, model.LookBackPeriod)
	ask := model.GoalPlanAsk{Name: "Pier Outfitters voucher", Price: 5000}
	for _, c := range []struct {
		who  model.Person
		want int64
	}{{h.alex, model.CategoryShopping}, {h.sam, 0}} {
		got, err := h.SuggestGoalPlan(t.Context(), c.who, ask)
		h.must(err)
		if added := h.add(c.who, thing(ask.Name, ask.Price)); got.Category != c.want || added.Category != c.want {
			t.Errorf("%s: suggested %d, added %d, want %d", c.who.Name, got.Category, added.Category, c.want)
		}
	}
}

// zoned is a goal home at a moment, with the admin, whose zone goals go by, and Sam each in a zone and Sam
// seeing only their own current week. The weeks start on Monday, and last week's purchase is the only one of it.
func zoned(t *testing.T, at time.Time, admins, sams string) (*home, int64) {
	t.Helper()
	h := goalHome(t)
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{TimeZone: &admins}))
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{TimeZone: &sams}))
	h.limit(h.sam, model.LookBackPeriod)
	h.now = at
	return h, h.add(h.alex, thing("Canoe", 90000)).ID
}

func TestGoalsAMemberWhereTheWeekHasNotBegunCanDoAllThatThePageShows(t *testing.T) {
	t.Parallel()
	// Monday for the admin, still Sunday for Sam.
	h, id := zoned(t, time.Date(2027, 5, 10, 1, 0, 0, 0, time.UTC), "Europe/Dublin", "America/New_York")
	page := h.goals(h.sam)
	if all := h.goals(h.alex); page.Extra != all.Extra || page.First != all.First || page.Every != all.Every {
		t.Errorf("Sam is shown %d from %s, the admin %d from %s", page.Extra, page.First, all.Extra, all.First)
	}
	ask, err := h.SuggestGoalPlan(t.Context(), h.sam, model.GoalPlanAsk{Name: "Tent", Price: 100})
	h.must(err)
	if ask.Extra != page.Extra {
		t.Errorf("a new goal is told of %d, the page of %d", ask.Extra, page.Extra)
	}
	if page.Leftover == nil {
		t.Fatal("no leftover is offered")
	}
	h.move(h.sam, id, model.AskLeftover, page.Leftover.Amount)
	h.move(h.sam, id, model.AskPutIn, h.goals(h.sam).Extra)
	// Sam's week still holds the purchase of the 3rd, which the admin's no longer does.
	recent := listed(t, h, h.sam, id)
	if len(recent) != 1 {
		t.Fatalf("Sam may pick %v", recent)
	}
	_, err = h.MarkGoalBought(t.Context(), h.sam, id, model.GoalBoughtInput{Purchase: recent[0]})
	h.must(err)
}

func TestGoalsAMemberWhereTheWeekHasBegunCannotTieAPurchaseThePageHides(t *testing.T) {
	t.Parallel()
	// Sunday for the admin, already Monday for Sam.
	h, id := zoned(t, time.Date(2027, 5, 9, 20, 0, 0, 0, time.UTC), "Europe/Dublin", "Pacific/Auckland")
	old := h.purchaseOf(3000)
	if got := listed(t, h, h.sam, id); len(got) != 0 {
		t.Fatalf("Sam may pick %v", got)
	}
	if _, err := h.MarkGoalBought(t.Context(), h.sam, id, model.GoalBoughtInput{Purchase: old}); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("got %v", err)
	}
}

func TestGoalsAllThatExtraShowsGoesInThoughTheGoalShowsTheSameAndNeedsMore(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	// Extra is 829.99 and the second goal needs 830.00: both show as 190.90 pounds.
	h.goal(1, 0, "2027-05-03", 1)
	h.goal(83000, 0, "2027-05-03", 0)
	h.with(pence{})
	h.currency(h.sam, "GBP")
	page := h.goals(h.sam)
	id := page.Goals[1].ID
	if page.Extra != 19090 || page.Goals[1].Price != 19090 {
		t.Fatalf("extra %d, price %d", page.Extra, page.Goals[1].Price)
	}
	h.move(h.sam, id, model.AskPutIn, page.Extra)
	if got := h.goals(h.alex); got.Extra != 0 || got.Goals[1].Saved != 82999 {
		t.Errorf("extra %d, saved %d", got.Extra, got.Goals[1].Saved)
	}
}

func TestGoalsTheLeftoverFillsAGoalByWhatItShowsAsStillNeeded(t *testing.T) {
	t.Parallel()
	h := goalHome(t, bought("2027-04-27", "1111", 3000))
	// 10.00 is needed, and 10.04 less 0.04 shows in pounds as 8.34, which is 10.01 back.
	h.goal(1004, 0, "2027-05-03", 4)
	h.with(dayRates{day: "2027-05-04"})
	h.currency(h.sam, "GBP")
	row := h.goals(h.sam).Goals[0]
	if c := h.move(h.sam, row.ID, model.AskLeftover, row.Price-row.Saved); c.After.State != model.GoalDone {
		t.Errorf("%+v", c.After)
	}
}

func TestGoalsANewTargetForAReachedGoalIsKeptAndStartsNoSaving(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	g := thing("Canoe", 3000)
	g.First = 3000
	id := h.add(h.alex, g).ID
	target, amount := model.Date("2027-09-01"), model.Cents(500)
	for name, in := range map[string]model.GoalSavingInput{"a date": {Target: &target}, "a date and an amount": {Target: &target, Amount: &amount}} {
		row := h.saving(h.alex, id, in)
		if row.Target != target || row.Saving != 0 || row.State != model.GoalDone {
			t.Errorf("%s: %+v", name, row)
		}
		h.saving(h.alex, id, model.GoalSavingInput{Target: ptr(model.Date(""))})
	}
	_, stored, err := h.store.ReadGoals(t.Context())
	h.must(err)
	if len(stored.Rates) != 0 {
		t.Errorf("rates %+v", stored.Rates)
	}
}

// 10 May 2027 is a Monday, the first day of a week. Nothing here records saving, so the figures work it out
// from the rates as they stand.
func TestGoalsSavingChangedOnTheFirstDayOfAPeriodChangesFromTheNext(t *testing.T) {
	t.Parallel()
	h := savingHome(t)
	h.store.SetClock(func() time.Time { return h.now })
	h.goal(90000, 0, "2027-05-03", 0)
	h.goal(90000, 1000, "2027-05-03", 0)
	h.now = time.Date(2027, 5, 10, 12, 0, 0, 0, time.UTC)
	goals := h.goals(h.alex).Goals
	if goals[1].Saved != 2000 {
		t.Fatalf("saved %d", goals[1].Saved)
	}
	amount, yes := model.Cents(700), true
	if row := h.saving(h.alex, goals[0].ID, model.GoalSavingInput{Amount: &amount}); row.Saved != 0 {
		t.Errorf("started on the first day, it has %d already", row.Saved)
	}
	if row := h.saving(h.alex, goals[1].ID, model.GoalSavingInput{Paused: &yes}); row.Saved != 2000 {
		t.Errorf("paused on the first day, it is left with %d", row.Saved)
	}
}

func TestGoalsTheDayAGoalWasBoughtIsNotToldPastALookBack(t *testing.T) {
	t.Parallel()
	h, id := limited(t)
	_, err := h.MarkGoalBought(t.Context(), h.alex, id, model.GoalBoughtInput{})
	h.must(err)
	if got := h.goals(h.sam).Goals[0]; got.Bought != "2027-05-04" {
		t.Errorf("bought this week, Sam is told %q", got.Bought)
	}
	h.now = h.now.AddDate(0, 0, 7)
	all, some := h.goals(h.alex).Goals[0], h.goals(h.sam).Goals[0]
	if all.Bought != "2027-05-04" || some.Bought != "" || some.State != model.GoalBought {
		t.Errorf("Alex is told %q, Sam %q and %s", all.Bought, some.Bought, some.State)
	}
}

// pence is a rate of 0.23 pounds to the euro, at which one penny shown is several cents.
type pence struct{ dayRates }

func (pence) Rate(_ context.Context, from, _ string, day model.Date) (model.Rate, error) {
	if from == "GBP" {
		return model.Rate{Value: 1 / 0.23, Day: day}, nil
	}
	return model.Rate{Value: 0.23, Day: day}, nil
}

func TestGoalsWhatIsShownAsStillNeededGoesInThoughACentMoreThanExtraRemains(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	// Extra is 200.11, and the second goal needs 200.12.
	h.goal(90000, 0, "2027-05-03", 61986)
	h.goal(21015, 0, "2027-05-03", 1003)
	h.with(pence{})
	h.currency(h.sam, "GBP")
	page := h.goals(h.sam)
	row := page.Goals[1]
	if page.Extra != 4603 || row.Price != 4833 || row.Saved != 231 {
		t.Fatalf("extra %d, price %d, saved %d", page.Extra, row.Price, row.Saved)
	}
	h.move(h.sam, row.ID, model.AskPutIn, row.Price-row.Saved)
	if got := h.goals(h.alex); got.Extra != 0 || got.Goals[1].Saved != 21014 {
		t.Errorf("extra %d, saved %d", got.Extra, got.Goals[1].Saved)
	}
}

func TestGoalsAMemberWestOfTheAdminPutsInWhatTheNewGoalIsToldOf(t *testing.T) {
	t.Parallel()
	// Monday for the admin, still Sunday for Sam, whose own week would leave more as Extra.
	h, _ := zoned(t, time.Date(2027, 5, 10, 1, 0, 0, 0, time.UTC), "Europe/Dublin", "America/New_York")
	// What Extra shows is what the other parts leave of the balance, a penny under its own translation.
	h.goal(5, 0, "2027-05-03", 5)
	h.with(dayRates{day: "2027-05-09"})
	h.currency(h.sam, "GBP")
	extra := h.goals(h.sam).Extra
	if extra != 66662 {
		t.Fatalf("extra %d", extra)
	}
	g := thing("Tent", 90000)
	g.First = extra + 1
	if _, err := h.AddGoal(t.Context(), h.sam, g); !errors.Is(err, model.ErrNotEnough) {
		t.Errorf("a penny more than Extra gave %v", err)
	}
	g.First = extra
	h.add(h.sam, g)
	if left := h.goals(h.alex).Extra; left != 0 {
		t.Errorf("all of Extra put in leaves %d", left)
	}
}

func TestGoalsWhatCanBeSpentOfTheNextBudgetIsGivenThoughGoalsTakeAsMuchNow(t *testing.T) {
	t.Parallel()
	h := savingHome(t)
	h.goal(90000, 2000, "2027-05-03", 0)
	h.now = time.Date(2027, 5, 10, 12, 0, 0, 0, time.UTC)
	spendable := func(want model.Cents, when string) {
		t.Helper()
		if got := h.goals(h.alex).NextBudget; got == nil || *got != want {
			t.Errorf("%s: %v, want %d", when, got, want)
		}
	}
	spendable(18000, "this week and next give up the same")

	// As a budget cut anew can leave it: the next week has nothing more to save.
	_, err := h.store.ChangeGoals(t.Context(), func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) {
		return model.GoalWrites{Settled: []model.SettledPeriod{{First: "2027-05-17", Last: "2027-05-23"}}}, nil
	})
	h.must(err)
	spendable(20000, "the next week already settled")

	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{budgetOf("", 15000, model.Weekly, 1), budgetOf("2027-05-24", 30000, model.Weekly, 1)}}, nil
	}))
	spendable(15000, "the next week already settled, and another budget after it")
	if page := h.goals(h.alex); page.First != "2027-05-24" || *page.Budget != 30000 || *page.NextWhole != 15000 {
		t.Errorf("saving starts %s of %d, and the next week has %d", page.First, *page.Budget, *page.NextWhole)
	}
}

func TestGoalsWithNoBudgetNothingIsSaidOfTheNextOne(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-05-04T20:00:00Z")
	if page := h.goals(h.alex); page.Budget != nil || page.NextBudget != nil {
		t.Errorf("budget %v, to spend %v", page.Budget, page.NextBudget)
	}
}

// seenInPounds is goalHome seen by Sam in pounds, five of which are six euros: coarser than the euro's cents, so
// that not every euro amount comes back from them as it was.
func seenInPounds(t *testing.T, earlier ...model.Entry) *home {
	t.Helper()
	h := goalHome(t, earlier...)
	h.with(dayRates{day: "2027-05-04"})
	h.currency(h.sam, "GBP")
	return h
}

func TestGoalsAPageInAnotherCurrencyIsGivenTheBudgetsOwnFigures(t *testing.T) {
	t.Parallel()
	h := seenInPounds(t)
	h.goal(90000, 1500, "2027-05-10", 6000)
	page := h.goals(h.sam)
	if own := page.Own; own == nil || own.Budget != 20000 || own.Room != 18500 || own.Extra != 77000 {
		t.Errorf("the page's %+v", own)
	}
	if own := page.Goals[0].Own; own == nil || *own != (model.GoalSums{Price: 90000, Saved: 6000, Saving: 1500, Room: 20000}) {
		t.Errorf("the goal's %+v", own)
	}
	if page := h.goals(h.alex); page.Own != nil || page.Goals[0].Own != nil {
		t.Errorf("given %+v and %+v beside figures that are the budget's", page.Own, page.Goals[0].Own)
	}
}

func TestGoalsAnAmountLeftAsShownStaysAsStored(t *testing.T) {
	t.Parallel()
	h := seenInPounds(t)
	h.goal(90000, 1005, "2027-05-10", 0)
	row := h.goals(h.sam).Goals[0]
	if got := h.saving(h.sam, row.ID, model.GoalSavingInput{Amount: &row.Saving}); got.Own.Saving != 1005 {
		t.Errorf("shown %d, set again it is %d", row.Saving, got.Own.Saving)
	}
}

func TestGoalsSavingWhatIsShownAsRemainingFinishesAtOnce(t *testing.T) {
	t.Parallel()
	h := seenInPounds(t)
	h.goal(1000, 0, "2027-05-10", 3)
	row := h.goals(h.sam).Goals[0]
	left := row.Price - row.Saved
	if got := h.saving(h.sam, row.ID, model.GoalSavingInput{Amount: &left}); got.Periods != 1 {
		t.Errorf("saving the %d shown as remaining of %+v takes %d periods", left, *got.Own, got.Periods)
	}
}

// Last week left €10.05 of its €200, which shows as £8.38, itself €10.06.
func TestGoalsPuttingInTheLeftoversFigurePutsInTheLeftover(t *testing.T) {
	t.Parallel()
	h := seenInPounds(t, bought("2027-04-28", "1111", 18995))
	h.goal(90000, 0, "2027-05-10", 0)
	page := h.goals(h.sam)
	if page.Leftover == nil || page.Own.Leftover != 1005 {
		t.Fatalf("leftover %+v of %+v", page.Leftover, page.Own)
	}
	if got := h.move(h.sam, page.Goals[0].ID, model.AskPutIn, page.Leftover.Amount); got.After.Own.Saved != 1005 {
		t.Errorf("put in %d", got.After.Own.Saved)
	}
}

// eurosAndPounds are the rates asked each way, which need not multiply to one.
type eurosAndPounds struct{ pounds, euros float64 }

func (eurosAndPounds) Wake() {}

func (r eurosAndPounds) Rate(_ context.Context, from, _ string, day model.Date) (model.Rate, error) {
	if from == "EUR" {
		return model.Rate{Value: r.pounds, Day: day}, nil
	}
	return model.Rate{Value: r.euros, Day: day}, nil
}

// The page is given one rate, and divides by it what a person types.
func TestGoalsATypedAmountIsTakenAtTheRateAmountsAreShownAt(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	h.with(eurosAndPounds{0.4, 2.6})
	h.currency(h.sam, "GBP")
	h.add(h.sam, thing("Boat", 1000))
	if got := h.goals(h.alex).Goals[0].Price; got != 2500 {
		t.Errorf("£10.00 at 40p a euro is kept as %d", got)
	}
}

// A pound worth two and a half euros: €2.51 a week shows as £1.00, which is €2.50.
func TestGoalsAnAmountOfferedForADayReachesItInACoarserCurrency(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	h.with(eurosAndPounds{0.4, 2.5})
	h.currency(h.sam, "GBP")
	boat := thing("Boat", 1701)
	boat.Target = "2027-09-01"
	got, err := h.SuggestGoalPlan(t.Context(), h.sam, model.GoalPlanAsk{Name: boat.Name, Price: boat.Price, Target: boat.Target})
	h.must(err)
	if o := got.Options[0]; o.Finish > boat.Target {
		t.Errorf("planned %+v", o)
	}
	if s := h.add(h.sam, boat).Suggested; s == nil || s.Finish > boat.Target {
		t.Errorf("suggested %+v", s)
	}
}

// offeredBy are the amounts to start from that a plan's options hold.
func offeredBy(options []model.GoalOption) []model.GoalPreset {
	var out []model.GoalPreset
	for _, o := range options {
		if o.Kind != "" {
			out = append(out, model.GoalPreset{Kind: o.Kind, Amount: o.Amount})
		}
	}
	return out
}

func TestGoalsAGoalsRowOffersWhatAPlanOffersForItsPrice(t *testing.T) {
	t.Parallel()
	for name, rates := range map[string]model.Rates{
		"a pound worth more than a euro": dayRates{day: "2027-05-04"},
		// Here an amount does not come back from the budget's cents as it was shown.
		"a pound worth less than a euro": eurosAndPounds{1.17, 1 / 1.17},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := goalHome(t)
			h.with(rates)
			h.currency(h.sam, "GBP")
			for _, p := range []model.Person{h.alex, h.sam} {
				for _, price := range []model.Cents{200, 1000, 500000} {
					plan, err := h.SuggestGoalPlan(t.Context(), p, model.GoalPlanAsk{Name: "Canoe", Price: price})
					h.must(err)
					row := h.add(p, thing("Canoe", price))
					if want := offeredBy(plan.Options); len(want) < 2 || !slices.Equal(row.Presets, want) {
						t.Errorf("%s, price %d: the row offers %v, the plan %v", row.Currency.Code, price, row.Presets, want)
					}
				}
			}
		})
	}
}

func TestGoalsAGoalThatSavesIsOfferedByItsOwnRoom(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	g := thing("Canoe", 900000)
	g.Saving = 19000 // of the €200, which leaves a new goal €10
	row := h.add(h.alex, g)
	if len(row.Presets) != 3 || row.Presets[2].Amount != 3000 {
		t.Errorf("offered %v", row.Presets)
	}
}

func TestGoalsNoPresetsAreOfferedWhereNothingCanBeSavedEachPeriod(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	done := h.add(h.alex, thing("Tent", 900))
	h.move(h.alex, done.ID, model.AskPutIn, 900)
	got := h.add(h.alex, thing("Bike", 90000))
	_, err := h.MarkGoalBought(t.Context(), h.alex, got.ID, model.GoalBoughtInput{})
	h.must(err)
	all := thing("Canoe", 900000)
	all.Saving = 20000
	h.add(h.alex, all)
	h.add(h.alex, thing("Boat", 50000)) // no room is left for it
	for _, row := range h.goals(h.alex).Goals {
		if row.Presets == nil || (row.Name != "Canoe") != (len(row.Presets) == 0) {
			t.Errorf("%s (%s) is offered %#v", row.Name, row.State, row.Presets)
		}
	}
}

func TestGoalsPresetsTellAMemberNothingPastTheirLookBack(t *testing.T) {
	t.Parallel()
	// Three closed weeks that each left €20 of the €200.
	h := goalHome(t, bought("2027-04-13", "1111", 18000), bought("2027-04-20", "1111", 18000), bought("2027-04-27", "1111", 18000))
	h.add(h.alex, thing("Canoe", 900000))
	h.limit(h.sam, model.LookBackPeriod)
	for _, c := range []struct {
		person   model.Person
		balanced model.Cents
	}{
		{h.alex, 1000},
		{h.sam, 2000}, // as with no history: a tenth of the budget
	} {
		plan, err := h.SuggestGoalPlan(t.Context(), c.person, model.GoalPlanAsk{Name: "Canoe", Price: 900000})
		h.must(err)
		for _, offer := range [][]model.GoalPreset{h.goals(c.person).Goals[0].Presets, offeredBy(plan.Options)} {
			if len(offer) != 3 || offer[1].Amount != c.balanced {
				t.Errorf("%s is offered %v, want %d in the middle", c.person.Name, offer, c.balanced)
			}
		}
	}
}

// overCommitted has goals saving these amounts, added in this order, of a weekly budget since lowered.
func overCommitted(t *testing.T, budget model.Cents, saving ...model.Cents) (*home, []int64) {
	t.Helper()
	h := goalHome(t)
	ids := make([]int64, len(saving))
	for i, each := range saving {
		g := thing("Canoe", 900000)
		g.Saving = each
		ids[i] = h.add(h.alex, g).ID
	}
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Amount: budget, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}}}, nil
	}))
	return h, ids
}

func TestGoalsASavingIsLoweredThoughTheBudgetNowLeavesItNoRoom(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		each model.Cents // of the goal saving after it, so that the first takes 5000 of 10000
		room model.Cents // the first goal's before anything is changed
	}{
		"no room at all":                {15000, 5000},
		"room below what it is set for": {8000, 5000},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, ids := overCommitted(t, 10000, 5000, c.each)
			if row := h.goals(h.alex).Goals[0]; row.Room != c.room {
				t.Errorf("the page is told it can save %d", row.Room)
			}
			more, less := model.Cents(7000), model.Cents(4000)
			if got := h.saving(h.alex, ids[0], model.GoalSavingInput{Amount: &more}); got.Saving != 5000 {
				t.Errorf("raised to %d", got.Saving)
			}
			if got := h.saving(h.alex, ids[0], model.GoalSavingInput{Amount: &less}); got.Saving != less {
				t.Errorf("lowered to %d", got.Saving)
			}
		})
	}
}

func TestGoalsALaterDayLowersASavingWithNoRoom(t *testing.T) {
	t.Parallel()
	h, ids := overCommitted(t, 10000, 5000, 15000)
	day := model.Date("2040-01-02")
	if got := h.saving(h.alex, ids[0], model.GoalSavingInput{Target: &day}); got.Saving >= 5000 || got.Saving <= 0 || got.Finish > day {
		t.Errorf("saving %d, finishing %s", got.Saving, got.Finish)
	}
}

// The first goal takes all of the lowered budget, so the second takes nothing and has no room.
func TestGoalsASavingThatTakesNothingIsStillLowered(t *testing.T) {
	t.Parallel()
	h, ids := overCommitted(t, 8000, 10000, 5000)
	more, less := model.Cents(6000), model.Cents(3000)
	if _, err := h.SetGoalSaving(t.Context(), h.alex, ids[1], model.GoalSavingInput{Amount: &more}); !errors.Is(err, model.ErrNoRoom) {
		t.Errorf("raising it got %v", err)
	}
	if got := h.saving(h.alex, ids[1], model.GoalSavingInput{Amount: &less}); got.Saving != less {
		t.Errorf("lowered to %d", got.Saving)
	}
}

func TestGoalsAPausedGoalIsNotResumedIntoNoRoom(t *testing.T) {
	t.Parallel()
	h, ids := overCommitted(t, 20000, 5000, 15000)
	paused, resume, less := true, false, model.Cents(1000)
	h.saving(h.alex, ids[0], model.GoalSavingInput{Paused: &paused})
	h.saving(h.alex, ids[1], model.GoalSavingInput{Amount: new(model.Cents(20000))})
	for name, in := range map[string]model.GoalSavingInput{"resumed": {Paused: &resume}, "set less": {Amount: &less}} {
		if _, err := h.SetGoalSaving(t.Context(), h.alex, ids[0], in); !errors.Is(err, model.ErrNoRoom) {
			t.Errorf("%s got %v", name, err)
		}
	}
}

// A page drawn without a rate takes what is typed as the budget's currency. A rate that arrives before the save would
// have it read as the person's.
func TestGoalsAnAmountTypedInAnotherCurrencyThanItWouldBeReadInIsRefused(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	ctx := t.Context()
	h.add(h.sam, thing("Boat", 90000))
	h.with(dayRates{day: "2027-05-04"})
	h.currency(h.sam, "GBP")
	row := h.goals(h.sam).Goals[0]
	before := h.goals(h.alex).Goals
	refused := func(what string, err error) {
		t.Helper()
		if !errors.Is(err, model.ErrChanged) {
			t.Errorf("%s: %v", what, err)
		}
	}

	added := thing("Tent", 1000)
	added.Currency = "EUR"
	_, err := h.AddGoal(ctx, h.sam, added)
	refused("a new goal", err)
	_, err = h.ChangeGoal(ctx, h.sam, row.ID, model.GoalEdit{Was: row.GoalDetails, GoalDetails: row.GoalDetails, Currency: "EUR"})
	refused("an edit", err)
	amount := model.Cents(500)
	_, err = h.SetGoalSaving(ctx, h.sam, row.ID, model.GoalSavingInput{Amount: &amount, Currency: "EUR"})
	refused("a saving", err)
	put := model.GoalMoneyInput{Kind: model.AskPutIn, Amount: 100, Currency: "EUR"}
	_, err = h.MoveGoalMoney(ctx, h.sam, row.ID, put)
	refused("a put-in", err)
	if got := h.goals(h.alex).Goals; !reflect.DeepEqual(got, before) {
		t.Errorf("written all the same: %+v", got)
	}

	put.Currency = "GBP"
	_, err = h.MoveGoalMoney(ctx, h.sam, row.ID, put)
	h.must(err)
}

// The week from Monday the 10th begins between the store's reading of the clock and the view's.
func TestGoalsAChangeGoesByTheMomentWhatWasDueWasSavedAt(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	g := thing("Canoe", 90000)
	g.Saving = 2000
	id := h.add(h.alex, g).ID
	h.now = time.Date(2027, 5, 9, 23, 0, 0, 0, time.UTC) // midnight in Dublin
	h.store.SetClock(func() time.Time { return h.now.Add(-time.Second) })
	amount := model.Cents(3000)
	h.saving(h.alex, id, model.GoalSavingInput{Amount: &amount})
	_, stored, err := h.store.ReadGoals(t.Context())
	h.must(err)
	if got := stored.Rates[len(stored.Rates)-1]; got.From != "2027-05-10" {
		t.Errorf("saved for on Sunday, the change holds from %s", got.From)
	}
}

func TestGoalsADateThatHasPassedStaysButCannotBeSet(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	g := thing("Canoe", 3000)
	g.Target = "2027-05-20"
	row := h.add(h.alex, g)
	h.now = h.now.AddDate(0, 1, 0)
	passed, other := row.Target, model.Date("2027-05-21")

	// The page's sheets send the date the goal has along with what they change.
	to := row.GoalDetails
	to.Name = "Kayak"
	if _, err := h.ChangeGoal(t.Context(), h.alex, row.ID, model.GoalEdit{GoalDetails: to, Was: row.GoalDetails}); err != nil {
		t.Errorf("renaming an over-date goal: %v", err)
	}
	h.saving(h.alex, row.ID, model.GoalSavingInput{Amount: ptr(model.Cents(100)), Target: &passed})

	was := to
	to.Target = other
	_, err := h.ChangeGoal(t.Context(), h.alex, row.ID, model.GoalEdit{GoalDetails: to, Was: was})
	refusedField(t, err, "target")
	for _, in := range []model.GoalSavingInput{{Target: &passed}, {Target: &other, Amount: ptr(model.Cents(100))}} {
		_, err = h.SetGoalSaving(t.Context(), h.alex, row.ID, in)
		refusedField(t, err, "target")
	}
}

func TestGoalsWhatMayBePickedCarriesTheNamesGivenToItsAccountAndCard(t *testing.T) {
	t.Parallel()
	h, _, recent, canoe, _ := shopping(t)
	h.must(h.store.NameAccount(t.Context(), h.alex, "main", "Household pot"))
	h.must(h.store.SetAccountIcon(t.Context(), h.alex, "main", "house"))
	h.must(h.store.NameCard(t.Context(), "1111", "Food card"))
	for _, p := range []model.Person{h.alex, h.sam} {
		list, err := h.GoalPurchases(t.Context(), p, canoe)
		h.must(err)
		one := list.Purchases[0]
		if one.ID != recent || one.Account != "Household pot" || one.AccountIcon != "house" || !strings.Contains(asJSON(t, one), "Food card") {
			t.Errorf("%s may pick %s", p.Name, asJSON(t, one))
		}
	}
}

func TestGoalsANameHoldsOnlyWhatShows(t *testing.T) {
	t.Parallel()
	h := goalHome(t)
	for _, name := range []string{"\u200b", "\u202e", "\u3164 \u200d"} {
		_, err := h.AddGoal(t.Context(), h.alex, thing(name, 100))
		refusedField(t, err, "name")
	}
	want := "Canoe \U0001f468\u200d\U0001f373"
	if got := h.add(h.alex, thing("\u202e"+want+"\u2069", 100)).Name; got != want {
		t.Errorf("the goal is called %q, want %q", got, want)
	}
}

func TestGoalsShowTheSameExtraAsHomeAndAllOfItCanBePutIn(t *testing.T) {
	t.Parallel()
	// At 23 pence the euro, what the other parts leave of the balance is a penny off Extra's own translation:
	// one above it in the first state and one below in the second.
	for _, c := range []struct{ balance, saved model.Cents }{{100003, 49}, {100000, 50}} {
		h := goalHome(t)
		h.read(h.connection(), counted("main", c.balance, bought("2027-05-03", "1111", 3000)))
		h.goal(c.saved, 0, "2027-05-03", c.saved)
		h.with(pence{})
		h.currency(h.sam, "GBP")
		home, goals := h.period(h.sam, 0).Period.Now.Extra, h.goals(h.sam).Extra
		if goals != home {
			t.Errorf("Goals shows Extra %d, Home %d", goals, home)
		}
		suggested, err := h.SuggestGoalPlan(t.Context(), h.sam, model.GoalPlanAsk{Name: "Tent", Price: home})
		h.must(err)
		if suggested.Extra != home || !suggested.BuyNow {
			t.Errorf("a new goal is told Extra %d, buy now %v, Home %d", suggested.Extra, suggested.BuyNow, home)
		}
		row := h.add(h.sam, thing("Canoe", 90000))
		h.move(h.sam, row.ID, model.AskPutIn, home)
		if left := h.goals(h.alex).Extra; left != 0 {
			t.Errorf("all of Extra put in leaves %d", left)
		}
	}
}
