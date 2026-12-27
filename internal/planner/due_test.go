package planner

import (
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestDueTimes(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		line     Line
		from, to model.Date
		want     []model.Date
	}{
		"the 31st is the last day of February": {
			Line{Every: model.EveryMonth, Monthday: 31}, "2027-01-01", "2027-03-31",
			[]model.Date{"2027-01-31", "2027-02-28", "2027-03-31"},
		},
		"the 31st in a leap year": {
			Line{Every: model.EveryMonth, Monthday: 31}, "2028-02-01", "2028-02-29",
			[]model.Date{"2028-02-29"},
		},
		"a monthly day before the range starts is left out": {
			Line{Every: model.EveryMonth, Monthday: 5}, "2027-01-06", "2027-02-05",
			[]model.Date{"2027-02-05"},
		},
		"five Mondays": {
			Line{Every: model.EveryWeek, Weekday: 1}, "2027-03-01", "2027-03-31",
			[]model.Date{"2027-03-01", "2027-03-08", "2027-03-15", "2027-03-22", "2027-03-29"},
		},
		"Sunday": {
			Line{Every: model.EveryWeek, Weekday: 7}, "2027-03-01", "2027-03-14",
			[]model.Date{"2027-03-07", "2027-03-14"},
		},
		"every 2 weeks across a year end, not before the start": {
			Line{Every: model.EveryTwoWeeks, Start: "2026-12-18"}, "2026-12-01", "2027-01-31",
			[]model.Date{"2026-12-18", "2027-01-01", "2027-01-15", "2027-01-29"},
		},
		"every 4 weeks across a year end, from a range after the start": {
			Line{Every: model.EveryFourWeeks, Start: "2026-11-30"}, "2026-12-29", "2027-02-22",
			[]model.Date{"2027-01-25", "2027-02-22"},
		},
		"every 3 months from November": {
			Line{Every: model.EveryThreeMonths, Start: "2026-11-01"}, "2026-01-01", "2027-08-31",
			[]model.Date{"2026-11-30", "2027-02-28", "2027-05-31", "2027-08-31"},
		},
		"every year": {
			Line{Every: model.EveryYear, Start: "2027-09-01"}, "2026-01-01", "2029-08-31",
			[]model.Date{"2027-09-30", "2028-09-30"},
		},
		"once": {
			Line{Every: model.EveryOnce, Start: "2027-04-01"}, "2027-01-01", "2029-12-31",
			[]model.Date{"2027-04-30"},
		},
		"a range that ends before the month does": {
			Line{Every: model.EveryOnce, Start: "2027-04-01"}, "2027-04-01", "2027-04-29",
			nil,
		},
		"no start to count from": {Line{Every: model.EveryTwoWeeks}, "2027-01-01", "2027-12-31", nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := c.line.Due(c.from, c.to); !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestDueInAMonthTakesTheWholeMonthHoldingTheDay(t *testing.T) {
	t.Parallel()
	l := Line{Every: model.EveryWeek, Weekday: 1}
	want := []model.Date{"2027-02-01", "2027-02-08", "2027-02-15", "2027-02-22"}
	if got := l.DueIn("2027-02-17"); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestOnlyRarerLinesAreDueInAMonth(t *testing.T) {
	t.Parallel()
	for every, want := range map[model.PlanEvery]bool{
		model.EveryWeek: false, model.EveryTwoWeeks: false, model.EveryFourWeeks: false, model.EveryMonth: false,
		model.EveryThreeMonths: true, model.EveryYear: true, model.EveryOnce: true,
	} {
		if got := (Line{Every: every}).InAMonth(); got != want {
			t.Errorf("%s: got %v, want %v", every, got, want)
		}
	}
}

func TestWindows(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		line          Line
		due, from, to model.Date
	}{
		// A payment on 30 January falls in the window of 1 February.
		"monthly on the 1st":  {Line{Every: model.EveryMonth, Monthday: 1}, "2027-02-01", "2027-01-22", "2027-02-18"},
		"weekly":              {Line{Every: model.EveryWeek, Weekday: 1}, "2027-03-08", "2027-03-05", "2027-03-12"},
		"every 2 weeks":       {Line{Every: model.EveryTwoWeeks, Start: "2026-12-18"}, "2026-12-18", "2026-12-14", "2026-12-27"},
		"every 4 weeks":       {Line{Every: model.EveryFourWeeks, Start: "2026-12-18"}, "2027-01-15", "2027-01-11", "2027-02-07"},
		"in a month, 3 month": {Line{Every: model.EveryThreeMonths, Start: "2026-11-01"}, "2026-11-30", "2026-10-22", "2027-01-14"},
		"in a month, once":    {Line{Every: model.EveryOnce, Start: "2028-02-01"}, "2028-02-29", "2028-01-22", "2028-04-14"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if from, to, ok := c.line.Window(c.due); !ok || from != c.from || to != c.to {
				t.Errorf("got %s to %s, want %s to %s", from, to, c.from, c.to)
			}
		})
	}
}

func TestOnlyAWeeklyLinesWindowsOverlapAndOnlyRarerLinesLeaveGaps(t *testing.T) {
	t.Parallel()
	lines := []Line{
		{Every: model.EveryWeek, Weekday: 3},
		{Every: model.EveryTwoWeeks, Start: "2027-01-05"},
		{Every: model.EveryFourWeeks, Start: "2027-01-05"},
		{Every: model.EveryMonth, Monthday: 1},
		{Every: model.EveryMonth, Monthday: 29},
		{Every: model.EveryMonth, Monthday: 31},
		{Every: model.EveryMonth, Monthday: 1, Incoming: true},
		{Every: model.EveryMonth, Monthday: 31, Incoming: true},
		{Every: model.EveryThreeMonths, Start: "2027-01-01"},
		{Every: model.EveryYear, Start: "2027-02-01"},
	}
	for _, l := range lines {
		var last model.Date
		for _, due := range l.Due("2027-01-01", "2032-12-31") {
			from, to, _ := l.Window(due)
			switch {
			case due < from || due > to:
				t.Errorf("%s: %s is outside its window %s to %s", l.Every, due, from, to)
			case last != "" && l.Every == model.EveryWeek:
				if from != last {
					t.Errorf("weekly: the window from %s shares more or less than one day with the one to %s", from, last)
				}
			case last != "" && from <= last:
				t.Errorf("%s: the window from %s overlaps the one to %s", l.Every, from, last)
			case last != "" && !l.InAMonth() && from != last.AddDays(1):
				t.Errorf("%s: gap between %s and %s", l.Every, last, from)
			}
			last = to
		}
		if last == "" {
			t.Errorf("%s: never due", l.Every)
		}
	}
}

func TestADayThatIsNotDueHasNoWindow(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		line Line
		due  model.Date
	}{
		"before a four-weekly line starts": {Line{Every: model.EveryFourWeeks, Start: "2027-06-04"}, "2027-03-05"},
		"a monthly line with no day":       {Line{Every: model.EveryMonth}, "2027-02-28"},
		"another day of the month":         {Line{Every: model.EveryMonth, Monthday: 5}, "2027-03-06"},
		"another month than a yearly one":  {Line{Every: model.EveryYear, Start: "2027-09-01"}, "2027-03-31"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if from, to, ok := c.line.Window(c.due); ok {
				t.Errorf("got %s to %s", from, to)
			}
		})
	}
}
