package rules

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

const (
	// A payment is regular once it has come this many times. Twice can be chance, and a wrong budget is worse than none.
	regularTimes = 3
	// A top-up that moved keeps its amount, which tells it apart sooner.
	movedTimes = 2
)

// arrival is money coming into an account in the figures that could be paid regularly.
type arrival struct {
	source string // whom it comes from, in a form that compares
	own    bool   // from a left-out account of the owner's
	from   string // in the bank's words
	day    model.Date
	minute int // of the day, or noMinute
	amount model.Cents
}

// noMinute is further from any time of day than another one can be.
const noMinute = math.MaxInt32

// arrivals leaves out what is dated after today, which no period has begun for.
func (s *sorter) arrivals(all []sorted, today model.Date) []arrival {
	var out []arrival
	for _, x := range all {
		if !x.Credit || x.kind != kindOwnMove && x.kind != kindMoneyIn || s.counted[x.other] || x.Day() > today {
			continue
		}
		a := arrival{day: x.Day(), minute: noMinute, amount: x.Amount}
		if !x.at.IsZero() {
			a.minute = x.at.Hour()*60 + x.at.Minute()
		}
		party := s.otherSide(x.Entry)
		switch {
		case x.other != "":
			a.source, a.own, a.from = "account:"+x.other, true, s.accounts[x.other].Name
		case party.Number() != "":
			a.source, a.from = "number:"+strings.ToUpper(strings.Join(strings.Fields(party.Number()), "")), party.Name
		case party.Name != "":
			words := strings.Fields(strings.ToLower(party.Name))
			slices.Sort(words)
			a.source, a.from = "name:"+strings.Join(words, " "), party.Name
		default:
			continue
		}
		out = append(out, a)
	}
	// The whole order is fixed, so that the order of the entries never matters.
	slices.SortFunc(out, func(a, b arrival) int {
		return cmp.Or(cmp.Compare(a.day, b.day), cmp.Compare(a.source, b.source), cmp.Compare(a.minute, b.minute), cmp.Compare(a.amount, b.amount))
	})
	return out
}

// stream is one payment that repeats: from one source, in one rhythm.
type stream struct {
	source string
	model.Rhythm
}

func (s stream) id() string {
	sum := sha256.Sum256([]byte(s.source))
	return fmt.Sprintf("%s/%d/%s", s.Every, s.Day, hex.EncodeToString(sum[:6]))
}

// reign is the time from which one stream is the top-up, until the next reign begins.
type reign struct {
	stream
	from model.Date // empty for the first, which reaches back over everything
}

type topUp struct {
	slot   model.Date // the first day of the period it is for
	day    model.Date
	amount model.Cents
}

// payments knows every arrival, and in which rhythm each source sends each amount.
type payments struct {
	all     []arrival
	regular map[string]map[model.Cents]model.Rhythm
	today   model.Date
}

func newPayments(all []arrival, today model.Date) *payments {
	days := map[string]map[model.Cents][]model.Date{}
	for _, a := range all {
		if days[a.source] == nil {
			days[a.source] = map[model.Cents][]model.Date{}
		}
		if d := days[a.source][a.amount]; len(d) == 0 || d[len(d)-1] != a.day {
			days[a.source][a.amount] = append(d, a.day)
		}
	}
	p := &payments{all: all, regular: map[string]map[model.Cents]model.Rhythm{}, today: today}
	for source, amounts := range days {
		for amount, on := range amounts {
			if r, ok := rhythmOf(on); ok {
				if p.regular[source] == nil {
					p.regular[source] = map[model.Cents]model.Rhythm{}
				}
				p.regular[source][amount] = r
			}
		}
	}
	return p
}

// streams lists every regular payment once.
func (p *payments) streams() []stream {
	var out []stream
	for source, amounts := range p.regular {
		for _, r := range amounts {
			if s := (stream{source, r}); !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	slices.SortFunc(out, func(a, b stream) int { return strings.Compare(a.id(), b.id()) })
	return out
}

// candidate says whether an arrival can be the top-up of a reign, and for which period. A changed amount counts
// on the day itself only; a regular one also a few days off, for a weekend or a holiday.
func (p *payments) candidate(r reign, a arrival) (model.Date, bool) {
	if a.source != r.source {
		return "", false
	}
	slot, ok := slotOf(r.Rhythm, a.day)
	if !ok || slot < r.from {
		return "", false
	}
	return slot, slot == a.day || p.regular[r.source][a.amount] == r.Rhythm
}

// pick gives the one top-up of each period in which the stream then in force brought anything.
func (p *payments) pick(chain []reign) []topUp {
	type found struct {
		arrival
		slot  model.Date
		reign int
	}
	bySlot := map[model.Date][]found{}
	var slots []model.Date
	firstSeen := map[model.Cents]model.Date{}
	for _, a := range p.all {
		for i := len(chain) - 1; i >= 0; i-- {
			slot, ok := p.candidate(chain[i], a)
			if !ok {
				continue
			}
			if i+1 < len(chain) && slot >= chain[i+1].from {
				break
			}
			if bySlot[slot] == nil {
				slots = append(slots, slot)
			}
			bySlot[slot] = append(bySlot[slot], found{a, slot, i})
			if _, seen := firstSeen[a.amount]; !seen {
				firstSeen[a.amount] = a.day
			}
			break
		}
	}
	usual := make([]int, len(chain))
	for i, r := range chain {
		usual[i] = p.usualMinute(r)
	}
	slices.Sort(slots)
	var out []topUp
	for _, slot := range slots {
		all := bySlot[slot]
		// Shifted ones count only where nothing came on the day itself.
		if slices.ContainsFunc(all, func(f found) bool { return f.day == slot }) {
			all = slices.DeleteFunc(slices.Clone(all), func(f found) bool { return f.day != slot })
		}
		// The amount that came before wins over a new one, and any regular one over a stray. Only then does the time decide.
		rank := func(f found) int {
			switch r := chain[f.reign]; {
			case p.regular[r.source][f.amount] != r.Rhythm:
				return 2
			case firstSeen[f.amount] == f.day:
				return 1
			}
			return 0
		}
		best := slices.MinFunc(all, func(a, b found) int {
			u := usual[a.reign]
			return cmp.Or(
				cmp.Compare(rank(a), rank(b)),
				cmp.Compare(distance(a.minute, u), distance(b.minute, u)),
				cmp.Compare(b.amount, a.amount),
			)
		})
		out = append(out, topUp{slot, best.day, best.amount})
	}
	return out
}

// usualMinute is the middle time of day of the regular amount of a reign that came most often.
func (p *payments) usualMinute(r reign) int {
	minutes := map[model.Cents][]int{}
	for _, a := range p.all {
		if a.source == r.source && a.minute != noMinute && p.regular[r.source][a.amount] == r.Rhythm {
			minutes[a.amount] = append(minutes[a.amount], a.minute)
		}
	}
	usual, most := noMinute, model.Cents(-1)
	for _, amount := range slices.Sorted(maps.Keys(minutes)) {
		all := minutes[amount]
		slices.Sort(all)
		// Of two that weigh the same, the earlier middle time wins, then the smaller amount.
		if w, middle := amount*model.Cents(len(all)), all[(len(all)-1)/2]; w > most || w == most && middle < usual {
			usual, most = middle, w
		}
	}
	return usual
}

func distance(minute, usual int) int { return max(minute-usual, usual-minute) }

// follow goes from a stream to each that took its place.
func (p *payments) follow(start stream) ([]reign, []topUp) {
	chain := []reign{{stream: start}}
	for {
		topUps := p.pick(chain)
		next, ok := p.successor(chain, topUps)
		if !ok {
			return chain, topUps
		}
		chain = append(chain, next)
	}
}

// successor finds the first stream that took over from the one in force: the same payment, periods running, while
// the one in force missed a day it was due. Another amount takes three periods, and must not have come beside it.
func (p *payments) successor(chain []reign, topUps []topUp) (reign, bool) {
	now := chain[len(chain)-1]
	var next reign
	var decided model.Date
	for _, a := range p.all {
		if !a.own || a.day <= now.from {
			continue
		}
		before := slices.IndexFunc(topUps, func(t topUp) bool { return t.day >= a.day })
		if before < 0 {
			before = len(topUps)
		}
		if before == 0 || topUps[before-1].slot < now.from {
			continue
		}
		old := topUps[before-1]
		times := regularTimes
		if a.amount == old.amount {
			times = movedTimes
		}
		r, ok := p.running(a, times)
		if !ok || (stream{a.source, r} == now.stream) {
			continue
		}
		if times == regularTimes && slices.ContainsFunc(p.all, func(b arrival) bool {
			return b.source == a.source && b.amount == a.amount && b.day >= now.from && b.day <= old.day
		}) {
			continue
		}
		last := a.day
		for range times - 1 {
			last = nextStart(r, last)
		}
		// The old one must have missed the day it was next due, and that day, with its shift, must be over.
		due := nextStart(now.Rhythm, old.slot).AddDays(shift(now.Every))
		at := max(last, due)
		if at > last && at >= p.today || slices.ContainsFunc(p.all, func(b arrival) bool {
			_, ok := p.candidate(now, b)
			return ok && b.day >= a.day && b.day <= at
		}) {
			continue
		}
		if next.source == "" || at < decided {
			next, decided = reign{stream{a.source, r}, a.day}, at
		}
	}
	return next, next.source != ""
}

// running finds the rhythm in which a payment came times periods running from a, on the day each was due.
func (p *payments) running(a arrival, times int) (model.Rhythm, bool) {
	_, _, day := dateParts(a.day)
	for _, r := range []model.Rhythm{{Every: model.Daily}, {Every: model.Weekly, Day: weekdayNumber(a.day)}, {Every: model.Monthly, Day: day}} {
		due, ok := a.day, true
		for range times - 1 {
			due = nextStart(r, due)
			ok = ok && slices.ContainsFunc(p.all, func(b arrival) bool { return b.source == a.source && b.amount == a.amount && b.day == due })
		}
		if ok {
			return r, true
		}
	}
	return model.Rhythm{}, false
}

func total(topUps []topUp) model.Cents {
	var sum model.Cents
	for _, t := range topUps {
		sum += t.amount
	}
	return sum
}

// choice is what the app follows by itself: of the owner's own regular transfers, the one that brings the most,
// with every move it made since.
func (p *payments) choice() ([]reign, []topUp, bool) {
	var best []reign
	var bestTopUps []topUp
	for _, s := range p.streams() {
		if !p.own(s.source) {
			continue
		}
		chain, topUps := p.follow(s)
		if best == nil || total(topUps) > total(bestTopUps) || total(topUps) == total(bestTopUps) && topUps[len(topUps)-1].day > bestTopUps[len(bestTopUps)-1].day {
			best, bestTopUps = chain, topUps
		}
	}
	return best, bestTopUps, best != nil
}

func (p *payments) own(source string) bool {
	return slices.ContainsFunc(p.all, func(a arrival) bool { return a.source == source && a.own })
}

func (p *payments) fromOf(source string) string {
	for i := len(p.all) - 1; i >= 0; i-- {
		if p.all[i].source == source {
			return p.all[i].from
		}
	}
	return ""
}
