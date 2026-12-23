package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	figures "github.com/rossetv/budget/internal/rules"
)

func aGoal(name string, owners ...int64) *model.Goal {
	return &model.Goal{GoalDetails: model.GoalDetails{Name: name, Price: 900, Owners: owners}, Currency: "EUR", Added: noon}
}

func putIn(goal int64, amount model.Cents) model.GoalMove {
	return model.GoalMove{Goal: goal, Day: "2026-03-02", Kind: model.MovePutIn, Amount: amount, Name: "Sam"}
}

func writeGoals(t *testing.T, s *Store, w model.GoalWrites) int64 {
	t.Helper()
	return get[int64](t)(s.ChangeGoals(t.Context(), func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) { return w, nil }))
}

func refused(s *Store, w model.GoalWrites) error {
	_, err := s.ChangeGoals(context.Background(), func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) { return w, nil })
	return err
}

func goals(t *testing.T, s *Store) model.GoalLedger {
	t.Helper()
	_, g, err := s.ReadGoals(t.Context())
	must(t, err)
	return g
}

// saves adds a goal that saves from January on, so that something can be due.
func saves(t *testing.T, s *Store) {
	t.Helper()
	writeGoals(t, s, model.GoalWrites{Add: aGoal("Bike"), Rates: []model.GoalRate{{From: "2026-01-05", Amount: 10, Every: model.Weekly}}})
}

// bought adds a goal and ties it to the purchase.
func bought(t *testing.T, s *Store, e model.Entry) int64 {
	t.Helper()
	return writeGoals(t, s, model.GoalWrites{Add: aGoal("Bike"), Link: &model.GoalLink{Purchase: e.ID()}})
}

// tiedTo fails unless the first goal is bought as e, and e is left out.
func tiedTo(t *testing.T, s *Store, e model.Entry) {
	t.Helper()
	equal(t, goals(t, s).Goals[0].Purchase, e.ID())
	equal(t, ledger(t, s).Exclusions, map[[2]string]bool{{e.Account, e.Key}: true})
}

func TestAGoalIsReadBackAsItWasSaved(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	g := aGoal("Bike", sam.ID, alex.ID)
	g.Target, g.Category, g.Note = "2026-09-01", model.CategoryEatingOut, "red"
	move := model.GoalMove{Day: "2026-03-02", Kind: model.MoveSaved, Amount: 50, First: "2026-03-02", Last: "2026-03-08"}
	rate := model.GoalRate{From: "2026-03-09", Resume: 20, Every: model.Weekly}
	id := writeGoals(t, s, model.GoalWrites{Add: g, Moves: []model.GoalMove{move}, Rates: []model.GoalRate{rate}})

	got := goals(t, s)
	want := *g
	want.ID, want.Owners, want.Added = id, []int64{alex.ID, sam.ID}, got.Goals[0].Added
	move.Goal, rate.Goal = id, id
	equal(t, got.Goals, []model.Goal{want})
	equal(t, got.Goals[0].Added.Equal(noon), true)
	equal(t, got.Moves, []model.GoalMove{move})
	equal(t, got.Rates, []model.GoalRate{rate})

	want.Name, want.Owners, want.Category, want.Bought = "Tandem", []int64{sam.ID}, 0, "2026-03-03"
	writeGoals(t, s, model.GoalWrites{Change: []model.Goal{want}})
	equal(t, goals(t, s).Goals, []model.Goal{want})

	want.Owners = []int64{sam.ID + 100}
	wantErr(t, refused(s, model.GoalWrites{Change: []model.Goal{want}}), model.ErrNotFound)
}

func TestRemovingACategoryLeavesItsGoalsWithoutOne(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	g := aGoal("Bike", alex.ID)
	g.Category = model.CategoryTransport
	id := writeGoals(t, s, model.GoalWrites{Add: g, Moves: []model.GoalMove{putIn(0, 30)}})

	must(t, s.RemoveCategory(t.Context(), model.CategoryTransport))

	got := goals(t, s)
	equal(t, []int64{got.Goals[0].ID, got.Goals[0].Category}, []int64{id, 0})
	equal(t, len(got.Moves), 1)
}

func TestTwoPeoplePuttingIntoAGoalAtOnceNeverPutInMoreThanThereIs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	stores := []*Store{open(t, dir), open(t, dir)}
	id := writeGoals(t, stores[0], model.GoalWrites{Add: aGoal("Bike")})

	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			_, err := stores[i%2].ChangeGoals(context.Background(), func(_ model.Ledger, g model.GoalLedger) (model.GoalWrites, error) {
				var sum model.Cents
				for _, m := range g.Moves {
					sum += m.Amount
				}
				if sum+30 > 100 {
					return model.GoalWrites{}, model.ErrNotEnough
				}
				return model.GoalWrites{Moves: []model.GoalMove{putIn(id, 30)}}, nil
			})
			if err != nil && !errors.Is(err, model.ErrNotEnough) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	equal(t, len(goals(t, stores[0]).Moves), 3)
}

func TestGoalsGoByTheAdminsTimeZone(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	dublin, tokyo := "Europe/Dublin", "Asia/Tokyo"
	must(t, s.ChangePerson(t.Context(), sam.ID, model.PersonChange{TimeZone: &tokyo}))
	equal(t, goals(t, s).Zone, "")
	// An admin who follows their device goes by the zone it last sent.
	must(t, s.SetLastZone(t.Context(), alex.ID, tokyo))
	equal(t, goals(t, s).Zone, tokyo)
	saves(t, s)
	// A week is due under each zone, so that what a change of zone makes due is seen to be stored.
	weeks := map[string]model.Date{tokyo: "2026-03-02", dublin: "2026-03-09"}
	var seen []string
	s.SettleGoalsWith(func(_ time.Time, _ model.Ledger, g model.GoalLedger) model.GoalWrites {
		seen = append(seen, g.Zone)
		first, due := weeks[g.Zone]
		if !due || slices.ContainsFunc(g.Settled, func(p model.SettledPeriod) bool { return p.First == first }) {
			return model.GoalWrites{}
		}
		return model.GoalWrites{
			Moves:   []model.GoalMove{{Goal: g.Goals[0].ID, Day: first, Kind: model.MoveSaved, Amount: 10, First: first, Last: first.AddDays(6)}},
			Settled: []model.SettledPeriod{{First: first, Last: first.AddDays(6)}},
		}
	})
	must(t, s.ChangePerson(t.Context(), alex.ID, model.PersonChange{TimeZone: &dublin}))
	equal(t, seen, []string{tokyo, dublin})
	equal(t, savedFor(t, s), []model.Date{"2026-03-02", "2026-03-09"})
	_, err := s.ChangeGoals(t.Context(), func(_ model.Ledger, g model.GoalLedger) (model.GoalWrites, error) {
		equal(t, g.Zone, dublin)
		return model.GoalWrites{}, nil
	})
	must(t, err)
}

func TestARefusedChangeToGoalsSavesNothing(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", model.StatusBooked, 100))
	e := onlyEntry(t, s)
	bought(t, s, e)

	added, err := s.ChangeGoals(t.Context(), func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) {
		return model.GoalWrites{Add: aGoal("Sofa"), Moves: []model.GoalMove{putIn(0, 10)}, Link: &model.GoalLink{Purchase: e.ID()}}, nil
	})
	wantErr(t, err, model.ErrPurchaseTaken)
	equal(t, added, int64(0))
	wantErr(t, refused(s, model.GoalWrites{Add: aGoal("Sofa"), Link: &model.GoalLink{Purchase: "nothing"}}), model.ErrNotFound)
	_, err = s.ChangeGoals(t.Context(), func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) {
		return model.GoalWrites{Add: aGoal("Sofa")}, model.ErrNotEnough
	})
	wantErr(t, err, model.ErrNotEnough)
	got := goals(t, s)
	equal(t, len(got.Goals), 1)
	equal(t, len(got.Moves), 0)
}

// once saves w with a token of the first person's.
func once(s *Store, token string, w model.GoalWrites) (*model.GoalTry, error) {
	return s.SaveGoalOnce(context.Background(), model.GoalAsk{Person: 1, Token: token, Kind: "put-in", Goal: 1, Asked: "w"},
		func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) { return w, nil })
}

func TestARefusedSaveLeavesOnlyItsTokenVoid(t *testing.T) {
	t.Parallel()
	s, _, _ := household(t)
	due := 0
	s.SettleGoalsWith(func(time.Time, model.Ledger, model.GoalLedger) model.GoalWrites {
		due++
		return model.GoalWrites{Settled: []model.SettledPeriod{{First: "2026-02-23", Last: "2026-03-01"}}}
	})
	// The owner who is not there is found once the goal is written.
	try, err := once(s, "one", model.GoalWrites{Add: aGoal("Bike", 99)})
	wantErr(t, err, model.ErrNotFound)
	equal(t, *try, model.GoalTry{Token: "one", State: model.TryVoid})
	got := goals(t, s)
	equal(t, []int{due, len(got.Goals), len(got.Settled)}, []int{1, 0, 0})

	try, err = once(s, "one", model.GoalWrites{Add: aGoal("Bike")})
	wantErr(t, err, model.ErrTokenVoid)
	equal(t, *try, model.GoalTry{Token: "one", State: model.TryVoid})
	equal(t, len(goals(t, s).Goals), 0)
}

func TestWhatATokenStoredIsToldAsItWas(t *testing.T) {
	t.Parallel()
	s, _, _ := household(t)
	weekly := func(goal int64, from model.Date, amount model.Cents) model.GoalRate {
		return model.GoalRate{Goal: goal, From: from, Amount: amount, Every: model.Weekly}
	}
	try, err := once(s, "one", model.GoalWrites{Add: aGoal("Bike"), Moves: []model.GoalMove{putIn(0, 10)}, Rates: []model.GoalRate{weekly(0, "2026-03-09", 20)}})
	must(t, err)
	bike := try.Stored.Goal
	writeGoals(t, s, model.GoalWrites{Moves: []model.GoalMove{putIn(bike, 30)}, Rates: []model.GoalRate{weekly(bike, "2026-03-16", 40)}})
	gone := goals(t, s).Goals[0]
	gone.Removed = "2026-03-02"
	writeGoals(t, s, model.GoalWrites{Change: []model.Goal{gone}})

	later, err := s.SettleGoalToken(t.Context(), 1, "one")
	must(t, err)
	want := model.GoalStored{Kind: "put-in", Goal: bike, Name: "Bike", Currency: model.CurrencyOf("EUR"), Amount: 10, Saving: 20, Every: model.Weekly, From: "2026-03-09"}
	equal(t, *later.Stored, want)
	equal(t, *try.Stored, want)
}

func TestAVoidTokenIsForgottenAfterAMonthAndAHeldOneNever(t *testing.T) {
	t.Parallel()
	s, _, _ := household(t)
	now := noon
	s.SetClock(func() time.Time { return now })
	_, err := once(s, "held", model.GoalWrites{Add: aGoal("Bike")})
	must(t, err)
	tokens := func() int {
		n := 0
		must(t, s.db.QueryRow(`SELECT count(*) FROM goal_tokens`).Scan(&n))
		return n
	}
	for _, c := range []struct {
		token string
		days  int
		left  int
	}{{"old", 0, 2}, {"kept", 20, 3}, {"last", 20, 3}} {
		now = now.AddDate(0, 0, c.days)
		_, err := s.SettleGoalToken(t.Context(), 1, c.token)
		must(t, err)
		equal(t, tokens(), c.left)
	}
	held, err := s.SettleGoalToken(t.Context(), 1, "held")
	must(t, err)
	equal(t, held.State, model.TryHeld)
}

// Of two copies that come at once, one stores and the other finds it stored.
func TestCopiesOfASaveAtTheSameTimeStoreItOnce(t *testing.T) {
	t.Parallel()
	s, _, _ := household(t)
	bike := writeGoals(t, s, model.GoalWrites{Add: aGoal("Bike")})
	var group sync.WaitGroup
	tries := make([]*model.GoalTry, 8)
	for i := range tries {
		group.Go(func() { tries[i], _ = once(s, "one", model.GoalWrites{Moves: []model.GoalMove{putIn(bike, 10)}}) })
	}
	group.Wait()
	stored := 0
	for _, try := range tries {
		if try != nil && try.State == model.TryHeld && !try.Replay {
			stored++
		}
	}
	equal(t, []int{stored, len(goals(t, s).Moves)}, []int{1, 1})
}

func TestAPurchaseBelongsToOneGoalAndCountsAgainWhenItsPickIsUndone(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("one", model.StatusBooked, 100), entry("two", model.StatusBooked, 200), traced(savings, "private", 300))
	one, two := entryKeyed(t, s, "one"), entryKeyed(t, s, "two")
	bike := bought(t, s, one)
	tiedTo(t, s, one)
	hidden := model.Entry{Account: savings, Key: "private"}
	wantErr(t, refused(s, model.GoalWrites{Link: &model.GoalLink{Goal: bike, Purchase: hidden.ID()}}), model.ErrNotFound)

	writeGoals(t, s, model.GoalWrites{Link: &model.GoalLink{Goal: bike, Purchase: two.ID()}})
	equal(t, goals(t, s).Goals[0].Purchase, two.ID())
	equal(t, ledger(t, s).Exclusions, map[[2]string]bool{{main, "one"}: false, {main, "two"}: true})
	sofa := bought(t, s, one)

	writeGoals(t, s, model.GoalWrites{Link: &model.GoalLink{Goal: bike}})
	equal(t, goals(t, s).Goals[0].Purchase, "")
	equal(t, ledger(t, s).Exclusions[[2]string{main, "two"}], false)

	gone := goals(t, s).Goals[1]
	gone.Removed = "2026-03-02"
	writeGoals(t, s, model.GoalWrites{Change: []model.Goal{gone}})
	equal(t, ledger(t, s).Exclusions[[2]string{main, "one"}], true)
	writeGoals(t, s, model.GoalWrites{Link: &model.GoalLink{Goal: bike, Purchase: one.ID()}})
	equal(t, goals(t, s).Goals[0].Purchase, one.ID())
	equal(t, goals(t, s).Goals[1].ID, sofa)
}

func TestAPurchaseAPersonLeftOutStaysOutWhenItsPickIsUndone(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("one", model.StatusBooked, 100))
	one := onlyEntry(t, s)
	must(t, s.SetExcluded(t.Context(), one.ID(), true))
	bike := bought(t, s, one)
	writeGoals(t, s, model.GoalWrites{Link: &model.GoalLink{Goal: bike, Purchase: one.ID()}}) // picked again
	writeGoals(t, s, model.GoalWrites{Link: &model.GoalLink{Goal: bike}})
	equal(t, ledger(t, s).Exclusions, map[[2]string]bool{{main, "one"}: true})
}

func TestCarryAGoalsPurchaseFromPendingToBooked(t *testing.T) {
	t.Parallel()
	hold := meal("", "PDNG", 2000, "2026-03-01", "Dinner")
	booked := meal("final", "BOOK", 2300, "2026-03-02", "Dinner incl. service")
	twin := meal("final", "BOOK", 2000, "2026-03-01", "Dinner")
	for name, reads := range map[string][][]model.Entry{
		"booked in the next read":          {{booked}},
		"dropped and booked later":         {{}, {booked}},
		"listed beside its booked twin":    {{hold, twin}, {twin}},
		"under a key the bank then reuses": {{booked}, {booked, meal("final", "BOOK", 900, "2026-03-02", "Other")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			read(t, s, id, hold)
			bought(t, s, byAmount(t, s, 2000))
			for _, entries := range reads {
				read(t, s, id, entries...)
			}
			for _, e := range ledger(t, s).Entries {
				if e.Account == main && e.Status == model.StatusBooked && e.Amount != 900 {
					tiedTo(t, s, e)
					writeGoals(t, s, model.GoalWrites{Link: &model.GoalLink{Goal: 1}})
					equal(t, ledger(t, s).Exclusions[[2]string{main, e.Key}], false)
					return
				}
			}
			t.Fatal("nothing was booked")
		})
	}
}

func TestCarryNoLinkToAGoalUntiedWhileItsPurchaseWaitsToBeBooked(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	goal := bought(t, s, byAmount(t, s, 2000))
	read(t, s, id)
	writeGoals(t, s, model.GoalWrites{Link: &model.GoalLink{Goal: goal}})
	read(t, s, id, meal("final", "BOOK", 2300, "2026-03-03", "Dinner incl. service"))
	equal(t, goals(t, s).Goals[0].Purchase, "")
	booked := byAmount(t, s, 2300)
	equal(t, ledger(t, s).Exclusions[[2]string{main, booked.Key}], false)
}

func TestARemovedPersonsGoalsStayAndOneLeftWithoutAnOwnerIsTheAdmins(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	robin := add(t, s, "Robin", "")
	move := putIn(0, 10)
	move.Person = sam.ID
	alone := writeGoals(t, s, model.GoalWrites{Add: aGoal("Bike", sam.ID), Moves: []model.GoalMove{move}})
	writeGoals(t, s, model.GoalWrites{Add: aGoal("Sofa", sam.ID, robin.ID)})

	must(t, s.RemovePerson(t.Context(), sam.ID))

	got := goals(t, s)
	equal(t, got.Goals[0].Owners, []int64{alex.ID})
	equal(t, got.Goals[1].Owners, []int64{robin.ID})
	move.Goal, move.Person = alone, 0
	equal(t, got.Moves, []model.GoalMove{move})
}

func TestRemovingAPersonForgetsWhichGoalBoughtTheirPrivatePurchase(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", model.StatusBooked, 100))
	sam := get[model.Person](t)(s.AddPerson(t.Context(), model.NewPerson{Name: "Sam", Email: "sam@example.com"}))
	bought(t, s, onlyEntry(t, s))
	_, err := s.db.ExecContext(t.Context(), `UPDATE accounts SET owner = ?, counts = 0 WHERE hash = ?`, sam.ID, main)
	must(t, err)

	must(t, s.RemovePerson(t.Context(), sam.ID))

	equal(t, goals(t, s).Goals[0].Purchase, "")
}

// saveOnce saves 10 in the first goal for one period, unless that period is settled.
func saveOnce(_ time.Time, _ model.Ledger, g model.GoalLedger) model.GoalWrites {
	if len(g.Goals) == 0 || len(g.Settled) > 0 {
		return model.GoalWrites{}
	}
	return model.GoalWrites{
		Moves:   []model.GoalMove{{Goal: g.Goals[0].ID, Day: "2026-03-02", Kind: model.MoveSaved, Amount: 10, First: "2026-03-02", Last: "2026-03-08"}},
		Settled: []model.SettledPeriod{{First: "2026-03-02", Last: "2026-03-08"}},
	}
}

func TestGoalsAreSettledBeforeAndAfterWhateverChangesABudget(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	same := func(l model.Ledger) model.Kept { return model.Kept{} }
	budget := func(s *Store, _ int64) error {
		return s.ChangeBudgets(ctx, func(model.Ledger) (model.BudgetPlan, error) {
			return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Matched: true}}}, Periods: []model.KeptPeriod{week("2026-02-02")}}, nil
		})
	}
	for name, path := range map[string]struct {
		do     func(s *Store, connection int64) error
		seen   func(model.Ledger) int // what the path changes
		closes bool                   // a person changes what budgets are, so what that makes due saves nothing
	}{
		"a budget": {budget, func(l model.Ledger) int { return len(l.Kept.Periods) }, true},
		"a bank read": {func(s *Store, id int64) error {
			_, err := s.SaveRead(ctx, model.Read{Connection: id, At: noon, Accounts: []model.AccountRead{{
				Account: main, Ticks: 1, State: model.AccountOpen, Entries: []model.Entry{entry("shop", model.StatusBooked, 100)},
			}}})
			return err
		}, func(l model.Ledger) int { return len(l.Entries) }, false},
		"the accounts that count": {func(s *Store, _ int64) error {
			return s.Count(ctx, model.CountChoice{Accounts: []string{main, savings}}, same)
		}, func(l model.Ledger) int {
			n := 0
			for _, a := range l.Accounts {
				if a.Counts {
					n++
				}
			}
			return n
		}, true},
		"an approval": {func(s *Store, id int64) error {
			_, err := s.SaveApproval(ctx, id, exampleBank, approval("again", account(main, "Main", "EUR"), account(joint, "Joint", "EUR")))
			return err
		}, func(l model.Ledger) int { return len(l.Accounts) }, false},
		"a bank disconnected": {func(s *Store, id int64) error { return s.Disconnect(ctx, id, same) },
			func(l model.Ledger) int { return len(l.Connections) }, true},
		"the tracking start": {func(s *Store, _ int64) error {
			return s.UpdateInstallation(ctx, func(i *model.Installation) { i.TrackFrom = "2026-01-01" })
		}, func(l model.Ledger) int { return len(l.Installation.TrackFrom) }, true},
		"the admin's time zone": {func(s *Store, _ int64) error {
			zone := "Europe/Dublin"
			var admin int64
			if err := s.db.QueryRowContext(ctx, `SELECT id FROM people WHERE admin = 1`).Scan(&admin); err != nil {
				return err
			}
			return s.ChangePerson(ctx, admin, model.PersonChange{TimeZone: &zone})
		}, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			get[model.Person](t)(s.Claim(ctx, "alex@example.com"))
			saves(t, s)
			var saw []int
			calls := 0
			s.SettleGoalsWith(func(_ time.Time, l model.Ledger, g model.GoalLedger) model.GoalWrites {
				calls++
				if path.seen != nil {
					saw = append(saw, path.seen(l))
				}
				// A week is due before the change, and another after it.
				first := model.Date("2026-02-02").AddDays(7 * min(calls-1, 1))
				last := first.AddDays(6)
				if slices.ContainsFunc(g.Settled, func(p model.SettledPeriod) bool { return p.First == first }) {
					return model.GoalWrites{}
				}
				return model.GoalWrites{
					Moves:   []model.GoalMove{{Goal: g.Goals[0].ID, Day: first, Kind: model.MoveSaved, Amount: 10, First: first, Last: last}},
					Settled: []model.SettledPeriod{{First: first, Last: last}},
				}
			})
			var before int
			if path.seen != nil {
				before = path.seen(ledger(t, s))
			}

			must(t, path.do(s, id))

			// A person's change asks once more, when the weeks from before today are closed.
			asked := 2
			if path.closes {
				asked = 3
			}
			equal(t, calls, asked)
			if path.seen != nil {
				after := path.seen(ledger(t, s))
				if before == after {
					t.Fatal("the change is not seen")
				}
				equal(t, saw[:2], []int{before, after})
			}
			got := goals(t, s)
			equal(t, len(got.Settled), 2)
			want := 2
			if path.closes {
				want = 1
			}
			equal(t, len(got.Moves), want)
		})
	}
}

func march(day int) time.Time { return time.Date(2026, 3, day, 12, 0, 0, 0, time.UTC) }

// onItsDays works goals out as the app does, on a day the test moves on.
func onItsDays(s *Store) *time.Time {
	now := new(time.Time)
	*now = march(9)
	s.SetClock(func() time.Time { return *now })
	s.SettleGoalsWith(func(at time.Time, l model.Ledger, g model.GoalLedger) model.GoalWrites {
		return figures.NewWithGoals(l, at, nil, g).Due()
	})
	return now
}

func editBudget(t *testing.T, s *Store, now time.Time, e model.BudgetEdit) {
	t.Helper()
	must(t, s.ChangeBudgets(t.Context(), func(l model.Ledger) (model.BudgetPlan, error) { return figures.New(l, now).Plan(e) }))
}

func byHand(first model.Date, amount model.Cents, every model.Length) model.BudgetInput {
	return model.BudgetInput{First: first, Amount: amount, Rhythm: model.Rhythm{Every: every, Day: 1}}
}

// savingWeekly adds a goal of 10 a week from Monday 9 March and records what is due by now.
func savingWeekly(t *testing.T, s *Store) {
	t.Helper()
	writeGoals(t, s, model.GoalWrites{Add: aGoal("Bike"), Rates: []model.GoalRate{{From: "2026-03-09", Amount: 10, Every: model.Weekly}}})
	writeGoals(t, s, model.GoalWrites{})
}

func savedFor(t *testing.T, s *Store) []model.Date {
	t.Helper()
	var out []model.Date
	for _, m := range goals(t, s).Moves {
		out = append(out, m.First)
	}
	return out
}

// typedWeekly has €150 a week typed in, and an entry from before the goals.
func typedWeekly(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	s, id := connected(t)
	old := entry("old", model.StatusBooked, 100)
	old.BookingDate = "2026-02-02"
	read(t, s, id, old)
	must(t, s.UpdateInstallation(t.Context(), func(i *model.Installation) { i.SetUp = true }))
	now := onItsDays(s)
	editBudget(t, s, *now, model.BudgetEdit{Op: model.BudgetOpChange, Input: byHand("", 15000, model.Weekly)})
	savingWeekly(t, s)
	return s, now
}

func TestABudgetPutInAndTakenOutSavesNoneOfTheWeeksItRecut(t *testing.T) {
	t.Parallel()
	s, now := typedWeekly(t)
	*now = march(11)
	editBudget(t, s, *now, model.BudgetEdit{Op: model.BudgetOpAdd, Input: byHand("2026-03-10", 60000, model.Monthly)})
	*now = march(32) // 1 April
	editBudget(t, s, *now, model.BudgetEdit{Op: model.BudgetOpRemove, Was: "2026-03-10"})
	writeGoals(t, s, model.GoalWrites{})
	equal(t, savedFor(t, s), []model.Date{"2026-03-09"})
}

func TestABudgetTypedForWeeksThatHaveEndedSavesNoneOfThem(t *testing.T) {
	t.Parallel()
	s, now := typedWeekly(t)
	*now = march(11)
	waiting := model.BudgetInput{First: "2026-03-16", Matched: true, Rhythm: model.DefaultRhythm}
	editBudget(t, s, *now, model.BudgetEdit{Op: model.BudgetOpAdd, Input: waiting})
	*now = march(46) // 15 April, and no transfer came
	writeGoals(t, s, model.GoalWrites{})
	editBudget(t, s, *now, model.BudgetEdit{Op: model.BudgetOpChange, Was: "2026-03-16", Input: byHand("2026-03-16", 15000, model.Weekly)})
	writeGoals(t, s, model.GoalWrites{})
	equal(t, savedFor(t, s), []model.Date{"2026-03-09"})
}

// transfer is the pair of bank entries that brings €450 of budget on a day.
func transfer(day model.Date) []model.Entry {
	in := traced(main, "in-"+string(day), 45000)
	out := traced(savings, "out-"+string(day), 45000)
	out.Credit = false
	in.BookingDate, out.BookingDate = day, day
	return []model.Entry{in, out}
}

// matchedWeekly follows a weekly transfer that last came on 2 March.
func matchedWeekly(t *testing.T) (*Store, int64, *time.Time) {
	t.Helper()
	s, id := connected(t)
	for _, day := range []model.Date{"2026-02-09", "2026-02-16", "2026-02-23", "2026-03-02"} {
		read(t, s, id, transfer(day)...)
	}
	now := onItsDays(s)
	savingWeekly(t, s)
	return s, id, now
}

func TestAWeekIsSavedForWhenItsTransferComesLate(t *testing.T) {
	t.Parallel()
	s, id, now := matchedWeekly(t)
	*now = march(11)
	writeGoals(t, s, model.GoalWrites{})
	equal(t, savedFor(t, s), []model.Date(nil))

	read(t, s, id, transfer("2026-03-09")...)

	equal(t, savedFor(t, s), []model.Date{"2026-03-09"})
}

func TestAWeekWhoseTransferComesAfterALaterWeekIsSavedForSavesNothing(t *testing.T) {
	t.Parallel()
	s, id, now := matchedWeekly(t)
	*now = march(16)
	read(t, s, id, transfer("2026-03-16")...)
	read(t, s, id, transfer("2026-03-09")...)

	equal(t, savedFor(t, s), []model.Date{"2026-03-16"})
}

func TestABudgetTypedTheDayItsWeekBeginsSavesThatWeek(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		op   model.BudgetOp
		zone string
		at   time.Time
	}{
		"added":   {op: model.BudgetOpAdd, at: march(16)},
		"changed": {op: model.BudgetOpChange, at: march(16)},
		// Sunday evening in UTC, and Monday already where the goals go by.
		"added where the day has begun": {model.BudgetOpAdd, "Asia/Tokyo", time.Date(2026, 3, 15, 20, 0, 0, 0, time.UTC)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, _, now := matchedWeekly(t)
			if c.zone != "" {
				alex := get[model.Person](t)(s.Claim(t.Context(), "alex@example.com"))
				must(t, s.ChangePerson(t.Context(), alex.ID, model.PersonChange{TimeZone: &c.zone}))
			}
			*now = c.at

			editBudget(t, s, now.In(cmp.Or(model.ParseTimeZone(c.zone), time.UTC)), model.BudgetEdit{Op: c.op, Input: byHand("2026-03-16", 15000, model.Weekly)})

			equal(t, savedFor(t, s), []model.Date{"2026-03-16"})
		})
	}
}

func TestTodaysWeekSavesAsIfTheWeeksClosedBeforeItHadSavedNothing(t *testing.T) {
	t.Parallel()
	type goal struct{ price, weekly model.Cents }
	for name, c := range map[string]struct {
		goals []goal
		want  []model.Cents // what each goal saves in the week of 6 April
		rates int           // one for each goal, and a pause for one that then has its price
	}{
		"a price the closed weeks would have reached": {[]goal{{3000, 1000}}, []model.Cents{1000}, 1},
		"a price they would have all but reached":     {[]goal{{3500, 1000}}, []model.Cents{1000}, 1},
		"a budget too small for both goals":           {[]goal{{10000, 10000}, {100000, 10000}}, []model.Cents{10000, 5000}, 3},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			old := entry("old", model.StatusBooked, 100)
			old.BookingDate = "2026-02-02"
			read(t, s, id, old)
			must(t, s.UpdateInstallation(t.Context(), func(i *model.Installation) { i.SetUp = true }))
			now := onItsDays(s)
			editBudget(t, s, *now, model.BudgetEdit{Op: model.BudgetOpChange, Input: byHand("", 15000, model.Weekly)})
			for _, g := range c.goals {
				bike := aGoal("Bike")
				bike.Price = g.price
				writeGoals(t, s, model.GoalWrites{Add: bike, Rates: []model.GoalRate{{From: "2026-03-16", Amount: g.weekly, Every: model.Weekly}}})
			}
			*now = march(11)
			waiting := model.BudgetInput{First: "2026-03-16", Matched: true, Rhythm: model.DefaultRhythm}
			editBudget(t, s, *now, model.BudgetEdit{Op: model.BudgetOpAdd, Input: waiting})
			*now = march(37) // 6 April, and no transfer came

			editBudget(t, s, *now, model.BudgetEdit{Op: model.BudgetOpChange, Was: "2026-03-16", Input: byHand("2026-03-16", 15000, model.Weekly)})

			equal(t, len(goals(t, s).Rates), c.rates)
			var got []model.Cents
			for _, m := range goals(t, s).Moves {
				equal(t, m.First, model.Date("2026-04-06"))
				got = append(got, m.Amount)
			}
			equal(t, got, c.want)
		})
	}
}

func TestABankConnectedAnewSavesTheWeekThatBeginsThatDay(t *testing.T) {
	t.Parallel()
	s, now := typedWeekly(t)
	*now = march(13)
	must(t, s.Disconnect(t.Context(), ledger(t, s).Connections[0].ID, nothingKept))
	*now = march(16)
	get[int64](t)(s.SaveApproval(t.Context(), 0, exampleBank, approval("anew", account(main, "Main", "EUR"))))

	must(t, s.Count(t.Context(), model.CountChoice{Accounts: []string{main}}, nothingKept))

	equal(t, savedFor(t, s), []model.Date{"2026-03-09", "2026-03-16"})
}

func TestGoalsAreSettledAsOfOneMomentAroundAChange(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	saves(t, s)
	// A clock that passes midnight between one reading and the next.
	now := time.Date(2026, 3, 15, 23, 59, 59, 0, time.UTC)
	s.SetClock(func() time.Time {
		now = now.Add(time.Second)
		return now.Add(-time.Second)
	})
	var seen []time.Time
	s.SettleGoalsWith(func(at time.Time, _ model.Ledger, _ model.GoalLedger) model.GoalWrites {
		seen = append(seen, at)
		return model.GoalWrites{}
	})

	must(t, s.UpdateInstallation(t.Context(), func(i *model.Installation) { i.SetUp = true }))

	equal(t, len(seen), 3)
	equal(t, seen, []time.Time{seen[0], seen[0], seen[0]})
}

func TestADeviceZoneSettlesOnlyWhenGoalsGoByIt(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	saves(t, s)
	var seen []string
	s.SettleGoalsWith(func(_ time.Time, _ model.Ledger, g model.GoalLedger) model.GoalWrites {
		seen = append(seen, g.Zone)
		if g.Zone == "" || len(g.Moves) > 0 {
			return model.GoalWrites{}
		}
		return model.GoalWrites{Moves: []model.GoalMove{{Goal: g.Goals[0].ID, Day: "2026-03-02", Kind: model.MoveSaved, Amount: 10, First: "2026-03-02", Last: "2026-03-08"}}}
	})
	dublin, tokyo := "Europe/Dublin", "Asia/Tokyo"

	must(t, s.SetLastZone(t.Context(), alex.ID, tokyo))
	equal(t, seen, []string{"", tokyo})
	equal(t, savedFor(t, s), []model.Date{"2026-03-02"})

	seen = nil
	must(t, s.SetLastZone(t.Context(), alex.ID, tokyo))
	must(t, s.SetLastZone(t.Context(), sam.ID, dublin))
	equal(t, seen, []string(nil))

	must(t, s.ChangePerson(t.Context(), alex.ID, model.PersonChange{TimeZone: &dublin}))
	seen = nil
	must(t, s.SetLastZone(t.Context(), alex.ID, "Europe/Lisbon"))
	equal(t, seen, []string(nil))
}

func TestAChangeToAGoalSeesWhatIsDueAsSaved(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	saves(t, s)
	s.SettleGoalsWith(saveOnce)
	equal(t, len(goals(t, s).Moves), 0) // reading stores nothing

	_, err := s.ChangeGoals(t.Context(), func(_ model.Ledger, g model.GoalLedger) (model.GoalWrites, error) {
		equal(t, len(g.Moves), 1)
		return model.GoalWrites{}, nil
	})
	must(t, err)
	equal(t, len(goals(t, s).Moves), 1)
}

func TestAGoalBroughtToItsPriceIsPausedInTheSameChange(t *testing.T) {
	t.Parallel()
	s, _ := typedWeekly(t)
	writeGoals(t, s, model.GoalWrites{Moves: []model.GoalMove{putIn(1, 890)}})
	got := goals(t, s).Rates
	equal(t, got[len(got)-1], model.GoalRate{Goal: 1, From: "2026-03-10", Resume: 10, Every: model.Weekly})
}

func TestAChangedBudgetOpensTheDaysThatNothingWasSavedForAndLeavesTheRest(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		open  model.Date
		took  bool
		want  []model.SettledPeriod
		rates []model.Date
	}{
		"days nothing was saved for": {"2026-03-12", false, []model.SettledPeriod{{First: "2026-03-02", Last: "2026-03-08"}, {First: "2026-03-09", Last: "2026-03-11"}}, []model.Date{"2026-03-09", "2026-03-12"}},
		"all of a period":            {"2026-03-09", false, []model.SettledPeriod{{First: "2026-03-02", Last: "2026-03-08"}}, []model.Date{"2026-03-09", "2026-03-09"}},
		"days saved for":             {"2026-03-12", true, []model.SettledPeriod{{First: "2026-03-02", Last: "2026-03-08"}, {First: "2026-03-09", Last: "2026-03-15"}}, []model.Date{"2026-03-09", "2026-03-12"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := open(t, t.TempDir())
			w := model.GoalWrites{
				Add:     aGoal("Bike"),
				Rates:   []model.GoalRate{{From: "2026-03-09", Amount: 10, Every: model.Weekly}, {From: "2026-03-16", Amount: 20, Every: model.Weekly}},
				Settled: []model.SettledPeriod{{First: "2026-03-02", Last: "2026-03-08"}, {First: "2026-03-09", Last: "2026-03-15"}},
			}
			if c.took {
				w.Moves = []model.GoalMove{{Day: "2026-03-09", Kind: model.MoveSaved, Amount: 10, First: "2026-03-09", Last: "2026-03-15"}}
			}
			writeGoals(t, s, w)
			s.SettleGoalsWith(func(_ time.Time, _ model.Ledger, g model.GoalLedger) model.GoalWrites {
				if g.Was == nil {
					return model.GoalWrites{}
				}
				return model.GoalWrites{Open: c.open}
			})

			must(t, s.UpdateInstallation(t.Context(), func(i *model.Installation) { i.SetUp = true }))

			got := goals(t, s)
			equal(t, got.Settled, c.want)
			equal(t, []model.Date{got.Rates[0].From, got.Rates[1].From}, c.rates)
		})
	}
}

// The account has no entry, so the weeks that nothing ran in are older than all the app has.
func TestAGoalThatGotItsPriceInAWeekNothingRanInStopsNoSave(t *testing.T) {
	t.Parallel()
	for name, do := range map[string]func(t *testing.T, s *Store, id int64, now time.Time){
		"settling by itself": func(t *testing.T, s *Store, _ int64, _ time.Time) {
			_, err := s.ChangeGoals(t.Context(), nil)
			must(t, err)
		},
		"a budget change": func(t *testing.T, s *Store, _ int64, now time.Time) {
			editBudget(t, s, now, model.BudgetEdit{Op: model.BudgetOpChange, Input: byHand("2026-03-30", 20000, model.Weekly)})
		},
		"money taken out": func(t *testing.T, s *Store, _ int64, _ time.Time) {
			writeGoals(t, s, model.GoalWrites{Moves: []model.GoalMove{{Goal: 1, Day: "2026-03-30", Kind: model.MoveTakenOut, Amount: -500, Name: "Sam"}}})
		},
		"the goal removed": func(t *testing.T, s *Store, _ int64, _ time.Time) {
			gone := goals(t, s).Goals[0]
			gone.Removed = "2026-03-30"
			writeGoals(t, s, model.GoalWrites{Change: []model.Goal{gone}})
		},
		"a bank read": func(t *testing.T, s *Store, id int64, _ time.Time) {
			read(t, s, id, entry("shop", model.StatusBooked, 100))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, id := connected(t)
			must(t, s.UpdateInstallation(t.Context(), func(i *model.Installation) { i.SetUp = true }))
			now := onItsDays(s)
			editBudget(t, s, *now, model.BudgetEdit{Op: model.BudgetOpChange, Input: byHand("", 15000, model.Weekly)})
			bike := aGoal("Bike")
			bike.Price = 3000
			writeGoals(t, s, model.GoalWrites{Add: bike, Rates: []model.GoalRate{{From: "2026-03-09", Amount: 2000, Every: model.Weekly}}})
			*now = march(30)

			do(t, s, id, *now)

			got := goals(t, s)
			var saved model.Cents
			for _, m := range got.Moves {
				if m.Kind == model.MoveSaved {
					saved += m.Amount
				}
			}
			equal(t, saved, model.Cents(3000))
			equal(t, got.Rates[1:], []model.GoalRate{{Goal: 1, From: "2026-03-23", Resume: 2000, Every: model.Weekly}})
		})
	}
}

func TestNothingIsLoadedToSettleGoalsWhenNoneCanBeDue(t *testing.T) {
	t.Parallel()
	week := func(first model.Date) model.SettledPeriod {
		return model.SettledPeriod{First: first, Last: first.AddDays(6)}
	}
	weekly := func(from model.Date) model.GoalRate {
		return model.GoalRate{From: from, Amount: 10, Every: model.Weekly}
	}
	paused := func(from model.Date) model.GoalRate {
		return model.GoalRate{From: from, Resume: 10, Every: model.Weekly}
	}
	done := aGoal("Bike")
	done.Bought = "2026-03-09"
	for name, c := range map[string]struct {
		w   model.GoalWrites
		on  time.Time
		due bool
	}{
		"no goals":                     {model.GoalWrites{}, march(11), false},
		"a goal that never saved":      {model.GoalWrites{Add: aGoal("Bike")}, march(11), false},
		"a bought goal":                {model.GoalWrites{Add: done, Rates: []model.GoalRate{weekly("2026-03-02")}}, march(11), false},
		"a pause from the same day":    {model.GoalWrites{Add: aGoal("Bike"), Rates: []model.GoalRate{weekly("2026-03-09"), paused("2026-03-09")}}, march(11), false},
		"a pause since the weeks done": {model.GoalWrites{Add: aGoal("Bike"), Rates: []model.GoalRate{weekly("2026-03-02"), paused("2026-03-09")}, Settled: []model.SettledPeriod{week("2026-03-02")}}, march(11), false},
		"a pause with a week to do":    {model.GoalWrites{Add: aGoal("Bike"), Rates: []model.GoalRate{weekly("2026-03-02"), paused("2026-03-16")}, Settled: []model.SettledPeriod{week("2026-03-02")}}, march(11), true},
		"this week done":               {model.GoalWrites{Add: aGoal("Bike"), Rates: []model.GoalRate{weekly("2026-03-09")}, Settled: []model.SettledPeriod{week("2026-03-09")}}, march(15), false},
		"the week after it":            {model.GoalWrites{Add: aGoal("Bike"), Rates: []model.GoalRate{weekly("2026-03-09")}, Settled: []model.SettledPeriod{week("2026-03-09")}}, march(16), true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := open(t, t.TempDir())
			s.SetClock(func() time.Time { return c.on })
			writeGoals(t, s, c.w)
			asked := false
			s.SettleGoalsWith(func(time.Time, model.Ledger, model.GoalLedger) model.GoalWrites {
				asked = true
				return model.GoalWrites{}
			})
			if !c.due {
				// Without one of its tables no ledger can be loaded.
				_, err := s.db.ExecContext(t.Context(), `ALTER TABLE exclusions RENAME TO away`)
				must(t, err)
			}
			_, err := s.ChangeGoals(t.Context(), nil)
			must(t, err)
			must(t, s.settled(t.Context(), func(*sql.Tx) error { return nil }))
			equal(t, asked, c.due)
		})
	}
}

func TestAPurchaseLeftOutByHandSinceItWasPickedStaysOutWhenItsPickIsUndone(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("one", model.StatusBooked, 100))
	one := onlyEntry(t, s)
	bike := bought(t, s, one)
	must(t, s.SetExcluded(t.Context(), one.ID(), false))
	must(t, s.SetExcluded(t.Context(), one.ID(), true))
	writeGoals(t, s, model.GoalWrites{Link: &model.GoalLink{Goal: bike}})
	equal(t, ledger(t, s).Exclusions, map[[2]string]bool{{main, "one"}: true})
}

func TestAFailedBudgetChangeKeepsNoGoalMoneySaved(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	saves(t, s)
	s.SettleGoalsWith(saveOnce)
	wantErr(t, s.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{}, sql.ErrTxDone
	}), sql.ErrTxDone)
	equal(t, len(goals(t, s).Moves), 0)
}
