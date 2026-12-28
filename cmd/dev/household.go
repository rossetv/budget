package main

import (
	"context"
	"crypto/rsa"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rossetv/budget/internal/bank"
	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/fx"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/prices"
	"github.com/rossetv/budget/internal/reader"
	"github.com/rossetv/budget/internal/rules"
	"github.com/rossetv/budget/internal/store"
	"github.com/rossetv/budget/internal/view"
	"github.com/rossetv/budget/internal/weather"
)

const (
	application = "00000000-0000-4000-8000-000000000001"
	alex        = "alex@example.com"
	sam         = "sam@example.com"
	jamie       = "jamie@example.com"
)

var visitor = model.Visitor{IP: "192.0.2.1", UserAgent: "cmd/dev"}

// household is the app's real store, reader and bank client, with the pretend banks at the other end.
type household struct {
	dir    string    // holds the database
	start  time.Time // the household's time when the program began
	clock  *clock
	bank   *devbank.Bank
	store  *store.Store
	reader *reader.Reader
	view   *view.View
	rates  *fx.Service
	prices *prices.Service
	// weather is asked of a pretend service, which says what sky names, wherever it is asked about.
	weather *weather.Service
	sky     string

	noBalances atomic.Bool // the banks answer every balance with none
	noRates    atomic.Bool // the rate source answers every day without rates
	ratesAsked atomic.Int64
	noPrices   atomic.Bool // the price source is down

	bankAddress string
	bankServer  *http.Server

	// twin makes another household like this one, to go through a state once before the real one does.
	twin  func(context.Context) (*household, error)
	spare string // the folder of a twin, taken away when it closes
}

func newHousehold(ctx context.Context, dir, site string, start time.Time, key *rsa.PrivateKey, log *slog.Logger) (*household, error) {
	h := &household{dir: dir, start: start, clock: &clock{}}
	h.twin = func(ctx context.Context) (*household, error) {
		spare, err := os.MkdirTemp("", "budget-dev-twin-")
		if err != nil {
			return nil, err
		}
		t, err := newHousehold(ctx, spare, site, start, key, log)
		if err != nil {
			return nil, errors.Join(err, os.RemoveAll(spare))
		}
		t.spare = spare
		return t, nil
	}
	h.clock.set(start)
	h.bank = devbank.New(devbank.Settings{Application: application, Key: &key.PublicKey, Site: site, Now: h.clock.now})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	h.store, err = store.Open(ctx, dir)
	if err != nil {
		return nil, errors.Join(err, listener.Close())
	}
	h.store.SetClock(h.clock.now)
	// It runs inside the store's transaction, so it must not ask the store for anything.
	h.store.SettleGoalsWith(func(now time.Time, l model.Ledger, g model.GoalLedger) model.GoalWrites {
		return rules.NewWithGoals(l, now.In(devbank.Zone), nil, g).Due()
	})
	h.bankAddress = "http://" + listener.Addr().String()
	h.bankServer = &http.Server{Handler: h.bankHandler(), ReadHeaderTimeout: time.Minute}
	go func() { _ = h.bankServer.Serve(listener) }()
	client := bank.New(application, key, site, bank.WithBaseURL(h.bankAddress), bank.WithClock(h.clock.now))
	h.reader = reader.New(h.store, client, figures, log, reader.WithClock(h.clock.now))
	// The rates and the share prices come from pretend sources beside the banks, never from the real ones.
	h.rates = fx.New(h.store, h.bankAddress, func() model.Date { return model.DateOf(h.clock.now().In(devbank.Zone)) }, log)
	h.prices = prices.New(h.store, h.bankAddress, h.clock.now, log)
	h.view = view.New(h.store, h.clock.now, view.WithFX(h.rates))
	h.weather = weather.New(h.bankAddress, h.clock.now)
	return h, nil
}

// figures is rules.New as the reader takes it: it runs inside the store's transaction and gets no rates.
func figures(l model.Ledger, now time.Time) model.Rules { return rules.New(l, now) }

// bankHandler is the pretend banks, which can be made to say that they have no balance to give.
func (h *household) bankHandler() http.Handler {
	rates := devbank.Rates()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/query" {
			h.quotes(w, r)
			return
		}
		if r.URL.Path == weatherPath {
			h.forecast(w, r)
			return
		}
		if r.URL.Path == devbank.RatesPath {
			h.ratesAsked.Add(1)
			if h.noRates.Load() {
				_, _ = io.WriteString(w, `<rates><info>no rates</info></rates>`)
				return
			}
			rates.ServeHTTP(w, r)
			return
		}
		if h.noBalances.Load() && strings.HasSuffix(r.URL.Path, "/balances") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"balances":[]}`)
			return
		}
		h.bank.ServeHTTP(w, r)
	})
}

func (h *household) close() error {
	done, cancel := context.WithCancel(context.Background())
	cancel()
	h.reader.Run(done) // ends the read that may be running
	err := errors.Join(h.bankServer.Close(), h.store.Close())
	if h.spare != "" {
		err = errors.Join(err, os.RemoveAll(h.spare))
	}
	return err
}

// moveIn makes Alex the admin, and adds Sam, who pays with one card, and Jamie, who sees only the
// current period.
func (h *household) moveIn(ctx context.Context) error {
	if err := h.alone(ctx); err != nil {
		return err
	}
	zone := devbank.Zone.String()
	sam, err := h.store.AddPerson(ctx, model.NewPerson{Name: "Sam", Email: sam, LookBack: model.LookBackMonth, Last4: "2222"})
	if err != nil {
		return err
	}
	if err := h.store.ChangePerson(ctx, sam.ID, model.PersonChange{TimeZone: &zone}); err != nil {
		return err
	}
	jamie, err := h.store.AddPerson(ctx, model.NewPerson{Name: "Jamie", Email: jamie, LookBack: model.LookBackPeriod})
	if err != nil {
		return err
	}
	return h.store.ChangePerson(ctx, jamie.ID, model.PersonChange{TimeZone: &zone})
}

// alone makes Alex the admin of a household of one.
func (h *household) alone(ctx context.Context) error {
	admin, err := h.store.Claim(ctx, alex)
	if err != nil {
		return err
	}
	name, zone := "Alex", devbank.Zone.String()
	return h.store.ChangePerson(ctx, admin.ID, model.PersonChange{Name: &name, TimeZone: &zone})
}

// settle ends setup, as its last step does.
func (h *household) settle(ctx context.Context) error {
	return h.store.UpdateInstallation(ctx, func(i *model.Installation) { i.SetUp = true })
}

// choose picks a bank to connect, or with a connection one to renew, as the page does.
func (h *household) choose(ctx context.Context, bank string, connection int64) (state string, err error) {
	return h.reader.Prepare(ctx, model.ConnectRequest{
		Connection: connection, BankID: model.BankID{Country: devbank.Country, Name: bank},
	})
}

// approve says yes at the bank, and waits for the read that the approval starts.
func (h *household) approve(ctx context.Context, bank string) error {
	return h.approveAgain(ctx, bank, 0)
}

func (h *household) approveAgain(ctx context.Context, bank string, connection int64) error {
	state, err := h.choose(ctx, bank, connection)
	if err != nil {
		return err
	}
	address, err := h.reader.Start(ctx, state)
	if err != nil {
		return err
	}
	back, err := h.bank.Approve(address)
	if err != nil {
		return err
	}
	u, err := url.Parse(back)
	if err != nil {
		return err
	}
	if _, err := h.reader.Finish(ctx, u.Query().Get("state"), u.Query().Get("code"), visitor); err != nil {
		return err
	}
	return h.read(ctx)
}

// renew approves the bank again for its connection.
func (h *household) renew(ctx context.Context, bank string) error {
	c, err := h.connection(ctx, bank)
	if err != nil {
		return err
	}
	return h.approveAgain(ctx, bank, c.ID)
}

// count ticks these accounts and no others, and waits for the read that starts.
func (h *household) count(ctx context.Context, accounts ...string) error {
	if err := h.reader.Count(ctx, model.CountChoice{Accounts: accounts, Confirmed: accounts}, visitor); err != nil {
		return err
	}
	return h.read(ctx)
}

// read asks every bank that may be asked, and joins a read already running. How each bank answered is
// in the store. A refresh does not wait for a bank with nothing that counts, and the set-up goes on to move
// the clock, after which the pretend banks turn down a request signed before.
func (h *household) read(ctx context.Context) error {
	err := h.reader.Refresh(ctx, visitor)
	h.reader.Wait()
	return err
}

func (h *household) connection(ctx context.Context, bank string) (model.Connection, error) {
	l, err := h.store.Ledger(ctx)
	if err != nil {
		return model.Connection{}, err
	}
	for _, c := range l.Connections {
		if c.Bank.Name == bank {
			return c, nil
		}
	}
	return model.Connection{}, model.ErrNotFound
}

// connect goes from nothing to a first read at this moment of what the bank then knows, with the
// current account at Example Bank counting.
func (h *household) connect(ctx context.Context, at time.Time, l devbank.Ledger) error {
	h.clock.set(at)
	h.bank.Serve(l.At(at))
	return inTurn(ctx, h.moveIn, h.approveExample, h.countMain, h.settle)
}

func (h *household) approveExample(ctx context.Context) error { return h.approve(ctx, devbank.Example) }
func (h *household) approveSample(ctx context.Context) error  { return h.approve(ctx, devbank.Sample) }
func (h *household) countMain(ctx context.Context) error      { return h.count(ctx, devbank.Main) }
func (h *household) countEveryday(ctx context.Context) error  { return h.count(ctx, devbank.Everyday) }

// weekly sets the budget by hand, so much a week from Friday.
func (h *household) weekly(amount model.Cents) func(context.Context) error {
	return func(ctx context.Context) error {
		return h.reader.ChangeBudgets(ctx, model.BudgetEdit{Op: model.BudgetOpAdd, Input: model.BudgetInput{
			Amount: amount, Rhythm: model.Rhythm{Every: model.Weekly, Day: 5},
		}})
	}
}

// saveRates keeps made-up rates, in tenge, for each of the days up to today.
func (h *household) saveRates(ctx context.Context, days int) error {
	today := model.DateOf(h.start.In(devbank.Zone))
	for back := range days {
		day := today.AddDays(-back)
		rates := map[string]float64{"EUR": 502 + float64(back%5), "USD": 466 + float64(back%7)/2, "GBP": 593}
		if err := h.store.SaveRates(ctx, model.DayRates{Day: day, PerUnit: rates}, false); err != nil {
			return err
		}
	}
	return nil
}

// sees has Sam choose the currency amounts show in.
func (h *household) sees(ctx context.Context, currency string) error {
	p, err := h.store.PersonByEmail(ctx, sam)
	if err != nil {
		return err
	}
	return h.store.ChangePerson(ctx, p.ID, model.PersonChange{Currency: &currency})
}

// trackEverything answers setup's question about where to track from, with everything.
func (h *household) trackEverything(ctx context.Context) error { return h.reader.SetTracking(ctx, "") }

// inTurn takes the steps in turn, and stops at the first that fails.
func inTurn(ctx context.Context, steps ...func(context.Context) error) error {
	for _, step := range steps {
		if err := step(ctx); err != nil {
			return err
		}
	}
	return nil
}
