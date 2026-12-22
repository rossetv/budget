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
	// last is how many periods back there is anything for this person: to the oldest period stored, or, where a
	// limit hides none of it, to the one of the first entry in reach, whatever is stored before that.
	last int
}

// within counts whole periods: one is in reach if any of its days is. Where the earliest of them holds no
// entry, the limit starts on its own first day instead, as when nothing older is stored.
func within(l model.LookBack, r model.Rules, track model.Date) money {
	m := money{rules: r, track: track, last: r.Oldest()}
	if l == model.LookBackEverything {
		return m
	}
	m.since = firstDay(l, r.Today())
	ago, start := r.Ago(m.since), m.since
	if ago <= r.Oldest() {
		start = r.Frame(ago).First
	}
	first := r.Today() // the day of the first entry in reach
	for _, s := range r.Spending() {
		if s.Day() < start {
			break // they are newest first
		}
		first = min(first, s.Day())
	}
	if entry := r.Ago(first); entry >= ago {
		m.since = start
	} else {
		m.last = entry
	}
	return m
}

// cut says that the tracking start is where the periods end.
func (m money) cut() bool {
	return m.track != "" && m.rules.Frame(m.last).First == min(m.track, m.rules.Today())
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

// ago is Rules.Ago with the periods older than this person's oldest taken as not there.
func (m money) ago(d model.Date) int {
	if ago := m.rules.Ago(d); ago <= m.last {
		return ago
	}
	return m.rules.Oldest() + 1
}

// period checks the limit first, so that a person past it cannot tell whether anything is stored there. Where
// the look-back reaches as far as the tracking start, it is the start that is named.
func (m money) period(ago int) (model.PeriodSum, error) {
	switch {
	case m.since != "" && ago > m.reach() && m.reach() <= m.last && (m.reach() != m.last || !m.cut()):
		return model.PeriodSum{}, &OutOfReachError{Since: m.since}
	case ago > m.last && m.cut():
		return model.PeriodSum{}, &model.NotTrackedError{From: m.track}
	case ago < 0 || ago > m.last:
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

func (m money) oldest() int { return min(m.last, m.reach()) }

// limited says that the look-back is where the periods end. That holds as well when the store ends there
// too, because the difference would tell whether something older exists.
func (m money) limited() bool { return m.since != "" && m.last >= m.reach() || m.cut() }
