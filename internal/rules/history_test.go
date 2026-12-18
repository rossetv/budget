package rules

import (
	"fmt"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// history builds made-up entries the way the bank sends them: the time inside the reference, and the
// booking date counted in UTC.
type history struct {
	t   *testing.T
	loc *time.Location
	Stored
}

func newHistory(t *testing.T) *history {
	t.Helper()
	return &history{t: t, loc: zone(t, "Europe/Dublin"), Stored: Stored{
		Accounts: []model.Account{{Hash: "main", Holder: "Robin Example", IBAN: "IE29AIBK93115212345678"}},
	}}
}

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func (h *history) clock(at string) time.Time {
	h.t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04", at, h.loc)
	if err != nil {
		h.t.Fatal(err)
	}
	return v
}

func (h *history) add(at time.Time, e model.Entry) {
	e.Account, e.Currency = "main", "EUR"
	e.Reference = fmt.Sprintf("%08x-%04x", at.Unix(), len(h.Entries))
	e.BookingDate = model.DateOf(at.UTC())
	if e.Status == "" {
		e.Status = model.StatusBooked
	}
	h.Entries = append(h.Entries, e)
}

func (h *history) buy(at string, amount model.Cents) {
	h.add(h.clock(at), model.Entry{Code: "CARD_PAYMENT", Amount: amount, Creditor: model.Party{Name: "Corner Grocer"}, Card: model.Card{Last4: "1111"}})
}

// pocketIn brings money from one of the owner's pockets, and leaves the pocket's own side behind as a trace.
func (h *history) pocketIn(pocket, at string, amount model.Cents) {
	h.add(h.clock(at), model.Entry{Code: "TRANSFER", Credit: true, Amount: amount, Text: []string{"To EUR"}})
	e := h.Entries[len(h.Entries)-1]
	h.Traces = append(h.Traces, model.Trace{Account: pocket, Reference: e.Reference, Amount: amount, Currency: "EUR", BookingDate: e.BookingDate})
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

func (h *history) asOf(at string) *Budget { return New(h.Stored, h.loc, h.clock(at)) }

// budgets lists the top-up of every stored week, oldest first, with 0 for none.
func budgets(b *Budget) []model.Cents {
	var out []model.Cents
	for ago := b.Oldest(); ago >= 0; ago-- {
		amount := model.Cents(0)
		if w := b.Week(ago); w.TopUp != nil {
			amount = *w.TopUp
		}
		out = append(out, amount)
	}
	return out
}
