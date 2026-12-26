package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/devaccess"
	"github.com/rossetv/budget/internal/drop"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/store"
	"github.com/rossetv/budget/internal/view"
)

const team = "example.cloudflareaccess.com"

var (
	audiences = map[access.Part]string{
		access.Site: strings.Repeat("a", 64), access.Connect: strings.Repeat("b", 64), access.MCP: strings.Repeat("c", 64),
	}
	signIn *devaccess.Access
	direct http.RoundTripper // the transport from before the sign-in took the default's place
)

// The checker fetches the sign-in's keys through the default transport only.
func TestMain(m *testing.M) {
	var err error
	if signIn, err = devaccess.New(team, audiences); err != nil {
		panic(err)
	}
	direct, http.DefaultTransport = http.DefaultTransport, signIn
	os.Exit(m.Run())
}

// Wednesday 5 May 2027, in a week from Monday 3 May.
var noon = time.Date(2027, 5, 5, 11, 0, 0, 0, time.UTC)

const (
	canaryShop = "Canarywharf Antiques Zq7"
	rentIBAN   = "DE89370400440532013000"
)

// home is a household on a real store: Alex is the admin with cards 1111 and 3333, Sam a member who looks
// back one month and pays with card 2222. Its bank's access ends in three days, which only the admin hears.
type home struct {
	t         *testing.T
	store     *store.Store
	view      *view.View
	alex, sam model.Person
	log       *syncBuffer
	now       time.Time // the view's clock; set it before the first call
	url       string
	shut      atomic.Bool
}

func newHome(t *testing.T, extra ...model.Entry) *home {
	t.Helper()
	ctx := t.Context()
	s, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	h := &home{t: t, store: s, log: &syncBuffer{}, now: noon}
	h.view = view.New(s, func() time.Time { return h.now })

	h.alex, err = s.Claim(ctx, "alex@example.com")
	h.must(err)
	name := "Alex"
	h.must(s.ChangePerson(ctx, h.alex.ID, model.PersonChange{Name: &name}))
	h.sam, err = s.AddPerson(ctx, model.NewPerson{Name: "Sam", Email: "sam@example.com", LookBack: model.LookBackMonth, Last4: "2222"})
	h.must(err)
	h.must(s.UpdateInstallation(ctx, func(i *model.Installation) {
		i.Bank, i.SetUp = model.BankID{Country: "IE", Name: "Example Bank"}, true
	}))
	zone := "Europe/Dublin"
	h.must(s.ChangePerson(ctx, h.alex.ID, model.PersonChange{TimeZone: &zone}))
	h.must(s.ChangePerson(ctx, h.sam.ID, model.PersonChange{TimeZone: &zone}))

	main := model.Account{Hash: "main", UID: "uid-main", Holder: "Alex Sample", Name: "Main", Kind: model.AccountCurrent,
		IBAN: "GB33BUKB20201555555555", Currency: "EUR", State: model.AccountOpen}
	conn, err := s.SaveApproval(ctx, 0, model.BankID{Country: "IE", Name: "Example Bank"},
		model.Session{ID: "s-1", ValidUntil: noon.AddDate(0, 0, 3), Accounts: []model.Account{main}})
	h.must(err)
	h.must(s.Count(ctx, model.CountChoice{Accounts: []string{"main"}, Confirmed: []string{"main"}}, func(model.Ledger) model.Kept { return model.Kept{} }))
	l, err := s.Ledger(ctx)
	h.must(err)
	rent := bought("2027-05-02", "", 85000)
	rent.Kind, rent.Card, rent.Creditor = model.EntryTransfer, model.Card{}, model.Party{Name: "Sample Lettings", IBAN: rentIBAN}
	h.must(noKeys(s.SaveRead(ctx, model.Read{Connection: conn, At: noon.Add(-8 * time.Minute), Accounts: []model.AccountRead{{
		Account: "main", Ticks: l.Accounts[0].Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 50000},
		Entries: append([]model.Entry{
			shop(bought("2027-05-04", "1111", 98765), canaryShop),
			shop(bought("2027-05-04", "3333", 4210), "Harbour Bakery"),
			shop(bought("2027-05-03", "2222", 1999), "Corner Grocer"),
			rent,
			shop(bought("2026-12-10", "1111", 3000), "Winter Market"),
		}, extra...),
	}}})))
	h.must(s.ChangeBudgets(ctx, func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Amount: 30000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}}}, nil
	}))

	log := slog.New(slog.NewTextHandler(h.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	srv := httptest.NewServer(New(h.view, h.find, Changes{Store: h.store, Links: drop.New(drop.Address{Site: "https://budget.example.test"}, Reach(h.view, s.People), s, log)}, access.New(team, audiences), log))
	t.Cleanup(srv.Close)
	h.url = srv.URL
	return h
}

// find answers for Alex from memory once the store is shut, so a call can get past the sign-in and meet the failure.
func (h *home) find(ctx context.Context, email string) (model.Person, error) {
	if h.shut.Load() && email == h.alex.Email {
		return h.alex, nil
	}
	return h.store.PersonByEmail(ctx, email)
}

func (h *home) must(err error) {
	h.t.Helper()
	if err != nil {
		h.t.Fatal(err)
	}
}

// bought is a booked card purchase at noon UTC, whose reference holds that time.
func bought(day model.Date, last4 string, amount model.Cents) model.Entry {
	at, _ := time.Parse(time.DateOnly, string(day))
	return model.Entry{
		Account: "main", Reference: fmt.Sprintf("%08x-%s-%d", at.Add(12*time.Hour).Unix(), last4, amount), Status: model.StatusBooked,
		Amount: amount, Currency: "EUR", Kind: model.EntryCard, BookingDate: day,
		Creditor: model.Party{Name: "Corner Grocer"}, Card: model.Card{Last4: last4, Network: "visa"},
	}
}

func shop(e model.Entry, name string) model.Entry {
	e.Creditor.Name = name
	return e
}

// proved puts a proof on every request it carries.
type proved struct{ proof string }

func (p proved) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if p.proof != "" {
		r.Header.Set(access.Header, p.proof)
	}
	return direct.RoundTrip(r)
}

func proof(t *testing.T, email string, part access.Part) string {
	t.Helper()
	p, err := signIn.Proof(email, part)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// claude connects as Claude does, signed in as one person.
func (h *home) claude(email string) *sdk.ClientSession {
	h.t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	transport := &sdk.StreamableClientTransport{Endpoint: h.url,
		HTTPClient: &http.Client{Transport: proved{proof(h.t, email, access.MCP)}}}
	cs, err := client.Connect(h.t.Context(), transport, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// call gives the sentence, and the JSON decoded into out. failed says the answer was a refusal.
func call(t *testing.T, cs *sdk.ClientSession, tool string, args map[string]any, out any) (said string, failed bool) {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	if len(res.Content) < 2 {
		t.Fatalf("%s gave %d parts, want a sentence and the JSON", tool, len(res.Content))
	}
	data := res.Content[1].(*sdk.TextContent).Text
	if err := json.Unmarshal([]byte(data), out); err != nil {
		t.Fatalf("%s: %v in %s", tool, err, data)
	}
	return res.Content[0].(*sdk.TextContent).Text, res.IsError
}

type refusal struct {
	Error problem `json:"error"`
}

// syncBuffer takes the log of requests served at the same time.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
