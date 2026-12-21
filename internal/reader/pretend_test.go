package reader

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/store"
)

var (
	exampleBank = model.BankInfo{BankID: model.BankID{Country: "IE", Name: "Example Bank"}, MaxAccess: 180 * 24 * time.Hour}
	sampleBank  = model.BankInfo{BankID: model.BankID{Country: "IE", Name: "Sample Savings"}, MaxAccess: 90 * 24 * time.Hour}
	otherBank   = model.BankInfo{BankID: model.BankID{Country: "FR", Name: "Autre Bank"}, MaxAccess: 90 * 24 * time.Hour}

	// household and pocket are at Example Bank, savings at Sample Savings.
	household = model.Account{UID: "uid-household", Hash: "hash-household", Holder: "Alex Example", Name: "Household", IBAN: "IE29AIBK93115212345678", Currency: "EUR", State: model.AccountOpen}
	pocket    = model.Account{UID: "uid-pocket", Hash: "hash-pocket", Holder: "Alex Example", Name: "Pocket", OtherID: "pocket-4321", Currency: "EUR", State: model.AccountOpen}
	savings   = model.Account{UID: "uid-savings", Hash: "hash-savings", Holder: "Alex Example", Name: "Savings", IBAN: "GB82WEST12345698765432", Currency: "EUR", State: model.AccountOpen}

	phone = model.Visitor{IP: "192.0.2.7", UserAgent: "Example Phone"}
)

// call is one question to the bank about an account.
type call struct {
	what    string
	account string // the UID
	since   model.Date
	at      time.Time
	visitor *model.Visitor
}

// pretendBank answers with what its maps hold for an account's UID. ask, when set, runs first
// and can wait or fail.
type pretendBank struct {
	mu       sync.Mutex
	calls    []call
	untils   []time.Time
	opened   int
	entries  map[string][]model.Entry
	balances map[string]model.Cents
	ask      func(ctx context.Context, c call) error
	session  model.Session
}

func (b *pretendBank) asked(ctx context.Context, c call) error {
	c.at = time.Now()
	b.mu.Lock()
	b.calls = append(b.calls, c)
	ask := b.ask
	b.mu.Unlock()
	if ask == nil {
		return nil
	}
	return ask(ctx, c)
}

func (b *pretendBank) Banks(context.Context) ([]model.BankInfo, error) {
	return []model.BankInfo{exampleBank, sampleBank, otherBank, {BankID: model.BankID{Country: "IE", Name: "A Bank"}, MaxAccess: 24 * time.Hour}}, nil
}

func (b *pretendBank) Authorise(_ context.Context, bank model.BankID, state string, until time.Time) (string, error) {
	b.untils = append(b.untils, until)
	return "https://bank.example.test/" + bank.Name + "?state=" + state, nil
}

func (b *pretendBank) OpenSession(ctx context.Context, _ string) (model.Session, error) {
	if ctx.Err() != nil {
		return model.Session{}, ctx.Err()
	}
	b.opened++
	return b.session, nil
}

func (b *pretendBank) Balance(ctx context.Context, a model.Account, v *model.Visitor) (model.Balance, error) {
	err := b.asked(ctx, call{what: "balance", account: a.UID, visitor: v})
	b.mu.Lock()
	defer b.mu.Unlock()
	return model.Balance{Amount: b.balances[a.UID]}, err
}

func (b *pretendBank) Entries(ctx context.Context, a model.Account, since model.Date, _ *time.Location, v *model.Visitor) ([]model.Entry, error) {
	if err := b.asked(ctx, call{what: "entries", account: a.UID, since: since, visitor: v}); err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.entries[a.UID]), nil
}

// reads gives the calls for the entries of one account, which each read makes once.
func (b *pretendBank) reads(a model.Account) []call {
	b.mu.Lock()
	defer b.mu.Unlock()
	var found []call
	for _, c := range b.calls {
		if c.what == "entries" && c.account == a.UID {
			found = append(found, c)
		}
	}
	return found
}

// fail makes every question about the accounts end in err, or only those about some.
func (b *pretendBank) fail(err error, only ...model.Account) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ask = func(_ context.Context, c call) error {
		if len(only) == 0 || slices.ContainsFunc(only, func(a model.Account) bool { return a.UID == c.account }) {
			return err
		}
		return nil
	}
}

// hold makes the first question about the account wait for the end of its context or a call of release,
// whichever comes first, and then end in err. The others are answered at once.
func (b *pretendBank) hold(of model.Account, err error) (release func()) {
	gate := make(chan struct{})
	var once sync.Once
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ask = func(ctx context.Context, c call) error {
		if c.account != of.UID {
			return nil
		}
		held := false
		once.Do(func() { held = true })
		if !held {
			return nil
		}
		select {
		case <-gate:
		case <-ctx.Done():
		}
		return err
	}
	return func() { close(gate) }
}

// pretendRules gives what it holds, and notes the Ledgers and times it was made from.
type pretendRules struct {
	model.Rules
	app *app
}

func (r pretendRules) Keep() model.Kept { return r.app.kept }

func (r pretendRules) Plan(model.BudgetEdit) (model.BudgetPlan, error) {
	if r.app.mu.TryLock() {
		r.app.mu.Unlock()
	} else {
		r.app.planLocked = true
	}
	return r.app.plan, r.app.planErr
}

type app struct {
	*Reader
	t     *testing.T
	store *store.Store
	bank  *pretendBank
	logs  *bytes.Buffer
	clock func() time.Time
	loads atomic.Int64 // of the whole Ledger

	// What the reader handed on after each save.
	seen        sync.Mutex // guards categorised, catLocked, catchUps and signals, which concurrent reads write
	categorised [][]model.EntryKey
	signals     int
	catErr      error // what the categoriser gives
	catchUps    int
	catLocked   bool // the reader's lock was held while it categorised

	// For the rules:
	ledgers    []model.Ledger
	times      []time.Time
	kept       model.Kept
	plan       model.BudgetPlan
	planErr    error
	planLocked bool // the reader's lock was held while the plan was worked out
}

// home runs a test in a bubble with its own clock, on a site with no bank yet.
func home(t *testing.T, test func(t *testing.T, a *app)) {
	t.Helper()
	t.Parallel()
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		s, err := store.Open(t.Context(), dir)
		must(t, err)
		t.Cleanup(func() { _ = s.Close() })
		a := &app{t: t, store: s, logs: new(bytes.Buffer), clock: time.Now, bank: &pretendBank{
			entries:  map[string][]model.Entry{},
			balances: map[string]model.Cents{household.UID: 12345, savings.UID: 99900, pocket.UID: 500},
		}}
		a.restart()
		t.Cleanup(func() { a.stop() })
		test(t, a)
	})
}

func (a *app) restart() {
	if a.Reader != nil {
		a.stop()
	}
	rules := func(l model.Ledger, now time.Time) model.Rules {
		a.ledgers, a.times = append(a.ledgers, l), append(a.times, now)
		return pretendRules{app: a}
	}
	a.Reader = New(countedStore{a.store, &a.loads}, a.bank, rules, slog.New(slog.NewTextHandler(a.logs, nil)), WithClock(func() time.Time { return a.clock() }),
		WithCategoriser(func(_ context.Context, keys []model.EntryKey) error {
			locked := !a.mu.TryLock()
			if !locked {
				a.mu.Unlock()
			}
			a.seen.Lock()
			defer a.seen.Unlock()
			a.catLocked = a.catLocked || locked
			a.categorised = append(a.categorised, keys)
			return a.catErr
		}),
		WithCatchUp(func(context.Context) error {
			a.seen.Lock()
			defer a.seen.Unlock()
			a.catchUps++
			return a.catErr
		}),
		WithAfterRead(func() { a.seen.Lock(); a.signals++; a.seen.Unlock() }))
}

// countedStore counts how often everything stored is loaded.
type countedStore struct {
	model.Store
	loads *atomic.Int64
}

func (s countedStore) Ledger(ctx context.Context) (model.Ledger, error) {
	s.loads.Add(1)
	return s.Store.Ledger(ctx)
}

// connect stores an approval of another bank, as Finish does, and ticks those given.
func (a *app) connect(bank model.BankInfo, accounts ...model.Account) int64 {
	a.t.Helper()
	id, err := a.store.SaveApproval(a.t.Context(), 0, bank.BankID, approvalOf("session-"+bank.Name, bank, accounts...))
	must(a.t, err)
	return id
}

func (a *app) tick(accounts ...model.Account) {
	a.t.Helper()
	var hashes []string
	for _, x := range accounts {
		hashes = append(hashes, x.Hash)
	}
	must(a.t, a.store.Count(a.t.Context(), hashes, func(model.Ledger) model.Kept { return model.Kept{} }))
}

func (a *app) refresh() { a.t.Helper(); must(a.t, a.Refresh(a.t.Context(), phone)) }

// refreshing starts a refresh, waits until it can go no further, and gives where its answer will be.
func (a *app) refreshing(ctx context.Context) <-chan error {
	answer := make(chan error, 1)
	go func() { answer <- a.Refresh(ctx, phone) }()
	synctest.Wait()
	return answer
}

func (a *app) ledger() model.Ledger {
	a.t.Helper()
	l, err := a.store.Ledger(a.t.Context())
	must(a.t, err)
	return l
}

func (a *app) connection(id int64) model.Connection {
	a.t.Helper()
	c, ok := find(a.ledger(), id)
	if !ok {
		a.t.Fatalf("connection %d is not there", id)
	}
	return c
}

func (a *app) account(of model.Account) model.Account {
	a.t.Helper()
	l := a.ledger()
	i := slices.IndexFunc(l.Accounts, func(x model.Account) bool { return x.Hash == of.Hash })
	if i < 0 {
		a.t.Fatalf("%s is not there", of.Name)
	}
	return l.Accounts[i]
}

// stored gives the references of the entries kept of an account in the figures.
func (a *app) stored(of model.Account) []string {
	a.t.Helper()
	var found []string
	for _, e := range a.ledger().Entries {
		if e.Account == of.Hash {
			found = append(found, e.Reference)
		}
	}
	return found
}

func (a *app) traced(of model.Account) []string {
	a.t.Helper()
	var found []string
	for _, t := range a.ledger().Traces {
		if t.Account == of.Hash {
			found = append(found, t.Reference)
		}
	}
	return found
}

// approve goes through the bank's approval, which gives this session.
func (a *app) approve(c model.ConnectRequest, s model.Session) (bool, error) {
	a.t.Helper()
	a.bank.session = s
	state, err := a.Prepare(a.t.Context(), c)
	must(a.t, err)
	_, err = a.Start(a.t.Context(), state)
	must(a.t, err)
	return a.Finish(a.t.Context(), state, "one-time-code", phone)
}

func approvalOf(id string, bank model.BankInfo, accounts ...model.Account) model.Session {
	return model.Session{ID: id, ValidUntil: time.Now().Add(bank.MaxAccess).UTC(), Accounts: accounts}
}

func renewed(a model.Account) model.Account {
	a.UID += "-renewed"
	return a
}

func today() model.Date { return model.DateOf(time.Now().UTC()) }

func purchase(of model.Account, reference string, day model.Date) model.Entry {
	return model.Entry{
		Account: of.Hash, Reference: reference, Status: model.StatusBooked, Amount: 2550, Currency: of.Currency,
		Kind: model.EntryCard, BookingDate: day, Creditor: model.Party{Name: "Corner Bakery"}, Card: model.Card{Last4: "1111", Network: "visa"},
	}
}

func pending(of model.Account, reference string, day model.Date) model.Entry {
	e := purchase(of, reference, day)
	e.Status = model.StatusPending
	return e
}

// transfer is money sent from one account to another.
func transfer(from, to model.Account, reference string) model.Entry {
	return model.Entry{
		Account: from.Hash, Reference: reference, Status: model.StatusBooked, Amount: 60000, Currency: from.Currency,
		Kind: model.EntryTransfer, BookingDate: today(), Creditor: model.Party{Name: to.Holder, IBAN: to.IBAN, OtherID: to.OtherID},
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got the error %v, want %v", got, want)
	}
}

func equal[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}
