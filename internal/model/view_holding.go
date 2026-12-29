package model

import (
	"context"
	"encoding/json"
)

// What is known of a holding's price history.
const (
	HistoryNone   = "none" // there is none to be had: no ticker, no price key, or prices in another currency
	HistoryComing = "coming"
	HistoryReady  = "ready"
)

// HoldingPage is one holding of shares as one person may see it. Prices and money are in the holding's currency,
// all but the Worth of Asset, which is in the list's, and what Theirs holds.
type HoldingPage struct {
	Asset   AssetRow      `json:"asset"`
	History string        `json:"history"`
	Closes  []ClosePoint  `json:"closes"` // oldest first
	Jumps   []Date        `json:"jumps"`  // days whose close is over 40% from the one before
	Years   []SharePeriod `json:"years"`
	Months  []SharePeriod `json:"months"`
	Own     *OwnShares    `json:"own"`             // only for the owner
	Theirs  *TheirPage    `json:"theirs,omitzero"` // only for the owner, when the list's currency is another with a rate
}

// TheirPage is the money of a HoldingPage in the list's currency, all at the rate of the Worth of Asset. Each amount
// is translated on its own, and each Grown is the shown worth less the shown Paid. What was typed, the price and the
// fee of a move, stays in the holding's currency.
type TheirPage struct {
	Currency Currency         `json:"currency"`
	Own      OwnShares        `json:"own"`
	Years    []SharePeriod    `json:"years"`
	Months   []SharePeriod    `json:"months"`
	Bought   map[string]Cents `json:"bought"` // what the purchases of each year, such as "2026", cost in all
}

// TheirChange is the money of a HoldingChange, as TheirPage is of a page.
type TheirChange struct {
	Currency     Currency      `json:"currency"`
	Own          OwnShares     `json:"own"`
	ChangedSales []ChangedSale `json:"changed_sales"`
	Added        AddedSum      `json:"added"`
}

// AddedSum is what the purchases a change adds come to: InAll of all of them, the rest of the units still held.
type AddedSum struct {
	InAll Cents  `json:"in_all"`
	Paid  *Cents `json:"paid"`
	Worth *Cents `json:"worth"`
	Grown *Cents `json:"grown"`
}

// ClosePoint is a close, written as [day, price].
type ClosePoint struct {
	Day   Date
	Price Micros
}

func (c ClosePoint) MarshalJSON() ([]byte, error) { return json.Marshal([]any{c.Day, c.Price}) }

// WorthPoint is what the dated units were worth at a close and what was paid for them, written as [day, worth, paid].
type WorthPoint struct {
	Day         Date
	Worth, Paid Cents
}

func (w WorthPoint) MarshalJSON() ([]byte, error) { return json.Marshal([]any{w.Day, w.Worth, w.Paid}) }

// SharePeriod is a stretch of time, from the close before it to its last one.
type SharePeriod struct {
	Key    string `json:"key"` // "last-12", "2026" or "2026-12"
	From   Date   `json:"from"`
	To     Date   `json:"to"`
	SoFar  bool   `json:"so_far"`
	Change *int64 `json:"change"`         // of the price, in hundredths of a percent
	Money  *Cents `json:"money,omitzero"` // what it did for the dated units: only for the owner, when some were held in it
}

// OwnShares is what only the owner of a holding may know of it. A nil figure is one that cannot be known, as none
// of the money can where the sums are too large.
type OwnShares struct {
	Count        *TypedCount  `json:"count"`
	Undated      Units        `json:"undated"`
	Dated        Units        `json:"dated"`
	Paid         *Cents       `json:"paid"`   // for the dated units held, with their share of the fees
	Worth        *Cents       `json:"worth"`  // of all the units held
	Grown        *Cents       `json:"grown"`  // of the dated units held
	Growth       *int64       `json:"growth"` // Grown in hundredths of a percent of Paid
	UndatedWorth *Cents       `json:"undated_worth"`
	Made         *Cents       `json:"made"`        // by sales, on the units whose cost is known
	Provisional  bool         `json:"provisional"` // units with no date remain, so dating them may change figures
	Moves        []OwnMove    `json:"moves"`       // newest first
	Line         []WorthPoint `json:"line"`
	Steps        []PaidPoint  `json:"steps"` // oldest first
	Jumps        []Date       `json:"-"`     // the page's, kept here for the answer to a change
}

// PaidPoint is what had been paid for the units held after a day with a purchase or a sale, written as [day, paid].
type PaidPoint struct {
	Day  Date
	Paid Cents
}

func (p PaidPoint) MarshalJSON() ([]byte, error) { return json.Marshal([]any{p.Day, p.Paid}) }

// TypedCount is the number of units a person typed, and the day it was true.
type TypedCount struct {
	Units Units `json:"units"`
	Day   Date  `json:"day"`
	// Covered says the purchases account for the count, so that it can be dropped; given out, never read.
	Covered bool `json:"covered"`
}

// OwnMove is a purchase or a sale with what has come of it.
type OwnMove struct {
	ShareMove
	// Of a purchase: what is left of it, what was paid for that and how it has grown. Yearly is the compound growth
	// a year, only for one a year old.
	Left   Units  `json:"left"`
	Paid   *Cents `json:"paid"`
	Worth  *Cents `json:"worth"`
	Grown  *Cents `json:"grown"`
	Growth *int64 `json:"growth"`
	Yearly *int64 `json:"yearly"`
	// Of a sale: what it made on the MadeOn units whose cost is known.
	Made   *Cents `json:"made"`
	MadeOn Units  `json:"made_on"`
	// What changed hands, units at the price with the fee on top or taken off: only in a translated answer.
	InAll *Cents `json:"in_all,omitzero"`
}

// HoldingChange is what a change to a holding's purchases, sales or count does, saved or only tried.
type HoldingChange struct {
	Own          OwnShares     `json:"own"`  // after the change
	Was          Units         `json:"was"`  // units held before
	Held         Units         `json:"held"` // units held after
	Added        []string      `json:"added"`
	Known        []KnownMove   `json:"known"`
	InCount      []string      `json:"in_count"`      // of the moves added or changed, those the typed count already has
	ChangedSales []ChangedSale `json:"changed_sales"` // other than the one entered
	Theirs       *TheirChange  `json:"theirs,omitzero"`
	// The move changed or removed, and the typed count, as they were before; nil when there was none.
	Before      *OwnMove    `json:"-"`
	CountBefore *TypedCount `json:"-"`
}

// KnownMove is a row of a request that was not added, as such a move was there already.
type KnownMove struct {
	Row   int      `json:"row"` // counted from 0
	Kind  MoveKind `json:"kind"`
	Day   Date     `json:"day"`
	Units Units    `json:"units"`
}

// ChangedSale is a sale of which a change alters what it made, or the units that is known for.
type ChangedSale struct {
	ID    string `json:"id"`
	Day   Date   `json:"day"`
	Units Units  `json:"units"`
	Was   *Cents `json:"was"`
	Made  *Cents `json:"made"`
}

// HoldingView is what View gives for one holding of shares.
type HoldingView interface {
	// Holding gives the page of shares the person owns or is ticked on; ErrNotFound for anything else.
	Holding(ctx context.Context, p Person, id string) (HoldingPage, error)
	// The changes are the owner's alone, ErrNotFound for anybody else. Each gives a *FieldError, a
	// *growth.ShortSaleError or growth.ErrTooLarge and saves nothing, or does all of it; nothing when dry.
	// A *FieldError of AddMoves names the row, as moves.0.day.
	AddMoves(ctx context.Context, p Person, id string, moves []ShareMove, skipKnown, dry bool) (HoldingChange, error)
	ChangeMove(ctx context.Context, p Person, id, move string, to ShareMove, dry bool) (HoldingChange, error)
	RemoveMove(ctx context.Context, p Person, id, move string, dry bool) (HoldingChange, error)
	SetCount(ctx context.Context, p Person, id string, units Units, day Date, dry bool) (HoldingChange, error)
	ClearCount(ctx context.Context, p Person, id string, dry bool) (HoldingChange, error)
}
