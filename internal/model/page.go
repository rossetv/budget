package model

import "time"

// Everything the page receives is always present: null, "" or an empty list means there is none.
// Times carry the installation's own offset. The page shows the clock as written and never converts it.

type PageState string

const (
	StateNew          PageState = "new"     // the bank was never connected, or no account is chosen
	StateLoading      PageState = "loading" // connected, the shown account not read yet
	StateLive         PageState = "live"
	StateDisconnected PageState = "disconnected" // access has ended; any figures are the last known ones
)

// WeekPage answers GET /api/week and POST /api/refresh.
type WeekPage struct {
	State   PageState `json:"state"`
	Bank    string    `json:"bank"`    // empty until one is chosen
	Account string    `json:"account"` // the shown account's name
	Me      int64     `json:"me"`
	People  []Face    `json:"people"` // the admin first
	Today   Date      `json:"today"`
	Freshness
	AccessDaysLeft *int  `json:"accessDaysLeft"` // only for the admin, and only in the last 7 days
	Oldest         int   `json:"oldest"`         // the largest "ago" this person can ask for
	Limited        bool  `json:"limited"`        // older weeks are stored, and the look-back hides them
	Week           *Week `json:"week"`           // null until the shown account has been read, even when disconnected
}

// Freshness goes with every answer about money.
type Freshness struct {
	Updated    *time.Time `json:"updated"` // the last successful read
	AgeSeconds int64      `json:"ageSeconds"`
	NextTry    *time.Time `json:"nextTry"` // set only while the bank may not be asked
}

// Face is what everyone may know about a person.
type Face struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Admin   bool   `json:"admin"`
	Colour  int    `json:"colour"`
	Picture string `json:"picture"` // an address, new whenever the picture changes
}

type Week struct {
	Ago       int    `json:"ago"` // 0 is this week
	Start     Date   `json:"start"`
	End       Date   `json:"end"`       // the last day
	NextTopUp Date   `json:"nextTopUp"` // the day after End
	TopUp     *Cents `json:"topUp"`     // the week's whole budget; null without a top-up
	Spent     Cents  `json:"spent"`     // refunds taken off, so it can be negative
	Now       *Now   `json:"now"`       // this week only
	LeftOver  *Cents `json:"leftOver"`  // earlier weeks with a top-up only; negative when more was spent
	Days      []Day  `json:"days"`      // newest first, only days with purchases
}

// Now is the state of the balance. BudgetLeft and Extra always add up to Balance.
type Now struct {
	Balance    Cents `json:"balance"`
	BudgetLeft Cents `json:"budgetLeft"`
	Extra      Cents `json:"extra"`
	Pace       *Pace `json:"pace"` // null when disconnected
}

type PaceKind string

const (
	PaceSpent    PaceKind = "spent"     // Everything is spent. The next top-up is on {NextTopUp}
	PaceNewWeek  PaceKind = "new-week"  // The new week has started
	PaceRunsOut  PaceKind = "runs-out"  // At this pace, the money runs out on {RunsOut}, {DaysBefore} days before {NextTopUp}'s top-up
	PaceUseExtra PaceKind = "use-extra" // At this pace, you'll use about {Amount} of the extra by {NextTopUp}
	PaceLeft     PaceKind = "left"      // At this pace, about {Amount} will be left on {NextTopUp}
)

// Pace says which sentence applies, with its values. Spent and runs-out turn the page orange.
type Pace struct {
	Kind       PaceKind `json:"kind"`
	RunsOut    Date     `json:"runsOut"` // worded "today" or "tomorrow" when it is
	DaysBefore int      `json:"daysBefore"`
	Amount     Cents    `json:"amount"` // shown without cents
}

type Day struct {
	Date      Date       `json:"date"`
	Total     Cents      `json:"total"`
	Purchases []Purchase `json:"purchases"` // newest first, then those without a time
}

// Purchase carries everything its details sheet shows. Name and BankText are written by strangers.
type Purchase struct {
	ID       string    `json:"id"`   // the bank's reference, shown as the transaction id; empty for some pending ones, which have no time either
	Date     Date      `json:"date"` // Entry.BookingDate, which also decides the week
	Time     string    `json:"time"` // 15:04, or empty when the bank gives no time on that date
	Name     string    `json:"name"`
	Amount   Cents     `json:"amount"` // negative for money back
	Pending  bool      `json:"pending"`
	By       int64     `json:"by"` // Person.ID
	Way      Way       `json:"way"`
	Network  string    `json:"network"` // as Card.Network
	Original *Original `json:"original"`
	BankText string    `json:"bankText"` // empty when it says the same as Name
	IBAN     string    `json:"iban"`     // the other side's
}

type Original struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"` // a decimal number, empty when more than one amount fits
}

// PurchaseList is for Claude.
type PurchaseList struct {
	Freshness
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
// then direct debits, then bank transfers.
type OwnedWay struct {
	Way
	Network  string `json:"network"`  // empty until the card is used
	LastUsed Date   `json:"lastUsed"` // empty until used
	Person   int64  `json:"person"`
}

// Settings answers GET /api/settings.
type Settings struct {
	Bank     BankStatus      `json:"bank"`
	Accounts []AccountChoice `json:"accounts"`
	TimeZone string          `json:"timeZone"`
	People   []PersonDetail  `json:"people"`
	Ways     []OwnedWay      `json:"ways"`
}

type BankStatus struct {
	BankID
	Connected  bool       `json:"connected"`
	AccessEnds Date       `json:"accessEnds"` // empty before the first approval
	Updated    *time.Time `json:"updated"`
}

type AccountChoice struct {
	ID       string `json:"id"` // Account.Hash
	Name     string `json:"name"`
	Ending   string `json:"ending"`   // the IBAN's last four characters, or empty
	Currency string `json:"currency"` // only EUR can be chosen
	Shown    bool   `json:"shown"`
}

type SetupStep string

const (
	SetupClaim   SetupStep = "claim"   // no admin yet
	SetupAdmin   SetupStep = "admin"   // the admin has no name yet
	SetupPeople  SetupStep = "people"  // no bank chosen yet
	SetupBank    SetupStep = "bank"    // chosen, not approved
	SetupAccount SetupStep = "account" // approved, no account shown yet
	SetupDone    SetupStep = "done"
)

// Setup answers GET /api/setup. The step is worked out from what is stored, so setup can be
// left and picked up again.
type Setup struct {
	Step     SetupStep `json:"step"`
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
	Account  *string `json:"account"` // AccountChoice.ID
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
	ProblemBankFixed   ProblemCode = "bank-fixed"    // 409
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
