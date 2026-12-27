package rules

import (
	"cmp"
	"crypto/hmac"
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
	ID          string // the entry's, where the caller needs to tell one in Taken from another
	Key         string // the merchant, in a form that compares
	Name        string // as shown
	Day         model.Date
	Amount      model.Cents
	DirectDebit bool // the bank says so
	// Excluded is for one the person left out of the figures: it pays a regular payment, but does not count
	// towards finding one.
	Excluded bool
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
	Taken    []Purchase // the purchases that paid it and count, oldest cycle first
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
	taken         []Purchase
}

// FindRegular finds the regular payments in purchases dated up to today, as FindRegularUntil does.
func FindRegular(purchases []Purchase, today model.Date, secret []byte) []Regular {
	return FindRegularUntil(purchases, today, today, secret)
}

// FindRegularUntil finds the regular payments in purchases dated up to until, which may lie after today: a payment
// listed with a later date is paid already. A payment out to one place, of one amount,
// that comes weekly on one weekday or monthly on one day at least three times is regular. Another amount where the
// usual one did not come that cycle is the same payment at a new price: on its exact day, or else within the days'
// allowance when nothing else there since the last payment could be it, at once if it is within a quarter of the usual
// amount, and only once the allowance is over without the usual one if further off. An excluded purchase is never a
// new price.
// Each one's ID is keyed with secret, so that a member cannot try dates against it.
func FindRegularUntil(purchases []Purchase, today, until model.Date, secret []byte) []Regular {
	byKey := map[string][]Purchase{}
	for _, p := range purchases {
		if p.Day <= until {
			byKey[p.Key] = append(byKey[p.Key], p)
		}
	}
	var out []Regular
	for key, all := range byKey {
		slices.SortStableFunc(all, func(a, b Purchase) int {
			return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.Amount, b.Amount), cmp.Compare(a.Name, b.Name))
		})
		out = append(out, regularsOf(key, all, today, secret)...)
	}
	slices.SortFunc(out, func(a, b Regular) int {
		return cmp.Or(cmp.Compare(stoppedLast(a), stoppedLast(b)), cmp.Compare(a.Next, b.Next), cmp.Compare(a.ID, b.ID))
	})
	return out
}

func regularsOf(key string, all []Purchase, today model.Date, secret []byte) []Regular {
	days := map[model.Cents][]model.Date{}
	for _, p := range all {
		if d := days[p.Amount]; !p.Excluded && (len(d) == 0 || d[len(d)-1] != p.Day) {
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
	regular := map[model.Cents]bool{}
	for _, starts := range since {
		for amount := range starts {
			regular[amount] = true
		}
	}
	type found struct {
		l *line
		r model.Rhythm
		g Regular
		// kept is false for a stream that has missed too many cycles to be listed; it still holds its place in the order.
		kept bool
	}
	var streams []found
	for r, starts := range since {
		for _, l := range readLines(r, starts, regular, all, today) {
			g, ok := l.regular(key, r, today)
			streams = append(streams, found{l, r, g, ok})
		}
	}
	slices.SortFunc(streams, func(a, b found) int {
		return cmp.Or(cmp.Compare(cadenceOf(a.r), cadenceOf(b.r)), cmp.Compare(a.l.firstDay, b.l.firstDay),
			cmp.Compare(a.l.first, b.l.first), cmp.Compare(a.r.Every, b.r.Every), cmp.Compare(a.r.Day, b.r.Day))
	})
	var out []Regular
	ordinal := map[model.Cadence]int{}
	for _, f := range streams {
		c := cadenceOf(f.r)
		ordinal[c]++
		if f.kept {
			f.g.ID = streamID(secret, key, c, ordinal[c])
			out = append(out, f.g)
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

// readLines goes through the purchases that fit a rhythm, one cycle at a time. regular are the amounts that come
// regularly in any rhythm.
func readLines(r model.Rhythm, starts map[model.Cents]model.Date, regular map[model.Cents]bool, all []Purchase, today model.Date) []*line {
	bySlot := map[model.Date][]*Purchase{}
	var slots []model.Date
	for i := range all {
		p := &all[i]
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
		var left []*Purchase
		for _, p := range bySlot[slot] {
			if l := holding(lines, p.Amount); l != nil {
				l.pay(slot, *p, false)
				paid[l] = true
			} else {
				left = append(left, p)
			}
		}
		// One on the exact day is the likeliest new price, so it is taken first.
		slices.SortStableFunc(left, func(a, b *Purchase) int { return cmp.Compare(boolInt(a.Day != slot), boolInt(b.Day != slot)) })
		for _, p := range left {
			if l := holding(lines, p.Amount); l != nil { // another payment of an amount a line just took
				l.pay(slot, *p, false)
				continue
			}
			_, ownRhythm := starts[p.Amount]
			i := slices.IndexFunc(lines, func(l *line) bool { return !paid[l] })
			// Off its day, an amount far from the usual one is a new price only once the usual payment can no longer
			// come. A near one is not made to wait, or the bill would show as paid and still to come at once.
			until := slot.AddDays(shift(r.Every))
			if i >= 0 && !p.Excluded && (p.Day == slot || (until < today || nearPrice(p.Amount, lines[i].amount)) &&
				(ownRhythm || !regular[p.Amount]) && !anotherSince(all, p, lines, regular, lines[i].day, until)) {
				l := lines[i]
				l.previous, l.previousDay, l.amount = l.amount, l.day, p.Amount
				l.pay(slot, *p, true)
				paid[l] = true
			} else if s, ok := starts[p.Amount]; ok && p.Day >= s {
				l := &line{amount: p.Amount, first: p.Amount, firstDay: p.Day}
				l.pay(slot, *p, false)
				lines = append(lines, l)
				paid[l] = true
			}
		}
	}
	return lines
}

// nearPrice says whether amount is within a quarter of the usual one, above or below.
func nearPrice(amount, usual model.Cents) bool {
	return max(amount-usual, usual-amount)*4 <= usual
}

// anotherSince says whether there is, after after and up to until, a purchase other than p that no regular payment
// accounts for: at a place bought from like that, p is as likely to be one more of them as a new price.
func anotherSince(all []Purchase, p *Purchase, lines []*line, regular map[model.Cents]bool, after, until model.Date) bool {
	for i := range all {
		// Told apart by place: two purchases alike in everything are still two.
		if q := &all[i]; q != p && q.Day > after && q.Day <= until && !regular[q.Amount] && holding(lines, q.Amount) == nil {
			return true
		}
	}
	return false
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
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
	if !p.Excluded {
		l.taken = append(l.taken, p)
	}
}

// regular makes the payment a line stands for, unless it has missed enough cycles to be forgotten.
func (l *line) regular(key string, r model.Rhythm, today model.Date) (Regular, bool) {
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
		Key: key, Name: l.name, Rhythm: r, Cadence: cadence,
		DirectDebit: l.directDebit, Amount: l.amount, Flag: model.RegularNone, LastSeen: l.day, Next: next, Taken: l.taken,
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

// streamID is the place of a stream among those of its merchant and cadence, keyed with secret so that it cannot be
// tried against. It does not hold the stream's dates or amounts, which move when the first payments are dropped,
// excluded or backfilled; two streams of one merchant and cadence may swap places when an older one is found late.
func streamID(secret []byte, key string, cadence model.Cadence, ordinal int) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(key + "\x00" + string(cadence) + "\x00" + strconv.Itoa(ordinal)))
	return string(cadence) + "/" + hex.EncodeToString(mac.Sum(nil)[:6])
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
