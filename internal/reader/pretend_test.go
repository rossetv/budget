package reader

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/store"
)

var (
	exampleBank = model.BankInfo{BankID: model.BankID{Country: "IE", Name: "Example Bank"}, MaxAccess: 180 * 24 * time.Hour}
	otherBank   = model.BankInfo{BankID: model.BankID{Country: "FR", Name: "Autre Bank"}, MaxAccess: 90 * 24 * time.Hour}

	household = model.Account{UID: "uid-household", Hash: "hash-household", Holder: "Alex Example", Name: "Household", IBAN: "IE29AIBK93115212345678", Currency: "EUR"}
	savings   = model.Account{UID: "uid-savings", Hash: "hash-savings", Holder: "Alex Example", Name: "Savings", IBAN: "GB82WEST12345698765432", Currency: "EUR"}
	dollars   = model.Account{UID: "uid-dollars", Hash: "hash-dollars", Holder: "Alex Example", Name: "Dollars", Currency: "USD"}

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
	mu        sync.Mutex
	calls     []call
	untils    []time.Time
	opened    int
	entries   map[string][]model.Entry
	balances  map[string]model.Cents
	ask       func(ctx context.Context, c call) error
	session   model.Session
	openError error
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
	return []model.BankInfo{exampleBank, otherBank, {BankID: model.BankID{Country: "IE", Name: "A Bank"}, MaxAccess: 24 * time.Hour}}, nil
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
	return b.session, b.openError
}

func (b *pretendBank) Balance(ctx context.Context, a model.Account, v *model.Visitor) (model.Cents, error) {
	err := b.asked(ctx, call{what: "balance", account: a.UID, visitor: v})
	return b.balances[a.UID], err
}

func (b *pretendBank) Entries(ctx context.Context, a model.Account, since model.Date, _ *time.Location, v *model.Visitor) ([]model.Entry, error) {
	if err := b.asked(ctx, call{what: "entries", account: a.UID, since: since, visitor: v}); err != nil {
		return nil, err
	}
	return b.entries[a.UID], nil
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
		if len(only) == 0 {
			return err
		}
		for _, a := range only {
			if c.account == a.UID {
				return err
			}
		}
		return nil
	}
}

// hold makes the next question wait for the end of its context or a call of release, whichever
// comes first, and then end in err. Later questions are answered at once.
func (b *pretendBank) hold(err error) (release func()) {
	gate := make(chan struct{})
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ask = func(ctx context.Context, _ call) error {
		b.mu.Lock()
		b.ask = nil
		b.mu.Unlock()
		select {
		case <-gate:
		case <-ctx.Done():
		}
		return err
	}
	return func() { close(gate) }
}

type app struct {
	*Reader
	t     *testing.T
	store *store.Store
	bank  *pretendBank
	logs  *bytes.Buffer
}

// home runs a test in a bubble with its own clock, on a site that is not connected yet.
func home(t *testing.T, test func(t *testing.T, a *app)) {
	t.Helper()
	t.Parallel()
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		s, err := store.Open(t.Context(), dir)
		must(t, err)
		t.Cleanup(func() { _ = s.Close() })
		must(t, s.UpdateInstallation(t.Context(), func(i *model.Installation) {
			i.TimeZone, i.Bank = "Europe/Dublin", exampleBank.BankID
		}))
		a := &app{t: t, store: s, logs: new(bytes.Buffer), bank: &pretendBank{
			entries:  map[string][]model.Entry{},
			balances: map[string]model.Cents{household.UID: 12345, savings.UID: 99900},
		}}
		a.restart()
		t.Cleanup(func() { a.stop() })
		test(t, a)
	})
}

// connected is home with an approval in use, and the household account shown.
func connected(t *testing.T, test func(t *testing.T, a *app), others ...model.Account) {
	t.Helper()
	home(t, func(t *testing.T, a *app) {
		must(t, a.store.SaveSession(t.Context(), approvalOf("first", append(others, household)...)))
		must(t, a.store.SetMain(t.Context(), household.Hash))
		test(t, a)
	})
}

func (a *app) restart() {
	if a.Reader != nil {
		a.stop()
	}
	a.Reader = New(a.store, a.bank, slog.New(slog.NewTextHandler(a.logs, nil)))
}

func (a *app) refresh() error { return a.Refresh(a.t.Context(), phone) }

// refreshing starts a refresh, waits until it can go no further, and gives where its answer will be.
func (a *app) refreshing(ctx context.Context) <-chan error {
	answer := make(chan error, 1)
	go func() { answer <- a.Refresh(ctx, phone) }()
	synctest.Wait()
	return answer
}

func (a *app) sync() model.Sync {
	a.t.Helper()
	y, err := a.store.Sync(a.t.Context())
	must(a.t, err)
	return y
}

func (a *app) stored(of model.Account) []string {
	a.t.Helper()
	entries, err := a.store.Entries(a.t.Context(), of.Hash)
	must(a.t, err)
	return references(entries)
}

// approve goes through the bank's approval, which gives this session.
func (a *app) approve(s model.Session) error {
	a.t.Helper()
	a.bank.session = s
	state, err := a.Prepare(a.t.Context(), model.BankID{})
	must(a.t, err)
	_, err = a.Start(a.t.Context(), state)
	must(a.t, err)
	return a.Finish(a.t.Context(), state, "one-time-code", phone)
}

func approvalOf(id string, accounts ...model.Account) model.Session {
	return model.Session{ID: id, ValidUntil: time.Now().Add(exampleBank.MaxAccess).UTC(), Accounts: accounts}
}

func renewed(a model.Account) model.Account {
	a.UID += "-renewed"
	return a
}

func today() model.Date { return model.DateOf(time.Now().UTC()) }

func booked(of model.Account, reference string, day model.Date) model.Entry {
	return model.Entry{
		Account: of.Hash, Reference: reference, Status: model.StatusBooked, Amount: 2550, Currency: of.Currency,
		Code: "CARD_PAYMENT", BookingDate: day, Creditor: model.Party{Name: "Corner Bakery"}, Card: model.Card{Last4: "0000", Network: "visa"},
	}
}

func pending(of model.Account, reference string, day model.Date) model.Entry {
	e := booked(of, reference, day)
	e.Status = model.StatusPending
	return e
}

func transfer(of model.Account, reference, iban string) model.Entry {
	e := booked(of, reference, today())
	e.Code, e.Card, e.Creditor = "TRANSFER", model.Card{}, model.Party{IBAN: iban}
	return e
}

func references(entries []model.Entry) []string {
	var found []string
	for _, e := range entries {
		found = append(found, e.Reference)
	}
	return found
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
