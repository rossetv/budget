package planner

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func monthly5(id, name string, amount model.Cents) Line {
	return Line{ID: id, Name: name, Amount: amount, Currency: "EUR", Every: model.EveryMonth, Monthday: 5, Account: "a", Created: "2026-01-01"}
}

func readAccount(payments ...Payment) map[string]Account {
	return map[string]Account{"a": {From: "2026-01-01", Read: "2027-04-01", Payments: payments}}
}

func out(id string, day model.Date, amount model.Cents, words string) Payment {
	return Payment{ID: id, Day: day, Amount: -amount, Words: words}
}

func cents(n model.Cents) *model.Cents { return &n }

// told writes each line's times as "due state payment +part part= amount over by maybe", a line per entry.
func told(times [][]Time) []string {
	var all []string
	for _, line := range times {
		var s []string
		for _, t := range line {
			words := []string{string(t.Due[5:]), string(t.State), t.Payment}
			for _, pay := range t.Parts {
				words = append(words, "+"+pay.ID)
			}
			if t.State != StatePaid && len(t.Parts) > 0 {
				words = append(words, fmt.Sprintf("part=%d", t.Part()))
			}
			if t.Amount != nil {
				words = append(words, fmt.Sprint(*t.Amount))
			}
			if t.Over != nil {
				words = append(words, fmt.Sprintf("over=%d", *t.Over))
			}
			words = append(words, string(t.By))
			if t.Maybe != nil {
				words = append(words, "maybe="+t.Maybe.ID)
			}
			s = append(s, strings.Join(strings.Fields(strings.Join(words, " ")), " "))
		}
		all = append(all, strings.Join(s, ", "))
	}
	return all
}

func TestMatching(t *testing.T) {
	t.Parallel()
	rent := monthly5("rent", "Rent", 115000)
	gas := monthly5("gas", "Gas", 6000)
	gas.Varies = true
	incoming := rent
	incoming.Incoming = true
	byHand := rent
	byHand.ByHand = true
	learned := monthly5("b", "Water", 5000)
	learned.Words = "Example Utilities"
	weekly := Line{ID: "w", Name: "Pocket money", Amount: 2000, Every: model.EveryWeek, Weekday: 1, Account: "a"}

	cases := map[string]struct {
		lines    []Line
		payments []Payment
		ticks    []Tick
		from, to model.Date
		want     []string
	}{
		"rent paid on its day": {
			lines:    []Line{rent},
			payments: []Payment{out("p", "2027-03-05", 115000, "Example Lettings")},
			want:     []string{"03-05 paid p 115000 bank"},
		},
		"money of the other direction is not the line's": {
			lines:    []Line{incoming},
			payments: []Payment{out("p", "2027-03-05", 115000, "Rent")},
			want:     []string{"03-05 late"},
		},
		"a fixed bill 2.10 over says so": {
			lines:    []Line{rent},
			payments: []Payment{out("p", "2027-03-05", 115210, "")},
			want:     []string{"03-05 paid p 115210 over=210 bank"},
		},
		"a varying bill 2.10 over says nothing": {
			lines:    []Line{gas},
			payments: []Payment{out("p", "2027-03-05", 6210, "example gas")},
			want:     []string{"03-05 paid p 6210 bank"},
		},
		"a varying bill more than 15% over says so": {
			lines:    []Line{gas},
			payments: []Payment{out("p", "2027-03-05", 7000, "example gas")},
			want:     []string{"03-05 paid p 7000 over=1000 bank"},
		},
		"without words a fixed line is ticked within 1% and no more": {
			lines:    []Line{rent},
			payments: []Payment{out("p", "2027-03-05", 116151, "Example Lettings")},
			want:     []string{"03-05 late maybe=p"},
		},
		"words allow half the amount on a line that varies": {
			lines:    []Line{varies(rent)},
			payments: []Payment{out("p", "2027-03-05", 57500, "RENT, flat 2")},
			want:     []string{"03-05 paid p 57500 over=-57500 bank"},
		},
		"words do not allow less than half": {
			lines:    []Line{varies(rent)},
			payments: []Payment{out("p", "2027-03-05", 57499, "rent")},
			want:     []string{"03-05 late"},
		},
		"a name is found in whole words only, whatever their case and accents": {
			lines:    []Line{varies(monthly5("g", "Électricité", 5000)), monthly5("r", "Car", 9000)},
			payments: []Payment{out("p", "2027-03-05", 8000, "ELECTRICITE co"), out("q", "2027-03-05", 12000, "Card shop")},
			want:     []string{"03-05 paid p 8000 over=3000 bank", "03-05 late"},
		},
		"an accent written after its letter is no break in the word": {
			lines:    []Line{varies(monthly5("g", "Électricité", 5000))},
			payments: []Payment{out("p", "2027-03-05", 8000, "E\u0301lectricite\u0301")},
			want:     []string{"03-05 paid p 8000 over=3000 bank"},
		},
		"a payment on 30 January ticks February's": {
			lines:    []Line{rent},
			payments: []Payment{out("p", "2027-01-30", 115000, "")},
			from:     "2027-01-01", to: "2027-02-28",
			want: []string{"01-05 late, 02-05 paid p 115000 bank"},
		},
		"one payment ticks one of two equal lines, the first": {
			lines:    []Line{monthly5("a", "One", 5000), monthly5("b", "Two", 5000)},
			payments: []Payment{out("p", "2027-03-05", 5000, "")},
			want:     []string{"03-05 paid p 5000 bank", "03-05 late"},
		},
		"not paid frees the payment for the other line": {
			lines:    []Line{monthly5("a", "One", 5000), monthly5("b", "Two", 5000)},
			payments: []Payment{out("p", "2027-03-05", 5000, "")},
			ticks:    []Tick{{Line: "a", Due: "2027-03-05"}},
			want:     []string{"03-05 late", "03-05 paid p 5000 bank"},
		},
		"learned words win over a nearer amount": {
			lines:    []Line{monthly5("a", "One", 5000), learned},
			payments: []Payment{out("p", "2027-03-05", 5000, "EXAMPLE UTILITIES ref 7"), out("q", "2027-03-05", 9000, "Example Utilities")},
			want:     []string{"03-05 late", "03-05 paid p 5000 bank"},
		},
		"learned words take a payment the other line matches exactly": {
			lines:    []Line{monthly5("a", "One", 5000), learned},
			payments: []Payment{out("p", "2027-03-05", 5100, "Example Utilities")},
			want:     []string{"03-05 late", "03-05 paid p 5100 over=100 bank"},
		},
		"the nearer day wins between equal amounts": {
			lines:    []Line{rent},
			payments: []Payment{out("p", "2027-03-01", 115000, ""), out("q", "2027-03-06", 115000, "")},
			want:     []string{"03-05 paid q 115000 bank"},
		},
		"three of four weekly ones": {
			lines: []Line{weekly},
			payments: []Payment{
				out("a", "2027-03-01", 2000, ""), out("b", "2027-03-08", 2000, ""), out("c", "2027-03-22", 2000, ""),
			},
			from: "2027-03-01", to: "2027-03-22",
			want: []string{"03-01 paid a 2000 bank, 03-08 paid b 2000 bank, 03-15 late, 03-22 paid c 2000 bank"},
		},
		"paid by hand with no payment counts the planned amount": {
			lines: []Line{rent},
			ticks: []Tick{{Line: "rent", Due: "2027-03-05", Paid: true}},
			want:  []string{"03-05 paid 115000 hand"},
		},
		"paid by hand counts the payment that fits": {
			lines:    []Line{rent},
			payments: []Payment{out("p", "2027-03-04", 115100, "")},
			ticks:    []Tick{{Line: "rent", Due: "2027-03-05", Paid: true}},
			want:     []string{"03-05 paid p 115100 over=100 hand"},
		},
		"paid with the real amount takes that payment from every other line": {
			lines:    []Line{monthly5("a", "One", 9000), monthly5("b", "Two", 5000)},
			payments: []Payment{out("p", "2027-03-05", 5000, "")},
			ticks:    []Tick{{Line: "a", Due: "2027-03-05", Paid: true, Amount: cents(5000)}},
			want:     []string{"03-05 paid p 5000 over=-4000 hand", "03-05 late"},
		},
		"paid with a typed amount counts it though no payment has it": {
			lines:    []Line{rent},
			payments: []Payment{out("p", "2027-03-05", 115000, "")},
			ticks:    []Tick{{Line: "rent", Due: "2027-03-05", Paid: true, Amount: cents(90000)}},
			want:     []string{"03-05 paid 90000 over=-25000 hand"},
		},
		"a line ticked by hand takes nothing by itself": {
			lines:    []Line{byHand},
			payments: []Payment{out("p", "2027-03-05", 115000, "")},
			want:     []string{"03-05 late"},
		},
		"a tick for a day that no longer falls due is ignored": {
			lines:    []Line{rent},
			payments: []Payment{out("p", "2027-03-05", 115000, "")},
			ticks:    []Tick{{Line: "rent", Due: "2027-03-06"}},
			want:     []string{"03-05 paid p 115000 bank"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if c.from == "" {
				c.from, c.to = "2027-03-01", "2027-03-31"
			}
			// Either order of the payments must say the same.
			for range 2 {
				p := Plan{Lines: c.lines, Accounts: readAccount(c.payments...), Ticks: c.ticks, Today: "2027-03-30"}
				if got := told(p.Match(c.from, c.to)); !slices.Equal(got, c.want) {
					t.Errorf("got %q, want %q", got, c.want)
				}
				slices.Reverse(c.payments)
			}
		})
	}
}

func TestWhatCannotBeSaid(t *testing.T) {
	t.Parallel()
	line := monthly5("rent", "Rent", 115000)
	cases := map[string]struct {
		from, read, today model.Date
		ticks             []Tick
		want              State
	}{
		"due on its day":                                {"2026-01-01", "2027-03-05", "2027-03-05", nil, StateDue},
		"late from the next day":                        {"2026-01-01", "2027-03-06", "2027-03-06", nil, StateLate},
		"not read since the due day":                    {"2026-01-01", "2027-03-05", "2027-03-20", nil, StateUnknown},
		"never read":                                    {"2026-01-01", "", "2027-03-20", nil, StateUnknown},
		"a due day the person cannot see back to":       {"2027-03-06", "2027-03-20", "2027-03-20", nil, StateUnknown},
		"the person's word needs no read of an account": {"2027-03-06", "", "2027-03-20", []Tick{{Line: "rent", Due: "2027-03-05"}}, StateLate},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := Plan{Lines: []Line{line}, Accounts: map[string]Account{"a": {From: c.from, Read: c.read}}, Ticks: c.ticks, Today: c.today}
			if got := p.Match("2027-03-01", "2027-03-31")[0][0].State; got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestALineCoversAPayment(t *testing.T) {
	t.Parallel()
	line := monthly5("rent", "Rent", 115000)
	cases := map[string]struct {
		account string
		payment Payment
		want    bool
	}{
		"by amount":       {"a", out("p", "2027-03-05", 115000, ""), true},
		"by words":        {"a", out("p", "2027-03-05", 100000, "rent"), true},
		"neither":         {"a", out("p", "2027-03-05", 100000, ""), false},
		"another account": {"b", out("p", "2027-03-05", 115000, ""), false},
		"money coming in": {"a", Payment{Amount: 115000}, false},
	}
	for name, c := range cases {
		if got := line.Fits(c.account, c.payment); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestASalaryPaidTheWeekBeforeChristmasIsDecembers(t *testing.T) {
	t.Parallel()
	salary := Line{ID: "s", Name: "Salary", Incoming: true, Amount: 200000, Every: model.EveryMonth, Monthday: 31, Account: "a"}
	accounts := readAccount(
		Payment{ID: "dec", Day: "2027-12-18", Amount: 200000},
		Payment{ID: "jan", Day: "2028-01-29", Amount: 200000},
	)
	got := told(Plan{Lines: []Line{salary}, Accounts: accounts, Today: "2028-02-01"}.Match("2027-11-01", "2028-01-31"))
	want := []string{"11-30 unknown, 12-31 paid dec 200000 bank, 01-31 paid jan 200000 bank"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWhichWordsOfANameAreEnough(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		name, payment string
		want          bool
	}{
		"a short word among longer ones is not": {"Gym and pool", "Shop and Co", false},
		"one word of 4 letters is":              {"Gym and pool", "Example Pool", true},
		"a name of one short word":              {"Gym", "Example GYM", true},
		"all of a name of short words":          {"TV tax", "tax on tv", true},
		"not a part of a name of short words":   {"TV tax", "Example tax office", false},
		"nothing of a name that has no words":   {"-", "Shop", false},
	}
	for name, c := range cases {
		// Far enough from the planned amount that only the words can speak.
		if got := monthly5("l", c.name, 1000).Fits("a", out("p", "2027-03-05", 1500, c.payment)); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestATimeLeftWithoutAPaymentTakesARivalsThatHasAnother(t *testing.T) {
	t.Parallel()
	due := func(id string, day int) Line {
		l := monthly5(id, id, 5000)
		l.Monthday = day
		return l
	}
	varying := monthly5("varying", "varying", 5000)
	varying.Varies = true
	supply, charge := varying, monthly5("fixed", "fixed charge", 5000)
	supply.Name = "varying supply"
	water := monthly5("water", "Water", 5000)
	water.Words = "Example Utilities"
	varyingWater, water2 := water, water
	varyingWater.Varies, varyingWater.Name, water2.ID = true, "Water supply", "water2"
	february := func(days ...string) (paid []Payment) {
		for _, d := range days {
			paid = append(paid, out(d, model.Date("2027-02-"+d), 5000, ""))
		}
		return paid
	}
	cases := map[string]struct {
		lines    []Line
		payments []Payment
		ticks    []Tick
		want     []string
	}{
		"the one due later takes the later payment, and the other the earlier": {
			lines:    []Line{due("a", 10), due("b", 13)},
			payments: append(february("10", "13"), out("p", "2027-03-02", 5000, ""), out("q", "2027-03-10", 5000, "")),
			want:     []string{"03-10 paid p 5000 bank", "03-13 paid q 5000 bank"},
		},
		"a line that varies moves over for a fixed one": {
			lines:    []Line{supply, charge},
			payments: []Payment{out("p", "2027-03-05", 5000, "varying fixed"), out("q", "2027-03-05", 5600, "varying")},
			want:     []string{"03-05 paid q 5600 bank", "03-05 paid p 5000 bank"},
		},
		"through a chain of three": {
			lines: []Line{due("a", 10), due("b", 13), due("c", 20)},
			payments: append(february("10", "13", "20"),
				out("p", "2027-03-02", 5000, ""), out("q", "2027-03-05", 5000, ""), out("r", "2027-03-10", 5000, "")),
			want: []string{"03-10 paid p 5000 bank", "03-13 paid q 5000 bank", "03-20 paid r 5000 bank"},
		},
		"a rival does not move to weaker evidence": {
			lines:    []Line{varyingWater, water2},
			payments: []Payment{out("p", "2027-03-05", 5000, "example utilities"), out("q", "2027-03-05", 5600, "supply")},
			want:     []string{"03-05 paid p 5000 bank", "03-05 late"},
		},
		"a payment picked by hand stays": {
			lines:    []Line{varying, due("fixed", 5)},
			payments: []Payment{out("p", "2027-03-05", 5000, ""), out("q", "2027-03-05", 5600, "")},
			ticks:    []Tick{{Line: "varying", Due: "2027-03-05", Paid: true, Amount: cents(5000)}},
			want:     []string{"03-05 paid p 5000 hand", "03-05 late"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for range 2 {
				p := Plan{Lines: c.lines, Accounts: readAccount(c.payments...), Ticks: c.ticks, Today: "2027-03-30"}
				if got := told(p.Match("2027-03-01", "2027-03-31")); !slices.Equal(got, c.want) {
					t.Errorf("got %q, want %q", got, c.want)
				}
				slices.Reverse(c.payments)
			}
		})
	}
}

func TestAReferenceInTheLearnedWordsDoesNotLoseThePayment(t *testing.T) {
	t.Parallel()
	electric := monthly5("e", "Electric", 5000)
	electric.Words = "example electric ref 88120501"
	other := monthly5("o", "Other", 5000)
	cases := map[string]struct {
		words string
		want  []string
	}{
		"another reference":                {"example electric ref 88220602", []string{"03-05 late", "03-05 paid p 5000 bank"}},
		"other words, the name still fits": {"sample electric", []string{"03-05 late", "03-05 paid p 5000 bank"}},
	}
	for name, c := range cases {
		p := Plan{Lines: []Line{other, electric}, Accounts: readAccount(out("p", "2027-03-05", 5000, c.words)), Today: "2027-03-30"}
		if got := told(p.Match("2027-03-01", "2027-03-31")); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestLearnedWordsRankAboveTheName(t *testing.T) {
	t.Parallel()
	named := monthly5("n", "Electric", 5000)
	learned := monthly5("l", "Power", 5000)
	learned.Words = "example electric ref 88120501"
	p := Plan{
		Lines:    []Line{named, learned},
		Accounts: readAccount(out("p", "2027-03-05", 5000, "example electric ref 88220602")),
		Today:    "2027-03-30",
	}
	if got, want := told(p.Match("2027-03-01", "2027-03-31")), []string{"03-05 late", "03-05 paid p 5000 bank"}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestATimeDoesNotTakeAPaymentThatIsRightlyAnothers(t *testing.T) {
	t.Parallel()
	phone := monthly5("phone", "Phone", 2000)
	phone.Words = "example mobile"
	gym := monthly5("gym", "Gym", 2000)
	gym.Monthday = 14
	mobile := []Payment{out("p", "2027-03-05", 2000, "example mobile"), out("q", "2027-03-05", 3500, "example mobile")}
	varying := monthly5("varying", "varying supply", 5000)
	varying.Varies = true
	cases := map[string]struct {
		lines    []Line
		payments []Payment
		today    model.Date
		want     []string
	}{
		"one not due yet": {[]Line{phone, gym}, mobile, "2027-03-10", []string{"03-05 paid p 2000 bank", "03-14 due"}},
		"one never paid, against better words": {
			[]Line{phone, gym}, mobile, "2027-03-30", []string{"03-05 paid p 2000 bank", "03-14 late"},
		},
		"one not due yet, where the holder could move": {
			[]Line{varying, monthly5("fixed", "fixed charge", 5000)},
			[]Payment{out("p", "2027-03-05", 5000, "varying fixed"), out("q", "2027-03-05", 5600, "varying")},
			"2027-03-05", []string{"03-05 paid p 5000 bank", "03-05 due"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := Plan{Lines: c.lines, Accounts: readAccount(c.payments...), Today: c.today}
			if got := told(p.Match("2027-03-01", "2027-03-31")); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestOneWordOfEveryPaymentIsNotALinesLearnedWords(t *testing.T) {
	t.Parallel()
	electric := monthly5("e", "Electric", 5000)
	cases := map[string]struct {
		learned, payment string
		want             bool
	}{
		"a word banks write on any payment": {"payment 88120501", "payment to example shoes", false},
		"several of them":                   {"Direct Debit Card 88120501", "card debit direct example shoes", false},
		"only short words left":             {"to 88120501", "payment to example shoes", false},
		"the name still speaks":             {"payment 88120501", "payment example electric", true},
		"the words beside them still do":    {"payment example power 88120501", "example power", true},
	}
	for name, c := range cases {
		electric.Words = c.learned
		// Far enough from the planned amount that only the words can speak.
		if got := electric.Fits("a", out("p", "2027-03-05", 7500, c.payment)); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestAShortNameStillFindsItsPayment(t *testing.T) {
	t.Parallel()
	phone := monthly5("p", "Phone", 2000)
	cases := map[string]struct {
		learned, payment string
		want             bool
	}{
		"the name alone":                    {"ee", "ee", true},
		"with a reference and a bank word":  {"ee 88120501", "card payment EE 90210", true},
		"among other words":                 {"to", "payment to example shoes", false},
		"one of two short words is missing": {"ee tv", "ee", false},
		"nothing but bank words":            {"payment", "payment", false},
	}
	for name, c := range cases {
		phone.Words = c.learned
		// Far enough from the planned amount that only the words can speak.
		if got := phone.Fits("a", out("p", "2027-03-05", 2100, c.payment)); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestThePaymentOfThePickedDayIsTheOneTaken(t *testing.T) {
	t.Parallel()
	line := monthly5("gym", "Gym", 3000)
	other := monthly5("club", "Club", 3000)
	payments := []Payment{out("early", "2027-03-02", 3000, ""), out("late", "2027-03-20", 3000, "")}
	p := Plan{Lines: []Line{line, other}, Accounts: readAccount(payments...), Today: "2027-03-25",
		Ticks: []Tick{{Line: "gym", Due: "2027-03-05", Paid: true, Amount: cents(3000), Day: "2027-03-20"}}}
	want := []string{"03-05 paid late 3000 hand", "03-05 paid early 3000 bank"}
	if got := told(p.Match("2027-03-01", "2027-03-31")); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestATickKeepsItsPaymentFromOutsideTheWindowOfItsDay(t *testing.T) {
	t.Parallel()
	line := monthly5("rent", "Rent", 3000)
	line.Monthday = 20
	other := monthly5("club", "Club", 3000)
	p := Plan{Lines: []Line{line, other}, Accounts: readAccount(out("p", "2027-03-01", 3000, "")), Today: "2027-03-25",
		Ticks: []Tick{{Line: "rent", Due: "2027-03-20", Paid: true, Amount: cents(3000), Day: "2027-03-01"}}}
	want := []string{"03-20 paid p 3000 hand", "03-05 late"}
	if got := told(p.Match("2027-03-01", "2027-03-31")); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestATickOnADayTheLineIsNotDueSaysNothing(t *testing.T) {
	t.Parallel()
	line := monthly5("rent", "Rent", 115000)
	p := Plan{
		Lines:    []Line{line},
		Accounts: readAccount(out("p", "2027-03-05", 115000, "Rent")),
		Ticks: []Tick{
			{Line: "rent", Due: "2027-03-06", Paid: true, Amount: cents(90000)},
			{Line: "rent", Due: "2027-03-12"},
		},
		Today: "2027-03-20",
	}
	want := []string{"03-05 paid p 115000 bank"}
	if got := told(p.Match("2027-03-01", "2027-03-31")); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAWordThatManyPaymentsShareDoesNotTickALine(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		name, payment string
		amount, paid  model.Cents
		want          bool
	}{
		"a filler word":      {"Rent from a tenant", "refund from example shop", 50000, 30000, false},
		"a word banks write": {"Bank loan", "sample bank atm", 20000, 12000, false},
		"card":               {"Card fees", "card purchase grocer", 2000, 2500, false},
		"one of two telling words, amount far off": {"School fees", "music school", 30000, 16000, false},
		"one of two telling words, amount as said": {"School fees", "example school", 30000, 30300, true},
		"one of two telling words, 2% off":         {"School fees", "example school", 30000, 30600, true},
		"one of two telling words, 30% off":        {"School fees", "example school", 30000, 39000, false},
		"a price that moved":                       {"Netflix subscription", "netflix com", 1299, 1399, true},
		"a short word of the name":                 {"Gym membership", "example gym", 3000, 3400, true},
		"two letters of the name":                  {"Vodafone UK", "amazon co uk", 3000, 3400, false},
		"one letter of the name":                   {"Mum's phone", "sainsbury's", 3000, 3400, false},
		"my":                                       {"My phone", "my example shop", 3000, 3400, false},
		"to":                                       {"Money to Alex", "pay to example shop", 3000, 3400, false},
		"a web ending both have":                   {"Filmbox.com", "pear.com/bill", 1299, 1499, false},
		"a company's ending both have":             {"Pear Ltd", "apple ltd", 3000, 3400, false},
		"a name of an ending alone, its amount":    {"Ltd", "pear ltd", 3000, 3000, true},
		"a name of an ending alone, another":       {"Ltd", "pear ltd", 3000, 3400, false},
		"only a number of the name":                {"Loan 1234", "example 1234", 20000, 22000, false},
		"all the telling words":                    {"School fees", "school fees autumn", 30000, 16000, true},
		"filler beside the one telling word":       {"Monthly water bill", "example water co", 3000, 5500, true},
		"a name of filler alone":                   {"Bills", "example bills", 3000, 5500, false},
	}
	for name, c := range cases {
		if got := monthly5("l", c.name, c.amount).Fits("a", out("p", "2027-03-05", c.paid, c.payment)); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
	varying := monthly5("l", "School fees", 30000)
	varying.Varies = true
	if !varying.Fits("a", out("p", "2027-03-05", 36000, "example school")) {
		t.Error("one telling word of two and 20% off a line that varies: not taken")
	}
}

// Windows that meet and overlap, a payment picked from outside its time's window, and equal amounts on one day.
func TestEachTimeTakesFromItsOwnWindowAndThePickedPayment(t *testing.T) {
	t.Parallel()
	weekly := Line{ID: "w", Name: "Pocket money", Amount: 1100, Every: model.EveryWeek, Weekday: 1, Account: "a"}
	lines := []Line{
		monthly5("one", "One", 5000), monthly5("two", "Two", 5000), monthly5("last", "Three", 7000),
		monthly5("outside", "Four", 8000), monthly5("picked", "Five", 3000), monthly5("other", "Six", 3000), weekly,
	}
	// In no order of days: March's window of the 5th runs from 23 February to 25 March.
	payments := []Payment{
		out("w29", "2027-03-27", 1100, ""), out("y", "2027-02-23", 5000, ""), out("after", "2027-03-26", 8000, ""),
		out("g", "2027-03-05", 3000, ""), out("w15", "2027-03-13", 1100, ""), out("end", "2027-03-25", 7000, ""),
		out("x", "2027-02-23", 5000, ""), out("before", "2027-02-22", 8000, ""), out("old", "2027-01-03", 3000, ""),
		out("w08", "2027-03-12", 1100, ""), out("w01", "2027-02-27", 1100, ""),
	}
	ticks := []Tick{{Line: "picked", Due: "2027-03-05", Paid: true, Amount: cents(3000), Day: "2027-01-03"}}
	want := []string{
		"03-05 paid x 5000 bank",
		"03-05 paid y 5000 bank",
		"03-05 paid end 7000 bank",
		"03-05 late",
		"03-05 paid old 3000 hand",
		"03-05 paid g 3000 bank",
		"03-01 paid w01 1100 bank, 03-08 paid w08 1100 bank, 03-15 paid w15 1100 bank, 03-22 late, 03-29 paid w29 1100 bank",
	}
	for range 2 {
		p := Plan{Lines: lines, Accounts: readAccount(payments...), Ticks: ticks, Today: "2027-03-30"}
		if got := told(p.Match("2027-03-01", "2027-03-31")); !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
		slices.Reverse(payments)
	}
}

func TestTheNameWithMoreOfItsWordsInThePaymentWins(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		first, second string
		planned       [2]model.Cents
		paid          model.Cents
		words         string
	}{
		"however near the amount":  {"Car insurance", "Home insurance", [2]model.Cents{5000, 4500}, 5000, "example home insurance"},
		"over a whole short name":  {"Insurance", "My house insurance", [2]model.Cents{5000, 3000}, 3000, "example house insurance"},
		"over a one word name":     {"Rent", "Dr Smith rent", [2]model.Cents{50000, 30000}, 30000, "example smith rent"},
		"over one with a word off": {"Water", "Water cooler hire", [2]model.Cents{10000, 6000}, 6000, "example water cooler"},
		"by a number":              {"Loan 1234", "Loan 5678", [2]model.Cents{20000, 20000}, 20000, "loan 5678"},
		"a word over a number":     {"Rent 2027", "Flat rent", [2]model.Cents{50000, 45000}, 50000, "example flat rent 2027"},
	} {
		p := Plan{
			Lines:    []Line{monthly5("first", c.first, c.planned[0]), monthly5("second", c.second, c.planned[1])},
			Accounts: readAccount(out("p", "2027-03-05", c.paid, c.words)), Today: "2027-03-30",
		}
		if got := told(p.Match("2027-03-01", "2027-03-31")); got[0] != "03-05 late" || !strings.HasPrefix(got[1], "03-05 paid p ") {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestANumberInALinesNameIsNotNeededInThePayment(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		line, payment string
		want          bool
	}{
		"a year beside the words":    {"Council tax 2027", "example council tax", true},
		"a number that is all of it": {"2027", "example 2027", true},
		"and is missing":             {"2027", "example", false},
	} {
		if got := monthly5("l", c.line, 15000).Fits("a", out("p", "2027-03-05", 16000, c.payment)); got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestAPaymentWithNoWordOfALineTicksItOnlyByItsOwnAmount(t *testing.T) {
	t.Parallel()
	heating := monthly5("heating", "Heating", 6400)
	heating.Varies = true
	water := monthly5("water", "Water", 4700)
	water.Varies = true
	shop := monthly5("shop", "Soundbox Family", 12000)
	shop.Varies = true
	taught := monthly5("taught", "Films", 12000)
	taught.Words = "soundbox"
	named := shop
	named.Name = "Soundbox"
	elsewhere := named
	elsewhere.Account = "b"
	typed := []Tick{{Line: "heating", Due: "2027-03-05", Paid: true, Amount: cents(6400)}}
	picked := []Tick{{Line: "heating", Due: "2027-03-05", Paid: true, Amount: cents(6400), Day: "2027-03-06"}}
	two := []Payment{out("p", "2027-03-05", 12000, "soundbox"), out("q", "2027-03-06", 6400, "soundbox")}
	cases := map[string]struct {
		lines    []Line
		payments []Payment
		ticks    []Tick
		want     []string // of the first line
	}{
		"one far off on a line that varies, asked": {[]Line{water}, []Payment{out("p", "2027-03-05", 3960, "papermill inc")}, nil, []string{"03-05 due maybe=p"}},
		"its own amount": {
			[]Line{monthly5("m", "Mortgage", 90000)}, []Payment{out("p", "2027-03-05", 90000, "example home loan")}, nil,
			[]string{"03-05 paid p 90000 bank"},
		},
		"one word of another line, far from its amount": {
			[]Line{monthly5("m", "Mortgage", 90000), monthly5("h", "Home insurance", 4000)},
			[]Payment{out("p", "2027-03-05", 90000, "example home loan")}, nil, []string{"03-05 paid p 90000 bank"},
		},
		"a family's word in another line's name": {
			[]Line{monthly5("r", "Rent", 80000), monthly5("s", "Soundbox Family", 1240)},
			[]Payment{out("p", "2027-03-05", 80000, "smith family trust")}, nil, []string{"03-05 paid p 80000 bank"},
		},
		"a word of another line, far from its amount": {[]Line{heating, shop}, two, nil, []string{"03-05 paid q 6400 bank"}},
		"not one that names another line":             {[]Line{heating, named}, two, nil, []string{"03-05 late"}},
		"not one another line was taught":             {[]Line{heating, taught}, two, nil, []string{"03-05 late"}},
		"one that names a line of another account":    {[]Line{heating, elsewhere}, two, nil, []string{"03-05 paid q 6400 bank"}},
		"not another's for a typed amount":            {[]Line{heating, named}, two, typed, []string{"03-05 paid 6400 hand"}},
		"another's where it was picked":               {[]Line{heating, named}, two, picked, []string{"03-05 paid q 6400 hand"}},
	}
	for name, c := range cases {
		p := Plan{Lines: c.lines, Accounts: readAccount(c.payments...), Ticks: c.ticks, Today: "2027-03-30"}
		if got := told(p.Match("2027-03-01", "2027-03-31"))[:1]; !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestAPayeeNotYetKnownIsAskedAboutInsteadOfCalledLate(t *testing.T) {
	t.Parallel()
	broadband := monthly5("broadband", "Broadband", 5200)
	broadband.Varies = true
	allotment, locker := monthly5("allotment", "Allotment", 3700), monthly5("locker", "Locker", 3700)
	taught := broadband
	taught.Words = "eastgate telecom"
	paid := func(id string, day model.Date, amount model.Cents) Payment { return out(id, day, amount, "northwind") }
	society := out("s", "2027-03-05", 3720, "bluebell society")
	held := paid("p", "2027-03-06", 5800)
	held.NotOffered = true
	cases := map[string]struct {
		lines    []Line
		payments []Payment
		ticks    []Tick
		want     []string
	}{
		"a quarter off on a line that varies": {[]Line{broadband}, []Payment{paid("p", "2027-03-06", 5800)}, nil, []string{"03-05 due maybe=p"}},
		"the nearest":                         {[]Line{broadband}, []Payment{paid("p", "2027-03-05", 6400), paid("q", "2027-03-09", 5500)}, nil, []string{"03-05 due maybe=q"}},
		"more than a quarter off":             {[]Line{broadband}, []Payment{paid("p", "2027-03-06", 6600)}, nil, []string{"03-05 late maybe=p"}},
		"not more than half off":              {[]Line{broadband}, []Payment{paid("p", "2027-03-06", 7801)}, nil, []string{"03-05 late"}},
		"one per cent off on a fixed line":    {[]Line{allotment}, []Payment{society}, nil, []string{"03-05 paid s 3720 over=20 bank"}},
		"more than that on a fixed one":       {[]Line{allotment}, []Payment{paid("p", "2027-03-06", 4100)}, nil, []string{"03-05 late maybe=p"}},
		"a payee that was taught":             {[]Line{taught}, []Payment{paid("p", "2027-03-06", 5800)}, nil, []string{"03-05 late"}},
		"a payee found by its name before":    {[]Line{broadband}, []Payment{out("o", "2027-02-05", 5200, "northwind broadband"), paid("p", "2027-03-06", 5800)}, nil, []string{"03-05 late"}},
		"a payee picked before":               {[]Line{broadband}, []Payment{paid("p", "2027-03-06", 5800)}, []Tick{{Line: "broadband", Due: "2027-02-05", Paid: true, Amount: cents(5300), Day: "2027-02-06"}}, []string{"03-05 late"}},
		"said not paid":                       {[]Line{broadband}, []Payment{paid("p", "2027-03-06", 5800)}, []Tick{{Line: "broadband", Due: "2027-03-05"}}, []string{"03-05 late"}},
		"not one that names another line":     {[]Line{broadband, monthly5("n", "Northwind", 6000)}, []Payment{paid("p", "2027-03-06", 5800)}, nil, []string{"03-05 late", "03-05 paid p 5800 over=-200 bank"}},
		"one that may not be offered":         {[]Line{broadband}, []Payment{held}, nil, []string{"03-05 late"}},
	}
	for name, c := range cases {
		p := Plan{Lines: c.lines, Accounts: readAccount(c.payments...), Ticks: c.ticks, Today: "2027-03-30"}
		if got := told(p.Match("2027-03-01", "2027-03-31")); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}

	// One payment is asked about once.
	two := []Line{allotment, locker}
	two[0].Varies, two[1].Varies = true, true
	p := Plan{Lines: two, Accounts: readAccount(out("p", "2027-03-06", 4100, "northwind")), Today: "2027-03-30"}
	if got := told(p.Match("2027-03-01", "2027-03-31")); !slices.Equal(got, []string{"03-05 due maybe=p", "03-05 late"}) {
		t.Errorf("two lines: got %q", got)
	}
	// What is asked about is not alerted.
	p = Plan{Lines: []Line{broadband}, Accounts: readAccount(paid("p", "2027-03-06", 5800)), Today: "2027-03-15"}
	if got := p.Late(); len(got) != 0 {
		t.Errorf("alerts: %+v", got)
	}
}

func TestADayFromBeforeItsLineWasMadeTakesNoQuestionFromAnother(t *testing.T) {
	t.Parallel()
	added, older := monthly5("broadband", "Broadband", 5800), monthly5("allotment", "Allotment", 5200)
	added.Varies, older.Varies, added.Created = true, true, "2027-03-10"
	accounts := readAccount(out("p", "2027-03-06", 5700, "northwind"))
	p := Plan{Lines: []Line{added, older}, Accounts: accounts, Today: "2027-03-30"}
	if got := told(p.Match("2027-03-01", "2027-03-31")); !slices.Equal(got, []string{"03-05 due", "03-05 due maybe=p"}) {
		t.Errorf("got %q", got)
	}
	// A one-off is often added after its month, to find out whether it was paid.
	once := Line{ID: "lamp", Name: "Lamp", Amount: 5800, Varies: true, Every: model.EveryOnce, Start: "2027-02-01", Account: "a", Created: "2027-03-10"}
	p = Plan{Lines: []Line{once}, Accounts: accounts, Today: "2027-03-30"}
	if got := told(p.Match("2027-02-01", "2027-02-28")); !slices.Equal(got, []string{"02-28 due maybe=p"}) {
		t.Errorf("a one-off: got %q", got)
	}
}

func TestANoToOnePaymentLeavesALaterOneToPayTheTime(t *testing.T) {
	t.Parallel()
	broadband := monthly5("broadband", "Broadband", 5200)
	broadband.Varies = true
	refused := out("p", "2027-03-06", 5800, "northwind")
	no := []Tick{{Line: "broadband", Due: "2027-03-05", Day: "2027-03-06"}}
	for name, c := range map[string]struct {
		later Payment
		ticks []Tick
		want  string
	}{
		"one that names the line":   {out("q", "2027-03-12", 5200, "example broadband"), no, "03-05 paid q 5200 bank"},
		"one of about the amount":   {out("q", "2027-03-12", 5600, "northwind"), no, "03-05 due maybe=q"},
		"none of an earlier day":    {out("q", "2027-03-04", 5200, "example broadband"), no, "03-05 late hand"},
		"not paid, with no payment": {out("q", "2027-03-12", 5200, "example broadband"), []Tick{{Line: "broadband", Due: "2027-03-05"}}, "03-05 late"},
	} {
		p := Plan{Lines: []Line{broadband}, Accounts: readAccount(refused, c.later), Ticks: c.ticks, Today: "2027-03-30"}
		want := strings.TrimSuffix(c.want, " hand")
		if got := told(p.Match("2027-03-01", "2027-03-31"))[0]; got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}
