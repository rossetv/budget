package growth

import (
	"errors"
	"math"
	"math/big"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// ErrTooLarge is given when a sum of money does not fit.
var ErrTooLarge = errors.New("the figures are too large")

// Close is the price a share closed at on a day.
type Close struct {
	Day   model.Date
	Price model.Micros
}

// Input is what the figures of one holding come from. Prices and money are in Currency.
type Input struct {
	Ledger   model.ShareLedger
	Currency model.Currency
	Closes   []Close // oldest first, one a day
	Latest   *Close  // the price worth is at; nil when there is none
	Today    model.Date
}

// rest is less than a thousandth of a unit, a broker's rounding rather than shares still to be dated.
const rest = model.Units(1e5)

// Figures of one holding. A nil figure is one that cannot be known.
type Figures struct {
	Held, Dated, Undated model.Units // today

	Paid   model.Cents  // for the dated units held, with their share of the fees
	Worth  *model.Cents // of all the units held
	Grown  *model.Cents // of the dated units held
	Growth *int64       // Grown in hundredths of a percent of Paid
	// DatedWorth and UndatedWorth add up to Worth.
	DatedWorth, UndatedWorth *model.Cents
	Made                     *model.Cents // by sales, on the units whose cost is known
	Provisional              bool         // units with no date remain, so dating them may change figures
	// Covered says the purchases account for the typed count, so that dropping it loses no units.
	Covered bool

	Moves  []Move   // in the order they are taken
	Years  []Period // the last 12 months, this year so far, then earlier years, newest first
	Months []Period // this month so far, then the 12 before
	Line   []Point
	Steps  []Step
	// Jumps are the days whose close is over 40% from the one before, as after a split. No percentage and no gain
	// is given across one.
	Jumps []model.Date
}

// Step is what had been paid for the dated units held after a day with a purchase or a sale.
type Step struct {
	Day  model.Date
	Paid model.Cents
}

// Move is a purchase or a sale with what has come of it.
type Move struct {
	model.ShareMove
	InCount bool // the typed count already has it, so it leaves the total as it is

	// A purchase: what is left of it, what was paid for that and how it has grown. Yearly is the compound growth a
	// year, only for one a year old.
	Left               model.Units
	Paid, Worth, Grown *model.Cents
	Growth, Yearly     *int64

	// A sale: what it made on the MadeOn units whose cost is known, nil when none is.
	Made   *model.Cents
	MadeOn model.Units
}

// Period is a stretch of time, from the close before it to its last one.
type Period struct {
	Key      string // "last-12", "2026" or "2026-12"
	From, To model.Date
	SoFar    bool
	Change   *int64       // of the price, in hundredths of a percent
	Money    *model.Cents // what it did for the dated units, nil when none were held in it
}

// Point is the dated units' worth at a close, and what was paid for them. The last one is of those held now.
type Point struct {
	Day         model.Date
	Worth, Paid model.Cents
}

// noEnd is after any day, so that a period still running takes every move entered.
const noEnd = model.Date("9999-12-31")

type work struct {
	Input
	h        *history
	closes   []Close // Closes, ending with Latest when that is newer
	latest   *Close
	jumped   []model.Date
	tooLarge bool
}

// Work gives the figures, or a *ShortSaleError, or ErrTooLarge.
func Work(in Input) (Figures, error) {
	h, err := replay(in.Ledger, in.Currency)
	if err != nil {
		return Figures{}, err
	}
	w := &work{Input: in, h: h, closes: in.Closes}
	w.join()
	w.jumped = w.jumps()
	w.unmake()
	now := h.at(noEnd)
	f := Figures{
		Dated: now.dated, Undated: now.undated, Held: now.dated + now.undated,
		Paid: w.cents(now.cost), Provisional: now.undated > 0,
		Moves: w.moves(), Line: w.line(), Steps: w.steps(), Jumps: w.jumped,
		Years: w.years(), Months: w.months(),
	}
	// Judged at the end of the count day: a later sale can empty the undated units that the count alone holds.
	bought := slices.ContainsFunc(h.moves, func(t taken) bool { return t.lot != nil })
	f.Covered = in.Ledger.CountedOn != "" && bought && in.Ledger.Counted-h.at(in.Ledger.CountedOn).dated < rest
	if w.latest != nil {
		worth, dated := w.cents(worthOf(f.Held, w.latest.Price, w.Currency)), worthOf(f.Dated, w.latest.Price, w.Currency)
		datedWorth := w.cents(dated)
		undated, grown := worth-datedWorth, datedWorth-f.Paid
		f.Worth, f.DatedWorth, f.UndatedWorth = &worth, &datedWorth, &undated
		heldFromBefore := slices.ContainsFunc(h.moves, func(t taken) bool {
			return t.lot != nil && t.lot.left > 0 && w.crossed(t.move.Day, noEnd)
		})
		if !heldFromBefore {
			f.Grown, f.Growth = &grown, ratio(dated, now.cost)
		}
	}
	// The total is not known when what one of the sales made is not.
	var made *big.Rat
	for _, s := range h.moves {
		if s.known == 0 {
			continue
		}
		if s.made == nil {
			made = nil
			break
		}
		if made == nil {
			made = new(big.Rat)
		}
		made.Add(made, s.made)
	}
	if made != nil {
		c := w.cents(made)
		f.Made = &c
	}
	if w.tooLarge {
		return Figures{}, ErrTooLarge
	}
	return f, nil
}

// join settles the latest price and puts it at the end of the closes, where there are any.
func (w *work) join() {
	if w.Latest == nil {
		return
	}
	latest := *w.Latest
	if n := len(w.closes); n > 0 {
		switch last := w.closes[n-1]; {
		case last.Day > latest.Day:
			latest = last
		case last.Day == latest.Day:
			w.closes = append(slices.Clip(w.closes[:n-1]), latest)
		default:
			w.closes = append(slices.Clip(w.closes), latest)
		}
	}
	w.latest = &latest
}

// cents rounds half up, away from zero.
func (w *work) cents(x *big.Rat) model.Cents {
	n, ok := round(x)
	w.tooLarge = w.tooLarge || !ok
	return model.Cents(n)
}

func round(x *big.Rat) (int64, bool) {
	n := nearest(x)
	return n.Int64(), n.IsInt64()
}

// nearest is the whole number nearest x, a half going away from zero.
func nearest(x *big.Rat) *big.Int {
	n := new(big.Int).Abs(x.Num())
	n.Lsh(n, 1).Add(n, x.Denom()).Quo(n, new(big.Int).Lsh(x.Denom(), 1))
	if x.Sign() < 0 {
		n.Neg(n)
	}
	return n
}

// ratio is how far now is over or under then, in hundredths of a percent of then; nil when then is nothing. It is
// rounded here to the tenth of a percent it is shown in, as rounding it again would tip some up.
func ratio(now, then *big.Rat) *int64 {
	if then.Sign() == 0 {
		return nil
	}
	x := new(big.Rat).Sub(now, then)
	x.Quo(x, then).Mul(x, big.NewRat(1000, 1))
	n, ok := round(x)
	if !ok || n > math.MaxInt64/10 || n < math.MinInt64/10 {
		return nil
	}
	n *= 10
	return &n
}

func (w *work) moves() []Move {
	counted := w.Ledger.CountedOn
	// Where the dated units go past the count, what is on or before its day adds to the total.
	covered := counted != "" && w.h.at(counted).dated <= w.Ledger.Counted
	var out []Move
	for _, t := range w.h.moves {
		row := Move{ShareMove: t.move, InCount: covered && t.move.Day <= counted}
		if t.lot != nil {
			w.purchase(&row, t.lot)
		} else if row.MadeOn = t.known; t.made != nil && t.known > 0 {
			made := w.cents(t.made)
			row.Made = &made
		}
		out = append(out, row)
	}
	return out
}

// unmake takes what was made off each sale of units bought before a jump that the sale came after.
func (w *work) unmake() {
	var lots []model.ShareMove
	var sold model.Units
	for i, t := range w.h.moves {
		if t.lot != nil {
			lots = append(lots, t.move)
			continue
		}
		// Sales take the oldest units first, so this one's oldest are the first that those before it left.
		var upTo model.Units
		for _, l := range lots {
			if upTo += l.Units; upTo > sold {
				if t.known > 0 && w.crossed(l.Day, t.move.Day) {
					w.h.moves[i].made = nil
				}
				break
			}
		}
		sold += t.known
	}
}

func (w *work) purchase(row *Move, l *lot) {
	row.Left = l.left
	cost := part(l.cost, l.left, l.move.Units)
	paid := w.cents(cost)
	row.Paid = &paid
	if w.latest == nil || l.left == 0 {
		return
	}
	now := worthOf(l.left, w.latest.Price, w.Currency)
	worth := w.cents(now)
	row.Worth = &worth
	if w.crossed(row.Day, noEnd) {
		return
	}
	grown := worth - paid
	row.Grown, row.Growth = &grown, ratio(now, cost)
	if cost.Sign() == 0 || row.Day > yearBefore(w.latest.Day) {
		return
	}
	// A root has no exact value, so this one figure goes through a float.
	of, _ := new(big.Rat).Quo(now, cost).Float64()
	yearly := math.Round((math.Pow(of, 365/float64(row.Day.DaysTo(w.latest.Day)))-1)*1000) * 10
	if math.Abs(yearly) < math.MaxInt64 {
		n := int64(yearly)
		row.Yearly = &n
	}
}

// yearBefore is the same day a year before, or the last of February for the 29th.
func yearBefore(d model.Date) model.Date {
	t, _ := time.Parse(time.DateOnly, string(d))
	b := t.AddDate(-1, 0, 0)
	if b.Month() != t.Month() {
		b = b.AddDate(0, 0, -1)
	}
	return model.DateOf(b)
}

// known is the last close on or before day.
func (w *work) known(day model.Date) (Close, bool) {
	i := sort.Search(len(w.closes), func(i int) bool { return w.closes[i].Day > day })
	if i == 0 {
		return Close{}, false
	}
	return w.closes[i-1], true
}

// near is how many days a period's first or last close may be from where it begins or ends, for it to be that
// period's figure.
const near = 10

// period is the time after start up to end; false without a close near its start, one inside it and, once it has
// ended, one near its end.
func (w *work) period(key string, start, end model.Date) (Period, bool) {
	from, ok := w.known(start)
	if !ok || from.Day.DaysTo(start.AddDays(1)) > near {
		return Period{}, false
	}
	to, _ := w.known(min(end, w.Today))
	if to.Day <= start || end != noEnd && to.Day.DaysTo(end) > near {
		return Period{}, false
	}
	p := Period{Key: key, From: from.Day, To: to.Day, SoFar: end == noEnd}
	if w.crossed(from.Day, to.Day) {
		return p, true
	}
	if money, held := w.money(start, end); held {
		c := w.cents(money)
		p.Money = &c
	}
	p.Change = ratio(big.NewRat(int64(to.Price), 1), big.NewRat(int64(from.Price), 1))
	return p, true
}

// money is what the time after start up to end did for the dated units, and whether any were held in it. There must
// be a close on or before start.
func (w *work) money(start, end model.Date) (*big.Rat, bool) {
	from, _ := w.known(start)
	to, _ := w.known(min(end, w.Today))
	a, b := w.h.at(start), w.h.at(end)
	money := worthOf(b.dated, to.Price, w.Currency)
	money.Sub(money, worthOf(a.dated, from.Price, w.Currency))
	money.Sub(money, b.bought).Add(money, a.bought)
	money.Add(money, b.sold).Sub(money, a.sold)
	// Units got for nothing add nothing to what was bought, so the purchases are looked at themselves.
	return money, a.dated > 0 || slices.ContainsFunc(w.h.moves, func(t taken) bool {
		return t.lot != nil && t.move.Day > start && t.move.Day <= end
	})
}

func (w *work) years() []Period {
	var out []Period
	// These begin at a close, so how near it is to a year ago is judged here.
	ago := yearBefore(w.Today)
	if from, ok := w.known(ago); ok && from.Day.DaysTo(ago) <= near {
		if p, ok := w.period("last-12", from.Day, noEnd); ok {
			out = append(out, p)
		}
	}
	this, _ := strconv.Atoi(string(w.Today[:4]))
	for y := this; ; y-- {
		start := model.Date(strconv.Itoa(y-1) + "-12-31")
		if _, ok := w.known(start); !ok {
			return out
		}
		end := model.Date(strconv.Itoa(y) + "-12-31")
		if y == this {
			end = noEnd
		}
		if p, ok := w.period(strconv.Itoa(y), start, end); ok {
			out = append(out, p)
		}
	}
}

func (w *work) months() []Period {
	var out []Period
	first := model.Date(string(w.Today[:7]) + "-01")
	end := noEnd
	for range 13 {
		start := first.AddDays(-1)
		if p, ok := w.period(string(first[:7]), start, end); ok {
			out = append(out, p)
		}
		first, end = model.Date(string(start[:7])+"-01"), start
	}
	return out
}

func (w *work) line() []Point {
	first := slices.IndexFunc(w.h.moves, func(t taken) bool { return t.lot != nil })
	if first < 0 {
		return nil
	}
	var out []Point
	for _, c := range w.closes {
		if c.Day < w.h.moves[first].move.Day || c.Day > w.Today {
			continue
		}
		s := w.h.at(c.Day)
		out = append(out, Point{c.Day, w.cents(worthOf(s.dated, c.Price, w.Currency)), w.cents(s.cost)})
	}
	// A trade since the last close stands at its own day, at the latest price, so that the line ends on the worth
	// beside the chart.
	if w.latest != nil && len(w.closes) > 0 {
		for _, day := range w.tradeDays() {
			if day > w.latest.Day {
				s := w.h.at(day)
				out = append(out, Point{day, w.cents(worthOf(s.dated, w.latest.Price, w.Currency)), w.cents(s.cost)})
			}
		}
	}
	return out
}

// tradeDays are the days with a purchase or a sale, oldest first.
func (w *work) tradeDays() []model.Date {
	var out []model.Date
	for _, t := range w.h.moves {
		out = append(out, t.move.Day)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (w *work) steps() []Step {
	var out []Step
	for _, day := range w.tradeDays() {
		out = append(out, Step{day, w.cents(w.h.at(day).cost)})
	}
	return out
}

// crossed says that the price jumped on a day after one day and up to another.
func (w *work) crossed(after, upTo model.Date) bool {
	return slices.ContainsFunc(w.jumped, func(j model.Date) bool { return j > after && j <= upTo })
}

func (w *work) jumps() []model.Date {
	var out []model.Date
	for i := 1; i < len(w.closes); i++ {
		a, b := int64(w.closes[i-1].Price), int64(w.closes[i].Price)
		apart := new(big.Int).Abs(big.NewInt(b - a))
		if apart.Mul(apart, big.NewInt(5)).Cmp(new(big.Int).Mul(big.NewInt(a), big.NewInt(2))) > 0 {
			out = append(out, w.closes[i].Day)
		}
	}
	return out
}
