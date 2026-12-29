package view

import (
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

// money is the only way to the stored entries, and lets out nothing from before since. The rules have
// already left out what is before the tracking start. For a person with a limit nothing here may depend on whether
// anything is stored before it: ask money, not its rules, how far back the periods go.
type money struct {
	rules model.Rules
	since model.Date // the first day of the oldest period in reach, or where the tracking start is later the limit's own; empty without a limit
	track model.Date // the tracking start; empty without one

	person   int64 // who looks
	accounts []model.Account
}

// within counts whole periods: one is in reach if any of its days is, whether or not anything is stored in it.
func within(p model.Person, r *rules.Rules, l model.Ledger) money {
	m := money{rules: r, track: l.Installation.TrackFrom, person: p.ID, accounts: l.Accounts}
	if p.LookBack == model.LookBackEverything {
		return m
	}
	m.since = firstDay(p.LookBack, r.Today())
	r = r.BackTo(m.since)
	m.rules = r
	if ago := r.Ago(m.since); ago <= r.Oldest() {
		m.since = r.Frame(ago).First
	}
	return m
}

// cut says that the tracking start is where the periods end.
func (m money) cut() bool {
	return m.track != "" && m.rules.Period(m.rules.Oldest()).First == min(m.track, m.rules.Today())
}

// from is the first day this person may see: the later of the look-back and the tracking start.
func (m money) from() model.Date { return max(m.since, m.track) }

// firstDay takes a limit it does not know for the shortest.
func firstDay(l model.LookBack, today model.Date) model.Date {
	switch l {
	case model.LookBackMonth:
		return monthsBefore(today, 1)
	case model.LookBackQuarter:
		return monthsBefore(today, 3)
	case model.LookBackYear:
		return monthsBefore(today, 12)
	}
	return today
}

// monthsBefore gives the last day of a month too short to have the same day: a month before 31 March is
// the end of February.
func monthsBefore(d model.Date, months int) model.Date {
	t, _ := time.Parse(time.DateOnly, string(d))
	before := t.AddDate(0, -months, 0)
	if before.Day() != t.Day() {
		before = before.AddDate(0, 0, -before.Day())
	}
	return model.DateOf(before)
}

// reach is how many periods back the limit goes, and past the rules' Oldest when it goes past the tracking start.
func (m money) reach() int {
	if m.since == "" {
		return m.rules.Oldest()
	}
	return m.rules.Ago(m.since)
}

// period refuses what is past the limit by the limit alone. Where the look-back reaches as far as the tracking
// start, it is the start that is named.
func (m money) period(ago int) (model.PeriodSum, error) {
	switch {
	case m.since > m.track && ago > m.reach():
		return model.PeriodSum{}, &OutOfReachError{Since: m.since}
	case ago > m.rules.Oldest() && m.cut():
		return model.PeriodSum{}, &model.NotTrackedError{From: m.track}
	case ago < 0 || ago > m.oldest():
		return model.PeriodSum{}, model.ErrNotFound
	}
	return m.rules.Period(ago), nil
}

func (m money) spending() []model.Spending {
	all := m.rules.Spending()
	for i, s := range all {
		if s.Day() < m.since {
			return all[:i] // they are newest first
		}
	}
	return all
}

// everything is for the admin's list of ways of paying, which holds every card that has appeared, whatever
// the admin's own look-back.
func (m money) everything() []model.Spending { return m.rules.Spending() }

// oldest is how many periods back the history goes: for a person with a limit to the oldest entry they may see,
// as periods stored before it must not tell of themselves.
func (m money) oldest() int {
	if m.since == "" {
		return m.rules.Oldest()
	}
	seen := m.spending()
	if len(seen) == 0 {
		return 0
	}
	return m.rules.Ago(seen[len(seen)-1].Day())
}

// history is the first day of the oldest period, and today for a person with a limit who may see no entry.
func (m money) history() model.Date {
	if m.since != "" && len(m.spending()) == 0 {
		return m.rules.Today()
	}
	return m.rules.Frame(m.oldest()).First
}

// limited says that something may be hidden where the periods end: always for a person with a look-back, because
// anything else would tell whether something older exists.
func (m money) limited() bool { return m.since != "" || m.cut() }
