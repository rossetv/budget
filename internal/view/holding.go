package view

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"

	"github.com/rossetv/budget/internal/growth"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/prices"
)

// maxMoves is the most purchases and sales one holding can have.
const maxMoves = 2000

// holdingSight is one holding of shares as one person may see it, with all that its figures come from but the ledger.
type holdingSight struct {
	me      model.Person
	row     model.AssetRow
	ledger  model.ShareLedger
	history string
	figured growth.Input
	theirs  conv // to the list's currency; nil mul when it is the holding's, or there is no rate
}

// holding reads the shares the person owns or is ticked on, or gives ErrNotFound.
func (v *View) holding(ctx context.Context, p model.Person, id string) (holdingSight, error) {
	s, _, stored, in, err := v.accountSight(ctx, p)
	if err != nil {
		return holdingSight{}, err
	}
	i := slices.IndexFunc(stored, func(a model.Asset) bool { return a.ID == id && a.Kind == model.AssetShares })
	if i < 0 {
		return holdingSight{}, model.ErrNotFound
	}
	a := stored[i]
	ledgers, err := v.store.Ledgers(ctx, s.me)
	if err != nil {
		return holdingSight{}, err
	}
	list, err := s.assetList(ctx, []model.Asset{a}, ledgers, in)
	if err != nil {
		return holdingSight{}, err
	}
	h := holdingSight{
		me: s.me, row: list.Assets[0], ledger: ledgers[id], history: model.HistoryNone,
		figured: growth.Input{Currency: model.CurrencyOf(a.Currency), Today: s.money.rules.Today()},
	}
	if h.row.Price != nil && h.row.PriceDay != "" {
		h.figured.Latest = &growth.Close{Day: h.row.PriceDay, Price: *h.row.Price}
	}
	if in.Code != "" && in.Code != a.Currency {
		h.theirs, _, err = s.atRate(ctx, h.figured.Currency, in, h.figured.Today)
		if err != nil && !errors.Is(err, model.ErrNoRate) {
			return holdingSight{}, err
		}
	}
	key, err := v.store.PriceKey(ctx)
	if err != nil {
		return holdingSight{}, err
	}
	other := a.Quote != nil && a.Quote.Currency != "" && prices.Currency(a.Quote.Currency) != a.Currency
	if a.Symbol == "" || other || key.Key == "" {
		return h, nil
	}
	ready, err := v.store.HasHistory(ctx, s.me, id)
	if err != nil {
		return holdingSight{}, err
	}
	h.history = model.HistoryComing
	if ready {
		h.history = model.HistoryReady
	}
	closes, err := v.store.Closes(ctx, s.me, id)
	if err != nil {
		return holdingSight{}, err
	}
	// A close newer than the price shown would have the chart disagree with the worth beside it.
	for _, c := range closes {
		if h.figured.Latest != nil && c.Day <= h.figured.Latest.Day {
			h.figured.Closes = append(h.figured.Closes, growth.Close(c))
		}
	}
	return h, nil
}

func (h holdingSight) figures(l model.ShareLedger) (growth.Figures, error) {
	in := h.figured
	in.Ledger = l
	return growth.Work(in)
}

func (v *View) Holding(ctx context.Context, p model.Person, id string) (model.HoldingPage, error) {
	h, err := v.holding(ctx, p, id)
	if err != nil {
		return model.HoldingPage{}, err
	}
	// Anybody but the owner gets figures of an empty ledger, so that nothing of the moves can reach them.
	var ledger model.ShareLedger
	if h.row.Mine {
		ledger = h.ledger
	}
	f, err := h.figures(ledger)
	// Sums too large for the page still leave the owner the units and the moves, to put them right.
	tooLarge := h.row.Mine && errors.Is(err, growth.ErrTooLarge)
	if tooLarge {
		f, err = h.figures(model.ShareLedger{})
	}
	if err != nil {
		return model.HoldingPage{}, err
	}
	page := model.HoldingPage{
		Asset: h.row, History: h.history,
		Closes: []model.ClosePoint{}, Years: []model.SharePeriod{}, Months: []model.SharePeriod{},
	}
	if h.history != model.HistoryNone {
		for _, c := range h.figured.Closes {
			page.Closes = append(page.Closes, model.ClosePoint(c))
		}
		page.Years, page.Months = periods(f.Years), periods(f.Months)
	}
	if h.row.Mine {
		own := h.own(ledger, f)
		if tooLarge {
			if own, err = h.unsummed(ledger, f.Jumps); err != nil {
				return model.HoldingPage{}, err
			}
		}
		page.Own = &own
		if !tooLarge {
			page.Theirs = h.theirPage(page)
		}
	}
	return page, nil
}

func periods(of []growth.Period) []model.SharePeriod {
	out := []model.SharePeriod{}
	for _, p := range of {
		out = append(out, model.SharePeriod{Key: p.Key, From: p.From, To: p.To, SoFar: p.SoFar, Change: p.Change, Money: p.Money})
	}
	return out
}

func (h holdingSight) own(l model.ShareLedger, f growth.Figures) model.OwnShares {
	own := model.OwnShares{
		Undated: f.Undated, Dated: f.Dated, Paid: &f.Paid, Worth: f.Worth, Grown: f.Grown, Growth: f.Growth,
		UndatedWorth: f.UndatedWorth, Made: f.Made, Provisional: f.Provisional,
		Moves: []model.OwnMove{}, Line: []model.WorthPoint{}, Jumps: []model.Date{},
	}
	if l.CountedOn != "" {
		own.Count = &model.TypedCount{Units: l.Counted, Day: l.CountedOn, Covered: f.Covered}
	}
	for _, m := range slices.Backward(f.Moves) {
		own.Moves = append(own.Moves, model.OwnMove{
			ShareMove: m.ShareMove, Left: m.Left, Paid: m.Paid, Worth: m.Worth, Grown: m.Grown,
			Growth: m.Growth, Yearly: m.Yearly, Made: m.Made, MadeOn: m.MadeOn,
		})
	}
	if h.history != model.HistoryNone {
		for _, p := range f.Line {
			own.Line = append(own.Line, model.WorthPoint(p))
		}
		own.Jumps = append(own.Jumps, f.Jumps...)
	}
	return own
}

// unsummed is own for a ledger whose money does not fit: the units and the moves, and no sum.
func (h holdingSight) unsummed(l model.ShareLedger, jumps []model.Date) (model.OwnShares, error) {
	// The replay orders the moves by price and fee. With no currency it keeps no decimals, so no sum of prices can
	// overflow; the fees can, so each goes in as its rank, which orders the moves the same.
	fees := make([]model.Cents, len(l.Moves))
	fee := map[string]model.Cents{}
	for i, m := range l.Moves {
		fees[i], fee[m.ID] = m.Fee, m.Fee
	}
	slices.Sort(fees)
	ranked := l
	ranked.Moves = slices.Clone(l.Moves)
	for i := range ranked.Moves {
		rank, _ := slices.BinarySearch(fees, ranked.Moves[i].Fee)
		ranked.Moves[i].Fee = model.Cents(rank)
	}
	f, err := growth.Work(growth.Input{Ledger: ranked, Today: h.figured.Today})
	if err != nil {
		return model.OwnShares{}, err
	}
	own := h.own(l, f)
	own.Paid, own.Made = nil, nil
	for i := range own.Moves {
		m := &own.Moves[i]
		m.Fee, m.Paid, m.Made = fee[m.ID], nil, nil
	}
	if h.history != model.HistoryNone {
		own.Jumps = append(own.Jumps, jumps...)
	}
	return own, nil
}

func (v *View) AddMoves(ctx context.Context, p model.Person, id string, moves []model.ShareMove, skipKnown, dry bool) (model.HoldingChange, error) {
	known := []model.KnownMove{}
	out, err := v.edit(ctx, p, id, "", dry, func(today model.Date, l *model.ShareLedger) error {
		if len(moves) == 0 {
			return &model.FieldError{Field: "moves", Message: "must hold a purchase or a sale"}
		}
		// Rows are compared with what was there before, never with each other.
		before := l.Moves
		known = known[:0]
		for i, m := range moves {
			m.ID = ""
			m, err := checkMove(m, today)
			var f *model.FieldError
			if errors.As(err, &f) {
				return &model.FieldError{Field: fmt.Sprintf("moves.%d.%s", i, f.Field), Message: f.Message}
			}
			if skipKnown && slices.ContainsFunc(before, func(b model.ShareMove) bool {
				return b.Kind == m.Kind && b.Day == m.Day && b.Units == m.Units
			}) {
				known = append(known, model.KnownMove{Row: i, Kind: m.Kind, Day: m.Day, Units: m.Units})
				continue
			}
			if len(l.Moves) >= maxMoves {
				return &model.FieldError{Field: "moves", Message: fmt.Sprintf("can be %d at most", maxMoves)}
			}
			l.Moves = append(l.Moves, m)
		}
		return nil
	})
	out.Known = known
	return out, err
}

func (v *View) ChangeMove(ctx context.Context, p model.Person, id, move string, to model.ShareMove, dry bool) (model.HoldingChange, error) {
	return v.PatchMove(ctx, p, id, move, func(m *model.ShareMove) error {
		*m = to
		return nil
	}, dry)
}

// PatchMove is ChangeMove for a change of some of a move: patch gets the move as it is stored when the change is made.
func (v *View) PatchMove(ctx context.Context, p model.Person, id, move string, patch func(*model.ShareMove) error, dry bool) (model.HoldingChange, error) {
	return v.edit(ctx, p, id, move, dry, func(today model.Date, l *model.ShareLedger) error {
		i := slices.IndexFunc(l.Moves, func(m model.ShareMove) bool { return m.ID == move })
		if i < 0 {
			return model.ErrNotFound
		}
		to := l.Moves[i]
		if err := patch(&to); err != nil {
			return err
		}
		to.ID = move
		checked, err := checkMove(to, today)
		l.Moves[i] = checked
		return err
	})
}

func (v *View) RemoveMove(ctx context.Context, p model.Person, id, move string, dry bool) (model.HoldingChange, error) {
	return v.edit(ctx, p, id, move, dry, func(_ model.Date, l *model.ShareLedger) error {
		i := slices.IndexFunc(l.Moves, func(m model.ShareMove) bool { return m.ID == move })
		if i < 0 {
			return model.ErrNotFound
		}
		l.Moves = slices.Delete(l.Moves, i, i+1)
		return nil
	})
}

func (v *View) SetCount(ctx context.Context, p model.Person, id string, units model.Units, day model.Date, dry bool) (model.HoldingChange, error) {
	return v.PatchCount(ctx, p, id, func(c *model.TypedCount) error {
		*c = model.TypedCount{Units: units, Day: day}
		return nil
	}, dry)
}

// PatchCount is SetCount for a change of some of the count: patch gets the count as it is stored when the change is
// made, with an empty day when there is none.
func (v *View) PatchCount(ctx context.Context, p model.Person, id string, patch func(*model.TypedCount) error, dry bool) (model.HoldingChange, error) {
	return v.edit(ctx, p, id, "", dry, func(today model.Date, l *model.ShareLedger) error {
		count := model.TypedCount{Units: l.Counted, Day: l.CountedOn}
		if err := patch(&count); err != nil {
			return err
		}
		units, day := count.Units, count.Day
		if units < 0 || units > model.MaxFigure {
			return &model.FieldError{Field: "units", Message: "must be 0 or more"}
		}
		if _, err := model.ParseDate(string(day)); err != nil {
			return &model.FieldError{Field: "day", Message: "must be a day"}
		}
		l.Counted, l.CountedOn = units, day
		if err := notToCome(day, today); err != nil {
			return err
		}
		return leftWithUnits(l)
	})
}

func (v *View) ClearCount(ctx context.Context, p model.Person, id string, dry bool) (model.HoldingChange, error) {
	return v.edit(ctx, p, id, "", dry, func(_ model.Date, l *model.ShareLedger) error {
		l.Counted, l.CountedOn = 0, ""
		return leftWithUnits(l)
	})
}

// leftWithUnits refuses a count that would leave shares with neither units nor moves, as CheckAsset does.
func leftWithUnits(l *model.ShareLedger) error {
	if l.Counted == 0 && len(l.Moves) == 0 {
		return &model.FieldError{Field: "units", Message: "must be more than 0"}
	}
	return nil
}

func checkMove(m model.ShareMove, today model.Date) (model.ShareMove, error) {
	m, err := model.CheckMove(m)
	if err != nil {
		return m, err
	}
	return m, notToCome(m.Day, today)
}

func notToCome(day, today model.Date) error {
	if day > today {
		return &model.FieldError{Field: "day", Message: "must not be after today"}
	}
	return nil
}

// was gives the figures from before a change. Where those are too large to sum, what each sale made is not known,
// so that a change can still put the holding right.
func (h holdingSight) was(l model.ShareLedger) (growth.Figures, error) {
	f, err := h.figures(l)
	if !errors.Is(err, growth.ErrTooLarge) {
		return f, err
	}
	dated, undated, err := growth.Held(l, everyMove)
	f = growth.Figures{Held: dated + undated}
	for _, m := range l.Moves {
		f.Moves = append(f.Moves, growth.Move{ShareMove: m})
	}
	return f, err
}

// edit applies a change to the ledger of the person's own shares and says what comes of it. changed is the move
// being changed or removed, if one is.
func (v *View) edit(ctx context.Context, p model.Person, id, changed string, dry bool,
	apply func(today model.Date, l *model.ShareLedger) error) (model.HoldingChange, error) {
	var none model.HoldingChange
	// All that is read is read first: the store must not be called from inside its own edit.
	h, err := v.holding(ctx, p, id)
	if err != nil {
		return none, err
	}
	if !h.row.Mine {
		return none, model.ErrNotFound
	}
	var was growth.Figures
	var before model.ShareLedger
	var after *model.ShareLedger
	err = v.store.EditLedger(ctx, h.me, id, dry, func(l *model.ShareLedger) error {
		after = l
		// All that can fail is done before the change is saved.
		var err error
		if was, err = h.was(*l); err != nil {
			return err
		}
		before = *l
		before.Moves = slices.Clone(l.Moves)
		if err := apply(h.figured.Today, l); err != nil {
			return err
		}
		// Purchases without end would wrap the count of units.
		all := l.Counted
		for _, m := range l.Moves {
			if m.Kind == model.MoveBuy {
				if all += m.Units; all > model.MaxFigure {
					return growth.ErrTooLarge
				}
			}
		}
		_, err = h.figures(*l)
		return err
	})
	if err != nil {
		return none, err
	}
	// Worked out again, as the new moves have their ids only now.
	now, err := h.figures(*after)
	if err != nil {
		return none, err
	}
	out := model.HoldingChange{
		Own: h.own(*after, now), Was: was.Held, Held: now.Held,
		Added: []string{}, Known: []model.KnownMove{}, InCount: []string{}, ChangedSales: []model.ChangedSale{},
	}
	if before.CountedOn != "" {
		out.CountBefore = &model.TypedCount{Units: before.Counted, Day: before.CountedOn}
	}
	if changed != "" {
		if out.Before, err = h.moveIn(before, changed); err != nil {
			return none, err
		}
	}
	old := map[string]growth.Move{}
	for _, m := range was.Moves {
		old[m.ID] = m
	}
	for _, m := range slices.Backward(now.Moves) {
		o, stored := old[m.ID]
		if !stored {
			out.Added = append(out.Added, m.ID)
		}
		if !stored || m.ID == changed {
			if m.InCount {
				out.InCount = append(out.InCount, m.ID)
			}
			continue
		}
		if m.Kind == model.MoveSell && (m.MadeOn != o.MadeOn || !sameCents(m.Made, o.Made)) {
			out.ChangedSales = append(out.ChangedSales, model.ChangedSale{ID: m.ID, Day: m.Day, Units: m.Units, Was: o.Made, Made: m.Made})
		}
	}
	out.Theirs = h.theirChange(out)
	return out, nil
}

// translation translates the money of one answer, noting an amount too large for the page: the answer then stays in
// the holding's currency whole.
type translation struct {
	conv
	in       model.Currency // the holding's
	tooLarge bool
}

func (t *translation) of(a model.Cents) model.Cents {
	x := t.exact(a)
	t.tooLarge = t.tooLarge || new(big.Rat).Abs(x).Cmp(new(big.Rat).SetInt64(model.MaxFigure)) > 0
	return round(x)
}

func (t *translation) ofKnown(a *model.Cents) *model.Cents {
	if a == nil {
		return nil
	}
	c := t.of(*a)
	return &c
}

// gain is what was grown as it shows: the shown worth less the shown paid, so that the three add up.
func (t *translation) gain(paid, grown *model.Cents) *model.Cents {
	if paid == nil || grown == nil {
		return nil
	}
	c := t.of(*paid+*grown) - t.of(*paid)
	return &c
}

func (t *translation) inAll(m model.ShareMove) model.Cents {
	value, fits := model.ValueOf(m.Units, m.Price, t.in)
	t.tooLarge = t.tooLarge || !fits
	if m.Kind == model.MoveSell {
		return value - m.Fee
	}
	return value + m.Fee
}

func (t *translation) own(of model.OwnShares) model.OwnShares {
	out := of
	out.Paid, out.Worth, out.Grown = t.ofKnown(of.Paid), t.ofKnown(of.Worth), t.gain(of.Paid, of.Grown)
	out.UndatedWorth, out.Made = t.ofKnown(of.UndatedWorth), t.ofKnown(of.Made)
	// Beside what was paid and grown, the undated is what they leave of the shown worth, so that they add up to it.
	if out.UndatedWorth != nil && out.Worth != nil && out.Paid != nil && out.Grown != nil {
		rest := *out.Worth - *out.Paid - *out.Grown
		out.UndatedWorth = &rest
	}
	out.Moves = slices.Clone(of.Moves)
	for i := range out.Moves {
		m := &out.Moves[i]
		all := t.of(t.inAll(m.ShareMove))
		m.Grown = t.gain(m.Paid, m.Grown)
		m.InAll, m.Paid, m.Worth, m.Made = &all, t.ofKnown(m.Paid), t.ofKnown(m.Worth), t.ofKnown(m.Made)
	}
	out.Line = slices.Clone(of.Line)
	for i, p := range out.Line {
		out.Line[i].Worth, out.Line[i].Paid = t.of(p.Worth), t.of(p.Paid)
	}
	return out
}

// periods translates what each period did. One still running ends on what the dated units are worth now, so its
// money is that shown less the shown rest: the difference of two rounded ends, as gain is.
func (t *translation) periods(of []model.SharePeriod, now *model.Cents) []model.SharePeriod {
	out := slices.Clone(of)
	for i := range out {
		if p := &out[i]; p.SoFar && p.Money != nil && now != nil {
			c := t.of(*now) - t.of(*now-*p.Money)
			p.Money = &c
		} else {
			p.Money = t.ofKnown(p.Money)
		}
	}
	return out
}

func (h holdingSight) translation() *translation {
	return &translation{conv: h.theirs, in: h.figured.Currency}
}

func (h holdingSight) theirPage(page model.HoldingPage) *model.TheirPage {
	if !h.theirs.active() {
		return nil
	}
	t := h.translation()
	var now *model.Cents // what the dated units are worth
	if paid, grown := page.Own.Paid, page.Own.Grown; paid != nil && grown != nil {
		worth := *paid + *grown
		now = &worth
	}
	out := &model.TheirPage{
		Currency: t.line.To, Own: t.own(*page.Own), Years: t.periods(page.Years, now), Months: t.periods(page.Months, now),
		Bought: map[string]model.Cents{},
	}
	bought := map[string]model.Cents{}
	for _, m := range page.Own.Moves {
		if m.Kind == model.MoveBuy {
			bought[string(m.Day[:4])] += t.inAll(m.ShareMove)
		}
	}
	for year, sum := range bought {
		out.Bought[year] = t.of(sum)
	}
	if t.tooLarge {
		return nil
	}
	return out
}

func (h holdingSight) theirChange(change model.HoldingChange) *model.TheirChange {
	if !h.theirs.active() {
		return nil
	}
	t := h.translation()
	out := &model.TheirChange{Currency: t.line.To, Own: t.own(change.Own), ChangedSales: slices.Clone(change.ChangedSales)}
	for i := range out.ChangedSales {
		out.ChangedSales[i].Was, out.ChangedSales[i].Made = t.ofKnown(out.ChangedSales[i].Was), t.ofKnown(out.ChangedSales[i].Made)
	}
	var all, paid, worth model.Cents
	paidKnown, worthKnown := true, true
	for _, m := range change.Own.Moves {
		if m.Kind != model.MoveBuy || !slices.Contains(change.Added, m.ID) {
			continue
		}
		all += t.inAll(m.ShareMove)
		if m.Left == 0 {
			continue
		}
		if paidKnown = paidKnown && m.Paid != nil; paidKnown {
			paid += *m.Paid
		}
		if worthKnown = worthKnown && m.Worth != nil; worthKnown {
			worth += *m.Worth
		}
	}
	out.Added.InAll = t.of(all)
	if paidKnown {
		out.Added.Paid = t.ofKnown(&paid)
	}
	if worthKnown {
		out.Added.Worth = t.ofKnown(&worth)
		if paidKnown {
			grown := worth - paid
			out.Added.Grown = t.gain(&paid, &grown)
		}
	}
	if t.tooLarge {
		return nil
	}
	return out
}

// moveIn gives one move of a ledger with its figures, those in money left out where they are too large to sum.
func (h holdingSight) moveIn(l model.ShareLedger, id string) (*model.OwnMove, error) {
	var own model.OwnShares
	f, err := h.figures(l)
	switch {
	case errors.Is(err, growth.ErrTooLarge):
		if own, err = h.unsummed(l, nil); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		own = h.own(l, f)
	}
	i := slices.IndexFunc(own.Moves, func(m model.OwnMove) bool { return m.ID == id })
	if i < 0 {
		return nil, nil
	}
	return &own.Moves[i], nil
}

func sameCents(a, b *model.Cents) bool { return a == b || a != nil && b != nil && *a == *b }
