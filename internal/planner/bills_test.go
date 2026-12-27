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

func varies(l Line) Line {
	l.Varies = true
	return l
}

func TestAFixedLineIsTickedOnlyByAboutItsAmount(t *testing.T) {
	t.Parallel()
	stream := taughtLine("Stream", 1299, "paypal")
	yearly := Line{ID: "prime", Name: "Prime", Amount: 8900, Every: model.EveryYear, Start: "2027-02-01", Account: "a", Words: "amazon", Created: "2026-01-01"}
	february := func(c bill) bill {
		c.want = []string{""}
		return c
	}
	check(t, map[string]bill{
		"another purchase at a payee it was taught, asked about once late": {
			lines:    []Line{stream},
			payments: []Payment{out("p", "2027-03-03", 2400, "paypal")},
			want:     []string{"03-05 late maybe=p"},
			sums:     "0 1299 -1299",
		},
		"a price that rose on a line whose name is in another's": {
			lines:    []Line{monthly5("Insurance", "Insurance", 5000), monthly5("House insurance", "House insurance", 3000)},
			payments: []Payment{out("p", "2027-03-05", 4500, "example house insurance")},
			want:     []string{"03-05 late", "03-05 late maybe=p"},
			sums:     "0 8000 -8000",
		},
		"its own name and amount, beside a line taught a shorter name": {
			lines:    []Line{taughtLine("Prime", 8900, "amazon"), monthly5("Music", "Amazon Music", 1099)},
			payments: []Payment{out("p", "2027-03-05", 1099, "amazon music")},
			want:     []string{"03-05 late", "03-05 paid p 1099 bank"},
		},
		"not before it is late": {
			lines:    []Line{stream},
			payments: []Payment{out("p", "2027-03-03", 2400, "paypal")},
			today:    "2027-03-04",
			want:     []string{"03-05 due"},
		},
		"the real one after it": {
			lines:    []Line{stream},
			payments: []Payment{out("p", "2027-03-03", 2400, "paypal"), out("q", "2027-03-05", 1299, "paypal")},
			want:     []string{"03-05 paid q 1299 bank"},
			sums:     "1299 0 -1299",
		},
		"several at a payee many things are bought from, asked about none": {
			lines:    []Line{stream},
			payments: []Payment{out("p", "2027-03-03", 2400, "paypal"), out("q", "2027-03-09", 1900, "paypal")},
			want:     []string{"03-05 late"},
		},
		"more than double, asked about nothing": {
			lines:    []Line{stream},
			payments: []Payment{out("p", "2027-03-03", 2599, "paypal")},
			want:     []string{"03-05 late"},
		},
		"a price that rose by a quarter": {
			lines:    []Line{stream},
			payments: []Payment{out("p", "2027-03-05", 1623, "paypal")},
			want:     []string{"03-05 paid p 1623 over=324 bank"},
		},
		"a price that fell by a quarter": {
			lines:    []Line{monthly5("Gym", "Gym", 4000)},
			payments: []Payment{out("p", "2027-03-05", 3000, "example gym")},
			want:     []string{"03-05 paid p 3000 over=-1000 bank"},
		},
		"a bill that varies keeps half to double": {
			lines:    []Line{varies(monthly5("Power", "Power", 6000))},
			payments: []Payment{out("p", "2027-03-05", 11900, "example power")},
			want:     []string{"03-05 paid p 11900 over=5900 bank"},
		},
		"a yearly one keeps its share, whatever was bought there": february(bill{
			lines:    []Line{yearly},
			payments: []Payment{out("p", "2027-02-10", 2000, "amazon"), out("q", "2027-02-12", 3000, "amazon"), out("r", "2027-02-14", 3000, "amazon")},
			sums:     "0 742 -742",
		}),
	})
	for name, c := range map[string]struct {
		payments []Payment
		want     string
	}{
		"several":           {[]Payment{out("p", "2027-02-10", 6000, "amazon"), out("q", "2027-02-12", 2900, "amazon")}, "02-28 late"},
		"one, too small":    {[]Payment{out("p", "2027-02-10", 6000, "amazon")}, "02-28 late maybe=p"},
		"one, much too big": {[]Payment{out("p", "2027-02-10", 12900, "amazon")}, "02-28 late maybe=p"},
	} {
		p := Plan{Lines: []Line{yearly}, Accounts: readAccount(c.payments...), Today: "2027-03-30"}
		if got := told(p.Match("2027-02-01", "2027-02-28"))[0]; got != c.want {
			t.Errorf("yearly, %s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestAWeeklyLineTakesAPaymentOfTheDaysAroundIt(t *testing.T) {
	t.Parallel()
	pocket := Line{ID: "w", Name: "Pocket money", Amount: 2000, Every: model.EveryWeek, Weekday: 1, Account: "a", Created: "2026-01-01"}
	week := func(days ...string) (paid []Payment) {
		for _, d := range days {
			paid = append(paid, out("p"+d, model.Date("2027-03-"+d), 2000, ""))
		}
		return paid
	}
	check(t, map[string]bill{
		"on the Friday before": {
			lines:    []Line{pocket},
			payments: week("01", "05", "15", "22", "29"),
			want:     []string{"03-01 paid p01 2000 bank, 03-08 paid p05 2000 bank, 03-15 paid p15 2000 bank, 03-22 paid p22 2000 bank, 03-29 paid p29 2000 bank"},
			sums:     "10000 0 -10000",
		},
		"4 days late, and the next on its day": {
			lines:    []Line{pocket},
			payments: week("05", "08", "15", "22", "29"),
			want:     []string{"03-01 paid p05 2000 bank, 03-08 paid p08 2000 bank, 03-15 paid p15 2000 bank, 03-22 paid p22 2000 bank, 03-29 paid p29 2000 bank"},
			sums:     "10000 0 -10000",
		},
		"not one payment for two weeks": {
			lines:    []Line{pocket},
			payments: week("05"),
			today:    "2027-03-10",
			want:     []string{"03-01 late, 03-08 paid p05 2000 bank, 03-15 due, 03-22 due, 03-29 due"},
			sums:     "2000 8000 -10000",
		},
	})
}
