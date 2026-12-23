// Package growth works out what is held and how much it has grown, from the typed count, the purchases and sales
// and the closing prices. Sums are exact and rounded half up only as they are given out, all but what a purchase
// cost.
package growth

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"sort"

	"github.com/rossetv/budget/internal/model"
)

// ShortSaleError says a sale is left without the units it sold.
type ShortSaleError struct {
	Sale model.ShareMove
	Held model.Units // what there was to sell on its day
}

func (e *ShortSaleError) Error() string {
	return fmt.Sprintf("the sale of %s has not enough units", e.Sale.Day)
}

// lot is a purchase and what has not been sold of it.
type lot struct {
	move model.ShareMove
	left model.Units
	cost *big.Rat // of the whole purchase with its fee, in whole cents
}

// part is the share of total that falls on n of the units of all.
func part(total *big.Rat, n, all model.Units) *big.Rat {
	return new(big.Rat).Mul(total, big.NewRat(int64(n), int64(all)))
}

// taken is a move and what came of it: the lot of a purchase, or what a sale made.
type taken struct {
	move  model.ShareMove
	lot   *lot        // nil for a sale
	known model.Units // the units of a sale whose cost is known
	made  *big.Rat    // on those
}

// state is what holds after a move, or once the count day ends.
type state struct {
	day            model.Date
	dated, undated model.Units
	// cost is of the dated units held; bought and sold are all there was so far, sold being the proceeds of dated units.
	cost, bought, sold *big.Rat
}

type history struct {
	states []state // by day
	moves  []taken // in the order they are taken
}

// at is the state at the end of day.
func (h *history) at(day model.Date) state {
	i := sort.Search(len(h.states), func(i int) bool { return h.states[i].day > day })
	if i == 0 {
		return state{cost: new(big.Rat), bought: new(big.Rat), sold: new(big.Rat)}
	}
	return h.states[i-1]
}

// inOrder gives the moves as they are taken, which does not depend on how they were entered.
func inOrder(moves []model.ShareMove) []model.ShareMove {
	rank := func(k model.MoveKind) int {
		if k == model.MoveBuy {
			return 0
		}
		return 1
	}
	moves = slices.Clone(moves)
	slices.SortFunc(moves, func(a, b model.ShareMove) int {
		return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(rank(a.Kind), rank(b.Kind)), cmp.Compare(a.Price, b.Price),
			cmp.Compare(a.Units, b.Units), cmp.Compare(a.Fee, b.Fee), cmp.Compare(a.ID, b.ID))
	})
	return moves
}

// worthOf is units at price each, in cents of c, not rounded.
func worthOf(units model.Units, price model.Micros, c model.Currency) *big.Rat {
	n := new(big.Int).Mul(big.NewInt(int64(units)), big.NewInt(int64(price)))
	// Units are 1e-8 of one and prices 1e-6 of the currency.
	return new(big.Rat).SetFrac(n.Mul(n, tenTo(c.Decimals)), tenTo(14))
}

func tenTo(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

func replay(l model.ShareLedger, c model.Currency) (*history, error) {
	h := &history{}
	var lots []*lot
	counted := l.CountedOn != ""
	settled := false
	var undated, dated model.Units
	cost, bought, sold := new(big.Rat), new(big.Rat), new(big.Rat)
	snap := func(day model.Date) {
		h.states = append(h.states, state{day, dated, undated, cost, bought, sold})
	}
	// The count day has ended: what the dated units do not cover of the count has no date.
	settle := func() {
		undated, settled = max(0, l.Counted-dated), true
		snap(l.CountedOn)
	}
	for _, m := range inOrder(l.Moves) {
		if counted && !settled && m.Day > l.CountedOn {
			settle()
		}
		if m.Kind == model.MoveBuy {
			// Whole cents, as money changed hands, so that every sum of purchases adds up to the same.
			paid := new(big.Rat).SetInt(nearest(worthOf(m.Units, m.Price, c)))
			paid.Add(paid, new(big.Rat).SetInt64(int64(m.Fee)))
			lt := &lot{move: m, left: m.Units, cost: paid}
			lots = append(lots, lt)
			h.moves = append(h.moves, taken{move: m, lot: lt})
			dated += m.Units
			cost, bought = new(big.Rat).Add(cost, paid), new(big.Rat).Add(bought, paid)
			snap(m.Day)
			continue
		}
		need := m.Units
		var known model.Units
		spent := new(big.Rat)
		take := func(upToCount bool) {
			for _, lt := range lots {
				if counted && (lt.move.Day <= l.CountedOn) != upToCount {
					continue
				}
				n := min(need, lt.left)
				if n == 0 {
					continue
				}
				spent.Add(spent, part(lt.cost, n, lt.move.Units))
				lt.left, need, known = lt.left-n, need-n, known+n
			}
		}
		take(true)
		switch {
		case counted && m.Day <= l.CountedOn:
			// The typed count shows there were units with no date to sell.
			if l.Counted > 0 {
				need = 0
			}
		case counted:
			n := min(need, undated)
			undated, need = undated-n, need-n
			take(false)
		}
		if need > 0 {
			return nil, &ShortSaleError{Sale: m, Held: m.Units - need}
		}
		s := taken{move: m, known: known, made: new(big.Rat)}
		if known > 0 {
			proceeds := worthOf(m.Units, m.Price, c)
			proceeds.Sub(proceeds, new(big.Rat).SetInt64(int64(m.Fee)))
			proceeds = part(proceeds, known, m.Units)
			s.made.Sub(proceeds, spent)
			sold = new(big.Rat).Add(sold, proceeds)
		}
		h.moves = append(h.moves, s)
		dated -= known
		cost = new(big.Rat).Sub(cost, spent)
		snap(m.Day)
	}
	if counted && !settled {
		settle()
	}
	return h, nil
}

// Held gives the units held at the end of day, or a *ShortSaleError for a ledger in which a sale, on any day,
// is left without its units. Before the count day nothing is known of units with no date, so there are none.
func Held(l model.ShareLedger, day model.Date) (dated, undated model.Units, err error) {
	h, err := replay(l, model.Currency{})
	if err != nil {
		return 0, 0, err
	}
	s := h.at(day)
	return s.dated, s.undated, nil
}
