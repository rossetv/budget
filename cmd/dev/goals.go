package main

import (
	"context"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
)

// goalsHome is a household that saves up for things, with 150 to spend each week from Monday.
type goalsHome struct {
	balance model.Cents
	today   []model.Cents // each purchase of today
	// left is what each of the last weeks had left of its budget, last week first. Without any, tracking
	// begins this Monday.
	left     []model.Cents
	noBudget bool
	joined   []string // who is there beside Alex, Sam and Jamie
	gone     string   // one who put money in and has since been removed
	goals    []pretendGoal
}

type pretendGoal struct {
	name     string
	price    model.Cents
	category int64
	note     string
	wanted   int // days from this week's Monday to the day it is wanted by; 0 for none
	owners   []string
	putIn    []gift
	weekly   model.Cents // saved each week since last Monday
	later    bool        // weekly starts next Monday instead
	paused   model.Cents // the weekly amount a pause stopped
}

type gift struct {
	ago    int // days before this week's Monday
	amount model.Cents
	by     string
}

var everyone = []string{"Alex", "Sam", "Jamie"}

// noOffer is weeks that usually leave something, the last of which left nothing to offer.
func noOffer() []model.Cents { return []model.Cents{0, 38_00, 38_00, 38_00} }

func usualGoals() goalsHome {
	return goalsHome{
		balance: 700_00,
		today:   []model.Cents{5_70, 2_10, 4_60},
		left:    []model.Cents{48_70, 38_00, 38_00, 30_00},
		goals: []pretendGoal{
			{
				name: "Washing machine", price: 520_00, category: model.CategoryHome, note: "the quiet one, 8 kg", wanted: 105, owners: everyone,
				putIn: []gift{{21, 245_00, "Alex"}, {6, 80_00, "Sam"}}, weekly: 10_00,
			},
			{name: "Standing desk", price: 240_00, category: model.CategoryShopping, owners: []string{"Jamie"}, putIn: []gift{{20, 110_00, "Jamie"}}, weekly: 5_00},
			{name: "Summer trip", price: 900_00, category: model.CategoryTravel, wanted: 201, owners: []string{"Alex", "Sam"}},
		},
	}
}

// mainNextGoals has the summer trip saving from next Monday.
func mainNextGoals() goalsHome {
	g := usualGoals()
	g.goals[2].weekly, g.goals[2].later = 32_15, true
	return g
}

func emptyGoals() goalsHome {
	g := usualGoals()
	g.balance, g.goals = 235_00, nil
	return g
}

func noBudgetGoals() goalsHome {
	return goalsHome{
		balance: 610_00, today: []model.Cents{12_60, 4_40, 6_00}, noBudget: true,
		goals: []pretendGoal{{name: "New bike", price: 450_00, category: model.CategoryTransport, owners: []string{"Alex"}, putIn: []gift{{3, 60_00, "Alex"}}}},
	}
}

func manyGoals() goalsHome {
	g := usualGoals()
	g.balance, g.gone = 1952_60, "Max"
	alexAndSam := []string{"Alex", "Sam"}
	g.goals = append(g.goals,
		pretendGoal{name: "Winter tyres", price: 360_00, category: model.CategoryTransport, wanted: 35, owners: alexAndSam, putIn: []gift{{30, 285_00, "Sam"}}, weekly: 10_00},
		pretendGoal{name: "Birthday bike for Jamie", price: 280_00, category: model.CategoryOther, wanted: 70, owners: alexAndSam, putIn: []gift{{25, 80_00, "Alex"}}, weekly: 5_00},
		pretendGoal{name: "Piano lessons", price: 180_00, category: model.CategoryEntertainment, owners: []string{"Jamie"}, putIn: []gift{{40, 40_00, "Jamie"}}, paused: 5_00},
		pretendGoal{name: "New glasses", price: 320_00, category: model.CategoryHealth, wanted: -14, owners: []string{"Sam"}, putIn: []gift{{50, 210_00, "Sam"}}},
		pretendGoal{name: "Sofa", price: 1200_00, category: model.CategoryHome, owners: everyone, putIn: []gift{{45, 250_00, "Alex"}}},
		pretendGoal{name: "Camera lens", price: 150_00, category: model.CategoryOther, owners: []string{"Sam"}, putIn: []gift{{35, 150_00, "Sam"}}},
		pretendGoal{name: "Garden shed", price: 600_00, owners: []string{"Alex"}, putIn: []gift{{80, 80_00, "Max"}}},
		pretendGoal{name: "Concert tickets", price: 220_00, category: model.CategoryEntertainment, wanted: 145, owners: []string{"Alex"}, putIn: []gift{{15, 60_00, "Alex"}}},
		pretendGoal{name: "Hiking boots", price: 160_00, category: model.CategoryShopping, wanted: 98, owners: []string{"Jamie"}, putIn: []gift{{10, 130_00, "Jamie"}}, weekly: 5_00},
	)
	return g
}

// kztGoals is kept in euros and shown in tenge.
func kztGoals() goalsHome {
	return goalsHome{
		balance: 730_00, today: []model.Cents{22_30, 6_10, 11_60},
		goals: []pretendGoal{
			{name: "Headphones", price: 120_00, category: model.CategoryShopping, owners: []string{"Alex"}},
			{name: "Weekend in Almaty", price: 600_00, category: model.CategoryTravel, owners: []string{"Alex", "Sam"}, putIn: []gift{{11, 60_00, "Sam"}}, weekly: 15_00},
		},
	}
}

func laterGoals() goalsHome {
	g := usualGoals()
	g.balance, g.left = 845_00, noOffer()
	washing, desk := g.goals[0], g.goals[1]
	washing.wanted, washing.owners, washing.putIn = 28, []string{"Alex"}, []gift{{21, 390_00, "Alex"}, {6, 80_00, "Sam"}}
	g.goals = []pretendGoal{
		{name: "Piano", price: 180_00, category: model.CategoryEntertainment, wanted: 1806, owners: []string{"Alex"}, weekly: 60, later: true},
		washing, desk,
	}
	return g
}

func neverGoals() goalsHome {
	g := usualGoals()
	g.balance, g.left = 581_00, noOffer()
	g.goals = []pretendGoal{
		{name: "Piano", price: 180_00, category: model.CategoryEntertainment, owners: []string{"Alex"}, weekly: 50, later: true},
		{name: "Boat", price: 900_00, category: model.CategoryTravel, owners: []string{"Alex"}, putIn: []gift{{12, 1_00, "Alex"}}, paused: 5_00},
		g.goals[0],
	}
	return g
}

func twelveGoals() goalsHome {
	g := usualGoals()
	g.balance, g.left, g.goals = 1465_00, noOffer(), nil
	names := []string{"Piano", "Sofa", "Boat", "Winter tyres", "Bike", "Camera lens", "Standing desk", "Garden shed", "Summer trip", "Hiking boots", "Concert tickets", "New glasses"}
	categories := []int64{
		model.CategoryEntertainment, model.CategoryHome, model.CategoryTravel, model.CategoryTransport, model.CategoryTransport, model.CategoryShopping,
		model.CategoryShopping, model.CategoryHome, model.CategoryTravel, model.CategoryShopping, model.CategoryEntertainment, model.CategoryHealth,
	}
	for i, name := range names {
		p := pretendGoal{name: name, price: model.Cents(180_00 + i*90_00), category: categories[i], owners: []string{"Alex"}}
		if i%3 == 0 {
			p.wanted, p.owners = 259, []string{"Alex", "Sam"}
		}
		if i%4 != 3 {
			p.weekly = []model.Cents{60, 3_00, 10_00}[i%3] + model.Cents(i%4*50)
		}
		p.putIn = []gift{{20, model.Cents(20_00+i*15_00) - 2*p.weekly, "Alex"}}
		g.goals = append(g.goals, p)
	}
	return g
}

func fullGoals() goalsHome {
	g := usualGoals()
	g.goals[2].weekly, g.goals[2].later = 135_00, true
	return g
}

func overspentGoals() goalsHome {
	g := usualGoals()
	g.balance, g.today = 440_00, []model.Cents{98_40, 21_60, 42_00}
	return g
}

// shortGoals has less in the bank than the goals hold, with the week's budget not passed.
func shortGoals() goalsHome {
	g := usualGoals()
	g.balance = 440_00
	return g
}

func longGoals() goalsHome {
	g := usualGoals()
	g.goals[2].name, g.goals[2].owners = "Family holiday to the lakes, July, all 4", everyone
	return g
}

func fiveGoals() goalsHome {
	g := usualGoals()
	g.joined = []string{"Dominique", "Ed"}
	g.goals[0].owners = append(slices.Clone(everyone), g.joined...)
	return g
}

// reachedGoals has the desk 5 short of its price.
func reachedGoals() goalsHome {
	g := usualGoals()
	g.balance = 815_00
	g.goals[1].putIn = []gift{{20, 225_00, "Jamie"}}
	return g
}

func saving(what func() goalsHome) func(context.Context, *household) error {
	return func(ctx context.Context, h *household) error { return h.saveUp(ctx, what()) }
}

// inTengeForAlex shows Alex the goals in tenge, at made-up rates; the rate source soon replaces today's.
func inTengeForAlex(ctx context.Context, h *household) error {
	if err := h.saveUp(ctx, kztGoals()); err != nil {
		return err
	}
	today := model.DateOf(h.start.In(devbank.Zone))
	for back := range 30 {
		rates := model.DayRates{Day: today.AddDays(-back), PerUnit: map[string]float64{"EUR": 520}}
		if err := h.store.SaveRates(ctx, rates, false); err != nil {
			return err
		}
	}
	admin, err := h.store.PersonByEmail(ctx, alex)
	if err != nil {
		return err
	}
	tenge := "KZT"
	return h.store.ChangePerson(ctx, admin.ID, model.PersonChange{Currency: &tenge})
}

// weekdayFromMonday is 0 on a Monday.
func (h *household) weekdayFromMonday() int {
	return (int(h.start.In(devbank.Zone).Weekday()) + 6) % 7
}

// purchasesOf is Example Bank with these purchases and no others.
func (h *household) purchasesOf(home goalsHome) devbank.Ledger {
	l := devbank.First()
	var made []time.Time
	buy := func(ref string, at time.Time, amount model.Cents) {
		l = l.Again(ref, at, amount)
		made = append(made, at)
	}
	// Times on the ledger's own day, which moves to the household's.
	todays := []struct {
		ref          string
		hour, minute int
	}{{"6bc70a86", 8, 45}, {"6bd5c204", 10, 30}, {"6bcf396e", 12, 10}}
	for i, amount := range home.today {
		buy(todays[i].ref, in2027(time.May, 4, todays[i].hour, todays[i].minute), amount)
	}
	for i, left := range home.left {
		spent := 150_00 - left
		if i == 0 {
			for _, g := range home.goals {
				if !g.later {
					spent -= g.weekly
				}
			}
		}
		tuesday := in2027(time.May, 4, 11, 0).AddDate(0, 0, -(h.weekdayFromMonday() + 7*i + 6))
		buy("6bc70a86", tuesday, spent)
	}
	slices.SortFunc(made, time.Time.Compare)
	from := time.Unix(0, 0)
	for _, at := range made {
		l = l.Without(from, at)
		from = at.Add(time.Second)
	}
	return l.Without(from, in2027(time.December, 31, 0, 0)).WithBalance(home.balance)
}

func (h *household) saveUp(ctx context.Context, home goalsHome) error {
	if err := h.connect(ctx, h.start, h.purchasesOf(home)); err != nil {
		return err
	}
	today := model.DateOf(h.start.In(devbank.Zone))
	monday := today.AddDays(-h.weekdayFromMonday())
	if !home.noBudget {
		// Typed in from weeks back, so that the weeks gone by had it too.
		if err := h.store.ChangeBudgets(ctx, func(model.Ledger) (model.BudgetPlan, error) {
			return model.BudgetPlan{Budgets: []model.BudgetItem{{First: monday.AddDays(-70), Budget: model.Budget{
				Amount: 150_00, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1},
			}}}}, nil
		}); err != nil {
			return err
		}
	}
	if err := h.reader.SetTracking(ctx, monday.AddDays(-7*len(home.left))); err != nil {
		return err
	}
	ids, err := h.join(ctx, home)
	if err != nil {
		return err
	}
	rates, err := h.addGoals(ctx, home.goals, ids, monday)
	if err != nil {
		return err
	}
	// The rates go in together: the first change after one of them settles the weeks up to now for good.
	for _, w := range []model.GoalWrites{{Rates: rates}, {}} {
		if _, err := h.store.ChangeGoals(ctx, func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) { return w, nil }); err != nil {
			return err
		}
	}
	if home.gone != "" {
		return h.store.RemovePerson(ctx, ids[home.gone])
	}
	return nil
}

// join adds the others of the household, and gives everyone's id by name.
func (h *household) join(ctx context.Context, home goalsHome) (map[string]int64, error) {
	joining := home.joined
	if home.gone != "" {
		joining = append(slices.Clone(joining), home.gone)
	}
	for _, name := range joining {
		if _, err := h.store.AddPerson(ctx, model.NewPerson{Name: name, Email: name + "@example.com", LookBack: model.LookBackMonth}); err != nil {
			return nil, err
		}
	}
	people, err := h.store.People(ctx)
	if err != nil {
		return nil, err
	}
	ids := map[string]int64{}
	for _, p := range people {
		ids[p.Name] = p.ID
	}
	return ids, nil
}

// addGoals adds each goal with what was put in, and gives what they are to save, which is not written yet.
func (h *household) addGoals(ctx context.Context, goals []pretendGoal, ids map[string]int64, monday model.Date) ([]model.GoalRate, error) {
	var rates []model.GoalRate
	for _, p := range goals {
		g := model.Goal{
			GoalDetails: model.GoalDetails{Name: p.name, Price: p.price, Category: p.category, Note: p.note},
			Currency:    "EUR",
		}
		if p.wanted != 0 {
			g.Target = monday.AddDays(p.wanted)
		}
		for _, name := range p.owners {
			g.Owners = append(g.Owners, ids[name])
		}
		added := 7 // days before this Monday: as old as its first money, or last week's
		var moves []model.GoalMove
		for _, in := range p.putIn {
			added = max(added, in.ago)
			moves = append(moves, model.GoalMove{Day: monday.AddDays(-in.ago), Kind: model.MovePutIn, Amount: in.amount, Person: ids[in.by], Name: in.by})
		}
		g.Added = h.start.AddDate(0, 0, -h.weekdayFromMonday()-added)
		id, err := h.store.ChangeGoals(ctx, func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) {
			return model.GoalWrites{Add: &g, Moves: moves}, nil
		})
		if err != nil {
			return nil, err
		}
		rate := model.GoalRate{Goal: id, From: monday.AddDays(-7), Amount: p.weekly, Every: model.Weekly}
		switch {
		case p.paused != 0:
			rate.From, rate.Resume = monday, p.paused
		case p.later:
			rate.From = monday.AddDays(7)
		case p.weekly == 0:
			continue
		}
		rates = append(rates, rate)
	}
	return rates, nil
}
