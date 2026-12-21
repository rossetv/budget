package devbank

import (
	"embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

//go:embed data
var packed embed.FS

// entry is one line of an account, as the bank sends it.
type entry = map[string]any

// The accounts, by the name each bank gives it for good (Account.Hash).
const (
	Main     = "ZXhhbXBsZS1iYW5rL21haW4="     // Example Bank's current account, which the cards spend from
	Pocket   = "ZXhhbXBsZS1iYW5rL3BvY2tldA==" // Example Bank's pocket, which tops the current account up
	Everyday = "c2FtcGxlLXNhdmluZ3Mvb25l"     // the one account at Sample Savings
)

// Ledger is what one bank knows at one moment. All of it is made up. Its methods give a changed copy.
type Ledger struct {
	bank     string
	at       time.Time
	booked   bool // the bank gives no available balance, only the booked one
	accounts []book
	added    int
}

// book is one account.
type book struct {
	about   entry   // as a session describes it, without its uid
	entries []entry // newest first; they move with the ledger
	// made are made for the ledger's moment, so that a day of the month stays that day wherever it moves.
	// They leave the balance as it is.
	made    []func(at time.Time) []entry
	balance model.Cents
}

// Zone is where the made-up household lives.
var Zone = must(time.LoadLocation("Europe/Dublin"))

// begins is the moment every ledger starts at: Tuesday 4 May 2027 at 12:30.
var begins = time.Date(2027, time.May, 4, 12, 30, 0, 0, Zone)

// First is Example Bank on Tuesday 4 May 2027 at 12:30, with thirteen weeks behind it. The budget comes
// from the pocket on Fridays, pay from outside on the 25th of the last three months, and two payments
// are pending.
func First() Ledger {
	about := unpack[map[string][]entry]("accounts.json")[Example]
	return Ledger{bank: Example, at: begins, accounts: []book{
		{about: named(about[0], Main), entries: unpack[[]entry]("main-first.json"), made: []func(time.Time) []entry{pay}, balance: 563_13},
		{about: named(about[1], Pocket), entries: unpack[[]entry]("savings.json"), balance: 5212_49},
	}}
}

// Later is the same bank on Wednesday at 09:10: one pending payment is booked, the other is gone,
// and there are two new purchases.
func Later() Ledger {
	l := First()
	l.at = time.Date(2027, time.May, 5, 9, 10, 0, 0, Zone)
	l.accounts[0].entries = unpack[[]entry]("main-later.json")
	l.accounts[0].balance = 568_33
	return l
}

func named(about entry, hash string) entry {
	about = maps.Clone(about)
	about["identification_hash"] = hash
	return about
}

// Until goes back to an earlier moment, with the balance of then.
func (l Ledger) Until(at time.Time) Ledger {
	l.at = at
	l.change(func(b *book) {
		b.entries = slices.DeleteFunc(slices.Clone(b.entries), func(e entry) bool {
			if !timeOf(e).After(at) {
				return false
			}
			b.balance -= signed(e)
			return true
		})
	})
	return l
}

// Without leaves out everything in a stretch of time. The balance stays, as if the account had
// opened with another one.
func (l Ledger) Without(from, to time.Time) Ledger {
	within := func(e entry) bool { t := timeOf(e); return !t.Before(from) && t.Before(to) }
	l.change(func(b *book) { b.entries = slices.DeleteFunc(slices.Clone(b.entries), within) })
	return l
}

// Again repeats the entry of the first account whose reference starts with ref at another moment, for
// another amount unless that is 0.
func (l Ledger) Again(ref string, at time.Time, amount model.Cents) Ledger {
	l.accounts = slices.Clone(l.accounts)
	main := &l.accounts[0]
	i := slices.IndexFunc(main.entries, func(e entry) bool { return strings.HasPrefix(reference(e), ref) })
	if i < 0 {
		panic("no made-up entry starts with " + ref)
	}
	l.added++
	e := moved(main.entries[i], at)
	e["entry_reference"] = fmt.Sprintf("%08x-0000-4000-8000-%012x", at.Unix(), l.added)
	if amount != 0 {
		e["transaction_amount"] = money(amount, l.currency())
	}
	main.balance += signed(e)
	main.entries = append(slices.Clone(main.entries), e)
	slices.SortStableFunc(main.entries, func(a, b entry) int { return timeOf(b).Compare(timeOf(a)) })
	return l
}

// WithBalance sets the balance of the first account.
func (l Ledger) WithBalance(balance model.Cents) Ledger {
	l.accounts = slices.Clone(l.accounts)
	l.accounts[0].balance = balance
	return l
}

// Daily has the pocket send this every morning in place of every move from the pocket to the
// current account.
func (l Ledger) Daily(amount model.Cents) Ledger {
	l = l.NoTopUps()
	l.accounts = slices.Clone(l.accounts)
	for i, credit := range []bool{true, false} {
		l.accounts[i].made = append(slices.Clone(l.accounts[i].made), func(at time.Time) []entry {
			return mornings(at, amount, credit)
		})
	}
	return l
}

// NoTopUps leaves out every move from the pocket to the current account, on both sides.
func (l Ledger) NoTopUps() Ledger {
	moves := l.topUps()
	l.change(func(b *book) {
		b.entries = slices.DeleteFunc(slices.Clone(b.entries), func(e entry) bool { return moves[reference(e)] })
	})
	return l
}

// topUps gives the references of the moves from the pocket to the current account, which both share.
func (l Ledger) topUps() map[string]bool {
	in := map[string]bool{}
	for _, e := range l.accounts[0].entries {
		if e["credit_debit_indicator"] == "CRDT" {
			in[reference(e)] = true
		}
	}
	moves := map[string]bool{}
	for _, e := range l.accounts[1].entries {
		if e["credit_debit_indicator"] == "DBIT" && in[reference(e)] {
			moves[reference(e)] = true
		}
	}
	return moves
}

// At moves everything by whole days, so that the bank's last day becomes the day of at. What
// happened on that day is drawn together where needed, so that none of it is still to come.
func (l Ledger) At(at time.Time) Ledger {
	at = at.In(Zone)
	last := model.DateOf(l.at)
	days := last.DaysTo(model.DateOf(at))
	was, is := sinceMidnight(l.at), sinceMidnight(at)
	l.change(func(b *book) {
		out := make([]entry, len(b.entries))
		for i, e := range b.entries {
			t := timeOf(e)
			if model.DateOf(t) == last && is < was {
				out[i] = moved(e, midnight(at).Add(time.Duration(float64(sinceMidnight(t))*float64(is)/float64(was))))
				// Just after midnight the bank's own rule would put the day's entries on the day before.
				out[i]["booking_date"] = string(model.DateOf(at))
				continue
			}
			out[i] = moved(e, t.AddDate(0, 0, days))
		}
		b.entries = out
	})
	l.at = at
	return l
}

// Accounts gives the accounts' lasting names, as the bank lists them.
func (l Ledger) Accounts() []string {
	var hashes []string
	for _, b := range l.accounts {
		hashes = append(hashes, b.about["identification_hash"].(string))
	}
	return hashes
}

func (l *Ledger) change(do func(*book)) {
	l.accounts = slices.Clone(l.accounts)
	for i := range l.accounts {
		do(&l.accounts[i])
	}
}

func (l Ledger) currency() string { return l.accounts[0].about["currency"].(string) }

// place gives where the account is in the ledger, or -1.
func (l Ledger) place(hash string) int { return slices.Index(l.Accounts(), hash) }

// lines gives everything the account holds at the ledger's moment, newest first.
func (l Ledger) lines(place int) []entry {
	b := l.accounts[place]
	all := slices.Clone(b.entries)
	for _, made := range b.made {
		all = append(all, made(l.at)...)
	}
	slices.SortStableFunc(all, func(a, b entry) int { return strings.Compare(filed(b), filed(a)) })
	return all
}

// filed is the day the bank files an entry under, or "" for one it gives every time.
func filed(e entry) string {
	for _, key := range []string{"booking_date", "value_date"} {
		if day, ok := e[key].(string); ok {
			return day
		}
	}
	return ""
}

// moved gives a copy of an entry at another moment. The bank books by the day in UTC.
func moved(e entry, at time.Time) entry {
	days := model.DateOf(timeOf(e)).DaysTo(model.DateOf(at.In(Zone)))
	out := maps.Clone(e)
	out["entry_reference"] = fmt.Sprintf("%08x", at.Unix()) + reference(e)[8:]
	out["booking_date"] = string(model.DateOf(at.UTC()))
	if value, ok := e["value_date"].(string); ok {
		out["value_date"] = string(model.Date(value).AddDays(days))
	}
	return out
}

// pay is a monthly payment from an employer on the 25th of the three months before the moment.
func pay(at time.Time) []entry {
	var out []entry
	y, m, _ := at.Date()
	for back := 0; len(out) < 3; back++ {
		t := time.Date(y, m-time.Month(back), 25, 9, 0, 0, 0, Zone)
		if !t.Before(at) {
			continue
		}
		day := string(model.DateOf(t.UTC()))
		out = append(out, line(entry{
			"entry_reference":        fmt.Sprintf("%08x-7061-4000-8000-%012x", t.Unix(), back),
			"transaction_amount":     money(1750_00, "EUR"),
			"debtor":                 party("Lakeside Studio Ltd"),
			"debtor_account":         map[string]any{"iban": "NL91ABNA0417164300", "other": nil},
			"creditor":               party("Alex Robin Sample"),
			"creditor_account":       map[string]any{"iban": "IE29AIBK93115212345678", "other": nil},
			"bank_transaction_code":  code("TRANSFER", nil),
			"credit_debit_indicator": "CRDT",
			"status":                 model.StatusBooked,
			"booking_date":           day,
			"value_date":             day,
			"transaction_date":       nil,
			"remittance_information": []string{"Payment from Lakeside Studio Ltd"},
		}))
	}
	return out
}

// mornings is a move of amount from the pocket at 06:00 on each of the 91 days up to the moment, as
// the current account (credit) or the pocket sees it.
func mornings(at time.Time, amount model.Cents, credit bool) []entry {
	var out []entry
	y, m, d := at.Date()
	for back := range 91 {
		t := time.Date(y, m, d-back, 6, 0, 0, 0, Zone)
		if t.After(at) {
			continue
		}
		day := string(model.DateOf(t.UTC()))
		e := line(entry{
			"entry_reference":        fmt.Sprintf("%08x-6461-4000-8000-%012x", t.Unix(), back),
			"transaction_amount":     money(amount, "EUR"),
			"creditor":               party(""),
			"debtor":                 party(""),
			"bank_transaction_code":  code("TRANSFER", nil),
			"credit_debit_indicator": "DBIT",
			"status":                 model.StatusBooked,
			"booking_date":           day,
			"value_date":             day,
			"transaction_date":       nil,
			"remittance_information": []string{"To EUR"},
		})
		if credit {
			e["credit_debit_indicator"] = "CRDT"
		}
		out = append(out, e)
	}
	return out
}

// line gives an entry every field the bank sends, null where it has none.
func line(e entry) entry {
	for _, key := range fields {
		if _, ok := e[key]; !ok {
			e[key] = nil
		}
	}
	return e
}

var fields = []string{
	"entry_reference", "merchant_category_code", "transaction_amount", "creditor", "creditor_account",
	"creditor_agent", "debtor", "debtor_account", "debtor_agent", "bank_transaction_code",
	"credit_debit_indicator", "status", "booking_date", "value_date", "transaction_date",
	"balance_after_transaction", "reference_number", "reference_number_schema", "remittance_information",
	"debtor_account_additional_identification", "creditor_account_additional_identification",
	"exchange_rate", "note", "transaction_id",
}

func party(name string) map[string]any {
	var n any
	if name != "" {
		n = name
	}
	return map[string]any{"name": n, "postal_address": nil, "organisation_id": nil, "private_id": nil, "contact_details": nil}
}

func code(c string, sub any) map[string]any {
	return map[string]any{"description": nil, "code": c, "sub_code": sub}
}

func reference(e entry) string { s, _ := e["entry_reference"].(string); return s }

// timeOf reads the time at the start of a reference, as the app does.
func timeOf(e entry) time.Time {
	return time.Unix(must(strconv.ParseInt(reference(e)[:8], 16, 64)), 0).In(Zone)
}

func signed(e entry) model.Cents {
	amount := e["transaction_amount"].(map[string]any)["amount"].(string)
	n := model.Cents(must(strconv.ParseInt(strings.Replace(amount, ".", "", 1), 10, 64)))
	if e["credit_debit_indicator"] == "DBIT" {
		return -n
	}
	return n
}

// money writes an amount with as many decimals as its currency has.
func money(n model.Cents, currency string) map[string]any {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	digits := strconv.FormatInt(int64(n), 10)
	if d := model.CurrencyOf(currency).Decimals; d > 0 {
		digits = strings.Repeat("0", max(0, d+1-len(digits))) + digits
		digits = digits[:len(digits)-d] + "." + digits[len(digits)-d:]
	}
	return map[string]any{"currency": currency, "amount": sign + digits}
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func sinceMidnight(t time.Time) time.Duration { return t.Sub(midnight(t)) }

func unpack[T any](name string) (v T) {
	raw := must(packed.ReadFile("data/" + name))
	if err := json.Unmarshal(raw, &v); err != nil {
		panic(err)
	}
	return v
}

// must is for what is packed into the program, which cannot fail once its tests pass.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
