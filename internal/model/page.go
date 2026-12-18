package model

import "time"

// Everything the page receives is always present: null, "" or an empty list means there is none.
// Times carry the installation's own offset. The page shows the clock as written and never converts it.

type PageState string

const (
	StateNew          PageState = "new"          // no account counts: no bank is connected, or none is ticked yet
	StateLoading      PageState = "loading"      // none is in the figures, and one that counts has not been read since it was ticked
	StateLive         PageState = "live"         // with a null Period when every account that counts was read and none gave a balance
	StateDisconnected PageState = "disconnected" // access to an account that counts has ended; any figures are the last known ones
)

// PeriodPage answers GET /api/period and POST /api/refresh.
type PeriodPage struct {
	State    PageState `json:"state"`
	Banks    []string  `json:"banks"`    // of the accounts that count; while new, the one the admin chose, if any
	Accounts []string  `json:"accounts"` // the names of those that count
	Missing  []string  `json:"missing"`  // those of them not in the figures: not read since they were ticked, or read without a balance
	Currency Currency  `json:"currency"` // of every amount here
	Me       int64     `json:"me"`
	People   []Face    `json:"people"` // the admin first
	Today    Date      `json:"today"`
	Freshness
	Due      bool           `json:"due"`      // a bank may be asked now, and its figures are missing or over 15 minutes old
	Access   []BankAccess   `json:"access"`   // the banks to speak of
	Unusable []string       `json:"unusable"` // accounts that count and can no longer be read; only for the admin, who should choose again
	Oldest   int            `json:"oldest"`   // the largest "ago" this person can ask for
	Limited  bool           `json:"limited"`  // the look-back ends the periods here, also where the stored ones end there too, so that nobody learns whether older ones exist
	Period   *PeriodFigures `json:"period"`   // null until an account that counts has been read, even when disconnected
}

// Freshness goes with every answer about money. With several accounts it is of the one read longest ago,
// and of its bank.
type Freshness struct {
	Updated    *time.Time `json:"updated"` // the last successful read
	AgeSeconds int64      `json:"ageSeconds"`
	NextTry    *time.Time `json:"nextTry"` // set only while that bank may not be asked
}

// BankAccess is a bank whose access has ended or ends within 7 days. Everyone is told of one that ended
// with an account that counts behind it, and only the admin of the others.
type BankAccess struct {
	Connection int64  `json:"connection"` // for ConnectRequest
	Bank       string `json:"bank"`
	Ended      bool   `json:"ended"`
	DaysLeft   int    `json:"daysLeft"` // 0 when ended
	Counts     bool   `json:"counts"`   // an account that counts is behind it
}

// Face is what everyone may know about a person.
type Face struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Admin   bool   `json:"admin"`
	Colour  int    `json:"colour"`
	Picture string `json:"picture"` // an address, new whenever the picture changes
}

// PeriodFigures is one period and its money.
type PeriodFigures struct {
	PeriodSum
	Now  *Now  `json:"now"`  // the current period only
	Days []Day `json:"days"` // newest first, only days with purchases
}

type PeriodSum struct {
	Period
	Budget   *Cents `json:"budget"`   // the whole of it; null when there is none
	Spent    Cents  `json:"spent"`    // refunds taken off, so it can be negative
	LeftOver *Cents `json:"leftOver"` // earlier periods with a budget only; negative when more was spent
}

// Now is the state of the balance. BudgetLeft and Extra always add up to Balance.
type Now struct {
	Balance    Cents `json:"balance"` // of all the accounts in the figures
	Booked     bool  `json:"booked"`  // a bank gives only the booked balance
	BudgetLeft Cents `json:"budgetLeft"`
	Extra      Cents `json:"extra"`
	Pace       *Pace `json:"pace"` // null when there is nothing to say, as when disconnected
}

type PaceKind string

// {Next} is Period.Next. A top-up is named only where Period.TopUp is set.
const (
	PaceSpent      PaceKind = "spent"       // Everything is spent. The next top-up is on {Next}
	PaceNewPeriod  PaceKind = "new-period"  // The new week has started; never in a period of one day
	PaceRunsOut    PaceKind = "runs-out"    // At this pace, the money runs out on {RunsOut}, {DaysBefore} days before {Next}'s top-up
	PaceUseExtra   PaceKind = "use-extra"   // At this pace, you'll use about {Amount} of the extra by {Next}
	PaceLeft       PaceKind = "left"        // At this pace, about {Amount} will be left on {Next}
	PaceBudgetGone PaceKind = "budget-gone" // Today's budget is used up; only in a period of one day
)

// Pace says which sentence applies, with its values. Spent and runs-out turn the page orange.
type Pace struct {
	Kind       PaceKind `json:"kind"`
	RunsOut    Date     `json:"runsOut"` // worded "today" or "tomorrow" when it is
	DaysBefore int      `json:"daysBefore"`
	Amount     Cents    `json:"amount"` // shown in whole units
}

type Day struct {
	Date      Date       `json:"date"`
	Total     Cents      `json:"total"`
	Purchases []Purchase `json:"purchases"` // newest first, then those without a time
}

// Purchase carries everything its details sheet shows. Name and BankText are written by strangers.
type Purchase struct {
	ID        string    `json:"id"`        // Entry.ID
	Reference string    `json:"reference"` // shown as the transaction id; empty when the bank gives none
	Date      Date      `json:"date"`      // Entry.Day
	Time      string    `json:"time"`      // 15:04, or empty when the bank gives no time on that date
	Name      string    `json:"name"`
	Amount    Cents     `json:"amount"` // negative for money back
	Pending   bool      `json:"pending"`
	By        int64     `json:"by"` // Person.ID
	Way       Way       `json:"way"`
	Network   string    `json:"network"` // as Card.Network
	Account   string    `json:"account"` // the name of the account it was paid from
	Original  *Original `json:"original"`
	BankText  string    `json:"bankText"` // empty when it says the same as Name
	IBAN      string    `json:"iban"`     // the other side's
}

type Original struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"` // a decimal number, empty when more than one amount fits
}

// PurchaseList is for Claude.
type PurchaseList struct {
	Freshness
	Currency  Currency   `json:"currency"`
	Since     Date       `json:"since"` // the first day this person may see; empty without a limit
	Purchases []Purchase `json:"purchases"`
}

// Profile answers GET /api/profile. A member gets only their own ways and face.
type Profile struct {
	Person PersonDetail `json:"person"`
	People []Face       `json:"people"`
	Ways   []OwnedWay   `json:"ways"`
}

type PersonDetail struct {
	Face
	Email    string   `json:"email"`
	LookBack LookBack `json:"lookBack"`
}

// OwnedWay is a row of "Pays with": the cards seen or given to a member, last used first,
// then direct debits, then bank transfers, then everything else.
type OwnedWay struct {
	Way
	Network  string `json:"network"`  // empty until the card is used
	LastUsed Date   `json:"lastUsed"` // empty until used
	Person   int64  `json:"person"`
}

// Settings answers GET /api/settings.
type Settings struct {
	Budget   BudgetStatus   `json:"budget"`
	Banks    []BankStatus   `json:"banks"` // in the order they were connected
	TimeZone string         `json:"timeZone"`
	People   []PersonDetail `json:"people"`
	Ways     []OwnedWay     `json:"ways"`
}

// BudgetStatus is the budget in use, matched or set by hand. The fields for setting it by hand start from it.
type BudgetStatus struct {
	Currency  Currency          `json:"currency"`
	Matched   bool              `json:"matched"`
	Amount    *Cents            `json:"amount"` // null while none is known
	Rhythm                      // DefaultRhythm while none is known
	Looked    bool              `json:"looked"`    // every account that counts was read, so no transfers means that none was found
	Transfers []RegularTransfer `json:"transfers"` // those that bring the most first
}

// RegularTransfer is a payment that keeps coming into the accounts that count. The one in use stays in the
// list when it no longer comes.
type RegularTransfer struct {
	ID     string `json:"id"` // the same each time it is worked out, and made by internal/rules alone
	Amount Cents  `json:"amount"`
	Rhythm
	From   string `json:"from"`   // in the bank's words, or empty
	Own    bool   `json:"own"`    // from a left-out account of the owner's
	Last   Date   `json:"last"`   // when it last came
	Choice bool   `json:"choice"` // what the app would choose by itself: at most one, and always an own one
	InUse  bool   `json:"inUse"`  // the budget now: at most one, and none while the budget is set by hand
}

type BankStatus struct {
	ID int64 `json:"id"` // Connection.ID
	BankID
	Connected  bool            `json:"connected"`
	AccessEnds Date            `json:"accessEnds"`
	Updated    *time.Time      `json:"updated"`  // of its accounts that count the one read longest ago, or of all when none counts
	Accounts   []AccountChoice `json:"accounts"` // those read through it, so that each account is in one place only
}

type AccountChoice struct {
	ID       string       `json:"id"` // Account.Hash
	Name     string       `json:"name"`
	Kind     AccountKind  `json:"kind"`
	Ending   string       `json:"ending"`   // the number's last four characters, or empty
	Currency string       `json:"currency"` // empty for an account in several, which cannot be ticked
	State    AccountState `json:"state"`    // only an open one can be ticked
	Counts   bool         `json:"counts"`
}

type SetupStep string

const (
	SetupClaim    SetupStep = "claim"    // no admin yet
	SetupAdmin    SetupStep = "admin"    // the admin has no name yet
	SetupPeople   SetupStep = "people"   // no bank chosen yet
	SetupBank     SetupStep = "bank"     // chosen, not approved
	SetupAccounts SetupStep = "accounts" // approved, none counts yet
	SetupBudget   SetupStep = "budget"
	SetupDone     SetupStep = "done" // for good, even when every bank is disconnected later
)

// Setup answers GET /api/setup. The step is worked out from what is stored, so setup can be
// left and picked up again.
type Setup struct {
	Step     SetupStep `json:"step"`
	Bank     BankID    `json:"bank"`     // the one last chosen, or empty
	Settings *Settings `json:"settings"` // null at the claim step, which must give nothing away
}

// BankList answers GET /api/banks.
type BankList struct {
	Countries []string     `json:"countries"`
	Banks     []BankChoice `json:"banks"`
}

type BankChoice struct {
	Name string `json:"name"`
	Days int    `json:"days"` // how long one approval can last
}

// What the page sends.

type ClaimRequest struct {
	Code string `json:"code"`
}

type AdminRequest struct {
	Name     string `json:"name"`
	TimeZone string `json:"timeZone"`
}

type NewPerson struct {
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	LookBack LookBack `json:"lookBack"`
	Last4    string   `json:"last4"` // a card to give them, or empty
}

// PersonChange leaves alone what is missing.
type PersonChange struct {
	Name     *string    `json:"name"`
	Email    *string    `json:"email"`
	LookBack *LookBack  `json:"lookBack"`
	Pays     []WayOwner `json:"pays"` // only the ways that change hands
}

// WayOwner gives a way of paying to a person. A card that was never used can be given too.
type WayOwner struct {
	Way
	Person int64 `json:"person"`
}

// SettingsChange leaves alone what is missing.
type SettingsChange struct {
	TimeZone *string `json:"timeZone"`
}

// AccountsChange holds every account that counts from now on.
type AccountsChange struct {
	Accounts []string `json:"accounts"` // AccountChoice.ID
}

// BudgetChange is the whole of the new budget.
type BudgetChange struct {
	Matched bool   `json:"matched"`
	Pick    string `json:"pick"` // RegularTransfer.ID, or empty to leave the choice to the app
	// Set by hand, and left alone when matched:
	Amount Cents `json:"amount"` // more than zero
	Rhythm
}

// BudgetPreview says what a BudgetChange would do.
type BudgetPreview struct {
	From Date `json:"from"` // the day it counts from; empty when it reaches back over everything
}

// ConnectRequest renews a connection, or connects another bank when Connection is 0. The bank is then needed.
type ConnectRequest struct {
	Connection int64 `json:"connection"` // BankStatus.ID
	BankID
}

type ConnectResponse struct {
	URL string `json:"url"` // where the browser goes next
}

type ProblemCode string

const (
	ProblemBadRequest  ProblemCode = "bad-request"   // 400, with Field when one field is at fault
	ProblemForbidden   ProblemCode = "forbidden"     // 403
	ProblemOutOfReach  ProblemCode = "out-of-reach"  // 403, older than the look-back
	ProblemWrongCode   ProblemCode = "wrong-code"    // 403
	ProblemCodeLocked  ProblemCode = "code-locked"   // 403, until the app is started again
	ProblemNotFound    ProblemCode = "not-found"     // 404
	ProblemSetup       ProblemCode = "setup"         // 409, the site has no admin yet
	ProblemAdminFixed  ProblemCode = "admin-fixed"   // 409, removing the admin or changing their address
	ProblemClaimed     ProblemCode = "claimed"       // 409
	ProblemEmailTaken  ProblemCode = "email-taken"   // 409
	ProblemNoneCounts  ProblemCode = "none-counts"   // 409, no account ticked
	ProblemCurrencies  ProblemCode = "currencies"    // 409, the accounts ticked are not all in one currency
	ProblemUnusable    ProblemCode = "unusable"      // 409, an account ticked anew cannot be read
	ProblemNotPicture  ProblemCode = "not-a-picture" // 415
	ProblemTooLarge    ProblemCode = "too-large"     // 413
	ProblemUnavailable ProblemCode = "unavailable"   // 502, the bank or Enable Banking did not answer
	ProblemInternal    ProblemCode = "internal"      // 500
)

// Problem is the body of every error under /api. The page does the wording. The one exception is the
// 403 without a valid proof or for an address that is nobody's: its body is empty.
type Problem struct {
	Code  ProblemCode `json:"code"`
	Field string      `json:"field"` // the JSON name of the field at fault, or empty
}
