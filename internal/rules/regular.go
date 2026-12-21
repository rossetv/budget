package rules

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"

	"github.com/rossetv/budget/internal/model"
)

// missedBeforeDropped is how many cycles a regular payment may miss before it is no longer listed at all.
const missedBeforeDropped = 3

// Purchase is one payment out that counts as spending, in the currency of its account.
type Purchase struct {
	Key         string // the merchant, in a form that compares
	Name        string // as shown
	Day         model.Date
	Amount      model.Cents
	DirectDebit bool // the bank says so
}

// Regular is a payment that comes weekly or monthly, with what became of it lately.
type Regular struct {
	ID          string // stays through price changes and slot drift
	Key, Name   string
	Rhythm      model.Rhythm // Weekly with Day 1 (Monday) to 7, or Monthly with the day of the month
	Cadence     model.Cadence
	DirectDebit bool
	Amount      model.Cents // the usual one, now
	Previous    *model.Cents
	PreviousDay model.Date // when the one before the price change was paid; empty without a previous price
	// Flag is up or down while the latest payment is the one that changed price, stopped when the next
	// one is late by more than its allowance, and none otherwise.
	Flag     model.RegularFlag
	LastSeen model.Date
	Next     model.Date // the day it is expected, before any allowance; empty once stopped
}

// line is one regular payment while its history is read in order.
type line struct {
	amount, first model.Cents
	firstDay      model.Date
	previous      model.Cents
	previousDay   model.Date // the last payment at the previous price
	changed       bool       // the latest payment was a new price
	slot, day     model.Date
	name          string
	directDebit   bool
}

// FindRegular finds the regular payments in purchases dated up to today. A payment out to one place, of one amount,
// that comes weekly on one weekday or monthly on one day at least three times is regular. The same payment at a new
// amount on its exact day, where the usual one did not come that cycle, is the same payment at a new price.
func FindRegular(purchases []Purchase, today model.Date) []Regular {
	byKey := map[string][]Purchase{}
	for _, p := range purchases {
		if p.Day <= today {
			byKey[p.Key] = append(byKey[p.Key], p)
		}
	}
	var out []Regular
	for key, all := range byKey {
		slices.SortStableFunc(all, func(a, b Purchase) int {
			return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.Amount, b.Amount), cmp.Compare(a.Name, b.Name))
		})
		out = append(out, regularsOf(key, all, today)...)
	}
	slices.SortFunc(out, func(a, b Regular) int {
		return cmp.Or(cmp.Compare(stoppedLast(a), stoppedLast(b)), cmp.Compare(a.Next, b.Next), cmp.Compare(a.ID, b.ID))
	})
	return out
}

func regularsOf(key string, all []Purchase, today model.Date) []Regular {
	days := map[model.Cents][]model.Date{}
	for _, p := range all {
		if d := days[p.Amount]; len(d) == 0 || d[len(d)-1] != p.Day {
			days[p.Amount] = append(d, p.Day)
		}
	}
	// since is the first day each amount came regularly, in each rhythm.
	since := map[model.Rhythm]map[model.Cents]model.Date{}
	for amount, on := range days {
		for _, r := range runsOf(on) {
			if r.Every == model.Daily {
				continue
			}
			if since[r.Rhythm] == nil {
				since[r.Rhythm] = map[model.Cents]model.Date{}
			}
			since[r.Rhythm][amount] = r.since
		}
	}
	type found struct {
		r model.Rhythm
		l *line
	}
	var lines []found
	for r, starts := range since {
		for _, l := range readLines(r, starts, all) {
			lines = append(lines, found{r, l})
		}
	}
	// A stream's id is its place among those at the merchant of the same cadence, oldest first, counting the ones
	// since forgotten. It holds no date, since a member could try the days against it to learn a date before
	// their look-back.
	slices.SortFunc(lines, func(a, b found) int {
		return cmp.Or(cmp.Compare(a.l.firstDay, b.l.firstDay), cmp.Compare(a.l.first, b.l.first),
			cmp.Compare(a.r.Every, b.r.Every), cmp.Compare(a.r.Day, b.r.Day))
	})
	var out []Regular
	ordinal := map[model.Cadence]int{}
	for _, f := range lines {
		cadence := cadenceOf(f.r)
		n := ordinal[cadence]
		ordinal[cadence]++
		if g, ok := f.l.regular(key, f.r, n, today); ok {
			out = append(out, g)
		}
	}
	return out
}

func cadenceOf(r model.Rhythm) model.Cadence {
	if r.Every == model.Monthly {
		return model.CadenceMonthly
	}
	return model.CadenceWeekly
}

// readLines goes through the purchases that fit a rhythm, one cycle at a time.
func readLines(r model.Rhythm, starts map[model.Cents]model.Date, all []Purchase) []*line {
	bySlot := map[model.Date][]Purchase{}
	var slots []model.Date
	for _, p := range all {
		if s, ok := slotOf(r, p.Day); ok {
			if bySlot[s] == nil {
				slots = append(slots, s)
			}
			bySlot[s] = append(bySlot[s], p)
		}
	}
	slices.Sort(slots)
	var lines []*line
	for _, slot := range slots {
		paid := map[*line]bool{}
		var left []Purchase
		for _, p := range bySlot[slot] {
			if l := holding(lines, p.Amount); l != nil {
				l.pay(slot, p, false)
				paid[l] = true
			} else {
				left = append(left, p)
			}
		}
		for _, p := range left {
			if l := holding(lines, p.Amount); l != nil { // another payment of an amount a line just took
				l.pay(slot, p, false)
				continue
			}
			if i := slices.IndexFunc(lines, func(l *line) bool { return !paid[l] }); i >= 0 && p.Day == slot {
				l := lines[i]
				l.previous, l.previousDay, l.amount = l.amount, l.day, p.Amount
				l.pay(slot, p, true)
				paid[l] = true
			} else if s, ok := starts[p.Amount]; ok && p.Day >= s {
				l := &line{amount: p.Amount, first: p.Amount, firstDay: p.Day}
				l.pay(slot, p, false)
				lines = append(lines, l)
				paid[l] = true
			}
		}
	}
	return lines
}

func holding(lines []*line, amount model.Cents) *line {
	for _, l := range lines {
		if l.amount == amount {
			return l
		}
	}
	return nil
}

func (l *line) pay(slot model.Date, p Purchase, changed bool) {
	if slot > l.slot {
		l.changed = false
	}
	l.changed = l.changed || changed
	l.slot, l.day, l.name, l.directDebit = max(l.slot, slot), max(l.day, p.Day), p.Name, p.DirectDebit
}

// regular makes the payment a line stands for, unless it has missed enough cycles to be forgotten.
func (l *line) regular(key string, r model.Rhythm, ordinal int, today model.Date) (Regular, bool) {
	allowance := shift(r.Every)
	next := nextStart(r, l.slot)
	missed, due := 0, next
	for due.AddDays(allowance) < today && missed < missedBeforeDropped {
		missed++
		due = nextStart(r, due)
	}
	if missed >= missedBeforeDropped {
		return Regular{}, false
	}
	cadence := cadenceOf(r)
	g := Regular{
		ID: streamID(key, cadence, ordinal), Key: key, Name: l.name, Rhythm: r, Cadence: cadence,
		DirectDebit: l.directDebit, Amount: l.amount, Flag: model.RegularNone, LastSeen: l.day, Next: next,
	}
	switch {
	case missed > 0:
		g.Flag, g.Next = model.RegularStopped, ""
	case l.changed:
		prev := l.previous
		g.Previous, g.PreviousDay = &prev, l.previousDay
		g.Flag = model.RegularUp
		if prev > l.amount {
			g.Flag = model.RegularDown
		}
	}
	return g, true
}

func streamID(key string, cadence model.Cadence, ordinal int) string {
	sum := sha256.Sum256([]byte(key + "\x00" + strconv.Itoa(ordinal)))
	return string(cadence) + "/" + hex.EncodeToString(sum[:6])
}

// Coming is the regular payments of a period that are still to come, and those that are expected after it.
type Coming struct {
	Soon, Later       []Regular
	SoonSum, LaterSum model.Cents
}

// SplitRegular divides regular payments by whether they are expected by the end of the period. A payment already
// paid this cycle is expected next cycle, and a stopped one is in neither.
func SplitRegular(streams []Regular, end model.Date) Coming {
	var c Coming
	for _, g := range streams {
		switch {
		case g.Flag == model.RegularStopped:
		case g.Next <= end:
			c.Soon, c.SoonSum = append(c.Soon, g), c.SoonSum+g.Amount
		default:
			c.Later, c.LaterSum = append(c.Later, g), c.LaterSum+g.Amount
		}
	}
	return c
}

func stoppedLast(g Regular) int {
	if g.Flag == model.RegularStopped {
		return 1
	}
	return 0
}
