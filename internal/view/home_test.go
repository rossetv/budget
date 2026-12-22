package view

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
	"github.com/rossetv/budget/internal/store"
)

const holder = "Alex Robin Sample"

// home is a household on a real store: Alex is the admin, and Sam has one month and card 2222.
type home struct {
	*View
	t         *testing.T
	store     *store.Store
	now       time.Time
	alex, sam model.Person
}

func unclaimed(t *testing.T, now string) *home {
	t.Helper()
	s, err := store.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	h := &home{t: t, store: s, now: moment(t, now)}
	h.View = New(s, func() time.Time { return h.now })
	return h
}

func newHome(t *testing.T, now string) *home {
	t.Helper()
	h := unclaimed(t, now)
	var err error
	h.alex, err = h.store.Claim(t.Context(), "alex@example.com")
	h.must(err)
	name := "Alex"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Name: &name}))
	h.alex.Name = name
	h.sam, err = h.store.AddPerson(t.Context(), model.NewPerson{Name: "Sam", Email: "sam@example.com", LookBack: model.LookBackMonth, Last4: "2222"})
	h.must(err)
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) {
		i.Bank = model.BankID{Country: "IE", Name: "Example Bank"}
	}))
	zone := "Europe/Dublin"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{TimeZone: &zone}))
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{TimeZone: &zone}))
	return h
}

func account(hash, name, iban string) model.Account {
	return model.Account{Hash: hash, UID: "uid-" + hash, Holder: holder, Name: name, Kind: model.AccountCurrent, IBAN: iban, Currency: "EUR", State: model.AccountOpen}
}

// approve connects a bank, or renews a connection when given one, and gives its id.
func (h *home) approve(connection int64, bank string, until time.Time, accounts ...model.Account) int64 {
	h.t.Helper()
	id, err := h.store.SaveApproval(h.t.Context(), connection, model.BankID{Country: "IE", Name: bank}, model.Session{ID: "s-" + bank, ValidUntil: until, Accounts: accounts})
	h.must(err)
	return id
}

func (h *home) count(accounts ...string) {
	h.t.Helper()
	h.must(h.store.Count(h.t.Context(), model.CountChoice{Accounts: accounts, Confirmed: accounts}, func(l model.Ledger) model.Kept { return rules.New(l, h.here()).Keep() }))
}

func (h *home) here() time.Time {
	loc, err := time.LoadLocation("Europe/Dublin")
	h.must(err)
	return h.now.In(loc)
}

// read gives each account read the ticks it has now, as a read begun after the last tick would.
func (h *home) read(connection int64, accounts ...model.AccountRead) {
	h.t.Helper()
	l, err := h.store.Ledger(h.t.Context())
	h.must(err)
	for i, read := range accounts {
		for _, a := range l.Accounts {
			if a.Hash == read.Account {
				accounts[i].Ticks = a.Ticks
			}
		}
	}
	h.must(noKeys(h.store.SaveRead(h.t.Context(), model.Read{Connection: connection, At: h.now, Accounts: accounts})))
}

func counted(hash string, balance model.Cents, entries ...model.Entry) model.AccountRead {
	return model.AccountRead{Account: hash, State: model.AccountOpen, Balance: model.Balance{Amount: balance}, Entries: entries}
}

func leftOut(hash string, entries ...model.Entry) model.AccountRead {
	return model.AccountRead{Account: hash, State: model.AccountOpen, Entries: entries}
}

func (h *home) setUp() {
	h.t.Helper()
	h.must(h.store.UpdateInstallation(h.t.Context(), func(i *model.Installation) { i.SetUp = true }))
}

// setBudget makes the one budget of the household a sum of 30 in this rhythm, from the beginning.
func (h *home) setBudget(r model.Rhythm) {
	h.t.Helper()
	h.must(h.store.ChangeBudgets(h.t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Amount: 3000, Currency: "EUR", Rhythm: r}}}}, nil
	}))
}

// oneAccount is a household with one account that counts, read now, and Alex's card 1111.
func oneAccount(t *testing.T, now string, balance model.Cents, entries ...model.Entry) (*home, int64) {
	t.Helper()
	h := newHome(t, now)
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main account", "IE29AIBK93115212345678"))
	h.count("main")
	h.read(conn, counted("main", balance, entries...))
	h.setUp()
	return h, conn
}

type ledgerFile struct {
	Now      time.Time
	Accounts []model.Account
	Entries  []model.Entry
	Traces   []model.Trace
}

// bankRows gives three months of invented entries in the shape the bank sends: Main counts, and the
// savings pocket is left out.
func bankRows(t *testing.T) ledgerFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "rules", "testdata", "first.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f ledgerFile
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// pocket gives back the pocket's own entries, of which the store keeps traces.
func (f ledgerFile) pocket() []model.Entry {
	var out []model.Entry
	for _, tr := range f.Traces {
		e := model.Entry{Account: tr.Account, Reference: tr.Reference, Status: model.StatusBooked, Credit: tr.Credit, Amount: tr.Amount,
			Currency: tr.Currency, Kind: model.EntryTransfer, BookingDate: tr.BookingDate, TransactionDate: tr.Day}
		if tr.Named == model.NamedOwner {
			e.Creditor = model.Party{Name: holder}
		}
		out = append(out, e)
	}
	return out
}

func withBankRows(t *testing.T) *home {
	t.Helper()
	h, _ := bankRowsAs(t, bankRows(t).Entries)
	return h
}

func bankRowsAs(t *testing.T, entries []model.Entry) (*home, int64) {
	t.Helper()
	f := bankRows(t)
	h := newHome(t, f.Now.UTC().Format(time.RFC3339))
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), f.Accounts...)
	h.count("main")
	h.read(conn, counted("main", f.Accounts[0].Amount, entries...), leftOut("savings", f.pocket()...))
	h.setUp()
	return h, conn
}

func (h *home) limit(p model.Person, l model.LookBack) {
	h.t.Helper()
	h.must(h.store.ChangePerson(h.t.Context(), p.ID, model.PersonChange{LookBack: &l}))
}

func (h *home) must(err error) {
	h.t.Helper()
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *home) period(p model.Person, ago int) model.PeriodPage {
	h.t.Helper()
	page, err := h.Period(h.t.Context(), p, ago)
	h.must(err)
	return page
}

func (h *home) purchases(p model.Person) model.PurchaseList {
	h.t.Helper()
	list, err := h.Purchases(h.t.Context(), p, "", "")
	h.must(err)
	return list
}

func (h *home) refused(since model.Date, err error) {
	h.t.Helper()
	var beyond *OutOfReachError
	if !errors.Is(err, model.ErrOutOfReach) || !errors.As(err, &beyond) || beyond.Since != since {
		h.t.Errorf("got %v, want a refusal that names %s", err, since)
	}
}

func moment(t *testing.T, at string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// bought is a card purchase at noon UTC.
func bought(day model.Date, card string, amount model.Cents) model.Entry {
	at, _ := time.Parse(time.DateOnly, string(day))
	return model.Entry{
		Account: "main", Reference: fmt.Sprintf("%08x-%s-%d", at.Add(12*time.Hour).Unix(), card, amount), Status: model.StatusBooked,
		Amount: amount, Currency: "EUR", Kind: model.EntryCard, BookingDate: day,
		Creditor: model.Party{Name: "Corner Grocer"}, Card: model.Card{Last4: card, Network: "visa"},
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// noKeys drops the new entries SaveRead names, for a test that needs only its error.
func noKeys(_ []model.EntryKey, err error) error { return err }
