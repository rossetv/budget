package rules

import "github.com/rossetv/budget/internal/model"

// LimitWindow gives the first and last day a limit runs on the given day. A week limit takes the budget's
// period when that runs by the week, else Monday to Sunday; a month limit takes the calendar month.
func LimitWindow(every model.LimitEvery, day model.Date, period model.Period) (first, last model.Date) {
	if every == model.LimitWeek {
		if period.Every == model.Weekly {
			return period.First, period.Last
		}
		first = day.AddDays(1 - weekdayNumber(day))
		return first, first.AddDays(6)
	}
	first = day[:len(day)-2] + "01"
	next := first.AddDays(31)
	return first, (next[:len(next)-2] + "01").AddDays(-1)
}

// LimitFigures fills the money and pace of a limit row for the window first..last as of today.
// Today counts as a day gone; a today outside the window is held to its nearest end.
func LimitFigures(limit, spent model.Cents, first, last, today model.Date) model.LimitRow {
	days := max(first.DaysTo(last)+1, 1)
	elapsed := min(max(first.DaysTo(today)+1, 1), days)

	left := limit - spent
	row := model.LimitRow{
		Limit: limit,
		Spent: spent,
		Left:  &left,
		Pace:  float64(elapsed) / float64(days),
		Last:  last,
	}
	// Rounded half up, in integers.
	row.Forecast = (spent*model.Cents(days) + model.Cents(elapsed)/2) / model.Cents(elapsed)
	row.Over = row.Forecast > limit

	switch {
	case spent > limit:
		row.State = model.LimitOver
	case spent*100 >= limit*80:
		row.State = model.LimitCaution
	default:
		row.State = model.LimitOK
	}
	return row
}
