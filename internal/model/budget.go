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
	// NextEvery and NextTopUp are the rhythm and kind of the budget that covers the day after this period
	// (Next), which can be another budget than this one's: another length, matched or not. For the last
	// budget it is its own. NextEvery is empty only when no budget covers that day.
	NextEvery Length `json:"nextEvery"`
	NextTopUp bool   `json:"nextTopUp"`
}

// Budget is how the admin wants the budget known, for the days of one BudgetItem.
type Budget struct {
	Matched bool   // worked out from a regular transfer, and then only Pick says more
	Pick    string // RegularTransfer.ID of the one the admin picked; empty leaves the choice to the app
	// Set by hand:
	Amount   Cents
	Currency string
	Rhythm
}

// BudgetItem is one budget of the list the admin keeps. It holds from First until the day before the next
// one's First, or without an end for the last. The list is ordered by First, the one with none first, and no
// two share a First. Each rhythm is stored whole: a monthly one on the 31st stays on the 31st.
type BudgetItem struct {
	First Date // empty: from the beginning
	Budget
}

// BudgetOp is what a BudgetEdit does.
type BudgetOp string

const (
	BudgetOpAdd    BudgetOp = "add"
	BudgetOpChange BudgetOp = "change"
	BudgetOpRemove BudgetOp = "remove"
)

// BudgetEdit is one change to the list. Was names the budget a change or a removal is about by its First,
// empty for the one from the beginning. Input is not used by a removal, and Was not by an addition.
type BudgetEdit struct {
	Op    BudgetOp
	Was   Date
	Input BudgetInput
}

// Span is a run of days, both ends included. From is empty from the beginning, To without an end.
type Span struct {
	From Date `json:"from"`
	To   Date `json:"to"`
}

// BudgetPlan is what a BudgetEdit comes to: the whole new list, and the whole list of frozen periods as it
// must be after the change, oldest first. Periods the change drops or shortens are not in it as they were;
// gaps are allowed.
type BudgetPlan struct {
	Budgets []BudgetItem
	Periods []KeptPeriod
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
	Periods []KeptPeriod // oldest first; there may be gaps, where a change of budget forgot some
}

// Ledger is everything the figures are worked out from, all of one moment.
type Ledger struct {
	Installation Installation
	Connections  []Connection
	Accounts     []Account
	Entries      []Entry // of the accounts in the figures, see Account.InFigures
	Traces       []Trace // of every other account, its booked entries from when it counted included
	Budgets      []BudgetItem
	Kept         Kept
	Categories   []Category // every category there is, in the order they were made
	Merchants    []Merchant // the merchants a person has renamed or given a default category
	// Exclusions holds a person's choice for an entry, by account and key: true left it out, false put it
	// in. An entry not in it follows the app's default.
	Exclusions map[[2]string]bool
}
