package planner

import (
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestTheLateOnesToAlert(t *testing.T) {
	t.Parallel()
	// 5 March 2027 is a Friday.
	cases := map[string]struct {
		today, created, read model.Date
		want                 bool
	}{
		"not after the weekend alone":         {"2027-03-08", "2027-01-01", "2027-03-08", false},
		"not on the second working day":       {"2027-03-09", "2027-01-01", "2027-03-09", false},
		"on the third working day":            {"2027-03-10", "2027-01-01", "2027-03-10", true},
		"still on the 14th day":               {"2027-03-19", "2027-01-01", "2027-03-19", true},
		"no longer on the 15th":               {"2027-03-20", "2027-01-01", "2027-03-20", false},
		"a line made on the due day":          {"2027-03-10", "2027-03-05", "2027-03-10", true},
		"not for a day before the line was":   {"2027-03-10", "2027-03-06", "2027-03-10", false},
		"not when the account cannot say yet": {"2027-03-10", "2027-01-01", "2027-03-05", false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			line := monthly5("rent", "Rent", 100)
			line.Created = c.created
			p := Plan{Lines: []Line{line}, Accounts: map[string]Account{"a": {Read: c.read}}, Today: c.today}
			var want []Overdue
			if c.want {
				want = []Overdue{{"rent", "Rent", "2027-03-05", false}}
			}
			if got := p.Late(); !slices.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestADayThatWasPastWhenTheLineGotItIsNeverLate(t *testing.T) {
	t.Parallel()
	notPaid := []Tick{{Line: "rent", Due: "2027-03-05"}}
	for name, c := range map[string]struct {
		changed model.Date
		byHand  bool
		ticks   []Tick
		want    State
	}{
		"at the bank":            {"2027-03-06", false, nil, StateDue},
		"ticked by hand":         {"2027-03-06", true, nil, StateDue},
		"said not to be paid":    {"2027-03-06", false, notPaid, StateDue},
		"changed on the due day": {"2027-03-05", false, nil, StateLate},
		"never changed":          {"", false, nil, StateLate},
	} {
		line := monthly5("rent", "Rent", 100)
		line.Changed, line.ByHand = c.changed, c.byHand
		p := Plan{Lines: []Line{line}, Accounts: map[string]Account{"a": {Read: "2027-03-10"}}, Ticks: c.ticks, Today: "2027-03-10"}
		state, alerted := p.Match("2027-03-01", "2027-03-31")[0][0].State, len(p.Late()) != 0
		if state != c.want || alerted != (c.want == StateLate) {
			t.Errorf("%s: %s, alerted %v", name, state, alerted)
		}
	}
}

func TestWorkingDaysAreCountedOnlyAsFarAsTheAccountWasRead(t *testing.T) {
	t.Parallel()
	// Due on Friday 5 March 2027, today Wednesday 10.
	line := monthly5("rent", "Rent", 100)
	cases := map[string]struct {
		read  model.Date
		ticks []Tick
		want  int
	}{
		"read on the Saturday":                                {"2027-03-06", nil, 0},
		"read on the second working day":                      {"2027-03-09", nil, 0},
		"read on the third":                                   {"2027-03-10", nil, 1},
		"the person's word that it was not waits for no read": {"2027-03-06", []Tick{{Line: "rent", Due: "2027-03-05"}}, 1},
	}
	for name, c := range cases {
		p := Plan{Lines: []Line{line}, Accounts: map[string]Account{"a": {Read: c.read}}, Ticks: c.ticks, Today: "2027-03-10"}
		if got := p.Late(); len(got) != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestAWindowThatOpensBeforeWhatCanBeSeenIsNeverLate(t *testing.T) {
	t.Parallel()
	// The window of 5 March opens on 23 February, and the account is visible from 3 March.
	line := monthly5("rent", "Rent", 100)
	accounts := map[string]Account{"a": {From: "2027-03-03", Read: "2027-03-10"}}
	// Until the due day has passed it is due, whatever came earlier.
	for today, want := range map[model.Date]State{"2027-03-04": StateDue, "2027-03-05": StateDue, "2027-03-06": StateUnknown, "2027-03-10": StateUnknown} {
		p := Plan{Lines: []Line{line}, Accounts: accounts, Today: today}
		if got := p.Match("2027-03-01", "2027-03-31")[0][0].State; got != want {
			t.Errorf("%s: got %s, want %s", today, got, want)
		}
		if got := p.Late(); got != nil {
			t.Errorf("%s: alerts %v", today, got)
		}
	}
}
