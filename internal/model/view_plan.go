package model

import "context"

// PlanView is what View gives for a plan and its month.
type PlanView interface {
	// Plan gives this month of the plan of the person with the id of, or ErrNotFound unless that is who is
	// looking or someone who ticked them.
	Plan(ctx context.Context, p Person, of int64) (PlanMonth, error)
	// PlanPayments gives the payments that can be picked as one due time of the person's own line. ErrNotFound
	// for a line that is not theirs, a *FieldError for a day the line does not fall due on.
	PlanPayments(ctx context.Context, p Person, line string, due Date) ([]PlanPayment, error)
	// LatePlanLines gives the late times of the person's own plan that are worth telling them of today.
	LatePlanLines(ctx context.Context, p Person) ([]LatePlanLine, error)
	// PlanFound gives what the bank says of the person's own line that is about to be changed to l. words are for
	// it to learn, those of the last payment found by its name: empty when it has words or keeps its name and
	// amount. ticks are the times from last month on that the bank ticked off, each with its payment.
	PlanFound(ctx context.Context, p Person, l PlanLine) (words string, ticks []PlanTick, err error)
	// PlanFoundByWords says that the bank's payment ticking off that due time was found by the line's words.
	PlanFoundByWords(ctx context.Context, p Person, line string, due Date) (bool, error)
}

// PlanMonth is a plan's current month. Its sums are in Currency, the looking person's own; a line's amounts are in
// its own, and those ending in Now are the same in Currency, nil without a rate.
type PlanMonth struct {
	Month    string   `json:"month"` // 2006-01
	Today    Date     `json:"today"`
	Currency Currency `json:"currency"`
	Mine     bool     `json:"mine"`
	Owner    int64    `json:"owner"`
	Viewers  []int64  `json:"viewers,omitzero"` // only when Mine
	Shared   []int64  `json:"shared,omitzero"`  // only when Mine: whose plans the person looking is ticked on
	Left     Cents    `json:"left"`             // below 0 when the month comes up short
	In       Cents    `json:"in"`
	Out      Cents    `json:"out"`
	Paid     Cents    `json:"paid"`
	ToPay    Cents    `json:"to_pay"`
	ToArrive Cents    `json:"to_arrive"`
	LeftOut  []string `json:"left_out"`           // the lines with no rate, which are in no sum
	RateDay  Date     `json:"rate_day,omitempty"` // the day of the oldest old rate a figure is at, only with one

	Lines []PlanMonthLine `json:"lines"`
}

// PlanAccount names the account a line is paid through.
type PlanAccount struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PlanMonthLine is a line with what became of it this month.
type PlanMonthLine struct {
	ID       string    `json:"id"`
	Incoming bool      `json:"incoming"`
	Name     string    `json:"name"`
	Section  string    `json:"section"`
	Group    string    `json:"group"`
	Amount   Cents     `json:"amount"`
	Currency string    `json:"currency"`
	Varies   bool      `json:"varies"`
	Every    PlanEvery `json:"every"`
	Weekday  int       `json:"weekday"`
	Monthday int       `json:"monthday"`
	Start    Date      `json:"start"`
	// Account is nil for a line with none and for one whose account the person looking may not see.
	Account      *PlanAccount `json:"account"`
	ByHand       bool         `json:"by_hand"`
	AccountGone  bool         `json:"account_gone"`
	AmountNow    *Cents       `json:"amount_now"`         // Amount in PlanMonth.Currency
	CountsNow    *Cents       `json:"counts_now"`         // in PlanMonth.Currency; nil without a rate
	RateDay      Date         `json:"rate_day,omitempty"` // as PlanMonth.RateDay, for this line's figures
	Status       string       `json:"status"`             // paid, due, late, aside, unknown or other-month
	NotReadSince *Date        `json:"not_read_since"`
	Times        []PlanTime   `json:"times"`
	// LateBefore are times of the month before that are late and still alerted, and the unpaid one of a "just
	// once" line of any past month. A viewer is given only the latter.
	LateBefore []PlanTime `json:"late_before,omitempty"`
	// TickedBefore is the time of a "just once" line of a past month that the maker ticked by hand this month, so
	// that it can be unticked; nil for a viewer.
	TickedBefore *PlanTime `json:"ticked_before,omitempty"`
	// DoneBefore are a repeating line's times of last month that the maker ticked by hand, for as long as a late one
	// would stay, so that they can be unticked; none for a viewer.
	DoneBefore []PlanTime `json:"done_before,omitempty"`
}

// PlanTime is one due time of a line.
type PlanTime struct {
	Due    Date    `json:"due"`
	State  string  `json:"state"` // paid, due, late or unknown
	Day    *Date   `json:"day"`
	Amount *Cents  `json:"amount"` // the real amount once paid
	By     *string `json:"by"`     // bank or hand once paid; hand too when someone said it was not
	Over   *Cents  `json:"over"`
	// Payment is the id of the one that paid it, as PlanPayment.ID; only for the plan's maker.
	Payment string `json:"payment,omitempty"`
	// Part is what smaller payments have paid of it so far, while it is not paid, or all of it once they add up.
	Part *PlanPart `json:"part,omitempty"`
	// AmountNow and OverNow are in PlanMonth.Currency; what was paid in another currency is converted from that.
	AmountNow *Cents `json:"amount_now"`
	OverNow   *Cents `json:"over_now"`
	// Maybe is a payment that may be the one. The time is then due, not late, until the person says, unless the
	// payment is far from the planned amount: that leaves it late. Only for the plan's maker: the name could tell a
	// viewer of an account of the maker's.
	Maybe *PlanMaybe `json:"maybe,omitempty"`
}

// PlanPart is what a due time was paid in more than one payment.
type PlanPart struct {
	Amount    Cents             `json:"amount"`     // in the line's currency
	AmountNow *Cents            `json:"amount_now"` // in PlanMonth.Currency, nil without a rate
	Payments  []PlanPartPayment `json:"payments"`   // the earliest first
}

// PlanPartPayment is one of them.
type PlanPartPayment struct {
	ID  string `json:"id,omitempty"` // as PlanTime.Payment
	Day Date   `json:"day"`
}

// PlanMaybe is the payment a time is asked about.
type PlanMaybe struct {
	ID     string `json:"id"`
	Day    Date   `json:"day"`
	Name   string `json:"name"`
	Amount Cents  `json:"amount"` // above 0 in either direction, in the line's currency
	// AmountNow is Amount in the looking person's currency, nil without a rate.
	AmountNow *Cents `json:"amount_now"`
}

// PlanPayment is a payment that can be picked for a due time.
type PlanPayment struct {
	ID     string `json:"id"`
	Day    Date   `json:"day"`
	Name   string `json:"name"`
	Amount Cents  `json:"amount"` // above 0 in either direction
	// AmountNow is Amount in the looking person's currency, nil without a rate.
	AmountNow *Cents `json:"amount_now"`
	RateDay   Date   `json:"rate_day,omitempty"` // as PlanMonth.RateDay, for AmountNow
	// TicksOff is the name of the other line of the plan that this payment ticks off now, or empty.
	TicksOff string `json:"ticks_off,omitempty"`
	Words    string `json:"-"` // what the line learns when this one is picked
	Account  string `json:"-"` // Account.Hash of the account it is in
	// Holder is the time kept with this payment by a tick, which gives way when the payment is picked for another.
	Holder *PlanTick `json:"-"`
}

// LatePlanLine is one late due time.
type LatePlanLine struct {
	Line, Name string // the line's id and name
	Due        Date
	InMonth    bool // the line is due in a month, not on a day
}
