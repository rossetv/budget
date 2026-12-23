package rules

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func TestAheadFollowsThePlannedBudgetsFromTheEndOfTheCurrentPeriod(t *testing.T) {
	t.Parallel()
	weekly := func(first model.Date, day int, amount model.Cents) model.BudgetItem {
		return model.BudgetItem{First: first, Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: day}}}
	}
	// Tuesday 4 May, in a week from Friday; from Wednesday the 12th another amount, in weeks from Monday.
	l := model.Ledger{
		Accounts: []model.Account{{Hash: "main", Currency: "EUR", Counts: true}},
		Budgets:  []model.BudgetItem{weekly("", 5, 36500), weekly("2027-05-12", 1, 40000)},
	}
	got := New(l, time.Date(2027, 5, 4, 12, 0, 0, 0, time.UTC)).Ahead("2027-05-17")
	want := []struct {
		first, last model.Date
		budget      model.Cents
	}{
		{"2027-05-07", "2027-05-11", 36500},
		{"2027-05-12", "2027-05-16", 40000},
		{"2027-05-17", "2027-05-23", 40000},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if p := got[i]; p.First != w.first || p.Last != w.last || p.Budget == nil || *p.Budget != w.budget {
			t.Errorf("%d: %s to %s budget %v, want %+v", i, p.First, p.Last, p.Budget, w)
		}
	}
}

func TestAheadCountsAPeriodWithoutABudgetAtTheSameAmountADay(t *testing.T) {
	t.Parallel()
	byHand := func(amount model.Cents, every model.Length, day int) model.BudgetItem {
		return model.BudgetItem{Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: every, Day: day}}}
	}
	// A matched budget with no transfer to follow has no amount.
	matched := func(first model.Date, every model.Length, day int) model.BudgetItem {
		return model.BudgetItem{First: first, Budget: model.Budget{Matched: true, Rhythm: model.Rhythm{Every: every, Day: day}}}
	}
	later := func(first model.Date, amount model.Cents, every model.Length, day int) model.BudgetItem {
		item := byHand(amount, every, day)
		item.First = first
		return item
	}
	for _, c := range []struct {
		name  string
		items []model.BudgetItem
		until model.Date
		want  map[model.Date]model.Cents // by the first day of the period
	}{
		{"weekly to monthly", []model.BudgetItem{byHand(36500, model.Weekly, 1), matched("2027-05-10", model.Monthly, 1)}, "2027-06-01",
			map[model.Date]model.Cents{"2027-05-10": 114714, "2027-06-01": 156429}},
		{"monthly to weekly", []model.BudgetItem{byHand(310000, model.Monthly, 1), matched("2027-05-17", model.Weekly, 1)}, "2027-05-17",
			map[model.Date]model.Cents{"2027-05-17": 70000}},
		{"the same rhythm", []model.BudgetItem{byHand(36500, model.Weekly, 1), matched("2027-05-10", model.Weekly, 1)}, "2027-05-10",
			map[model.Date]model.Cents{"2027-05-10": 36500}},
		{"a month that begins part way", []model.BudgetItem{byHand(310000, model.Monthly, 1), later("2027-05-17", 620000, model.Monthly, 1)}, "2027-05-17",
			map[model.Date]model.Cents{"2027-05-17": 300000}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			l := model.Ledger{Accounts: []model.Account{{Hash: "main", Currency: "EUR", Counts: true}}, Budgets: c.items}
			got := map[model.Date]*model.Cents{}
			for _, p := range New(l, time.Date(2027, 5, 4, 12, 0, 0, 0, time.UTC)).Ahead(c.until) {
				got[p.First] = p.Budget
			}
			for first, want := range c.want {
				if b := got[first]; b == nil || *b != want {
					t.Errorf("the period from %s has %v, want %d", first, b, want)
				}
			}
		})
	}
}

// Goals take from each period to come as they will once it is here: a goal stops at its price, the whole budget is
// the most they take, and nothing is taken yet by looking.
func TestAheadGivesWhatGoalsWillLeaveOfEachPeriod(t *testing.T) {
	s := newSaver(t)
	s.goal(5000, "2026-03-16", 2000)
	s.goal(90000, "2026-03-30", 14000)
	r := s.on("2026-03-11 12:00")
	now, due := r.Now(), r.Due()
	for range 2 {
		var got []model.Cents
		for _, p := range r.Ahead("2026-04-06") {
			got = append(got, *p.Budget)
		}
		if want := []model.Cents{13000, 13000, 0, 1000}; !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	}
	if *now.NextBudget != 13000 || !reflect.DeepEqual(r.Now(), now) || !reflect.DeepEqual(r.Due(), due) {
		t.Errorf("before %+v, after %+v", now, r.Now())
	}
}

func TestAheadGivesTheBudgetsThePeriodsHaveOnceTheyCome(t *testing.T) {
	for seed := range uint64(40) {
		random := rand.New(rand.NewPCG(seed, 2))
		s := newSaver(t)
		s.Budgets = []model.BudgetItem{weeklyFrom("", 1, model.Cents(1+random.IntN(20000)))}
		if random.IntN(2) == 0 {
			s.Budgets = append(s.Budgets, weeklyFrom("2026-03-25", 3, model.Cents(1+random.IntN(20000))))
		}
		for range 1 + random.IntN(4) {
			s.goal(model.Cents(1+random.IntN(40000)), model.Date("2026-03-02").AddDays(7*random.IntN(4)), model.Cents(1+random.IntN(9000)))
		}
		planned := s.on("2026-03-04 12:00").Ahead("2026-04-15")
		come := s.on("2026-04-15 12:00")
		for _, p := range planned {
			if got := come.Period(come.Ago(p.First)); got.First != p.First || *got.Budget != *p.Budget || got.Saving != p.Saving {
				t.Errorf("seed %d: %s planned at %d less %d, came at %d less %d", seed, p.First, *p.Budget, p.Saving, *got.Budget, got.Saving)
			}
		}
	}
}

func TestAheadSharesWhatGoalsLeaveOfAMonthOverTheDaysItHas(t *testing.T) {
	s := newSaver(t)
	// From 17 to 31 May, 15 of the 31 days of a month of €620.
	s.Budgets = []model.BudgetItem{monthlyFrom("", 62000), monthlyFrom("2026-05-17", 62000)}
	s.goal(900000, "", 0)
	s.rate(1, "2026-05-01", 31000, model.Monthly)
	p := s.on("2026-05-04 12:00").Ahead("2026-05-17")[0]
	if *p.Budget != 15000 || p.Saving != 15000 || !p.Share {
		t.Errorf("%d less %d, a share %v", *p.Budget, p.Saving, p.Share)
	}
}

func TestAheadBeginsWithTheNextBudgetTheMainPageGives(t *testing.T) {
	s := newSaver(t)
	// Set by hand until a transfer that has come every week takes over, which brings another amount.
	s.weekly("2026-01-05", "07:10", 20000, 20000, 20000, 20000, 20000, 20000, 20000, 20000, 20000, 20000)
	s.Budgets = append(s.Budgets, model.BudgetItem{First: "2026-03-16", Budget: model.Budget{Matched: true, Rhythm: model.DefaultRhythm}})
	s.goal(90000, "2026-03-16", 2000)
	r := s.on("2026-03-11 12:00")
	next := r.Now().NextBudget
	if p := r.Ahead("2026-03-16")[0]; next == nil || p.Budget == nil || *p.Budget != *next || *next != 18000 {
		t.Errorf("the main page gives %v, the periods to come begin with %v", next, p.Budget)
	}
}

func TestAheadTakesTheSavingOffABudgetCarriedIntoAnotherRhythm(t *testing.T) {
	s := newSaver(t)
	// By the month from April, after a transfer that has never come.
	s.Budgets = append(s.Budgets, model.BudgetItem{First: "2026-04-01", Budget: model.Budget{Matched: true, Rhythm: model.Rhythm{Every: model.Monthly, Day: 1}}})
	s.goal(900000, "2026-03-16", 2000)
	ahead := s.on("2026-03-25 12:00").Ahead("2026-04-01")
	// €150 a week is €642.86 in the 30 days of April, and €20 a week €86.96 a month.
	if p := ahead[len(ahead)-1]; p.First != "2026-04-01" || *p.Budget != 64286-8696 || p.Saving != 8696 {
		t.Errorf("from %s, %d less %d", p.First, *p.Budget, p.Saving)
	}
}
