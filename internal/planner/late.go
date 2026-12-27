package planner

import (
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	alertAfter = 3  // working days, which the banks may take
	alertUntil = 14 // days, after which it is no longer news
)

// Overdue is a late due time that is worth telling the person of.
type Overdue struct {
	Line, Name string // the line's id and name
	Due        model.Date
	InMonth    bool // the line is due in a month, not on a day
}

// Late gives the late times to alert of today. A time due before its line was made is none of them.
func (p Plan) Late() []Overdue {
	from := p.Today.AddDays(-alertUntil)
	var out []Overdue
	for i, times := range p.Match(from, p.Today) {
		l := p.Lines[i]
		for _, t := range times {
			if t.State == StateLate && t.Due >= l.Created && workingDays(t.Due, p.knownTo(l, t.Due)) >= alertAfter {
				out = append(out, Overdue{l.ID, l.Name, t.Due, l.InAMonth()})
			}
		}
	}
	return out
}

// knownTo is the last day of which it can be said that the time was not paid: the account's last read, unless
// it is the person who says so.
func (p Plan) knownTo(l Line, due model.Date) model.Date {
	said := slices.ContainsFunc(p.Ticks, func(t Tick) bool { return t.Line == l.ID && t.Due == due && (t.Paid || t.Day == "") })
	if l.Account == "" || l.ByHand || said {
		return p.Today
	}
	return min(p.Today, p.Accounts[l.Account].Read)
}

// workingDays counts Monday to Friday after one day up to and including another.
func workingDays(after, upTo model.Date) int {
	n := 0
	for d := after.AddDays(1); d <= upTo; d = d.AddDays(1) {
		if w := d.Weekday(); w != time.Saturday && w != time.Sunday {
			n++
		}
	}
	return n
}
