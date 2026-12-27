package planner

import (
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// sameMoney converts nothing: every line is in the person's own currency, but the pound, which has no rate.
func sameMoney(amount model.Cents, currency string) (model.Cents, bool) {
	switch currency {
	case "USD":
		return amount / 2, true
	case "GBP":
		return 0, false
	}
	return amount, true
}

type sums struct{ left, in, out, paid, toPay, toArrive model.Cents }

func sumsOf(m Month) sums { return sums{m.Left, m.In, m.Out, m.Paid, m.ToPay, m.ToArrive} }

func TestASharedLineCountsItsPartEveryMonth(t *testing.T) {
	t.Parallel()
	boiler := Line{ID: "b", Name: "Boiler service", Amount: 90000, Currency: "EUR", Every: model.EveryYear, Start: "2027-09-01", Account: "a"}
	payment := out("p", "2027-09-12", 94000, "boiler service")
	cases := map[string]struct {
		today model.Date
		state State
		want  sums
	}{
		"a month before":                    {"2027-03-15", StateAside, sums{left: -7500, out: 7500, toPay: 7500}},
		"its month, before it is paid":      {"2027-09-02", StateDue, sums{left: -7500, out: 7500, toPay: 7500}},
		"its month, paid more than planned": {"2027-09-15", StatePaid, sums{left: -7500, out: 7500, paid: 7500}},
		"the month after":                   {"2027-10-15", StateAside, sums{left: -7500, out: 7500, toPay: 7500}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := Plan{Lines: []Line{boiler}, Accounts: readAccount(), Today: c.today}
			if c.today >= payment.Day {
				p.Accounts = readAccount(payment)
			}
			m := p.Month(sameMoney)
			if got := sumsOf(m); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
			if got := m.Lines[0].State; got != c.state {
				t.Errorf("state %s, want %s", got, c.state)
			}
		})
	}
}

func TestAPartIsRoundedHalfUp(t *testing.T) {
	t.Parallel()
	cases := []struct {
		every        model.PlanEvery
		amount, want model.Cents
	}{
		{model.EveryThreeMonths, 100, 33}, {model.EveryThreeMonths, 101, 34}, {model.EveryYear, 90, 8}, {model.EveryYear, 89, 7},
	}
	for _, c := range cases {
		m := Plan{Lines: []Line{{Amount: c.amount, Every: c.every, Start: "2027-09-01"}}, Today: "2027-03-15"}.Month(sameMoney)
		if m.Out != c.want {
			t.Errorf("%d every %s: got %d, want %d", c.amount, c.every, m.Out, c.want)
		}
	}
}

func TestTheMonthsSums(t *testing.T) {
	t.Parallel()
	line := func(id string, incoming bool, amount model.Cents, currency string) Line {
		l := monthly5(id, id, amount)
		l.Incoming, l.Currency = incoming, currency
		return l
	}
	salary := line("salary", true, 200000, "EUR")
	salary.Monthday = 31
	weekly := Line{ID: "w", Name: "Pocket money", Amount: 1000, Currency: "USD", Every: model.EveryWeek, Weekday: 1, Account: "a"}
	once := Line{ID: "o", Name: "o", Amount: 5000, Currency: "EUR", Every: model.EveryOnce, Start: "2027-06-01"}
	p := Plan{
		Lines: []Line{line("rent", false, 115000, "EUR"), salary, weekly, line("pounds", false, 700, "GBP"), once},
		Accounts: readAccount(
			out("r", "2027-03-05", 115210, ""),
			out("a", "2027-03-01", 1000, ""), out("b", "2027-03-08", 1200, "pocket money"),
		),
		Today: "2027-03-16",
	}
	m := p.Month(sameMoney)
	// Weekly, in halves: 1000 and 1200 paid, three Mondays of 1000 to come.
	want := sums{left: 200000 - 115210 - 2600, in: 200000, out: 115210 + 2600, paid: 115210 + 1100, toPay: 1500, toArrive: 200000}
	if got := sumsOf(m); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if !slices.Equal(m.LeftOut, []string{"pounds"}) || m.Lines[3].CountsNow != nil {
		t.Errorf("left out %q", m.LeftOut)
	}
	if got := m.Lines[2]; got.Counts != 5200 || *got.CountsNow != 2600 || len(got.Times) != 5 || got.State != StateLate {
		t.Errorf("weekly %+v", got)
	}
	if got := m.Lines[4]; got.State != StateOtherMonth || got.Counts != 0 {
		t.Errorf("once %+v", got)
	}
}

func TestASalaryPaidBeforeChristmasArrivesForThe31st(t *testing.T) {
	t.Parallel()
	salary := Line{ID: "s", Name: "Salary", Incoming: true, Amount: 200000, Every: model.EveryMonth, Monthday: 31, Account: "a"}
	accounts := readAccount(Payment{ID: "p", Day: "2027-12-21", Amount: 200000})
	m := Plan{Lines: []Line{salary}, Accounts: accounts, Today: "2027-12-22"}.Month(sameMoney)
	if m.Lines[0].State != StatePaid || m.In != 200000 || m.ToArrive != 0 {
		t.Errorf("got %s, %+v", m.Lines[0].State, sumsOf(m))
	}
}

func TestALineSaysWhyItsAccountCannotTell(t *testing.T) {
	t.Parallel()
	unread := monthly5("a", "One", 100)
	gone := monthly5("b", "Two", 100)
	gone.Account = "b"
	m := Plan{Lines: []Line{unread, gone}, Accounts: map[string]Account{"a": {Read: "2027-03-02"}}, Today: "2027-03-20"}.Month(sameMoney)
	if got := m.Lines[0]; got.NotReadSince != "2027-03-02" || got.AccountGone || got.State != StateUnknown {
		t.Errorf("unread: %+v", got)
	}
	if got := m.Lines[1]; got.NotReadSince != "" || !got.AccountGone || got.State != StateUnknown {
		t.Errorf("gone: %+v", got)
	}
}

// Both can be stored: a tick keeps its due day when the line's start is changed, and a monthly line can lack its day.
func TestAMonthWithADayThatNoLongerFallsDue(t *testing.T) {
	t.Parallel()
	moved := Line{ID: "m", Name: "Moved", Amount: 100, Every: model.EveryFourWeeks, Start: "2027-06-04", Account: "a"}
	dayless := Line{ID: "d", Name: "Dayless", Amount: 100, Every: model.EveryMonth, Account: "a"}
	p := Plan{
		Lines:    []Line{moved, dayless},
		Accounts: readAccount(out("p", "2027-03-05", 100, "")),
		Ticks:    []Tick{{Line: "m", Due: "2027-03-05", Paid: true}},
		Today:    "2027-03-16",
	}
	m := p.Month(sameMoney)
	for i, got := range m.Lines {
		if got.State != StateOtherMonth || got.Counts != 0 {
			t.Errorf("line %d: %+v", i, got)
		}
	}
}

func TestAnAmountPaidInAnotherCurrencyCountsAsThatCurrency(t *testing.T) {
	t.Parallel()
	tick := func(made string, inLine *model.Cents) Month {
		p := Plan{Lines: []Line{monthly5("g", "Gym", 1000)}, Accounts: readAccount(out("p", "2027-04-05", 300, "gym")), Today: "2027-04-20",
			Ticks: []Tick{{Line: "g", Due: "2027-04-05", Paid: true, Amount: cents(300), Made: made, InLine: inLine}}}
		return p.Month(sameMoney)
	}
	m := tick("USD", cents(140))
	// The payment of 300 in the line's currency is not the 300 dollars that were paid.
	if got := m.Lines[0].Times[0]; got.Payment != "" || *got.Amount != 140 || *got.Over != -860 || m.Paid != 150 {
		t.Errorf("got %+v, paid %d", got, m.Paid)
	}
	m = tick("GBP", nil)
	if got := m.Lines[0].Times[0]; got.Payment != "" || got.Amount != nil || got.Over != nil || got.State != StatePaid ||
		m.Lines[0].CountsNow != nil || !slices.Equal(m.LeftOut, []string{"Gym"}) {
		t.Errorf("got %+v, left out %v", got, m.LeftOut)
	}
}

func TestATimeOfAnAccountThatCannotBeSeenIsUnknownUnlessThePersonSaid(t *testing.T) {
	t.Parallel()
	gone := monthly5("rent", "Rent", 100)
	gone.Account = "gone"
	cases := map[string]struct {
		ticks []Tick
		want  State
		alert int
	}{
		"nothing said":  {nil, StateUnknown, 0},
		"said not paid": {[]Tick{{Line: "rent", Due: "2027-03-05"}}, StateLate, 1},
	}
	for name, c := range cases {
		p := Plan{Lines: []Line{gone}, Ticks: c.ticks, Today: "2027-03-12"}
		if got := p.Match("2027-03-01", "2027-03-31")[0][0].State; got != c.want || len(p.Late()) != c.alert {
			t.Errorf("%s: got %s, alerted %v", name, got, p.Late())
		}
	}
}

func TestATimeThatWasPastWhenTheLineWasMadeIsNotLate(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		byHand bool
		paid   []Payment
		want   State
	}{
		"ticked by hand":                     {true, nil, StateDue},
		"at the bank":                        {false, nil, StateDue},
		"at the bank, and paid all the same": {false, []Payment{out("p", "2027-03-05", 100, "")}, StatePaid},
	} {
		line := monthly5("rent", "Rent", 100)
		line.ByHand, line.Created = c.byHand, "2027-03-10"
		accounts := map[string]Account{"a": {From: "2026-01-01", Read: "2027-03-12", Payments: c.paid}}
		got := Plan{Lines: []Line{line}, Accounts: accounts, Today: "2027-03-12"}.Month(sameMoney).Lines[0]
		if got.State != c.want {
			t.Errorf("%s: %s, want %s", name, got.State, c.want)
		}
	}
}

func TestALateTimeOfTheMonthBeforeStaysOnItsLineWhileItIsAlerted(t *testing.T) {
	t.Parallel()
	rent := monthly5("rent", "Rent", 100)
	rent.Monthday, rent.Created = 28, "2027-01-01"
	newer := rent
	newer.Created = "2027-03-01"
	for today, want := range map[model.Date]int{"2027-03-14": 1, "2027-03-15": 0} {
		p := Plan{Lines: []Line{rent, newer}, Accounts: map[string]Account{"a": {Read: today}}, Today: today}
		m := p.Month(sameMoney)
		if got := m.Lines[0]; len(got.LateBefore) != want || len(m.Lines[1].LateBefore) != 0 {
			t.Errorf("%s: %+v, %+v", today, got, m.Lines[1])
		}
	}
}

func TestAOneOffOfAPastMonthStaysUntilItIsPaid(t *testing.T) {
	t.Parallel()
	once := Line{ID: "o", Name: "Sofa", Amount: 100, Currency: "EUR", Every: model.EveryOnce, Start: "2026-05-01", Account: "a", Created: "2026-04-01"}
	addedLater := once
	addedLater.Created = "2027-03-01"
	byHand := once
	byHand.ByHand = true
	cases := map[string]struct {
		line     Line
		from     model.Date // of the account
		payments []Payment
		ticks    []Tick
		want     State // of its late time; empty when it has none
	}{
		"not paid":                                 {once, "2026-01-01", nil, nil, StateLate},
		"added after its day":                      {addedLater, "2026-01-01", nil, nil, StateLate},
		"ticked by hand, not yet":                  {byHand, "2026-01-01", nil, nil, StateLate},
		"before what can be seen of the account":   {once, "2026-06-01", nil, nil, StateUnknown},
		"paid at the bank":                         {once, "2026-01-01", []Payment{out("p", "2026-05-20", 100, "")}, nil, ""},
		"paid by hand":                             {byHand, "2026-01-01", nil, []Tick{{Line: "o", Due: "2026-05-31", Paid: true}}, ""},
		"said not to be paid by the found payment": {once, "2026-01-01", []Payment{out("p", "2026-05-20", 100, "")}, []Tick{{Line: "o", Due: "2026-05-31"}}, StateLate},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			accounts := map[string]Account{"a": {From: c.from, Read: "2027-03-10", Payments: c.payments}}
			p := Plan{Lines: []Line{c.line}, Accounts: accounts, Ticks: c.ticks, Today: "2027-03-10"}
			m := p.Month(sameMoney)
			got := m.Lines[0]
			var state State
			if len(got.LateBefore) == 1 && got.LateBefore[0].Due == "2026-05-31" {
				state = got.LateBefore[0].State
			}
			if state != c.want || got.State != StateOtherMonth || len(got.Times) != 0 || sumsOf(m) != (sums{}) || len(p.Late()) != 0 {
				t.Errorf("got %+v, sums %+v, alerted %v", got, sumsOf(m), p.Late())
			}
		})
	}
}

func TestAOneOffSaidPaidDoesNotStretchHowFarBackIsLooked(t *testing.T) {
	t.Parallel()
	once := func(id string, start model.Date) Line {
		return Line{ID: id, Name: id, Amount: 100, Every: model.EveryOnce, Start: start}
	}
	p := Plan{
		Lines: []Line{once("paid", "2025-01-01"), once("said not", "2026-05-01"), once("open", "2026-06-01"), once("to come", "2027-06-01")},
		Ticks: []Tick{{Line: "paid", Due: "2025-01-31", Paid: true}, {Line: "said not", Due: "2026-05-31"}},
		Today: "2027-03-10",
	}
	if got := p.OldestPastOneOff(); got != "2026-05-01" {
		t.Errorf("oldest %q", got)
	}
}

func TestALinesTimesAddUpToWhatItCounts(t *testing.T) {
	t.Parallel()
	weekly := Line{ID: "w", Name: "Club", Amount: 1006, Currency: "USD", Every: model.EveryWeek, Weekday: 1, Account: "a"}
	var payments []Payment
	for _, day := range []model.Date{"2027-03-01", "2027-03-08", "2027-03-15", "2027-03-22"} {
		payments = append(payments, out(string(day), day, 1006, ""))
	}
	// Each 10.06 is 9.05 when rounded down.
	nineTenths := func(a model.Cents, _ string) (model.Cents, bool) { return a * 9 / 10, true }
	m := Plan{Lines: []Line{weekly}, Accounts: readAccount(payments...), Today: "2027-03-23"}.Month(nineTenths)
	if got := *m.Lines[0].CountsNow; got != 5*905 || m.Paid != 4*905 || m.ToPay != 905 {
		t.Errorf("counts %d, paid %d, to pay %d", got, m.Paid, m.ToPay)
	}
}
