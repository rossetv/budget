package devbank

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// EveryKind adds to the current account one of each kind of entry that is not a plain purchase, over
// the ledger's day and the two before it: a repayment of a credit card in the holder's own name, a card check
// of nothing, a currency exchange, a move to a pocket, a cancelled and a declined card payment, interest,
// a card refund, money in from a person, and a booking in another currency. They are made for the
// ledger's moment, so they move with it, and they leave the balance as it is.
func (l Ledger) EveryKind() Ledger {
	l.accounts = slices.Clone(l.accounts)
	main := &l.accounts[0]
	main.made = append(slices.Clone(main.made), everyKind)
	return l
}

// everyKind makes the entries of EveryKind. Those of the day itself fall just before at.
func everyKind(at time.Time) []entry {
	type kind struct {
		back    int // days back; 0 is the day of at
		credit  bool
		amount  model.Cents
		code    string
		status  string
		extra   entry
		counter string // the other side's name
	}
	card := []map[string]any{{"identification": Cards[0], "scheme_name": "CPAN", "issuer": "MASTERCARD"}}
	kinds := []kind{
		{back: 0, amount: 612_35, code: "TRANSFER", counter: "Alex Robin Sample", extra: entry{
			"creditor_account":       map[string]any{"iban": "GB82WEST12345698765432", "other": nil},
			"remittance_information": []string{"Credit card repayment"},
		}},
		{back: 0, amount: 0, code: "CARD_PAYMENT", counter: "Amazon", extra: entry{
			"debtor_account_additional_identification": card,
			"remittance_information":                   []string{"Amazon"},
		}},
		{back: 0, amount: 150_00, code: "TRANSFER", extra: entry{"remittance_information": []string{"To EUR Savings"}}},
		{back: 0, amount: 42_00, code: "CARD_PAYMENT", status: "RJCT", counter: "Harbour Cafe", extra: entry{
			"debtor_account_additional_identification": card,
			"remittance_information":                   []string{"Harbour Cafe"},
		}},
		{back: 1, amount: 66_00, code: "EXCHANGE", extra: entry{
			"remittance_information": []string{"Exchanged to USD"},
			"exchange_rate": map[string]any{
				"unit_currency": "EUR", "exchange_rate": "1.0812", "rate_type": nil, "contract_identification": nil,
				"instructed_amount": money(66_00, "EUR"),
			},
		}},
		{back: 1, amount: 18_50, code: "CARD_PAYMENT", status: "CNCL", counter: "Lantern Books", extra: entry{
			"debtor_account_additional_identification": card,
			"remittance_information":                   []string{"Lantern Books"},
		}},
		{back: 1, credit: true, amount: 10_99, code: "CARD_REFUND", counter: "Roadside Fuel", extra: entry{
			"debtor_account_additional_identification": card,
			"remittance_information":                   []string{"Refund from Roadside Fuel"},
		}},
		{back: 2, credit: true, amount: 42, code: "INTEREST", counter: "Interest", extra: entry{
			"remittance_information": []string{"Interest"},
		}},
		{back: 2, credit: true, amount: 400_00, code: "TRANSFER", counter: "Sam Quill", extra: entry{
			"debtor_account":         map[string]any{"iban": "NL91ABNA0417164300", "other": nil},
			"remittance_information": []string{"Gift from Sam Quill"},
		}},
		{back: 2, amount: 24_99, code: "CARD_PAYMENT", counter: "Quiet Corner Bakery", extra: entry{
			"debtor_account_additional_identification": card,
			"remittance_information":                   []string{"Quiet Corner Bakery"},
			"transaction_amount":                       money(27_30, "USD"),
		}},
	}
	var out []entry
	for i, k := range kinds {
		t := at.Add(-time.Duration(i+1) * 7 * time.Minute)
		if k.back > 0 {
			y, m, d := at.Date()
			t = time.Date(y, m, d-k.back, 8+i, 15, 0, 0, Zone)
		}
		day := string(model.DateOf(t.UTC()))
		status := cmp.Or(k.status, model.StatusBooked)
		e := entry{
			"entry_reference":        fmt.Sprintf("%08x-6576-4000-8000-%012x", t.Unix(), i),
			"transaction_amount":     money(k.amount, "EUR"),
			"bank_transaction_code":  code(k.code, nil),
			"credit_debit_indicator": "DBIT",
			"status":                 status,
			"booking_date":           day,
			"value_date":             day,
			"creditor":               party(""),
			"debtor":                 party(""),
		}
		if status != model.StatusBooked {
			e["value_date"] = nil
		}
		side := "creditor"
		if k.credit {
			e["credit_debit_indicator"], side = "CRDT", "debtor"
		}
		if k.counter != "" {
			e[side] = party(k.counter)
		}
		if strings.HasPrefix(k.code, "CARD_P") || k.code == "CARD_REFUND" {
			e["debtor"] = party("ALEX ROBIN SAMPLE")
			if k.credit {
				e["creditor"] = party("")
			}
		}
		for key, v := range k.extra {
			e[key] = v
		}
		out = append(out, line(e))
	}
	return out
}

// BudgetDue holds back the top-up of the week the ledger is in, so that the budget is due on the
// ledger's own day. The top-ups of the earlier weeks move to the weekday of that day, as the made-up
// household's budget comes on Fridays, four days before Tuesday 4 May. Whatever day At then
// gives the ledger is the day the top-up is due: a state starts on that day, with -day, and the page
// has to say that the budget is due today.
func (l Ledger) BudgetDue() Ledger { return l.holdBack(4, 0) }

// BudgetLate is BudgetDue a day on: the top-ups come on the weekday before the ledger's own, and the one
// of the week the ledger is in, due yesterday, has not come.
func (l Ledger) BudgetLate() Ledger { return l.holdBack(3, 1) }

// holdBack moves the top-ups later by whole days and leaves out those that then fall on or after the
// day due, which is the ledger's day less late days.
func (l Ledger) holdBack(days, late int) Ledger {
	moves := l.topUps()
	today := model.DateOf(l.at)
	due := today.AddDays(-late)
	l.accounts = slices.Clone(l.accounts)
	for i := range l.accounts {
		b := &l.accounts[i]
		kept := make([]entry, 0, len(b.entries))
		for _, e := range b.entries {
			if !moves[reference(e)] {
				kept = append(kept, e)
				continue
			}
			e = moved(e, timeOf(e).AddDate(0, 0, days))
			if model.DateOf(timeOf(e)) >= due {
				b.balance -= signed(e)
				continue
			}
			kept = append(kept, e)
		}
		slices.SortStableFunc(kept, func(a, b entry) int { return timeOf(b).Compare(timeOf(a)) })
		b.entries = kept
	}
	return l
}
