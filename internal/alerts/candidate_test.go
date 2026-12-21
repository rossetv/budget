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
	periods, regs int
	limits        int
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

func (f *fake) Limits(context.Context, model.Person) (model.Limits, error) {
	f.limits++
	return f.lim, nil
}

var eur = model.CurrencyOf("EUR")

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
		Freshness: model.Freshness{Updated: &read, AgeSeconds: 60},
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
	f := &fake{page: pageAt(wed)}
	f.page.AgeSeconds = 4 * 3600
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
		got[0].Body != "The usual €400, due on Mondays, has not arrived." {
		t.Errorf("got %+v", got[0])
	}
}

func TestRegularPaymentWordsForPriceUpDownAndStopped(t *testing.T) {
	prev := model.Cents(1199)
	f := &fake{page: pageAt(wed)}
	f.reg = model.RegularPage{
		Currency: eur,
		Coming: []model.RegularPayment{
			{Stream: "a", Name: "StreamBox", Flag: model.RegularUp, Amount: 1399, Previous: &prev},
			{Stream: "b", Name: "Gym", Flag: model.RegularDown, Amount: 1199, Previous: &prev},
			{Stream: "c", Name: "Quiet", Flag: model.RegularUp, Amount: 500, LeftOut: true},
			{Stream: "d", Name: "Plain", Flag: model.RegularNone, Amount: 500},
		},
		Stopped: []model.RegularPayment{
			{Stream: "e", Name: "StreamBox", Flag: model.RegularStopped, Amount: 1199, LastSeen: "2026-11-20"},
			{Stream: "f", Name: "Old", Flag: model.RegularStopped, LastSeen: ""},
		},
	}
	got := run(t, f, dublin, mask(model.AlertRegular), wed)
	want := [][2]string{
		{"StreamBox went up", "€13.99, up from €11.99"},
		{"Gym went down", "€11.99, down from €11.99"},
		{"StreamBox not seen since November: stopped?", "Usually €11.99 a month."},
		{"Old not seen lately: stopped?", ""},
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

func TestLimitAtEightyThenOverBothComeTheSameDay(t *testing.T) {
	row := model.LimitRow{Category: 3, Name: "Eating out", Every: model.LimitMonth, Limit: 12000, Left: 2400, State: model.LimitCaution}
	f := &fake{page: pageAt(wed), lim: model.Limits{Currency: eur, Rows: []model.LimitRow{row}}}
	got := run(t, f, dublin, mask(model.AlertLimit), wed)
	if len(got) != 1 || got[0].Silent || got[0].Title != "Eating out is at 80%" || got[0].Body != "€24 left of €120 this month" {
		t.Fatalf("caution: %v", got)
	}
	if got[0].Subject != "3|2027-05-01|80" {
		t.Errorf("subject %q", got[0].Subject)
	}
	f.lim.Rows[0].State, f.lim.Rows[0].Left = model.LimitOver, -600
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
	f.page.AgeSeconds = 30 * 3600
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
	row := model.LimitRow{Category: 3, Name: "Eating out", Every: model.LimitMonth, Limit: 12000, Left: -600, State: model.LimitOver}
	f := &fake{page: pageAt(wed), lim: model.Limits{Currency: eur, Rows: []model.LimitRow{row}}}
	got := run(t, f, dublin, mask(model.AlertLimit), wed)
	if len(got) != 2 || got[0].Subject != "3|2027-05-01|80" || !got[0].Silent ||
		got[1].Subject != "3|2027-05-01|over" || got[1].Silent || got[1].Body != "€6 over €120 this month" {
		t.Fatalf("got %+v", got)
	}
}

func TestRegularPaymentSubjectChangesWithTheNewAmount(t *testing.T) {
	f := &fake{page: pageAt(wed)}
	subject := func(amount model.Cents) string {
		f.reg = model.RegularPage{Coming: []model.RegularPayment{{Stream: "s", Name: "StreamBox", Flag: model.RegularUp, Amount: amount}}}
		got := run(t, f, dublin, mask(model.AlertRegular), wed)
		if len(got) != 1 {
			t.Fatalf("got %v", got)
		}
		return got[0].Subject
	}
	if a, b := subject(1399), subject(1499); a == b {
		t.Errorf("same subject %q for two amounts", a)
	}
}

func TestEveningOnTheLastDayJoinsItsSentencesWithOneFullStop(t *testing.T) {
	read := time.Date(2027, 5, 1, 13, 5, 0, 0, time.UTC)
	f := &fake{page: pageAt(read)}
	f.page.Period.Now.BudgetLeft = 21200
	f.page.Period.Last = f.page.Today
	f.page.AgeSeconds = 30 * 3600
	got := run(t, f, dublin, mask(model.AlertEvening), time.Date(2027, 5, 5, 20, 30, 0, 0, time.UTC))
	if len(got) != 1 || got[0].Body != "Today is the last day. Banks last read Saturday 14:05" {
		t.Fatalf("got %+v", got)
	}
}
