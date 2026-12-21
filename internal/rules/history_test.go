package rules

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// history builds made-up entries the way a bank sends them: the time inside the reference, and the booking date
// counted in UTC. Main counts; the two pockets are left out, so only their traces are known.
type history struct {
	t   *testing.T
	loc *time.Location
	model.Ledger
	// unread is the day the bank was last read, at noon, while it is not read any more.
	unread model.Date
}

const ownIBAN = "IE29AIBK93115212345678"

func newHistory(t *testing.T) *history {
	t.Helper()
	read := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	return &history{t: t, loc: zone(t, "Europe/Dublin"), Ledger: model.Ledger{
		Installation: model.Installation{SetUp: true},
		Accounts: []model.Account{
			{Hash: "main", Connection: 1, Holder: "Alex Example", Name: "Main", IBAN: ownIBAN, Currency: "EUR", State: model.AccountOpen, Counts: true, LastRead: read, BalanceRead: read},
			{Hash: "savings", Connection: 1, Holder: "Alex Example", Name: "Sample Savings", OtherID: "S-1", Currency: "EUR", State: model.AccountOpen},
			{Hash: "holidays", Connection: 1, Holder: "Alex Example", Name: "Holidays", OtherID: "S-2", Currency: "EUR", State: model.AccountOpen},
		},
		Budgets: []model.BudgetItem{{Budget: model.Budget{Matched: true}}},
	}}
}

func (h *history) clock(at string) time.Time {
	h.t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04", at, h.loc)
	if err != nil {
		h.t.Fatal(err)
	}
	return v
}

func (h *history) add(at time.Time, e model.Entry) model.Entry {
	if e.Account == "" {
		e.Account = "main"
	}
	if e.Currency == "" {
		e.Currency = "EUR"
	}
	e.Reference = fmt.Sprintf("%08x-%04x", at.Unix(), len(h.Entries))
	e.Key = e.Reference
	e.BookingDate = model.DateOf(at.UTC())
	if e.Status == "" {
		e.Status = model.StatusBooked
	}
	h.Entries = append(h.Entries, e)
	return e
}

func (h *history) buy(at string, amount model.Cents) {
	h.add(h.clock(at), model.Entry{Kind: model.EntryCard, Amount: amount, Creditor: model.Party{Name: "Corner Grocer"}, Card: model.Card{Last4: "1111"}})
}

// pocketIn brings money from a pocket, and leaves the pocket's own side behind as a trace.
func (h *history) pocketIn(pocket, at string, amount model.Cents) {
	e := h.add(h.clock(at), model.Entry{Kind: model.EntryTransfer, Credit: true, Amount: amount, Text: []string{"To EUR"}})
	h.Traces = append(h.Traces, model.Trace{Account: pocket, Key: "t-" + e.Key, Amount: amount, Currency: "EUR", BookingDate: e.BookingDate, Day: e.Day()})
}

// paid brings money from someone outside, such as an employer.
func (h *history) paid(from, at string, amount model.Cents) {
	h.add(h.clock(at), model.Entry{Kind: model.EntryTransfer, Credit: true, Amount: amount, Debtor: model.Party{Name: from, IBAN: "DE89370400440532013000"}})
}

// weekly repeats a transfer from the savings pocket, skipping the weeks whose amount is 0.
func (h *history) weekly(first model.Date, clock string, amounts ...model.Cents) {
	h.weeklyFrom("savings", first, clock, amounts...)
}

func (h *history) weeklyFrom(pocket string, first model.Date, clock string, amounts ...model.Cents) {
	for i, amount := range amounts {
		if amount > 0 {
			h.pocketIn(pocket, string(first.AddDays(7*i))+" "+clock, amount)
		}
	}
}

func (h *history) balance(amount model.Cents) { h.Accounts[0].Amount = amount }

func (h *history) asOf(at string) *Rules {
	l := h.Ledger
	l.Accounts = slices.Clone(l.Accounts)
	l.Accounts[0].LastRead = h.clock(at)
	if h.unread != "" {
		l.Accounts[0].LastRead = h.clock(string(h.unread) + " 12:00")
		l.Entries = slices.DeleteFunc(slices.Clone(l.Entries), func(e model.Entry) bool { return e.Day() > h.unread })
		l.Traces = slices.DeleteFunc(slices.Clone(l.Traces), func(t model.Trace) bool { return t.Day > h.unread })
	}
	return New(l, h.clock(at))
}

// budgets lists the budget of every stored period, oldest first, with 0 for none.
func budgets(r *Rules) []model.Cents {
	var out []model.Cents
	for ago := r.Oldest(); ago >= 0; ago-- {
		amount := model.Cents(0)
		if p := r.Period(ago); p.Budget != nil {
			amount = *p.Budget
		}
		out = append(out, amount)
	}
	return out
}

// firsts lists the first day of every stored period, oldest first.
func firsts(r *Rules) []model.Date {
	var out []model.Date
	for ago := r.Oldest(); ago >= 0; ago-- {
		out = append(out, r.Period(ago).First)
	}
	return out
}

// countedRows lists what counts as spending or money back, which is what the list held before every row was in it.
func countedRows(r *Rules) []model.Spending {
	return slices.DeleteFunc(slices.Clone(r.Spending()), func(s model.Spending) bool { return s.Excluded || s.As == model.FlowIncome })
}
