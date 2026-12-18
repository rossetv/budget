package devbank

import (
	"embed"
	"encoding/json"
	"fmt"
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

// Ledger is what the bank knows at one moment. All of it is made up. Its methods give a changed copy.
type Ledger struct {
	at      time.Time
	main    []entry // newest first, as are the savings
	savings []entry
	balance model.Cents
	saved   model.Cents
	added   int
}

// Zone is where the made-up household lives.
var Zone = must(time.LoadLocation("Europe/Dublin"))

// First is the bank on Tuesday 4 May 2027 at 12:30, with thirteen weeks behind it. The budget
// arrives on Fridays and two payments are pending.
func First() Ledger {
	return Ledger{
		at:      time.Date(2027, time.May, 4, 12, 30, 0, 0, Zone),
		main:    unpack[[]entry]("main-first.json"),
		savings: unpack[[]entry]("savings.json"),
		balance: 563_13,
		saved:   5212_49,
	}
}

// Later is the same bank on Wednesday at 09:10: one pending payment is booked, the other is gone,
// and there are two new purchases.
func Later() Ledger {
	l := First()
	l.at = time.Date(2027, time.May, 5, 9, 10, 0, 0, Zone)
	l.main = unpack[[]entry]("main-later.json")
	l.balance = 568_33
	return l
}

// Until goes back to an earlier moment, with the balance of then.
func (l Ledger) Until(at time.Time) Ledger {
	undo := func(all []entry, balance *model.Cents) []entry {
		return slices.DeleteFunc(slices.Clone(all), func(e entry) bool {
			if !timeOf(e).After(at) {
				return false
			}
			*balance -= signed(e)
			return true
		})
	}
	l.at = at
	l.main, l.savings = undo(l.main, &l.balance), undo(l.savings, &l.saved)
	return l
}

// Without leaves out everything in a stretch of time. The balance stays, as if the account had
// opened with another one.
func (l Ledger) Without(from, to time.Time) Ledger {
	within := func(e entry) bool { t := timeOf(e); return !t.Before(from) && t.Before(to) }
	l.main = slices.DeleteFunc(slices.Clone(l.main), within)
	l.savings = slices.DeleteFunc(slices.Clone(l.savings), within)
	return l
}

// Again repeats the entry whose reference starts with ref at another moment, for another amount
// unless that is 0.
func (l Ledger) Again(ref string, at time.Time, amount model.Cents) Ledger {
	i := slices.IndexFunc(l.main, func(e entry) bool { return strings.HasPrefix(reference(e), ref) })
	if i < 0 {
		panic("no made-up entry starts with " + ref)
	}
	l.added++
	e := moved(l.main[i], at)
	e["entry_reference"] = fmt.Sprintf("%08x-0000-4000-8000-%012x", at.Unix(), l.added)
	if amount != 0 {
		e["transaction_amount"] = money(amount)
	}
	l.balance += signed(e)
	l.main = append(slices.Clone(l.main), e)
	slices.SortStableFunc(l.main, func(a, b entry) int { return timeOf(b).Compare(timeOf(a)) })
	return l
}

func (l Ledger) WithBalance(balance model.Cents) Ledger {
	l.balance = balance
	return l
}

// At moves everything by whole days, so that the bank's last day becomes the day of at. What
// happened on that day is drawn together where needed, so that none of it is still to come.
func (l Ledger) At(at time.Time) Ledger {
	at = at.In(Zone)
	last := model.DateOf(l.at)
	days := last.DaysTo(model.DateOf(at))
	was, is := sinceMidnight(l.at), sinceMidnight(at)
	move := func(all []entry) []entry {
		out := make([]entry, len(all))
		for i, e := range all {
			t := timeOf(e)
			if model.DateOf(t) == last && is < was {
				out[i] = moved(e, midnight(at).Add(time.Duration(float64(sinceMidnight(t))*float64(is)/float64(was))))
				// Just after midnight the bank's own rule would put the day's entries on the day before.
				out[i]["booking_date"] = string(model.DateOf(at))
				continue
			}
			out[i] = moved(e, t.AddDate(0, 0, days))
		}
		return out
	}
	l.main, l.savings, l.at = move(l.main), move(l.savings), at
	return l
}

// moved gives a copy of an entry at another moment. The bank books by the day in UTC.
func moved(e entry, at time.Time) entry {
	days := model.DateOf(timeOf(e)).DaysTo(model.DateOf(at.In(Zone)))
	out := make(entry, len(e))
	for k, v := range e {
		out[k] = v
	}
	out["entry_reference"] = fmt.Sprintf("%08x", at.Unix()) + reference(e)[8:]
	out["booking_date"] = string(model.DateOf(at.UTC()))
	if value, ok := e["value_date"].(string); ok {
		out["value_date"] = string(model.Date(value).AddDays(days))
	}
	return out
}

func reference(e entry) string { return e["entry_reference"].(string) }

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

func money(n model.Cents) map[string]any {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	return map[string]any{"currency": "EUR", "amount": fmt.Sprintf("%s%d.%02d", sign, n/100, n%100)}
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
