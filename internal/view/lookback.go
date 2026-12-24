package view

import (
	"time"

	"github.com/rossetv/budget/internal/model"
)

// money is the only way to the stored entries, and lets out nothing from before since. The rules have
// already left out what is before the tracking start.
type money struct {
	rules model.Rules
	since model.Date // the first day of the oldest period in reach; empty without a limit
	track model.Date // the tracking start; empty without one

	person   int64 // who looks
	accounts []model.Account
}

// within counts whole periods: one is in reach if any of its days is. A limit that reaches past everything
// stored starts on its own first day.
func within(p model.Person, r model.Rules, l model.Ledger) money {
	m := money{rules: r, track: l.Installation.TrackFrom, person: p.ID, accounts: l.Accounts}
	if p.LookBack == model.LookBackEverything {
		return m
	}
	m.since = firstDay(p.LookBack, r.Today())
	if ago := r.Ago(m.since); ago <= r.Oldest() {
		m.since = r.Period(ago).First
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

// reach is how many periods back the limit goes, and past Oldest when it goes past everything stored.
func (m money) reach() int {
	if m.since == "" {
		return m.rules.Oldest()
	}
	return m.rules.Ago(m.since)
}

// period checks the limit first, so that a person past it cannot tell whether anything is stored there. Where
// the look-back reaches as far as the tracking start, it is the start that is named.
func (m money) period(ago int) (model.PeriodSum, error) {
	switch {
	case m.since != "" && ago > m.reach() && m.reach() <= m.rules.Oldest() && (m.reach() != m.rules.Oldest() || !m.cut()):
		return model.PeriodSum{}, &OutOfReachError{Since: m.since}
	case ago > m.rules.Oldest() && m.cut():
		return model.PeriodSum{}, &model.NotTrackedError{From: m.track}
	case ago < 0 || ago > m.rules.Oldest():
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

func (m money) oldest() int { return min(m.rules.Oldest(), m.reach()) }

// limited says that the look-back is where the periods end. That holds as well when the store ends there
// too, because the difference would tell whether something older exists.
func (m money) limited() bool { return m.since != "" && m.rules.Oldest() >= m.reach() || m.cut() }
