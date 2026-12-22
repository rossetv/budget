// Package planner works out when the lines of a plan fall due. It has no store and no clock.
package planner

import "github.com/rossetv/budget/internal/model"

// Line is one thing a plan expects to come in or go out.
type Line struct {
	ID       string
	Incoming bool
	Name     string
	Amount   model.Cents // the planned amount, never negative
	Currency string
	Varies   bool

	Every    model.PlanEvery
	Weekday  int        // Weekly: 1 is Monday
	Monthday int        // Monthly: 31 is the last day
	Start    model.Date // TwoWeeks, FourWeeks: a day it falls due; the rest but Weekly and Monthly: the first of a month

	Account string // the account's stable id
	ByHand  bool
	Words   string // the bank's own words for it
	Created model.Date
	Changed model.Date // last changed in when it falls due or where it is looked for; empty if never
}
