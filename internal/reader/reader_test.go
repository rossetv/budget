package reader

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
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
				a.tick(household)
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
		a.tick(household)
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
		a.tick(household)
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
				a.tick(household, pocket)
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

func TestEveryAccountIsAskedForEntriesAndBalanceThoseThatCountFirst(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, pocket, household)
		a.tick(household)
		a.refresh()
		var asked []string
		for _, c := range a.bank.calls {
			asked = append(asked, c.what+" "+c.account)
		}
		equal(t, asked, []string{"entries uid-household", "balance uid-household", "entries uid-pocket", "balance uid-pocket"})
		equal(t, a.account(pocket).Amount, model.Cents(500))
		equal(t, a.account(pocket).BalanceRead, time.Now().UTC())
	})
}

func TestABalanceTheBankDoesNotGiveStaysUnknown(t *testing.T) {
	several := pocket
	several.Currency = ""
	for name, c := range map[string]struct {
		account model.Account
		err     error
	}{
		"none it can use, one in another currency included": {pocket, model.ErrUnavailable},
		"an account of several currencies":                  {several, nil},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				id := a.connect(exampleBank, household, c.account, savings)
				a.tick(household)
				a.bank.ask = func(_ context.Context, asked call) error {
					if asked.what == "balance" && asked.account == c.account.UID {
						return c.err
					}
					return nil
				}
				a.refresh()
				equal(t, a.account(c.account).LastRead, time.Now().UTC())
				equal(t, a.account(c.account).BalanceRead, time.Time{})
				equal(t, a.account(savings).Amount, model.Cents(99900))
				equal(t, a.connection(id).Try, model.Try{LastTry: time.Now().UTC()})
			})
		})
	}
}

func TestTroubleWithAnAccountThatDoesNotCountLeavesTheBankAsItWas(t *testing.T) {
	for name, c := range map[string]struct {
		err   error
		after int // the reads of the account behind the one in trouble
	}{
		"a refusal":       {&model.RefusedError{}, 0},
		"an ended access": {model.ErrAccessEnded, 0},
		"a failure":       {model.ErrUnavailable, 1},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				id := a.connect(exampleBank, household, pocket, savings)
				a.tick(household)
				a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
				a.bank.fail(c.err, pocket)
				a.refresh()

				equal(t, a.stored(household), []string{"bread"})
				equal(t, len(a.bank.reads(savings)), c.after)
				equal(t, a.connection(id).Try, model.Try{LastTry: time.Now().UTC()})
				equal(t, a.connection(id).Ended, false)
			})
		})
	}
}

func TestARefusalForAnAccountThatDoesNotCountIsWaitedOut(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, pocket, savings)
		a.tick(household)
		a.bank.fail(&model.RefusedError{RetryAt: time.Now().Add(2 * time.Hour)}, pocket)
		a.refresh()

		a.bank.fail(nil)
		time.Sleep(2*time.Hour - time.Second)
		a.refresh()
		equal(t, len(a.bank.reads(household)), 2)
		equal(t, len(a.bank.reads(pocket)), 1)
		equal(t, len(a.bank.reads(savings)), 0)

		time.Sleep(pullGap)
		a.refresh()
		equal(t, len(a.bank.reads(pocket)), 2)
		equal(t, len(a.bank.reads(savings)), 1)
	})
}

func TestAnEndedAccessForAnAccountThatDoesNotCountIsWaitedOutOrApprovedAnew(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household, pocket)
		a.tick(household)
		a.bank.fail(model.ErrAccessEnded, pocket)
		a.refresh()
		time.Sleep(pullGap)
		a.refresh()
		equal(t, len(a.bank.reads(pocket)), 1)

		a.bank.fail(nil)
		_, err := a.approve(model.ConnectRequest{Connection: id}, approvalOf("second", exampleBank, renewed(household), renewed(pocket)))
		must(t, err)
		synctest.Wait()
		equal(t, len(a.bank.reads(renewed(pocket))), 1)
	})
}

func TestSlowAccountsThatDoNotCountShareATimeLimitAndTakeTurns(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household, pocket, savings)
		a.tick(household)
		a.bank.ask = func(ctx context.Context, c call) error {
			if c.account != pocket.UID {
				return nil
			}
			<-ctx.Done()
			return ctx.Err()
		}
		began := time.Now()
		a.refresh()
		equal(t, time.Since(began), 45*time.Second)
		equal(t, a.account(household).LastRead, began.UTC())
		equal(t, a.account(pocket).State, model.AccountOpen)
		equal(t, a.account(savings).State, model.AccountOpen)
		equal(t, len(a.bank.reads(savings)), 0)
		equal(t, a.connection(id).Try, model.Try{LastTry: began.UTC()})

		time.Sleep(pullGap)
		a.refresh()
		equal(t, len(a.bank.reads(savings)), 1)
	})
}

func TestASlowAccountThatDoesNotCountIsStillReadWithNobodyWaiting(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, pocket)
		a.tick(household)
		a.bank.ask = func(ctx context.Context, c call) error {
			if c.account != pocket.UID || c.what != "entries" {
				return nil
			}
			select {
			case <-time.After(50 * time.Second):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		began := time.Now()
		a.readWhenDue(t.Context())
		equal(t, a.account(pocket).LastRead, began.UTC())
	})
}

func TestAfterAFailureOnAnAccountThatCountsTheWaitIsNotSetByOneThatDoesNot(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household, pocket)
		a.tick(household)
		a.bank.ask = func(_ context.Context, c call) error {
			if c.account == pocket.UID {
				return &model.RefusedError{}
			}
			return model.ErrUnavailable
		}
		a.refresh()
		equal(t, time.Until(a.connection(id).NextTry), time.Minute)
	})
}

func TestABankWithNoAccountThatCountsNotesItsOwnTroubleAndIsNotWaitedFor(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		private := a.connect(sampleBank, savings)
		a.tick(household)
		release := a.bank.hold(savings, &model.RefusedError{})
		waiting := a.refreshing(t.Context())
		select {
		case err := <-waiting:
			must(t, err)
		default:
			t.Error("the refresh waits for a bank with nothing that counts")
		}
		release()
		synctest.Wait()
		equal(t, time.Until(a.connection(private).NextTry), refusalWait)
	})
}

func TestAWaitingEntryOfAnAccountThatDoesNotCountIsReadBackToAfterARestart(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household, pocket)
		a.tick(household)
		a.bank.entries[pocket.UID] = []model.Entry{pending(pocket, "hold", today().AddDays(-20))}
		a.refresh()
		from := today().AddDays(-20 - overlapDays)

		a.restart()
		time.Sleep(24 * time.Hour)
		a.refresh()
		equal(t, a.bank.reads(pocket)[1].since, from)
	})
}

func TestAnAccountStillToBeCaughtUpIsReadWhole(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	a := household
	a.Connection, a.LastRead, a.CatchUp = 1, now.Add(-time.Hour), true
	l := model.Ledger{Accounts: []model.Account{a}}
	equal(t, planFor(l, 1, now).accounts[0].since, "")
}

func TestAnAccountOfTwoApprovalsIsReadOnceThroughTheOneThatLastsLongest(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(sampleBank, household)
		a.connect(exampleBank, renewed(household))
		a.tick(household)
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
		a.tick(household)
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
		a.tick(household)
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
		a.tick(household)
		a.bank.hold(household, nil)
		a.refreshing(t.Context())
		equal(t, a.connection(id).LastTry, time.Now().UTC())
	})
}

func TestStoppingEndsTheReadAndBlamesNobody(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household)
		a.tick(household)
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
		a.tick(household)
		a.refresh()
		equal(t, a.connection(id).LastTry, ahead.UTC())
		equal(t, a.account(household).LastRead, ahead.UTC())
	})
}

func TestAnUnusableBalanceKeepsTheEntriesAndTheLastBalance(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.tick(household)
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
		must(t, a.Count(t.Context(), model.CountChoice{Accounts: []string{household.Hash, pocket.Hash}}, phone))
		must(t, <-waiting)
		equal(t, a.account(pocket).InFigures(), true)
	})
}

func TestTheTimerLoadsEverythingOnlyWhenABankIsDue(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.tick(household)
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
		a.tick(household)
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

var errBankFailed = fmt.Errorf("%w: %w", model.ErrBankFailed, model.ErrUnavailable)

// refusesHistory makes the bank fail every read of all the history, as one that keeps only the recent does.
func refusesHistory(_ context.Context, c call) error {
	if c.what == "entries" && c.since == "" {
		return errBankFailed
	}
	return nil
}

// questions gives the questions put to the bank since the last time, in order.
func (b *pretendBank) questions() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var found []string
	for _, c := range b.calls {
		q := c.what
		if c.since != "" {
			q += " from " + string(c.since)
		}
		found = append(found, q)
	}
	b.calls = nil
	return found
}

func TestARefusedHistoryIsReadFromNinetyDaysBackAndNotAskedForAgain(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household)
		a.tick(household)
		a.bank.ask = refusesHistory
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
		a.refresh()
		equal(t, a.bank.questions(), []string{"entries", "entries from " + string(today().AddDays(-90)), "balance"})
		equal(t, a.stored(household), []string{"bread"})
		equal(t, a.account(household).FullRefused, true)
		equal(t, a.connection(id).Try, model.Try{LastTry: time.Now().UTC()})

		time.Sleep(pullGap)
		a.refresh()
		equal(t, a.bank.questions(), []string{"entries from " + string(today().AddDays(-overlapDays)), "balance"})

		time.Sleep(81 * 24 * time.Hour) // too long to carry on from the last read
		a.refresh()
		equal(t, a.bank.questions(), []string{"entries from " + string(today().AddDays(-90)), "balance"})
		equal(t, strings.Count(a.logs.String(), "full history"), 1)
	})
}

func TestNoMoreIsAskedOfABankThatRefusesEndsAccessOrWillNotAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		full, recent error // of the entries, in full and from a day
		asked        int
	}{
		"asked too often":                     {full: &model.RefusedError{}, asked: 1},
		"access ended":                        {full: model.ErrAccessEnded, asked: 1},
		"not this account":                    {full: model.ErrUnreadable, asked: 1},
		"asked too often for the recent days": {full: errBankFailed, recent: &model.RefusedError{}, asked: 2},
		"access ended for the recent days":    {full: errBankFailed, recent: model.ErrAccessEnded, asked: 2},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				a.connect(exampleBank, household)
				a.tick(household)
				a.bank.ask = func(_ context.Context, asked call) error {
					if asked.since == "" {
						return c.full
					}
					return c.recent
				}
				a.refresh()
				equal(t, len(a.bank.questions()), c.asked)
			})
		})
	}
}

func TestNothingMoreIsAskedOnceAReadHasRunOutOfTime(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.connect(exampleBank, household)
		a.tick(household)
		a.bank.ask = func(ctx context.Context, _ call) error {
			<-ctx.Done()
			return errBankFailed
		}
		a.refresh()
		equal(t, a.bank.questions(), []string{"entries"})
	})
}

func TestABalanceIsReadWhenTheEntriesCannotBe(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household)
		a.tick(household)
		a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
		a.refresh()
		first := time.Now().UTC()
		time.Sleep(time.Hour)
		a.bank.balances[household.UID] = 777
		a.bank.ask = func(_ context.Context, c call) error {
			if c.what == "entries" {
				return model.ErrUnavailable
			}
			return nil
		}
		a.bank.questions()
		for _, wait := range []time.Duration{time.Minute, time.Hour, 2 * time.Hour} {
			a.refresh()
			equal(t, len(a.bank.questions()), 2) // one for the entries, one for the balance
			equal(t, a.account(household).Shown.Amount, model.Cents(777))
			equal(t, a.account(household).ShownRead, time.Now().UTC())
			equal(t, a.account(household).Amount, model.Cents(12345))
			equal(t, a.account(household).LastRead, first)
			equal(t, a.stored(household), []string{"bread"})
			equal(t, time.Until(a.connection(id).NextTry), wait)
			time.Sleep(wait - time.Second)
			a.refresh()
			equal(t, len(a.bank.questions()), 0)
			time.Sleep(time.Second)
		}
	})
}

func TestWhatTheBalanceMeetsAfterTheEntriesFailed(t *testing.T) {
	for name, c := range map[string]struct {
		balance error
		wait    time.Duration
		ended   bool
	}{
		"a refusal wins":      {balance: &model.RefusedError{}, wait: refusalWait},
		"an ended access too": {balance: model.ErrAccessEnded, ended: true},
		"a failure too":       {balance: model.ErrUnavailable, wait: time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				id := a.connect(exampleBank, household)
				a.tick(household)
				a.bank.ask = func(_ context.Context, asked call) error {
					if asked.what == "entries" {
						return model.ErrUnavailable
					}
					return c.balance
				}
				a.refresh()
				equal(t, a.account(household).ShownRead, time.Time{})
				equal(t, a.connection(id).Ended, c.ended)
				if !c.ended {
					equal(t, time.Until(a.connection(id).NextTry), c.wait)
				}
			})
		})
	}
}

func TestABalanceRefusedAfterTheEntriesFailedLeavesWhatIsStored(t *testing.T) {
	for name, failed := range map[string]error{"the bank fails": errBankFailed, "the bank cannot be reached": model.ErrUnavailable} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				id := a.connect(exampleBank, household)
				a.tick(household)
				held := purchase(household, "bread", today())
				held.Status = model.StatusPending
				a.bank.entries[household.UID] = []model.Entry{held}
				a.refresh()
				first := time.Now().UTC()
				time.Sleep(time.Hour)
				a.bank.ask = func(_ context.Context, asked call) error {
					if asked.what == "entries" {
						return failed
					}
					return &model.RefusedError{}
				}
				a.refresh()
				equal(t, a.stored(household), []string{"bread"})
				equal(t, a.account(household).LastRead, first)
				equal(t, time.Until(a.connection(id).NextTry), refusalWait)
			})
		})
	}
}

func TestABankWithNoAccountThatCountsWaitsAfterItsEntriesFail(t *testing.T) {
	several := pocket
	several.Currency = ""
	for name, c := range map[string]struct {
		account model.Account
		asked   int
		shown   model.Cents
	}{
		"of one currency":       {pocket, 2, 500},
		"of several currencies": {several, 1, 0},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				a.connect(sampleBank, savings)
				id := a.connect(exampleBank, c.account)
				a.tick(savings)
				a.bank.ask = func(_ context.Context, asked call) error {
					if asked.what == "entries" && asked.account == c.account.UID {
						return model.ErrUnavailable
					}
					return nil
				}
				a.refresh()
				equal(t, len(a.bank.questions()), 2+c.asked)
				equal(t, a.account(c.account).Shown.Amount, c.shown)
				equal(t, time.Until(a.connection(id).NextTry), time.Minute)
			})
		})
	}
}

func TestABalanceReadAloneForAnAccountThatDoesNotCountSetsNoWait(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		id := a.connect(exampleBank, household, pocket)
		a.tick(household)
		a.bank.ask = func(_ context.Context, c call) error {
			if c.what == "entries" && c.account == pocket.UID {
				return model.ErrUnavailable
			}
			return nil
		}
		a.refresh()
		equal(t, a.account(pocket).Shown.Amount, model.Cents(500))
		equal(t, a.connection(id).Try, model.Try{LastTry: time.Now().UTC()})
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

// Kept without their balance, new purchases would raise what looks to be left over.
func TestEntriesOfAUsualReadAreLeftWhenItsBalanceIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		history func(context.Context, call) error
		err     error
	}{
		"asked too often":                   {nil, &model.RefusedError{}},
		"access ended":                      {nil, model.ErrAccessEnded},
		"a bank known to refuse it in full": {refusesHistory, &model.RefusedError{}},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				a.connect(exampleBank, household)
				a.tick(household)
				a.bank.ask = c.history
				a.refresh()
				before := a.account(household)
				time.Sleep(pullGap)
				a.bank.entries[household.UID] = []model.Entry{purchase(household, "bread", today())}
				a.bank.ask = func(_ context.Context, asked call) error {
					if asked.what == "balance" {
						return c.err
					}
					return nil
				}
				a.refresh()

				equal(t, a.stored(household), []string(nil))
				equal(t, a.account(household).LastRead, before.LastRead)
				equal(t, a.account(household).ShownRead, before.ShownRead)
			})
		})
	}
}

// Left out too, they would have the refused history asked for again.
func TestTheReadThatLearnsHistoryIsRefusedKeepsItsEntriesThoughItsBalanceIsRefused(t *testing.T) {
	refusal := &model.RefusedError{}
	for name, c := range map[string]struct {
		of  model.Account
		err error
	}{
		"asked too often, counting": {household, refusal},
		"access ended, counting":    {household, model.ErrAccessEnded},
		"asked too often, private":  {pocket, refusal},
		"access ended, private":     {pocket, model.ErrAccessEnded},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				id := a.connect(exampleBank, household, pocket, savings)
				a.tick(household)
				a.bank.entries[c.of.UID] = []model.Entry{purchase(c.of, "bread", today())}
				a.bank.ask = func(ctx context.Context, asked call) error {
					if asked.account != c.of.UID {
						return nil
					}
					if asked.what == "balance" {
						return c.err
					}
					return refusesHistory(ctx, asked)
				}
				a.refresh()

				equal(t, a.account(c.of).LastRead, time.Now().UTC())
				equal(t, a.account(c.of).FullRefused, true)
				equal(t, a.account(c.of).ShownRead, time.Time{})
				counting, ended := c.of.UID == household.UID, errors.Is(c.err, model.ErrAccessEnded)
				asked := 3 // the history, the recent days and the balance
				if !counting {
					asked += 2 // the account that counts comes first
				}
				equal(t, len(a.bank.questions()), asked)
				equal(t, a.connection(id).Ended, counting && ended)
				if counting && !ended {
					equal(t, time.Until(a.connection(id).NextTry), refusalWait)
				} else {
					equal(t, a.connection(id).NextTry, time.Time{})
				}
				if counting && ended {
					return // nothing more is asked until the bank is approved anew
				}

				// The bank has nothing more to give, so what shows with the balance was kept from before.
				a.bank.entries[c.of.UID] = nil
				a.bank.fail(nil)
				time.Sleep(refusalWait - time.Second)
				a.refresh()
				equal(t, len(a.bank.reads(c.of)), 0)
				a.bank.questions()
				time.Sleep(pullGap)
				a.refresh()
				equal(t, a.bank.reads(c.of)[0].since, today().AddDays(-overlapDays))
				// The entries of an account that does not count are in no figure.
				if counting {
					equal(t, a.stored(c.of), []string{"bread"})
				}
			})
		})
	}
}
