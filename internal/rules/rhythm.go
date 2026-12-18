package rules

import (
	"errors"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// shift is how far a bank moves a payment that falls on a weekend or a holiday.
func shift(e model.Length) int {
	switch e {
	case model.Weekly:
		return 2
	case model.Monthly:
		return 4
	}
	return 0
}

func validRhythm(r model.Rhythm) error {
	switch {
	case r.Every == model.Daily && r.Day == 0,
		r.Every == model.Weekly && r.Day >= 1 && r.Day <= 7,
		r.Every == model.Monthly && r.Day >= 1 && r.Day <= 31:
		return nil
	}
	return errors.New("rules: no such rhythm")
}

func weekdayNumber(d model.Date) int { return (int(d.Weekday())+6)%7 + 1 }

func dateParts(d model.Date) (int, time.Month, int) {
	t, _ := time.Parse(time.DateOnly, string(d))
	return t.Date()
}

// monthDay is the day of a month that a rhythm's day stands for: its last day where the month is shorter.
func monthDay(year int, month time.Month, day int) model.Date {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return model.DateOf(first.AddDate(0, 0, min(day, last)-1))
}

// startOf gives the first day of the period that holds d.
func startOf(r model.Rhythm, d model.Date) model.Date {
	switch r.Every {
	case model.Weekly:
		return d.AddDays(-((weekdayNumber(d) - r.Day + 7) % 7))
	case model.Monthly:
		y, m, _ := dateParts(d)
		if s := monthDay(y, m, r.Day); s <= d {
			return s
		}
		return monthDay(y, m-1, r.Day)
	}
	return d
}

// nextStart gives the first day of the period after the one that holds d.
func nextStart(r model.Rhythm, d model.Date) model.Date {
	switch r.Every {
	case model.Weekly:
		return startOf(r, d).AddDays(7)
	case model.Monthly:
		y, m, _ := dateParts(startOf(r, d))
		return monthDay(y, m+1, r.Day)
	}
	return d.AddDays(1)
}

// slotOf gives the first day of the period a payment on d belongs to, allowing for a weekend or a holiday.
func slotOf(r model.Rhythm, d model.Date) (model.Date, bool) {
	s := startOf(r, d)
	if n := nextStart(r, d); d.DaysTo(n) < s.DaysTo(d) {
		s = n
	}
	return s, abs(s.DaysTo(d)) <= shift(r.Every)
}

// run is a rhythm a payment came in, from the first day it came in it.
type run struct {
	model.Rhythm
	since model.Date
}

// runsOf finds every rhythm a payment came in, so that one that moves for good to another day keeps the periods
// it brought before. Each rhythm found takes the days that fit it, and the next is looked for in the days left.
func runsOf(days []model.Date) []run {
	var out []run
	for {
		r, ok := rhythmOf(days)
		if !ok {
			return out
		}
		var left []model.Date
		since := model.Date("")
		for _, d := range days {
			if _, fits := slotOf(r, d); !fits {
				left = append(left, d)
			} else if since == "" {
				since = d
			}
		}
		out = append(out, run{r, since})
		days = left
	}
}

// rhythmOf finds how a payment repeats, from the days it came on: every day, on one weekday or on one day of the
// month, each the day it came on most often, the earliest of equals. It must have come three times, mostly one
// period apart, so that a fortnightly or a monthly habit is not taken for a weekly one.
func rhythmOf(days []model.Date) (model.Rhythm, bool) {
	weekdays, monthDays := map[int]int{}, map[int]int{}
	for _, d := range days {
		weekdays[weekdayNumber(d)]++
		_, _, day := dateParts(d)
		monthDays[day]++
	}
	for _, r := range []model.Rhythm{{Every: model.Daily}, {Every: model.Weekly, Day: mostOften(weekdays)}, {Every: model.Monthly, Day: mostOften(monthDays)}} {
		if repeats(r, days) {
			return r, true
		}
	}
	return model.Rhythm{}, false
}

func mostOften(count map[int]int) int {
	best := 0
	for day, n := range count {
		if n > count[best] || n == count[best] && day < best {
			best = day
		}
	}
	return best
}

func repeats(r model.Rhythm, days []model.Date) bool {
	var slots []model.Date
	for _, d := range days {
		if s, ok := slotOf(r, d); ok && (len(slots) == 0 || slots[len(slots)-1] != s) {
			slots = append(slots, s)
		}
	}
	if len(slots) < regularTimes {
		return false
	}
	running, run, longest := 0, 1, 1
	for i := 1; i < len(slots); i++ {
		if nextStart(r, slots[i-1]) == slots[i] {
			running, run = running+1, run+1
		} else {
			run = 1
		}
		longest = max(longest, run)
	}
	return longest >= regularTimes && running*2 >= len(slots)-1
}
