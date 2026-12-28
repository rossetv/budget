package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
	"github.com/rossetv/budget/internal/store"
)

const site = "http://127.0.0.1:8080"

// The key is the shortest Go takes, since every request to the pretend banks is signed with it.
var key = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		panic(err)
	}
	return k
})

func open(t *testing.T, start time.Time) *household {
	t.Helper()
	h, err := prepared(t.Context(), t.TempDir(), start, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.close(); err != nil {
			t.Error(err)
		}
	})
	return h
}

// blank is a new database with its tables made and in write-ahead mode, which the file remembers. Made
// once and copied, it saves each household, and its twin, making the tables and then a journal file for
// every write.
var blank = sync.OnceValues(func() (data []byte, err error) {
	dir, err := os.MkdirTemp("", "budget-dev-blank-")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	s, err := store.Open(context.Background(), dir)
	if err != nil {
		return nil, err
	}
	if err := s.Close(); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "budget.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec("PRAGMA journal_mode=WAL")
	if err := errors.Join(err, db.Close()); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
})

// prepared is newHousehold over a copy of the blank database.
func prepared(ctx context.Context, dir string, start time.Time, log *slog.Logger) (*household, error) {
	data, err := blank()
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "budget.db"), data, 0o600); err != nil {
		return nil, err
	}
	h, err := newHousehold(ctx, dir, site, start, key(), log)
	if err != nil {
		return nil, err
	}
	h.twin = func(ctx context.Context) (*household, error) {
		spare, err := os.MkdirTemp("", "budget-dev-twin-")
		if err != nil {
			return nil, err
		}
		t, err := prepared(ctx, spare, start, log)
		if err != nil {
			return nil, errors.Join(err, os.RemoveAll(spare))
		}
		t.spare = spare
		return t, nil
	}
	return h, nil
}

// shown is what the app has stored, and what its rules make of it.
type shown struct {
	t      *testing.T
	store  model.Store
	start  time.Time
	people []model.Person
	owners map[model.Way]int64
	model.Ledger
	rules model.Rules
	h     *household
}

// page is what the app gives Alex for the current week.
func (s shown) page() model.PeriodPage {
	s.t.Helper()
	i := slices.IndexFunc(s.people, func(p model.Person) bool { return p.Email == alex })
	if i < 0 {
		s.t.Fatal("Alex is not there")
	}
	page, err := s.h.view.Period(s.t.Context(), s.people[i], 0)
	if err != nil {
		s.t.Fatal(err)
	}
	return page
}

// rows are the page's purchases of the current week.
func (s shown) rows() []model.Purchase {
	var out []model.Purchase
	for _, d := range s.page().Period.Days {
		out = append(out, d.Purchases...)
	}
	return out
}

func (s shown) row(name string) (model.Purchase, bool) {
	i := slices.IndexFunc(s.rows(), func(p model.Purchase) bool { return p.Name == name })
	if i < 0 {
		return model.Purchase{}, false
	}
	return s.rows()[i], true
}

func expected(late bool) func(shown) {
	return func(s shown) {
		e := s.page().Period.Now.Expected
		s.is("the top-up is waited for", e != nil && e.Late == late && e.On != "")
		for _, p := range s.rows() {
			s.is("no row is marked as the top-up", !p.TopUp)
		}
	}
}

func look(t *testing.T, h *household) shown {
	t.Helper()
	ctx := t.Context()
	s := shown{t: t, store: h.store, start: h.start, h: h}
	var err error
	ok := func() {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s.people, err = h.store.People(ctx)
	ok()
	s.owners, err = h.store.Owners(ctx)
	ok()
	s.Ledger, err = h.store.Ledger(ctx)
	ok()
	s.rules = figures(s.Ledger, h.start.In(devbank.Zone))
	return s
}

func (s shown) is(what string, right bool) {
	s.t.Helper()
	if !right {
		s.t.Errorf("not so: %s", what)
	}
}

// about allows for the time the seeding itself took.
func (s shown) about(what string, got, want time.Time) {
	s.t.Helper()
	if got.Sub(want).Abs() > time.Minute {
		s.t.Errorf("%s is %s, not %s", what, got, want)
	}
}

func (s shown) account(hash string) model.Account {
	s.t.Helper()
	for _, a := range s.Accounts {
		if a.Hash == hash {
			return a
		}
	}
	s.t.Fatalf("there is no account %s", hash)
	return model.Account{}
}

func (s shown) connection(bank string) model.Connection {
	s.t.Helper()
	for _, c := range s.Connections {
		if c.Bank.Name == bank {
			return c
		}
	}
	s.t.Fatalf("%s is not connected", bank)
	return model.Connection{}
}

func (s shown) pace(kind model.PaceKind) {
	s.t.Helper()
	s.about("the last read", s.account(devbank.Main).LastRead, s.start)
	now := s.rules.Now()
	if now.Pace == nil || now.Pace.Kind != kind {
		s.t.Errorf("the pace is %+v, with %+v", now.Pace, now)
	}
	s.is("the week has its top-up", s.rules.Period(0).TopUp)
}

func (s shown) leftOver(ago int, right func(model.Cents) bool) {
	s.t.Helper()
	left := s.rules.Period(ago).LeftOver
	if left == nil || !right(*left) {
		s.t.Errorf("%d weeks back, the week is %+v", ago, s.rules.Period(ago))
	}
}

func showsSwipe(s shown) {
	page, err := s.h.view.Accounts(s.t.Context(), s.person(alex))
	if err != nil {
		s.t.Fatal(err)
	}
	s.is("the card and the loan come to 6,612.40", *page.Owed == 6612_40)
	s.is("what is owed is taken off", *page.Net == *page.Have-*page.Owed && *page.Have > *page.Owed)
}

func showsOneAccount(s shown) {
	now := s.rules.Now()
	s.is("there is a budget to show", now.Pace != nil && now.Balance == 568_33)
	s.is("the budget's account alone, and it counts", len(s.Accounts) == 1 && s.account(devbank.Main).Counts)
}

func usualWeek(s shown) {
	s.pace(model.PaceLeft)
	s.is("the later balance", s.rules.Now().Balance == 568_33)
	s.is("each entry once, the three of pay among them, and the cancelled one gone", len(s.Entries) == 202)
	s.is("setup is over", s.Installation.SetUp)
}

func earlier(s shown) {
	s.leftOver(1, func(c model.Cents) bool { return c > 0 })
	s.leftOver(2, func(c model.Cents) bool { return c < 0 })
	s.leftOver(3, func(c model.Cents) bool { return c > 0 })
	s.is("nothing was bought 3 weeks back", s.rules.Period(3).Spent == 0)
	s.is("no top-up, so no budget, 4 weeks back", s.rules.Period(4).Budget == nil && s.rules.Period(4).Spent > 0)
	s.leftOver(5, func(c model.Cents) bool { return c == 0 })
}

func insightsWeeks(s shown) {
	s.is("a week early on spent more than its budget", s.rules.Period(4).LeftOver != nil && *s.rules.Period(4).LeftOver < 0)
	for _, ago := range []int{1, 2, 3} {
		s.leftOver(ago, func(c model.Cents) bool { return c > 0 })
	}
	days := map[model.Date]bool{}
	merchants := map[string]int{}
	var refund bool
	for _, p := range s.rules.Spending() {
		if p.Excluded {
			continue
		}
		refund = refund || p.As == model.FlowRefund
		if p.As != model.FlowSpending {
			continue
		}
		days[p.Day()] = true
		merchants[p.Other.Name]++
	}
	repeats, quiet := 0, 0
	for _, n := range merchants {
		if n > 1 {
			repeats++
		}
	}
	for ago := 0; ago < 56; ago++ {
		if !days[s.rules.Today().AddDays(-ago)] {
			quiet++
		}
	}
	s.is("a refund is among the purchases", refund)
	s.is("many merchants are visited more than once", repeats >= 10)
	s.is("a few days have nothing spent", quiet >= 3)
}

func oneOfEach(s shown) {
	s.pace(model.PaceLeft)
	now := s.rules.Now()
	s.is("the budget and Extra add up as before", now.BudgetLeft == 122_25 && now.Extra == extraBefore)
	period := s.rules.Period(0)
	var ways []model.WayKind
	var pending bool
	for _, p := range s.rules.Spending() {
		if p.Day() < period.First {
			continue
		}
		ways = append(ways, p.Way.Kind)
		pending = pending || p.Status == model.StatusPending
	}
	for _, way := range []model.WayKind{model.WayCard, model.WayDebit, model.WayTransfer, model.WayOther} {
		s.is("something was paid by "+string(way), slices.Contains(ways, way))
	}
	s.is("one is pending", pending)
}

func inTenge1(s shown) {
	s.is("Sam chose tenge", s.people[1].Name == "Sam" && s.people[1].Currency == "KZT")
	_, err := s.store.RatesOn(s.t.Context(), s.rules.Today())
	s.is("a rate is kept for today", err == nil)
}

func nobodyYet(s shown) { s.is("nobody has claimed the site", len(s.people) == 0) }

func household3(s shown) {
	s.is("Alex, Sam and Jamie are there", len(s.people) == 3 && s.people[0].Admin && s.people[0].Name == "Alex" &&
		s.people[1].Name == "Sam" && s.people[2].Name == "Jamie" && s.people[2].LookBack == model.LookBackPeriod)
}

func noBankYet(s shown) {
	household3(s)
	s.is("no bank is chosen", s.Installation.Bank == model.BankID{} && len(s.people) > 0 && s.people[0].TimeZone != "" && len(s.Connections) == 0)
}

func accessEnded(s shown) {
	s.about("the last read", s.account(devbank.Main).LastRead, s.start.Add(-19*time.Hour))
	s.is("access has ended", s.connection(devbank.Example).Ended)
	s.is("the figures are still there", len(s.Entries) > 0 && s.rules.Now().Balance > 0)
}

func accessEndedUnread(s shown) {
	main := s.account(devbank.Main)
	s.is("access has ended before a read", s.connection(devbank.Example).Ended && main.Counts && main.LastRead.IsZero())
}

func tickedWays(s shown) {
	usualWeek(s)
	s.is("Sam has two cards and the direct debits", len(s.owners) == 3)
}

// atSample is a household whose one account is at Sample Savings, in this currency, with a budget by hand.
func atSample(currency model.Currency) func(shown) {
	return func(s shown) {
		s.is("the currency is the account's", s.rules.Currency() == currency)
		now := s.rules.Now()
		s.is("the balance is the booked one", now.Booked && now.Balance == 1412_77)
		b := s.rules.Budget()
		s.is("the budget is set by hand, weekly from Friday", !b.Matched && b.Every == model.Weekly && b.Day == 5)
		s.is("nothing comes regularly", len(b.Transfers) == 0 && b.Looked)
		spending := s.rules.Spending()
		s.is("there are purchases", len(spending) > 10)
		for _, p := range spending {
			if !p.At.IsZero() || p.Way.Kind == model.WayCard {
				s.t.Errorf("a purchase of %s has a time or a card: %+v", p.Day(), p)
				return
			}
		}
	}
}

func bankWithoutApproval(s shown) {
	s.is("a bank is chosen and not approved", s.Installation.Bank.Name == devbank.Example && len(s.Connections) == 0)
}

// atBudgetStep has the current account counting and read, and setup not over.
func atBudgetStep(s shown) {
	s.is("setup waits for the budget", !s.Installation.SetUp && s.account(devbank.Main).InFigures())
}

func transfers(s shown) (own, outside []model.RegularTransfer) {
	for _, t := range s.rules.Budget().Transfers {
		if t.Own {
			own = append(own, t)
		} else {
			outside = append(outside, t)
		}
	}
	return own, outside
}

func found(s shown) {
	atBudgetStep(s)
	own, outside := transfers(s)
	s.is("the weekly top-up is the choice, and the monthly pay is listed", len(own) == 1 && own[0].Choice &&
		own[0].Every == model.Weekly && len(outside) == 1 && outside[0].Every == model.Monthly && outside[0].Amount == 1750_00)
}

func monthly(s shown) {
	p := s.rules.Period(0)
	s.is("the budget is the monthly pay", p.Every == model.Monthly && p.Budget != nil && *p.Budget == 1750_00)
	s.is("it was picked", len(s.Budgets) == 1 && s.Budgets[0].Matched && s.Budgets[0].Pick != "")
}

func withSampleLeftOut(s shown) {
	s.is("Sample Savings is connected, its account in dollars left out",
		!s.connection(devbank.Sample).Ended && !s.account(devbank.Everyday).Counts && s.account(devbank.Everyday).Currency == "USD")
	s.is("Example Bank's approval lasts longer than Sample Savings'",
		s.connection(devbank.Example).AccessEnds.After(s.connection(devbank.Sample).AccessEnds.Add(80*24*time.Hour)))
}

// promises is what each state must come to. Every state has one.
var promises = map[string]func(shown){
	"regular": regularFound, "regular-member": regularMember, "limits": limitsSet, "trends": trendsShown,
	"search": searchShown, "search-member": searchMember, "rules": rulesMade, "alerts": alertsOn,
	"usual": usualWeek, "menu": usualWeek, "sam": usualWeek, "ticking": usualWeek,
	"saved": usualWeek, "profile-admin": usualWeek, "profile-member": usualWeek, "setup-done": usualWeek,
	"ticked": tickedWays, "bottom": tickedWays, "alex": tickedWays,
	"refresh": func(s shown) {
		main := s.account(devbank.Main)
		s.is("the first figures are there, from yesterday", main.Amount == 563_13 &&
			model.DateOf(main.LastRead.In(devbank.Zone)) == s.rules.Today().AddDays(-1))
	},

	"pace": func(s shown) { s.pace(model.PaceLeft) }, "computer": func(s shown) { s.pace(model.PaceLeft) },
	"fast": func(s shown) {
		s.pace(model.PaceRunsOut)
		now := s.rules.Now()
		s.is("it runs out two days before the top-up", now.Pace.DaysBefore == 2 && now.Extra == 0)
	},
	"extra": func(s shown) { s.pace(model.PaceUseExtra) },
	"gone":  func(s shown) { s.pace(model.PaceSpent) },
	"monday": func(s shown) {
		s.pace(model.PaceNewPeriod)
		p := s.rules.Period(0)
		s.is("the week began today with nothing spent", p.First == s.rules.Today() && p.Spent == 0)
	},
	"hours": func(s shown) {
		s.about("the last read", s.account(devbank.Main).LastRead, s.start.Add(-5*time.Hour))
		s.is("the bank may be asked", s.connection(devbank.Example).NextTry.IsZero())
	},
	"limit": func(s shown) {
		s.about("the last read", s.account(devbank.Main).LastRead, s.start.Add(-5*time.Hour))
		s.about("the next try", s.connection(devbank.Example).NextTry, s.start.Add(6*time.Hour-10*time.Minute))
	},
	"soon": func(s shown) {
		s.pace(model.PaceLeft)
		left := s.connection(devbank.Example).AccessEnds.Sub(s.start)
		s.is("access ends in 5 days", left > 4*24*time.Hour && left <= 5*24*time.Hour+time.Hour)
	},
	"slow": func(s shown) {
		main := s.account(devbank.Main)
		s.is("an account counts and is not read yet", main.Counts && main.LastRead.IsZero() && !s.connection(devbank.Example).Ended)
	},
	"no-budget": func(s shown) {
		own, outside := transfers(s)
		s.is("no budget, and only pay from outside comes regularly", s.rules.Period(0).Budget == nil && len(own) == 0 && len(outside) == 1)
	},
	"day": func(s shown) {
		p := s.rules.Period(0)
		own, _ := transfers(s)
		s.is("a budget of a day, matched with the move each morning", p.Every == model.Daily && p.First == s.rules.Today() &&
			len(own) == 1 && own[0].InUse && own[0].Every == model.Daily && own[0].Amount == 40_00)
	},
	"month": monthly, "earlier-month": monthly,
	"by-hand": func(s shown) {
		atSample(model.CurrencyOf("USD"))(s)
		s.is("Alex is alone", len(s.people) == 1)
		s.is("the budget is 170 a week", s.rules.Period(0).Budget != nil && *s.rules.Period(0).Budget == 170_00)
	},
	"plain": atSample(model.CurrencyOf("USD")),
	"booked": func(s shown) {
		atSample(model.CurrencyOf("USD"))(s)
		now := s.rules.Now()
		s.is("what is pending is not spendable", now.Balance-now.BudgetLeft-now.Saved-now.Extra == 18_40)
	},
	"yen": atSample(model.Currency{Code: "JPY"}),
	"two-accounts": func(s shown) {
		s.is("both accounts are in the figures", s.account(devbank.Main).InFigures() && s.account(devbank.Everyday).InFigures())
		s.is("the balance is the sum, booked at one bank", s.rules.Now().Balance == 563_13+1412_77 && s.rules.Now().Booked)
		s.is("in euro", s.rules.Currency().Code == "EUR")
	},
	"two-banks-refused": func(s shown) {
		s.about("Example Bank's read", s.account(devbank.Main).LastRead, s.start)
		s.about("Sample Savings' read", s.account(devbank.Everyday).LastRead, s.start.Add(-3*time.Hour))
		s.about("Sample Savings' next try", s.connection(devbank.Sample).NextTry, s.start.Add(2*time.Hour))
		s.is("Example Bank's new balance", s.account(devbank.Main).Amount == 568_33)
	},
	"no-history": func(s shown) {
		a := s.account(devbank.Everyday)
		s.is("the full history was refused, and the recent days read", a.FullRefused && a.InFigures() && len(s.Entries) > 0)
		s.about("its read", a.LastRead, s.start)
	},
	"closed": func(s shown) {
		s.about("the current account's read", s.account(devbank.Main).LastRead, s.start.Add(time.Minute+time.Second))
		pocket := s.account(devbank.Pocket)
		s.is("the pocket still counts and cannot be read", pocket.Counts && pocket.State != model.AccountOpen)
		s.is("the current account is still in the figures", s.account(devbank.Main).InFigures() && s.rules.Now().Balance > 0)
	},
	"pending": func(s shown) {
		a := s.account(devbank.Everyday)
		s.is("the account counts and was read, without a balance", a.Counts && !a.LastRead.IsZero() && a.BalanceRead.IsZero() && !a.InFigures())
		s.is("its entries were read, and are only traces until a balance comes", len(s.Entries) == 0 && len(s.Traces) > 0)
	},

	"details": func(s shown) {
		oneOfEach(s)
		attached, err := s.store.Attachments(s.t.Context())
		if err != nil {
			s.t.Fatal(err)
		}
		var both bool
		for _, a := range attached {
			both = both || a.Note != "" && len(a.Receipts) == 1
		}
		s.is("a purchase has a note and a receipt", both)
		var named bool
		for _, m := range s.Merchants {
			named = named || m.Custom != ""
		}
		s.is("a merchant has a name of the household's own", named)
	},
	"receipts": func(s shown) {
		attached, err := s.store.Attachments(s.t.Context())
		if err != nil {
			s.t.Fatal(err)
		}
		var counts []int
		var unnoted, fromClaude bool
		for _, a := range attached {
			counts = append(counts, len(a.Receipts))
			for _, r := range a.Receipts {
				unnoted = unnoted || r.At.IsZero() && r.By == 0 && r.Via == ""
				fromClaude = fromClaude || r.Via == model.ReceiptViaClaude
			}
		}
		slices.Sort(counts)
		s.is("purchases have one, one, two, three and ten receipts", slices.Equal(counts, []int{1, 1, 2, 3, 10}))
		s.is("one says nothing of who or when, and some came through Claude", unnoted && fromClaude)
	},
	"every-kind": func(s shown) {
		check, ok := s.row("Amazon")
		s.is("the card check of nothing is left out", ok && check.Excluded && check.Amount == 0)
		repaid, ok := s.row("Alex Robin Sample")
		s.is("the card repayment to the holder's own name counts as spending",
			ok && !repaid.Excluded && repaid.As == model.FlowSpending && repaid.Amount == 612_35)
	},
	"budget-due": expected(false), "budget-late": expected(true),
	"budget-here": func(s shown) {
		s.is("no top-up is waited for", s.page().Period.Now.Expected == nil)
		s.is("a row is the budget's top-up", slices.ContainsFunc(s.rows(), func(p model.Purchase) bool { return p.TopUp }))
	},
	"insights":  insightsWeeks,
	"purchases": oneOfEach, "debit": oneOfEach, "transfer": oneOfEach, "refund": oneOfEach,
	"earlier": earlier, "earlier-1": earlier, "earlier-2": earlier, "earlier-3": earlier, "earlier-4": earlier, "earlier-5": earlier,

	"new-admin": noBankYet, "new-member": noBankYet, "setup-people": noBankYet, "banks": noBankYet,
	"disconnected-admin": accessEnded, "disconnected-member": accessEnded,
	"disconnected-unread-admin": accessEndedUnread, "disconnected-unread-member": accessEndedUnread,
	"reconnect-admin": func(s shown) {
		s.is("Sample Savings has ended", s.connection(devbank.Sample).Ended)
		s.about("Example Bank's read", s.account(devbank.Main).LastRead, s.start.Add(time.Minute+time.Second))
	},
	"settings": func(s shown) { usualWeek(s); withSampleLeftOut(s) },
	"updated": func(s shown) {
		days := slices.IndexFunc(s.Kept.Periods, func(k model.KeptPeriod) bool { return k.First != k.Last })
		s.is("the days before this Monday are single days with no budget, and one budget typed in begins on it",
			days < 0 && len(s.Kept.Periods) == 98 && len(s.Budgets) == 1 && !s.Budgets[0].Matched && s.Budgets[0].First != "" &&
				s.Kept.Periods[0].Budget == nil && s.rules.Period(0).First == s.Budgets[0].First)
	},
	"settings-by-hand": func(s shown) {
		withSampleLeftOut(s)
		b := s.rules.Budget()
		s.is("the budget is 1,800 a month from the 20th, by hand", !b.Matched && b.Amount != nil && *b.Amount == 1800_00 &&
			b.Rhythm == model.Rhythm{Every: model.Monthly, Day: 20})
	},

	"settings-many": func(s shown) { s.is("tracking began", s.Installation.TrackFrom != "") },
	"short": func(s shown) {
		p := s.rules.Period(0)
		s.is("this week ends today, as another budget begins tomorrow", p.Last == s.rules.Today() && len(s.Budgets) == 2)
	},
	"tenge": inTenge1, "tenge-long": inTenge1, "tenge-earlier": inTenge1, "tenge-earlier-1": inTenge1,
	"no-rate": func(s shown) {
		sam := s.people[1]
		_, err := s.store.RatesOn(s.t.Context(), "2100-01-01")
		s.is("Sam chose dollars and no rate is kept", sam.Name == "Sam" && sam.Currency == "USD" && errors.Is(err, model.ErrNotFound))
	},
	"setup-tracking": func(s shown) {
		atBudgetStep(s)
		s.is("setup has not asked where to track from", !s.Installation.TrackingAsked && s.Installation.TrackFrom == "")
	},

	"setup": nobodyYet, "setup-claim": nobodyYet,
	"setup-admin": func(s shown) { s.is("Alex is the admin without a name", len(s.people) == 1 && s.people[0].Name == "") },
	"setup-bank":  bankWithoutApproval, "bank": bankWithoutApproval,
	"setup-accounts": func(s shown) {
		household3(s)
		s.is("two accounts wait to be ticked", len(s.Accounts) == 2 && !s.Accounts[0].Counts && !s.Accounts[1].Counts)
	},
	"setup-budget-found": found, "setup-budget-several": found,
	"setup-budget-outside": func(s shown) {
		atBudgetStep(s)
		own, outside := transfers(s)
		s.is("only pay from outside comes regularly, and is not chosen", len(own) == 0 && len(outside) == 1 && !outside[0].Choice)
	},
	"setup-budget-none": func(s shown) {
		b := s.rules.Budget()
		s.is("the one account counts, and nothing comes regularly", s.account(devbank.Everyday).InFigures() &&
			!s.Installation.SetUp && len(b.Transfers) == 0 && b.Looked)
	},
	"several-accounts": showsSeveralPlanned,
	"several-no-key":   showsSeveralNoKey,
	"several-no-plan":  showsSeveralNoPlan,
	"several-stale":    showsSeveralStale,
	"swipe":            showsSwipe,
	"swipe-edges":      showsSwipeEdges,
	"swipe-charts":     showsSwipeCharts,
	"one-account":      showsOneAccount,
	"goals-usual":      goalsShow(usualFigures, usualGoalsShow),
	"goals-main-next": goalsShow(usualFigures, func(s shown, r *rules.Rules, _ map[string]model.GoalRow) {
		first, budget := r.Next()
		var next model.Cents
		if budget != nil {
			next = *budget
			for _, m := range r.Split(first, *budget) {
				next -= m.Amount
			}
		}
		s.is("next week has 102.85 to spend", next == 102_85)
	}),
	"goals-add-buynow": goalsShow(usualFigures, usualGoalsShow),
	"goals-empty":      goalsShow(goalFigures{extra: 97_40, left: 137_60}, nil),
	"goals-nobudget": goalsShow(goalFigures{goals: 1, saved: 60_00, extra: 550_00}, func(s shown, r *rules.Rules, _ map[string]model.GoalRow) {
		_, budget := r.Next()
		s.is("there is no budget", budget == nil)
	}),
	"goals-many": goalsShow(goalFigures{goals: 12, saved: 1790_00, extra: 60_00, left: 102_60, offer: 48_70}, func(s shown, _ *rules.Rules, goals map[string]model.GoalRow) {
		for name, state := range map[string]model.GoalState{
			"Winter tyres": model.GoalLate, "Piano lessons": model.GoalPaused, "New glasses": model.GoalOverDate, "Camera lens": model.GoalDone,
		} {
			s.is(name+" is "+string(state), goals[name].State == state)
		}
		s.is("the winter tyres are ready", goals["Winter tyres"].Ready)
		_, g, err := s.h.store.ReadGoals(s.t.Context())
		s.is("money from someone who left keeps the name", err == nil && slices.ContainsFunc(g.Moves, func(m model.GoalMove) bool { return m.Name == "Max" && m.Person == 0 }))
	}),
	"goals-kzt": goalsShow(goalFigures{goals: 2, saved: 90_00, extra: 545_00, left: 95_00}, func(s shown, _ *rules.Rules, _ map[string]model.GoalRow) {
		i := slices.IndexFunc(s.people, func(p model.Person) bool { return p.Email == alex })
		rates, err := s.h.store.RatesOn(s.t.Context(), model.DateOf(s.start.In(devbank.Zone)))
		s.is("Alex sees tenge", i >= 0 && s.people[i].Currency == "KZT")
		s.is("there is a rate for today", err == nil && rates.PerUnit["EUR"] == 520)
		now := s.page().Period.Now
		s.is("the parts shown add up to the balance shown", now.BudgetLeft+now.Extra+now.Saved == now.Balance)
	}),
	"goals-later": goalsShow(goalFigures{goals: 3, saved: 610_00, extra: 112_40, left: 122_60}, func(s shown, _ *rules.Rules, goals map[string]model.GoalRow) {
		s.is("the piano is more than five years off", goals["Piano"].Periods > 5*53)
		s.is("the washing machine is on track", goals["Washing machine"].State == model.GoalOnTrack)
	}),
	"goals-never": goalsShow(goalFigures{goals: 3, saved: 346_00, extra: 107_40, left: 127_60}, func(s shown, r *rules.Rules, goals map[string]model.GoalRow) {
		s.is("the piano is more than five years off", goals["Piano"].Periods > 5*53)
		s.is("the boat is paused", goals["Boat"].State == model.GoalPaused)
		presets := r.Presets(0, 900_00, "", model.CurrencyOf("EUR"), func(c model.Cents) model.Cents { return c })
		s.is("the balanced amount is half of what is usually left", len(presets) == 3 && presets[1].Amount == 19_00)
	}),
	"goals-twelve": goalsShow(goalFigures{goals: 12, saved: 1230_00, extra: 142_70, left: 92_30}, nil),
	"goals-full": goalsShow(usualFigures, func(s shown, r *rules.Rules, _ map[string]model.GoalRow) {
		s.is("there is no room for another goal", r.Room(0) == 0)
	}),
	"goals-overspent": goalsShow(goalFigures{goals: 3, saved: 465_00, extra: -25_00}, func(s shown, r *rules.Rules, _ map[string]model.GoalRow) {
		s.is("more was spent than the budget", r.Period(0).Spent > 150_00)
	}),
	"goals-short": goalsShow(goalFigures{goals: 3, saved: 465_00, extra: -25_00}, func(s shown, r *rules.Rules, _ map[string]model.GoalRow) {
		s.is("the budget is not passed", r.Period(0).Spent < 135_00)
	}),
	"goals-long": goalsShow(usualFigures, func(s shown, _ *rules.Rules, goals map[string]model.GoalRow) {
		long := goals["Family holiday to the lakes, July, all 4"]
		s.is("the name is as long as one can be, with three owners", len(long.Name) == 40 && len(long.Owners) == 3)
	}),
	"goals-people-five": goalsShow(usualFigures, func(s shown, _ *rules.Rules, goals map[string]model.GoalRow) {
		s.is("five people own the washing machine", len(goals["Washing machine"].Owners) == 5)
	}),
	"goals-reached": goalsShow(goalFigures{goals: 3, saved: 580_00, extra: 112_40, left: 122_60, offer: 48_70}, func(s shown, r *rules.Rules, goals map[string]model.GoalRow) {
		desk := goals["Standing desk"]
		s.is("the desk is 5 short", desk.Price-desk.Saved == 5_00)
		s.is("5 can be put in", r.CheckPutIn(desk.ID, 5_00) == nil)
	}),
	"shares-history":    showsSharesHistory,
	"shares-first-time": showsSharesFirstTime,
	"shares-coming":     showsSharesComing,
}

// goalFigures is what the goals of a state come to.
type goalFigures struct {
	goals                     int
	saved, extra, left, offer model.Cents
}

// goalsShow checks the figures, that nothing is left to be saved, and what else the state is there for.
func goalsShow(want goalFigures, more func(shown, *rules.Rules, map[string]model.GoalRow)) func(shown) {
	return func(s shown) {
		s.t.Helper()
		l, g, err := s.h.store.ReadGoals(s.t.Context())
		if err != nil {
			s.t.Fatal(err)
		}
		r := rules.NewWithGoals(l, s.start.In(devbank.Zone), nil, g)
		rows := map[string]model.GoalRow{}
		for _, goal := range g.Goals {
			if rows[goal.Name], err = r.Goal(goal.ID); err != nil {
				s.t.Fatal(err)
			}
		}
		now := r.Now()
		got := goalFigures{goals: len(rows), saved: now.Saved, extra: now.Extra, left: now.BudgetLeft}
		if offer := r.Leftover(); offer != nil {
			got.offer = offer.Amount
		}
		if got != want {
			s.t.Errorf("the goals come to %+v, not %+v", got, want)
		}
		s.is("left, extra and saved add up to the balance", now.BudgetLeft+now.Extra+now.Saved == now.Balance)
		s.is("what was due is saved", len(r.Due().Moves) == 0)
		if more != nil {
			more(s, r, rows)
		}
	}
}

// usualFigures are those of the household most goal states start from.
var usualFigures = goalFigures{goals: 3, saved: 465_00, extra: 112_40, left: 122_60, offer: 48_70}

func usualGoalsShow(s shown, _ *rules.Rules, goals map[string]model.GoalRow) {
	washing, trip := goals["Washing machine"], goals["Summer trip"]
	s.is("the washing machine is three weeks late", washing.State == model.GoalLate && washing.Off == 3)
	s.is("the summer trip has no plan", trip.State == model.GoalNoPlan)
}

func TestEveryStateRemembersACategoryForTheCardMerchants(t *testing.T) {
	t.Parallel()
	start := time.Date(2027, time.February, 10, 9, 0, 0, 0, devbank.Zone)
	for _, name := range []string{"usual", "details"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st, _ := find(name)
			h := open(t, start)
			if err := st.seed(t.Context(), h); err != nil {
				t.Fatal(err)
			}
			s := look(t, h)
			for merchant, category := range map[string]int64{
				"Harbour Cafe": model.CategoryEatingOut, "Green Basket": model.CategoryGroceries, "City Trams": model.CategoryTransport,
			} {
				i := slices.IndexFunc(s.Merchants, func(m model.Merchant) bool { return m.Merchant == model.MerchantKey(merchant) })
				s.is(merchant+" is remembered under its category", i >= 0 && s.Merchants[i].CategoryID == category)
			}
			// What a purchase shows is its own category, else its merchant's.
			remembered := map[string]int64{}
			for _, m := range s.Merchants {
				remembered[m.Merchant] = m.CategoryID
			}
			var follows, own, bare int
			for _, e := range s.Entries {
				key := model.MerchantKey(model.MerchantOf(e, s.Accounts))
				switch {
				case e.Category != nil && *e.Category != remembered[key]:
					own++
				case e.Category == nil && remembered[key] != 0:
					follows++
				case remembered[key] == 0 && e.Category == nil:
					bare++
				}
			}
			s.is("most purchases follow their merchant's category", follows > len(s.Entries)/3)
			s.is("one purchase has a category of its own", own == 1)
			s.is("some purchases have none", bare > 0)
		})
	}
}

func TestEachStateShowsWhatItsNameSays(t *testing.T) {
	t.Parallel()
	for i, start := range []time.Time{
		// Before the hour of the packed day, in winter time.
		time.Date(2027, time.February, 10, 9, 0, 0, 0, devbank.Zone),
		// Just after midnight in summer time, when it is still the day before in UTC.
		time.Date(2027, time.July, 6, 0, 20, 0, 0, devbank.Zone),
	} {
		for _, s := range states {
			// A several- or swipe state stands on its own day, whatever the start.
			ownDay := strings.HasPrefix(s.name, "several-") || strings.HasPrefix(s.name, "swipe")
			if ownDay && i > 0 {
				continue
			}
			t.Run(start.Format("Jan/")+s.name, func(t *testing.T) {
				t.Parallel()
				promise := promises[s.name]
				if promise == nil {
					t.Fatal("no test says what this state must show")
				}
				at := start
				if ownDay {
					at = severalStart
				}
				h := open(t, at)
				if err := s.seed(t.Context(), h); err != nil {
					t.Fatal(err)
				}
				promise(look(t, h))
			})
		}
	}
}

// The page gets its purchases from the view, which names their currencies from the rates the store keeps.
func TestThePageNamesTheCurrencyOfAPurchaseMadeAbroad(t *testing.T) {
	t.Parallel()
	start := time.Date(2027, time.July, 6, 0, 20, 0, 0, devbank.Zone)
	h := open(t, start)
	purchases, _ := find("purchases")
	if err := purchases.seed(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	if err := h.saveRates(t.Context(), 200); err != nil {
		t.Fatal(err)
	}
	people, err := h.store.People(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(people, func(p model.Person) bool { return p.Email == alex })
	if i < 0 {
		t.Fatal("Alex is not there")
	}
	list, err := h.view.Purchases(t.Context(), people[i], "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(list.Purchases, func(p model.Purchase) bool { return p.Original != nil && p.Original.Currency != "" }) {
		t.Error("no purchase names the currency it was paid in")
	}
}

func TestTheViewWaitsForABalanceThatIsNotComing(t *testing.T) {
	t.Parallel()
	h := open(t, time.Date(2027, time.February, 10, 9, 0, 0, 0, devbank.Zone))
	pending, _ := find("pending")
	if err := pending.seed(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	admin, err := h.store.PersonByEmail(t.Context(), alex)
	if err != nil {
		t.Fatal(err)
	}
	page, err := h.view.Period(t.Context(), admin, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.State != model.StateLive || page.Period != nil || len(page.Missing) != 1 {
		t.Errorf("the page is %q, with period %v and %q missing", page.State, page.Period, page.Missing)
	}
}

func TestEveryStateFileHasItsState(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("../../internal/web/static/states/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no state files: %v", err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		if _, ok := find(name); !ok {
			t.Errorf("there is no state %s", name)
		}
	}
}

func TestAFixedDayGivesTheSameFiguresWhateverDayItIs(t *testing.T) {
	t.Parallel()
	for _, day := range []string{"2020-01-15", "2027-05-04", "2090-08-09"} {
		t.Run(day, func(t *testing.T) {
			t.Parallel()
			o, err := parse([]string{"-state", "pace", "-day", day}, t.Output())
			if err != nil {
				t.Fatal(err)
			}
			h := open(t, o.start)
			if err := o.state.seed(t.Context(), h); err != nil {
				t.Fatal(err)
			}
			h.clock.set(o.start)
			if err := h.read(t.Context()); err != nil {
				t.Fatalf("the reader cannot go on from there: %v", err)
			}
			s := look(t, h)
			s.pace(model.PaceLeft)
			now := s.rules.Now()
			if s.rules.Today() != model.Date(day) || now.BudgetLeft != 177_33 || now.Extra != 385_80 || now.Pace.Amount != 488_06 {
				t.Errorf("on %s it shows %+v, %+v", s.rules.Today(), now, now.Pace)
			}
		})
	}
}

func TestARefusalHoldsInTheHouseholdsOwnTime(t *testing.T) {
	t.Parallel()
	h := open(t, time.Date(2030, time.March, 6, 12, 30, 0, 0, devbank.Zone))
	if err := now(devbank.First)(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	h.bank.Refuse(devbank.Example, 2*time.Hour)
	// Past pullGap from the last read, which the household's clock keeps moving from where it was set.
	h.clock.set(h.start.Add(2 * time.Minute))
	if err := h.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	s := look(t, h)
	s.about("the next try", s.connection(devbank.Example).NextTry, h.start.Add(2*time.Hour))
	h.bank.Recover(devbank.Example)
	if err := h.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	look(t, h).about("the last read, as the bank was not asked again", look(t, h).account(devbank.Main).LastRead, h.start)
	h.clock.set(h.start.Add(2*time.Hour + 2*time.Minute))
	if err := h.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	look(t, h).about("the last read", look(t, h).account(devbank.Main).LastRead, h.start.Add(2*time.Hour+2*time.Minute))
}

// connectFromThePage goes the way the page does, from the address the app sends the browser to, to
// the answer it gets back from the pretend bank.
func connectFromThePage(t *testing.T, h *household, bank string, connection int64) (added bool) {
	t.Helper()
	state, err := h.choose(t.Context(), bank, connection)
	if err != nil {
		t.Fatal(err)
	}
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		address, err := h.reader.Start(r.Context(), r.FormValue("state"))
		if err != nil {
			t.Error(err)
		}
		http.Redirect(w, r, address, http.StatusSeeOther)
	})
	w := httptest.NewRecorder()
	h.toPretendBank(app).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/connect/start?state="+state, nil))
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	page, err := browser.Get(w.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	_ = page.Body.Close()
	if page.StatusCode != http.StatusOK {
		t.Fatalf("%s answered %d", w.Header().Get("Location"), page.StatusCode)
	}
	sent, err := browser.PostForm(w.Header().Get("Location"), url.Values{"answer": {"yes"}})
	if err != nil {
		t.Fatal(err)
	}
	_ = sent.Body.Close()
	back, err := sent.Location()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(back.String(), site+"/connect/callback?") {
		t.Fatalf("the bank leads back to %s", back)
	}
	added, err = h.reader.Finish(t.Context(), back.Query().Get("state"), back.Query().Get("code"), visitor)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.read(t.Context()); err != nil {
		t.Fatal(err)
	}
	return added
}

func TestASecondBankIsConnectedFromTheAppsOwnPages(t *testing.T) {
	t.Parallel()
	h := open(t, time.Date(2027, time.May, 4, 12, 30, 0, 0, devbank.Zone))
	if err := usual(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	if !connectFromThePage(t, h, devbank.Sample, 0) {
		t.Error("the approval was not taken as another bank")
	}
	s := look(t, h)
	usualWeek(s)
	withSampleLeftOut(s)
}

func TestRenewingFromThePagesKeepsWhatCounts(t *testing.T) {
	t.Parallel()
	h := open(t, time.Date(2027, time.May, 4, 12, 30, 0, 0, devbank.Zone))
	if err := soon(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	before := look(t, h).connection(devbank.Example)
	if connectFromThePage(t, h, devbank.Example, before.ID) {
		t.Error("the renewal was taken as another bank")
	}
	s := look(t, h)
	after := s.connection(devbank.Example)
	s.is("one connection, renewed for 180 days", len(s.Connections) == 1 && after.ID == before.ID &&
		after.AccessEnds.Sub(h.start) > 179*24*time.Hour)
	s.is("the current account still counts", s.account(devbank.Main).Counts && !s.account(devbank.Pocket).Counts)
}

func TestABudgetSetByHandHoldsWhenTheBankSaysNothingUntilLater(t *testing.T) {
	t.Parallel()
	h := open(t, time.Date(2027, time.May, 4, 12, 30, 0, 0, devbank.Zone))
	h.bank.Serve(devbank.First().At(h.start.AddDate(5, 0, 0)))
	if err := inTurn(t.Context(), h.moveIn, h.approveExample, h.countMain); err != nil {
		t.Fatal(err)
	}
	change := model.BudgetInput{Amount: 15000, Rhythm: model.Rhythm{Every: model.Weekly, Day: 5}}
	if err := h.reader.ChangeBudgets(t.Context(), model.BudgetEdit{Op: model.BudgetOpAdd, Input: change}); err != nil {
		t.Fatal(err)
	}
	settings, err := h.view.Settings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	b := settings.Budget
	if b.Matched || b.Amount == nil || *b.Amount != 15000 || b.Rhythm != change.Rhythm {
		t.Errorf("the budget shown is %+v", b)
	}
}

func TestTheManyCardsStateHasCardsLatelyLongAgoAndNever(t *testing.T) {
	t.Parallel()
	h := open(t, time.Date(2027, time.May, 4, 12, 30, 0, 0, devbank.Zone))
	if err := manyCards(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	s := look(t, h)
	used := map[string]model.Date{}
	for _, e := range s.Entries {
		if e.Card.Last4 != "" {
			used[e.Card.Last4] = max(used[e.Card.Last4], e.Day())
		}
	}
	lately, long, never := 0, 0, 0
	for _, card := range devbank.Cards {
		switch last, ok := used[card]; {
		case !ok:
			never++
			s.is("a card never used is Sam's", s.owners[model.Way{Kind: model.WayCard, Last4: card}] == s.people[1].ID)
		case last >= s.Installation.TrackFrom:
			lately++
		default:
			long++
		}
	}
	s.is("14 cards used since tracking began, 6 only before, 5 never", lately == 14 && long == 6 && never == 5)
	s.is("tracking began 8 weeks ago", s.Installation.TrackFrom == "2027-03-09" && s.Installation.TrackingAsked)
}

// ratesRun runs the household's rates for a while, and gives how many days the pretend source was asked for.
func ratesRun(t *testing.T, h *household, enough int64) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { h.rates.Run(ctx); close(done) }()
	for range 600 {
		if h.ratesAsked.Load() >= enough {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	if h.ratesAsked.Load() < enough {
		t.Fatalf("the pretend source was asked for %d days, not %d", h.ratesAsked.Load(), enough)
	}
}

func TestTheRatesAreAskedOfThePretendSourceAndKeptForEveryDay(t *testing.T) {
	t.Parallel()
	h := open(t, time.Date(2027, time.May, 4, 12, 30, 0, 0, devbank.Zone))
	if err := inTenge(usual, 60)(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	ratesRun(t, h, 2)
	if r, err := h.store.RatesOn(t.Context(), "2027-05-04"); err != nil || r.PerUnit["EUR"] == 0 {
		t.Errorf("no rate kept for today: %v", err)
	}
}

func TestInTheNoRateStateTheSourceNeverHasARate(t *testing.T) {
	t.Parallel()
	h := open(t, time.Date(2027, time.May, 4, 12, 30, 0, 0, devbank.Zone))
	if err := noRate(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	ratesRun(t, h, 3)
	if _, err := h.store.RatesOn(t.Context(), "2027-05-04"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a rate was kept: %v", err)
	}
}

// With tenge chosen, each of the last two weeks shows a rounded tenge original, an exact dollar one, and a
// euro payment with none.
func TestTheTengeWeeksShowApproximateAndExactOriginals(t *testing.T) {
	t.Parallel()
	h := open(t, time.Date(2027, time.May, 4, 12, 30, 0, 0, devbank.Zone))
	tenge, _ := find("tenge")
	if err := tenge.seed(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	sam, err := h.store.PersonByEmail(t.Context(), sam)
	if err != nil {
		t.Fatal(err)
	}
	for ago := range 2 {
		page, err := h.view.Period(t.Context(), sam, ago)
		if err != nil {
			t.Fatal(err)
		}
		var approximate, exact, none bool
		for _, d := range page.Period.Days {
			for _, p := range d.Purchases {
				switch o := p.Original; {
				case o == nil:
					none = true
				case o.Currency == "KZT" && o.Approximate && o.Amount != "":
					approximate = true
				case o.Currency == "USD" && !o.Approximate && o.Amount != "":
					exact = true
				}
			}
		}
		if !approximate || !exact || !none {
			t.Errorf("%d weeks back: approximate tenge %v, exact dollars %v, no original %v", ago, approximate, exact, none)
		}
	}
}

// as is the household's person with this email, whom a screen is answered to.
func (s shown) as(email string) model.Person {
	s.t.Helper()
	for _, p := range s.people {
		if p.Email == email {
			return p
		}
	}
	s.t.Fatalf("there is no %s", email)
	return model.Person{}
}

func regularNamed(page model.RegularPage) map[string]model.RegularPayment {
	out := map[string]model.RegularPayment{}
	for _, group := range [][]model.RegularPayment{page.Coming, page.Later, page.Stopped} {
		for _, p := range group {
			out[p.Name] = p
		}
	}
	return out
}

func regularFound(s shown) {
	page, err := s.h.view.Regular(s.t.Context(), s.as(alex))
	if err != nil {
		s.t.Fatal(err)
	}
	by := regularNamed(page)
	s.is("the five regular payments are found, and no others", len(by) == 5)
	box := by["StreamBox"]
	s.is("StreamBox is up from 11.99 to 13.99", box.Flag == model.RegularUp && box.Amount == 13_99 && box.Previous != nil && *box.Previous == 11_99)
	s.is("the gym comes weekly and the phone plan is a direct debit", by["Harbour Gym"].Cadence == model.CadenceWeekly && by["Linkup Mobile"].DirectDebit)
	s.is("the magazine has stopped", by["Pocket Reads"].Flag == model.RegularStopped && len(page.Stopped) == 1)
	s.is("the library is left out", by["Lantern Library"].LeftOut && !by["Harbour Gym"].LeftOut)
}

func regularMember(s shown) {
	page, err := s.h.view.Regular(s.t.Context(), s.as(sam))
	if err != nil {
		s.t.Fatal(err)
	}
	by := regularNamed(page)
	s.is("Sam sees the regular payments still going", by["Harbour Gym"].Cadence == model.CadenceWeekly && by["Linkup Mobile"].DirectDebit && by["StreamBox"].Amount == 13_99)
	s.is("the stopped magazine is named without when it was last paid", by["Pocket Reads"].Flag == model.RegularStopped && by["Pocket Reads"].LastSeen == "")
}

func limitsSet(s shown) {
	set, err := s.store.Limits(s.t.Context())
	if err != nil || len(set) != 3 {
		s.t.Fatalf("the limits are %v, %v", set, err)
	}
	page, err := s.h.view.Limits(s.t.Context(), s.as(alex))
	if err != nil {
		s.t.Fatal(err)
	}
	state := map[int64]model.LimitState{}
	for _, r := range page.Rows {
		state[r.Category] = r.State
	}
	s.is("eating out is near its limit, groceries are well within and fuel is over", state[model.CategoryEatingOut] == model.LimitCaution &&
		state[model.CategoryGroceries] == model.LimitOK && state[model.CategoryTransport] == model.LimitOver)
	s.is("the other categories have none", len(page.Unset) > 0 && len(page.Rows) == 3)
}

func trendsShown(s shown) {
	bars := func(by model.TrendBy) model.Trends {
		t, err := s.h.view.Trends(s.t.Context(), s.as(alex), by, 0)
		if err != nil {
			s.t.Fatal(err)
		}
		return t
	}
	weeks, months := bars(model.TrendWeek), bars(model.TrendMonth)
	over := 0
	for _, b := range weeks.Bars {
		if b.Over {
			over++
		}
	}
	s.is("there are eight weeks and six months of bars", len(weeks.Bars) >= 8 && len(months.Bars) >= 6)
	s.is("a week is over its budget", over >= 1)
}

func searchFor(s shown, as, text string) model.SearchResult {
	r, err := s.h.view.Search(s.t.Context(), s.as(as), model.SearchQuery{Text: text})
	if err != nil {
		s.t.Fatal(err)
	}
	return r
}

func searchShown(s shown) {
	found := searchFor(s, alex, "Harbour")
	by := map[int64]bool{}
	var notes int
	for _, p := range found.Rows {
		if p.Merchant == "Harbour Deli" {
			by[p.By] = true
		}
		if p.Note != "" {
			notes++
		}
	}
	s.is("two people bought at Harbour Deli", len(by) == 2)
	s.is("a search for a note finds the purchase", searchFor(s, alex, "landlord").Count == 1)
	s.is("there are notes among the purchases of Harbour", notes >= 2)
}

func searchMember(s shown) {
	s.is("Sam finds fewer purchases than Alex does, as Sam sees back one month",
		searchFor(s, sam, "Harbour").Count < searchFor(s, alex, "Harbour").Count)
}

func rulesMade(s shown) {
	set, err := s.store.Rules(s.t.Context())
	if err != nil || len(set) != 3 || set[0].Contains != "cafe" || !set[0].Past {
		s.t.Fatalf("the rules are %v, %v", set, err)
	}
	var own, ruled, remembered int
	for _, e := range s.Entries {
		switch name := model.MerchantOf(e, s.Accounts); {
		case name == "Station Cafe" && e.CategorySource == model.SourceHand && *e.Category == model.CategoryGroceries:
			own++
		case name == "Station Cafe" && e.CategorySource == model.SourceRule && *e.Category == model.CategoryEatingOut:
			ruled++
		case name == "Pier Cafe" && e.Category == nil:
			remembered++
		}
	}
	s.is("one cafe purchase is filed by hand, the others by the rule, and Pier Cafe keeps its merchant's category", own == 1 && ruled > 10 && remembered > 5)
}

func alertsOn(s shown) {
	devices, err := s.store.PushDevices(s.t.Context(), s.as(alex).ID)
	if err != nil || len(devices) != 1 {
		s.t.Fatalf("the devices are %v, %v", devices, err)
	}
	d := devices[0]
	s.is("the phone takes the first four kinds and not the evening one", d.Has(model.AlertOnCourse) && d.Has(model.AlertLateTopUp) &&
		d.Has(model.AlertRegular) && d.Has(model.AlertLimit) && !d.Has(model.AlertEvening))
}
