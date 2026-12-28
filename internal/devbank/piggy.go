package devbank

import (
	"fmt"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// Spend is one purchase of a Week, so many days before the ledger's own. A Spend below 0 is money the
// shop gave back.
type Spend struct {
	Back   int
	Shop   string
	Code   string // the merchant's category code
	Amount model.Cents
	Debit  bool // a direct debit, else it is paid by card
}

// Week is a household that gets so much a week from the pocket, on a weekday that follows the ledger's
// own day, so that the same figures come on whatever day it is.
type Week struct {
	Budget  model.Cents
	Day     int         // which day of its week the ledger's own day is, from 1 to 7
	Late    int         // how many days after it was due this week's top-up comes; less than Day
	Balance model.Cents // of the current account, after everything here
	Spends  []Spend
}

// Budgeted is Example Bank at a moment with thirteen weeks of top-ups and these purchases. Those of the
// day itself fall before the moment, and Until takes them away again, with the top-up if it came that day.
func Budgeted(at time.Time, w Week) Ledger {
	at = at.In(Zone)
	y, m, d := at.Date()
	moment := func(back, hour, n int) time.Time {
		t := time.Date(y, m, d-back, hour, n, 0, 0, Zone)
		if t.After(at) {
			t = midnight(at).Add(time.Duration(n) * time.Second)
		}
		return t
	}

	var main, pocket []entry
	for k := range 13 {
		back := w.Day - 1 + 7*k
		if k == 0 {
			back -= w.Late
		}
		t := moment(back, 6, k)
		day := string(model.DateOf(t))
		for _, side := range []struct {
			to   *[]entry
			way  string
			text string
		}{{&main, "CRDT", "Budget of " + day}, {&pocket, "DBIT", "Weekly budget"}} {
			*side.to = append(*side.to, line(entry{
				"entry_reference":        fmt.Sprintf("%08x-7069-4000-8000-%012x", t.Unix(), k),
				"transaction_amount":     money(w.Budget, "EUR"),
				"creditor":               party(""),
				"debtor":                 party(""),
				"bank_transaction_code":  code("TRANSFER", nil),
				"credit_debit_indicator": side.way,
				"status":                 model.StatusBooked,
				"booking_date":           day,
				"value_date":             day,
				"remittance_information": []string{side.text},
			}))
		}
	}

	payments := make([]payment, len(w.Spends))
	for i, s := range w.Spends {
		payments[i] = payment{at: moment(s.Back, 10, i), name: s.Shop, mcc: s.Code, amount: max(s.Amount, -s.Amount)}
		if !s.Debit {
			payments[i].card = AlexCard
		}
	}
	bought := entries(payments, "7370")
	for i, s := range w.Spends {
		if s.Amount < 0 {
			e := bought[i]
			e["credit_debit_indicator"] = "CRDT"
			e["bank_transaction_code"] = code("CARD_REFUND", nil)
			e["creditor"], e["debtor"] = party(""), party(s.Shop)
		}
	}
	main = append(main, bought...)
	slices.SortStableFunc(main, func(a, b entry) int { return timeOf(b).Compare(timeOf(a)) })

	about := unpack[map[string][]entry]("accounts.json")[Example]
	return Ledger{bank: Example, at: at, accounts: []book{
		{about: named(about[0], Main), entries: main, balance: w.Balance},
		{about: named(about[1], Pocket), entries: pocket, balance: 5212_49},
	}}
}
