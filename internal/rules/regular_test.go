package rules

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func buy(key string, amount model.Cents, days ...model.Date) []Purchase {
	var out []Purchase
	for _, d := range days {
		out = append(out, Purchase{Key: key, Name: key, Day: d, Amount: amount})
	}
	return out
}

func join(parts ...[]Purchase) []Purchase {
	var out []Purchase
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func only(t *testing.T, got []Regular) Regular {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("want one regular payment, got %+v", got)
	}
	return got[0]
}

const monday = model.Date("2026-12-21")

func TestAWeeklyPaymentOnOneWeekdayIsFound(t *testing.T) {
	g := only(t, FindRegular(buy("gym", 1500, "2026-11-30", "2026-12-07", "2026-12-14"), monday))
	if g.Cadence != model.CadenceWeekly || g.Rhythm.Day != 1 || g.Amount != 1500 || g.Next != "2026-12-21" || g.Flag != model.RegularNone || g.LastSeen != "2026-12-14" {
		t.Fatalf("got %+v", g)
	}
}

func TestTwiceDailyAndFortnightlyAreNotRegular(t *testing.T) {
	for name, days := range map[string][]model.Date{
		"twice":       {"2026-12-07", "2026-12-14"},
		"daily":       {"2026-12-14", "2026-12-15", "2026-12-16", "2026-12-17"},
		"fortnightly": {"2026-11-16", "2026-11-30", "2026-12-14"},
		"quarterly":   {"2026-03-15", "2026-06-15", "2026-09-15"},
	} {
		if got := FindRegular(buy("shop", 500, days...), monday); len(got) != 0 {
			t.Errorf("%s: found %+v", name, got)
		}
	}
}

func TestAMonthlyPriceRiseOnItsDayKeepsTheStream(t *testing.T) {
	before := FindRegular(buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15"), monday)
	after := FindRegular(join(buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15"), buy("tv", 1399, "2026-12-15")), monday)
	g := only(t, after)
	if g.Flag != model.RegularUp || g.Previous == nil || *g.Previous != 1199 || g.Amount != 1399 || g.Next != "2027-01-15" {
		t.Fatalf("got %+v", g)
	}
	if g.ID != only(t, before).ID {
		t.Error("the stream changed name with its price")
	}
}

func TestTheStreamIdHoldsNoDateOfThePayments(t *testing.T) {
	early := only(t, FindRegular(buy("tv", 1199, "2026-08-15", "2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15"), monday))
	late := only(t, FindRegular(buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15"), monday))
	if early.ID != late.ID {
		t.Errorf("the id follows the first day: %s, %s", early.ID, late.ID)
	}
	// A second stream at the same place, begun later, leaves the first one's id as it was.
	both := FindRegular(join(buy("tv", 1199, "2026-08-15", "2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15"), buy("tv", 900, "2026-10-20", "2026-11-20", "2026-12-20")), monday)
	if len(both) != 2 {
		t.Fatalf("got %+v", both)
	}
	for _, g := range both {
		if g.Amount == 1199 && g.ID != early.ID {
			t.Errorf("the older stream was renamed: %s, was %s", g.ID, early.ID)
		}
	}
}

func TestThePreviousPaymentCarriesItsRealDay(t *testing.T) {
	g := only(t, FindRegular(join(buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-13"), buy("tv", 1399, "2026-12-15")), monday))
	if g.Flag != model.RegularUp || g.PreviousDay != "2026-11-13" {
		t.Fatalf("got %+v", g)
	}
}

func TestAPriceFallIsDown(t *testing.T) {
	g := only(t, FindRegular(join(buy("tv", 1399, "2026-09-15", "2026-10-15", "2026-11-15"), buy("tv", 1199, "2026-12-15")), monday))
	if g.Flag != model.RegularDown || *g.Previous != 1399 {
		t.Fatalf("got %+v", g)
	}
}

func TestAVisitNearTheDayIsNotAPriceChange(t *testing.T) {
	cases := map[string][]Purchase{
		"off the day":          join(buy("tv", 1199, "2026-12-15"), buy("tv", 2500, "2026-12-17")),
		"usual one comes late": join(buy("tv", 1199, "2026-12-17"), buy("tv", 2500, "2026-12-15")),
		"on the day, as well":  join(buy("tv", 1199, "2026-12-15"), buy("tv", 2500, "2026-12-15")),
	}
	for name, extra := range cases {
		g := only(t, FindRegular(join(buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15"), extra), monday))
		if g.Flag != model.RegularNone || g.Amount != 1199 {
			t.Errorf("%s: got %+v", name, g)
		}
	}
}

func TestTwoSubscriptionsOnOneDayAreTwoStreams(t *testing.T) {
	days := []model.Date{"2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15"}
	got := FindRegular(join(buy("cloud", 300, days...), buy("cloud", 900, days...)), monday)
	if len(got) != 2 || got[0].ID == got[1].ID || got[0].Flag != model.RegularNone || got[1].Flag != model.RegularNone {
		t.Fatalf("got %+v", got)
	}
}

func TestAPaymentLateByMoreThanItsAllowanceIsStopped(t *testing.T) {
	p := buy("gym", 1500, "2026-11-02", "2026-11-09", "2026-11-16")
	// Due 23 Nov, with two days' allowance.
	if g := only(t, FindRegular(p, "2026-11-25")); g.Flag != model.RegularNone || g.Next != "2026-11-23" {
		t.Errorf("late within the allowance: %+v", g)
	}
	g := only(t, FindRegular(p, "2026-11-26"))
	if g.Flag != model.RegularStopped || g.Next != "" || g.LastSeen != "2026-11-16" {
		t.Errorf("got %+v", g)
	}
}

func TestAPaymentMissedThreeTimesIsDropped(t *testing.T) {
	p := buy("gym", 1500, "2026-11-02", "2026-11-09", "2026-11-16")
	// Due 23 Nov, 30 Nov, 7 Dec; the third is missed once 9 Dec is past.
	if got := FindRegular(p, "2026-12-09"); len(got) != 1 || got[0].Flag != model.RegularStopped {
		t.Errorf("two missed: %+v", got)
	}
	if got := FindRegular(p, "2026-12-10"); len(got) != 0 {
		t.Errorf("three missed: %+v", got)
	}
}

func TestAWeekendShiftKeepsTheCycleAndTheNextDay(t *testing.T) {
	// The 15th of Aug 2026 is a Saturday, and the bank pays on Monday the 17th.
	g := only(t, FindRegular(buy("rent", 90000, "2026-06-15", "2026-07-15", "2026-08-17"), "2026-08-20"))
	if g.Flag != model.RegularNone || g.Next != "2026-09-15" || g.LastSeen != "2026-08-17" || g.Rhythm.Day != 15 {
		t.Fatalf("got %+v", g)
	}
}

func TestPurchasesAfterTodayAreIgnored(t *testing.T) {
	if got := FindRegular(buy("gym", 1500, "2026-12-07", "2026-12-14", "2026-12-21"), "2026-12-20"); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestTheSplitPutsWhatIsExpectedByTheEndFirst(t *testing.T) {
	gym := buy("gym", 1500, "2026-11-30", "2026-12-07", "2026-12-14")
	tv := buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15")
	old := buy("old", 700, "2026-09-02", "2026-10-02", "2026-11-02")
	got := FindRegular(join(gym, tv, old), monday)
	c := SplitRegular(got, "2026-12-27")
	if len(c.Soon) != 1 || c.Soon[0].Key != "gym" || c.SoonSum != 1500 || len(c.Later) != 1 || c.Later[0].Key != "tv" || c.LaterSum != 1199 {
		t.Fatalf("got %+v", c)
	}
}
