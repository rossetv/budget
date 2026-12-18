package reader

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func (a *app) main() string {
	a.t.Helper()
	i, err := a.store.Installation(a.t.Context())
	must(a.t, err)
	return i.Main
}

func (a *app) session() string {
	a.t.Helper()
	s, err := a.store.Session(a.t.Context())
	must(a.t, err)
	return s.ID
}

func TestTheOnlyEuroAccountIsShownAndReadAtOnce(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		must(t, a.approve(approvalOf("first", dollars, household)))
		equal(t, a.main(), household.Hash)
		synctest.Wait()
		equal(t, a.sync().Balance, 12345)
	})
}

func TestWithSeveralEuroAccountsTheAdminChooses(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		must(t, a.approve(approvalOf("first", dollars, household, savings)))
		synctest.Wait()
		equal(t, a.main(), "")
		equal(t, len(a.bank.calls), 0)

		wantErr(t, a.ChooseAccount(t.Context(), dollars.Hash, phone), model.ErrNotFound)
		wantErr(t, a.ChooseAccount(t.Context(), "hash-unknown", phone), model.ErrNotFound)
		must(t, a.ChooseAccount(t.Context(), savings.Hash, phone))
		synctest.Wait()
		equal(t, a.sync().Balance, 99900)
	})
}

func TestALateReadOfTheEarlierAccountIsDroppedAndItsPersonGetsTheNewOne(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		a.bank.entries[household.UID] = []model.Entry{booked(household, "late", today())}
		a.bank.hold(nil)
		waiting := a.refreshing(t.Context())
		must(t, a.ChooseAccount(t.Context(), savings.Hash, phone))
		must(t, <-waiting)
		equal(t, a.sync().Balance, 99900)
		equal(t, a.stored(household), nil)
	}, savings)
}

func TestARefusalOfAReadCutShortStillHolds(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		a.bank.hold(model.ErrRefused)
		waiting := a.refreshing(t.Context())
		must(t, a.ChooseAccount(t.Context(), savings.Hash, phone))
		wantErr(t, <-waiting, model.ErrNotYet)
		equal(t, a.sync().NextTry, time.Now().Add(6*time.Hour).UTC())
		equal(t, len(a.bank.reads(savings)), 0)
	}, savings)
}

func TestALateFailureOfTheOldApprovalDoesNotEndTheNewOne(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		a.bank.hold(model.ErrAccessEnded)
		waiting := a.refreshing(t.Context())
		a.bank.balances[renewed(household).UID] = 777
		must(t, a.approve(approvalOf("second", renewed(household))))
		must(t, <-waiting)
		equal(t, a.session(), "second")
		equal(t, a.sync().Ended, false)
		equal(t, a.sync().Balance, 777)
	})
}

func TestRenewingBringsBackAccessThatEnded(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		must(t, a.refresh())
		a.bank.fail(model.ErrAccessEnded)
		wantErr(t, a.refresh(), model.ErrAccessEnded)
		equal(t, a.sync().Ended, true)
		equal(t, a.sync().Balance, 12345)

		a.bank.hold(nil)
		must(t, a.approve(approvalOf("second", renewed(household))))
		equal(t, a.sync().Ended, false)
	})
}

func TestAnApprovalThatCannotBeUsedLeavesTheOldOne(t *testing.T) {
	for name, c := range map[string]struct {
		change func(b *pretendBank)
		code   string
		want   error
	}{
		"without the shown account": {func(b *pretendBank) { b.session = approvalOf("second", savings) }, "code", model.ErrNoAccount},
		"cancelled":                 {func(*pretendBank) {}, "", model.ErrNotApproved},
		"not opened":                {func(b *pretendBank) { b.openError = model.ErrUnavailable }, "code", model.ErrUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			connected(t, func(t *testing.T, a *app) {
				c.change(a.bank)
				state, err := a.Prepare(t.Context(), model.BankID{})
				must(t, err)
				_, err = a.Start(t.Context(), state)
				must(t, err)
				wantErr(t, a.Finish(t.Context(), state, c.code, phone), c.want)
				equal(t, a.session(), "first")
				equal(t, a.main(), household.Hash)
				must(t, a.refresh())
			})
		})
	}
	t.Run("without a euro account", func(t *testing.T) {
		home(t, func(t *testing.T, a *app) {
			wantErr(t, a.approve(approvalOf("first", dollars)), model.ErrNoAccount)
			_, err := a.store.Session(t.Context())
			wantErr(t, err, model.ErrNotFound)
		})
	})
}

func TestOnlyAnApprovalJustStartedIsTaken(t *testing.T) {
	start := func(a *app, state string) error {
		_, err := a.Start(a.t.Context(), state)
		return err
	}
	finish := func(a *app, state string) error { return a.Finish(a.t.Context(), state, "code", phone) }
	for name, use := range map[string]func(t *testing.T, a *app, state string) error{
		"a return before the start":   func(_ *testing.T, a *app, state string) error { return finish(a, state) },
		"a start with another state":  func(_ *testing.T, a *app, _ string) error { return start(a, "made-up") },
		"a start with no state":       func(_ *testing.T, a *app, _ string) error { return start(a, "") },
		"a second start":              func(t *testing.T, a *app, state string) error { must(t, start(a, state)); return start(a, state) },
		"a return with another state": func(t *testing.T, a *app, state string) error { must(t, start(a, state)); return finish(a, "made-up") },
		"a cancelled one, made up": func(t *testing.T, a *app, state string) error {
			must(t, start(a, state))
			return a.Finish(t.Context(), "made-up", "", phone)
		},
		"a start after ten minutes": func(_ *testing.T, a *app, state string) error { time.Sleep(10 * time.Minute); return start(a, state) },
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
			_, err := a.Prepare(t.Context(), model.BankID{})
			must(t, err)
			return start(a, state)
		},
	} {
		t.Run(name, func(t *testing.T) {
			home(t, func(t *testing.T, a *app) {
				state, err := a.Prepare(t.Context(), model.BankID{})
				must(t, err)
				wantErr(t, use(t, a, state), model.ErrUnknownReturn)
				equal(t, a.bank.opened, 0)
			})
		})
	}
	t.Run("a second return", func(t *testing.T) {
		home(t, func(t *testing.T, a *app) {
			a.bank.session = approvalOf("first", household)
			state, err := a.Prepare(t.Context(), model.BankID{})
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
		state, err := a.Prepare(t.Context(), otherBank.BankID)
		must(t, err)
		address, err := a.Start(t.Context(), state)
		must(t, err)
		equal(t, address, "https://bank.example.test/Autre Bank?state="+state)
		if lasts := time.Until(a.bank.untils[0]); lasts > otherBank.MaxAccess || lasts < otherBank.MaxAccess-24*time.Hour {
			t.Errorf("asked for %v", lasts)
		}
		i, err := a.store.Installation(t.Context())
		must(t, err)
		equal(t, i.Bank, otherBank.BankID)

		_, err = a.Prepare(t.Context(), model.BankID{Country: "IE", Name: "Nowhere"})
		wantErr(t, err, model.ErrNotFound)
	})
}

func TestTheBankCannotBeChangedOnceConnected(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		_, err := a.Prepare(t.Context(), otherBank.BankID)
		wantErr(t, err, model.ErrBankFixed)
		_, err = a.Prepare(t.Context(), exampleBank.BankID)
		must(t, err)
	})
	t.Run("nor after a copy without the approval is put back", func(t *testing.T) {
		home(t, func(t *testing.T, a *app) {
			must(t, a.store.SetMain(t.Context(), household.Hash))
			_, err := a.Prepare(t.Context(), otherBank.BankID)
			wantErr(t, err, model.ErrBankFixed)
		})
	})
}

func TestReadsForTheAdminDoNotUseUpTheBackgroundOnes(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		ctx, end := context.WithCancel(t.Context())
		defer end()
		go a.Run(ctx)
		time.Sleep(20 * time.Hour) // the timer has used all four by now
		asked := len(a.bank.calls)

		must(t, a.approve(approvalOf("second", household, savings)))
		synctest.Wait()
		must(t, a.ChooseAccount(t.Context(), savings.Hash, phone))
		synctest.Wait()
		equal(t, a.sync().Balance, 99900)
		forAdmin := a.bank.calls[asked:]
		equal(t, len(forAdmin), 6) // two reads: both accounts' entries and one balance each
		for _, c := range forAdmin {
			if c.visitor == nil || *c.visitor != phone {
				t.Errorf("asked for the %s of %s as a background read", c.what, c.account)
			}
		}
	}, savings)
}

func TestChoosingTheShownAccountLeavesItsReadAlone(t *testing.T) {
	connected(t, func(t *testing.T, a *app) {
		release := a.bank.hold(nil)
		waiting := a.refreshing(t.Context())
		must(t, a.ChooseAccount(t.Context(), household.Hash, phone))
		release()
		must(t, <-waiting)
		equal(t, len(a.bank.reads(household)), 1)
	})
}

func TestAnApprovalIsTakenEvenWhenThePersonLeft(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.bank.session = approvalOf("first", household)
		state, err := a.Prepare(t.Context(), model.BankID{})
		must(t, err)
		_, err = a.Start(t.Context(), state)
		must(t, err)
		ctx, leave := context.WithCancel(t.Context())
		leave()
		must(t, a.Finish(ctx, state, "code", phone))
		equal(t, a.session(), "first")
	})
}

func TestBanksAreListedByCountry(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		list, err := a.Banks(t.Context(), "")
		must(t, err)
		equal(t, list, model.BankList{Countries: []string{"FR", "IE"}, Banks: []model.BankChoice{}})
		list, err = a.Banks(t.Context(), "IE")
		must(t, err)
		equal(t, list.Banks, []model.BankChoice{{Name: "A Bank", Days: 1}, {Name: "Example Bank", Days: 180}})
	})
}

func TestTheLogSaysWhatHappenedAndNothingPrivate(t *testing.T) {
	home(t, func(t *testing.T, a *app) {
		a.bank.entries[household.UID] = []model.Entry{booked(household, "reference-1", today())}
		must(t, a.approve(approvalOf("session-secret", household, savings, dollars)))
		must(t, a.ChooseAccount(t.Context(), household.Hash, phone))
		synctest.Wait()
		a.bank.fail(model.ErrUnavailable, savings)
		must(t, a.refresh())
		for _, failure := range []error{model.ErrUnavailable, model.ErrRefused, model.ErrAccessEnded} {
			a.bank.fail(failure)
			wantErr(t, a.refresh(), failure)
			time.Sleep(6 * time.Hour)
		}
		wantErr(t, a.Finish(t.Context(), "made-up-state", "one-time-code", phone), model.ErrUnknownReturn)

		log := a.logs.String()
		for _, said := range []string{"approved access", "read the bank", "could not be read", "refused", "access has ended", "does not belong"} {
			if !strings.Contains(log, said) {
				t.Errorf("the log does not say %q", said)
			}
		}
		for _, secret := range []string{"12345", "123.45", "2550", "Corner", household.IBAN, "Alex", "Household", "session-secret", "one-time-code", "made-up-state", household.UID, phone.IP, "reference-1"} {
			if strings.Contains(log, secret) {
				t.Errorf("the log holds %q", secret)
			}
		}
	})
}
