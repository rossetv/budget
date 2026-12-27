package planner

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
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

func TestABillPaidInPartsIsPaidOnceTheyAddUp(t *testing.T) {
	t.Parallel()
	rent := monthly5("Rent", "Rent", 100000)
	march := func(id string, day int, amount model.Cents) Payment {
		return out(id, model.Date(fmt.Sprintf("2027-03-%02d", day)), amount, "example rent")
	}
	back := func(id string, day int, amount model.Cents) Payment {
		p := march(id, day, amount)
		p.Amount = amount
		return p
	}
	half, other := march("p", 1, 50000), march("q", 8, 50000)
	salary := Line{ID: "s", Name: "Salary", Incoming: true, Amount: 200000, Every: model.EveryMonth, Monthday: 28, Account: "a", Created: "2026-01-01"}
	cleaner := Line{ID: "c", Name: "Cleaner", Amount: 10000, Every: model.EveryWeek, Weekday: 1, Account: "a", Created: "2026-01-01"}
	stream := taughtLine("Stream", 1299, "paypal")
	paypal := func(id string, day model.Date, amount model.Cents) Payment { return out(id, day, amount, "paypal") }
	check(t, map[string]bill{
		"half, before its day": {
			lines: []Line{rent}, payments: []Payment{half}, today: "2027-03-03",
			want: []string{"03-05 due +p part=50000"}, sums: "50000 50000 -100000",
		},
		"half, after its day": {
			lines: []Line{rent}, payments: []Payment{half},
			want: []string{"03-05 late +p part=50000"}, sums: "50000 50000 -100000",
		},
		"two halves": {
			lines: []Line{rent}, payments: []Payment{half, other},
			want: []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"three thirds": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 33333), march("q", 8, 33333), march("r", 15, 33333)},
			want: []string{"03-05 paid +p +q +r 99999 over=-1 bank"}, sums: "99999 0 -99999",
		},
		"two of three thirds": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 33333), march("q", 8, 33333)},
			want: []string{"03-05 late +p +q part=66666"}, sums: "66666 33334 -100000",
		},
		"a second one that passes the amount": {
			lines: []Line{rent}, payments: []Payment{half, march("q", 8, 60000)},
			want: []string{"03-05 late +p part=50000"}, sums: "50000 50000 -100000",
		},
		"the whole after a part": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 2000), march("q", 5, 100000)},
			want: []string{"03-05 paid q 100000 bank"}, sums: "100000 0 -100000",
		},
		"the most of it, and then the rest": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 80000), march("q", 8, 20000)},
			want: []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"the rest first": {
			lines: []Line{rent}, payments: []Payment{march("q", 1, 20000), march("p", 8, 80000)},
			want: []string{"03-05 paid +q +p 100000 bank"}, sums: "100000 0 -100000",
		},
		"the most of it alone": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 80000)},
			want: []string{"03-05 paid p 80000 over=-20000 bank"}, sums: "80000 0 -80000",
		},
		"the most of it, and what does not make it whole": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 80000), march("q", 8, 10000)},
			want: []string{"03-05 paid p 80000 over=-20000 bank"}, sums: "80000 0 -80000",
		},
		"the most of it, and a rest that came back": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 80000), march("q", 8, 20000), back("b", 10, 20000)},
			want: []string{"03-05 paid p 80000 over=-20000 bank"}, sums: "80000 0 -80000",
		},
		"three of one day, of which two make it whole": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 60000), march("q", 1, 50000), march("r", 1, 40000)},
			want: []string{"03-05 paid +p +r 100000 bank"}, sums: "100000 0 -100000",
		},
		"the most of it, said to be all": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 80000), march("q", 8, 20000)},
			ticks: []Tick{{Line: "Rent", Due: "2027-03-05", Paid: true, Amount: cents(80000), Day: "2027-03-01"}},
			want:  []string{"03-05 paid p 80000 over=-20000 hand"}, sums: "80000 0 -80000",
		},
		"the most of it, the rest and once more, which stays free": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 80000), march("q", 8, 20000), march("r", 9, 20000)},
			want: []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"all of it, and something more": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 100000), march("q", 8, 20000)},
			want: []string{"03-05 paid p 100000 bank"}, sums: "100000 0 -100000",
		},
		"a half that came back": {
			lines: []Line{rent}, payments: []Payment{half, back("b", 3, 50000), other},
			want: []string{"03-05 late +q part=50000"}, sums: "50000 50000 -100000",
		},
		"the second half that came back": {
			lines: []Line{rent}, payments: []Payment{half, other, back("b", 10, 50000)},
			want: []string{"03-05 late +p part=50000"}, sums: "50000 50000 -100000",
		},
		"another payee's money of the same amount takes nothing back": {
			lines: []Line{rent}, payments: []Payment{half, other, {ID: "b", Day: "2027-03-10", Amount: 50000, Words: "sam"}},
			want: []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"after a no to another, two halves": {
			lines: []Line{rent}, payments: []Payment{march("n", 2, 130000), march("p", 5, 50000), other},
			ticks: []Tick{{Line: "Rent", Due: "2027-03-05", Day: "2027-03-02"}},
			want:  []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"after a no, only what came later": {
			lines: []Line{rent}, payments: []Payment{half, other},
			ticks: []Tick{{Line: "Rent", Due: "2027-03-05", Day: "2027-03-02"}},
			want:  []string{"03-05 late +q part=50000"}, sums: "50000 50000 -100000",
		},
		"said not paid": {
			lines: []Line{rent}, payments: []Payment{half}, ticks: []Tick{{Line: "Rent", Due: "2027-03-05"}},
			want: []string{"03-05 late"}, sums: "0 100000 -100000",
		},
		"said paid": {
			lines: []Line{rent}, payments: []Payment{half}, ticks: []Tick{{Line: "Rent", Due: "2027-03-05", Paid: true}},
			want: []string{"03-05 paid 100000 hand"}, sums: "100000 0 -100000",
		},
		"the second half in the days of the next month's": {
			lines: []Line{rent}, payments: []Payment{half, march("q", 27, 50000)},
			want: []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"one half picked for another line": {
			lines: []Line{rent, monthly5("Loan", "Loan", 50000)}, payments: []Payment{half, other},
			ticks: []Tick{{Line: "Loan", Due: "2027-03-05", Paid: true, Amount: cents(50000), Day: "2027-03-08"}},
			want:  []string{"03-05 late +p part=50000", "03-05 paid q 50000 hand"}, sums: "100000 50000 -150000",
		},
		"not another line's for its amount": {
			lines: []Line{rent, monthly5("Loan", "Loan", 50000)}, payments: []Payment{half},
			want: []string{"03-05 late +p part=50000", "03-05 late"}, sums: "50000 100000 -150000",
		},
		"a gift to the person the cleaner is paid to": {
			lines: []Line{taughtLine("Cleaner", 10000, "jo smith")}, payments: []Payment{out("p", "2027-03-07", 6000, "jo smith")},
			want: []string{"03-05 late"}, sums: "0 10000 -10000",
		},
		"two lines of one payee": {
			lines:    []Line{taughtLine("One", 10000, "jo smith"), taughtLine("Two", 6000, "jo smith")},
			payments: []Payment{out("p", "2027-03-05", 5500, "jo smith"), out("q", "2027-03-05", 4000, "jo smith")},
			want:     []string{"03-05 late", "03-05 paid p 5500 over=-500 bank"}, sums: "5500 10000 -15500",
		},
		"a wage in advance and the rest": {
			lines: []Line{salary},
			payments: []Payment{
				{ID: "p", Day: "2027-03-15", Amount: 60000, Words: "salary acme"}, {ID: "q", Day: "2027-03-28", Amount: 140000, Words: "salary acme"},
			},
			want: []string{"03-28 paid +p +q 200000 bank"}, sums: "0 0 200000",
		},
		"a weekly one, 60 and 40 in the week": {
			lines:    []Line{cleaner},
			payments: []Payment{out("p", "2027-03-08", 6000, "cleaner"), out("q", "2027-03-11", 4000, "cleaner"), out("r", "2027-03-15", 6000, "cleaner"), out("s", "2027-03-22", 10000, "cleaner")},
			today:    "2027-03-24",
			want:     []string{"03-01 late, 03-08 paid +p +q 10000 bank, 03-15 late, 03-22 paid s 10000 bank, 03-29 due"},
			sums:     "20000 30000 -50000",
		},
		"a weekly one, on the Friday before and its day": {
			lines:    []Line{cleaner},
			payments: []Payment{out("p", "2027-03-05", 6000, "cleaner"), out("q", "2027-03-08", 4000, "cleaner")},
			today:    "2027-03-10",
			want:     []string{"03-01 late, 03-08 paid +p +q 10000 bank, 03-15 due, 03-22 due, 03-29 due"},
			sums:     "10000 40000 -50000",
		},
		"a small extra one before the halves": {
			lines: []Line{rent}, payments: []Payment{march("x", 1, 5000), march("p", 3, 50000), other},
			want: []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"a small extra one between the most of it and the rest": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 80000), march("x", 3, 5000), march("q", 8, 20000)},
			want: []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"the most of it came back": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 80000), march("q", 3, 20000), back("b", 10, 80000)},
			want: []string{"03-05 late +q part=20000"}, sums: "20000 80000 -100000",
		},
		"all of it came back": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 100000), back("b", 10, 100000)},
			want: []string{"03-05 late"}, sums: "0 100000 -100000",
		},
		"both halves came back in one": {
			lines: []Line{rent}, payments: []Payment{half, march("q", 3, 50000), back("b", 10, 100000)},
			want: []string{"03-05 late"}, sums: "0 100000 -100000",
		},
		"it came back and was paid again": {
			lines: []Line{rent}, payments: []Payment{half, march("q", 3, 50000), back("b", 10, 100000), march("r", 12, 100000)},
			want: []string{"03-05 paid r 100000 bank"}, sums: "100000 0 -100000",
		},
		"both halves came back in one, and were paid again": {
			lines: []Line{rent}, payments: []Payment{half, march("q", 3, 50000), back("b", 10, 100000), march("r", 12, 50000), march("s", 14, 50000)},
			want: []string{"03-05 paid +r +s 100000 bank"}, sums: "100000 0 -100000",
		},
		"the halves of this month came back, not those of the last": {
			lines: []Line{rent}, payments: []Payment{out("a", "2027-02-20", 50000, "rent"), out("b", "2027-02-21", 50000, "rent"), half, march("q", 3, 50000), back("c", 10, 100000)},
			want: []string{"03-05 late"}, sums: "0 100000 -100000",
		},
		"one of an amount alone came back from the same payee": {
			lines: []Line{monthly5("Flat", "Flat", 100000)}, payments: []Payment{march("p", 1, 100000), back("b", 10, 100000)},
			want: []string{"03-05 late"}, sums: "0 100000 -100000",
		},
		"money that a line of its own expects from the payee is none back": {
			lines:    []Line{taughtLine("To Sam", 50000, "sam lee"), {ID: "in", Name: "From Sam", Incoming: true, Amount: 50000, Every: model.EveryMonth, Monthday: 10, Account: "a", Words: "sam lee"}},
			payments: []Payment{out("p", "2027-03-05", 50000, "sam lee"), {ID: "b", Day: "2027-03-10", Amount: 50000, Words: "sam lee"}},
			want:     []string{"03-05 paid p 50000 bank", "03-10 paid b 50000 bank"}, sums: "50000 0 0",
		},
		"nor money that a line finds by its amount alone": {
			lines:    []Line{taughtLine("Allowance", 50000, "sam lee"), {ID: "in", Name: "Rent share", Incoming: true, Amount: 50000, Every: model.EveryMonth, Monthday: 10, Account: "a"}},
			payments: []Payment{out("p", "2027-03-05", 50000, "sam lee"), {ID: "b", Day: "2027-03-10", Amount: 50000, Words: "sam lee"}},
			want:     []string{"03-05 paid p 50000 bank", "03-10 paid b 50000 bank"}, sums: "50000 0 0",
		},
		"nor what is paid to one who paid as much before": {
			lines:    []Line{{ID: "in", Name: "Rent share", Incoming: true, Amount: 50000, Every: model.EveryMonth, Monthday: 5, Account: "a", Words: "sam lee"}, monthly5("Childcare", "Childcare", 50000)},
			payments: []Payment{{ID: "b", Day: "2027-03-05", Amount: 50000, Words: "sam lee"}, out("p", "2027-03-10", 50000, "sam lee")},
			want:     []string{"03-05 paid b 50000 bank", "03-05 paid p 50000 bank"}, sums: "50000 0 0",
		},
		"a sum of payments for two things is none back": {
			lines:    []Line{taughtLine("Pocket money", 20000, "sam lee")},
			payments: []Payment{out("p", "2027-03-05", 20000, "sam lee"), out("q", "2027-03-07", 30000, "sam lee"), {ID: "b", Day: "2027-03-10", Amount: 50000, Words: "sam lee"}},
			want:     []string{"03-05 paid p 20000 bank"}, sums: "20000 0 -20000",
		},
		"a sum of two months is none back": {
			lines:    []Line{rent},
			payments: []Payment{out("a", "2027-02-20", 100000, "rent"), march("p", 5, 100000), back("b", 10, 200000)},
			want:     []string{"03-05 paid p 100000 bank"}, sums: "100000 0 -100000",
		},
		"the most of it and the rest came back in one": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 80000), march("q", 3, 20000), back("b", 10, 100000)},
			want: []string{"03-05 late"}, sums: "0 100000 -100000",
		},
		"money moved back between one's own accounts is none back": {
			lines:    []Line{monthly5("Savings", "Savings", 50000)},
			payments: []Payment{{ID: "p", Day: "2027-03-05", Amount: -50000, Words: "to savings", Own: true}, {ID: "b", Day: "2027-03-10", Amount: 50000, Words: "from savings", Own: true}},
			want:     []string{"03-05 paid p 50000 bank"}, sums: "50000 0 -50000",
		},
		"words any payment has name no payee": {
			lines: []Line{monthly5("Flat", "Flat", 100000)}, payments: []Payment{out("p", "2027-03-05", 100000, "bank transfer"), {ID: "b", Day: "2027-03-10", Amount: 100000, Words: "bank transfer"}},
			want: []string{"03-05 paid p 100000 bank"}, sums: "100000 0 -100000",
		},
		"purchases at a shop after a month ticked by hand": {
			lines: []Line{taughtLine("Pass", 4000, "sample market")},
			payments: []Payment{
				out("f", "2027-02-05", 4000, "sample market"), out("g", "2027-02-07", 1300, "sample market"), out("h", "2027-02-09", 1300, "sample market"), out("i", "2027-02-11", 1300, "sample market"),
				out("p", "2027-03-02", 1500, "sample market"), out("q", "2027-03-04", 1300, "sample market"), out("r", "2027-03-06", 1200, "sample market"),
			},
			ticks: []Tick{{Line: "Pass", Due: "2027-02-05", Paid: true, Amount: cents(4000), Day: "2027-02-05"}},
			want:  []string{"03-05 late"}, sums: "0 4000 -4000",
		},
		"halves after a month whose extra payments stop its own parts": {
			lines: []Line{rent},
			payments: []Payment{
				out("a", "2027-01-05", 100000, "rent"), out("b", "2027-01-07", 60000, "rent"), out("c", "2027-01-09", 3000, "rent"), out("d", "2027-02-05", 50000, "rent"),
				half, other,
			},
			want: []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"purchases at a payee where much is bought are no parts": {
			lines:    []Line{stream},
			payments: []Payment{paypal("a", "2027-02-10", 2400), paypal("b", "2027-02-14", 1900), paypal("p", "2027-03-03", 800), paypal("q", "2027-03-05", 500)},
			want:     []string{"03-05 late"}, sums: "0 1299 -1299",
		},
		"halves after a month of two parts that do not add up": {
			lines:    []Line{rent},
			payments: []Payment{out("a", "2027-02-01", 60000, "rent"), out("b", "2027-02-08", 35000, "rent"), half, other},
			want:     []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"unlike parts after a month of two small payments": {
			lines:    []Line{rent},
			payments: []Payment{out("a", "2027-02-01", 6000, "rent"), out("b", "2027-02-08", 3500, "rent"), march("p", 1, 60000), march("q", 8, 40000)},
			want:     []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"halves two months after such purchases": {
			lines:    []Line{rent},
			payments: []Payment{out("a", "2027-01-10", 60000, "rent"), out("b", "2027-01-12", 60000, "rent"), out("c", "2027-01-14", 60000, "rent"), out("d", "2027-02-03", 50000, "rent"), out("e", "2027-02-04", 50000, "rent"), half, other},
			want:     []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"two purchases that come to about the amount": {
			lines: []Line{stream}, payments: []Payment{paypal("p", "2027-03-03", 800), paypal("q", "2027-03-05", 500)},
			want: []string{"03-05 late"}, sums: "0 1299 -1299",
		},
		"one purchase under the amount": {
			lines: []Line{stream}, payments: []Payment{paypal("p", "2027-03-03", 800)},
			want: []string{"03-05 late"}, sums: "0 1299 -1299",
		},
		"two unlike parts": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 60000), march("q", 8, 40000)},
			want: []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"two unlike parts, the second in the days of the next month's": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 60000), march("q", 27, 40000)},
			want: []string{"03-05 paid +p +q 100000 bank"}, sums: "100000 0 -100000",
		},
		"halves of an odd amount": {
			lines: []Line{taughtLine("Stream", 1299, "paypal")}, payments: []Payment{paypal("p", "2027-03-03", 650), paypal("q", "2027-03-05", 649)},
			want: []string{"03-05 paid +p +q 1299 bank"}, sums: "1299 0 -1299",
		},
		"halves a little over the amount": {
			lines: []Line{rent}, payments: []Payment{march("p", 1, 50400), march("q", 8, 50400)},
			want: []string{"03-05 paid +p +q 100800 over=800 bank"}, sums: "100800 0 -100800",
		},
		"a half beside two small purchases": {
			lines: []Line{rent}, payments: []Payment{march("x", 1, 700), march("y", 2, 900), march("p", 3, 50000)},
			want: []string{"03-05 late +p part=50000"}, sums: "50000 50000 -100000",
		},
		"nor on a line that varies": {
			lines: []Line{varies(rent)}, payments: []Payment{march("p", 1, 40000), march("q", 3, 40000)},
			want: []string{"03-05 late"}, sums: "0 100000 -100000",
		},
		"nor by one word of the name": {
			lines: []Line{monthly5("School fees", "School fees", 100000)}, payments: []Payment{out("p", "2027-03-05", 50000, "music school")},
			want: []string{"03-05 late"}, sums: "0 100000 -100000",
		},
	})

	for name, once := range map[string]model.PlanEvery{"quarterly": model.EveryThreeMonths, "yearly": model.EveryYear, "once": model.EveryOnce} {
		l := rent
		l.Every, l.Start = once, "2027-03-01"
		p := Plan{Lines: []Line{l}, Accounts: readAccount(half, other), Today: "2027-04-30"}
		if got := told(p.Match("2027-03-01", "2027-03-31"))[0]; got != "03-31 late" {
			t.Errorf("%s, in halves: got %q", name, got)
		}
	}
}

func TestAPartOfWhatCannotBeToldIsNotShown(t *testing.T) {
	t.Parallel()
	rent := monthly5("Rent", "Rent", 100000)
	half, other := out("p", "2027-03-02", 50000, "rent"), out("q", "2027-03-04", 50000, "rent")
	for name, c := range map[string]struct {
		from, read, today model.Date
		payments          []Payment
		untold            []Untold
		want              string
	}{
		"not read since its day":                    {"2026-01-01", "2027-03-05", "2027-03-07", []Payment{half}, nil, "03-05 unknown"},
		"seen from a day the other half may be of":  {"2027-02-25", "2027-03-04", "2027-03-04", []Payment{half}, nil, "03-05 due"},
		"of which its maker said what is not known": {"2026-01-01", "2027-03-04", "2027-03-04", []Payment{half}, []Untold{{"Rent", "2027-03-05"}}, "03-05 due"},
		"all of it is":                              {"2027-02-25", "2027-03-05", "2027-03-07", []Payment{half, other}, nil, "03-05 paid +p +q 100000 bank"},
	} {
		p := Plan{Lines: []Line{rent}, Accounts: map[string]Account{"a": {From: c.from, Read: c.read, Payments: c.payments}}, Untold: c.untold, Today: c.today}
		if got := told(p.Match("2027-03-01", "2027-03-31"))[0]; got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
		m := p.Month(func(a model.Cents, _ string) (model.Cents, bool) { return a, true })
		if m.Paid+m.ToPay != 100000 || !strings.Contains(c.want, "paid") && m.Paid != 0 {
			t.Errorf("%s: paid %d, to pay %d", name, m.Paid, m.ToPay)
		}
	}
}

func TestALateSecondHalfLeavesTheNextMonthItsOwn(t *testing.T) {
	t.Parallel()
	pays := func(days ...model.Date) (all []Payment) {
		for _, d := range days {
			all = append(all, out(string(d[5:]), d, 50000, "rent"))
		}
		return all
	}
	p := Plan{Lines: []Line{monthly5("Rent", "Rent", 100000)}, Accounts: readAccount(pays("2027-03-01", "2027-03-27", "2027-04-01", "2027-04-05")...), Today: "2027-04-10"}
	want := "03-05 paid +03-01 +03-27 100000 bank, 04-05 paid +04-01 +04-05 100000 bank"
	if got := told(p.Match("2027-03-01", "2027-04-30"))[0]; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAMissedHalfLeavesTheLaterMonthsWhole(t *testing.T) {
	t.Parallel()
	half := func(days ...model.Date) (all []Payment) {
		for _, d := range days {
			all = append(all, out(string(d[5:]), d, 50000, "rent"))
		}
		return all
	}
	for name, c := range map[string]struct {
		monthday int
		payments []Payment
		want     string
	}{
		"January's second half missed": {1, half("2027-01-01", "2027-02-01", "2027-02-15", "2027-03-01", "2027-03-15"),
			"01-01 late +01-01 part=50000, 02-01 paid +02-01 +02-15 100000 bank, 03-01 paid +03-01 +03-15 100000 bank"},
		"the first halves a little before their day": {5, half("2027-01-01", "2027-02-01", "2027-02-15", "2027-03-01", "2027-03-15"),
			"01-05 late +01-01 part=50000, 02-05 paid +02-01 +02-15 100000 bank, 03-05 paid +03-01 +03-15 100000 bank"},
		"seen from the middle of January": {1, half("2027-01-15", "2027-02-01", "2027-02-15", "2027-03-01", "2027-03-15"),
			"01-01 late +01-15 part=50000, 02-01 paid +02-01 +02-15 100000 bank, 03-01 paid +03-01 +03-15 100000 bank"},
		"second halves a few days late": {1, half("2027-01-01", "2027-01-19", "2027-02-01", "2027-02-18", "2027-03-01", "2027-03-20"),
			"01-01 paid +01-01 +01-19 100000 bank, 02-01 paid +02-01 +02-18 100000 bank, 03-01 paid +03-01 +03-20 100000 bank"},
		"a second half late into the next one's days": {1, half("2027-01-01", "2027-01-25", "2027-02-01", "2027-02-15", "2027-03-01", "2027-03-15"),
			"01-01 paid +01-01 +01-25 100000 bank, 02-01 paid +02-01 +02-15 100000 bank, 03-01 paid +03-01 +03-15 100000 bank"},
	} {
		l := monthly5("Rent", "Rent", 100000)
		l.Monthday = c.monthday
		p := Plan{Lines: []Line{l}, Accounts: readAccount(c.payments...), Today: "2027-03-30"}
		if got := told(p.Match("2027-01-01", "2027-03-31"))[0]; got != c.want {
			t.Errorf("%s:\ngot  %q\nwant %q", name, got, c.want)
		}
	}
}

func TestAPartIsAlertedAsTheTimeWithoutIt(t *testing.T) {
	t.Parallel()
	p := Plan{Lines: []Line{monthly5("Rent", "Rent", 100000)}, Accounts: readAccount(out("p", "2027-03-01", 50000, "rent")), Today: "2027-03-15"}
	if got := p.Late(); len(got) != 1 {
		t.Errorf("half of it unpaid: alerts %+v", got)
	}
}

func TestAPartAndTheRestAddUpInAnotherCurrency(t *testing.T) {
	t.Parallel()
	p := Plan{Lines: []Line{monthly5("Rent", "Rent", 10001)}, Accounts: readAccount(out("p", "2027-03-01", 5000, "rent")), Today: "2027-03-03"}
	m := p.Month(func(a model.Cents, _ string) (model.Cents, bool) { return (a + 1) / 3, true })
	if m.Paid != 1667 || m.Paid+m.ToPay != 3334 || m.Left != -3334 {
		t.Errorf("paid %d, to pay %d, left %d", m.Paid, m.ToPay, m.Left)
	}
}

// Whatever is planned and paid, no payment ticks two times, what is paid and to pay is what the plan comes to, and
// nothing is paid by less than three quarters of it.
func TestAnyPlanAddsUp(t *testing.T) {
	t.Parallel()
	names := []string{"rent", "gym pool", "power", "jo smith", "example", "paypal"}
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 1))
		amount := func() model.Cents { return model.Cents(500 * (1 + r.IntN(20))) }
		var lines []Line
		for i := range 1 + r.IntN(6) {
			l := monthly5(fmt.Sprint(i), names[r.IntN(len(names))], amount())
			l.Varies, l.Incoming = r.IntN(4) == 0, r.IntN(4) == 0
			switch r.IntN(4) {
			case 0:
				l.Every, l.Weekday = model.EveryWeek, 1+r.IntN(7)
			case 1:
				l.Every, l.Start = model.EveryTwoWeeks, model.Date("2027-01-01").AddDays(r.IntN(14))
			default:
				l.Monthday = 1 + r.IntN(31)
			}
			if r.IntN(3) == 0 {
				l.Words = names[r.IntN(len(names))]
			}
			lines = append(lines, l)
		}
		var payments []Payment
		for i := range r.IntN(40) {
			a := amount()
			if r.IntN(2) == 0 {
				a = lines[r.IntN(len(lines))].Amount / model.Cents(1+r.IntN(3))
			}
			if r.IntN(3) > 0 {
				a = -a
			}
			payments = append(payments, Payment{ID: fmt.Sprint("p", i), Day: model.Date("2027-01-10").AddDays(r.IntN(90)), Amount: a, Words: names[r.IntN(len(names))]})
		}
		p := Plan{Lines: lines, Accounts: readAccount(payments...), Today: model.Date("2027-03-01").AddDays(r.IntN(31))}
		used := map[string]bool{}
		for i, times := range p.Match("2027-01-01", "2027-04-30") {
			for _, x := range times {
				for _, id := range x.Payments() {
					if used[id] {
						t.Errorf("seed %d: %s is used twice", seed, id)
					}
					used[id] = true
				}
				least := 75 * lines[i].Amount
				if lines[i].Varies {
					least = 50 * lines[i].Amount
				}
				if x.State == StatePaid && 100*(*x.Amount) < least {
					t.Errorf("seed %d: %s is paid with %d of %d", seed, x.Due, *x.Amount, lines[i].Amount)
				}
				if x.State != StatePaid && x.Part() >= lines[i].Amount {
					t.Errorf("seed %d: %s has the part %d of %d", seed, x.Due, x.Part(), lines[i].Amount)
				}
			}
		}
		m := p.Month(func(a model.Cents, _ string) (model.Cents, bool) { return a, true })
		var planned, moved model.Cents // what the lines come to, and by how much what was paid differs
		for i, l := range m.Lines {
			for _, x := range l.Times {
				if lines[i].Incoming {
					continue
				}
				planned += lines[i].Amount
				if x.State == StatePaid {
					moved += *x.Amount - lines[i].Amount
				}
			}
		}
		if m.Paid+m.ToPay != m.Out || m.Out != planned+moved {
			t.Errorf("seed %d: paid %d and to pay %d of %d, planned %d", seed, m.Paid, m.ToPay, m.Out, planned+moved)
		}
	}
}
