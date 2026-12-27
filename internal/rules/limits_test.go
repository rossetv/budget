package rules

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestLimitWindowFollowsAWeeklyPeriodForAWeekAndTheCalendarForAMonth(t *testing.T) {
	f, l := LimitWindow(model.LimitWeek, "2026-03-27", model.Period{First: "2026-03-25", Last: "2026-03-31", Every: model.Weekly})
	if f != "2026-03-25" || l != "2026-03-31" {
		t.Errorf("week = %s..%s", f, l)
	}
	for day, want := range map[model.Date][2]model.Date{
		"2026-03-27": {"2026-03-01", "2026-03-31"},
		"2026-02-10": {"2026-02-01", "2026-02-28"},
		"2028-02-29": {"2028-02-01", "2028-02-29"},
		"2026-12-31": {"2026-12-01", "2026-12-31"},
	} {
		f, l := LimitWindow(model.LimitMonth, day, model.Period{First: "2026-03-25", Last: "2026-03-31", Every: model.Weekly})
		if f != want[0] || l != want[1] {
			t.Errorf("month of %s = %s..%s, want %s..%s", day, f, l, want[0], want[1])
		}
	}
}

func TestAWeekLimitRunsMondayToSundayUnlessTheBudgetRunsByTheWeek(t *testing.T) {
	for _, every := range []model.Length{model.Monthly, model.Daily, ""} {
		// 2026-03-29 is a Sunday and 2026-03-30 a Monday.
		for day, want := range map[model.Date][2]model.Date{
			"2026-03-29": {"2026-03-23", "2026-03-29"},
			"2026-03-30": {"2026-03-30", "2026-04-05"},
		} {
			f, l := LimitWindow(model.LimitWeek, day, model.Period{First: "2026-03-25", Last: "2026-04-24", Every: every})
			if f != want[0] || l != want[1] {
				t.Errorf("%q: week of %s = %s..%s, want %s..%s", every, day, f, l, want[0], want[1])
			}
		}
	}
}

func TestLimitFiguresWarnAtEightyPercentAndGoOverAbove100(t *testing.T) {
	const first, last = model.Date("2026-03-01"), model.Date("2026-03-31")
	for _, c := range []struct {
		spent model.Cents
		want  model.LimitState
	}{
		{0, model.LimitOK},
		{9599, model.LimitOK},
		{9600, model.LimitCaution},
		{12000, model.LimitCaution},
		{12001, model.LimitOver},
	} {
		if got := LimitFigures(12000, c.spent, first, last, "2026-03-21").State; got != c.want {
			t.Errorf("spent %d: state %s, want %s", c.spent, got, c.want)
		}
	}
}

func TestLimitFiguresForecastAMonthLimitOn21stOf31Days(t *testing.T) {
	row := LimitFigures(12000, 9600, "2026-03-01", "2026-03-31", "2026-03-21")
	// 9600 over 21 days is 14171 over 31, which is 2171 past the limit.
	if *row.Left != 2400 || row.Forecast != 14171 || !row.Over || row.State != model.LimitCaution {
		t.Errorf("row = %+v", row)
	}
	if want := 21.0 / 31.0; row.Pace != want {
		t.Errorf("pace = %v, want %v", row.Pace, want)
	}
	if row.Last != "2026-03-31" {
		t.Errorf("last = %s", row.Last)
	}
}

func TestLimitFiguresOnTheFirstAndLastDay(t *testing.T) {
	first := LimitFigures(12000, 500, "2026-03-01", "2026-03-31", "2026-03-01")
	if first.Forecast != 15500 || first.Pace != 1.0/31.0 {
		t.Errorf("first day = %+v", first)
	}
	last := LimitFigures(12000, 11000, "2026-03-01", "2026-03-31", "2026-03-31")
	if last.Forecast != 11000 || last.Pace != 1 || last.Over {
		t.Errorf("last day = %+v", last)
	}
}

func TestLimitFiguresWithNothingSpentLeavesAllOfIt(t *testing.T) {
	row := LimitFigures(12000, 0, "2026-03-01", "2026-03-31", "2026-03-10")
	if *row.Left != 12000 || row.Forecast != 0 || row.Over || row.State != model.LimitOK {
		t.Errorf("row = %+v", row)
	}
}

func TestLimitFiguresOverASevenDayWeek(t *testing.T) {
	// Day 3 of 7: 3000 spent forecasts 7000, under 8000.
	row := LimitFigures(8000, 3000, "2026-03-25", "2026-03-31", "2026-03-27")
	if row.Forecast != 7000 || row.Over || row.Pace != 3.0/7.0 {
		t.Errorf("row = %+v", row)
	}
}

func TestLimitFiguresForAWindowBackToFrontAreOneDayAndDoNotPanic(t *testing.T) {
	row := LimitFigures(1000, 400, "2026-03-10", "2026-03-05", "2026-03-07")
	if row.Forecast != 400 || row.Pace != 1 || *row.Left != 600 {
		t.Errorf("row = %+v", row)
	}
}
