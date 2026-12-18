package reader

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func TestTheFirstReadTakesAllTheHistoryForThePersonWaiting(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		a.bank.entries[household.UID] = []model.Entry{booked(household, "old", today().AddDays(-89))}
		start := time.Now().UTC()
		must(t, a.refresh())

		equal(t, a.stored(household), []string{"old"})
		equal(t, a.sync(), model.Sync{LastSuccess: start, LastTry: start, Balance: 12345})
		for _, c := range a.bank.calls {
			if c.since != "" || c.visitor == nil || *c.visitor != phone {
				t.Errorf("asked for the %s with %+v", c.what, c)
			}
		}
	})
}

func TestAReadReachesBackFarEnough(t *testing.T) {
	for name, c := range map[string]struct {
		stored func(day func(ago int) model.Date) []model.Entry
		ago    int // of the day asked from; -1 for all the history
	}{
		"over what may be booked late": {func(day func(int) model.Date) []model.Entry {
			return []model.Entry{booked(household, "a", day(30)), booked(household, "b", day(2))}
		}, 2 + overlapDays},
		"to the oldest entry not booked": {func(day func(int) model.Date) []model.Entry {
			return []model.Entry{booked(household, "a", day(2)), pending(household, "b", day(40)), pending(household, "", day(3))}
		}, 40 + overlapDays},
		"over all, when the oldest entry not booked is older than the bank's days": {func(day func(int) model.Date) []model.Entry {
			return []model.Entry{booked(household, "a", day(2)), pending(household, "b", day(95))}
		}, -1},
		"over all, when nothing booked is stored": {func(day func(int) model.Date) []model.Entry {
			return []model.Entry{pending(household, "b", day(1))}
		}, -1},
		"from today, when an entry is dated in the future": {func(day func(int) model.Date) []model.Entry {
			return []model.Entry{booked(household, "a", day(-300))}
		}, overlapDays},
	} {
		t.Run(name, func(t *testing.T) {
			connected(t, func(t *testing.T, a *app) {
				day := func(ago int) model.Date { return today().AddDays(-ago) }
				must(t, a.store.SaveRead(t.Context(), household.Hash, model.Read{At: time.Now(), Entries: c.stored(day)}))
				must(t, a.refresh())
				want := model.Date("")
				if c.ago >= 0 {
					want = day(c.ago)
				}
				equal(t, a.bank.reads(household)[0].since, want)
			})
		})
	}
}

func TestAReadIsSavedWholeOrNotAtAll(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		a.bank.entries[household.UID] = []model.Entry{pending(household, "coffee", today())}
		must(t, a.refresh())
		before := a.sync()

		time.Sleep(time.Hour)
		a.bank.entries[household.UID] = []model.Entry{booked(household, "tea", today())}
		a.bank.ask = func(_ context.Context, c call) error {
			if c.what == "balance" {
				return model.ErrUnavailable
			}
			return nil
		}
		wantErr(t, a.refresh(), model.ErrUnavailable)
		equal(t, a.stored(household), []string{"coffee"})
		equal(t, a.sync().LastSuccess, before.LastSuccess)
		equal(t, a.sync().Balance, before.Balance)
	})
}

func TestPeopleAndTheTimerShareOneRead(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		release := a.bank.hold(nil)
		ctx, leave := context.WithCancel(t.Context())
		first := a.refreshing(ctx)
		second := a.refreshing(t.Context())
		must(t, a.store.SaveSync(t.Context(), household.Hash, model.Sync{})) // so that the timer is due
		running, end := context.WithCancel(t.Context())
		go a.Run(running)
		synctest.Wait()

		leave()
		wantErr(t, <-first, context.Canceled)
		release()
		must(t, <-second)
		equal(t, len(a.bank.reads(household)), 1)
		end()
	})
}

func TestNothingIsAskedWhenItCannotBe(t *testing.T) {
	for name, c := range map[string]struct {
		change func(t *testing.T, a *app)
		want   error
	}{
		"no account is shown": {func(t *testing.T, a *app) {
			must(t, a.store.SetMain(t.Context(), ""))
		}, model.ErrNotFound},
		"the shown account is not in the approval": {func(t *testing.T, a *app) {
			must(t, a.store.SetMain(t.Context(), savings.Hash))
		}, model.ErrNotFound},
		"the bank ended access": {func(t *testing.T, a *app) {
			must(t, a.store.SaveSync(t.Context(), household.Hash, model.Sync{Ended: true}))
		}, model.ErrAccessEnded},
		"the approval ran out": {func(*testing.T, *app) {
			time.Sleep(exampleBank.MaxAccess)
		}, model.ErrAccessEnded},
		"the next try is still to come": {func(t *testing.T, a *app) {
			must(t, a.store.SaveSync(t.Context(), household.Hash, model.Sync{NextTry: time.Now().Add(time.Second)}))
		}, model.ErrNotYet},
	} {
		t.Run(name, func(t *testing.T) {
			connected(t, func(t *testing.T, a *app) {
				c.change(t, a)
				wantErr(t, a.refresh(), c.want)
				equal(t, len(a.bank.calls), 0)
			})
		})
	}
	t.Run("no approval is stored", func(t *testing.T) {
		home(t, func(t *testing.T, a *app) {
			must(t, a.store.SetMain(t.Context(), household.Hash))
			wantErr(t, a.refresh(), model.ErrNotFound)
		})
	})
}

func TestARefusalHoldsForEveryoneThroughARestartAndAnotherAccount(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		a.bank.fail(fmt.Errorf("429: %w", model.ErrRefused))
		wantErr(t, a.refresh(), model.ErrRefused)
		equal(t, a.sync().NextTry, time.Now().Add(6*time.Hour).UTC())
		asked := len(a.bank.calls)
		a.bank.fail(nil)

		a.restart()
		must(t, a.ChooseAccount(t.Context(), savings.Hash, phone))
		synctest.Wait()
		wantErr(t, a.refresh(), model.ErrNotYet)
		must(t, a.approve(approvalOf("second", household, savings)))
		synctest.Wait()
		time.Sleep(6*time.Hour - time.Second)
		wantErr(t, a.refresh(), model.ErrNotYet)
		equal(t, len(a.bank.calls), asked)

		time.Sleep(time.Second)
		must(t, a.refresh())
		equal(t, a.sync().NextTry, time.Time{})
	}, savings)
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
			connected(t, func(t *testing.T, a *app) {
				a.bank.fail(fmt.Errorf("429: %w", &model.RefusedError{RetryAt: c.given(time.Now())}))
				wantErr(t, a.refresh(), model.ErrRefused)
				equal(t, time.Until(a.sync().NextTry), c.want)
				asked := len(a.bank.calls)
				a.bank.fail(nil)

				a.restart()
				must(t, a.ChooseAccount(t.Context(), savings.Hash, phone))
				synctest.Wait()
				time.Sleep(c.want - time.Second)
				wantErr(t, a.refresh(), model.ErrNotYet)
				equal(t, len(a.bank.calls), asked)

				time.Sleep(time.Second)
				must(t, a.refresh())
			}, savings)
		})
	}
}

func TestAFailureWaitsLongerEachTimeUpToALimit(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		a.bank.fail(errors.New("connection reset"))
		for _, want := range []time.Duration{time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour, 4 * time.Hour} {
			wantErr(t, a.refresh(), model.ErrUnavailable)
			equal(t, time.Until(a.sync().NextTry), want)
			time.Sleep(want)
		}
		a.bank.fail(nil)
		must(t, a.refresh())
		a.bank.fail(model.ErrUnavailable)
		wantErr(t, a.refresh(), model.ErrUnavailable)
		equal(t, time.Until(a.sync().NextTry), time.Minute)
	})
}

func TestABankThatNeverAnswersIsGivenUpOn(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		a.bank.ask = func(ctx context.Context, _ call) error {
			<-ctx.Done()
			return ctx.Err()
		}
		wantErr(t, a.refresh(), model.ErrUnavailable)
		equal(t, a.sync().Failures, 1)
	})
}

func TestWithNobodyWaitingTheBankIsAskedFourTimesADayAtMost(t *testing.T) {
	for name, failure := range map[string]error{"answering": nil, "out of reach": model.ErrUnavailable} {
		t.Run(name, func(t *testing.T) {
			connected(t, func(t *testing.T, a *app) {
				a.bank.fail(failure)
				for range 14 { // two days, with a restart every few hours
					ctx, end := context.WithTimeout(t.Context(), 3*time.Hour+25*time.Minute)
					a.Run(ctx)
					end()
					a.restart()
				}
				reads := a.bank.reads(household)
				if len(reads) < 6 {
					t.Errorf("only %d reads in two days", len(reads))
				}
				for i, r := range reads {
					if r.visitor != nil {
						t.Error("a read of the timer names a visitor")
					}
					if i >= 4 && r.at.Sub(reads[i-4].at) <= 24*time.Hour {
						t.Errorf("five reads within %v", r.at.Sub(reads[i-4].at))
					}
				}
			})
		})
	}
}

func TestATryCountsEvenWhenTheAppDiesDuringIt(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		a.bank.hold(nil)
		a.refreshing(t.Context())
		equal(t, a.sync().LastTry, time.Now().UTC())
	})
}

func TestStoppingEndsTheReadAndBlamesNobody(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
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
		before := a.sync()
		end()
		<-stopped
		if !left {
			t.Error("Run returned while the bank was still being asked")
		}
		if <-waiting == nil {
			t.Error("the person waiting was told all is well")
		}
		equal(t, a.sync(), before)

		asked := len(a.bank.calls)
		if a.refresh() == nil || len(a.bank.calls) != asked {
			t.Error("the bank was asked after the end")
		}
	})
}

func TestOfOtherAccountsOnlyTracesOfBookedEntriesStay(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		a.bank.entries[dollars.UID] = []model.Entry{booked(dollars, "a", today().AddDays(-5)), pending(dollars, "b", today())}
		must(t, a.refresh())
		traces, err := a.store.Traces(t.Context(), household.Hash)
		must(t, err)
		equal(t, traces, []model.Trace{{Account: dollars.Hash, Reference: "a", Amount: 2550, Currency: "USD", BookingDate: today().AddDays(-5)}})
		equal(t, a.stored(dollars), nil)

		must(t, a.refresh())
		reads := a.bank.reads(dollars)
		equal(t, []model.Date{reads[0].since, reads[1].since}, []model.Date{"", today().AddDays(-5 - overlapDays)})
	}, dollars)
}

func TestAnotherAccountThatFailsCostsTheReadOnlyWhenAFigureCouldBeWrong(t *testing.T) {
	elsewhere := "DE89370400440532013000"
	received := transfer(household, "new", "")
	received.Credit, received.Debtor = true, model.Party{IBAN: elsewhere}
	check := transfer(household, "new", "")
	check.Amount = 0
	for name, c := range map[string]struct {
		entry model.Entry
		saved bool
	}{
		"a card purchase":                             {booked(household, "new", "2000-01-01"), true},
		"a transfer to an account elsewhere":          {transfer(household, "new", elsewhere), true},
		"a transfer from an account elsewhere":        {received, true},
		"an entry of nothing":                         {check, true},
		"a transfer already stored":                   {transfer(household, "stored", ""), true},
		"a transfer found in an account it read":      {transfer(household, "found", ""), true},
		"a transfer that names no account":            {transfer(household, "new", ""), false},
		"a transfer to the account it could not read": {transfer(household, "new", savings.IBAN), false},
	} {
		t.Run(name, func(t *testing.T) {
			connected(t, func(t *testing.T, a *app) {
				must(t, a.store.SaveRead(t.Context(), household.Hash, model.Read{
					At: time.Now(), Balance: 1, Entries: []model.Entry{booked(household, "stored", "2000-01-01")},
				}))
				a.bank.entries[household.UID] = []model.Entry{c.entry}
				a.bank.entries[dollars.UID] = []model.Entry{booked(dollars, "found", "2000-01-01")}
				a.bank.fail(model.ErrUnavailable, savings)
				err := a.refresh()
				if c.saved {
					must(t, err)
					equal(t, a.sync().Balance, 12345)
					return
				}
				wantErr(t, err, model.ErrUnavailable)
				equal(t, a.sync().Balance, 1)
				equal(t, a.sync().Failures, 1)
			}, savings, dollars)
		})
	}
}

func TestARefusalForAnotherAccountKeepsTheReadAndStillHolds(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		a.bank.fail(model.ErrRefused, savings)
		must(t, a.refresh())
		equal(t, a.sync().Balance, 12345)
		equal(t, len(a.bank.reads(dollars)), 0)
		wantErr(t, a.refresh(), model.ErrNotYet)
	}, savings, dollars)
}

// switching shows another account just before the reader saves how a read ended.
type switching struct {
	model.Store
	done bool
}

func (s *switching) SaveSync(ctx context.Context, account string, y model.Sync) error {
	if !y.NextTry.IsZero() && !s.done {
		s.done = true
		if err := s.SetMain(ctx, savings.Hash); err != nil {
			return err
		}
	}
	return s.Store.SaveSync(ctx, account, y)
}

func TestARefusalIsNeverSavedWithTheEarlierAccountsBalance(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		must(t, a.refresh())
		a.Reader.store = &switching{Store: a.store}
		a.bank.fail(model.ErrRefused)
		wantErr(t, a.refresh(), model.ErrRefused)
		y := a.sync()
		equal(t, y.Balance, 0)
		equal(t, y.LastSuccess, time.Time{})
		equal(t, y.NextTry, time.Now().Add(6*time.Hour).UTC())
	}, savings)
}
