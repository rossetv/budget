package alerts

import (
	"context"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// fake gives fixed pages and counts how often each is asked for.
type fake struct {
	page          model.PeriodPage
	reg           model.RegularPage
	lim           model.Limits
	late          []model.LatePlanLine
	periods, regs int
	limits, lates int
	zone          *time.Location
}

func (f *fake) Period(ctx context.Context, _ model.Person, _ int) (model.PeriodPage, error) {
	f.periods++
	f.zone = model.TimeZone(ctx)
	return f.page, nil
}

func (f *fake) Regular(context.Context, model.Person) (model.RegularPage, error) {
	f.regs++
	return f.reg, nil
}

func (f *fake) LatePlanLines(context.Context, model.Person) ([]model.LatePlanLine, error) {
	f.lates++
	return f.late, nil
}

func (f *fake) Limits(context.Context, model.Person) (model.Limits, error) {
	f.limits++
	return f.lim, nil
}

var eur = model.CurrencyOf("EUR")

func cents(c model.Cents) *model.Cents { return &c }

func mask(kinds ...model.AlertKind) int {
	m := 0
	for _, k := range kinds {
		m |= k.Bit()
	}
	return m
}

// wed is Wednesday 5 May 2027 of the week Monday 3 to Sunday 9, 12:00 in Dublin (UTC+1).
var wed = time.Date(2027, 5, 5, 11, 0, 0, 0, time.UTC)

// pageAt is a fresh live page for the week, read at the given moment, with 360 euro of the budget left.
func pageAt(read time.Time) model.PeriodPage {
	budget := model.Cents(70000)
	return model.PeriodPage{
		State: model.StateLive, Currency: eur, Today: "2027-05-05",
		Freshness: model.Freshness{Updated: &read},
		Period: &model.PeriodFigures{
			PeriodSum: model.PeriodSum{
				Period: model.Period{First: "2027-05-03", Last: "2027-05-09", Every: model.Weekly},
				Budget: &budget, Spent: 30000,
			},
			Now: &model.Now{BudgetLeft: 36000, Pace: &model.Pace{Kind: model.PaceUseExtra, Amount: 4000}},
		},
	}
}

var dublin = model.Person{ID: 1, TimeZone: "Europe/Dublin"}

func run(t *testing.T, f *fake, p model.Person, kinds int, now time.Time) []Alert {
	t.Helper()
	out, _, err := Candidates(context.Background(), f, p, kinds, now)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestOnCourseSaysHowMuchOverAndWhatAKeepsIt(t *testing.T) {
	f := &fake{page: pageAt(wed)}
	got := run(t, f, dublin, mask(model.AlertOnCourse), wed)
	if len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	a := got[0]
	if a.Title != "On course to go over" || a.Body != "About €40 over by Sunday. €72 a day keeps you on budget." {
		t.Errorf("words: %q / %q", a.Title, a.Body)
	}
	if a.Subject != "2027-05-03" || a.Day != "2027-05-05" || a.TTL != 10800 || len(a.Topic) == 0 || len(a.Topic) > 32 {
		t.Errorf("fields: %+v", a)
	}
}

func TestOnCourseIsQuietWhenThePaceLeavesMoney(t *testing.T) {
	f := &fake{page: pageAt(wed)}
	f.page.Period.Now.Pace = &model.Pace{Kind: model.PaceLeft, Amount: 5000}
	f.page.Period.Now.BudgetLeft = 60000
	if got := run(t, f, dublin, mask(model.AlertOnCourse), wed); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestStalePageSuppressesKindsOneThreeAndFour(t *testing.T) {
	f := &fake{page: pageAt(wed.Add(-8 * time.Hour))}
	f.reg = model.RegularPage{Coming: []model.RegularPayment{{Stream: "s", Name: "StreamBox", Flag: model.RegularUp, Amount: 1399}}}
	f.lim = model.Limits{Rows: []model.LimitRow{{Category: 3, Name: "Eating out", State: model.LimitOver}}}
	got := run(t, f, dublin, mask(model.AlertOnCourse, model.AlertRegular, model.AlertLimit), wed)
	if len(got) != 0 {
		t.Errorf("got %v", got)
	}
	if f.regs != 0 || f.limits != 0 {
		t.Errorf("computed anyway: regular %d, limits %d", f.regs, f.limits)
	}
}

func TestKindsThatAreOffAreNotComputed(t *testing.T) {
	f := &fake{page: pageAt(wed)}
	if got := run(t, f, dublin, 0, wed); len(got) != 0 || f.periods != 0 {
		t.Errorf("got %v, %d period reads", got, f.periods)
	}
	run(t, f, dublin, mask(model.AlertOnCourse), wed)
	if f.periods != 1 || f.regs != 0 || f.limits != 0 {
		t.Errorf("reads: %d %d %d", f.periods, f.regs, f.limits)
	}
}

func TestLateTopUpWaitsForNineOnTheDayAfterItsAllowance(t *testing.T) {
	f := &fake{page: pageAt(wed)}
	f.page.Period.Now.Expected = &model.Expected{Amount: 40000, On: "2027-05-03", Late: true}
	// The usual Monday plus two days of allowance: due from 09:00 (08:00 UTC) on Thursday 6 May.
	before := time.Date(2027, 5, 6, 7, 59, 0, 0, time.UTC)
	f.page.Updated = &before
	if got := run(t, f, dublin, mask(model.AlertLateTopUp), before); len(got) != 0 {
		t.Errorf("before 09:00: %v", got)
	}
	at := time.Date(2027, 5, 6, 8, 0, 0, 0, time.UTC)
	f.page.Updated = &at
	got := run(t, f, dublin, mask(model.AlertLateTopUp), at)
	if len(got) != 1 {
		t.Fatalf("at 09:00: %v", got)
	}
	if got[0].Subject != "2027-05-03" || got[0].Day != "" || got[0].TTL != 43200 ||
		got[0].Title != "The top-up is late" || got[0].Body != "The €400 usually arrives on Monday." {
		t.Errorf("got %+v", got[0])
	}
}

func TestRegularPaymentWordsForPriceUpDownAndStopped(t *testing.T) {
	prev := model.Cents(1199)
	f := &fake{page: pageAt(wed)}
	f.reg = model.RegularPage{
		Currency: eur,
		Coming: []model.RegularPayment{
			{Stream: "a", Name: "StreamBox", Cadence: model.CadenceMonthly, Flag: model.RegularUp, FlagDay: "2027-04-08", Amount: 1399, Previous: &prev},
			{Stream: "b", Name: "Gym", Cadence: model.CadenceWeekly, Flag: model.RegularDown, FlagDay: "2027-04-30", Amount: 1199, Previous: &prev},
			{Stream: "c", Name: "Quiet", Flag: model.RegularUp, FlagDay: "2027-04-08", Amount: 500, LeftOut: true},
			{Stream: "d", Name: "Plain", Flag: model.RegularNone, Amount: 500},
		},
		Stopped: []model.RegularPayment{
			{Stream: "e", Name: "Paper", Cadence: model.CadenceMonthly, Flag: model.RegularStopped, FlagDay: "2026-11-20", Amount: 1199, LastSeen: "2026-11-20"},
		},
	}
	got := run(t, f, dublin, mask(model.AlertRegular), wed)
	want := [][2]string{
		{"StreamBox went up", "€13.99 a month, was €11.99."},
		{"Gym went down", "€11.99 a week, was €11.99."},
		{"Paper not seen since November: stopped?", "Usually €11.99 a month."},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i, w := range want {
		if got[i].Title != w[0] || got[i].Body != w[1] || got[i].Day != "" || got[i].Subject == "" {
			t.Errorf("%d: %+v", i, got[i])
		}
	}
	if got[0].Subject == got[1].Subject {
		t.Error("subjects must differ")
	}
}

func TestAStoppedPaymentWhoseLastDateThePersonIsNotShownIsNotToldOf(t *testing.T) {
	f := &fake{page: pageAt(wed)}
	f.reg = model.RegularPage{Currency: eur, Stopped: []model.RegularPayment{
		{Stream: "e", Name: "Old Gym", Flag: model.RegularStopped, FlagDay: "2026-11-20"}, // before the look-back: no last date, no amount
		{Stream: "f", Name: "Paper", Flag: model.RegularStopped, FlagDay: "2027-03-20", LastSeen: "2027-03-20"},
	}}
	got := run(t, f, dublin, mask(model.AlertRegular), wed)
	if len(got) != 1 || got[0].Title != "Paper not seen since March: stopped?" {
		t.Errorf("got %v", got)
	}
}

func TestLimitAtEightyThenOverBothComeTheSameDay(t *testing.T) {
	row := model.LimitRow{Category: 3, Name: "Eating out", Every: model.LimitMonth, First: "2027-05-01", Limit: 12000, Left: cents(2400), State: model.LimitCaution}
	f := &fake{page: pageAt(wed), lim: model.Limits{Currency: eur, Rows: []model.LimitRow{row}}}
	got := run(t, f, dublin, mask(model.AlertLimit), wed)
	if len(got) != 1 || got[0].Silent || got[0].Title != "Eating out is at 80%" || got[0].Body != "€24 left of €120 this month" {
		t.Fatalf("caution: %v", got)
	}
	if got[0].Subject != "3|2027-05-01|80" {
		t.Errorf("subject %q", got[0].Subject)
	}
	f.lim.Rows[0].State, f.lim.Rows[0].Left = model.LimitOver, cents(-600)
	got = run(t, f, dublin, mask(model.AlertLimit), wed)
	if len(got) != 2 || !got[0].Silent || got[1].Silent || got[1].Title != "Eating out is over its limit" || got[1].Body != "€6 over €120 this month" ||
		got[1].Subject != "3|2027-05-01|over" || got[0].Subject != "3|2027-05-01|80" {
		t.Fatalf("over: %v", got)
	}
}

func TestEveningIsDueOnlyBetweenNineAndTen(t *testing.T) {
	f := &fake{page: pageAt(wed)}
	f.page.Period.Now.BudgetLeft = 21200
	at := func(h, m int) time.Time { return time.Date(2027, 5, 5, h-1, m, 0, 0, time.UTC) } // Dublin is UTC+1
	for _, c := range []struct {
		h, m int
		due  bool
	}{{20, 59, false}, {21, 0, true}, {21, 59, true}, {22, 0, false}} {
		got := run(t, f, dublin, mask(model.AlertEvening), at(c.h, c.m))
		if (len(got) == 1) != c.due {
			t.Errorf("%02d:%02d: %v", c.h, c.m, got)
		}
	}
	got := run(t, f, dublin, mask(model.AlertEvening), at(21, 30))
	if got[0].Title != "€212 left this week" || got[0].Body != "€53 a day until Sunday" ||
		got[0].Subject != "2027-05-05" || got[0].Day != "2027-05-05" || got[0].TTL != 10800 {
		t.Errorf("got %+v", got[0])
	}
}

func TestEveningSaysWhenTheBanksWereLastReadAfterTwelveHours(t *testing.T) {
	f := &fake{page: pageAt(time.Date(2027, 5, 4, 13, 5, 0, 0, time.UTC))} // Tuesday 14:05 in Dublin
	f.page.Period.Now.BudgetLeft = 21200
	now := time.Date(2027, 5, 5, 20, 30, 0, 0, time.UTC)
	got := run(t, f, dublin, mask(model.AlertEvening), now)
	if len(got) != 1 || got[0].Body != "€53 a day until Sunday. Banks last read Tuesday 14:05" {
		t.Fatalf("got %v", got)
	}
	read := now.Add(-2 * time.Hour)
	f.page.Updated = &read
	if got = run(t, f, dublin, mask(model.AlertEvening), now); got[0].Body != "€53 a day until Sunday" {
		t.Errorf("recent read: %q", got[0].Body)
	}
}

func TestEveningUsesTheZoneWestOfUTC(t *testing.T) {
	f := &fake{page: pageAt(wed)}
	f.page.Period.Now.BudgetLeft = 21200
	p := model.Person{ID: 2, LastZone: "America/New_York"}
	// 01:30 UTC on 6 May is 21:30 on 5 May in New York.
	got := run(t, f, p, mask(model.AlertEvening), time.Date(2027, 5, 6, 1, 30, 0, 0, time.UTC))
	if len(got) != 1 || got[0].Day != "2027-05-05" {
		t.Fatalf("got %v", got)
	}
	if f.zone.String() != "America/New_York" {
		t.Errorf("view zone %v", f.zone)
	}
}

func TestZoneOwnThenLastThenUTC(t *testing.T) {
	for _, c := range []struct {
		p    model.Person
		want string
	}{
		{model.Person{TimeZone: "Europe/Dublin", LastZone: "Asia/Tokyo"}, "Europe/Dublin"},
		{model.Person{LastZone: "Asia/Tokyo"}, "Asia/Tokyo"},
		{model.Person{TimeZone: "nowhere"}, "UTC"},
	} {
		if got := Zone(c.p).String(); got != c.want {
			t.Errorf("%+v: %s", c.p, got)
		}
	}
}

func TestLimitThatJumpsPastTheLimitSendsOnlyTheOverAlert(t *testing.T) {
	row := model.LimitRow{Category: 3, Name: "Eating out", Every: model.LimitMonth, First: "2027-05-01", Limit: 12000, Left: cents(-600), State: model.LimitOver}
	f := &fake{page: pageAt(wed), lim: model.Limits{Currency: eur, Rows: []model.LimitRow{row}}}
	got := run(t, f, dublin, mask(model.AlertLimit), wed)
	if len(got) != 2 || got[0].Subject != "3|2027-05-01|80" || !got[0].Silent ||
		got[1].Subject != "3|2027-05-01|over" || got[1].Silent || got[1].Body != "€6 over €120 this month" {
		t.Fatalf("got %+v", got)
	}
}

func TestRegularPaymentSubjectFollowsTheDayOfTheChangeNotTheAmountInTheShownCurrency(t *testing.T) {
	f := &fake{page: pageAt(wed)}
	subject := func(flag model.RegularFlag, day model.Date, amount model.Cents) string {
		prev := amount - 200
		f.reg = model.RegularPage{Coming: []model.RegularPayment{{Stream: "s", Name: "StreamBox", Flag: flag, FlagDay: day, Amount: amount, Previous: &prev}}}
		got := run(t, f, dublin, mask(model.AlertRegular), wed)
		if len(got) != 1 {
			t.Fatalf("got %v", got)
		}
		return got[0].Subject
	}
	// The amount is the one the person is shown, so it moves with the rate from day to day.
	if a, b := subject(model.RegularUp, "2027-04-08", 1399), subject(model.RegularUp, "2027-04-08", 1402); a != b {
		t.Errorf("the subject moved with the amount: %q then %q", a, b)
	}
	if a, b := subject(model.RegularUp, "2027-04-08", 1399), subject(model.RegularUp, "2027-05-08", 1399); a == b {
		t.Errorf("a second rise has the subject %q of the first", a)
	}
}

func TestKindsOneToFourWaitForEveryBankToBeReadLately(t *testing.T) {
	// The page speaks of the oldest read: one bank read an hour ago, another three days ago.
	f := &fake{page: pageAt(wed.Add(-72 * time.Hour))}
	f.reg = model.RegularPage{Currency: eur, Coming: []model.RegularPayment{{Stream: "s", Name: "StreamBox", Flag: model.RegularUp, FlagDay: "2027-04-08", Amount: 1399}}}
	kinds := mask(model.AlertOnCourse, model.AlertRegular)
	if got := run(t, f, dublin, kinds, wed); len(got) != 0 {
		t.Errorf("one bank failing for days: %v", got)
	}
	// Banks read on their own turns, hours apart, are still within one gap.
	f.page = pageAt(wed.Add(-6 * time.Hour))
	if got := run(t, f, dublin, kinds, wed); len(got) != 2 {
		t.Errorf("both banks read within the gap: %v", got)
	}
}

func TestEveningOnTheLastDayJoinsItsSentencesWithOneFullStop(t *testing.T) {
	read := time.Date(2027, 5, 1, 13, 5, 0, 0, time.UTC)
	f := &fake{page: pageAt(read)}
	f.page.Period.Now.BudgetLeft = 21200
	f.page.Period.Last = f.page.Today
	got := run(t, f, dublin, mask(model.AlertEvening), time.Date(2027, 5, 5, 20, 30, 0, 0, time.UTC))
	if len(got) != 1 || got[0].Body != "Today is the last day. Banks last read Saturday 14:05" {
		t.Fatalf("got %+v", got)
	}
}

// The week has had its rent paid and power of 90 is still due: what is spent says nothing of the days to come.
func TestOnCourseGoesByThePaceAndKeepsTheDuePaymentsOutOfTheDailyFigure(t *testing.T) {
	f := &fake{page: pageAt(wed)}
	f.page.Period.Spent = 50000
	f.page.Period.Now.BudgetLeft = 20000
	f.page.Period.Now.Pace = &model.Pace{Kind: model.PaceRunsOut, Amount: 3000}
	f.page.Period.StillToCome = &model.StillToCome{Amount: 9000, Count: 1}
	got := run(t, f, dublin, mask(model.AlertOnCourse), wed)
	if len(got) != 1 || got[0].Body != "About €30 over by Sunday. €22 a day keeps you on budget." {
		t.Errorf("got %+v", got)
	}
}

// A week of 400 with 900 spent by Thursday is 500 over already, though what is left of it is never below nothing.
func TestAnOverspentWeekIsSaidToBeOverByWhatItIsOverAlready(t *testing.T) {
	thursday := time.Date(2027, 5, 6, 20, 0, 0, 0, time.UTC) // 21:00 in Dublin
	f := &fake{page: pageAt(thursday)}
	budget := model.Cents(40000)
	f.page.Today, f.page.Period.Budget, f.page.Period.Spent = "2027-05-06", &budget, 90000
	f.page.Period.Now.BudgetLeft = 0
	f.page.Period.Now.Pace = &model.Pace{Kind: model.PaceUseExtra, Amount: 67500}
	got := run(t, f, dublin, mask(model.AlertOnCourse, model.AlertEvening), thursday)
	if len(got) != 2 || got[0].Body != "About €1,175 over by Sunday." || got[1].Title != "€500 over this week" || got[1].Body != "" {
		t.Errorf("got %+v", got)
	}
}

func TestBothAlertsGiveOneDailyAmountAndKeepWhatIsDueOutOfIt(t *testing.T) {
	evening := time.Date(2027, 5, 5, 20, 0, 0, 0, time.UTC) // 21:00 in Dublin
	for _, c := range []struct {
		due             model.Cents
		course, tonight string
	}{
		{9000, "About €40 over by Sunday. €68 a day keeps you on budget.", "€68 a day until Sunday"},
		{36000, "About €40 over by Sunday.", ""},
		{50000, "About €40 over by Sunday.", ""},
		// Less than half a euro a day would be written as nothing.
		{35900, "About €40 over by Sunday.", ""},
	} {
		f := &fake{page: pageAt(evening)}
		f.page.Period.StillToCome = &model.StillToCome{Amount: c.due, Count: 1}
		got := run(t, f, dublin, mask(model.AlertOnCourse, model.AlertEvening), evening)
		if len(got) != 2 || got[0].Body != c.course || got[1].Body != c.tonight {
			t.Errorf("%d due: got %+v", c.due, got)
		}
	}
}

func TestTheDailyAmountCountsTodayUntilNineInTheEvening(t *testing.T) {
	for _, c := range []struct {
		hour int // UTC, an hour behind Dublin
		last model.Date
		want string
	}{
		{19, "2027-05-09", "About €40 over by Sunday. €72 a day keeps you on budget."},
		{20, "2027-05-09", "About €40 over by Sunday. €90 a day keeps you on budget."},
		{19, "2027-05-05", "About €40 over by Wednesday. €360 a day keeps you on budget."},
		{20, "2027-05-05", "About €40 over by Wednesday."},
	} {
		now := time.Date(2027, 5, 5, c.hour, 59, 0, 0, time.UTC)
		f := &fake{page: pageAt(now)}
		f.page.Period.Last = c.last
		got := run(t, f, dublin, mask(model.AlertOnCourse), now)
		if len(got) != 1 || got[0].Body != c.want {
			t.Errorf("%d:59 UTC, last %s: got %+v", c.hour, c.last, got)
		}
	}
}

func TestALimitOverInAWindowCutShortSaysNoFigureOverIt(t *testing.T) {
	row := model.LimitRow{Category: 3, Name: "Eating out", Every: model.LimitWeek, First: "2027-05-03", Limit: 12000, State: model.LimitOver}
	f := &fake{page: pageAt(wed), lim: model.Limits{Currency: eur, Rows: []model.LimitRow{row}}}
	got := run(t, f, dublin, mask(model.AlertLimit), wed)
	if len(got) != 2 || got[1].Body != "More than €120 this week" || got[1].Subject != "3|2027-05-03|over" || !got[0].Silent {
		t.Errorf("got %+v", got)
	}
}
