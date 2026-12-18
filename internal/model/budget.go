package model

// Length is how long one period of a budget is.
type Length string

const (
	Daily   Length = "day"
	Weekly  Length = "week"
	Monthly Length = "month"
)

// Rhythm says which days a period starts on.
type Rhythm struct {
	Every Length `json:"every"`
	Day   int    `json:"day"` // 1 for Monday to 7 for Sunday, or 1 to 31 in a month, whose last day stands for one it lacks; 0 for a day
}

// DefaultRhythm is used until a budget is known.
var DefaultRhythm = Rhythm{Every: Weekly, Day: 1}

// Period is what one budget covers.
type Period struct {
	Ago   int    `json:"ago"` // 0 is the current one
	First Date   `json:"first"`
	Last  Date   `json:"last"`
	Next  Date   `json:"next"`  // the first day of the period after it
	Every Length `json:"every"` // the last one before a change of budget can be shorter than this
	TopUp bool   `json:"topUp"` // matched with a transfer, so the words may speak of the next one
}

// Budget is how the admin wants the budget known from the day after the last KeptPeriod on. While there
// is none, it reaches back over everything stored.
type Budget struct {
	Matched bool   // worked out from a regular transfer, and then only Pick says more
	Pick    string // RegularTransfer.ID of the one the admin picked; empty leaves the choice to the app
	// Set by hand:
	Amount   Cents
	Currency string
	Rhythm
}

// KeptPeriod is an earlier period whose budget no longer depends on what is stored.
type KeptPeriod struct {
	First    Date
	Last     Date
	Rhythm          // what it was cut by
	Budget   *Cents // nil when none was known or came
	Currency string // of Budget, which counts only while the accounts are in it
	Matched  bool
}

// Move is an entry or a trace recognised as one side of an own transfer.
type Move struct {
	Account string
	Key     string
	Other   string // Account.Hash of the other side, empty when it was known only by name or number
}

// Kept is what must outlast the entries it was worked out from.
type Kept struct {
	Moves   []Move
	Periods []KeptPeriod // oldest first, without gaps
}

// Ledger is everything the figures are worked out from, all of one moment.
type Ledger struct {
	Installation Installation
	Connections  []Connection
	Accounts     []Account
	Entries      []Entry // of the accounts in the figures, see Account.InFigures
	Traces       []Trace // of every other account, its booked entries from when it counted included
	Budget       Budget
	Kept         Kept
}
