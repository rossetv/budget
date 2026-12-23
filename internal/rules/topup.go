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
	// account and key name the entry, which breaks a tie between candidates that are otherwise equal.
	account, key string
}

// accountSource begins the source of money from one of the person's own accounts.
const accountSource = "account:"

// noMinute is further from any time of day than another one can be.
const noMinute = math.MaxInt32

// arrivals leaves out what is dated after today, which no period has begun for.
func (s *sorter) arrivals(all []sorted, today model.Date) []arrival {
	var out []arrival
	for _, x := range all {
		if !x.Credit || x.kind != kindOwnMove && x.kind != kindMoneyIn || s.counted[x.other] || x.Day() > today {
			continue
		}
		a := arrival{day: x.Day(), minute: noMinute, amount: x.Amount, account: x.Account, key: x.Key}
		if !x.at.IsZero() {
			a.minute = x.at.Hour()*60 + x.at.Minute()
		}
		party := s.otherSide(x.Entry)
		switch {
		case x.other != "":
			// An account without a name is one the reader of the figures may not see.
			a.source, a.own, a.from = accountSource+x.other, true, cmp.Or(s.accounts[x.other].Name, party.Name, model.MerchantOf(x.Entry, nil))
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

// reign is the time from which one stream is the top-up, until the next reign begins.
type reign struct {
	stream
	from model.Date // empty for the first, which reaches back over everything
}

type topUp struct {
	slot   model.Date // the first day of the period it is for
	day    model.Date
	amount model.Cents
	// account and key name the entry that brought it.
	account, key string
}

// payments knows every arrival, and in which rhythms each source sends each amount.
type payments struct {
	all      []arrival
	regular  map[string]map[model.Cents][]run
	days     map[string]map[model.Cents][]model.Date // of each source and amount, in order
	bySource map[string][]arrival                    // in the order of all
	today    model.Date
	listed   []stream
	ids      map[stream]string // of those listed
	chosen   []reign
	topUps   []topUp
}

func newPayments(all []arrival, today model.Date) *payments {
	p := &payments{
		all: all, regular: map[string]map[model.Cents][]run{}, days: map[string]map[model.Cents][]model.Date{},
		bySource: map[string][]arrival{}, ids: map[stream]string{}, today: today,
	}
	for _, a := range all {
		if p.days[a.source] == nil {
			p.days[a.source] = map[model.Cents][]model.Date{}
		}
		if d := p.days[a.source][a.amount]; len(d) == 0 || d[len(d)-1] != a.day {
			p.days[a.source][a.amount] = append(d, a.day)
		}
		p.bySource[a.source] = append(p.bySource[a.source], a)
	}
	for source, amounts := range p.days {
		for amount, on := range amounts {
			if runs := runsOf(on); len(runs) > 0 {
				if p.regular[source] == nil {
					p.regular[source] = map[model.Cents][]run{}
				}
				p.regular[source][amount] = runs
			}
		}
	}
	for source, amounts := range p.regular {
		for _, runs := range amounts {
			for _, r := range runs {
				if s := (stream{source, r.Rhythm}); p.ids[s] == "" {
					p.ids[s] = p.id(s)
					p.listed = append(p.listed, s)
				}
			}
		}
	}
	slices.SortFunc(p.listed, func(a, b stream) int { return strings.Compare(p.ids[a], p.ids[b]) })
	p.chosen, p.topUps = p.choose()
	return p
}

// streams lists every regular payment once.
func (p *payments) streams() []stream { return p.listed }

// regularIn says whether a source sends an amount in a rhythm.
func (p *payments) regularIn(s stream, amount model.Cents) bool {
	return slices.ContainsFunc(p.regular[s.source][amount], func(r run) bool { return r.Rhythm == s.Rhythm })
}

// came says whether a source sent an amount on a day.
func (p *payments) came(source string, amount model.Cents, day model.Date) bool {
	_, ok := slices.BinarySearch(p.days[source][amount], day)
	return ok
}

// id names a stream by what stays as payments come: where it comes from, how often, and the day it first came.
// The day it comes on most often can change, and is left out.
func (p *payments) id(s stream) string {
	if id, ok := p.ids[s]; ok {
		return id
	}
	since := model.Date("")
	for _, runs := range p.regular[s.source] {
		for _, r := range runs {
			if r.Rhythm == s.Rhythm && (since == "" || r.since < since) {
				since = r.since
			}
		}
	}
	// One that is not regular yet is named by the first payment from its source that fits it.
	from := p.bySource[s.source]
	for i := 0; since == "" && i < len(from); i++ {
		if _, ok := slotOf(s.Rhythm, from[i].day); ok {
			since = from[i].day
		}
	}
	sum := sha256.Sum256([]byte(s.source + "\x00" + string(since)))
	return fmt.Sprintf("%s/%s", s.Every, hex.EncodeToString(sum[:6]))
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
	return slot, slot == a.day || p.regularIn(r.stream, a.amount)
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
		// Only a reign that begins within the furthest shift of the arrival, or the last before that, can take it.
		latest, earliest := a.day.AddDays(shift(model.Monthly)), a.day.AddDays(-shift(model.Monthly))
		i, exact := slices.BinarySearchFunc(chain, latest, func(r reign, d model.Date) int { return cmp.Compare(r.from, d) })
		if !exact {
			i--
		}
		for ; i >= 0; i-- {
			slot, ok := p.candidate(chain[i], a)
			if ok && (i+1 == len(chain) || slot < chain[i+1].from) {
				if bySlot[slot] == nil {
					slots = append(slots, slot)
				}
				bySlot[slot] = append(bySlot[slot], found{a, slot, i})
				if _, seen := firstSeen[a.amount]; !seen {
					firstSeen[a.amount] = a.day
				}
			}
			if ok || chain[i].from <= earliest {
				break
			}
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
		regular := func(f found) bool { return p.regularIn(chain[f.reign].stream, f.amount) }
		// Shifted ones count only where the usual amount did not come on the day itself.
		if slices.ContainsFunc(all, func(f found) bool { return f.day == slot && regular(f) }) {
			all = slices.DeleteFunc(slices.Clone(all), func(f found) bool { return f.day != slot })
		}
		// The amount that came before wins over a new one, and any regular one over a stray. Only then does the time decide.
		rank := func(f found) int {
			switch {
			case !regular(f):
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
				cmp.Compare(a.account, b.account),
				cmp.Compare(a.key, b.key),
			)
		})
		out = append(out, topUp{slot, best.day, best.amount, best.account, best.key})
	}
	return out
}

// usualMinute is the middle time of day of the regular amount of a reign that came most often.
func (p *payments) usualMinute(r reign) int {
	minutes := map[model.Cents][]int{}
	for _, a := range p.bySource[r.source] {
		if a.minute != noMinute && p.regularIn(r.stream, a.amount) {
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
	// The first top-up on the day of each arrival or later; arrivals come in order of their days.
	before := 0
	for _, a := range p.all {
		// A move is decided no earlier than its first day, so none after the one found is decided sooner.
		if next.source != "" && a.day > decided {
			break
		}
		if !a.own || a.day <= now.from {
			continue
		}
		for before < len(topUps) && topUps[before].day < a.day {
			before++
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
		days := p.days[a.source][a.amount]
		if i, _ := slices.BinarySearch(days, now.from); times == regularTimes && i < len(days) && days[i] <= old.day {
			continue
		}
		last := a.day
		for range times - 1 {
			last = nextStart(r, last)
		}
		// The old one must have missed the day it was next due, and that day, with its shift, must be over.
		due := nextStart(now.Rhythm, old.slot).AddDays(shift(now.Every))
		at := max(last, due)
		if at > last && at >= p.today || p.cameBetween(now, a.day, at) {
			continue
		}
		if next.source == "" || at < decided {
			next, decided = reign{stream{a.source, r}, a.day}, at
		}
	}
	return next, next.source != ""
}

// cameBetween says whether a reign's top-up could have come from first to last.
func (p *payments) cameBetween(r reign, first, last model.Date) bool {
	from := p.bySource[r.source]
	i, _ := slices.BinarySearchFunc(from, first, func(a arrival, d model.Date) int { return cmp.Compare(a.day, d) })
	for _, b := range from[i:] {
		if b.day > last {
			return false
		}
		if _, ok := p.candidate(r, b); ok {
			return true
		}
	}
	return false
}

// running finds the rhythm in which a payment came times periods running from a, on the day each was due.
func (p *payments) running(a arrival, times int) (model.Rhythm, bool) {
	_, _, day := dateParts(a.day)
	for _, r := range []model.Rhythm{{Every: model.Daily}, {Every: model.Weekly, Day: weekdayNumber(a.day)}, {Every: model.Monthly, Day: day}} {
		due, ok := a.day, true
		for range times - 1 {
			due = nextStart(r, due)
			ok = ok && p.came(a.source, a.amount, due)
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
func (p *payments) choice() ([]reign, []topUp, bool) { return p.chosen, p.topUps, p.chosen != nil }

func (p *payments) choose() ([]reign, []topUp) {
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
	return best, bestTopUps
}

func (p *payments) own(source string) bool {
	return slices.ContainsFunc(p.bySource[source], func(a arrival) bool { return a.own })
}

func accountOf(source string) string {
	hash, _ := strings.CutPrefix(source, accountSource)
	if hash == source {
		return ""
	}
	return hash
}

func (p *payments) fromOf(source string) string {
	if from := p.bySource[source]; len(from) > 0 {
		return from[len(from)-1].from
	}
	return ""
}
