package rules

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// saver is a household with €150 a week from Monday, typed in, and €1,000 in the account. In 2026 the
// Mondays of March are the 2nd, 9th, 16th, 23rd and 30th.
type saver struct {
	*history
	g model.GoalLedger
}

func newSaver(t *testing.T) *saver {
	h := newHistory(t)
	h.Budgets = []model.BudgetItem{weeklyFrom("", 1, 15000)}
	h.balance(100000)
	h.buy("2026-02-03 09:00", 100)
	return &saver{history: h, g: model.GoalLedger{Zone: "Europe/Dublin"}}
}

func weeklyFrom(first model.Date, day int, amount model.Cents) model.BudgetItem {
	return model.BudgetItem{First: first, Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: day}}}
}

func monthlyFrom(first model.Date, amount model.Cents) model.BudgetItem {
	return model.BudgetItem{First: first, Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 1}}}
}

// goal adds one, saving an amount a week from a day on unless the amount is 0.
func (s *saver) goal(price model.Cents, from model.Date, amount model.Cents) int64 {
	id := int64(len(s.g.Goals) + 1)
	s.g.Goals = append(s.g.Goals, model.Goal{ID: id, GoalDetails: model.GoalDetails{Name: "Bicycle", Price: price}, Currency: "EUR"})
	if amount > 0 {
		s.rate(id, from, amount, model.Weekly)
	}
	return id
}

func (s *saver) rate(id int64, from model.Date, amount model.Cents, every model.Length) {
	s.g.Rates = append(s.g.Rates, model.GoalRate{Goal: id, From: from, Amount: amount, Every: every})
}

func (s *saver) move(id int64, day model.Date, kind model.GoalMoveKind, amount model.Cents) {
	s.g.Moves = append(s.g.Moves, model.GoalMove{Goal: id, Day: day, Kind: kind, Amount: amount})
}

func (s *saver) on(at string) *Rules {
	l := s.Ledger
	l.Accounts = slices.Clone(l.Accounts)
	l.Accounts[0].LastRead = s.clock(at)
	return NewWithGoals(l, s.clock(at), nil, s.g)
}

// pin stores what is due, as the store does.
func (s *saver) pin(at string) {
	w := s.on(at).Due()
	s.g.Moves = append(s.g.Moves, w.Moves...)
	s.g.Settled = append(s.g.Settled, w.Settled...)
	s.g.Rates = append(s.g.Rates, w.Rates...)
}

// takes lists what is due as day, goal and amount.
func takes(r *Rules) []model.GoalMove {
	var out []model.GoalMove
	for _, m := range r.Due().Moves {
		out = append(out, model.GoalMove{Goal: m.Goal, First: m.First, Amount: m.Amount})
	}
	return out
}

func took(id int64, first model.Date, amount model.Cents) model.GoalMove {
	return model.GoalMove{Goal: id, First: first, Amount: amount}
}

func sameTakes(t *testing.T, r *Rules, want ...model.GoalMove) {
	t.Helper()
	if got := takes(r); !slices.Equal(got, want) {
		t.Errorf("due %+v, want %+v", got, want)
	}
}

func netOf(p model.PeriodSum) model.Cents {
	if p.Budget == nil {
		return -1
	}
	return *p.Budget
}

func TestAChangeMadeTodayLeavesTheCurrentPeriodAlone(t *testing.T) {
	s := newSaver(t)
	s.goal(52000, "2026-03-16", 2000)
	r := s.on("2026-03-11 12:00")
	now := r.Now()
	sameTakes(t, r)
	if p := r.Period(0); netOf(p) != 15000 || p.Saving != 0 || now.BudgetLeft != 15000 || now.Saved != 0 {
		t.Errorf("this week %+v, now %+v", p, now)
	}
	if now.NextBudget == nil || *now.NextBudget != 13000 {
		t.Errorf("next week's budget %v, want 13000", now.NextBudget)
	}

	s.rate(1, "2026-03-23", 5000, model.Weekly)
	r = s.on("2026-03-16 00:30")
	now = r.Now()
	if again := r.Split("2026-03-16", 15000); again != nil {
		t.Errorf("the period already saved for would save %+v again", again)
	}
	sameTakes(t, r, took(1, "2026-03-16", 2000))
	if p := r.Period(0); netOf(p) != 13000 || p.Saving != 2000 || now.Saved != 2000 || now.BudgetLeft != 13000 || now.Extra != 85000 || *now.NextBudget != 10000 {
		t.Errorf("next week %+v, now %+v", p, now)
	}
}

func TestEveryPeriodMissedIsSavedAtOnceEachBuildingOnTheLast(t *testing.T) {
	s := newSaver(t)
	s.goal(2500, "2026-03-09", 1000)
	r := s.on("2026-04-01 12:00")
	sameTakes(t, r, took(1, "2026-03-09", 1000), took(1, "2026-03-16", 1000), took(1, "2026-03-23", 500))
	if n := len(r.Due().Settled); n != 4 {
		t.Errorf("%d periods are settled, want the one that took nothing too", n)
	}
	if p := r.Period(1); p.Saving != 500 || *p.LeftOver != 14500 {
		t.Errorf("last week %+v", p)
	}
}

func TestOnePeriodIsSharedInTheOrderTheGoalsWereAdded(t *testing.T) {
	s := newSaver(t)
	s.goal(300, "2026-03-09", 10000) // its price is reached part way
	s.goal(90000, "2026-03-09", 10000)
	s.goal(90000, "2026-03-09", 10000) // the budget runs out here
	s.goal(90000, "2026-03-09", 10000)
	r := s.on("2026-03-09 12:00")
	sameTakes(t, r, took(1, "2026-03-09", 300), took(2, "2026-03-09", 10000), took(3, "2026-03-09", 4700))
	if p := r.Period(0); netOf(p) != 0 || p.Saving != 15000 {
		t.Errorf("this week %+v", p)
	}
}

func TestAPeriodThatTookNothingIsNeverSavedForLater(t *testing.T) {
	s := newSaver(t)
	id := s.goal(1000, "2026-03-09", 1000)
	s.move(id, "2026-03-03", model.MovePutIn, 1000)
	s.pin("2026-03-18 12:00")
	s.move(id, "2026-03-18", model.MoveTakenOut, -600)
	sameTakes(t, s.on("2026-03-18 13:00"))
	s.rate(id, "2026-03-23", 1000, model.Weekly) // having its price had paused it
	sameTakes(t, s.on("2026-03-23 12:00"), took(id, "2026-03-23", 600))
}

func TestAGoalThatSavesUpToItsPricePausesFromTheNextPeriod(t *testing.T) {
	s := newSaver(t)
	s.goal(2500, "2026-03-02", 1000)
	s.goal(90000, "2026-03-02", 500)
	const at = "2026-03-25 12:00"
	r := s.on(at)
	// The third week, from the 16th, takes the last of it.
	want := []model.GoalRate{{Goal: 1, From: "2026-03-23", Resume: 1000, Every: model.Weekly}}
	if got := r.Due().Rates; !slices.Equal(got, want) {
		t.Fatalf("rates due %+v, want %+v", got, want)
	}
	s.pin(at)
	if again := s.on(at).Due().Rates; len(again) != 0 {
		t.Errorf("due again %+v", again)
	}
	s.move(1, "2026-03-25", model.MoveTakenOut, -500)
	r = s.on("2026-03-31 12:00")
	if row, err := r.Goal(1); err != nil || row.State != model.GoalPaused || row.Resume != 1000 || row.Saved != 2000 {
		t.Errorf("with money taken out %+v", row)
	}
}

func TestABoughtGoalSavesNoMoreAndItsPeriodKeepsWhatItTook(t *testing.T) {
	s := newSaver(t)
	id := s.goal(9000, "2026-03-09", 1000)
	s.pin("2026-03-10 12:00")
	s.g.Goals[0].Bought = "2026-03-11"
	s.move(id, "2026-03-11", model.MoveReleased, -1000)
	r := s.on("2026-03-11 12:00")
	now := r.Now()
	if p := r.Period(0); netOf(p) != 14000 || p.Saving != 1000 || now.Saved != 0 || now.Extra != 86000 {
		t.Errorf("this week %+v, now %+v", p, now)
	}
	sameTakes(t, s.on("2026-03-24 12:00"))
}

func TestABudgetRecutFromMonthsToWeeksSavesNoDayTwice(t *testing.T) {
	s := newSaver(t)
	s.Budgets = []model.BudgetItem{monthlyFrom("", 60000)}
	s.goal(90000, "", 0)
	s.rate(1, "2026-03-01", 10000, model.Monthly)
	s.pin("2026-03-05 12:00")
	s.Budgets = append(s.Budgets, weeklyFrom("2026-03-16", 1, 15000))
	r := s.on("2026-04-08 12:00")
	// The weeks of 16, 23 and 30 March begin inside the month already saved for.
	sameTakes(t, r, took(1, "2026-04-06", 2300))
	if got := s.on("2026-03-17 12:00"); got.Split("2026-03-23", 15000) != nil || got.Now().NextBudget != nil {
		t.Errorf("a week inside the settled month would save %+v", got.Split("2026-03-23", 15000))
	}
	// The goal saves again from 6 April, the first week that begins after March.
	row, err := s.on("2026-03-17 12:00").Goal(1)
	if err != nil || row.Periods == 0 || row.Finish != model.Date("2026-04-06").AddDays(7*(row.Periods-1)) {
		t.Errorf("finishes %s after %d weeks: %v", row.Finish, row.Periods, err)
	}
	// Cut into weeks from the start, the week that holds 1 March still shows all that was taken, more than its budget.
	s.Budgets = []model.BudgetItem{weeklyFrom("", 1, 8000)}
	r = s.on("2026-03-04 12:00")
	if p := r.Period(1); p.First != "2026-02-23" || p.Saving != 10000 || netOf(p) != 0 {
		t.Errorf("the week of the whole month's saving %+v", p)
	}
}

func TestALoweredBudgetLeavesWhatAPeriodSavedAsItWas(t *testing.T) {
	s := newSaver(t)
	s.goal(90000, "2026-03-02", 4000)
	const at = "2026-03-18 12:00"
	s.pin(at)
	s.Budgets = []model.BudgetItem{weeklyFrom("", 1, 1000)}
	s.buy("2026-03-10 12:00", 700)
	r := s.on(at)
	for ago := range 3 {
		if p := r.Period(ago); p.Saving != 4000 || netOf(p) != 0 {
			t.Errorf("%d weeks ago %+v", ago, p)
		}
	}
	if left := r.Period(1).LeftOver; left == nil || *left != -700 {
		t.Errorf("last week left %v", left)
	}
	if now := r.Now(); now.Saved != 12000 || now.BudgetLeft != 0 || now.Extra != 88000 {
		t.Errorf("now %+v", now)
	}
}

func TestARefundNeverGivesBackWhatAPeriodSavedAsLeft(t *testing.T) {
	s := newSaver(t)
	s.goal(90000, "2026-03-16", 5000)
	s.pin("2026-03-16 12:00")
	s.add(s.clock("2026-03-17 12:00"), model.Entry{Kind: model.EntryCard, Credit: true, Amount: 3000, Creditor: model.Party{Name: "Corner Grocer"}, Card: model.Card{Last4: "1111"}})
	s.Budgets = []model.BudgetItem{weeklyFrom("", 1, 1000)}
	r := s.on("2026-03-18 12:00")
	if p, now := r.Period(0), r.Now(); p.Spent != -3000 || p.Saving != 5000 || now.BudgetLeft != 0 || now.Extra != 95000 {
		t.Errorf("this week %+v, now %+v", p, now)
	}
	s.pin("2026-03-23 12:00")
	r = s.on("2026-03-23 12:00")
	if left, offer := r.Period(1).LeftOver, r.Leftover(); left == nil || *left != 0 || offer != nil {
		t.Errorf("last week left %v, offered %+v", left, offer)
	}

	// Refunds past what was saved are left over.
	s.Budgets = []model.BudgetItem{weeklyFrom("", 1, 2500)}
	if left := s.on("2026-03-23 12:00").Period(1).LeftOver; left == nil || *left != 500 {
		t.Errorf("last week left %v, want 500", left)
	}
}

func TestABudgetStartingMidWeekSavesNoDayTwice(t *testing.T) {
	s := newSaver(t)
	s.goal(90000, "2026-03-09", 1000)
	s.pin("2026-03-09 12:00")
	s.Budgets = append(s.Budgets, weeklyFrom("2026-03-11", 3, 14000))
	r := s.on("2026-03-18 12:00")
	sameTakes(t, r, took(1, "2026-03-18", 1000))
	if p := r.Period(1); p.First != "2026-03-11" || p.Saving != 0 || netOf(p) != 14000 {
		t.Errorf("the week of the new budget %+v", p)
	}
}

func TestMovingTheTrackingStartToTodayKeepsTheSavingOfThePeriod(t *testing.T) {
	s := newSaver(t)
	s.goal(90000, "2026-03-09", 1000)
	s.Installation.TrackFrom = "2026-03-12"
	// What is due is worked out on the whole period.
	sameTakes(t, s.on("2026-03-12 12:00"), took(1, "2026-03-09", 1000))
	s.pin("2026-03-12 12:00")
	r := s.on("2026-03-12 12:00")
	if p := r.Period(0); p.First != "2026-03-12" || p.Saving != 1000 || netOf(p) != 14000 {
		t.Errorf("this week %+v", p)
	}
	sameTakes(t, r)
}

func TestAMatchedPeriodSavesOnceItsTransferShows(t *testing.T) {
	s := newSaver(t)
	s.history = usual(t)
	s.goal(90000, "2026-04-01", 2000)
	r := s.on("2026-04-02 12:00")
	sameTakes(t, r)
	if _, next := r.Next(); next == nil || *next != 45000 || r.Room(0) != 43000 {
		t.Errorf("before the transfer, next %v and room %d", next, r.Room(0))
	}
	s.pin("2026-04-02 12:00")
	s.pocketIn("savings", "2026-04-03 07:10", 45000)
	r = s.on("2026-04-03 12:00")
	sameTakes(t, r, took(1, "2026-04-01", 2000))
	if p := r.Period(0); netOf(p) != 43000 || p.Saving != 2000 {
		t.Errorf("this week %+v", p)
	}
	// What is kept of a period, and what a change of budget keeps, is the whole budget.
	const later = "2026-04-10 12:00"
	s.pin(later)
	r, without := s.on(later), s.asOf(later)
	if !reflect.DeepEqual(r.Keep(), without.Keep()) || netOf(r.Period(1)) != 43000 {
		t.Errorf("kept %+v, without goals %+v", r.Keep().Periods, without.Keep().Periods)
	}
	change := adding(byHand("2026-04-15", 170000, model.Monthly))
	got, err := r.Plan(change)
	want, _ := without.Plan(change)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("a change of budget keeps %+v %v, without goals %+v", got.Periods, err, want.Periods)
	}
}

func TestAFinishCountsThePeriodThatWaitsForItsTransferAtTheAmountItHas(t *testing.T) {
	s := newSaver(t)
	s.history = usual(t)
	s.goal(6000, "2026-04-01", 2000)
	finishes := func(at string, periods int, day model.Date) {
		t.Helper()
		if row, err := s.on(at).Goal(1); err != nil || row.Periods != periods || row.Finish != day {
			t.Errorf("%s: in %d to %s %v, want %d to %s", at, row.Periods, row.Finish, err, periods, day)
		}
	}
	finishes("2026-04-02 12:00", 3, "2026-04-15")
	finishes("2026-04-04 12:00", 3, "2026-04-22")
	s.rate(1, "2026-04-08", 4000, model.Weekly)
	finishes("2026-04-02 12:00", 2, "2026-04-08")
}

func TestRoomAndTheNextSavingCountWhatTheAwaitedPeriodSavesFirst(t *testing.T) {
	s := newSaver(t)
	s.history = usual(t)
	s.Budgets = append(s.Budgets, weeklyFrom("2026-04-08", 3, 20000))
	trip := s.goal(40000, "2026-04-01", 25000)
	bike := s.goal(100000, "2026-04-01", 5000)
	tent := s.goal(100000, "2026-04-03", 10000)
	r := s.on("2026-04-02 12:00")
	// The trip still needs 150 after the awaited week, which leaves 50 of the next 200 to the bicycle and none to the tent.
	if got := r.Split("2026-04-08", 20000); len(got) != 2 || got[0].Amount != 15000 || got[1].Amount != 5000 {
		t.Errorf("the next week saves %+v", got)
	}
	for id, want := range map[int64]model.Cents{trip: 15000, bike: 5000, tent: 0, 0: 0} {
		if got := Most(r, id); got != want {
			t.Errorf("goal %d may save %d, want %d", id, got, want)
		}
	}
	s.pocketIn("savings", "2026-04-03 07:10", 45000)
	s.pin("2026-04-03 12:00")
	sameTakes(t, s.on("2026-04-08 12:00"), took(trip, "2026-04-08", 15000), took(bike, "2026-04-08", 5000))
}

func TestMoneyBelowWhatIsSavedShowsAsShortAndNothingGoesIn(t *testing.T) {
	s := newSaver(t)
	id := s.goal(90000, "", 0)
	s.move(id, "2026-03-03", model.MovePutIn, 46500)
	s.balance(44000)
	r := s.on("2026-03-11 12:00")
	now := r.Now()
	if now.Saved != 46500 || now.BudgetLeft != 0 || now.Extra != -2500 || now.Pace == nil || now.Pace.Kind != model.PaceSpent {
		t.Errorf("now %+v, pace %+v", now, now.Pace)
	}
	if err := r.CheckPutIn(id, 1); !errors.Is(err, model.ErrNotEnough) {
		t.Errorf("putting in gave %v", err)
	}
}

func TestMoneyGoesInFromExtraAndOutFromWhatIsSaved(t *testing.T) {
	s := newSaver(t)
	id := s.goal(20000, "", 0)
	big := s.goal(500000, "", 0)
	bought, dollars, gone := s.goal(100, "", 0), s.goal(100, "", 0), s.goal(100, "", 0)
	s.g.Goals[bought-1].Bought, s.g.Goals[dollars-1].Currency, s.g.Goals[gone-1].Removed = "2026-03-02", "USD", "2026-03-02"
	s.move(id, "2026-03-03", model.MovePutIn, 5000)
	s.move(dollars, "2026-03-03", model.MovePutIn, 70)
	s.move(bought, "2026-03-03", model.MovePutIn, 90)
	r := s.on("2026-03-11 12:00")
	if now := r.Now(); now.Saved != 5000 || now.Extra != 80000 {
		t.Fatalf("now %+v", now)
	}
	for _, c := range []struct {
		name string
		got  error
		want error
	}{
		{"what is still needed", r.CheckPutIn(id, 15000), nil},
		{"more than is needed", r.CheckPutIn(id, 15001), model.ErrNotEnough},
		{"all of Extra", r.CheckPutIn(big, 80000), nil},
		{"more than Extra", r.CheckPutIn(big, 80001), model.ErrNotEnough},
		{"no amount", r.CheckPutIn(id, -1), model.ErrNotEnough},
		{"all that is saved", r.CheckTakeOut(id, 5000), nil},
		{"more than is saved", r.CheckTakeOut(id, 5001), model.ErrNotEnough},
		{"a bought goal", r.CheckPutIn(bought, 1), model.ErrBought},
		{"another currency", r.CheckTakeOut(dollars, 1), model.ErrOtherCurrency},
		{"a removed goal", r.CheckPutIn(gone, 1), model.ErrNotFound},
	} {
		if !errors.Is(c.got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, c.got, c.want)
		}
	}
	if row, err := r.Goal(dollars); err != nil || !row.Dormant || row.Currency.Code != "USD" || row.Saved != 70 {
		t.Errorf("the dollar goal %+v %v", row, err)
	}
	if _, err := r.Goal(gone); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a removed goal gave %v", err)
	}
}

func TestAnAmountIsAlwaysConvertedFromHowItWasSet(t *testing.T) {
	s := newSaver(t)
	s.Budgets = []model.BudgetItem{monthlyFrom("", 60000)}
	id := s.goal(900000, "", 0)
	s.rate(id, "2026-03-01", 10000, model.Monthly)
	saving := func() model.Cents {
		row, err := s.on("2026-03-11 12:00").Goal(id)
		if err != nil {
			t.Fatal(err)
		}
		return row.Saving
	}
	month := saving()
	s.Budgets = []model.BudgetItem{weeklyFrom("", 1, 15000)}
	week := saving()
	s.Budgets = []model.BudgetItem{monthlyFrom("", 60000)}
	if month != 10000 || week != 2300 || saving() != 10000 {
		t.Errorf("a month %d, a week %d, a month again %d", month, week, saving())
	}
	// Set by the week, it reads by the month and comes back to the week as it was.
	s.g.Rates = nil
	s.rate(id, "2026-03-01", 2300, model.Weekly)
	month = saving()
	s.Budgets = []model.BudgetItem{weeklyFrom("", 1, 15000)}
	if week = saving(); month != 10001 || week != 2300 {
		t.Errorf("set by the week: a month %d, a week %d", month, week)
	}
	r := s.on("2026-03-11 12:00")
	for _, c := range []struct {
		amount   model.Cents
		from, to model.Length
		want     model.Cents
	}{
		{100, model.Daily, model.Weekly, 700},
		{700, model.Weekly, model.Daily, 100},
		{1600, model.Daily, model.Monthly, 48700},
		{2300, model.Weekly, model.Monthly, 10001},
		{7, model.Weekly, model.Daily, 1},
		{3, model.Weekly, model.Daily, 0},
	} {
		if got := r.Convert(c.amount, c.from, c.to); got != c.want {
			t.Errorf("%d a %s is %d a %s, want %d", c.amount, c.from, got, c.to, c.want)
		}
	}
}

func TestALaterChangeReplacesOneThatWasStillToCome(t *testing.T) {
	s := newSaver(t)
	s.goal(900000, "2026-04-06", 5000)
	s.rate(1, "2026-03-16", 1000, model.Weekly)
	sameTakes(t, s.on("2026-04-06 12:00"),
		took(1, "2026-03-16", 1000), took(1, "2026-03-23", 1000), took(1, "2026-03-30", 1000), took(1, "2026-04-06", 1000))
}

func TestRoomIsWhatTheOtherGoalsLeaveOfTheWholeBudget(t *testing.T) {
	s := newSaver(t)
	s.goal(90000, "2026-03-16", 1000)
	s.goal(200, "2026-03-16", 500) // takes only what remains of its price
	third := s.goal(5000, "", 0)
	r := s.on("2026-03-11 12:00")
	if r.Room(0) != 13800 || r.Room(third) != 5000 || r.Room(1) != 14800 || r.Room(99) != 0 {
		t.Errorf("room %d, %d, %d", r.Room(0), r.Room(third), r.Room(1))
	}
	s.Budgets = []model.BudgetItem{weeklyFrom("", 1, 800)}
	r = s.on("2026-03-11 12:00")
	if r.Room(0) != 0 || presets(r, 5000) != nil {
		t.Errorf("with the budget below what goals save, room %d and presets %v", r.Room(0), presets(r, 5000))
	}
	// The goal added first is served first, so the second is left nothing and has no date.
	row, _ := r.Goal(2)
	if row.Saving != 500 || row.Finish != "" || row.State != model.GoalNoRoom {
		t.Errorf("the goal left without %+v", row)
	}
}

func TestWithoutABudgetNothingIsSavedOrOffered(t *testing.T) {
	s := newSaver(t)
	s.Budgets = []model.BudgetItem{{Budget: model.Budget{Matched: true}}}
	id := s.goal(9000, "2026-03-09", 1000)
	r := s.on("2026-03-18 12:00")
	sameTakes(t, r)
	_, next := r.Next()
	row, _ := r.Goal(id)
	if next != nil || r.Room(0) != 0 || presets(r, 9000) != nil || row.Finish != "" || r.CheckPutIn(id, 9000) != nil {
		t.Errorf("next %v, room %d, row %+v", next, r.Room(0), row)
	}
}

func TestAGoalSaysHowItIsGoing(t *testing.T) {
	// Today is Wednesday 11 March, and €10 a week from the 16th finishes €40 in the week of 6 April.
	for _, c := range []struct {
		name   string
		target model.Date
		amount model.Cents
		resume model.Cents
		saved  model.Cents
		want   model.GoalState
		off    int
	}{
		{"with no date", "", 1000, 0, 0, model.GoalSaving, 0},
		{"the week it is wanted", "2026-04-08", 1000, 0, 0, model.GoalOnTrack, 0},
		{"a week early", "2026-04-13", 1000, 0, 0, model.GoalOnTrack, 0},
		{"three weeks early", "2026-04-27", 1000, 0, 0, model.GoalEarly, 3},
		{"two weeks late", "2026-03-23", 1000, 0, 0, model.GoalLate, 2},
		{"past its date", "2026-02-25", 1000, 0, 0, model.GoalOverDate, 2},
		{"paused", "2026-04-08", 0, 1000, 0, model.GoalPaused, 0},
		{"turned off", "", 0, 0, 0, model.GoalNoPlan, 0},
		{"saved in full", "2026-02-25", 1000, 0, 4000, model.GoalDone, 0},
	} {
		s := newSaver(t)
		id := s.goal(4000, "", 0)
		s.g.Goals[0].Target = c.target
		s.g.Rates = []model.GoalRate{{Goal: id, From: "2026-03-16", Amount: c.amount, Resume: c.resume, Every: model.Weekly}}
		if c.saved > 0 {
			s.move(id, "2026-03-03", model.MovePutIn, c.saved)
		}
		row, err := s.on("2026-03-11 12:00").Goal(id)
		if err != nil || row.State != c.want || row.Off != c.off || row.Resume != c.resume {
			t.Errorf("%s: %s %d, resume %d, want %s %d", c.name, row.State, row.Off, row.Resume, c.want, c.off)
		}
		if c.name == "with no date" && (row.Saving != 1000 || row.Periods != 4 || row.Finish != "2026-04-06" || !row.Ready || row.Room != 4000) {
			t.Errorf("%s: %+v", c.name, row)
		}
	}
}

func TestAGoalTheNextPeriodTakesNothingForHasNoRoomRatherThanNoPlan(t *testing.T) {
	for _, c := range []struct {
		name   string
		target model.Date
		want   model.GoalState
	}{
		{"with no date", "", model.GoalNoRoom},
		{"with a date ahead", "2026-09-01", model.GoalNoRoom},
		{"past its date", "2026-02-25", model.GoalOverDate},
	} {
		s := newSaver(t)
		s.goal(900000, "2026-03-16", 15000) // all of the budget
		id := s.goal(4000, "2026-03-16", 1000)
		s.g.Goals[1].Target = c.target
		row, err := s.on("2026-03-11 12:00").Goal(id)
		if err != nil || row.State != c.want || row.Saving != 1000 || row.Finish != "" {
			t.Errorf("%s: %+v", c.name, row)
		}
	}
	s := newSaver(t)
	id := s.goal(4000, "2026-03-16", 1000)
	s.Budgets = nil
	if row, err := s.on("2026-03-11 12:00").Goal(id); err != nil || row.State != model.GoalNoRoom {
		t.Errorf("without a budget: %+v", row)
	}
}

func TestADateAndAnAmountAnswerEachOther(t *testing.T) {
	s := newSaver(t)
	r := s.on("2026-03-11 12:00") // saving starts on Monday 16 March
	for _, c := range []struct {
		by   model.Date
		want model.Cents
	}{
		{"2026-04-06", 2500},
		{"2026-04-12", 2500},
		{"2026-04-07", 2500},
		{"2026-04-13", 2000},
		{"2026-03-12", 10000}, // too soon: all of it at once
	} {
		if got := r.AmountBy(0, 10000, c.by); got != c.want {
			t.Errorf("by %s: %d, want %d", c.by, got, c.want)
		}
	}
	if got := r.AmountBy(0, 20000, "2026-03-12"); got != 15000 {
		t.Errorf("too soon for more than there is room for: %d", got)
	}
	if got := r.AmountBy(0, 10001, "2026-04-06"); got != 2501 {
		t.Errorf("a cent more over four weeks: %d", got)
	}
	if n, last := r.Finish(10000, 3000); n != 4 || last != "2026-04-06" {
		t.Errorf("finish %d %s", n, last)
	}
	// The dearest thing at a cent a week still has a date that can be written.
	n, last := r.Finish(1_000_000_000_000, 1)
	if _, err := model.ParseDate(string(last)); n != 1_000_000_000_000 || err != nil || last < "2200-01-01" {
		t.Errorf("finish %d %q", n, last)
	}

	s.Budgets = []model.BudgetItem{{Budget: model.Budget{Amount: 90000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Monthly, Day: 31}}}}
	r = s.on("2026-03-11 12:00")
	if n, last := r.Finish(300, 100); n != 3 || last != "2026-05-31" {
		t.Errorf("months from the 31st: %d %s", n, last)
	}
	if got := r.AmountBy(0, 300, "2026-05-30"); got != 150 {
		t.Errorf("two months fit before 30 May, got %d", got)
	}
}

// presets are those of a new goal, in the account's own currency.
func presets(r *Rules, remaining model.Cents) []model.GoalPreset {
	return presetsOf(r, 0, remaining)
}

func presetsOf(r *Rules, id int64, remaining model.Cents) []model.GoalPreset {
	return r.Presets(id, remaining, "", r.Currency(), func(c model.Cents) model.Cents { return c })
}

func amounts(p []model.GoalPreset) []model.Cents {
	var out []model.Cents
	for _, x := range p {
		out = append(out, x.Amount)
	}
	return out
}

func TestAGoalsPresetsUseItsOwnRoom(t *testing.T) {
	s := newSaver(t)
	id := s.goal(90000, "2026-03-16", 14700)
	r := s.on("2026-03-11 12:00")
	if got := presetsOf(r, id, 90000); len(got) != 3 || got[2].Amount != 11000 {
		t.Errorf("the goal that holds the room is offered %v", got)
	}
	if got := presets(r, 90000); len(got) != 3 || got[2].Amount != 300 {
		t.Errorf("a new goal is offered %v", got)
	}
}

func TestPresetsAreRoundInTheCurrencyShown(t *testing.T) {
	s := newSaver(t)
	r := s.on("2026-03-11 12:00")
	// Without decimals and 500 to the euro, a cent is 5 of them.
	got := r.Presets(0, 90000, "", model.Currency{Code: "KZT"}, func(c model.Cents) model.Cents { return c * 5 })
	want := []model.Cents{18000, 37000, 55000}
	for i, p := range got {
		if p.Amount != want[i] {
			t.Errorf("offered %v, want %v", got, want)
		}
	}
}

func TestPresetsAreWholeRisingAmountsWithinTheRoom(t *testing.T) {
	s := newSaver(t)
	// Without history they are 5, 10 and 15 in a hundred of €150.
	s.Entries = nil
	for _, c := range []struct {
		remaining model.Cents
		want      []model.Cents
	}{
		{90000, []model.Cents{700, 1500, 2200}},
		// Something cheap is split over three periods, two and one, as far as whole units go.
		{1050, []model.Cents{400, 600, 1000}},
		{1000, []model.Cents{400, 500, 1000}},
		{300, []model.Cents{100, 200, 300}},
		{299, []model.Cents{100, 200}},
		{99, nil},
	} {
		if got := amounts(presets(s.on("2026-03-11 12:00"), c.remaining)); !slices.Equal(got, c.want) {
			t.Errorf("for %d: %v, want %v", c.remaining, got, c.want)
		}
	}
	// Three closed weeks that left €78 in the middle one.
	s = newSaver(t)
	s.buy("2026-02-17 12:00", 7200)
	s.buy("2026-02-24 12:00", 7100)
	s.buy("2026-03-03 12:00", 9000)
	s.Entries = s.Entries[1:]
	if got := amounts(presets(s.on("2026-03-11 12:00"), 90000)); !slices.Equal(got, []model.Cents{1900, 3900, 5500}) {
		t.Errorf("from what is usually left: %v", got)
	}
	// So little left still gives three amounts apart.
	s = newSaver(t)
	s.buy("2026-02-17 12:00", 14700)
	s.buy("2026-02-24 12:00", 14700)
	s.buy("2026-03-03 12:00", 14700)
	s.Entries = s.Entries[1:]
	if got := amounts(presets(s.on("2026-03-11 12:00"), 90000)); !slices.Equal(got, []model.Cents{100, 200, 300}) {
		t.Errorf("from very little left: %v", got)
	}
	// Usually nothing left goes back to shares of the budget.
	s.buy("2026-02-18 12:00", 20000)
	s.buy("2026-02-25 12:00", 20000)
	if got := amounts(presets(s.on("2026-03-11 12:00"), 90000)); !slices.Equal(got, []model.Cents{700, 1500, 2200}) {
		t.Errorf("when nothing is usually left: %v", got)
	}
}

func TestPresetsKeepTheBalancedOneWhereOnlyOneOrTwoMakeSense(t *testing.T) {
	r := newSaver(t).on("2026-03-11 12:00")
	balanced := model.GoalPreset{Kind: model.PresetBalanced, Amount: 100}
	if got := presets(r, 200); !slices.Equal(got, []model.GoalPreset{balanced, {Kind: model.PresetFast, Amount: 200}}) {
		t.Errorf("for two units: %v", got)
	}
	if got := presets(r, 100); !slices.Equal(got, []model.GoalPreset{balanced}) {
		t.Errorf("for one unit: %v", got)
	}
}

// threeWeeks is a saver whose last three closed weeks each spent this much of their €150.
func threeWeeks(t *testing.T, spent model.Cents) *saver {
	s := newSaver(t)
	for _, day := range []string{"2026-02-17 12:00", "2026-02-24 12:00", "2026-03-03 12:00"} {
		s.buy(day, spent)
	}
	s.Entries = s.Entries[1:]
	return s
}

func TestTakingASuggestedAmountChangesNoneOfThemThenOrAfterWeeksOfSaving(t *testing.T) {
	for name, c := range map[string]struct {
		spent model.Cents // of each €150
		other model.Cents // what another goal saves
	}{
		"some is usually left":           {spent: 7200},
		"nothing is usually left":        {spent: 15000},
		"another goal saves beside this": {spent: 7200, other: 3000},
	} {
		for i, kind := range []model.GoalPresetKind{model.PresetEasy, model.PresetBalanced, model.PresetFast} {
			t.Run(name+", "+string(kind), func(t *testing.T) {
				const price = 900000
				s := newSaver(t)
				s.Entries = nil
				for day := model.Date("2026-02-03"); day < "2026-06-10"; day = day.AddDays(7) {
					s.buy(string(day)+" 12:00", c.spent)
				}
				id := s.goal(price, "", 0)
				s.goal(price, "2026-03-16", c.other)
				same := func(at string, want []model.Cents) {
					t.Helper()
					r := s.on(at)
					if own, added := amounts(presetsOf(r, id, price)), amounts(presets(r, price)); !slices.Equal(own, want) || !slices.Equal(added, want) {
						t.Errorf("on %s it is offered %v and a new goal %v, want %v", at, own, added, want)
					}
				}
				want := amounts(presetsOf(s.on("2026-03-11 12:00"), id, price))
				for range 2 {
					s.rate(id, "2026-03-16", amounts(presetsOf(s.on("2026-03-11 12:00"), id, price))[i], model.Weekly)
					same("2026-03-11 12:00", want)
				}
				s.rate(id, "2026-04-20", 0, model.Weekly)
				s.rate(id, "2026-05-04", want[i], model.Weekly)
				same("2026-04-08 12:00", want)
				same("2026-06-10 12:00", want)
			})
		}
	}
}

func TestAGoalsAmountsAreCutToWhatTheNextPeriodTakesForItWhereOthersWouldOutgrowTheBudget(t *testing.T) {
	s := newSaver(t)
	id := s.goal(90000, "2026-03-16", 4000)
	s.goal(90000, "2026-03-16", 4000)
	s.Budgets = []model.BudgetItem{weeklyFrom("", 1, 5000)}
	// The other leaves €10 of the €50, but the goal added first still takes its €40 of it.
	if got := presetsOf(s.on("2026-03-11 12:00"), id, 90000); len(got) != 3 || got[2].Amount != 3700 {
		t.Errorf("offered %v", got)
	}
}

func TestPresetsTakeWhatAWeekLeftByTheDayOnceTheBudgetIsDaily(t *testing.T) {
	s := threeWeeks(t, 7200) // €78 to spare in each, €20 of it saved
	s.goal(90000, "2026-02-16", 2000)
	daily := model.Budget{Amount: 2000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Daily}}
	s.Budgets = append(s.Budgets, model.BudgetItem{First: "2026-03-12", Budget: daily})
	// €11.14 a day: a quarter, half and three quarters of it, in whole euros.
	if got := amounts(presets(s.on("2026-03-11 12:00"), 90000)); !slices.Equal(got, []model.Cents{200, 500, 800}) {
		t.Errorf("offered %v", got)
	}
}

func TestPresetsCompareLeftoversOfDaysAndWeeksByTheLengthToCome(t *testing.T) {
	s := newSaver(t)
	daily := model.Budget{Amount: 2000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Daily}}
	s.Budgets = []model.BudgetItem{{Budget: daily}, weeklyFrom("2026-03-02", 1, 15000)}
	// Eleven days left €20 each, which is €140 a week, and one week left €150.
	if got := presets(s.on("2026-03-11 12:00"), 90000); len(got) != 3 || got[1].Amount != 7000 {
		t.Errorf("offered %v", got)
	}
}

func TestPresetsGoByTheWeeksAPersonMaySeeAlone(t *testing.T) {
	s := newSaver(t)
	// Four closed weeks: €140 left in the oldest, then €80, €20 and €20.
	s.buy("2026-02-10 12:00", 1000)
	s.buy("2026-02-17 12:00", 7000)
	s.buy("2026-02-24 12:00", 13000)
	s.buy("2026-03-03 12:00", 13000)
	s.Entries = s.Entries[1:]
	r := s.on("2026-03-11 12:00")
	for _, c := range []struct {
		since model.Date
		want  model.Cents // the balanced one
	}{
		{"", 2500},           // of all four, €50 is the middle
		{"2026-02-16", 1000}, // of three, €20
		{"2026-02-23", 1500}, // two say nothing: a tenth of the budget
	} {
		got := r.Presets(0, 90000, c.since, r.Currency(), func(c model.Cents) model.Cents { return c })
		if len(got) != 3 || got[1].Amount != c.want {
			t.Errorf("since %q: offered %v, want %d in the middle", c.since, got, c.want)
		}
	}
}

func TestLeftoverIsOfferedOnceAndNeverCountsWhatWasSaved(t *testing.T) {
	s := newSaver(t)
	id := s.goal(90000, "2026-03-09", 1000)
	s.buy("2026-03-10 12:00", 10000)
	offer := s.on("2026-03-18 12:00").Leftover()
	if want := (model.GoalLeftover{Amount: 4000, First: "2026-03-09", Last: "2026-03-15"}); offer == nil || *offer != want {
		t.Fatalf("offered %+v", offer)
	}
	s.g.Goals[0].Price = 2500
	if o := s.on("2026-03-18 12:00").Leftover(); o == nil || o.Amount != 500 {
		t.Errorf("for a goal needing 500, offered %+v", o)
	}
	s.g.Goals[0].Price = 90000
	s.balance(2000 + 14000 + 700)
	if o := s.on("2026-03-18 12:00").Leftover(); o == nil || o.Amount != 700 {
		t.Errorf("with 700 of Extra, offered %+v", o)
	}
	s.g.Moves = append(s.g.Moves, model.GoalMove{Goal: id, Day: "2026-03-18", Kind: model.MoveLeftover, Amount: 100, First: "2026-03-09", Last: "2026-03-15"})
	if o := s.on("2026-03-18 12:00").Leftover(); o != nil {
		t.Errorf("offered again %+v", o)
	}
}

func TestNoLeftoverIsOfferedOfAWeekTheTrackingStartCuts(t *testing.T) {
	s := newSaver(t)
	s.goal(90000, "", 0)
	s.Installation.TrackFrom = "2026-03-12"
	if o := s.on("2026-03-18 12:00").Leftover(); o != nil {
		t.Errorf("offered %+v", o)
	}
}

func TestPeriodsAreSavedForThoughTheAccountHasNoEntry(t *testing.T) {
	s := newSaver(t)
	s.Entries = nil
	s.goal(90000, "2026-03-16", 1000)
	sameTakes(t, s.on("2026-04-01 12:00"), took(1, "2026-03-16", 1000), took(1, "2026-03-23", 1000), took(1, "2026-03-30", 1000))
}

func TestAGoalThatGotItsPriceBeforeAnyEntryPausesTheDayAfterThatPeriod(t *testing.T) {
	daily := weeklyFrom("", 1, 15000)
	daily.Rhythm = model.Rhythm{Every: model.Daily}
	for name, c := range map[string]struct {
		budgets []model.BudgetItem
		every   model.Length
		want    model.Date
	}{
		"by the day":              {[]model.BudgetItem{daily}, model.Daily, "2026-02-04"},
		"by the week":             {[]model.BudgetItem{weeklyFrom("", 1, 15000)}, model.Weekly, "2026-02-16"},
		"by the month":            {[]model.BudgetItem{monthlyFrom("", 15000)}, model.Monthly, "2026-05-01"},
		"in a week a change cuts": {[]model.BudgetItem{weeklyFrom("", 1, 15000), monthlyFrom("2026-02-12", 15000)}, model.Weekly, "2026-02-12"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSaver(t)
			s.Entries, s.Budgets = nil, c.budgets
			s.goal(3000, "", 0)
			// By the month the first to save is March, as February has begun by then.
			s.rate(1, "2026-02-02", 2000, c.every)
			r := s.on("2026-06-10 12:00")
			want := []model.GoalRate{{Goal: 1, From: c.want, Resume: 2000, Every: c.every}}
			if got := r.Due().Rates; !slices.Equal(got, want) {
				t.Errorf("rates due %+v, want %+v", got, want)
			}
			if saved := r.goals.saved[1]; saved != 3000 {
				t.Errorf("saved %d", saved)
			}
		})
	}
}

func TestSavingGoesByTheAdminsZoneWhoeverIsLooking(t *testing.T) {
	s := newSaver(t)
	s.goal(90000, "2026-03-16", 1000)
	s.g.Zone = "Pacific/Kiritimati" // 14 hours ahead: Monday there while it is Sunday in Dublin
	r := s.on("2026-03-15 12:00")
	sameTakes(t, r, took(1, "2026-03-16", 1000))
	if now := r.Now(); r.Today() != "2026-03-15" || now.Saved != 1000 || r.Period(0).Saving != 0 {
		t.Errorf("today %s, now %+v", r.Today(), now)
	}
	s.g.Zone = ""
	sameTakes(t, s.on("2026-03-15 12:00"))
}

func TestGoalsThatHoldAndSaveNothingLeaveEveryFigureAsItWas(t *testing.T) {
	h := usual(t)
	h.buy("2026-03-18 12:00", 5000)
	h.buy("2026-03-26 12:00", 9000)
	h.balance(60000)
	s := &saver{history: h}
	s.goal(9000, "", 0)
	with, without := s.on("2026-03-27 12:00"), h.asOf("2026-03-27 12:00")
	for ago := range without.Oldest() + 1 {
		if a, b := with.Period(ago), without.Period(ago); !reflect.DeepEqual(a, b) {
			t.Errorf("period %d: %+v, without goals %+v", ago, a, b)
		}
	}
	if a, b := with.Now(), without.Now(); !reflect.DeepEqual(a, b) || !reflect.DeepEqual(with.Keep(), without.Keep()) {
		t.Errorf("now %+v, without goals %+v", a, b)
	}
}

func TestTheSumHoldsAndPinningChangesNothingOverManyMadeUpHouseholds(t *testing.T) {
	for seed := range uint64(40) {
		random := rand.New(rand.NewPCG(seed, 1))
		s := newSaver(t)
		s.Budgets = []model.BudgetItem{weeklyFrom("", 1, model.Cents(1+random.IntN(20000)))}
		for range random.IntN(5) {
			price := model.Cents(1 + random.IntN(40000))
			id := s.goal(price, model.Date("2026-03-02").AddDays(7*random.IntN(3)), model.Cents(random.IntN(9000)))
			if random.IntN(2) == 0 {
				s.move(id, "2026-02-27", model.MovePutIn, model.Cents(1+random.IntN(int(price))))
			}
		}
		for i := range 6 {
			s.buy(string(model.Date("2026-03-03").AddDays(7*i))+" 12:00", model.Cents(random.IntN(20000)))
		}
		s.balance(model.Cents(random.IntN(60000) - 5000))
		step := &saver{history: s.history, g: s.g}
		for day := model.Date("2026-03-02"); day <= "2026-04-08"; day = day.AddDays(7) {
			step.pin(string(day) + " 12:00")
		}
		const last = "2026-04-08 12:00"
		r, pinned := s.on(last), step.on(last)
		if got, want := step.g.Moves[len(s.g.Moves):], r.Due().Moves; !slices.Equal(got, want) {
			t.Fatalf("seed %d: pinned week by week %+v, all at once %+v", seed, got, want)
		}
		now := r.Now()
		if !reflect.DeepEqual(now, pinned.Now()) || len(pinned.Due().Settled) != 0 {
			t.Fatalf("seed %d: now %+v, pinned %+v, still due %+v", seed, now, pinned.Now(), pinned.Due())
		}
		balance := s.Accounts[0].Amount
		if now.BudgetLeft+now.Extra+now.Saved != balance || now.BudgetLeft < 0 || now.BudgetLeft > max(0, balance-now.Saved) || (now.Extra < 0) != (balance < now.Saved) {
			t.Fatalf("seed %d: balance %d, now %+v", seed, balance, now)
		}
		for _, g := range s.g.Goals {
			if row, _ := r.Goal(g.ID); row.Saved > g.Price {
				t.Fatalf("seed %d: %d saved of %d", seed, row.Saved, g.Price)
			}
		}
		for ago := range r.Oldest() + 1 {
			if p := r.Period(ago); *p.Budget < 0 || *p.Budget+p.Saving != s.Budgets[0].Amount {
				t.Fatalf("seed %d: period %+v", seed, p)
			}
		}
	}
}
