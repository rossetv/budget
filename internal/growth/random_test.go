package growth

import (
	"fmt"
	"math/big"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

const runs = 1500

// randomInput is up to seven moves of whole units in the year before today, many on the same days.
func randomInput(r *rand.Rand) Input {
	in := Input{Currency: eur, Today: "2026-06-30"}
	day := func() model.Date {
		// A narrow span now and then puts many moves on one day.
		return model.Date("2025-07-01").AddDays(r.IntN([]int{4, 40, 365}[r.IntN(3)]))
	}
	for i := range 1 + r.IntN(7) {
		// Some are got for nothing.
		cents := []int{0, 50 + r.IntN(100), 50 + r.IntN(100), 50 + r.IntN(100)}[r.IntN(4)]
		m := buy(day(), model.Units(1+r.IntN(11))*one, cents, model.Cents(r.IntN(5)))
		if r.IntN(3) == 0 {
			m.Kind = model.MoveSell
		}
		m.ID = fmt.Sprint(i)
		in.Ledger.Moves = append(in.Ledger.Moves, m)
	}
	if r.IntN(5) > 0 {
		in.Ledger.Counted, in.Ledger.CountedOn = model.Units(r.IntN(40))*one, day()
	}
	// No close is so far from the one before that it is a jump, across which money is not given.
	for d := model.Date("2024-12-01"); d <= in.Today; d = d.AddDays(1 + r.IntN(20)) {
		in.Closes = append(in.Closes, Close{d, price(90 + r.IntN(30))})
	}
	in.Latest = &in.Closes[len(in.Closes)-1]
	return in
}

// accepted calls fn with random ledgers that no sale is short in.
func accepted(t *testing.T, fn func(r *rand.Rand, in Input, f Figures)) {
	t.Helper()
	r := rand.New(rand.NewPCG(1, 2))
	for n := 0; n < runs && !t.Failed(); {
		in := randomInput(r)
		f, err := Work(in)
		if err != nil {
			continue
		}
		n++
		fn(r, in, f)
		if t.Failed() {
			t.Logf("ledger %+v", in.Ledger)
		}
	}
}

func TestTheOrderMovesAreEnteredChangesNothing(t *testing.T) {
	accepted(t, func(r *rand.Rand, in Input, f Figures) {
		in.Ledger.Moves = slices.Clone(in.Ledger.Moves)
		r.Shuffle(len(in.Ledger.Moves), func(i, j int) {
			in.Ledger.Moves[i], in.Ledger.Moves[j] = in.Ledger.Moves[j], in.Ledger.Moves[i]
		})
		if g := work1(t, in); !reflect.DeepEqual(f, g) {
			t.Errorf("figures differ:\n%+v\n%+v", f, g)
		}
	})
}

func TestAMoveBeforeTheCountLeavesTheTotalWhileTheCountCoversIt(t *testing.T) {
	tried := 0
	accepted(t, func(r *rand.Rand, in Input, f Figures) {
		day := in.Ledger.CountedOn
		if day == "" {
			return
		}
		covered := func(l model.ShareLedger) bool {
			d, _, err := Held(l, day)
			return err == nil && d <= l.Counted
		}
		if !covered(in.Ledger) {
			return
		}
		m := buy(day.AddDays(-r.IntN(30)), model.Units(1+r.IntN(7))*one, 100, 0)
		sale := r.IntN(2) == 0
		if sale {
			m.Kind = model.MoveSell
		}
		m.ID = "new"
		in.Ledger.Moves = append(slices.Clone(in.Ledger.Moves), m)
		g, err := Work(in)
		// A sale may leave a later one short, and a purchase may go past the count.
		if err != nil || !sale && !covered(in.Ledger) {
			return
		}
		tried++
		check(t, fmt.Sprintf("total with %s %s of %s", m.Kind, m.Day, m.ID), g.Held, f.Held)
	})
	if tried < runs/5 {
		t.Errorf("only %d tried", tried)
	}
}

// unit is one unit, with what was paid for it when it has a date.
type unit struct {
	lot  string // empty for a unit with no date
	paid *big.Rat
}

// byUnit takes the units one at a time.
func byUnit(l model.ShareLedger) (now []unit, made map[string]*big.Rat) {
	made = map[string]*big.Rat{}
	moves := inOrder(l.Moves)
	early := len(moves)
	if l.CountedOn != "" {
		early = 0
		for early < len(moves) && moves[early].Day <= l.CountedOn {
			early++
		}
	}
	take := func(m model.ShareMove) {
		if m.Kind == model.MoveBuy {
			n := int64(m.Units / one)
			paid := worthOf(m.Units, m.Price, eur)
			paid.Add(paid, big.NewRat(int64(m.Fee), 1)).Quo(paid, big.NewRat(n, 1))
			for range n {
				now = append(now, unit{m.ID, paid})
			}
			return
		}
		n := min(int(m.Units/one), len(now))
		each := worthOf(m.Units, m.Price, eur)
		each.Sub(each, big.NewRat(int64(m.Fee), 1)).Quo(each, big.NewRat(int64(m.Units/one), 1))
		for _, u := range now[:n] {
			if u.lot != "" {
				if made[m.ID] == nil {
					made[m.ID] = new(big.Rat)
				}
				made[m.ID].Add(made[m.ID], each).Sub(made[m.ID], u.paid)
			}
		}
		now = now[n:]
	}
	for _, m := range moves[:early] {
		take(m)
	}
	if l.CountedOn != "" {
		for len(now) < int(l.Counted/one) {
			now = append(now, unit{})
		}
		for _, m := range moves[early:] {
			take(m)
		}
	}
	return now, made
}

func TestTakingUnitsOneByOneGivesTheSame(t *testing.T) {
	accepted(t, func(_ *rand.Rand, in Input, f Figures) {
		now, made := byUnit(in.Ledger)
		left := map[string]int{}
		cost := new(big.Rat)
		undated := 0
		for _, u := range now {
			if u.lot == "" {
				undated++
				continue
			}
			left[u.lot]++
			cost.Add(cost, u.paid)
		}
		held(t, f, model.Units(len(now))*one, model.Units(len(now)-undated)*one, model.Units(undated)*one)
		w := &work{}
		check(t, "paid", f.Paid, w.cents(cost))
		for _, m := range f.Moves {
			if m.Kind == model.MoveBuy {
				check(t, "left of "+m.ID, int(m.Left/one), left[m.ID])
				continue
			}
			want := "-"
			if x := made[m.ID]; x != nil {
				want = fmt.Sprint(w.cents(x))
			}
			check(t, "made by "+m.ID, show(m.Made), want)
		}
	})
}

func TestTheMonthsMoneyAddsUpToWhatWasGrownAndMade(t *testing.T) {
	accepted(t, func(_ *rand.Rand, in Input, f Figures) {
		check(t, "dated and undated", f.Dated+f.Undated, f.Held)
		if f.Worth != nil {
			check(t, "dated and undated worth", *f.DatedWorth+*f.UndatedWorth, *f.Worth)
		}
		h, err := replay(in.Ledger, eur)
		if err != nil {
			t.Fatal(err)
		}
		w := &work{Input: in, h: h, closes: in.Closes}
		sum := new(big.Rat)
		// From the month before the first purchase to today.
		first, end := model.Date("2026-06-01"), noEnd
		for first >= "2025-06-01" {
			start := first.AddDays(-1)
			money, any := w.money(start, end)
			if !any && money.Sign() != 0 {
				t.Errorf("%s: money with nothing held", first)
			}
			sum.Add(sum, money)
			i := slices.IndexFunc(f.Months, func(p Period) bool { return p.Key == string(first[:7]) })
			if i >= 0 && any {
				check(t, "money of "+f.Months[i].Key, show(f.Months[i].Money), w.cents(money))
			}
			first, end = model.Date(string(start[:7])+"-01"), start
		}
		last := h.at(noEnd)
		want := worthOf(last.dated, in.Latest.Price, eur)
		want.Sub(want, last.cost)
		for _, m := range h.moves {
			if m.made != nil {
				want.Add(want, m.made)
			}
		}
		check(t, "sum", sum, want)
	})
}
