package model

// Cadence is how often a regular payment comes.
type Cadence string

const (
	CadenceWeekly  Cadence = "weekly"
	CadenceMonthly Cadence = "monthly"
)

// RegularFlag says what changed about a regular payment.
type RegularFlag string

const (
	RegularNone    RegularFlag = "none"
	RegularUp      RegularFlag = "up"      // costs more than before
	RegularDown    RegularFlag = "down"    // costs less than before
	RegularStopped RegularFlag = "stopped" // not seen when expected
)

// RegularPayment is a payment that comes at the same rhythm, found in the counted spending.
type RegularPayment struct {
	Stream      string      `json:"stream"` // stable across price changes
	Name        string      `json:"name"`
	Cadence     Cadence     `json:"cadence"`
	Day         int         `json:"day"` // weekday 0 (Sunday) to 6 for weekly, day of the month for monthly
	DirectDebit bool        `json:"directDebit"`
	Amount      Cents       `json:"amount"` // the usual one, in the shown currency
	Next        Date        `json:"next"`   // expected next; empty once stopped
	Flag        RegularFlag `json:"flag"`
	Previous    *Cents      `json:"previous"` // the amount before a price change; null otherwise
	LastSeen    Date        `json:"lastSeen"`
	LeftOut     bool        `json:"leftOut"`
	// FlagDay is the day of the payment that raised the flag: the first one at the new price, or the last one seen
	// for a stopped payment. It is not hidden by a look-back and is not sent, so that it only keys alerts.
	FlagDay Date `json:"-"`
}

// RegularPage answers GET /api/regular.
type RegularPage struct {
	Currency  Currency         `json:"currency"`
	Coming    []RegularPayment `json:"coming"` // still to come this period
	ComingSum Cents            `json:"comingSum"`
	Later     []RegularPayment `json:"later"`
	LaterSum  Cents            `json:"laterSum"`
	Stopped   []RegularPayment `json:"stopped"` // flagged stopped; a member also has one last paid before their look-back, with no date or amount
	Free      *Cents           `json:"free"`    // left of the budget and the Extra, less what is still to come; below 0 when short; null with no balance
	Left      *Cents           `json:"left"`    // left of the budget before what is still to come; null with no budget
	Last      Date             `json:"last"`    // the period's last day
}
