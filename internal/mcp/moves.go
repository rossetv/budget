package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

// maxMoveRows is the most purchases and sales one call may add.
const maxMoveRows = 500

func moveTools() toolFamily {
	return toolFamily{
		reads:  []string{"get_shares"},
		writes: []string{"add_share_moves", "change_share_move", "remove_share_move", "set_share_count"},
		register: func(t *tools, s *sdk.Server) {
			read(s, "get_shares", "One holding of shares, by its id from list_accounts: what it is worth, and how the price changed by year (\"last-12\" is the last 12 months) and by month. suddenJumps are the days the price moved by more than 40%, as when units are split: no growth and no gain is given across one. Its owner also gets the count they typed with its day, the units with no date, what was paid for the dated units, their growth, what sales made, every purchase and sale with the id the other tools take, and what the holding's money did by year and month. Percentages are signed, so \"-3.0\" is a fall of 3%. A figure that is not there is not known: never take it as 0. The daily prices are not given: the app draws them.", t.shares)
			write(s, "add_share_moves", "Record one or several purchases and sales of a holding of shares (its id from list_accounts), up to 500 in one call. A row of the same kind, day and units as one already there is skipped, and the answer says which were added and which were there; addEqual adds those too, and is only for when the person confirms it is another purchase or sale: it adds every row sent, so send only the rows they confirmed. All the others are saved, or none. A price may be left out: as in the app's form, the row then has the latest closing price known on or before its day filled in (or, for shares whose price is typed, that price, if typed by then), and the answer says for each such row the price and its day. That is not what was paid or received, so tell the person, and give their own price when they have it. A row with no price known by its day is refused. Money is in the holding's currency, and numbers are decimal strings. With preview nothing is saved: preview first when you are not sure, such as when the rows were read from a document or the person may have typed the count already.", false, t.addMoves)
			write(s, "change_share_move", "Change one purchase or sale, by the holding's id and the move's id from get_shares: give only what changes. It is refused if any sale would be left without the units it sold. With preview nothing is saved: preview first when you are not sure.", false, t.changeMove)
			write(s, "remove_share_move", "Remove one purchase or sale, by the holding's id and the move's id from get_shares. It is refused if any sale would be left without the units it sold. The answer says what it was, so that add_share_moves can put it back, with addEqual if another of the same kind, day and units is still there. With preview nothing is saved: preview first when you are not sure.", true, t.removeMove)
			write(s, "set_share_count", "Set or correct how many units of a holding there were in all at the end of a day: give units, day or both, or clear to drop the count. A day left out keeps the day the count already has, not today, so to say how many there are now, send today as the day. Purchases and sales up to that day explain the count and are not added to it; units they do not cover have no date. Later ones add to it or take from it. This and the purchases and sales are the only ways to change the units of a holding that has any. With preview nothing is saved: preview first when you are not sure.", false, t.setCount)
		},
	}
}

type countSeen struct {
	Units string     `json:"units"`
	Day   model.Date `json:"day"`
}

// sharesOwn is what only the owner of a holding is told. A figure left out is not known.
type sharesOwn struct {
	Count            *countSeen   `json:"count,omitempty"`
	UnitsWithoutDate string       `json:"unitsWithoutDate"`
	WorthWithoutDate *money       `json:"worthWithoutDate,omitempty"`
	DatedUnits       string       `json:"datedUnits"`
	Paid             *money       `json:"paid,omitempty"`  // for the dated units held, with their share of the fees
	Worth            *money       `json:"worth,omitempty"` // of all the units held
	Grown            *money       `json:"grown,omitempty"`
	GrowthPercent    string       `json:"growthPercent,omitempty"`
	MadeBySales      *money       `json:"madeBySales,omitempty"`
	Provisional      bool         `json:"provisional"`
	Why              string       `json:"why,omitempty"`
	SuddenJumps      []model.Date `json:"suddenJumps,omitempty"`
}

type moveSeen struct {
	ID    string         `json:"id,omitempty"`
	Kind  model.MoveKind `json:"kind"`
	Day   model.Date     `json:"day"`
	Units string         `json:"units"`
	Price money          `json:"price"` // of one unit
	Fee   money          `json:"fee"`
	// Of a purchase.
	Left          string `json:"unitsLeft,omitempty"`
	Paid          *money `json:"paidForLeft,omitempty"`
	Worth         *money `json:"worthOfLeft,omitempty"`
	Grown         *money `json:"grown,omitempty"`
	GrowthPercent string `json:"growthPercent,omitempty"`
	GrowthAYear   string `json:"growthAYearPercent,omitempty"`
	// Of a sale.
	Made   *money `json:"made,omitempty"`
	MadeOn string `json:"madeKnownForUnits,omitempty"`
}

type periodSeen struct {
	Key           string     `json:"key"`
	From          model.Date `json:"from"`
	To            model.Date `json:"to"`
	SoFar         bool       `json:"soFar,omitempty"`
	ChangePercent string     `json:"priceChangePercent,omitempty"`
	Money         *money     `json:"money,omitempty"` // what it did for the dated units, only for the owner
}

type sharesAnswer struct {
	Holding     *thing       `json:"holding"`
	History     string       `json:"priceHistory"`
	SuddenJumps []model.Date `json:"suddenJumps,omitempty"`
	Years       []periodSeen `json:"years"`
	Months      []periodSeen `json:"months"`
	Own         *sharesOwn   `json:"own,omitempty"`
	Moves       []moveSeen   `json:"moves,omitzero"` // newest first, only for the owner
}

func percent(h *int64) string {
	if h == nil {
		return ""
	}
	s := fixed(*h, 2, 1)
	if *h > 0 {
		s = "+" + s
	}
	return s
}

func sum(c *model.Cents, cur model.Currency) *money {
	if c == nil {
		return nil
	}
	m := amount(*c, cur)
	return &m
}

func unitsOf(u model.Units) string { return fixed(int64(u), 8, 0) }

func countOf(c *model.TypedCount) *countSeen {
	if c == nil {
		return nil
	}
	return &countSeen{Units: unitsOf(c.Units), Day: c.Day}
}

func ownOf(o model.OwnShares, cur model.Currency) *sharesOwn {
	out := &sharesOwn{
		Count: countOf(o.Count), UnitsWithoutDate: unitsOf(o.Undated), DatedUnits: unitsOf(o.Dated),
		Worth: sum(o.Worth, cur), MadeBySales: sum(o.Made, cur), Provisional: o.Provisional, SuddenJumps: o.Jumps,
	}
	// With no dated units, nothing paid and nothing grown would read as figures.
	if o.Dated > 0 {
		out.Paid, out.Grown, out.GrowthPercent = sum(o.Paid, cur), sum(o.Grown, cur), percent(o.Growth)
	}
	if o.Undated > 0 {
		out.WorthWithoutDate = sum(o.UndatedWorth, cur)
	}
	partly := slices.ContainsFunc(o.Moves, func(m model.OwnMove) bool { return m.Kind == model.MoveSell && m.MadeOn < m.Units })
	switch {
	case o.Provisional:
		out.Why = "Some units have no date, so what sales made and the money by year and month come from the purchases entered so far; dating those units can change them."
	case partly:
		out.Why = "The purchases do not cover every sale in full, so what sales made is known only from those entered so far; entering earlier ones can change it."
	}
	return out
}

func unitPrice(p model.Micros, cur model.Currency) money {
	return money{Amount: fixed(int64(p), 6, cur.Decimals), Currency: cur.Code}
}

func moveOf(m model.OwnMove, cur model.Currency) moveSeen {
	out := moveSeen{
		ID: m.ID, Kind: m.Kind, Day: m.Day, Units: unitsOf(m.Units),
		Price: unitPrice(m.Price, cur), Fee: amount(m.Fee, cur),
	}
	if m.Kind == model.MoveSell {
		out.Made = sum(m.Made, cur)
		// Where the sums are too large, the units are counted but what they made is not.
		if m.Made != nil || m.MadeOn == 0 {
			out.MadeOn = unitsOf(m.MadeOn)
		}
		return out
	}
	out.Left = unitsOf(m.Left)
	if m.Left > 0 {
		out.Paid, out.Worth, out.Grown = sum(m.Paid, cur), sum(m.Worth, cur), sum(m.Grown, cur)
		out.GrowthPercent, out.GrowthAYear = percent(m.Growth), percent(m.Yearly)
	}
	return out
}

func periodsSeen(of []model.SharePeriod, cur model.Currency) []periodSeen {
	out := []periodSeen{}
	for _, p := range of {
		out = append(out, periodSeen{Key: p.Key, From: p.From, To: p.To, SoFar: p.SoFar, ChangePercent: percent(p.Change), Money: sum(p.Money, cur)})
	}
	return out
}

func (t *tools) shares(ctx context.Context, in assetID) (any, string, error) {
	page, err := t.view.Holding(ctx, t.me, in.ID)
	if err != nil {
		return nil, "", err
	}
	_, holding, err := t.kept(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	cur := model.CurrencyOf(page.Asset.Currency)
	out := sharesAnswer{Holding: holding, History: page.History, SuddenJumps: page.Jumps,
		Years: periodsSeen(page.Years, cur), Months: periodsSeen(page.Months, cur)}
	said := "Held: " + holding.Units + " units."
	switch page.History {
	case model.HistoryNone:
		said += " There is no price history for it, so no change by year or month."
	case model.HistoryComing:
		said += " Its price history is not here yet."
	}
	if len(page.Jumps) > 0 {
		said += " The price jumped by more than 40% on the days in suddenJumps, as when units are split, so no growth and no gain is given across those days."
	}
	if o := page.Own; o != nil {
		out.Own, out.Moves = ownOf(*o, cur), []moveSeen{}
		// Told once, above.
		out.Own.SuddenJumps = nil
		for _, m := range o.Moves {
			out.Moves = append(out.Moves, moveOf(m, cur))
		}
		if out.Own.Why != "" {
			said += " " + out.Own.Why
		}
		if o.Paid == nil {
			said += " The sums are too large to add up."
		}
	}
	return out, said, nil
}

type moveRow struct {
	Kind  string  `json:"kind" jsonschema:"buy or sell"`
	Day   string  `json:"day" jsonschema:"YYYY-MM-DD, not after today"`
	Units string  `json:"units" jsonschema:"how many, such as \"12\" or \"0.5\""`
	Price *string `json:"price,omitempty" jsonschema:"the price of one, in the holding's currency; left out, the latest price known by that day is filled in"`
	Fee   *string `json:"fee,omitempty" jsonschema:"what the purchase or sale cost besides; none when left out"`
}

// setMove puts the numbers that are given into m.
func setMove(m *model.ShareMove, units, price, fee *string, cur model.Currency) error {
	u, err := cents("units", units, 8)
	if err != nil {
		return err
	}
	p, err := cents("price", price, 6)
	if err != nil {
		return err
	}
	f, err := cents("fee", fee, cur.Decimals)
	if err != nil {
		return err
	}
	if u != nil {
		m.Units = model.Units(*u)
	}
	if p != nil {
		m.Price = model.Micros(*p)
	}
	if f != nil {
		m.Fee = *f
	}
	return nil
}

func rowError(i int, field, message string) error {
	return badInput{fmt.Sprintf("moves.%d.%s", i, field), fmt.Sprintf("Row %d: %s", i+1, message)}
}

type addMovesIn struct {
	ID      string    `json:"id" jsonschema:"the holding's id from list_accounts"`
	Moves   []moveRow `json:"moves" jsonschema:"the purchases and sales, at most 500"`
	Preview bool      `json:"preview,omitempty" jsonschema:"true to see what it would do and save nothing"`
	// AddEqual is off unless asked, so that sending the same rows twice adds them once.
	AddEqual bool `json:"addEqual,omitempty" jsonschema:"true to add rows even when one of the same kind, day and units is there already: only when the person confirms it is another purchase or sale, and send only the rows they confirmed, since it adds every row sent"`
}

// movesChanged is the answer to every change of a holding's purchases, sales or count.
type movesChanged struct {
	Preview     bool   `json:"preview"` // true when nothing was saved
	UnitsBefore string `json:"unitsBefore"`
	UnitsAfter  string `json:"unitsAfter"`

	Added          []addedMove `json:"added,omitempty"`
	AlreadyThere   []knownRow  `json:"alreadyThere,omitempty"`
	MoveBefore     *moveSeen   `json:"moveBefore,omitempty"`
	MoveAfter      *moveSeen   `json:"moveAfter,omitempty"`
	Removed        *moveSeen   `json:"removed,omitempty"`
	CountBefore    *countSeen  `json:"countBefore,omitempty"`
	CoveredByCount []movePlain `json:"coveredByCount,omitempty"` // added or changed, and already in the typed count
	ChangedSales   []saleSeen  `json:"changedSales,omitempty"`   // other sales whose result changes
	Holding        *sharesOwn  `json:"holding"`                  // as it is after
}

// addedMove and knownRow are short, as a call may hold hundreds: get_shares gives the figures.
type addedMove struct {
	Row   int            `json:"row"` // counted from 1
	ID    string         `json:"id,omitempty"`
	Kind  model.MoveKind `json:"kind"`
	Day   model.Date     `json:"day"`
	Units string         `json:"units"`
	// Of a row sent with no price.
	FilledPrice    *money     `json:"filledPrice,omitempty"`
	FilledPriceDay model.Date `json:"filledPriceDay,omitempty"`
}

type knownRow struct {
	Row   int            `json:"row"` // counted from 1
	Kind  model.MoveKind `json:"kind"`
	Day   model.Date     `json:"day"`
	Units string         `json:"units"`
}

type movePlain struct {
	Kind  model.MoveKind `json:"kind"`
	Day   model.Date     `json:"day"`
	Units string         `json:"units"`
}

type saleSeen struct {
	ID         string     `json:"id"`
	Day        model.Date `json:"day"`
	Units      string     `json:"units"`
	MadeBefore *money     `json:"madeBefore,omitempty"` // left out when not known
	MadeAfter  *money     `json:"madeAfter,omitempty"`
}

// knownPrice is the last price known on or before a day, as the app's form fills it in: a later one would make up
// what was paid.
func knownPrice(page model.HoldingPage, day model.Date) (known model.ClosePoint, ok bool) {
	for _, c := range page.Closes {
		if c.Day <= day {
			known, ok = c, true
		}
	}
	a := page.Asset
	if a.Price != nil && a.PriceDay != "" && a.PriceDay <= day && a.PriceDay > known.Day {
		known, ok = model.ClosePoint{Day: a.PriceDay, Price: *a.Price}, true
	}
	return known, ok
}

// changed words what a change did, or would do.
func changed(c model.HoldingChange, preview bool, cur model.Currency) (movesChanged, string) {
	out := movesChanged{Preview: preview, UnitsBefore: unitsOf(c.Was), UnitsAfter: unitsOf(c.Held), Holding: ownOf(c.Own, cur)}
	said := "Saved."
	if preview {
		said = "A preview: nothing was saved."
	}
	said += " Units held: " + out.UnitsBefore + " before, " + out.UnitsAfter + " after."
	for _, id := range c.InCount {
		if i := slices.IndexFunc(c.Own.Moves, func(m model.OwnMove) bool { return m.ID == id }); i >= 0 {
			m := c.Own.Moves[i]
			out.CoveredByCount = append(out.CoveredByCount, movePlain{m.Kind, m.Day, unitsOf(m.Units)})
		}
	}
	if len(out.CoveredByCount) > 0 {
		said += " Those in coveredByCount are up to the day of the typed count, which already has them."
	}
	for _, s := range c.ChangedSales {
		out.ChangedSales = append(out.ChangedSales, saleSeen{s.ID, s.Day, unitsOf(s.Units), sum(s.Was, cur), sum(s.Made, cur)})
	}
	if len(out.ChangedSales) > 0 {
		said += " It changes what " + plural(len(out.ChangedSales), "sale") + " made: see changedSales."
	}
	return out, said
}

func (t *tools) addMoves(ctx context.Context, in addMovesIn) (any, string, error) {
	if len(in.Moves) > maxMoveRows {
		return nil, "", tooMany{fmt.Sprintf("Give at most %d purchases and sales in one call.", maxMoveRows)}
	}
	row, _, err := t.own(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	cur := model.CurrencyOf(row.Currency)
	var page model.HoldingPage
	if slices.ContainsFunc(in.Moves, func(r moveRow) bool { return r.Price == nil }) {
		if page, err = t.view.Holding(ctx, t.me, in.ID); err != nil {
			return nil, "", err
		}
	}
	filled := map[int]model.Date{} // by row, the day of the price filled in
	moves := make([]model.ShareMove, len(in.Moves))
	for i, r := range in.Moves {
		moves[i] = model.ShareMove{Kind: model.MoveKind(r.Kind), Day: model.Date(r.Day)}
		var bad badInput
		if err := setMove(&moves[i], &r.Units, r.Price, r.Fee, cur); errors.As(err, &bad) {
			return nil, "", rowError(i, bad.field, bad.message)
		}
		// A day that is none is left for AddMoves to refuse as such.
		if _, err := model.ParseDate(r.Day); r.Price != nil || err != nil {
			continue
		}
		known, ok := knownPrice(page, moves[i].Day)
		if !ok {
			why := "the price of one is needed: none is known on or before " + r.Day + "."
			if page.History == model.HistoryComing {
				why += " Older prices are not here yet."
			}
			return nil, "", rowError(i, "price", why)
		}
		moves[i].Price, filled[i] = known.Price, known.Day
	}
	c, err := t.view.AddMoves(ctx, t.me, in.ID, moves, !in.AddEqual, in.Preview)
	if err != nil {
		return nil, "", err
	}
	out, said := changed(c, in.Preview, cur)
	added := slices.Clone(c.Added)
	var filledIn []string
	for i, m := range moves {
		if k := slices.IndexFunc(c.Known, func(k model.KnownMove) bool { return k.Row == i }); k >= 0 {
			out.AlreadyThere = append(out.AlreadyThere, knownRow{i + 1, m.Kind, m.Day, unitsOf(m.Units)})
			continue
		}
		for _, entered := range c.Own.Moves {
			j := slices.Index(added, entered.ID)
			as := entered.ShareMove
			as.ID = ""
			if j < 0 || as != m {
				continue
			}
			added = slices.Delete(added, j, j+1)
			one := addedMove{Row: i + 1, ID: entered.ID, Kind: m.Kind, Day: m.Day, Units: unitsOf(m.Units)}
			// A preview's ids name nothing that is kept.
			if in.Preview {
				one.ID = ""
			}
			if day, ok := filled[i]; ok {
				price := unitPrice(m.Price, cur)
				one.FilledPrice, one.FilledPriceDay = &price, day
				what := "the closing price of "
				if page.Asset.Typed {
					what = "the price typed for the holding on "
				}
				filledIn = append(filledIn, fmt.Sprintf("row %d, %s %s, %s%s", i+1, price.Amount, price.Currency, what, day))
			}
			out.Added = append(out.Added, one)
			break
		}
	}
	verb := "added"
	if in.Preview {
		verb = "to add"
	}
	said += fmt.Sprintf(" %d %s.", len(out.Added), verb)
	if len(filledIn) > 0 {
		said += " No price was given for these, so one was filled in, which is not what was paid or received: " + strings.Join(filledIn, "; ") + "."
	}
	if len(out.AlreadyThere) > 0 {
		var there []string
		for _, k := range out.AlreadyThere {
			there = append(there, fmt.Sprintf("row %d, %s units on %s", k.Row, k.Units, k.Day))
		}
		said += " Already there, so left alone: " + strings.Join(there, "; ") + "."
	}
	return out, said, nil
}

type changeMoveIn struct {
	ID      string  `json:"id" jsonschema:"the holding's id from list_accounts"`
	Move    string  `json:"move" jsonschema:"the purchase's or sale's id from get_shares"`
	Kind    *string `json:"kind,omitempty" jsonschema:"buy or sell"`
	Day     *string `json:"day,omitempty" jsonschema:"YYYY-MM-DD, not after today"`
	Units   *string `json:"units,omitempty" jsonschema:"how many"`
	Price   *string `json:"price,omitempty" jsonschema:"the price of one"`
	Fee     *string `json:"fee,omitempty" jsonschema:"what it cost besides"`
	Preview bool    `json:"preview,omitempty" jsonschema:"true to see what it would do and save nothing"`
}

func (t *tools) changeMove(ctx context.Context, in changeMoveIn) (any, string, error) {
	row, _, err := t.own(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	cur := model.CurrencyOf(row.Currency)
	c, err := t.view.PatchMove(ctx, t.me, in.ID, in.Move, func(m *model.ShareMove) error {
		if in.Kind != nil {
			m.Kind = model.MoveKind(*in.Kind)
		}
		if in.Day != nil {
			m.Day = model.Date(*in.Day)
		}
		return setMove(m, in.Units, in.Price, in.Fee, cur)
	}, in.Preview)
	if err != nil {
		return nil, "", err
	}
	out, said := changed(c, in.Preview, cur)
	was := moveOf(*c.Before, cur)
	out.MoveBefore = &was
	if i := slices.IndexFunc(c.Own.Moves, func(m model.OwnMove) bool { return m.ID == in.Move }); i >= 0 {
		now := moveOf(c.Own.Moves[i], cur)
		out.MoveAfter = &now
	}
	return out, said, nil
}

type removeMoveIn struct {
	ID      string `json:"id" jsonschema:"the holding's id from list_accounts"`
	Move    string `json:"move" jsonschema:"the purchase's or sale's id from get_shares"`
	Preview bool   `json:"preview,omitempty" jsonschema:"true to see what it would do and save nothing"`
}

func (t *tools) removeMove(ctx context.Context, in removeMoveIn) (any, string, error) {
	row, _, err := t.own(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	cur := model.CurrencyOf(row.Currency)
	c, err := t.view.RemoveMove(ctx, t.me, in.ID, in.Move, in.Preview)
	if err != nil {
		return nil, "", err
	}
	out, said := changed(c, in.Preview, cur)
	was := moveOf(*c.Before, cur)
	out.Removed = &was
	return out, said, nil
}

type countIn struct {
	ID      string  `json:"id" jsonschema:"the holding's id from list_accounts"`
	Units   *string `json:"units,omitempty" jsonschema:"how many there were in all, 0 or more"`
	Day     *string `json:"day,omitempty" jsonschema:"YYYY-MM-DD, the day that was true, not after today; left out, the count keeps its own day"`
	Clear   bool    `json:"clear,omitempty" jsonschema:"true to drop the count, so that only the purchases and sales say what is held"`
	Preview bool    `json:"preview,omitempty" jsonschema:"true to see what it would do and save nothing"`
}

func (t *tools) setCount(ctx context.Context, in countIn) (any, string, error) {
	if in.Clear && (in.Units != nil || in.Day != nil) {
		return nil, "", badInput{"clear", "clear drops the count: give it alone, or units and day without it."}
	}
	if !in.Clear && in.Units == nil && in.Day == nil {
		return nil, "", badInput{"units", "give units, day or both, or clear."}
	}
	row, _, err := t.own(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	var c model.HoldingChange
	if in.Clear {
		c, err = t.view.ClearCount(ctx, t.me, in.ID, in.Preview)
	} else {
		c, err = t.view.PatchCount(ctx, t.me, in.ID, func(count *model.TypedCount) error {
			// An empty day means that there is no count.
			if count.Day == "" && in.Units == nil {
				return badInput{"units", "there is no count yet: give units and day."}
			}
			if count.Day == "" && in.Day == nil {
				return badInput{"day", "there is no count yet: give units and day."}
			}
			u, err := cents("units", in.Units, 8)
			if err != nil {
				return err
			}
			if u != nil {
				count.Units = model.Units(*u)
			}
			if in.Day != nil {
				count.Day = model.Date(*in.Day)
			}
			return nil
		}, in.Preview)
	}
	if err != nil {
		return nil, "", err
	}
	out, said := changed(c, in.Preview, model.CurrencyOf(row.Currency))
	out.CountBefore = countOf(c.CountBefore)
	return out, said, nil
}
