package reader

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func TestAnotherBankIsAddedAndReadAtOnceButItsOnlyAccountDoesNotCount(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		added, err := a.approve(model.ConnectRequest{BankID: exampleBank.BankID}, approvalOf("first", exampleBank, household))
		must(t, err)
		equal(t, added, true)
		synctest.Wait()
		equal(t, a.account(household).Counts, false)
	})
}

func TestARenewalKeepsTheTicksAndReadsThroughTheNewApproval(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household, pocket)
		a.tick(pocket)
		added, err := a.approve(model.ConnectRequest{Connection: id}, approvalOf("second", exampleBank, renewed(household), renewed(pocket)))
		must(t, err)
		equal(t, added, false)
		synctest.Wait()
		equal(t, a.account(pocket).Counts, true)
		equal(t, a.account(household).Counts, false)
		equal(t, len(a.bank.reads(renewed(pocket))), 1)
		equal(t, len(a.ledger().Connections), 1)
	})
}

func TestARenewalThatLeavesOutAnAccountThatCountsIsTaken(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household, pocket)
		a.tick(household)
		a.refresh()

		// The bank no longer gives the account, as when it was closed or replaced.
		_, err := a.approve(model.ConnectRequest{Connection: id}, approvalOf("second", exampleBank, renewed(pocket)))
		must(t, err)
		synctest.Wait()
		equal(t, a.account(household).State, model.AccountNotApproved)
		equal(t, a.account(household).Counts, true)
		equal(t, len(a.bank.reads(renewed(pocket))), 1)
	})
}

func TestAnApprovalThatCannotBeUsedLeavesTheOldOne(t *testing.T) {
	for name, c := range map[string]struct {
		code    string
		session model.Session
		want    error
	}{
		"no account":         {"code", model.Session{ID: "second", ValidUntil: time.Now().Add(time.Hour)}, model.ErrNoAccount},
		"the person said no": {"", approvalOf("second", exampleBank, renewed(household)), model.ErrNotApproved},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				id := a.connect(exampleBank, household)
				a.bank.session = c.session
				state, err := a.Prepare(t.Context(), model.ConnectRequest{Connection: id})
				must(t, err)
				_, err = a.Start(t.Context(), state)
				must(t, err)
				_, err = a.Finish(t.Context(), state, c.code, phone)
				wantErr(t, err, c.want)
				equal(t, a.account(household).UID, household.UID)
			})
		})
	}
}

func TestALateFailureOfTheOldApprovalDoesNotEndTheNewOne(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household)
		a.tick(household)
		release := a.bank.hold(household, model.ErrAccessEnded)
		waiting := a.refreshing(t.Context())
		_, err := a.approve(model.ConnectRequest{Connection: id}, approvalOf("second", exampleBank, renewed(household)))
		must(t, err)
		release()
		must(t, <-waiting)
		equal(t, a.connection(id).Ended, false)
		equal(t, len(a.bank.reads(renewed(household))), 1)
		equal(t, a.account(household).LastRead, time.Now().UTC())
	})
}

func TestARefusalOfAReadCutShortStillHolds(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household)
		a.tick(household)
		release := a.bank.hold(household, &model.RefusedError{})
		waiting := a.refreshing(t.Context())
		_, err := a.approve(model.ConnectRequest{Connection: id}, approvalOf("second", exampleBank, renewed(household)))
		must(t, err)
		release()
		must(t, <-waiting)
		equal(t, a.connection(id).NextTry, time.Now().Add(refusalWait).UTC())
		equal(t, len(a.bank.reads(renewed(household))), 0)
	})
}

func TestCountingReadsAgainOnlyTheBanksWhoseTicksChanged(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.connect(sampleBank, savings, pocket)
		a.tick(household)
		a.refresh()
		a.kept = model.Kept{Moves: []model.Move{{Account: savings.Hash, Key: "k"}}}

		must(t, a.Count(t.Context(), model.CountChoice{Accounts: []string{household.Hash, savings.Hash}}, phone))
		synctest.Wait()
		equal(t, len(a.bank.reads(household)), 1)
		reads := a.bank.reads(savings)
		equal(t, len(reads), 2)
		equal(t, *reads[1].visitor, phone)
		equal(t, a.account(savings).InFigures(), true)
		// What the rules kept was worked out from the accounts as they were.
		equal(t, a.ledgers[len(a.ledgers)-1].Accounts[1].Counts, false)
		equal(t, a.ledger().Kept.Moves, a.kept.Moves)
	})
}

func TestCountingPassesOnWhatTheStoreRefuses(t *testing.T) {
	dollars := model.Account{UID: "uid-dollars", Hash: "hash-dollars", Name: "Dollars", Currency: "USD", State: model.AccountOpen}
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, dollars)
		wantErr(t, a.Count(t.Context(), model.CountChoice{Accounts: nil}, phone), model.ErrNoneCounts)
		wantErr(t, a.Count(t.Context(), model.CountChoice{Accounts: []string{household.Hash, dollars.Hash}}, phone), model.ErrCurrencies)
		synctest.Wait()
		equal(t, len(a.bank.calls), 0)
	})
}

func TestCountingQuietlySavesTheChoiceAndAsksNoBank(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, pocket)
		a.tick(household)
		a.refresh()
		before := len(a.bank.calls)

		must(t, a.CountQuietly(t.Context(), []string{household.Hash, pocket.Hash}))
		synctest.Wait()
		equal(t, a.account(pocket).Counts, true)
		equal(t, a.account(pocket).InFigures(), false)
		equal(t, len(a.bank.calls), before)
	})
}

func TestCountingQuietlyPassesOnWhatTheStoreRefuses(t *testing.T) {
	dollars := model.Account{UID: "uid-dollars", Hash: "hash-dollars", Name: "Dollars", Currency: "USD", State: model.AccountOpen}
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, dollars)
		wantErr(t, a.CountQuietly(t.Context(), nil), model.ErrNoneCounts)
		wantErr(t, a.CountQuietly(t.Context(), []string{household.Hash, dollars.Hash}), model.ErrCurrencies)
		synctest.Wait()
		equal(t, len(a.bank.calls), 0)
	})
}

func TestATickChangedDuringAReadIsReadAgainAfterIt(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, pocket)
		a.tick(household)
		release := a.bank.hold(pocket, nil)
		waiting := a.refreshing(t.Context())
		must(t, a.Count(t.Context(), model.CountChoice{Accounts: []string{household.Hash, pocket.Hash}}, phone))
		release()
		must(t, <-waiting)
		equal(t, len(a.bank.reads(pocket)), 2)
		equal(t, a.account(pocket).InFigures(), true)
	})
}

func TestDisconnectingKeepsWhatTheRulesGiveAndDropsTheRead(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		example := a.connect(exampleBank, household)
		a.connect(sampleBank, savings)
		a.tick(savings)
		a.kept = model.Kept{Moves: []model.Move{{Account: savings.Hash, Key: "k", Other: household.Hash}}}
		release := a.bank.hold(household, nil)
		waiting := a.refreshing(t.Context())

		disconnected := time.Now()
		must(t, a.Disconnect(t.Context(), example, phone))
		must(t, <-waiting)
		equal(t, time.Since(disconnected), 0) // the bank was not waited for
		release()
		l := a.ledger()
		equal(t, len(l.Connections), 1)
		equal(t, l.Kept.Moves, a.kept.Moves)
		wantErr(t, a.Disconnect(t.Context(), example, phone), model.ErrNotFound)
	})
}

func TestDisconnectingMakesNoAccountCount(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		example := a.connect(exampleBank, household)
		a.connect(sampleBank, savings)
		a.tick(household)

		must(t, a.Disconnect(t.Context(), example, phone))
		synctest.Wait()
		equal(t, a.account(savings).Counts, false)
		equal(t, len(a.bank.calls), 0)
	})
}

func TestTheFirstReadAfterAnAccountStartsToCountHandsOverTheRowsAlreadyHeld(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, pocket)
		a.tick(household)
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
		a.bank.entries[pocket.UID] = []model.Entry{purchase(pocket, "held", today())}
		a.refresh()
		time.Sleep(pullGap)
		a.bank.fail(&model.RefusedError{})
		a.refresh()
		a.categorised = nil
		must(t, a.Count(t.Context(), model.CountChoice{Accounts: []string{household.Hash, pocket.Hash}, Confirmed: []string{pocket.Hash}}, phone))
		synctest.Wait()
		equal(t, len(a.categorised), 0) // the bank may not be asked yet

		a.bank.fail(nil)
		time.Sleep(refusalWait)
		a.refresh()
		equal(t, a.categorised, [][]model.EntryKey{{{Account: pocket.Hash, Key: "held"}}})

		time.Sleep(pullGap)
		a.bank.entries[pocket.UID] = append(a.bank.entries[pocket.UID], purchase(pocket, "lamp", today()))
		a.categorised = nil
		a.refresh()
		equal(t, a.categorised, [][]model.EntryKey{{{Account: pocket.Hash, Key: "lamp"}}})
	})
}

func TestAnAccountStoppedOnItsOwnPageKeepsWhatTheRulesGaveAndItsViewers(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, pocket)
		admin, err := a.store.Claim(t.Context(), "alex@example.test")
		must(t, err)
		sam, err := a.store.AddPerson(t.Context(), model.NewPerson{Name: "Sam", Email: "sam@example.test"})
		must(t, err)
		both := []string{household.Hash, pocket.Hash}
		must(t, a.Count(t.Context(), model.CountChoice{Accounts: both, Confirmed: both}, phone))
		a.kept = model.Kept{Periods: []model.KeptPeriod{{First: "2026-02-16", Last: "2026-02-22", Rhythm: model.DefaultRhythm, Currency: "EUR", Matched: true}}}

		must(t, a.Count(t.Context(), model.CountChoice{Accounts: []string{household.Hash}, Viewers: map[string][]int64{pocket.Hash: {admin.ID, sam.ID}}}, phone))
		synctest.Wait()

		equal(t, a.ledger().Kept.Periods, a.kept.Periods)
		equal(t, a.account(pocket).Viewers, []int64{sam.ID})
	})
}

func TestAnAccountCountedAgainHandsOverOnlyWhatArrivedSinceItStopped(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, pocket)
		a.tick(household, pocket)
		old := purchase(pocket, "old", today().AddDays(-3))
		a.bank.entries[pocket.UID] = []model.Entry{old}
		a.refresh()
		time.Sleep(24 * time.Hour)
		a.tick(household)
		// "late" was booked before the account stopped, and the bank first sends it now.
		a.bank.entries[pocket.UID] = []model.Entry{old, purchase(pocket, "between", today()), purchase(pocket, "late", today().AddDays(-2))}
		a.refresh()

		// Counted and stopped again with no read between, which gives no row its turn.
		a.tick(household, pocket)
		time.Sleep(24 * time.Hour)
		a.tick(household)
		a.tick(household, pocket)
		a.categorised = nil
		a.refresh()
		equal(t, a.categorised, [][]model.EntryKey{{{Account: pocket.Hash, Key: "between"}, {Account: pocket.Hash, Key: "late"}}})
	})
}

func TestOnlyAnApprovalJustStartedIsTaken(t *testing.T) {
	start := func(a *app, state string) error {
		_, err := a.Start(a.t.Context(), state)
		return err
	}
	finish := func(a *app, state string) error {
		_, err := a.Finish(a.t.Context(), state, "code", phone)
		return err
	}
	newBank := model.ConnectRequest{BankID: exampleBank.BankID}
	for name, use := range map[string]func(t *testing.T, a *app, state string) error{
		"a return before the start":   func(_ *testing.T, a *app, state string) error { return finish(a, state) },
		"a start with another state":  func(_ *testing.T, a *app, _ string) error { return start(a, "made-up") },
		"a start with no state":       func(_ *testing.T, a *app, _ string) error { return start(a, "") },
		"a second start":              func(t *testing.T, a *app, state string) error { must(t, start(a, state)); return start(a, state) },
		"a return with another state": func(t *testing.T, a *app, state string) error { must(t, start(a, state)); return finish(a, "made-up") },
		"a start after ten minutes":   func(_ *testing.T, a *app, state string) error { time.Sleep(10 * time.Minute); return start(a, state) },
		"a return after ten minutes": func(t *testing.T, a *app, state string) error {
			must(t, start(a, state))
			time.Sleep(10 * time.Minute)
			return finish(a, state)
		},
		"a return after a restart": func(t *testing.T, a *app, state string) error {
			must(t, start(a, state))
			a.restart()
			return finish(a, state)
		},
		"one that another has replaced": func(t *testing.T, a *app, state string) error {
			_, err := a.Prepare(t.Context(), newBank)
			must(t, err)
			return start(a, state)
		},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				state, err := a.Prepare(t.Context(), newBank)
				must(t, err)
				wantErr(t, use(t, a, state), model.ErrUnknownReturn)
				equal(t, a.bank.opened, 0)
			})
		})
	}
	t.Run("a second return", func(t *testing.T) {
		home(t, func(t *testing.T, a *app) {
			a.bank.session = approvalOf("first", exampleBank, household)
			state, err := a.Prepare(t.Context(), newBank)
			must(t, err)
			must(t, start(a, state))
			wantErr(t, finish(a, "made-up"), model.ErrUnknownReturn)
			must(t, finish(a, state)) // the made-up one before did no harm
			wantErr(t, finish(a, state), model.ErrUnknownReturn)
			equal(t, a.bank.opened, 1)
		})
	})
}

func TestAnApprovalIsAskedForAtTheChosenBankForAsLongAsItGives(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		state, err := a.Prepare(t.Context(), model.ConnectRequest{BankID: otherBank.BankID})
		must(t, err)
		address, err := a.Start(t.Context(), state)
		must(t, err)
		equal(t, address, "https://bank.example.test/Autre Bank?state="+state)
		equal(t, time.Until(a.bank.untils[0]), otherBank.MaxAccess-clockMargin)
		i, err := a.store.Installation(t.Context())
		must(t, err)
		equal(t, i.Bank, otherBank.BankID)

		_, err = a.Prepare(t.Context(), model.ConnectRequest{BankID: model.BankID{Country: "IE", Name: "Nowhere"}})
		wantErr(t, err, model.ErrNotFound)
		_, err = a.Prepare(t.Context(), model.ConnectRequest{Connection: 7})
		wantErr(t, err, model.ErrNotFound)
	})
}

func TestAnApprovalIsTakenEvenWhenThePersonLeft(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.bank.session = approvalOf("first", exampleBank, household)
		state, err := a.Prepare(t.Context(), model.ConnectRequest{BankID: exampleBank.BankID})
		must(t, err)
		_, err = a.Start(t.Context(), state)
		must(t, err)
		ctx, leave := context.WithCancel(t.Context())
		leave()
		_, err = a.Finish(ctx, state, "code", phone)
		must(t, err)
		equal(t, len(a.ledger().Connections), 1)
	})
}

func TestBanksAreListedByCountry(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		list, err := a.Banks(t.Context(), "")
		must(t, err)
		equal(t, list, model.BankList{Countries: []string{"FR", "IE"}, Banks: []model.BankChoice{}})
		list, err = a.Banks(t.Context(), "IE")
		must(t, err)
		equal(t, list.Banks, []model.BankChoice{{Name: "A Bank", Days: 1}, {Name: "Example Bank", Days: 180}, {Name: "Sample Savings", Days: 90}})
	})
}

func TestTheLogSaysWhatHappenedAndNothingPrivate(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "reference-1", today())}
		a.bank.entries[pocket.UID] = []model.Entry{transfer(pocket, household, "reference-2")}
		_, err := a.approve(model.ConnectRequest{BankID: exampleBank.BankID}, approvalOf("session-secret", exampleBank, household, pocket, savings))
		must(t, err)
		must(t, a.Count(t.Context(), model.CountChoice{Accounts: []string{household.Hash}}, phone))
		synctest.Wait()
		a.bank.fail(model.ErrUnreadable, savings)
		time.Sleep(pullGap)
		a.refresh()
		a.bank.fail(model.ErrRefused, pocket)
		time.Sleep(pullGap)
		a.refresh()
		time.Sleep(refusalWait)
		for _, failure := range []error{model.ErrUnavailable, model.ErrRefused, model.ErrAccessEnded} {
			a.bank.fail(failure)
			a.refresh()
			time.Sleep(6 * time.Hour)
		}
		_, err = a.Finish(t.Context(), "made-up-state", "one-time-code", phone)
		wantErr(t, err, model.ErrUnknownReturn)

		log := a.logs.String()
		for _, said := range []string{"approved access", "read a bank", "not for one of its accounts", "could not be read", "refused", "access has ended", "does not belong"} {
			if !strings.Contains(log, said) {
				t.Errorf("the log does not say %q", said)
			}
		}
		for _, secret := range []string{"does not count", " counts=", "12345", "123.45", "2550", "60000", "Corner", household.IBAN, pocket.OtherID, "Alex", "Household", "Pocket",
			"session-secret", "one-time-code", "made-up-state", household.UID, phone.IP, "reference-1", "reference-2", "@"} {
			if strings.Contains(log, secret) {
				t.Errorf("the log holds %q", secret)
			}
		}
	})
}

func TestTheTrackingStartIsSavedAndNeverAfterToday(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		today := model.Date(time.Now().In(time.FixedZone("Dublin", 0)).Format(time.DateOnly))
		wantErr(t, a.SetTracking(t.Context(), "9999-01-01"), model.ErrFuture)
		equal(t, a.ledger().Installation.TrackingAsked, false)

		must(t, a.SetTracking(t.Context(), today))
		equal(t, a.ledger().Installation.TrackFrom, today)
		equal(t, a.ledger().Installation.TrackingAsked, true)

		must(t, a.SetTracking(t.Context(), ""))
		equal(t, a.ledger().Installation.TrackFrom, model.Date(""))
		equal(t, a.ledger().Installation.TrackingAsked, true)
	})
}

func TestChangingBudgetsSavesThePlanUnderTheLockOfTheReads(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.plan = model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Amount: 7000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Daily}}}}}
		tokyo, err := time.LoadLocation("Asia/Tokyo")
		must(t, err)
		ctx := model.WithTimeZone(t.Context(), tokyo)
		must(t, a.ChangeBudgets(ctx, model.BudgetEdit{Op: model.BudgetOpAdd}))
		equal(t, a.times[0].Location().String(), "Asia/Tokyo")
		equal(t, a.planLocked, true)
		equal(t, a.ledger().Budgets[0].Amount, model.Cents(7000))

		a.planErr = model.ErrSameDay
		wantErr(t, a.ChangeBudgets(t.Context(), model.BudgetEdit{Op: model.BudgetOpAdd}), model.ErrSameDay)
		equal(t, len(a.ledger().Budgets), 1)
	})
}

func TestTheTrackingStartHidesNothingFromTheRead(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.tick(household)
		must(t, a.SetTracking(t.Context(), model.DateOf(time.Now().UTC())))
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "old", today().AddDays(-40))}
		a.refresh()
		equal(t, a.stored(household), []string{"old"})
		equal(t, a.bank.reads(household)[0].since, "")
	})
}
