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

func TestAPaymentSomewhatFartherOffIsAskedAboutAndTheLineStaysLate(t *testing.T) {
	t.Parallel()
	gym, power := monthly5("Gym", "Gym", 4000), varies(monthly5("Power", "Power", 6000))
	fit := out("fit", "2027-03-03", 4200, "bodyworks")
	grocer := out("grocer", "2027-03-12", 3900, "greens")
	no := func(day model.Date) []Tick { return []Tick{{Line: "Gym", Due: "2027-03-05", Day: day}} }
	check(t, map[string]bill{
		"5% dearer than planned":           {lines: []Line{gym}, payments: []Payment{fit}, want: []string{"03-05 late maybe=fit"}, sums: "0 4000 -4000"},
		"not before it is late":            {lines: []Line{gym}, payments: []Payment{fit}, today: "2027-03-05", want: []string{"03-05 due"}},
		"the earliest first":               {lines: []Line{gym}, payments: []Payment{fit, grocer}, want: []string{"03-05 late maybe=fit"}},
		"after a no, the next":             {lines: []Line{gym}, payments: []Payment{fit, grocer}, ticks: no("2027-03-03"), want: []string{"03-05 late maybe=grocer"}},
		"after a no to both, nothing":      {lines: []Line{gym}, payments: []Payment{fit, grocer}, ticks: no("2027-03-12"), want: []string{"03-05 late"}},
		"26% off on a fixed line":          {lines: []Line{gym}, payments: []Payment{out("p", "2027-03-05", 5040, "bodyworks")}, want: []string{"03-05 late"}},
		"40% off on one that varies":       {lines: []Line{power}, payments: []Payment{out("p", "2027-03-05", 8400, "volt co")}, want: []string{"03-05 late maybe=p"}},
		"a shop bought from often":         {lines: []Line{gym}, payments: []Payment{grocer, out("q", "2027-03-19", 1100, "greens")}, want: []string{"03-05 late"}},
		"one that speaks for another line": {lines: []Line{gym, taughtLine("Food", 90000, "greens")}, payments: []Payment{grocer}, want: []string{"03-05 late", "03-05 late"}},
		"one question for a line at a time, of its latest time": {
			lines:    []Line{{ID: "w", Name: "Cleaner", Amount: 5000, Every: model.EveryWeek, Weekday: 1, Account: "a", Created: "2026-01-01"}},
			payments: []Payment{out("p", "2027-03-01", 5500, "jo"), out("q", "2027-03-09", 5500, "sam")},
			today:    "2027-03-12",
			want:     []string{"03-01 late, 03-08 late maybe=q, 03-15 due, 03-22 due, 03-29 due"},
		},
	})
	p := Plan{Lines: []Line{gym}, Accounts: readAccount(grocer), Today: "2027-03-15"}
	if got := p.Late(); len(got) != 1 {
		t.Errorf("an unpaid gym beside a grocer of about its amount: alerts %+v", got)
	}
	once := Line{ID: "lamp", Name: "Lamp", Amount: 5000, Every: model.EveryOnce, Start: "2027-02-01", Account: "a", Created: "2027-03-10"}
	p = Plan{Lines: []Line{once}, Accounts: readAccount(out("p", "2027-02-10", 5500, "northwind")), Today: "2027-03-30"}
	m := p.Month(func(a model.Cents, _ string) (model.Cents, bool) { return a, true })
	if got := told([][]Time{m.Lines[0].LateBefore}); got[0] != "02-28 late maybe=p" {
		t.Errorf("a one-off of last month: %q", got)
	}
}
