package reader

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func TestABankThatRefusesHoldsBackNoOther(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		example := a.connect(exampleBank, household)
		sample := a.connect(sampleBank, savings)
		a.tick(household, savings)
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
		a.refresh()
		firstRead := time.Now().UTC()

		time.Sleep(time.Hour)
		a.bank.entries[savings.UID] = []model.Entry{purchase(savings, "lamp", today())}
		a.bank.fail(&model.RefusedError{RetryAt: time.Now().Add(2 * time.Hour)}, household)
		a.refresh()

		equal(t, a.stored(savings), []string{"lamp"})
		equal(t, a.account(savings).LastRead, time.Now().UTC())
		equal(t, a.account(household).LastRead, firstRead)
		equal(t, a.connection(example).NextTry, time.Now().Add(2*time.Hour).UTC())
		equal(t, a.connection(sample).NextTry, time.Time{})

		a.bank.fail(nil)
		time.Sleep(2*time.Hour - time.Second)
		a.refresh()
		equal(t, len(a.bank.reads(household)), 2)
		equal(t, len(a.bank.reads(savings)), 3)
		_, err := a.Prepare(t.Context(), model.ConnectRequest{Connection: example})
		must(t, err)

		time.Sleep(time.Second)
		a.refresh()
		equal(t, len(a.bank.reads(household)), 3)
		equal(t, a.account(household).LastRead, time.Now().UTC())
	})
}

func TestARefusalWaitsUntilTheTimeTheBankGivesWithinLimits(t *testing.T) {
	for name, c := range map[string]struct {
		given func(now time.Time) time.Time
		want  time.Duration
	}{
		"a time given":       {func(now time.Time) time.Time { return now.Add(2 * time.Hour) }, 2 * time.Hour},
		"no time given":      {func(time.Time) time.Time { return time.Time{} }, 6 * time.Hour},
		"a time in the past": {func(now time.Time) time.Time { return now.Add(-time.Hour) }, 15 * time.Minute},
		"a time far ahead":   {func(now time.Time) time.Time { return now.AddDate(1, 0, 0) }, 24 * time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				id := a.connect(exampleBank, household)
				a.bank.fail(&model.RefusedError{RetryAt: c.given(time.Now())})
				a.refresh()
				equal(t, time.Until(a.connection(id).NextTry), c.want)
			})
		})
	}
}

func TestAFailureWaitsLongerEachTimeUpToALimit(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household)
		a.bank.fail(errors.New("connection reset"))
		for _, want := range []time.Duration{time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour, 4 * time.Hour} {
			a.refresh()
			equal(t, time.Until(a.connection(id).NextTry), want)
			time.Sleep(want)
		}
		a.bank.fail(nil)
		a.refresh()
		equal(t, a.connection(id).Try, model.Try{LastTry: time.Now().UTC()})
	})
}

func TestABankThatNeverAnswersIsGivenUpOn(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household)
		a.bank.ask = func(ctx context.Context, _ call) error {
			<-ctx.Done()
			return ctx.Err()
		}
		a.refresh()
		equal(t, a.connection(id).Failures, 1)
	})
}

func TestABankThatEndsAccessIsNotAskedAgain(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		example := a.connect(exampleBank, household)
		a.connect(sampleBank, savings)
		a.tick(household, savings)
		a.bank.fail(model.ErrAccessEnded, household)
		a.refresh()
		equal(t, a.connection(example).Ended, true)

		a.bank.fail(nil)
		time.Sleep(pullGap)
		a.refresh()
		equal(t, len(a.bank.reads(household)), 1)
		equal(t, len(a.bank.reads(savings)), 2)
	})
}

func TestATickChangedDuringAReadLeavesOutOnlyThatAccount(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, pocket)
		a.tick(household)
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
		a.bank.entries[pocket.UID] = []model.Entry{transfer(pocket, household, "top-up")}
		release := a.bank.hold(pocket, nil)
		waiting := a.refreshing(t.Context())

		a.tick(household, pocket)
		release()
		must(t, <-waiting)
		equal(t, a.stored(household), []string{"bread"})
		equal(t, a.account(household).LastRead, time.Now().UTC())
		equal(t, a.account(pocket).LastRead, time.Time{})
		equal(t, a.traced(pocket), []string(nil))
	})
}

func TestAnAccountTheBankWillNotAnswerForHoldsBackNoOther(t *testing.T) {
	for name, c := range map[string]struct {
		err   error
		state model.AccountState
	}{
		"it cannot be read":    {model.ErrUnreadable, model.AccountUnreadable},
		"it cannot be reached": {model.ErrUnavailable, model.AccountOpen},
		"an entry is unusable": {errors.New("an entry has no day"), model.AccountOpen},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				id := a.connect(exampleBank, household, pocket, savings)
				a.tick(household)
				a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
				a.bank.entries[savings.UID] = []model.Entry{transfer(savings, household, "top-up")}
				a.bank.fail(c.err, pocket)
				a.refresh()

				equal(t, a.stored(household), []string{"bread"})
				equal(t, a.traced(savings), []string{"top-up"})
				equal(t, a.account(pocket).State, c.state)
				equal(t, a.account(pocket).LastRead, time.Time{})
				equal(t, a.connection(id).Try, model.Try{LastTry: time.Now().UTC()})
			})
		})
	}
}

func TestOfALeftOutAccountOnlyEntriesAreAskedFor(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, pocket)
		a.tick(household)
		a.refresh()
		for _, c := range a.bank.calls {
			if c.what == "balance" && c.account == pocket.UID {
				t.Error("asked for the balance of an account left out")
			}
		}
		equal(t, len(a.bank.reads(pocket)), 1)
	})
}

func TestAnAccountOfTwoApprovalsIsReadOnceThroughTheOneThatLastsLongest(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(sampleBank, household)
		a.connect(exampleBank, renewed(household))
		a.refresh()
		equal(t, len(a.bank.calls), 2) // the entries and the balance
		equal(t, a.bank.calls[0].account, renewed(household).UID)
	})
}

func TestAReadReachesBackFarEnough(t *testing.T) {
	day := func(ago int) model.Date { return today().AddDays(-ago) }
	for name, c := range map[string]struct {
		first func() []model.Entry // what the first read gives
		then  func(a *app)
		ago   int // of the day the second read asks from; -1 for all the history
	}{
		"over the last read, for what is booked late": {func() []model.Entry { return nil },
			func(*app) { time.Sleep(3 * 24 * time.Hour) }, 3 + overlapDays},
		"to the oldest entry not booked": {func() []model.Entry { return []model.Entry{pending(household, "hold", day(30))} },
			func(*app) { time.Sleep(24 * time.Hour) }, 31 + overlapDays},
		"over all, past the bank's days": {func() []model.Entry { return nil },
			func(*app) { time.Sleep(70 * 24 * time.Hour) }, -1},
		"over all, for an account unticked": {func() []model.Entry { return nil },
			func(a *app) { a.tick(pocket); time.Sleep(pullGap) }, -1},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				a.connect(exampleBank, household)
				a.connect(sampleBank, pocket)
				a.tick(household)
				a.bank.entries[household.UID] = c.first()
				a.refresh()
				equal(t, a.bank.reads(household)[0].since, "")

				c.then(a)
				a.refresh()
				want := model.Date("")
				if c.ago >= 0 {
					want = day(c.ago)
				}
				equal(t, a.bank.reads(household)[1].since, want)
			})
		})
	}
}

func TestPeopleAndTheTimerShareOneRead(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		release := a.bank.hold(household, nil)
		ctx, leave := context.WithCancel(t.Context())
		first := a.refreshing(ctx)
		second := a.refreshing(t.Context())
		running, end := context.WithCancel(t.Context())
		defer end()
		go a.Run(running)
		synctest.Wait()

		leave()
		wantErr(t, <-first, context.Canceled)
		release()
		must(t, <-second)
		equal(t, len(a.bank.reads(household)), 1)
	})
}

func TestPullingAgainWithinAMinuteAsksNoBankButJoinsARunningRead(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.refresh()
		for range 30 {
			a.refresh()
		}
		equal(t, len(a.bank.reads(household)), 1)

		time.Sleep(time.Minute)
		release := a.bank.hold(household, nil)
		first := a.refreshing(t.Context())
		time.Sleep(time.Second)
		second := a.refreshing(t.Context())
		select {
		case <-second:
			t.Fatal("a pull answered before the read running for it ended")
		default:
		}
		release()
		must(t, <-first)
		must(t, <-second)
		equal(t, len(a.bank.reads(household)), 2)
	})
}

func TestWithNobodyWaitingEachBankIsAskedFourTimesADayAtMost(t *testing.T) {
	for name, failure := range map[string]error{"answering": nil, "out of reach": model.ErrUnavailable} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				a.connect(exampleBank, household)
				a.connect(sampleBank, savings)
				a.bank.fail(failure, household)
				for range 14 { // two days, with a restart every few hours
					ctx, end := context.WithTimeout(t.Context(), 3*time.Hour+25*time.Minute)
					a.Run(ctx)
					end()
					a.restart()
				}
				for _, of := range []model.Account{household, savings} {
					reads := a.bank.reads(of)
					if len(reads) < 6 {
						t.Errorf("only %d reads of %s in two days", len(reads), of.Name)
					}
					for i, r := range reads {
						if r.visitor != nil {
							t.Error("a read of the timer names a visitor")
						}
						if i >= 4 && r.at.Sub(reads[i-4].at) <= 24*time.Hour {
							t.Errorf("five reads of %s within %v", of.Name, r.at.Sub(reads[i-4].at))
						}
					}
				}
			})
		})
	}
}

func TestATryCountsEvenWhenTheAppDiesDuringIt(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household)
		a.bank.hold(household, nil)
		a.refreshing(t.Context())
		equal(t, a.connection(id).LastTry, time.Now().UTC())
	})
}

func TestStoppingEndsTheReadAndBlamesNobody(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household)
		left := false
		a.bank.ask = func(ctx context.Context, _ call) error {
			<-ctx.Done()
			time.Sleep(time.Second)
			left = true
			return model.ErrUnavailable
		}
		ctx, end := context.WithCancel(t.Context())
		stopped := make(chan struct{})
		go func() { a.Run(ctx); close(stopped) }()
		waiting := a.refreshing(t.Context())
		before := a.connection(id)
		end()
		<-stopped
		if !left {
			t.Error("Run returned while the bank was still being asked")
		}
		if <-waiting == nil {
			t.Error("the person waiting was told all is well")
		}
		equal(t, a.connection(id), before)

		time.Sleep(pullGap)
		asked := len(a.bank.calls)
		if a.Refresh(t.Context(), phone) == nil || len(a.bank.calls) != asked {
			t.Error("the bank was asked after the end")
		}
	})
}

func TestTheReaderGoesByTheClockItIsGiven(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		ahead := time.Now().AddDate(1, 0, 0)
		a.clock = func() time.Time { return ahead }
		a.restart()
		id, err := a.store.SaveApproval(t.Context(), 0, exampleBank.BankID, approvalOf("session", model.BankInfo{MaxAccess: 500 * 24 * time.Hour}, household))
		must(t, err)
		a.refresh()
		equal(t, a.connection(id).LastTry, ahead.UTC())
		equal(t, a.account(household).LastRead, ahead.UTC())
	})
}

func TestAnUnusableBalanceKeepsTheEntriesAndTheLastBalance(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.refresh()
		firstRead := time.Now().UTC()
		time.Sleep(time.Hour)
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
		a.bank.balances[household.UID] = 777
		a.bank.ask = func(_ context.Context, c call) error {
			if c.what == "balance" {
				return fmt.Errorf("no balance the app can use: %w", model.ErrUnavailable)
			}
			return nil
		}
		a.refresh()
		equal(t, a.stored(household), []string{"bread"})
		equal(t, a.account(household).Amount, model.Cents(12345))
		equal(t, a.account(household).BalanceRead, firstRead)
		equal(t, a.account(household).LastRead, time.Now().UTC())
		equal(t, a.account(household).State, model.AccountOpen)
	})
}

func TestAReadThatWaitsForAnEarlierOneHasItsOwnTimeLimit(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, pocket)
		a.tick(household)
		a.bank.hold(pocket, nil) // never let go: the first read runs to its limit
		waiting := a.refreshing(t.Context())
		must(t, a.Count(t.Context(), []string{household.Hash, pocket.Hash}, phone))
		must(t, <-waiting)
		equal(t, a.account(pocket).InFigures(), true)
	})
}

func TestTheTimerLoadsEverythingOnlyWhenABankIsDue(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.refresh()
		a.loads.Store(0)
		ctx, end := context.WithTimeout(t.Context(), 12*time.Hour)
		defer end()
		a.Run(ctx) // 144 ticks, in which the bank is due once
		if n := a.loads.Load(); n > 4 {
			t.Errorf("everything stored was loaded %d times", n)
		}
		equal(t, len(a.bank.reads(household)), 2)
	})
}

func TestABankThatGivesNoAccountThatCountsWholeIsTriedAgainOnlyAfterAWait(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household)
		a.bank.ask = func(_ context.Context, c call) error {
			if c.what == "balance" {
				return fmt.Errorf("no balance the app can use: %w", model.ErrUnavailable)
			}
			return nil
		}
		for _, wait := range []time.Duration{time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour} {
			a.refresh()
			equal(t, time.Until(a.connection(id).NextTry), wait)
			asked := len(a.bank.calls)
			time.Sleep(wait - time.Second)
			a.refresh()
			equal(t, len(a.bank.calls), asked)
			time.Sleep(time.Second)
		}
	})
}

func TestOneAccountThatCountsReadWholeIsEnoughToAskAgainWithoutAWait(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household, pocket)
		a.tick(household, pocket)
		a.bank.ask = func(_ context.Context, c call) error {
			if c.what == "balance" && c.account == pocket.UID {
				return fmt.Errorf("no balance the app can use: %w", model.ErrUnavailable)
			}
			return nil
		}
		a.refresh()
		equal(t, a.connection(id).Try, model.Try{LastTry: time.Now().UTC()})
		equal(t, a.account(pocket).LastRead, time.Now().UTC())
		time.Sleep(pullGap)
		a.refresh()
		equal(t, len(a.bank.reads(household)), 2)
	})
}

func TestASavedReadHandsItsNewPurchasesOnAndThenSignals(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.tick(household)
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
		a.refresh()
		equal(t, len(a.categorised), 1)
		equal(t, len(a.categorised[0]), 1)
		equal(t, a.signals, 1)

	})
}

func TestPurchasesAreCategorisedWithoutHoldingTheReadersLock(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.tick(household)
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
		a.refresh()
		equal(t, len(a.categorised), 1)
		equal(t, a.catLocked, false)
	})
}

func TestAMissedCategorisingIsRetriedWithExactlyThosePurchasesByTheNextRead(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.tick(household)
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
		a.catErr = errors.New("the ledger could not be loaded")
		a.refresh()
		equal(t, a.signals, 1) // the notifier is still told
		equal(t, len(a.categorised), 1)
		missed := a.categorised[0]
		equal(t, len(missed), 1)

		a.catErr = nil
		time.Sleep(pullGap)
		a.refresh() // brings nothing new
		equal(t, len(a.categorised), 2)
		equal(t, slices.Equal(a.categorised[1], missed), true)

		time.Sleep(pullGap)
		a.refresh()
		equal(t, len(a.categorised[2]), 0) // nothing is missed any more
	})
}

func TestAFailedRetryKeepsThePurchasesAndTheNewOnesJoinThem(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.tick(household)
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
		a.catErr = errors.New("the ledger could not be loaded")
		a.refresh()
		missed := a.categorised[0]

		time.Sleep(pullGap)
		a.refresh() // fails again, with the same purchase still waiting
		equal(t, slices.Equal(a.categorised[1], missed), true)

		a.bank.entries[household.UID] = append(a.bank.entries[household.UID], purchase(household, "milk", today()))
		time.Sleep(pullGap)
		a.refresh() // fails again, with a new purchase besides
		equal(t, len(a.categorised[2]), 2)
		equal(t, slices.Contains(a.categorised[2], missed[0]), true)

		a.catErr = nil
		time.Sleep(pullGap)
		a.refresh()
		equal(t, len(a.categorised[3]), 2) // the two purchases, the first kept through both failures
		time.Sleep(pullGap)
		a.refresh()
		equal(t, len(a.categorised[4]), 0)
	})
}
