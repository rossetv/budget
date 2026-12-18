package model

import (
	"fmt"
	"time"
)

// Date is a calendar day written 2006-01-02, so that dates sort and compare as text.
// The zero value means no date. Its methods are for valid dates: check text from outside with ParseDate.
type Date string

// ParseDate accepts only a real day written 2006-01-02.
func ParseDate(s string) (Date, error) {
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return "", fmt.Errorf("not a date: %w", err)
	}
	return Date(s), nil
}

// DateOf gives the day of t in t's own time zone.
func DateOf(t time.Time) Date { return Date(t.Format(time.DateOnly)) }

// AddDays steps forward, or back when n is negative.
func (d Date) AddDays(n int) Date { return DateOf(d.utc().AddDate(0, 0, n)) }

// DaysTo counts the days from d to other, negative when other is earlier.
func (d Date) DaysTo(other Date) int {
	return int(other.utc().Sub(d.utc()) / (24 * time.Hour))
}

func (d Date) Weekday() time.Weekday { return d.utc().Weekday() }

// Days are counted in UTC, where each has 24 hours whatever the clocks do.
func (d Date) utc() time.Time {
	t, _ := time.Parse(time.DateOnly, string(d))
	return t
}
