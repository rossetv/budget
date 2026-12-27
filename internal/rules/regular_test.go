package rules

import (
	"slices"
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

var secret = []byte("a secret of thirty-two bytes....")

func TestAWeeklyPaymentOnOneWeekdayIsFound(t *testing.T) {
	g := only(t, FindRegular(buy("gym", 1500, "2026-11-30", "2026-12-07", "2026-12-14"), monday, secret))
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
		if got := FindRegular(buy("shop", 500, days...), monday, secret); len(got) != 0 {
			t.Errorf("%s: found %+v", name, got)
		}
	}
}

func TestAMonthlyPriceRiseOnItsDayKeepsTheStream(t *testing.T) {
	before := FindRegular(buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15"), monday, secret)
	after := FindRegular(join(buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15"), buy("tv", 1399, "2026-12-15")), monday, secret)
	g := only(t, after)
	if g.Flag != model.RegularUp || g.Previous == nil || *g.Previous != 1199 || g.Amount != 1399 || g.Next != "2027-01-15" {
		t.Fatalf("got %+v", g)
	}
	if g.ID != only(t, before).ID {
		t.Error("the stream changed name with its price")
	}
}

func TestAStreamFoundLaterOfAnotherCadenceLeavesTheOthersIds(t *testing.T) {
	tv := buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15")
	before := only(t, FindRegular(join(tv, buy("tv", 900, "2026-11-30", "2026-12-07")), monday, secret))
	// A third weekly 900, which makes a stream of the two.
	after := FindRegular(join(tv, buy("tv", 900, "2026-11-30", "2026-12-07", "2026-12-14")), monday, secret)
	if len(after) != 2 {
		t.Fatalf("got %+v", after)
	}
	for _, g := range after {
		if g.Amount == 1199 && g.ID != before.ID {
			t.Errorf("the monthly stream was renamed: %s, was %s", g.ID, before.ID)
		}
	}
	if after[0].ID == after[1].ID {
		t.Errorf("both streams are called %s", after[0].ID)
	}
}

func TestTwoStreamsOfOneCadenceAtOneMerchantSwapIdsWhenTheOlderIsFoundLater(t *testing.T) {
	tv := buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15")
	before := only(t, FindRegular(join(tv, buy("tv", 900, "2026-08-20", "2026-09-20")), monday, secret))
	after := FindRegular(join(tv, buy("tv", 900, "2026-08-20", "2026-09-20", "2026-10-20")), monday, secret)
	if len(after) != 2 || after[0].ID == after[1].ID {
		t.Fatalf("got %+v", after)
	}
	for _, g := range after {
		if g.Amount == 900 && g.ID != before.ID {
			t.Errorf("the stream that began first did not take the first place: %s, want %s", g.ID, before.ID)
		}
	}
}

func TestADroppedStreamKeepsItsPlaceAmongItsCadence(t *testing.T) {
	older := buy("tv", 900, "2026-06-05", "2026-07-05", "2026-08-05")
	newer := buy("tv", 1199, "2026-08-15", "2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15")
	idOf := func(got []Regular) string {
		for _, g := range got {
			if g.Amount == 1199 {
				return g.ID
			}
		}
		t.Fatalf("no 1199 stream in %+v", got)
		return ""
	}
	stopped := idOf(FindRegular(join(older, newer[:3]), "2026-10-20", secret))
	dropped := idOf(FindRegular(join(older, newer), "2026-12-21", secret))
	if stopped != dropped {
		t.Errorf("the id moved when the older stream was dropped: %s, was %s", dropped, stopped)
	}
}

func TestTheStreamIdSurvivesItsEarliestPaymentsMovingOrComing(t *testing.T) {
	all := buy("tv", 1199, "2026-06-15", "2026-07-15", "2026-08-15", "2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15")
	want := only(t, FindRegular(all[2:], monday, secret)).ID
	for name, got := range map[string][]Purchase{
		"earliest dropped": all[4:],
		"older added":      all,
	} {
		if id := only(t, FindRegular(got, monday, secret)).ID; id != want {
			t.Errorf("%s: the id moved to %s from %s", name, id, want)
		}
	}
}

func TestTheStreamIdFollowsTheInstallSecret(t *testing.T) {
	days := buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15")
	a := only(t, FindRegular(days, monday, secret))
	if again := only(t, FindRegular(days, monday, secret)); again.ID != a.ID {
		t.Errorf("the same install named it twice: %s, %s", a.ID, again.ID)
	}
	if other := only(t, FindRegular(days, monday, []byte("another install's own secret....."))); other.ID == a.ID {
		t.Errorf("two installs give the same id %s", a.ID)
	}
}

func TestThePreviousPaymentCarriesItsRealDay(t *testing.T) {
	g := only(t, FindRegular(join(buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-13"), buy("tv", 1399, "2026-12-15")), monday, secret))
	if g.Flag != model.RegularUp || g.PreviousDay != "2026-11-13" {
		t.Fatalf("got %+v", g)
	}
}

func TestAPriceFallIsDown(t *testing.T) {
	g := only(t, FindRegular(join(buy("tv", 1399, "2026-09-15", "2026-10-15", "2026-11-15"), buy("tv", 1199, "2026-12-15")), monday, secret))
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
		g := only(t, FindRegular(join(buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15"), extra), monday, secret))
		if g.Flag != model.RegularNone || g.Amount != 1199 {
			t.Errorf("%s: got %+v", name, g)
		}
	}
}

func TestTwoSubscriptionsOnOneDayAreTwoStreams(t *testing.T) {
	days := []model.Date{"2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15"}
	got := FindRegular(join(buy("cloud", 300, days...), buy("cloud", 900, days...)), monday, secret)
	if len(got) != 2 || got[0].ID == got[1].ID || got[0].Flag != model.RegularNone || got[1].Flag != model.RegularNone {
		t.Fatalf("got %+v", got)
	}
}

func TestAPaymentLateByMoreThanItsAllowanceIsStopped(t *testing.T) {
	p := buy("gym", 1500, "2026-11-02", "2026-11-09", "2026-11-16")
	// Due 23 Nov, with two days' allowance.
	if g := only(t, FindRegular(p, "2026-11-25", secret)); g.Flag != model.RegularNone || g.Next != "2026-11-23" {
		t.Errorf("late within the allowance: %+v", g)
	}
	g := only(t, FindRegular(p, "2026-11-26", secret))
	if g.Flag != model.RegularStopped || g.Next != "" || g.LastSeen != "2026-11-16" {
		t.Errorf("got %+v", g)
	}
}

func TestAPaymentMissedThreeTimesIsDropped(t *testing.T) {
	p := buy("gym", 1500, "2026-11-02", "2026-11-09", "2026-11-16")
	// Due 23 Nov, 30 Nov, 7 Dec; the third is missed once 9 Dec is past.
	if got := FindRegular(p, "2026-12-09", secret); len(got) != 1 || got[0].Flag != model.RegularStopped {
		t.Errorf("two missed: %+v", got)
	}
	if got := FindRegular(p, "2026-12-10", secret); len(got) != 0 {
		t.Errorf("three missed: %+v", got)
	}
}

func TestAWeekendShiftKeepsTheCycleAndTheNextDay(t *testing.T) {
	// The 15th of Aug 2026 is a Saturday, and the bank pays on Monday the 17th.
	g := only(t, FindRegular(buy("rent", 90000, "2026-06-15", "2026-07-15", "2026-08-17"), "2026-08-20", secret))
	if g.Flag != model.RegularNone || g.Next != "2026-09-15" || g.LastSeen != "2026-08-17" || g.Rhythm.Day != 15 {
		t.Fatalf("got %+v", g)
	}
}

func TestPurchasesAfterTodayAreIgnored(t *testing.T) {
	if got := FindRegular(buy("gym", 1500, "2026-12-07", "2026-12-14", "2026-12-21"), "2026-12-20", secret); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestTheSplitPutsWhatIsExpectedByTheEndFirst(t *testing.T) {
	gym := buy("gym", 1500, "2026-11-30", "2026-12-07", "2026-12-14")
	tv := buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15")
	old := buy("old", 700, "2026-09-02", "2026-10-02", "2026-11-02")
	got := FindRegular(join(gym, tv, old), monday, secret)
	c := SplitRegular(got, "2026-12-27")
	if len(c.Soon) != 1 || c.Soon[0].Key != "gym" || c.SoonSum != 1500 || len(c.Later) != 1 || c.Later[0].Key != "tv" || c.LaterSum != 1199 {
		t.Fatalf("got %+v", c)
	}
}

func TestANewPriceWithinItsAllowanceKeepsTheStream(t *testing.T) {
	usual := buy("gym", 2500, "2026-09-07", "2026-10-07", "2026-11-07")
	for _, day := range []model.Date{"2026-12-03", "2026-12-08", "2026-12-11"} {
		g := only(t, FindRegular(join(usual, buy("gym", 2900, day)), monday, secret))
		if g.Flag != model.RegularUp || g.Amount != 2900 || g.LastSeen != day || g.Next != "2027-01-07" {
			t.Errorf("taken %s: got %+v", day, g)
		}
	}
	g := only(t, FindRegular(join(usual, buy("gym", 2900, "2026-12-12")), monday, secret))
	if g.Amount != 2500 {
		t.Errorf("past the allowance: got %+v", g)
	}
}

func TestAnOrdinaryPurchaseNearTheDayIsNotTakenForANewPrice(t *testing.T) {
	usual := buy("shop", 1199, "2026-09-15", "2026-10-15", "2026-11-15")
	// The usual one has not come yet this month.
	cases := map[string][]Purchase{
		"at a shop bought from since":       join(buy("shop", 700, "2026-12-02"), buy("shop", 2500, "2026-12-13")),
		"two of them":                       join(buy("shop", 700, "2026-12-13"), buy("shop", 2500, "2026-12-14")),
		"one before and one on a day after": join(buy("shop", 2500, "2026-12-16"), buy("shop", 700, "2026-12-17")),
		"two alike on one day":              buy("shop", 2500, "2026-12-14", "2026-12-14"),
	}
	for name, extra := range cases {
		g := only(t, FindRegular(join(usual, extra), monday, secret))
		if g.Amount != 1199 || g.Previous != nil {
			t.Errorf("%s: got %+v", name, g)
		}
	}
}

func TestAnotherSubscriptionNearTheDayIsNotTakenForANewPrice(t *testing.T) {
	first := buy("cloud", 300, "2026-09-15", "2026-10-15", "2026-11-15")
	second := buy("cloud", 900, "2026-09-17", "2026-10-17", "2026-11-17", "2026-12-17")
	for _, g := range FindRegular(join(first, second), monday, secret) {
		if g.Previous != nil || g.Amount != 300 && g.Amount != 900 {
			t.Errorf("got %+v", g)
		}
	}
}

func TestExcludedRowsPayAPaymentButDoNotMakeOne(t *testing.T) {
	rows := buy("tv", 1199, "2026-09-15", "2026-10-15", "2026-11-15")
	for i := range rows {
		rows[i].Excluded = true
	}
	if got := FindRegular(rows, monday, secret); len(got) != 0 {
		t.Errorf("found %+v", got)
	}
}

func TestAnOffDayPurchaseIsNoNewPriceWhileTheUsualOneMayStillCome(t *testing.T) {
	rows := join(buy("shop", 899, "2026-09-08", "2026-10-08", "2026-11-08"), buy("shop", 6000, "2026-12-05"))
	// Due 8 Dec, with four days' allowance.
	for _, today := range []model.Date{"2026-12-06", "2026-12-12"} {
		g := only(t, FindRegular(rows, today, secret))
		if g.Amount != 899 || g.Previous != nil || g.Next != "2026-12-08" {
			t.Errorf("on %s: got %+v", today, g)
		}
	}
	if g := only(t, FindRegular(rows, "2026-12-13", secret)); g.Amount != 6000 || g.Flag != model.RegularUp {
		t.Errorf("once the allowance is over: got %+v", g)
	}
}

func TestAPriceWithinAQuarterOfTheUsualOneIsTakenAtOnceOffItsDay(t *testing.T) {
	usual := buy("rent", 100000, "2026-09-03", "2026-10-03", "2026-11-03")
	cases := map[string]Purchase{
		"a day late and dearer":   buy("rent", 105000, "2026-12-04")[0],
		"a day early and cheaper": buy("rent", 95000, "2026-12-02")[0],
	}
	for name, p := range cases {
		g := only(t, FindRegular(append(slices.Clone(usual), p), p.Day, secret))
		if g.Amount != p.Amount || g.Previous == nil || g.Next != "2027-01-03" {
			t.Errorf("%s: got %+v", name, g)
		}
	}
}

func TestAnExcludedPurchaseIsNoNewPrice(t *testing.T) {
	once := buy("shop", 60000, "2026-12-15")
	once[0].Excluded = true
	g := only(t, FindRegular(join(buy("shop", 1199, "2026-09-15", "2026-10-15", "2026-11-15"), once), "2026-12-15", secret))
	if g.Amount != 1199 || g.Flag != model.RegularNone || g.Next != "2026-12-15" {
		t.Fatalf("got %+v", g)
	}
}
