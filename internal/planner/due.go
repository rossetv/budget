package planner

import (
	"time"

	"github.com/rossetv/budget/internal/model"
)

// InAMonth says that the line is due in a month rather than on a day; its due time is that month's last day.
func (l Line) InAMonth() bool {
	return l.Every == model.EveryThreeMonths || l.Every == model.EveryYear || l.Every == model.EveryOnce
}

// Due gives the line's due times from one day to another, both included, in order.
func (l Line) Due(from, to model.Date) []model.Date {
	switch l.Every {
	case model.EveryWeek:
		weekday := (int(from.Weekday())+6)%7 + 1
		return steps(from.AddDays((l.Weekday-weekday+7)%7), to, 7)
	case model.EveryTwoWeeks, model.EveryFourWeeks:
		if l.Start == "" {
			return nil
		}
		n := 14
		if l.Every == model.EveryFourWeeks {
			n = 28
		}
		first := l.Start
		if first < from {
			first = first.AddDays((first.DaysTo(from) + n - 1) / n * n)
		}
		return steps(first, to, n)
	case model.EveryMonth:
		if l.Monthday < 1 {
			return nil
		}
		return monthly(from, from, to, 1, l.Monthday)
	case model.EveryThreeMonths:
		return monthly(l.Start, from, to, 3, 31)
	case model.EveryYear:
		return monthly(l.Start, from, to, 12, 31)
	case model.EveryOnce:
		return monthly(l.Start, from, min(to, lastOfMonth(l.Start)), 1, 31)
	}
	return nil
}

// DueIn gives the due times that belong to the month holding day.
func (l Line) DueIn(day model.Date) []model.Date {
	return l.Due(firstOfMonth(day), lastOfMonth(day))
}

// Window gives the first and last day on which a payment counts for the due time; ok is false for a day the line
// does not fall due on.
func (l Line) Window(due model.Date) (from, to model.Date, ok bool) {
	if len(l.Due(due, due)) == 0 {
		return "", "", false
	}
	var early int
	switch l.Every {
	case model.EveryWeek:
		// Late over a long weekend or early before one: the days shared by two weeks go to the nearer day.
		return due.AddDays(-3), due.AddDays(4), true
	case model.EveryTwoWeeks, model.EveryFourWeeks:
		early = 4
	case model.EveryMonth:
		early = 10
		// Pay is often brought forward by more than a bill ever is, as before Christmas.
		if l.Incoming {
			early = 14
		}
	default:
		return firstOfMonth(due).AddDays(-10), due.AddDays(45), true
	}
	// No line that is due on a day waits more than 31 days for its next one.
	for _, next := range l.Due(due.AddDays(1), due.AddDays(31)) {
		return due.AddDays(-early), next.AddDays(-early - 1), true
	}
	return "", "", false
}

func steps(first, to model.Date, days int) []model.Date {
	var out []model.Date
	for d := first; written(d) && d <= to; d = d.AddDays(days) {
		out = append(out, d)
	}
	return out
}

// monthly gives a day of every step-th month, counted from the month of start: its last day where the month is shorter.
func monthly(start, from, to model.Date, step, day int) []model.Date {
	if start == "" {
		return nil
	}
	var out []model.Date
	for m := firstOfMonth(start); written(m) && m <= to; m = monthsOn(m, step) {
		d := m.AddDays(min(day, m.DaysTo(lastOfMonth(m))+1) - 1)
		if d >= from && d <= to {
			out = append(out, d)
		}
	}
	return out
}

// written says that d is not past 9999-12-31, the last day that can be written.
func written(d model.Date) bool { return len(d) == len(time.DateOnly) }

// firstOfMonth leans on a day being written 2006-01-02.
func firstOfMonth(d model.Date) model.Date {
	if d == "" {
		return ""
	}
	return d[:8] + "01"
}

func lastOfMonth(d model.Date) model.Date {
	if d == "" {
		return ""
	}
	return monthsOn(firstOfMonth(d), 1).AddDays(-1)
}

// monthsOn steps from the first of a month to the first of a later one.
func monthsOn(first model.Date, months int) model.Date {
	t, _ := time.Parse(time.DateOnly, string(first))
	return model.DateOf(t.AddDate(0, months, 0))
}
