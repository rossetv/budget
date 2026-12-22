package rules

import (
	"cmp"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// class is the sides that nothing tells apart when matching, so that they are matched as one with a count: a day's
// thousand equal rows cost no more than one.
type class struct {
	day       model.Date
	account   string
	number    string
	reference string // only one that money both out and in carries
	credit    bool
	trace     bool
}

// link is a debit class and a credit class whose sides can pair, and how many of them do.
type link struct {
	debit, credit int
	apart         int // days
	naming        int // how many of the two name the other's account
	shared        bool
	flow          int
}

// mostPairs matches sides alike in amount and currency so that as many as can be find a pair. Sides that name each
// other are paired first and stay so. The rest are taken nearest first, and pairs are then moved along only where
// that makes room for one more.
func (s *sorter) mostPairs(sides []side, group []int) []pair {
	directions := map[string]int{}
	for _, i := range group {
		if x := sides[i]; x.credit {
			directions[x.reference] |= 1
		} else {
			directions[x.reference] |= 2
		}
	}
	rows := map[class][]int{}
	for _, i := range group {
		x := sides[i]
		c := class{day: x.day, account: x.account, number: x.number, credit: x.credit, trace: x.entry < 0}
		if directions[x.reference] == 3 {
			c.reference = x.reference
		}
		rows[c] = append(rows[c], i)
	}
	var debits, credits []class
	for c, of := range rows {
		slices.SortFunc(of, func(i, j int) int { return cmp.Compare(sides[i].key, sides[j].key) })
		if c.credit {
			credits = append(credits, c)
		} else {
			debits = append(debits, c)
		}
	}
	order := func(a, b class) int {
		trace := func(c class) int {
			if c.trace {
				return 1
			}
			return 0
		}
		return cmp.Or(cmp.Compare(a.day, b.day), cmp.Compare(a.account, b.account), cmp.Compare(a.number, b.number),
			cmp.Compare(a.reference, b.reference), cmp.Compare(trace(a), trace(b)))
	}
	slices.SortFunc(debits, order)
	slices.SortFunc(credits, order)

	var links []*link
	first := 0
	for d, out := range debits {
		for first < len(credits) && credits[first].day.DaysTo(out.day) > pairDays {
			first++
		}
		for c := first; c < len(credits) && out.day.DaysTo(credits[c].day) <= pairDays; c++ {
			in := credits[c]
			if out.account == in.account || out.trace && in.trace {
				continue
			}
			l := &link{debit: d, credit: c, apart: abs(out.day.DaysTo(in.day)), shared: out.reference != "" && out.reference == in.reference}
			if model.SameNumber(out.number, s.accounts[in.account].Number()) {
				l.naming++
			}
			if model.SameNumber(in.number, s.accounts[out.account].Number()) {
				l.naming++
			}
			links = append(links, l)
		}
	}
	rank := func(l *link) (mutual, shared int) {
		if l.naming == 2 {
			mutual = -1
		}
		if l.shared {
			shared = -1
		}
		return mutual, shared
	}
	slices.SortFunc(links, func(x, y *link) int {
		xm, xs := rank(x)
		ym, ys := rank(y)
		return cmp.Or(cmp.Compare(xm, ym), cmp.Compare(x.apart, y.apart), cmp.Compare(y.naming, x.naming), cmp.Compare(xs, ys),
			cmp.Compare(x.debit, y.debit), cmp.Compare(x.credit, y.credit))
	})

	// What each class has left unpaired.
	out, in := make([]int, len(debits)), make([]int, len(credits))
	for d, c := range debits {
		out[d] = len(rows[c])
	}
	for c, k := range credits {
		in[c] = len(rows[k])
	}
	for _, l := range links {
		l.flow = min(out[l.debit], in[l.credit])
		out[l.debit] -= l.flow
		in[l.credit] -= l.flow
	}
	augment(links, out, in)

	var found []pair
	for _, l := range links {
		d, c := debits[l.debit], credits[l.credit]
		for n := range l.flow {
			found = append(found, pair{rows[d][n], rows[c][n]})
		}
		rows[d], rows[c] = rows[d][l.flow:], rows[c][l.flow:]
	}
	return found
}

// augment adds pairs until no rearranging of those made gives one more: Dinic's maximum flow, which finds many
// ways to one more in each pass over the links.
func augment(links []*link, out, in []int) {
	from, to := make([][]*link, len(out)), make([][]*link, len(in))
	for _, l := range links {
		if l.naming < 2 {
			from[l.debit] = append(from[l.debit], l)
			to[l.credit] = append(to[l.credit], l)
		}
	}
	level, next := make([]int, len(out)), make([]int, len(out))
	var push func(d, want int) int
	push = func(d, want int) int {
		for ; next[d] < len(from[d]); next[d]++ {
			l := from[d][next[d]]
			got := min(want, in[l.credit])
			in[l.credit] -= got
			for i := 0; got == 0 && i < len(to[l.credit]); i++ {
				if back := to[l.credit][i]; back.flow > 0 && level[back.debit] == level[d]+1 {
					got = push(back.debit, min(want, back.flow))
					back.flow -= got
				}
			}
			if got > 0 {
				l.flow += got
				return got
			}
		}
		return 0
	}
	for {
		var queue []int
		for d := range out {
			level[d], next[d] = -1, 0
			if out[d] > 0 {
				level[d] = 0
				queue = append(queue, d)
			}
		}
		room := false
		for n := 0; n < len(queue); n++ {
			d := queue[n]
			for _, l := range from[d] {
				room = room || in[l.credit] > 0
				for _, back := range to[l.credit] {
					if back.flow > 0 && level[back.debit] < 0 {
						level[back.debit] = level[d] + 1
						queue = append(queue, back.debit)
					}
				}
			}
		}
		if !room {
			return
		}
		for d := range out {
			for level[d] == 0 && out[d] > 0 {
				got := push(d, out[d])
				if got == 0 {
					break
				}
				out[d] -= got
			}
		}
	}
}
