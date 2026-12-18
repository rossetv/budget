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
	// How far back rivals are compared, so that a new habit can replace an old one.
	compareDays = 8 * 7
)

// arrival is money reaching the shown account from another of the owner's accounts.
type arrival struct {
	pocket string
	day    model.Date
	minute int // of the day, or noMinute
	amount model.Cents
}

// noMinute is further from any time of day than another one can be.
const noMinute = math.MaxInt32

// stream is everything that comes from one pocket on one weekday.
type stream struct {
	pocket  string
	weekday time.Weekday
}

// learnTopUp finds the weekly top-up and gives its weekday and its amount on each day it came.
// ok is false while no transfer repeats.
func learnTopUp(arrivals []arrival) (weekday time.Weekday, amounts map[model.Date]model.Cents, ok bool) {
	slices.SortStableFunc(arrivals, func(a, b arrival) int { return cmp.Compare(a.day, b.day) })
	streams := map[stream]map[model.Cents][]arrival{}
	var order []stream
	for _, a := range arrivals {
		s := stream{a.pocket, a.day.Weekday()}
		if streams[s] == nil {
			streams[s] = map[model.Cents][]arrival{}
			order = append(order, s)
		}
		streams[s][a.amount] = append(streams[s][a.amount], a)
	}
	var last model.Date
	for _, s := range streams {
		for amount, all := range s {
			if !repeatsWeekly(all) {
				delete(s, amount)
				continue
			}
			last = max(last, all[len(all)-1].day)
		}
	}
	if last == "" {
		return 0, nil, false
	}

	since := last.AddDays(-compareDays)
	var best stream
	var bestWeight int64
	var bestLast model.Date
	for _, s := range order {
		var recent []arrival
		for _, all := range streams[s] {
			recent = append(recent, after(all, since)...)
		}
		if len(recent) == 0 {
			continue
		}
		on := days(recent)
		w, l := weight(recent), on[len(on)-1]
		if w > bestWeight || w == bestWeight && l > bestLast {
			best, bestWeight, bestLast = s, w, l
		}
	}

	regular := streams[best]
	usual := usualMinute(regular, since)
	byDate := map[model.Date][]arrival{}
	for _, a := range arrivals {
		if a.pocket == best.pocket && a.day.Weekday() == best.weekday {
			byDate[a.day] = append(byDate[a.day], a)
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
	amounts = map[model.Date]model.Cents{}
	for day, all := range byDate {
		amounts[day] = slices.MinFunc(all, func(a, b arrival) int {
			return cmp.Or(
				cmp.Compare(rank(a), rank(b)),
				cmp.Compare(distance(a.minute, usual), distance(b.minute, usual)),
				cmp.Compare(b.amount, a.amount),
			)
		}).amount
	}
	return best.weekday, amounts, true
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

func after(all []arrival, since model.Date) []arrival {
	return slices.DeleteFunc(slices.Clone(all), func(a arrival) bool { return a.day <= since })
}

// weight compares rivals: the money they brought times the weeks they came. Weeks alone would let a small weekly
// transfer win whenever the top-up skips one, and money alone a few large ones.
func weight(all []arrival) int64 {
	var money int64
	for _, a := range all {
		money += int64(a.amount)
	}
	return money * int64(len(days(all)))
}

// usualMinute is the middle time of day of the weightiest amount.
func usualMinute(regular map[model.Cents][]arrival, since model.Date) int {
	var main model.Cents
	var mainWeight int64
	for amount, all := range regular {
		if w := weight(after(all, since)); w > mainWeight || w == mainWeight && amount > main {
			main, mainWeight = amount, w
		}
	}
	var minutes []int
	for _, a := range regular[main] {
		if a.minute != noMinute {
			minutes = append(minutes, a.minute)
		}
	}
	if len(minutes) == 0 {
		return noMinute
	}
	slices.Sort(minutes)
	return minutes[(len(minutes)-1)/2]
}

func distance(minute, usual int) int { return max(minute-usual, usual-minute) }
