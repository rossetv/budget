package model

import "testing"

func TestDaysAreCountedAcrossAClockChange(t *testing.T) {
	// Clocks go forward in Europe on 28 March 2027.
	start := Date("2027-03-22")
	if got := start.AddDays(7); got != "2027-03-29" {
		t.Errorf("a week later is %s", got)
	}
	if got := start.DaysTo("2027-03-29"); got != 7 {
		t.Errorf("counted %d days", got)
	}
	if got := Date("2027-03-29").DaysTo(start); got != -7 {
		t.Errorf("counted %d days back", got)
	}
}

func TestADateFromOutsideMustBeARealDay(t *testing.T) {
	for _, s := range []string{"", "2027-02-30", "2027-2-3", "2027-02-03T10:00:00Z"} {
		if _, err := ParseDate(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
