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
	Stored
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
	later.Traces, later.Accounts = first.Traces, first.Accounts
	return first, later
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
	for _, read := range []struct {
		name string
		bankRead
		not string
	}{{"first", first, "only in the later read"}, {"later", later, "gone a day later"}} {
		got := map[string]Purchase{}
		for _, p := range New(read.Stored, zone(t, "Europe/Dublin"), read.Now).Purchases() {
			got[p.Reference[:13]] = p
		}
		for _, row := range table(t, "entries.tsv") {
			ref, clock, amount, what, card, original, notes := row[0], row[1], cents(t, row[2]), row[3], row[4], row[5], row[6]
			p, listed := got[ref]
			delete(got, ref)
			way, want := ways[what]
			want = want && !strings.Contains(notes, read.not)
			if listed != want {
				t.Errorf("%s: %s %s: listed is %v", read.name, ref, what, listed)
			}
			if !listed {
				continue
			}
			wantWay := model.Way{Kind: way}
			if card != "-" {
				wantWay = model.Way{Kind: model.WayCard, Last4: card}
			}
			at := "-"
			if !p.At.IsZero() {
				at = p.At.Format("15:04")
			}
			paidIn := "-"
			if o := PaidIn(p.Entry); o != nil && o.Amount != "" {
				paidIn = o.Currency + " " + o.Amount
			} else if o != nil {
				paidIn = "in " + o.Currency
			}
			if p.Cost != -amount || p.Way != wantWay || at != clock || paidIn != original {
				t.Errorf("%s: %s %s: got %d %v at %s %s, want %v", read.name, ref, what, p.Cost, p.Way, at, paidIn, row)
			}
		}
		for ref := range got {
			t.Errorf("%s: %s is listed and should not be", read.name, ref)
		}
	}
}

func TestEveryBankWeekHasItsBudgetAndSpending(t *testing.T) {
	first, _ := loadReads(t)
	b := New(first.Stored, zone(t, "Europe/Dublin"), first.Now)
	rows := table(t, "weeks.tsv")
	if b.Oldest() != len(rows)-1 {
		t.Fatalf("the oldest week is %d back, want %d", b.Oldest(), len(rows)-1)
	}
	for i, row := range rows {
		ago := len(rows) - 1 - i
		w := b.Week(ago)
		if want := model.Date("2027-02-05").AddDays(7 * i); w.Start != want || w.End != want.AddDays(6) || w.NextTopUp != want.AddDays(7) {
			t.Errorf("week %d runs %s to %s, next %s, want a start on %s", i+1, w.Start, w.End, w.NextTopUp, want)
		}
		topUp, over := "none", "none"
		if w.TopUp != nil {
			topUp = strconv.Itoa(int(*w.TopUp))
			over = strconv.Itoa(int(*w.TopUp - w.Spent))
		}
		balance := cents(t, row[3])
		got := []string{topUp, strconv.Itoa(int(w.Spent)), over, row[3], strconv.Itoa(int(balance - budgetLeft(w, balance)))}
		if !slices.Equal(got, row) {
			t.Errorf("week %d: got %v, want %v", i+1, got, row)
		}
		if ago > 0 && topUp != "none" && (w.LeftOver == nil || strconv.Itoa(int(*w.LeftOver)) != row[2]) {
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
		b := New(c.Stored, zone(t, "Europe/Dublin"), c.Now)
		now := b.Now(c.Balance)
		if b.Week(0).Spent != c.spent || now.BudgetLeft != c.left || now.Extra != c.extra {
			t.Errorf("%s: spent %d, left %d, extra %d; want %d, %d, %d", c.name, b.Week(0).Spent, now.BudgetLeft, now.Extra, c.spent, c.left, c.extra)
		}
		if want := (model.Pace{Kind: model.PaceLeft, Amount: c.ahead}); *now.Pace != want {
			t.Errorf("%s: pace %+v, want %+v", c.name, *now.Pace, want)
		}
	}
}
