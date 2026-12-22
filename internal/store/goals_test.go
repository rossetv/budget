package store

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	figures "github.com/rossetv/budget/internal/rules"
)

func aGoal(name string, owners ...int64) *model.Goal {
	return &model.Goal{GoalDetails: model.GoalDetails{Name: name, Price: 900, Owners: owners}, Currency: "EUR", Added: noon}
}

func putIn(goal int64, amount model.Cents, token string) model.GoalMove {
	return model.GoalMove{Goal: goal, Day: "2026-03-02", Kind: model.MovePutIn, Amount: amount, Name: "Sam", Token: token}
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
	g.Target, g.Category, g.Note, g.Token = "2026-09-01", model.CategoryEatingOut, "red", "add-1"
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
				return model.GoalWrites{Moves: []model.GoalMove{putIn(id, 30, "")}}, nil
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
	var seen []string
	s.SettleGoalsWith(func(_ model.Ledger, g model.GoalLedger) model.GoalWrites {
		seen = append(seen, g.Zone)
		return model.GoalWrites{}
	})
	must(t, s.ChangePerson(t.Context(), alex.ID, model.PersonChange{TimeZone: &dublin}))
	equal(t, seen, []string{tokyo, dublin})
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
		return model.GoalWrites{Add: aGoal("Sofa"), Moves: []model.GoalMove{putIn(0, 10, "")}, Link: &model.GoalLink{Purchase: e.ID()}}, nil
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

func TestARepeatedGoalTokenSavesNothingTwice(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	g := aGoal("Bike")
	g.Token = "add-1"
	add := model.GoalWrites{Add: g, Moves: []model.GoalMove{putIn(0, 10, "first-1")}}
	id := writeGoals(t, s, add)
	equal(t, writeGoals(t, s, add), id)

	move := model.GoalWrites{Moves: []model.GoalMove{putIn(id, 20, "move-1")}}
	writeGoals(t, s, move)
	equal(t, writeGoals(t, s, move), int64(0))

	got := goals(t, s)
	equal(t, len(got.Goals), 1)
	equal(t, len(got.Moves), 2)
}

func TestAPurchaseBelongsToOneGoalAndStaysLeftOutWhenUntied(t *testing.T) {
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
	sofa := bought(t, s, one)

	writeGoals(t, s, model.GoalWrites{Link: &model.GoalLink{Goal: bike}})
	equal(t, goals(t, s).Goals[0].Purchase, "")
	equal(t, ledger(t, s).Exclusions[[2]string{main, "two"}], true)

	gone := goals(t, s).Goals[1]
	gone.Removed = "2026-03-02"
	writeGoals(t, s, model.GoalWrites{Change: []model.Goal{gone}})
	equal(t, ledger(t, s).Exclusions[[2]string{main, "one"}], true)
	writeGoals(t, s, model.GoalWrites{Link: &model.GoalLink{Goal: bike, Purchase: one.ID()}})
	equal(t, goals(t, s).Goals[0].Purchase, one.ID())
	equal(t, goals(t, s).Goals[1].ID, sofa)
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
	equal(t, ledger(t, s).Exclusions[[2]string{main, booked.Key}], true)
}

func TestARemovedPersonsGoalsStayAndOneLeftWithoutAnOwnerIsTheAdmins(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	robin := add(t, s, "Robin", "")
	move := putIn(0, 10, "")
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
func saveOnce(_ model.Ledger, g model.GoalLedger) model.GoalWrites {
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
			writeGoals(t, s, model.GoalWrites{Add: aGoal("Bike")})
			var saw []int
			calls := 0
			s.SettleGoalsWith(func(l model.Ledger, g model.GoalLedger) model.GoalWrites {
				calls++
				if path.seen != nil {
					saw = append(saw, path.seen(l))
				}
				// Each time it is asked, another week is due.
				first := model.Date("2026-02-02").AddDays(7 * (calls - 1))
				last := first.AddDays(6)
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

			equal(t, calls, 2)
			if path.seen != nil {
				after := path.seen(ledger(t, s))
				if before == after {
					t.Fatal("the change is not seen")
				}
				equal(t, saw, []int{before, after})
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
	s.SettleGoalsWith(func(l model.Ledger, g model.GoalLedger) model.GoalWrites {
		return figures.NewWithGoals(l, *now, nil, g).Due()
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

func TestAWeekIsSavedForWhenItsTransferComesLate(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	transfer := func(day model.Date) []model.Entry {
		in := traced(main, "in-"+string(day), 45000)
		out := traced(savings, "out-"+string(day), 45000)
		out.Credit = false
		in.BookingDate, out.BookingDate = day, day
		return []model.Entry{in, out}
	}
	for _, day := range []model.Date{"2026-02-09", "2026-02-16", "2026-02-23", "2026-03-02"} {
		read(t, s, id, transfer(day)...)
	}
	now := onItsDays(s)
	savingWeekly(t, s)
	*now = march(11)
	writeGoals(t, s, model.GoalWrites{})
	equal(t, savedFor(t, s), []model.Date(nil))

	read(t, s, id, transfer("2026-03-09")...)

	equal(t, savedFor(t, s), []model.Date{"2026-03-09"})
}

func TestADeviceZoneSettlesOnlyWhenGoalsGoByIt(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	var seen []string
	s.SettleGoalsWith(func(_ model.Ledger, g model.GoalLedger) model.GoalWrites {
		seen = append(seen, g.Zone)
		return model.GoalWrites{}
	})
	dublin, tokyo := "Europe/Dublin", "Asia/Tokyo"

	must(t, s.SetLastZone(t.Context(), alex.ID, tokyo))
	equal(t, seen, []string{"", tokyo})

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
	writeGoals(t, s, model.GoalWrites{Add: aGoal("Bike")})
	s.SettleGoalsWith(saveOnce)
	equal(t, len(goals(t, s).Moves), 0) // reading stores nothing

	_, err := s.ChangeGoals(t.Context(), func(_ model.Ledger, g model.GoalLedger) (model.GoalWrites, error) {
		equal(t, len(g.Moves), 1)
		return model.GoalWrites{}, nil
	})
	must(t, err)
	equal(t, len(goals(t, s).Moves), 1)
}

func TestAFailedBudgetChangeKeepsNoGoalMoneySaved(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	writeGoals(t, s, model.GoalWrites{Add: aGoal("Bike")})
	s.SettleGoalsWith(saveOnce)
	wantErr(t, s.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{}, sql.ErrTxDone
	}), sql.ErrTxDone)
	equal(t, len(goals(t, s).Moves), 0)
}
