package model

import (
	"context"
	"time"
)

// Why an account has no worth, besides those of a thing kept by hand.
const (
	WhyCard      = "card"
	WhyLoan      = "loan"
	WhyNoBalance = "no-balance"
	WhyNotRead   = "not-read" // the bank has never been asked for this account, or has not answered yet
)

// Trouble is why the figure of an account may no longer be true.
type Trouble string

const (
	TroubleEnded Trouble = "ended" // the bank's access has ended
	TroubleOld   Trouble = "old"   // read more than a day ago
	// TroubleEntries: the balance was read since the entries, which could not be.
	TroubleEntries Trouble = "entries"
)

// AccountLook is what an account's owner chose for it, given only to those who may see the account.
type AccountLook struct {
	BankName string `json:"bank_name,omitempty"` // the bank's short name, only while the name shown is the owner's
	Icon     string `json:"icon,omitempty"`      // one of AccountIcons; absent for an account the person may not see
}

// AccountRow is an account as the Accounts page shows it to one person.
type AccountRow struct {
	ID   string `json:"id"` // Account.Hash
	Name string `json:"name"`
	AccountLook
	Bank   string `json:"bank"`
	Ending string `json:"ending"` // the number's last four characters, or empty
	// Kind is "current", "savings", "pocket" (the bank gives no number), "card" or "loan".
	Kind     string `json:"kind"`
	Currency string `json:"currency"` // empty for an account in several
	Balance  *Cents `json:"balance"`  // in Currency; null when unknown
	Worth    *Cents `json:"worth"`    // in the list's currency; null when it is in no total
	// Converted is the balance of a card or a loan in the list's currency, in the bank's sign. It is absent when
	// that is Currency, or with no rate to it.
	Converted *Cents `json:"converted,omitzero"`
	// Owes is what is owed on a card or a loan, in the list's currency: 0 or more, and absent when that is not
	// known. Such a row has no Worth. An overdrawn account has a Worth below 0 instead.
	Owes    *Cents     `json:"owes,omitzero"`
	RateDay Date       `json:"rate_day,omitempty"` // the day of the rate the figures here are at, only when it is old
	Why     *string    `json:"why"`                // why there is neither Worth nor Owes
	Counts  bool       `json:"counts"`
	Mine    bool       `json:"mine"`
	Owner   int64      `json:"owner"`            // Person.ID
	Viewers []int64    `json:"viewers,omitzero"` // only when Mine; empty while it counts
	Read    *time.Time `json:"read"`             // when the balance, or else the entries, were last read; the entries' with TroubleEntries
	Trouble *Trouble   `json:"trouble"`
}

// AccountsPage answers GET /api/accounts.
type AccountsPage struct {
	Currency Currency `json:"currency"`
	Banks    Cents    `json:"banks"`
	Kept     Cents    `json:"kept"`
	// Have is Banks and Kept together, Owed what is owed on cards and loans, and Net the one less the other. All
	// three are absent when what is here has no one currency to add in.
	Have     *Cents       `json:"have,omitzero"`
	Owed     *Cents       `json:"owed,omitzero"`
	Net      *Cents       `json:"net,omitzero"`
	Oldest   *time.Time   `json:"oldest"` // the oldest read among the bank balances in Have and Owed
	Prices   string       `json:"prices"` // "on" when prices are looked up, else "off"
	LeftOut  []LeftOut    `json:"left_out"`
	Accounts []AccountRow `json:"accounts"`
	Assets   []AssetRow   `json:"assets"`
}

// AccountPage answers GET /api/accounts/{id}.
type AccountPage struct {
	AccountRow
	WorthIn Currency `json:"worth_in"`        // the currency of Worth
	People  []Face   `json:"people,omitzero"` // everyone, for the ticks; only when Mine
	// GiveTo are those the person may make the owner: the members for the admin, the admin for a member.
	// Only when Mine.
	GiveTo []Face `json:"give_to,omitzero"`
}

// AccountEntry is a line of one account's statement. It is Private when the account does not count.
type AccountEntry struct {
	Purchase
	Signed Cents `json:"signed"` // Amount with its direction: above 0 for money in
	// PlanLine is the name of the line of the asking person's own plan that this row ticks.
	PlanLine string `json:"plan_line,omitempty"`
	// Worth is Amount in the currency of AccountPage.WorthIn, at the rate the budget's pages use for that day.
	// Absent with no rate, and when that is the row's own currency.
	Worth *Cents `json:"worth,omitempty"`
}

// AccountEntries answers GET /api/accounts/{id}/entries: whole days, newest first, unbooked first in a day.
type AccountEntries struct {
	Currency Currency       `json:"currency"` // the account's; for one in several, as a search gives it
	Entries  []AccountEntry `json:"entries"`
	More     bool           `json:"more"` // older days follow; ask with before = the last entry's date
	// Since is the first day of this account the person sees, given whenever a look-back limits it, whether
	// or not anything is older.
	Since Date `json:"since,omitempty"`
	// Months are the sums of the latest months up to that of the last read of the entries, six at most, oldest
	// first: with the newest rows only, and for no account in several currencies. A month that may lack its first
	// days is not among them.
	Months []MonthSum `json:"months,omitzero"`
}

// MonthSum is the money that moved on an account in one month, in its currency. Both are 0 or more.
type MonthSum struct {
	Month string `json:"month"` // YYYY-MM
	In    Cents  `json:"in"`
	Out   Cents  `json:"out"`
}

// AccountsView is what View gives for the Accounts page and one account. An account the person may not see
// and one that does not exist give the same ErrNotFound.
type AccountsView interface {
	Accounts(ctx context.Context, p Person) (AccountsPage, error)
	Account(ctx context.Context, p Person, id string) (AccountPage, error)
	// AccountEntries gives the newest entries older than before, or from the newest when it is empty.
	AccountEntries(ctx context.Context, p Person, id string, before Date) (AccountEntries, error)
}
