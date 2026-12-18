package rules

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	// An amount is regular once it has come this many times on one weekday, mostly a week apart.
	// Twice can be chance, and a wrong budget is worse than none.
	regularTimes = 3
	// Moving the known top-up to another pocket or another weekday takes fewer, since the amount tells it apart.
	movedTimes = 2
	// For this long after the first regular transfer its rivals can still turn out to be the top-up.
	// Then it is settled, and only its own absence changes it.
	settleDays = 8 * 7
)

// stream is everything that comes from one of the owner's other accounts on one weekday.
type stream struct {
	pocket  string
	weekday time.Weekday
}

// arrival is money reaching the shown account from another of the owner's accounts.
type arrival struct {
	stream
	day    model.Date
	minute int // of the day, or noMinute
	amount model.Cents
}

// noMinute is further from any time of day than another one can be.
const noMinute = math.MaxInt32

// reign is the time for which one stream was the top-up, until the next reign begins.
type reign struct {
	stream
	from model.Date // empty for the first, which reaches back to the oldest entry
}

type topUp struct {
	day    model.Date
	amount model.Cents
}

// learnTopUp gives the weekday of the top-up now in force, and every top-up that came, oldest first.
// ok is false while no transfer repeats.
func learnTopUp(arrivals []arrival, today model.Date) (weekday time.Weekday, topUps []topUp, ok bool) {
	// The whole order is fixed, so that the order of the entries never matters.
	slices.SortFunc(arrivals, func(a, b arrival) int {
		return cmp.Or(cmp.Compare(a.day, b.day), cmp.Compare(a.pocket, b.pocket), cmp.Compare(a.minute, b.minute), cmp.Compare(a.amount, b.amount))
	})
	type transfer struct {
		stream
		amount model.Cents
	}
	var settled model.Date
	var starts []stream
	seen := map[transfer][]arrival{}
	for _, a := range arrivals {
		if settled != "" && a.day > settled {
			break
		}
		t := transfer{a.stream, a.amount}
		seen[t] = append(seen[t], a)
		if repeatsWeekly(seen[t]) {
			if settled == "" {
				settled = a.day.AddDays(settleDays)
			}
			if !slices.Contains(starts, a.stream) {
				starts = append(starts, a.stream)
			}
		}
	}

	var best int64
	for _, s := range starts {
		reigns, all := follow(arrivals, s, today)
		if w := weight(all, settled); w > best {
			best, weekday, topUps = w, reigns[len(reigns)-1].weekday, all
		}
	}
	return weekday, topUps, best > 0
}

// follow goes from one stream to each that took its place.
func follow(arrivals []arrival, start stream, today model.Date) ([]reign, []topUp) {
	reigns := []reign{{stream: start}}
	for {
		topUps := pick(arrivals, reigns)
		next, ok := successor(arrivals, reigns[len(reigns)-1], topUps, today)
		if !ok {
			return reigns, topUps
		}
		reigns = append(reigns, next)
	}
}

// successor finds the first stream that took over from the one in force: the same transfer, weeks running, while
// the one in force stayed away.
func successor(arrivals []arrival, now reign, topUps []topUp, today model.Date) (next reign, ok bool) {
	var decided model.Date
	for _, a := range arrivals {
		if a.stream == now.stream || a.day <= now.from {
			continue
		}
		later := slices.IndexFunc(topUps, func(t topUp) bool { return t.day >= a.day })
		last := len(topUps) - 1
		if later >= 0 {
			last = later - 1
		}
		if last < 0 {
			continue
		}
		old := topUps[last]
		times := regularTimes
		if a.amount == old.amount && (a.pocket == now.pocket || a.weekday == now.weekday) {
			times = movedTimes
		} else if slices.ContainsFunc(arrivals, func(b arrival) bool {
			return b.stream == a.stream && b.amount == a.amount && b.day > now.from && b.day < old.day
		}) {
			// It already came beside the top-up, so it is something else.
			continue
		}
		end := a.day.AddDays(7 * (times - 1))
		if !weeksRunning(arrivals, a, times) {
			continue
		}
		// The old one must have missed two of its own days too, and the second must be over.
		at := max(end, old.day.AddDays(7*movedTimes))
		if at > end && at >= today || later >= 0 && topUps[later].day <= at {
			continue
		}
		if !ok || at < decided {
			next, decided, ok = reign{a.stream, a.day}, at, true
		}
	}
	return next, ok
}

func weeksRunning(arrivals []arrival, first arrival, times int) bool {
	for i := 1; i < times; i++ {
		day := first.day.AddDays(7 * i)
		if !slices.ContainsFunc(arrivals, func(b arrival) bool {
			return b.day == day && b.pocket == first.pocket && b.amount == first.amount
		}) {
			return false
		}
	}
	return true
}

// pick gives the one top-up of each day on which the stream then in force brought anything.
func pick(arrivals []arrival, reigns []reign) []topUp {
	parts := make([][]arrival, len(reigns))
	regular := map[model.Cents][]arrival{}
	for i, r := range reigns {
		for _, a := range arrivals {
			if a.stream == r.stream && a.day >= r.from && (i+1 == len(reigns) || a.day < reigns[i+1].from) {
				parts[i] = append(parts[i], a)
				regular[a.amount] = append(regular[a.amount], a)
			}
		}
	}
	for amount, all := range regular {
		if !repeatsWeekly(all) {
			delete(regular, amount)
		}
	}
	// The amount that came before wins over a new one, and any regular one over a stray. Only then does the time decide.
	rank := func(a arrival) int {
		same := regular[a.amount]
		switch {
		case same == nil:
			return 2
		case same[0].day == a.day:
			return 1
		}
		return 0
	}
	var out []topUp
	for _, part := range parts {
		usual := usualMinute(part, regular)
		for len(part) > 0 {
			n := 1
			for n < len(part) && part[n].day == part[0].day {
				n++
			}
			best := slices.MinFunc(part[:n], func(a, b arrival) int {
				return cmp.Or(
					cmp.Compare(rank(a), rank(b)),
					cmp.Compare(distance(a.minute, usual), distance(b.minute, usual)),
					cmp.Compare(b.amount, a.amount),
				)
			})
			out = append(out, topUp{best.day, best.amount})
			part = part[n:]
		}
	}
	return out
}

// days gives each day once, oldest first.
func days(all []arrival) []model.Date {
	var out []model.Date
	for _, a := range all {
		out = append(out, a.day)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// repeatsWeekly allows for skipped weeks but not for a fortnightly or monthly habit.
func repeatsWeekly(all []arrival) bool {
	on := days(all)
	if len(on) < regularTimes {
		return false
	}
	weekly := 0
	for i := 1; i < len(on); i++ {
		if on[i-1].DaysTo(on[i]) == 7 {
			weekly++
		}
	}
	return weekly*2 >= len(on)-1
}

// weight compares rivals: the money they brought times the weeks they came. Weeks alone would let a small weekly
// transfer win whenever the top-up skips one, and money alone a few large ones.
func weight(all []topUp, until model.Date) int64 {
	var money, weeks int64
	for _, t := range all {
		if t.day <= until {
			money += int64(t.amount)
			weeks++
		}
	}
	return money * weeks
}

// usualMinute is the middle time of day of the regular amount that brought the most.
func usualMinute(part []arrival, regular map[model.Cents][]arrival) int {
	minutes := map[model.Cents][]int{}
	for _, a := range part {
		if regular[a.amount] != nil && a.minute != noMinute {
			minutes[a.amount] = append(minutes[a.amount], a.minute)
		}
	}
	usual, most := noMinute, model.Cents(0)
	for amount, all := range minutes {
		if w := amount * model.Cents(len(all)*len(all)); w > most || w == most && all[0] < usual {
			slices.Sort(all)
			usual, most = all[(len(all)-1)/2], w
		}
	}
	return usual
}

func distance(minute, usual int) int { return max(minute-usual, usual-minute) }
