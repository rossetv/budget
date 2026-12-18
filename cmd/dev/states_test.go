package main

import (
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

const site = "http://127.0.0.1:8080"

var key = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

func open(t *testing.T, start time.Time) *household {
	t.Helper()
	h, err := newHousehold(t.Context(), t.TempDir(), site, start, key(), slog.New(slog.DiscardHandler))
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

// shown is what the app has stored, and what its rules make of it.
type shown struct {
	t       *testing.T
	start   time.Time
	people  []model.Person
	owners  map[model.Way]int64
	chosen  model.Installation
	session *model.Session // nil before the first approval
	sync    model.Sync
	entries []model.Entry
	budget  *rules.Budget
	now     model.Now
}

func look(t *testing.T, h *household) shown {
	t.Helper()
	ctx := t.Context()
	s := shown{t: t, start: h.start}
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
	s.chosen, err = h.store.Installation(ctx)
	ok()
	s.sync, err = h.store.Sync(ctx)
	ok()
	s.entries, err = h.store.Entries(ctx, s.chosen.Main)
	ok()
	traces, err := h.store.Traces(ctx, s.chosen.Main)
	ok()
	stored := rules.Stored{Entries: s.entries, Traces: traces}
	if session, err := h.store.Session(ctx); err == nil {
		s.session, stored.Accounts = &session, session.Accounts
	} else if !errors.Is(err, model.ErrNotFound) {
		t.Fatal(err)
	}
	s.budget = rules.New(stored, devbank.Zone, h.start)
	s.now = s.budget.Now(s.sync.Balance)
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

func (s shown) pace(kind model.PaceKind) {
	s.t.Helper()
	s.about("the last read", s.sync.LastSuccess, s.start)
	if s.now.Pace.Kind != kind {
		s.t.Errorf("the pace is %+v, with %+v", *s.now.Pace, s.now)
	}
	s.is("the week has its top-up", s.budget.Week(0).TopUp != nil)
}

func (s shown) leftOver(ago int, right func(model.Cents) bool) {
	s.t.Helper()
	left := s.budget.Week(ago).LeftOver
	if left == nil || !right(*left) {
		s.t.Errorf("%d weeks back, the week is %+v", ago, s.budget.Week(ago))
	}
}

func usualWeek(s shown) {
	s.pace(model.PaceLeft)
	s.is("the later balance", s.sync.Balance == 568_33)
	s.is("each entry once, and the cancelled one gone", len(s.entries) == 199)
}

func earlier(s shown) {
	s.leftOver(1, func(c model.Cents) bool { return c > 0 })
	s.leftOver(2, func(c model.Cents) bool { return c < 0 })
	s.leftOver(3, func(c model.Cents) bool { return c > 0 })
	s.is("nothing was bought 3 weeks back", len(s.budget.Week(3).Days) == 0)
	s.is("no top-up 4 weeks back", s.budget.Week(4).TopUp == nil && s.budget.Week(4).Spent > 0)
	s.leftOver(5, func(c model.Cents) bool { return c == 0 })
}

func oneOfEach(s shown) {
	s.pace(model.PaceLeft)
	s.is("the budget and Extra add up as before", s.now.BudgetLeft == 122_25 && s.now.Extra == extraBefore)
	var codes []string
	var ways []model.WayKind
	var inAnotherCurrency, pending bool
	for _, day := range s.budget.Week(0).Days {
		for _, p := range day.Purchases {
			codes, ways = append(codes, p.Code), append(ways, p.Way.Kind)
			pending = pending || p.Status == model.StatusPending
			paid := rules.PaidIn(p.Entry)
			inAnotherCurrency = inAnotherCurrency || paid != nil && paid.Amount != ""
		}
	}
	for _, code := range []string{"CARD_PAYMENT", "CARD_REFUND", "ATM", "CHARGE", "REV_PAYMENT"} {
		s.is("there is a "+code, slices.Contains(codes, code))
	}
	for _, way := range []model.WayKind{model.WayCard, model.WayDebit, model.WayTransfer, model.WayOther} {
		s.is("something was paid by "+string(way), slices.Contains(ways, way))
	}
	s.is("one is pending", pending)
	s.is("one has its price in another currency", inAnotherCurrency)
}

func nobodyYet(s shown) { s.is("nobody has claimed the site", len(s.people) == 0) }

func noBankYet(s shown) {
	s.is("Alex and Sam are there", len(s.people) == 2 && s.people[0].Admin && s.people[0].Name == "Alex" && s.people[1].Name == "Sam")
	s.is("no bank is chosen", s.chosen.Bank == model.BankID{} && s.chosen.TimeZone != "")
}

func accessEnded(s shown) {
	s.about("the last read", s.sync.LastSuccess, s.start.Add(-19*time.Hour))
	s.is("access has ended", s.sync.Ended)
	s.is("the figures are still there", len(s.entries) > 0 && s.sync.Balance > 0)
}

func accessEndedUnread(s shown) {
	s.is("access has ended before a read", s.sync.Ended && s.sync.LastSuccess.IsZero() && s.chosen.Main != "")
}

func tickedWays(s shown) {
	usualWeek(s)
	s.is("Sam has two cards and the direct debits", len(s.owners) == 3)
}

// promises is what each state must come to. Every state has one.
var promises = map[string]func(shown){
	"usual": usualWeek, "menu": usualWeek, "settings": usualWeek, "sam": usualWeek, "ticking": usualWeek,
	"saved": usualWeek, "profile-admin": usualWeek, "profile-member": usualWeek, "setup-done": usualWeek,
	"ticked": tickedWays, "bottom": tickedWays, "alex": tickedWays,
	"refresh": func(s shown) {
		s.is("the first figures are there, from yesterday", s.sync.Balance == 563_13 &&
			model.DateOf(s.sync.LastSuccess.In(devbank.Zone)) == s.budget.Today().AddDays(-1))
	},

	"pace": func(s shown) { s.pace(model.PaceLeft) }, "computer": func(s shown) { s.pace(model.PaceLeft) },
	"fast": func(s shown) {
		s.pace(model.PaceRunsOut)
		s.is("it runs out two days before the top-up", s.now.Pace.DaysBefore == 2 && s.now.Extra == 0)
	},
	"extra": func(s shown) { s.pace(model.PaceUseExtra) },
	"gone":  func(s shown) { s.pace(model.PaceSpent) },
	"monday": func(s shown) {
		s.pace(model.PaceNewWeek)
		s.is("the week began today with nothing spent", s.budget.Week(0).Start == s.budget.Today() && s.budget.Week(0).Spent == 0)
	},
	"hours": func(s shown) {
		s.about("the last read", s.sync.LastSuccess, s.start.Add(-5*time.Hour))
		s.is("the bank may be asked", s.sync.NextTry.IsZero())
	},
	"limit": func(s shown) {
		s.about("the last read", s.sync.LastSuccess, s.start.Add(-5*time.Hour))
		s.about("the next try", s.sync.NextTry, s.start.Add(6*time.Hour-10*time.Minute))
	},
	"soon": func(s shown) {
		s.pace(model.PaceLeft)
		left := s.session.ValidUntil.Sub(s.start)
		s.is("access ends in 5 days", left > 4*24*time.Hour && left <= 5*24*time.Hour+time.Hour)
	},
	"slow": func(s shown) {
		s.is("an account is shown and not read yet", s.chosen.Main != "" && s.sync.LastSuccess.IsZero() && !s.sync.Ended)
	},

	"purchases": oneOfEach, "details": oneOfEach, "debit": oneOfEach, "transfer": oneOfEach, "refund": oneOfEach,
	"earlier": earlier, "earlier-1": earlier, "earlier-2": earlier, "earlier-3": earlier, "earlier-4": earlier, "earlier-5": earlier,

	"new-admin": noBankYet, "new-member": noBankYet, "setup-people": noBankYet, "banks": noBankYet,
	"disconnected-admin": accessEnded, "disconnected-member": accessEnded,
	"disconnected-unread-admin": accessEndedUnread, "disconnected-unread-member": accessEndedUnread,

	"setup": nobodyYet, "setup-claim": nobodyYet,
	"setup-admin": func(s shown) { s.is("Alex is the admin without a name", len(s.people) == 1 && s.people[0].Name == "") },
	"setup-bank":  bankWithoutApproval, "bank": bankWithoutApproval,
	"setup-account": func(s shown) {
		s.is("two accounts wait for a choice", len(s.session.Accounts) == 2 && s.chosen.Main == "")
	},
}

func bankWithoutApproval(s shown) {
	s.is("a bank is chosen and not approved", s.chosen.Bank.Name == devbank.Name && s.session == nil)
}

func TestEachStateShowsWhatItsNameSays(t *testing.T) {
	t.Parallel()
	for _, start := range []time.Time{
		// Before the hour of the packed day, in winter time.
		time.Date(2027, time.February, 10, 9, 0, 0, 0, devbank.Zone),
		// Just after midnight in summer time, when it is still the day before in UTC.
		time.Date(2027, time.July, 6, 0, 20, 0, 0, devbank.Zone),
	} {
		for _, s := range states {
			t.Run(start.Format("Jan/")+s.name, func(t *testing.T) {
				t.Parallel()
				promise := promises[s.name]
				if promise == nil {
					t.Fatal("no test says what this state must show")
				}
				h := open(t, start)
				if err := s.seed(t.Context(), h); err != nil {
					t.Fatal(err)
				}
				promise(look(t, h))
			})
		}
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
			if err := h.reader.Refresh(t.Context(), visitor); err != nil {
				t.Fatalf("the reader cannot go on from there: %v", err)
			}
			s := look(t, h)
			s.pace(model.PaceLeft)
			if s.budget.Today() != model.Date(day) || s.now.BudgetLeft != 177_33 || s.now.Extra != 385_80 || s.now.Pace.Amount != 488_06 {
				t.Errorf("on %s it shows %+v, %+v", s.budget.Today(), s.now, *s.now.Pace)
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
	h.bank.Refuse(2 * time.Hour)
	if err := h.read(t.Context(), model.ErrRefused); err != nil {
		t.Fatal(err)
	}
	look(t, h).about("the next try", look(t, h).sync.NextTry, h.start.Add(2*time.Hour))
	h.bank.Recover()
	if err := h.read(t.Context(), model.ErrNotYet); err != nil {
		t.Error(err)
	}
	h.clock.set(h.start.Add(2*time.Hour + time.Minute))
	if err := h.read(t.Context(), nil); err != nil {
		t.Error(err)
	}
}

func TestTheBrowserIsSentToThePretendApprovalPage(t *testing.T) {
	t.Parallel()
	h := open(t, time.Date(2027, time.May, 4, 12, 30, 0, 0, devbank.Zone))
	if err := settledIn(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	state, err := h.chooseBank(t.Context())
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
	page, err := http.Get(w.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	_ = page.Body.Close()
	if page.StatusCode != http.StatusOK {
		t.Errorf("%s answered %d", w.Header().Get("Location"), page.StatusCode)
	}
}
