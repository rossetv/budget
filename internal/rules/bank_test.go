package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// testdata holds three months of invented entries in the shape the bank sends, read twice a day apart. The tables
// beside them were worked out by a program that shares nothing with this package.
type bankRead struct {
	model.Ledger
	Now     time.Time
	Balance model.Cents
}

func loadRead(t *testing.T, name string) bankRead {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var r bankRead
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	// The bank's reference is the key it is stored under.
	for i := range r.Entries {
		r.Entries[i].Key = r.Entries[i].Reference
	}
	for i := range r.Traces {
		r.Traces[i].Key = r.Traces[i].Reference
	}
	r.Installation = model.Installation{SetUp: true}
	r.Budgets = []model.BudgetItem{{Budget: model.Budget{Matched: true}}}
	r.Now = r.Now.In(zone(t, "Europe/Dublin"))
	return r
}

// loadReads gives what is stored after the first read and after the second, which replaces what was not booked.
func loadReads(t *testing.T) (first, later bankRead) {
	t.Helper()
	first, later = loadRead(t, "first.json"), loadRead(t, "later.json")
	for _, e := range first.Entries {
		if e.Status == model.StatusBooked {
			later.Entries = append(later.Entries, e)
		}
	}
	later.Traces = first.Traces
	later.Accounts = slices.Clone(first.Accounts)
	later.Accounts[0].Amount = later.Balance
	return first, later
}

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func table(t *testing.T, name string) [][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n")[1:] {
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows
}

func cents(t *testing.T, s string) model.Cents {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return model.Cents(n)
}

func TestEveryBankEntryIsListedOrLeftOutAsItShould(t *testing.T) {
	first, later := loadReads(t)
	ways := map[string]model.WayKind{
		"card": model.WayCard, "cash withdrawal": model.WayCard, "direct debit": model.WayDebit, "bank transfer": model.WayTransfer,
		"fee": model.WayOther, "bought in the bank app": model.WayOther, "refund": model.WayOther,
	}
	kinds := map[string]model.Kind{"own move": model.KindMove, "top-up": model.KindPlain, "exchange": model.KindExchange, "card check": model.KindCheck}
	for _, read := range []struct {
		name string
		bankRead
		not string
	}{{"first", first, "only in the later read"}, {"later", later, "gone a day later"}} {
		got := map[string]model.Spending{}
		for _, s := range NewWith(read.Ledger, read.Now, nil).Spending() {
			got[s.Reference[:13]] = s
		}
		for _, row := range table(t, "entries.tsv") {
			ref, clock, amount, what, card, notes := row[0], row[1], cents(t, row[2]), row[3], row[4], row[5]
			s, listed := got[ref]
			delete(got, ref)
			way, spend := ways[what]
			want := !strings.Contains(notes, read.not)
			if listed != want {
				t.Errorf("%s: %s %s: listed is %v", read.name, ref, what, listed)
			}
			if !listed {
				continue
			}
			wantWay := s.Way
			if spend {
				wantWay = model.Way{Kind: way}
				if card != "-" {
					wantWay = model.Way{Kind: model.WayCard, Last4: card}
				}
			}
			topUp := what == "top-up"
			if s.Kind != kinds[what] || s.Excluded != (s.Kind != model.KindPlain) || s.TopUp != topUp ||
				topUp && (s.As != model.FlowIncome || s.Locked != model.LockedTopUp) {
				t.Errorf("%s: %s %s: kind %q, excluded %v, top-up %v", read.name, ref, what, s.Kind, s.Excluded, s.TopUp)
			}
			at := "-"
			if !s.At.IsZero() {
				at = s.At.Format("15:04")
			}
			if s.Cost != -amount || s.Way != wantWay || at != clock {
				t.Errorf("%s: %s %s: got %d %v at %s, want %v", read.name, ref, what, s.Cost, s.Way, at, row)
			}
		}
		for ref := range got {
			t.Errorf("%s: %s is listed and should not be", read.name, ref)
		}
	}
}

func TestEveryBankWeekHasItsBudgetAndSpending(t *testing.T) {
	first, _ := loadReads(t)
	r := New(first.Ledger, first.Now)
	rows := table(t, "weeks.tsv")
	if r.Oldest() != len(rows)-1 {
		t.Fatalf("the oldest week is %d back, want %d", r.Oldest(), len(rows)-1)
	}
	for i, row := range rows {
		ago := len(rows) - 1 - i
		w := r.Period(ago)
		if want := model.Date("2027-02-05").AddDays(7 * i); w.First != want || w.Last != want.AddDays(6) || w.Next != want.AddDays(7) || w.Every != model.Weekly || !w.TopUp {
			t.Errorf("week %d: %+v, want a week from %s", i+1, w.Period, want)
		}
		budget, over := "none", "none"
		if w.Budget != nil {
			budget = strconv.Itoa(int(*w.Budget))
			over = strconv.Itoa(int(*w.Budget - w.Spent))
		}
		balance := cents(t, row[3])
		got := []string{budget, strconv.Itoa(int(w.Spent)), over, row[3], strconv.Itoa(int(balance - budgetLeft(w.Budget, w.Spent, balance)))}
		if !slices.Equal(got, row) {
			t.Errorf("week %d: got %v, want %v", i+1, got, row)
		}
		if ago > 0 && budget != "none" && (w.LeftOver == nil || strconv.Itoa(int(*w.LeftOver)) != row[2]) {
			t.Errorf("week %d: left over is %v, want %s", i+1, w.LeftOver, row[2])
		}
	}
}

func TestTheBalanceIsSplitAfterEachRead(t *testing.T) {
	first, later := loadReads(t)
	for _, c := range []struct {
		name string
		bankRead
		spent, left, extra, ahead model.Cents
	}{
		{"first", first, 18767, 17733, 38580, 48806},
		{"later", later, 18247, 18253, 38580, 53792},
	} {
		r := New(c.Ledger, c.Now)
		now := r.Now()
		if r.Period(0).Spent != c.spent || now.BudgetLeft != c.left || now.Extra != c.extra {
			t.Errorf("%s: spent %d, left %d, extra %d; want %d, %d, %d", c.name, r.Period(0).Spent, now.BudgetLeft, now.Extra, c.spent, c.left, c.extra)
		}
		if want := (model.Pace{Kind: model.PaceLeft, Amount: c.ahead}); now.Pace == nil || *now.Pace != want {
			t.Errorf("%s: pace %+v, want %+v", c.name, now.Pace, want)
		}
	}
}

func TestTheBankHistoryFindsTheTopUpAsTheChoice(t *testing.T) {
	first, _ := loadReads(t)
	status := New(first.Ledger, first.Now).Budget()
	if status.Amount == nil || *status.Amount != 36500 || status.Rhythm != (model.Rhythm{Every: model.Weekly, Day: 5}) || !status.Looked {
		t.Errorf("status %+v", status)
	}
	in := slices.IndexFunc(status.Transfers, func(r model.RegularTransfer) bool { return r.InUse })
	if in != 0 || !status.Transfers[0].Choice || !status.Transfers[0].Own || status.Transfers[0].From != "Sample Savings" {
		t.Errorf("transfers %+v", status.Transfers)
	}
}
