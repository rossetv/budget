package planner

import (
	"fmt"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// bill is a plan, what the bank shows, and what the plan must then say on a day of March 2027.
type bill struct {
	lines    []Line
	payments []Payment
	ticks    []Tick
	today    model.Date // the 30th where empty
	want     []string   // as told
	sums     string     // of the month: paid, to pay, left; not checked where empty
}

func check(t *testing.T, bills map[string]bill) {
	t.Helper()
	for name, c := range bills {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if c.today == "" {
				c.today = "2027-03-30"
			}
			// Either order of the payments must say the same.
			for range 2 {
				p := Plan{Lines: c.lines, Accounts: readAccount(c.payments...), Ticks: c.ticks, Today: c.today}
				if got := told(p.Match("2027-03-01", "2027-03-31")); !slices.Equal(got, c.want) {
					t.Errorf("got %q, want %q", got, c.want)
				}
				m := p.Month(func(a model.Cents, _ string) (model.Cents, bool) { return a, true })
				if got := fmt.Sprint(m.Paid, m.ToPay, m.Left); c.sums != "" && got != c.sums {
					t.Errorf("the sums are %s, want %s", got, c.sums)
				}
				slices.Reverse(c.payments)
			}
		})
	}
}

func taughtLine(name string, amount model.Cents, words string) Line {
	l := monthly5(name, name, amount)
	l.Words = words
	return l
}

func TestWordsThatTellALineApartKeepItsPaymentsFromTheOthers(t *testing.T) {
	t.Parallel()
	check(t, map[string]bill{
		"a word shared with a line of another amount keeps nothing": {
			lines:    []Line{monthly5("Internet", "Internet", 2000), monthly5("Example Pool", "Example Pool", 4000)},
			payments: []Payment{out("p", "2027-03-05", 2000, "example fibre")},
			want:     []string{"03-05 paid p 2000 bank", "03-05 late"},
			sums:     "2000 4000 -6000",
		},
		"a payee another line was taught, at an amount far from it": {
			lines:    []Line{taughtLine("Stream", 1299, "paypal"), monthly5("Cinema", "Cinema", 3000)},
			payments: []Payment{out("p", "2027-03-05", 3000, "paypal")},
			want:     []string{"03-05 late", "03-05 late"},
			sums:     "0 4299 -4299",
		},
	})
}
