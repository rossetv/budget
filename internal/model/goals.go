package model

import (
	"errors"
	"time"
)

var (
	ErrNotEnough     = errors.New("that is more than there is")
	ErrPriceSaved    = errors.New("the price is already saved")
	ErrNoRoom        = errors.New("there is no room to save each period")
	ErrNoLeftover    = errors.New("no leftover waits to be put in")
	ErrBought        = errors.New("that goal is already bought")
	ErrPurchaseTaken = errors.New("that purchase belongs to another goal")
	// ErrPurchaseHidden is for a goal whose purchase the person may not see, and so may not change.
	ErrPurchaseHidden = errors.New("the purchase picked for that goal is one you may not see")
	ErrOtherCurrency  = errors.New("that goal is in another currency than the budget")
)

// GoalDetails is what a person says of a goal, and what a change is checked against.
type GoalDetails struct {
	Name     string  `json:"name"`
	Price    Cents   `json:"price"`
	Target   Date    `json:"target"`   // the day it is wanted by; empty for none
	Category int64   `json:"category"` // 0 for none
	Note     string  `json:"note"`
	Owners   []int64 `json:"owners"` // Person.ID
}

// Goal is a thing the household saves up for. What it holds is the sum of its moves.
type Goal struct {
	ID int64 // goals are added with rising ids, which is their order
	GoalDetails
	Currency string // of Price and of its moves and rates; in any other household currency it counts in no figure
	Added    time.Time
	Bought   Date   // empty until bought
	Removed  Date   // empty until removed; a removed goal is shown nowhere
	Purchase string // Entry.ID of the purchase it was bought as, or empty; read only, see GoalLink
	Token    string // the client's, so that a retried add makes no second goal; or empty
}

// MoveKind is why money went into or out of a goal.
type MoveKind string

const (
	MoveSaved    MoveKind = "saved" // taken from a period's budget
	MovePutIn    MoveKind = "put-in"
	MoveLeftover MoveKind = "leftover"
	MoveTakenOut MoveKind = "taken-out"
	MoveReleased MoveKind = "released" // the goal was bought
	MoveReturned MoveKind = "returned" // the goal was removed
)

// GoalMove is one entry in the history of a goal's money. Moves are only ever added.
type GoalMove struct {
	Goal   int64
	Day    Date
	Kind   MoveKind
	Amount Cents // positive into the goal, negative out of it, never 0: with nothing saved there is no move
	Person int64 // 0 for the app itself, and for a person since removed, whose Name stays
	Name   string
	// First and Last are the period saved from, or whose leftover it was; empty otherwise.
	First Date
	Last  Date
	Token string // the client's, so that a retry never counts twice; or empty
}

// GoalRate is what a goal saves each period from a day on. Among rates of one goal and From, the latest
// added wins.
type GoalRate struct {
	Goal   int64
	From   Date
	Amount Cents  // 0 is off or paused
	Resume Cents  // the amount a pause stopped, 0 otherwise
	Every  Length // the period Amount and Resume are for
}

// SettledPeriod is a period whose saving is done with; what was taken is in the moves.
type SettledPeriod struct {
	First Date
	Last  Date
}

// GoalLedger is everything about goals, all of one moment.
type GoalLedger struct {
	Goals   []Goal          // every one, removed too, in the order added
	Moves   []GoalMove      // oldest first
	Rates   []GoalRate      // in the order added
	Settled []SettledPeriod // oldest first
	Zone    string          // goals go by it: the admin's chosen time zone, else their device's last; empty for UTC
	// At is the moment what is due was saved as of, for a change to go by; only GoalStore.ChangeGoals gives it.
	At time.Time
}

// GoalWrites is what a change to goals comes to, saved all or none.
type GoalWrites struct {
	// Add is a new goal, whose ID is ignored; the Moves, Rates and Link with Goal 0 are its own.
	Add *Goal
	// Change holds goals as they must now stand: details, owners, Bought and Removed. The rest stays.
	Change  []Goal
	Moves   []GoalMove
	Rates   []GoalRate
	Settled []SettledPeriod
	Link    *GoalLink
}

// GoalLink ties a goal to the purchase it was bought as, and leaves that purchase out of the figures. One it
// had before counts again, if it was the goal that left it out.
type GoalLink struct {
	Goal     int64
	Purchase string // Entry.ID; empty for none
}
