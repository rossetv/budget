package model

import "context"

// Repeat is a payment that comes at the same rhythm in one account, in the shape of a line of a plan.
type Repeat struct {
	// Name is what a line made of it is called.
	Name string `json:"name"`
	// Title is what a list of repeats calls it instead, or empty. Others read a line's name, who may not see the
	// account a title names.
	Title    string `json:"title,omitempty"`
	Incoming bool   `json:"incoming"`
	Amount   Cents  `json:"amount"` // above 0 in either direction, in the currency of the payments
	Currency string `json:"currency"`
	// AmountNow is Amount in the looking person's currency, nil without a rate.
	AmountNow *Cents        `json:"amount_now"`
	RateDay   Date          `json:"rate_day,omitempty"` // as PlanMonth.RateDay, for AmountNow
	Account   RepeatAccount `json:"account"`
	Every     PlanEvery     `json:"every"`    // week or month
	Weekday   int           `json:"weekday"`  // weekly only, 1 is Monday
	Monthday  int           `json:"monthday"` // monthly only, 31 is the last day
	Words     string        `json:"words"`    // the merchant key, which a line keeps to find later payments
	// Own says that the payments move money between two accounts of one person, which only money out is offered for.
	Own bool `json:"own"`
	// Like is the name of the plan's line that may already be this payment, or empty.
	Like string `json:"like,omitempty"`
}

// RepeatAccount is the account the payments of a Repeat are in.
type RepeatAccount struct {
	ID   string `json:"id"` // Account.Hash
	Name string `json:"name"`
}

// RepeatsView is what View gives for the payments that repeat, to plan from.
type RepeatsView interface {
	// Repeats gives those still running in the accounts the person may see that no line of their plan covers,
	// money in first, then the largest first.
	Repeats(ctx context.Context, p Person) ([]Repeat, error)
}
