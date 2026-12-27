package planner

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/rossetv/budget/internal/model"
)

// Payment is one movement of money in an account.
type Payment struct {
	ID     string
	Day    model.Date
	Amount model.Cents // above 0 came in, below 0 went out
	Words  string      // the bank's own words for it
	// NotOffered keeps it from being asked about: the person looking may not see it, or cannot pick it yet.
	NotOffered bool
	Own        bool // moves money between accounts of one person, so it is never money back
}

// Account is what the person may see of one account.
type Account struct {
	From     model.Date // the first day they can see back to
	Read     model.Date // the day it was last read; empty if never
	Payments []Payment
}

// Tick is what the person said by hand of one due time.
type Tick struct {
	Line   string
	Due    model.Date
	Paid   bool
	Amount *model.Cents // the real amount, nil when none was given
	// Day is that of the payment the amount was picked from, or, on one not paid, of the payment said not to be
	// the one; else empty.
	Day model.Date
	// Made is the currency Amount was given in, empty when that is the line's. InLine is then its worth in the
	// line's currency, nil without a rate.
	Made   string
	InLine *model.Cents
}

// refused says that the tick turned down a payment, and that one of this day is a later one.
func (t Tick) refused(day model.Date) bool { return !t.Paid && t.Day != "" && day > t.Day }

// Untold is a due time of which the maker said what the person looking may not know: it shows no part.
type Untold struct {
	Line string
	Due  model.Date
}

// Plan is a person's lines with everything that says what became of them.
type Plan struct {
	Lines    []Line
	Accounts map[string]Account // by stable id, only those the person may see
	Ticks    []Tick
	Untold   []Untold
	Today    model.Date
}

// State is what became of a due time, or of a line in a month.
type State string

const (
	StatePaid       State = "paid" // money in has arrived
	StateDue        State = "due"
	StateLate       State = "late"
	StateAside      State = "aside"       // a line only: set aside until its month
	StateUnknown    State = "unknown"     // the accounts cannot say
	StateOtherMonth State = "other-month" // a line only: nothing falls due this month
)

// By is who says a time was paid.
type By string

const (
	ByBank By = "bank"
	ByHand By = "hand"
)

// Time is one due time of a line and what became of it.
type Time struct {
	Due     model.Date
	State   State
	Day     model.Date   // of the payment; empty without one
	Payment string       // the payment's id; empty without one
	Amount  *model.Cents // the real amount once paid, in the line's currency; nil without a rate to it
	Made    *Tick        // the hand tick, where its amount was given in another currency than the line's
	By      By
	Over    *model.Cents // real less planned, only where the difference is worth saying
	Maybe   *Payment     // may be the one that paid it: then the time is due, not late, until the person says
	// Parts are smaller payments that together paid it, or that paid a part of it while it is not paid.
	Parts []Payment
	Doubt bool // Maybe is far from the planned amount: the time stays what it is without it
}

// Part is what the parts add up to.
func (t Time) Part() (sum model.Cents) {
	for _, p := range t.Parts {
		sum += abs(p.Amount)
	}
	return sum
}

// Payments are the ids of all that the time was paid with, or in part.
func (t Time) Payments() (ids []string) {
	if t.Payment != "" {
		ids = append(ids, t.Payment)
	}
	for _, p := range t.Parts {
		ids = append(ids, p.ID)
	}
	return ids
}

// Fits says whether a payment in the account could be one of the line's.
func (l Line) Fits(account string, p Payment) bool {
	_, ok := l.Fit(account, p)
	return ok
}

// How a payment's words speak for a line, the less the better: words it was taught beat its name, and a name
// speaks the better the more of its words the payment has, noWords less a score: a word counts 2, one with a digit 1.
const (
	learnedWords = 0
	noWords      = math.MaxInt
)

// tie is what a payment's words have to do with a line.
type tie int

const (
	noTie tie = iota // none of the name's words
	aWord            // some of them, too few to tell the line apart
	apart            // enough to tell it apart, whatever the amount
)

// Fit is Fits, with how the payment's words speak for the line: the less, the better.
func (l Line) Fit(account string, p Payment) (words int, ok bool) {
	return l.fit(account, p, l.wording)
}

// fit is Fit, with the line's wording of a payment's words given to it.
func (l Line) fit(account string, p Payment, wording func(string) (int, tie)) (words int, ok bool) {
	if !l.takes(account, p) {
		return noWords, false
	}
	amount := abs(p.Amount)
	// No words allow less than half or more than double, and reading them is what costs.
	if 2*amount < l.Amount || amount > 2*l.Amount {
		return noWords, false
	}
	// Words that tell the line apart allow half to double the planned amount.
	words, how := wording(p.Words)
	if how == apart {
		return words, true
	}
	// Any payment is near some amount: only one with a word of the line may be 25% out, as a price moves.
	percent := model.Cents(1)
	if how == aWord {
		percent = 25
	}
	if 100*abs(amount-l.Amount) > percent*l.Amount {
		return noWords, false
	}
	return words, true
}

// tickedBy says whether a payment ticks the line off by itself, with how its words speak for it. A line that does not
// vary is ticked by about its amount alone, as the payee may be one of whom other things are bought.
func (l Line) tickedBy(account string, p Payment, wording func(string) (int, tie)) (words int, ok bool) {
	words, ok = l.fit(account, p, wording)
	return words, ok && (l.Varies || 100*abs(abs(p.Amount)-l.Amount) <= fixedOff*l.Amount)
}

// fixedOff is how far off a payment may be on a line that does not vary, in percent of its amount.
const fixedOff = 25

// takes says that the payment is in the line's account and goes its way.
func (l Line) takes(account string, p Payment) bool {
	return l.Account != "" && l.Account == account && p.Amount != 0 && (p.Amount > 0) == l.Incoming
}

// Learned says that a payment of these words is one the line was taught.
func (l Line) Learned(words string) bool {
	how, _ := l.wording(words)
	return how == learnedWords
}

// Named says that a payment of these words is found by the line's name, not by words it was taught.
func (l Line) Named(words string) bool {
	how, _ := l.wording(words)
	return how != learnedWords && how != noWords
}

// bankWords are written on any payment, so they tell none apart.
var bankWords = []string{"bank", "card", "credit", "debit", "direct", "order", "payment", "purchase", "reference", "sepa", "standing", "transfer"}

// fillerWords are in too many names and payments to say what either is for, a company's and a web address's endings
// among them.
var fillerWords = []string{"and", "bill", "bills", "com", "corp", "for", "from", "gmbh", "inc", "limited", "llc", "ltd", "monthly",
	"payments", "plc", "pty", "sarl", "that", "the", "this", "weekly", "with", "www", "yearly", "your"}

// wording says how a payment's words speak for the line: by the words learned for it, else by its name.
func (l Line) wording(payment string) (words int, how tie) {
	return l.listener().wording(fields(payment))
}

// listener is what a line listens for in a payment's words.
type listener struct{ learned, name []string }

func (l Line) listener() listener {
	return listener{telling(fields(l.Words)), slices.DeleteFunc(fields(l.Name), func(w string) bool {
		return slices.Contains(bankWords, w) || slices.Contains(fillerWords, w)
	})}
}

func (l listener) wording(have []string) (words int, how tie) {
	missing := func(from []string) func(string) bool {
		return func(w string) bool { return !slices.Contains(from, w) }
	}
	if len(l.learned) > 0 && !slices.ContainsFunc(l.learned, missing(have)) {
		// Short words are in too many payments, unless they are all this one says.
		if slices.ContainsFunc(l.learned, func(w string) bool { return len([]rune(w)) >= 4 }) ||
			!slices.ContainsFunc(telling(slices.Clone(have)), missing(l.learned)) {
			return learnedWords, apart
		}
	}
	return namedIn(l.name, have)
}

// telling gives the words that can tell one payment from another: not a bank's own, and not a reference, which has
// a digit in it and is not repeated by the next payment.
func telling(words []string) []string {
	return slices.DeleteFunc(words, func(w string) bool {
		return strings.ContainsFunc(w, unicode.IsDigit) || slices.Contains(bankWords, w)
	})
}

// namedIn says how a name's words speak for a payment. Those that tell it apart are its words of 4 letters or
// more, and for a name with none that long all of them, since a short one is in too many payments. A word with a
// digit, such as a year, is not needed where others are left, though it scores, for less than another word, where
// the payment has it.
func namedIn(name, have []string) (words int, how tie) {
	numbered := func(w string) bool { return strings.ContainsFunc(w, unicode.IsDigit) }
	missing := func(w string) bool { return !slices.Contains(have, w) }
	score := 0
	for _, w := range name {
		switch {
		case missing(w):
		case numbered(w):
			score++
		default:
			score += 2
		}
	}
	needed := name
	if slices.ContainsFunc(name, func(w string) bool { return !numbered(w) }) {
		needed = slices.DeleteFunc(slices.Clone(name), numbered)
	}
	if len(needed) > 0 && !slices.ContainsFunc(needed, missing) {
		return noWords - score, apart
	}
	// A word of 3 letters, too common to rank the line by or to claim a payment, still leaves its amount room; a
	// shorter one is in any shop's words.
	how = noTie
	if slices.ContainsFunc(name, func(w string) bool { return len([]rune(w)) >= 3 && !numbered(w) && !missing(w) }) {
		how = aWord
	}
	long := slices.DeleteFunc(slices.Clone(needed), func(w string) bool { return len([]rune(w)) < 4 })
	if !slices.ContainsFunc(long, func(w string) bool { return !missing(w) }) {
		return noWords, how
	}
	if !slices.ContainsFunc(long, missing) {
		how = apart
	}
	return noWords - score, how
}

var accents = func() *strings.Replacer {
	var pairs []string
	for plain, accented := range map[string]string{
		"a": "àáâãäåāăą", "c": "çćĉċč", "d": "ďđ", "e": "èéêëēĕėęě", "g": "ĝğġģ", "h": "ĥħ",
		"i": "ìíîïĩīĭįı", "j": "ĵ", "k": "ķ", "l": "ĺļľŀł", "n": "ñńņň", "o": "òóôõöøōŏő", "r": "ŕŗř",
		"s": "śŝşšș", "t": "ţťŧț", "u": "ùúûüũūŭůűų", "w": "ŵ", "y": "ýÿŷ", "z": "źżž",
	} {
		for _, r := range accented {
			pairs = append(pairs, string(r), plain)
		}
	}
	return strings.NewReplacer(append(pairs, "ß", "ss", "æ", "ae", "œ", "oe")...)
}()

// fields gives the words of a text without their case or accents, whether an accent is written with its letter or after it.
func fields(text string) []string {
	text = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, accents.Replace(strings.ToLower(text)))
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

type dueKey struct {
	line string
	due  model.Date
}

type paymentKey struct{ account, id string }

// slot is a due time while payments are being shared out.
type slot struct {
	line    int
	due     model.Date
	tick    *Tick
	payment *Payment
	parts   []*Payment
	maybe   *Payment // asked about, as share gave it none
	doubt   bool     // maybe is far from the planned amount
}

type pair struct {
	slot    *slot
	payment *Payment
	words   int
	off     float64 // the difference from the planned amount, as a share of it
	days    int
	picked  bool // of the day of the payment the person picked
}

// Match gives, for each line in order, its due times from one day to another with what became of them.
// Nothing is kept between calls, and the order of the payments does not matter.
func (p Plan) Match(from, to model.Date) [][]Time {
	ticks := map[dueKey]*Tick{}
	for i := range p.Ticks {
		ticks[dueKey{p.Ticks[i].Line, p.Ticks[i].Due}] = &p.Ticks[i]
	}
	// A payment can belong to a time two months back or one month on, so those compete for it too.
	first := monthsOn(firstOfMonth(from), -2)
	last := lastOfMonth(monthsOn(firstOfMonth(to), 1))
	var slots []*slot
	for i, l := range p.Lines {
		for _, due := range l.Due(first, last) {
			slots = append(slots, &slot{line: i, due: due, tick: ticks[dueKey{l.ID, due}]})
		}
	}

	byDay := map[string][]*Payment{} // each account's payments, in the order of their days
	for id, account := range p.Accounts {
		sorted := make([]*Payment, len(account.Payments))
		for i := range sorted {
			sorted[i] = &account.Payments[i]
		}
		slices.SortFunc(sorted, inOrder)
		byDay[id] = sorted
	}
	used := map[paymentKey]bool{}
	// Most payments repeat another's words, so each text is read once, and only for the lines that share a word with it.
	type reading struct {
		line, words int
		how         tie
	}
	readings := map[string][]reading{}
	listeners, hearing := make([]listener, len(p.Lines)), map[string][]int{}
	for i, l := range p.Lines {
		listeners[i] = l.listener()
		for _, w := range slices.Concat(listeners[i].learned, listeners[i].name) {
			hearing[w] = append(hearing[w], i)
		}
	}
	read := func(text string) []reading {
		out, ok := readings[text]
		if ok {
			return out
		}
		have := fields(text)
		var lines []int
		for _, w := range have {
			lines = append(lines, hearing[w]...)
		}
		slices.Sort(lines)
		for _, i := range slices.Compact(lines) {
			if words, how := listeners[i].wording(have); how != noTie || words != noWords {
				out = append(out, reading{i, words, how})
			}
		}
		readings[text] = out
		return out
	}
	wordingOf := func(line int) func(string) (int, tie) {
		return func(text string) (int, tie) {
			for _, one := range read(text) {
				if one.line == line {
					return one.words, one.how
				}
			}
			return noWords, noTie
		}
	}
	// A payment that speaks for a line is not another's for its amount alone: whatever its amount where its words
	// tell the line apart, else where the line could take it.
	spokenFor := func(account string, pay Payment) bool {
		return slices.ContainsFunc(read(pay.Words), func(one reading) bool {
			l := p.Lines[one.line]
			if one.words == noWords || !l.takes(account, pay) {
				return false
			}
			_, fits := l.fit(account, pay, wordingOf(one.line))
			return fits || one.how == apart
		})
	}
	// speaksBetter says that the words tell another line apart, better than they speak for this one.
	speaksBetter := func(line, words int, account string, pay Payment) bool {
		return slices.ContainsFunc(read(pay.Words), func(one reading) bool {
			return one.line != line && one.how == apart && one.words < words && p.Lines[one.line].takes(account, pay)
		})
	}
	// speaksBest says that a payment's words tell the line apart, and speak for no other as well.
	speaksBest := func(line int, account string, pay Payment) bool {
		words, how := wordingOf(line)(pay.Words)
		return how == apart && !slices.ContainsFunc(read(pay.Words), func(one reading) bool {
			return one.line != line && one.words <= words && p.Lines[one.line].takes(account, pay)
		})
	}
	// What the person gave an amount for is shared out first: it takes a payment of exactly that amount or none.
	p.share(slots, byDay, used, func(s *slot, account string, pay Payment) (int, bool) {
		l := p.Lines[s.line]
		if s.tick == nil || !s.tick.Paid || s.tick.Amount == nil || s.tick.Made != "" || !l.takes(account, pay) || abs(pay.Amount) != *s.tick.Amount {
			return noWords, false
		}
		words, _ := wordingOf(s.line)(pay.Words)
		return words, words != noWords || pay.Day == s.tick.Day || !spokenFor(account, pay)
	})
	// isBack says that the one payment gives back money of the other: it is with the same payee, as far as their words
	// tell, and no line of its own waits for it.
	isBack := func(account string, back, pay Payment) bool {
		if back.Own || pay.Own {
			return false
		}
		same := back.Words == pay.Words && len(telling(fields(back.Words))) > 0
		for _, one := range read(back.Words) {
			if l := p.Lines[one.line]; l.Account == account && one.how == apart {
				if l.takes(account, back) {
					return false
				}
				_, how := wordingOf(one.line)(pay.Words)
				same = same || how == apart
			}
		}
		if !same {
			return false
		}
		for i, l := range p.Lines {
			if _, ticks := l.tickedBy(account, back, wordingOf(i)); ticks {
				return false
			}
		}
		return true
	}
	spent := takeBack(byDay, used, isBack)
	p.share(slots, byDay, used, func(s *slot, account string, pay Payment) (int, bool) {
		// What refused one payment says nothing of a later one.
		if s.tick != nil && (s.tick.Amount != nil || !s.tick.Paid && !s.tick.refused(pay.Day)) || p.Lines[s.line].ByHand {
			return noWords, false
		}
		words, ok := p.Lines[s.line].tickedBy(account, pay, wordingOf(s.line))
		if !ok || words == noWords {
			return words, ok && !spokenFor(account, pay)
		}
		l := p.Lines[s.line]
		_, how := wordingOf(s.line)(pay.Words)
		// All of a line's own words at its own amount are enough, whoever else they speak for.
		exact := how == apart && 100*abs(abs(pay.Amount)-l.Amount) <= l.Amount
		return words, exact || !speaksBetter(s.line, words, account, pay)
	})
	p.gather(slots, byDay, used, func(line int, pay Payment) bool { return speaksBest(line, p.Lines[line].Account, pay) },
		func(account string, back *Payment, pay Payment) bool {
			if spent[back] || used[paymentKey{account, back.ID}] || !isBack(account, *back, pay) {
				return false
			}
			spent[back] = true
			return true
		})
	p.ask(slots, byDay, used, wordingOf, spokenFor, speaksBest)

	out := make([][]Time, len(p.Lines))
	for _, s := range slots {
		if s.due >= from && s.due <= to {
			out[s.line] = append(out[s.line], p.time(s))
		}
	}
	return out
}

const (
	// partUnder is the percent of the planned amount under which a payment can only be a part of it.
	partUnder = 100 - fixedOff
	// partEarly is how many days before its own time a part may be paid; one paid earlier may complete the time before.
	partEarly = 4
	// backWithin is how many days after a payment the same amount back takes it out again.
	backWithin = 31
)

// takeBack marks as used each payment of which the same amount came back within backWithin days, of several alike the
// latest, and gives the money back it did that for.
func takeBack(byDay map[string][]*Payment, used map[paymentKey]bool, isBack func(account string, back, pay Payment) bool) map[*Payment]bool {
	gone, spent := map[*Payment]bool{}, map[*Payment]bool{}
	for account, payments := range byDay {
		for _, back := range payments {
			if back.Amount == 0 || used[paymentKey{account, back.ID}] {
				continue
			}
			for _, pay := range slices.Backward(between(payments, back.Day.AddDays(-backWithin), back.Day)) {
				if pay.Amount == -back.Amount && !gone[pay] && isBack(account, *back, *pay) {
					gone[pay], spent[back], used[paymentKey{account, pay.ID}] = true, true, true
					break
				}
			}
		}
	}
	return spent
}

// isWhole says that parts of this sum make the planned amount, or miss it by no more than their rounding.
func (l Line) isWhole(sum model.Cents) bool { return 100*abs(sum-l.Amount) <= l.Amount }

// alike says that two payments are even parts of one amount, which may differ by a cent.
func alike(a, b *Payment) bool { return abs(a.Amount-b.Amount) <= 1 }

// makeUp says that parts of this sum are the bill and not purchases that happen to come near it: they make its amount to
// the cent, or are even parts of it.
func (l Line) makeUp(sum model.Cents, parts []*Payment) bool {
	return sum == l.Amount || l.isWhole(sum) && !slices.ContainsFunc(parts, func(pay *Payment) bool { return !alike(pay, parts[0]) })
}

// isShare says that the payment is by itself an even part of the amount: a half, a third, a quarter or, as of a month paid
// by the week, a fifth.
func (l Line) isShare(pay *Payment) bool {
	return slices.ContainsFunc([]model.Cents{2, 3, 4, 5}, func(n model.Cents) bool { return l.isWhole(n * abs(pay.Amount)) })
}

// gather gives the times left without a payment, of lines of a fixed amount that are due on a day, the smaller
// payments that make up the amount, the oldest first, or that are a part of it. mine says that a payment's words tell
// the line apart and are no other's as well, giveBack that one gives back what the other was a part of, and does so
// once.
func (p Plan) gather(slots []*slot, byDay map[string][]*Payment, used map[paymentKey]bool, mine func(int, Payment) bool,
	giveBack func(account string, back *Payment, pay Payment) bool) {
	untold := map[Untold]bool{}
	for _, u := range p.Untold {
		untold[u] = true
	}
	for len(slots) > 0 {
		i := slots[0].line
		end := slices.IndexFunc(slots, func(s *slot) bool { return s.line != i })
		if end < 0 {
			end = len(slots)
		}
		times := slots[:end]
		slots = slots[end:]
		l := p.Lines[i]
		if l.Varies || l.ByHand || l.InAMonth() || len(byDay[l.Account]) == 0 {
			continue
		}
		p.gatherLine(l, times, byDay[l.Account], used, untold, func(pay Payment) bool { return mine(i, pay) }, giveBack)
	}
}

func (p Plan) gatherLine(l Line, times []*slot, payments []*Payment, used map[paymentKey]bool, untold map[Untold]bool, mine func(Payment) bool,
	giveBack func(account string, back *Payment, pay Payment) bool) {
	key := func(pay *Payment) paymentKey { return paymentKey{l.Account, pay.ID} }
	from, _, _ := l.Window(times[0].due)
	_, to, _ := l.Window(times[len(times)-1].due)
	var free []*Payment // in the order of their days
	for _, pay := range between(payments, from, to) {
		if !used[key(pay)] && l.takes(l.Account, *pay) && mine(*pay) {
			free = append(free, pay)
		}
	}
	if len(free) == 0 {
		return
	}
	gone := map[*Payment]bool{} // came back in one, or belong to a time
	// own is the time's window, less the day a weekly line shares with the next.
	own := func(s *slot) []*Payment {
		from, to, _ := l.Window(s.due)
		if l.Every == model.EveryWeek {
			to = to.AddDays(-1)
		}
		return slices.DeleteFunc(slices.Clone(between(free, from, to)), func(pay *Payment) bool { return gone[pay] })
	}
	// returned says that parts of this sum came back in one payment, with none of the payee's others since.
	returned := func(parts []*Payment, sum model.Cents) bool {
		if len(parts) < 2 {
			return false
		}
		if !l.Incoming {
			sum = -sum
		}
		last := slices.MaxFunc(parts, inOrder)
		return slices.ContainsFunc(between(payments, last.Day, last.Day.AddDays(backWithin)), func(back *Payment) bool {
			return back.Amount == -sum && !slices.ContainsFunc(between(free, last.Day, back.Day), func(pay *Payment) bool {
				return inOrder(pay, last) > 0 && inOrder(pay, back) < 0
			}) && giveBack(l.Account, back, *last)
		})
	}
	bought := false // much was bought from the payee before: what it is paid is no sign of this line
	for n := 0; n < len(times); n++ {
		s, before := times[n], bought
		if s.tick != nil && (s.tick.Paid || s.tick.Day == "") || s.payment != nil && !mine(*s.payment) {
			bought = (s.tick == nil || s.payment != nil) && len(own(s)) > 1
			continue
		}
		// What ticks the time off alone goes before parts, and takes only those that make the amount whole with it.
		single := s.payment
		var sum model.Cents
		var parts []*Payment
		add := func(pay *Payment) {
			sum += abs(pay.Amount)
			parts = append(parts, pay)
		}
		whole := func() bool { return len(parts) > 0 && l.makeUp(sum, parts) }
		fits := func(pay *Payment) bool {
			amount := abs(pay.Amount)
			return 100*amount < partUnder*l.Amount && (sum+amount <= l.Amount || l.makeUp(sum+amount, append(slices.Clip(parts), pay))) &&
				(s.tick == nil || s.tick.refused(pay.Day))
		}
		near := own(s)
		fill := func(wanted func(*Payment) bool) {
			sum, parts = 0, nil
			if single != nil {
				add(single)
			}
			for _, pay := range near {
				if !whole() && wanted(pay) && fits(pay) {
					add(pay)
				}
			}
			// The last part may come so late that it is among the next time's.
			if before || single != nil || len(parts) == 0 || whole() || n+1 == len(times) {
				return
			}
			next := times[n+1]
			for _, pay := range own(next) {
				if pay.Day < next.due.AddDays(-partEarly) && fits(pay) && l.makeUp(sum+abs(pay.Amount), append(slices.Clip(parts), pay)) {
					add(pay)
					break
				}
			}
		}
		fill(func(*Payment) bool { return true })
		first := parts
		// Something else bought there may be among them, and leave no room for the rest.
		for _, without := range first {
			if whole() {
				break
			}
			fill(func(pay *Payment) bool { return pay != without })
		}
		// Short of the whole, only an even part is a sign of the bill.
		if i := slices.IndexFunc(near, l.isShare); !whole() && single == nil {
			fill(func(pay *Payment) bool { return i >= 0 && alike(pay, near[i]) })
		}
		if single != nil && (before || !whole()) {
			parts = nil
		}
		for _, pay := range parts {
			gone[pay] = true
		}
		if returned(parts, sum) {
			// The same time once more, with what is left.
			s.payment = nil
			n--
			continue
		}
		// What fits under the bill together may be an unfinished one, and is no sign of a shop.
		bought = s.tick == nil && len(slices.DeleteFunc(own(s), func(pay *Payment) bool { return single == nil && slices.Contains(first, pay) })) > 1
		// A person who may not see the rest is not told of a part.
		if before || !whole() && (p.unpaid(l, s) == StateUnknown || p.beforeSight(l, s.due) || untold[Untold{l.ID, s.due}]) {
			continue
		}
		if len(parts) < 2 && single != nil {
			continue
		}
		slices.SortFunc(parts, inOrder)
		s.parts, s.payment = parts, nil
		for _, pay := range parts {
			used[key(pay)] = true
		}
	}
}

// ask gives an unpaid time a free payment for the person to say whether it was that one, each payment once: of a
// line whose payee is not known yet the nearest of about its amount, else one further off that may still be it. The
// latter come one for a line at a time, and none of a payee who was paid several times.
func (p Plan) ask(slots []*slot, byDay map[string][]*Payment, used map[paymentKey]bool, wordingOf func(int) func(string) (int, tie),
	spokenFor func(string, Payment) bool, speaksBest func(int, string, Payment) bool) {
	holder := map[paymentKey]int{} // the line each payment ticks off
	for _, s := range slots {
		if s.payment != nil {
			holder[paymentKey{p.Lines[s.line].Account, s.payment.ID}] = s.line
		}
		for _, part := range s.parts {
			holder[paymentKey{p.Lines[s.line].Account, part.ID}] = s.line
		}
	}
	known := map[int]bool{}
	// A payee is known once the line was taught its words, a payment was picked, or one was found by the name.
	knows := func(i int) bool {
		if is, ok := known[i]; ok {
			return is
		}
		l := p.Lines[i]
		is := l.Words != "" || slices.ContainsFunc(p.Ticks, func(t Tick) bool { return t.Line == l.ID && t.Paid && t.Day != "" }) ||
			slices.ContainsFunc(byDay[l.Account], func(pay *Payment) bool {
				if amount := abs(pay.Amount); !l.takes(l.Account, *pay) || 2*amount < l.Amount || amount > 2*l.Amount {
					return false
				}
				if h, held := holder[paymentKey{l.Account, pay.ID}]; held && h != i {
					return false
				}
				_, how := wordingOf(i)(pay.Words)
				return how != noTie
			})
		known[i] = is
		return is
	}
	var pairs, doubts []pair
	for _, s := range slots {
		l := p.Lines[s.line]
		// A day from before its line was made is never late, so it must not take the question from one that is. A
		// one-off is often added after its day, to find out.
		if s.payment != nil || s.parts != nil || s.tick != nil && (s.tick.Paid || s.tick.Day == "") || l.ByHand || s.due < l.Created && l.Every != model.EveryOnce ||
			p.unpaid(l, s) != StateLate {
			continue
		}
		from, to, ok := l.Window(s.due)
		if !ok {
			continue
		}
		about, further := model.Cents(1), model.Cents(25)
		if l.Varies {
			about, further = 25, 50
		}
		near := between(byDay[l.Account], from, to)
		several := func(pay *Payment) bool {
			return slices.ContainsFunc(near, func(o *Payment) bool { return o != pay && o.Words == pay.Words && l.takes(l.Account, *o) })
		}
		for _, pay := range near {
			if s.tick != nil && !s.tick.refused(pay.Day) || pay.NotOffered || used[paymentKey{l.Account, pay.ID}] || !l.takes(l.Account, *pay) {
				continue
			}
			off := abs(abs(pay.Amount) - l.Amount)
			x := pair{slot: s, payment: pay, off: float64(off) / float64(l.Amount), days: abs(s.due.DaysTo(pay.Day))}
			if !knows(s.line) {
				switch {
				case 100*off > further*l.Amount || spokenFor(l.Account, *pay):
				case 100*off <= about*l.Amount:
					pairs = append(pairs, x)
				case !several(pay):
					doubts = append(doubts, x)
				}
				continue
			}
			// What a known payee was paid may still be a price that rose. Too little on a line due on a day is no question.
			if _, fits := l.fit(l.Account, *pay, wordingOf(s.line)); fits && !l.Varies && (abs(pay.Amount) > l.Amount || l.InAMonth()) &&
				speaksBest(s.line, l.Account, *pay) && !several(pay) {
				doubts = append(doubts, x)
			}
		}
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(a.off, b.off), cmp.Compare(a.days, b.days), cmp.Compare(a.slot.line, b.slot.line),
			cmp.Compare(a.slot.due, b.slot.due), cmp.Compare(a.payment.ID, b.payment.ID))
	})
	asked := map[paymentKey]bool{}
	for _, x := range pairs {
		if key := (paymentKey{p.Lines[x.slot.line].Account, x.payment.ID}); x.slot.maybe == nil && !asked[key] {
			x.slot.maybe, asked[key] = x.payment, true
		}
	}
	// The latest time first, which is the one on the page, and of its payments the earliest, as a no to one turns down
	// those before it too.
	slices.SortFunc(doubts, func(a, b pair) int {
		return cmp.Or(cmp.Compare(b.slot.due, a.slot.due), cmp.Compare(a.payment.Day, b.payment.Day), cmp.Compare(a.off, b.off),
			cmp.Compare(a.slot.line, b.slot.line), cmp.Compare(a.payment.ID, b.payment.ID))
	})
	done := map[int]bool{}
	for _, s := range slots {
		done[s.line] = done[s.line] || s.maybe != nil
	}
	for _, x := range doubts {
		if done[x.slot.line] {
			continue
		}
		done[x.slot.line] = true
		if key := (paymentKey{p.Lines[x.slot.line].Account, x.payment.ID}); !asked[key] {
			x.slot.maybe, x.slot.doubt, asked[key] = x.payment, true, true
		}
	}
}

// share gives payments to times, the best pairs first, each of both used once. A time past its day and left without
// one then takes a rival's where the rival can move to another.
func (p Plan) share(slots []*slot, byDay map[string][]*Payment, used map[paymentKey]bool, fit func(*slot, string, Payment) (int, bool)) {
	var pairs []pair
	for _, s := range slots {
		l := p.Lines[s.line]
		payments := byDay[l.Account]
		if s.payment != nil || len(payments) == 0 {
			continue
		}
		from, to, ok := l.Window(s.due)
		if !ok {
			continue
		}
		near := between(payments, from, to)
		// A line's day may have changed since its payment was picked.
		if s.tick != nil && (s.tick.Day < from || s.tick.Day > to) {
			near = append(slices.Clip(near), between(payments, s.tick.Day, s.tick.Day)...)
		}
		for _, pay := range near {
			picked := s.tick != nil && s.tick.Day == pay.Day
			if used[paymentKey{l.Account, pay.ID}] {
				continue
			}
			words, ok := fit(s, l.Account, *pay)
			if !ok {
				continue
			}
			pairs = append(pairs, pair{
				slot: s, payment: pay, words: words,
				off:  float64(abs(abs(pay.Amount)-l.Amount)) / float64(l.Amount),
				days: abs(s.due.DaysTo(pay.Day)), picked: picked,
			})
		}
	}
	rank := func(x pair) int {
		if x.picked {
			return 0
		}
		return 1
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.words, b.words), cmp.Compare(a.off, b.off), cmp.Compare(a.days, b.days),
			cmp.Compare(a.slot.line, b.slot.line), cmp.Compare(a.slot.due, b.slot.due),
			cmp.Compare(a.payment.Day, b.payment.Day), cmp.Compare(a.payment.ID, b.payment.ID))
	})
	paymentOf := func(x pair) paymentKey { return paymentKey{p.Lines[x.slot.line].Account, x.payment.ID} }
	options := map[*slot][]pair{} // each time's pairs, best first
	held := map[paymentKey]pair{} // only what was shared out now can move
	give := func(x pair) {
		x.slot.payment, used[paymentOf(x)], held[paymentOf(x)] = x.payment, true, x
	}
	var order []*slot
	for _, x := range pairs {
		if options[x.slot] == nil {
			order = append(order, x.slot)
		}
		options[x.slot] = append(options[x.slot], x)
		if x.slot.payment == nil && !used[paymentOf(x)] {
			give(x)
		}
	}

	// take finds s a payment whose words are no worse than worst, moving its holder on, and so on down the chain.
	var take func(s *slot, worst int, tried map[paymentKey]bool) bool
	take = func(s *slot, worst int, tried map[paymentKey]bool) bool {
		for _, x := range options[s] {
			key := paymentOf(x)
			if x.words > worst || tried[key] {
				continue
			}
			if used[key] {
				rival, movable := held[key]
				// What its holder has on better words than this time has for it is rightly the holder's.
				if !movable || x.words > rival.words || rival.picked && !x.picked {
					continue
				}
				tried[key] = true
				if !take(rival.slot, rival.words, tried) {
					continue
				}
			}
			give(x)
			return true
		}
		return false
	}
	// What one search could not move, the next cannot either, until one has changed who holds what.
	tried := map[paymentKey]bool{}
	for _, s := range order {
		// One not due yet waits, unless the person has said what it was paid with.
		if s.payment == nil && (s.due < p.Today || s.tick != nil && s.tick.Amount != nil) {
			if take(s, noWords, tried) {
				clear(tried)
			}
		}
	}
}

// inOrder sorts payments by their days, those of one day always the same way.
func inOrder(a, b *Payment) int { return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.ID, b.ID)) }

// between gives those of the payments, which are in the order of their days, from one day to another.
func between(payments []*Payment, from, to model.Date) []*Payment {
	first, _ := slices.BinarySearchFunc(payments, from, func(p *Payment, day model.Date) int { return cmp.Compare(p.Day, day) })
	end, _ := slices.BinarySearchFunc(payments, to, func(p *Payment, day model.Date) int {
		if p.Day <= day {
			return -1
		}
		return 1
	})
	return payments[first:max(first, end)]
}

func (p Plan) time(s *slot) Time {
	l := p.Lines[s.line]
	t := Time{Due: s.due}
	for _, part := range s.parts {
		t.Parts = append(t.Parts, *part)
	}
	sum := t.Part()
	whole := sum > 0 && l.isWhole(sum)
	if s.payment == nil && !whole && (s.tick == nil || !s.tick.Paid) {
		t.State = p.unpaid(l, s)
		// A day that was past when the line got it, or when the line was made and nothing was said of it, may
		// have been paid in a way the line never knew of.
		if t.State == StateLate && (t.Due < l.Changed || s.tick == nil && t.Due < l.Created) {
			t.State = StateDue
		}
		if s.maybe != nil {
			t.Maybe, t.Doubt = s.maybe, s.doubt
			if !s.doubt {
				t.State = StateDue
			}
		}
		return t
	}
	t.State, t.By = StatePaid, ByBank
	amount := l.Amount
	if s.payment != nil {
		t.Day, t.Payment, amount = s.payment.Day, s.payment.ID, abs(s.payment.Amount)
	}
	if whole {
		t.Day, amount = s.parts[len(s.parts)-1].Day, sum
	}
	// One refused and then paid by a later payment is the bank's finding.
	if s.tick != nil && s.tick.Paid {
		t.By = ByHand
		switch {
		case s.tick.Made == "":
			if s.tick.Amount != nil {
				amount = *s.tick.Amount
			}
		case s.tick.InLine == nil:
			t.Made = s.tick
			return t
		default:
			t.Made, amount = s.tick, *s.tick.InLine
		}
	}
	t.Amount = &amount
	// A line that varies has to be more than 15% off.
	if over := amount - l.Amount; over != 0 && (!l.Varies || 100*abs(over) > 15*l.Amount) {
		t.Over = &over
	}
	return t
}

func (p Plan) unpaid(l Line, s *slot) State {
	if s.due >= p.Today {
		return StateDue
	}
	// What the person said, or has to say, does not wait for a bank.
	if l.ByHand || l.Account == "" || s.tick != nil && s.tick.Day == "" {
		return StateLate
	}
	// Nothing is known of an account that cannot be seen: it has never been read, as far as this goes.
	account := p.Accounts[l.Account]
	// It may have been paid before what can be seen, or since the last read; one on the due day may be too early.
	if p.beforeSight(l, s.due) || account.Read <= s.due {
		return StateUnknown
	}
	return StateLate
}

// beforeSight says that a payment for the due time could have been made before what can be seen of the account.
func (p Plan) beforeSight(l Line, due model.Date) bool {
	from, _, _ := l.Window(due)
	return from < p.Accounts[l.Account].From
}

func abs[T ~int | ~int64](n T) T {
	return max(n, -n)
}
