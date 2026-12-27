// Package alerts works out which alerts a person is due now, and what each says.
package alerts

import (
	"context"
	"strconv"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/reader"
	"github.com/rossetv/budget/internal/rules"
)

const (
	// freshMargin is the slack over one gap between background reads that still counts as fresh.
	freshMargin = time.Hour
	// freshFor is how old the oldest read behind the figures may be and still count as fresh: one gap between
	// the banks' background reads, and a margin.
	freshFor = reader.BackgroundGap + freshMargin
	// readGap is how long since the banks were read before the evening alert says so.
	readGap = 12 * time.Hour
	// topUpHour is the local hour from which a late top-up is spoken of.
	topUpHour = 9
	// eveningHour is the one local hour in which the evening alert is due.
	eveningHour = 21

	shortTTL = 10800
	longTTL  = 43200
)

// Views is what the person's own pages are built from.
type Views interface {
	Period(ctx context.Context, p model.Person, ago int) (model.PeriodPage, error)
	Regular(ctx context.Context, p model.Person) (model.RegularPage, error)
	Limits(ctx context.Context, p model.Person) (model.Limits, error)
	LatePlanLines(ctx context.Context, p model.Person) ([]model.LatePlanLine, error)
}

// Alert is one notification a person is due. Day is the local date of the kinds sent once a day, empty for the
// others, which are sent once for their subject.
type Alert struct {
	Kind    model.AlertKind
	Subject string
	Day     string
	Title   string
	Body    string
	TTL     int
	Topic   string
	// Silent says to record the subject as sent without sending the alert.
	Silent bool
}

// Zone is the person's own time zone, else the one their device last sent, else UTC.
func Zone(p model.Person) *time.Location {
	if loc := model.ParseTimeZone(p.TimeZone); loc != nil {
		return loc
	}
	if loc := model.ParseTimeZone(p.LastZone); loc != nil {
		return loc
	}
	return time.UTC
}

// Candidates says which of the kinds in the mask the person is due at now, from the figures their page shows.
// Nothing is computed for a kind that is off. Where a kind is once a day, the caller keeps the day; where once
// for a subject, the subject. The mask it gives back holds the kinds it worked out in full: a kind is left out
// of it when the figures were too old, or there was no period, to say what is due. The plan's late lines need
// neither, as the plan itself calls a time late only when it can know.
func Candidates(ctx context.Context, v Views, p model.Person, kinds int, now time.Time) (out []Alert, worked int, err error) {
	loc := Zone(p)
	now = now.In(loc)
	on := func(k model.AlertKind) bool { return kinds&k.Bit() != 0 }
	evening := on(model.AlertEvening) && now.Hour() == eveningHour
	pageKinds := on(model.AlertOnCourse) || on(model.AlertLateTopUp) || on(model.AlertRegular) || on(model.AlertLimit)
	planLate := on(model.AlertPlanLate)
	if !pageKinds && !evening && !planLate {
		return nil, 0, nil
	}
	ctx = model.WithTimeZone(ctx, loc)
	add := func(k model.AlertKind, subject, day, title, body string) {
		ttl := longTTL
		if k == model.AlertOnCourse || k == model.AlertEvening {
			ttl = shortTTL
		}
		out = append(out, Alert{Kind: k, Subject: subject, Day: day, Title: title, Body: body, TTL: ttl, Topic: topic(k, subject)})
	}
	if planLate {
		lines, err := v.LatePlanLines(ctx, p)
		if err != nil {
			return nil, 0, err
		}
		worked |= model.AlertPlanLate.Bit()
		for _, l := range lines {
			title, body := planLateWords(l)
			add(model.AlertPlanLate, l.Line+"|"+string(l.Due), "", title, body)
		}
	}
	if !pageKinds && !evening {
		return out, worked, nil
	}
	page, err := v.Period(ctx, p, 0)
	if err != nil {
		return nil, 0, err
	}
	if page.Period == nil || page.Period.Now == nil {
		return out, worked, nil
	}
	// Every account in the figures must have been read lately: one bank read just now says nothing of another
	// whose read has been failing, and an alert on its stale figures would mislead.
	fresh := page.State == model.StateLive && pageKinds && page.Updated != nil && now.Sub(*page.Updated) <= freshFor
	cur := page.Currency
	today := model.DateOf(now)
	period := page.Period

	if on(model.AlertOnCourse) && fresh {
		if over, perDay, ok := onCourse(period, page.Today, now.Hour()); ok {
			title, body := onCourseWords(over, perDay, page.Today, period.Last, cur)
			add(model.AlertOnCourse, string(period.First), string(today), title, body)
		}
	}
	if on(model.AlertLateTopUp) && fresh {
		worked |= model.AlertLateTopUp.Bit()
		if e := period.Now.Expected; e != nil && lateEnough(*e, period.Every, page.Updated, loc) {
			title, body := lateTopUpWords(*e, period.Every, cur)
			add(model.AlertLateTopUp, string(period.First), "", title, body)
		}
	}
	if on(model.AlertRegular) && fresh {
		reg, err := v.Regular(ctx, p)
		if err != nil {
			return nil, 0, err
		}
		worked |= model.AlertRegular.Bit()
		for _, g := range changed(reg) {
			title, body := regularWords(g, reg.Currency)
			// The subject holds nothing that moves with the rate, so that a change is told once.
			add(model.AlertRegular, g.Stream+"|"+string(g.Flag)+"|"+string(g.FlagDay), "", title, body)
		}
	}
	if on(model.AlertLimit) && fresh {
		lim, err := v.Limits(ctx, p)
		if err != nil {
			return nil, 0, err
		}
		worked |= model.AlertLimit.Bit()
		for _, r := range lim.Rows {
			first, _ := rules.LimitWindow(r.Every, page.Today, period.First, period.Last)
			subject := strconv.FormatInt(r.Category, 10) + "|" + string(first) + "|"
			if r.State == model.LimitCaution || r.State == model.LimitOver {
				title, body := limitWords(r, false, lim.Currency)
				add(model.AlertLimit, subject+"80", "", title, body)
				// Already over: the 80% word would read wrongly, so it is only recorded.
				out[len(out)-1].Silent = r.State == model.LimitOver
			}
			if r.State == model.LimitOver {
				title, body := limitWords(r, true, lim.Currency)
				add(model.AlertLimit, subject+"over", "", title, body)
			}
		}
	}
	if evening && period.Budget != nil {
		left := period.Now.BudgetLeft
		if over := overspent(period); over > 0 {
			left = -over
		}
		title, body := eveningWords(left, dailyLeft(period, page.Today, now.Hour()), period.Every, page.Today, period.Last, cur)
		if page.Updated != nil && now.Sub(*page.Updated) > readGap {
			body = join(body, readWords(*page.Updated, now))
		}
		add(model.AlertEvening, string(today), string(today), title, body)
	}
	return out, worked, nil
}

// onCourse says whether the budget ends overspent at the pace so far, by how much, and what a day keeps it.
func onCourse(p *model.PeriodFigures, today model.Date, hour int) (over, perDay model.Cents, ok bool) {
	pace := p.Now.Pace
	if pace == nil || p.Budget == nil || (pace.Kind != model.PaceRunsOut && pace.Kind != model.PaceUseExtra) {
		return 0, 0, false
	}
	// The pace already says how much more than the budget left is still to be spent.
	over = pace.Amount + overspent(p)
	if over <= 0 {
		return 0, 0, false
	}
	return over, dailyLeft(p, today, hour), true
}

// dailyLeft is what each day still to come in the period may take of the budget left, once the regular payments
// still due are set aside: nothing when they take all of it, or no day is left. Today is one of those days until
// the evening alert's hour, by the person's own clock.
func dailyLeft(p *model.PeriodFigures, today model.Date, hour int) model.Cents {
	left := p.Now.BudgetLeft
	if c := p.StillToCome; c != nil {
		left -= c.Amount
	}
	days := today.DaysTo(p.Last)
	if hour < eveningHour {
		days++
	}
	if days <= 0 {
		return 0
	}
	return max(0, left) / model.Cents(days)
}

// overspent is how much more than its budget the period has spent already: what is left is never below nothing.
func overspent(p *model.PeriodFigures) model.Cents {
	return max(0, p.Spent-*p.Budget)
}

// lateEnough says the top-up has been waited for past its allowance, and the banks were read since 09:00 on the
// day after.
func lateEnough(e model.Expected, every model.Length, read *time.Time, loc *time.Location) bool {
	usual, err := model.ParseDate(e.On)
	if err != nil || read == nil {
		return false
	}
	allowance := 0
	switch every {
	case model.Weekly:
		allowance = 2
	case model.Monthly:
		allowance = 4
	}
	from := usual.AddDays(allowance + 1)
	start, err := time.ParseInLocation(time.DateTime, string(from)+" "+strconv.Itoa(topUpHour)+":00:00", loc)
	return err == nil && !read.Before(start)
}

// changed are the regular payments whose flag is up, down or stopped, those left out apart, and a stopped one
// whose last date the person is not shown, as they are not to learn from the alert what their look-back hides.
func changed(reg model.RegularPage) []model.RegularPayment {
	var out []model.RegularPayment
	for _, list := range [][]model.RegularPayment{reg.Coming, reg.Later, reg.Stopped} {
		for _, g := range list {
			if g.LeftOut || g.FlagDay == "" {
				continue
			}
			if g.Flag == model.RegularUp || g.Flag == model.RegularDown || g.Flag == model.RegularStopped && g.LastSeen != "" {
				out = append(out, g)
			}
		}
	}
	return out
}
