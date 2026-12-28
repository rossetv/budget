package model

import (
	"context"
	"time"
)

// Everything the page receives is always present: null, "" or an empty list means there is none.
// Instants are sent in UTC and shown in the person's time zone; Date fields are calendar days with no zone.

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
	Unticked bool      `json:"unticked"` // new only because no account is ticked yet: a bank is connected
	Banks    []string  `json:"banks"`    // of the accounts that count; while new, the connected banks
	Accounts []string  `json:"accounts"` // the names of those that count
	Missing  []string  `json:"missing"`  // those of them not in the figures: not read since they were ticked, or read without a balance
	Currency Currency  `json:"currency"` // of every amount here, as Shown gives it
	Me       int64     `json:"me"`
	People   []Face    `json:"people"` // the admin first
	Today    Date      `json:"today"`
	TimeZone string    `json:"timeZone"` // the zone Today and the page's clocks are in
	Freshness
	Due      bool         `json:"due"`      // a bank may be asked now, and its figures are missing or over 15 minutes old
	Access   []BankAccess `json:"access"`   // the banks to speak of
	Unusable []string     `json:"unusable"` // accounts that count and can no longer be read; only for the admin, who should choose again
	Oldest   int          `json:"oldest"`   // the largest "ago" this person can ask for
	Limited  bool         `json:"limited"`  // the look-back or the tracking start ends the periods here, also where the stored ones end there too, so that nobody learns whether older ones exist
	// TrackFrom is the day tracking starts, empty when everything is shown. Oldest stops at the period holding it.
	TrackFrom Date `json:"trackFrom"`
	// Rate is null while amounts are in the account's currency with nothing to translate: no currency chosen, or
	// the one chosen is the account's. Otherwise it says at what rate they are translated, or why they are not.
	Rate *RateLine `json:"rate"`
	// Categories are every category there is, in the order they were made, for the pickers of the page.
	Categories []Category     `json:"categories"`
	Period     *PeriodFigures `json:"period"` // null until an account that counts has been read, even when disconnected
	// InAccount holds the same figures in the account's currency. It is set by View.PeriodBoth, for Claude, and
	// only when the amounts above are translated; it is null in the page's own answer.
	InAccount *PeriodFigures `json:"inAccount"`
	// Coach is there for the current period only, and never for Claude.
	Coach *Coach `json:"coach,omitempty"`
}

// RateWhy is why amounts stay in the account's currency although another was chosen.
type RateWhy string

const RateNone RateWhy = "none" // no rate for this pair is known at all

// RateLine says how the amounts were translated: 1 unit of From is Rate units of To. The page then shows
// Currency as To. A Cents counts the smallest unit of its own Currency, 10^-Decimals of the unit, so a
// translated amount is round(a * Rate * 10^To.Decimals / 10^From.Decimals) for the account's amount a, half
// away from zero. A total is translated once. In the rows by category, place, person, shop and the like, what
// rounding leaves over goes into the largest, so that they add up to it; a single purchase's amount is its own, so a
// day or a sheet can differ from the sum of its purchases by the last digits. Tenge are whole tenge (Decimals 0), yen whole yen. The original
// amount of a purchase, Original, keeps the bank's own currency and decimals. With no rate, Why is set, Rate is 0, and the amounts are in From.
type RateLine struct {
	From Currency `json:"from"` // the account's
	To   Currency `json:"to"`   // the one this person chose, shown with Shown's decimals
	Rate float64  `json:"rate"`
	Day  Date     `json:"day"` // the day the rate is from, set only when that is over 3 days before the day it stands for; empty otherwise
	Why  RateWhy  `json:"why"`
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
	// StillToCome is the regular payments expected before the period ends; omitted when there are none.
	StillToCome *StillToCome `json:"stillToCome,omitempty"`
}

// StillToCome is the sum of the regular payments not yet paid this period.
type StillToCome struct {
	Amount Cents `json:"amount"`
	By     Date  `json:"by"` // the period's last day
	Count  int   `json:"count"`
}

type PeriodSum struct {
	Period
	Budget   *Cents `json:"budget"`   // the whole of it less Saving; null when there is none
	Spent    Cents  `json:"spent"`    // refunds taken off, so it can be negative
	LeftOver *Cents `json:"leftOver"` // earlier periods with a budget only; negative when more was spent
	// Saving is what goals took from this period's budget, more than the whole of it where that was lowered or
	// removed since.
	Saving Cents `json:"saving,omitempty"`
}

// Now is the state of the balance. BudgetLeft, Extra, Saved and Pending always add up to Balance.
type Now struct {
	Balance    Cents `json:"balance"` // of all the accounts in the figures
	Booked     bool  `json:"booked"`  // a bank gives only the booked balance
	BudgetLeft Cents `json:"budgetLeft"`
	Extra      Cents `json:"extra"`
	Pace       *Pace `json:"pace"` // null when there is nothing to say, as when disconnected
	// Expected is set only in the current period of a matched budget whose top-up has not arrived.
	Expected *Expected `json:"expected,omitempty"`
	// Saved is the money marked for goals.
	Saved Cents `json:"saved,omitempty"`
	// Pending is spending still pending at the banks that give only a booked balance, which has not yet taken it
	// off: it is in Balance and not to spend.
	Pending Cents `json:"pending,omitempty"`
	// NextBudget is what can be spent of the next period's budget, only while goals make it differ from this one's.
	NextBudget *Cents `json:"nextBudget,omitempty"`
	// GoalsWaiting says that a leftover or a goal Extra could pay for waits. It depends on who is looking.
	GoalsWaiting bool `json:"goalsWaiting,omitempty"`
}

// Expected is the top-up the budget waits for.
type Expected struct {
	Amount Cents  `json:"amount"`
	On     string `json:"on"` // YYYY-MM-DD, the day it was due
	Late   bool   `json:"late"`
}

type PaceKind string

// {Next} is Period.Next and {Last} is Period.Last. A top-up is named only where Period.TopUp is set.
const (
	PaceSpent      PaceKind = "spent"       // Everything is spent. The next top-up is on {Next}
	PaceNewPeriod  PaceKind = "new-period"  // The new week has started; never in a period of one day
	PaceRunsOut    PaceKind = "runs-out"    // At this pace, the money runs out on {RunsOut}, {DaysBefore} days before {Next}'s top-up
	PaceUseExtra   PaceKind = "use-extra"   // At this pace, you'll use about {Amount} of the extra by {Last}
	PaceLeft       PaceKind = "left"        // At this pace, about {Amount} will be left on {Last}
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
	Time      string    `json:"time"`      // 15:04 in the person's time zone, or empty when the bank gives no time on that date
	Name      string    `json:"name"`      // the merchant's custom name when one is set, else MoveName, else Merchant
	Merchant  string    `json:"merchant"`  // the merchant's own name, as the bank gave it
	Amount    Cents     `json:"amount"`    // negative for a refund
	Paid      *Cents    `json:"paid"`      // what the account was charged, in RateLine.From; null unless Amount is translated
	Rate      *RateLine `json:"rate"`      // in a PurchaseList only: the rate of the period this purchase falls in; null in a page, which has its own
	Pending   bool      `json:"pending"`
	By        int64     `json:"by"` // Person.ID
	Way       Way       `json:"way"`
	Network   string    `json:"network"` // as Card.Network
	Account   string    `json:"account"` // the name of the account it was paid from
	// AccountIcon is that account's drawing, one of AccountIcons; absent for the card.
	AccountIcon string    `json:"accountIcon,omitempty"`
	AccountHash string    `json:"-"` // Account.Hash, for matching
	Original    *Original `json:"original"`
	BankText    string    `json:"bankText"` // empty when it says the same as the shop's own name
	IBAN        string    `json:"iban"`     // the other side's
	// Category and CategoryID are the category it shows: its own, else the one remembered for its merchant.
	// Both empty and 0 when it has none.
	Category   string `json:"category"`
	CategoryID int64  `json:"categoryId"`
	// CategorySet says who set the category shown: "person", "claude", "rule", "frozen" (pinned for the
	// merchant), "shop" (remembered for the merchant or payer) or "none". A top-up with no own row reads
	// "none" even when the allowance category shows, and an own row reads its setter even when its
	// category does not fit the flow (and so shows none).
	CategorySet string     `json:"categorySet"`
	Note        string     `json:"note"`     // the household's line about it; empty when none
	Receipts    []Receipt  `json:"receipts"` // oldest first
	Kind        Kind       `json:"kind,omitempty"`
	As          Flow       `json:"as"`
	Excluded    bool       `json:"excluded"`
	ExcludedBy  ExcludedBy `json:"excludedBy,omitempty"`
	Locked      Locked     `json:"locked,omitempty"`
	TopUp       bool       `json:"topUp,omitempty"`
	// Private says that the account does not count, so only this purchase can be changed; AccountID names it then.
	Private   bool   `json:"private,omitempty"`
	AccountID string `json:"accountId,omitempty"`
	// Theirs says of a move between accounts that neither side is known to be the person's own.
	Theirs bool `json:"theirs,omitempty"`
	// Currency is that of Amount where it is not the answer's, for want of a rate.
	Currency *Currency `json:"currency,omitempty"`
	// MoveName is Name where that is a move's other account, "To <account>" or "From <account>".
	MoveName string `json:"moveName,omitempty"`
}

type Original struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"` // a decimal number, empty when no amount can be named
	// Approximate is set when several amounts fit the bank's figures and Amount is the roundest of them.
	Approximate bool `json:"approximate,omitempty"`
}

// PurchaseList is for Claude.
type PurchaseList struct {
	Freshness
	Currency  Currency   `json:"currency"`
	Since     Date       `json:"since"`     // the first day this person may see, the later of their look-back and the tracking start; empty without a limit
	TrackFrom Date       `json:"trackFrom"` // the tracking start, empty when there is none, so that Claude can say when tracking began
	Purchases []Purchase `json:"purchases"`
}

// Profile answers GET /api/profile. A member gets only their own ways and face.
type Profile struct {
	Person          PersonDetail `json:"person"`
	People          []Face       `json:"people"`
	Ways            []OwnedWay   `json:"ways"`
	AccountCurrency Currency     `json:"accountCurrency"` // empty code while no account counts
	// Rate is the rate of today for this person's own currency, or why there is none; null while they have not chosen one.
	Rate       *RateLine  `json:"rate"`
	Categories []Category `json:"categories"`
}

type PersonDetail struct {
	Face
	Email    string   `json:"email"`
	LookBack LookBack `json:"lookBack"`
	Currency string   `json:"currency"` // the code they chose from OwnCurrencies or the account's own; empty until they choose
	TimeZone string   `json:"timeZone"` // the IANA zone they chose; empty follows the device
	// Keeps says they have a plan or something kept by hand, which removing them deletes. Setup alone says it.
	Keeps bool `json:"keeps,omitempty"`
}

// OwnedWay is a row of "Pays with": the cards seen or given to a member, last used first,
// then direct debits, then bank transfers, then everything else.
//
// Only what was used since the tracking start counts here. A way used before it and never since is not in
// the list at all, and Settings.OlderWays has it. A way never used, as a card given by its digits, is in
// it with LastUsed empty.
type OwnedWay struct {
	Way
	Network  string   `json:"network"`  // empty until the card is used
	LastUsed Date     `json:"lastUsed"` // empty until used
	LastShop string   `json:"lastShop"` // the name of the purchase of LastUsed, as Purchase.Name; empty until used
	Shops    []string `json:"shops"`    // each name it was used at since the start, once, newest use first, at most 50; for searching
	Person   int64    `json:"person"`
}

// OlderWay is a card used only before the tracking start, so that the digits of one typed in can say whose it is.
type OlderWay struct {
	Last4   string `json:"last4"`
	Name    string `json:"name,omitempty"` // as Way.Name
	Network string `json:"network"`        // empty when not known
	Person  int64  `json:"person"`         // who has it: the admin when it was given to nobody
}

// Settings answers GET /api/settings.
type Settings struct {
	Budget BudgetStatus   `json:"budget"`
	Banks  []BankStatus   `json:"banks"` // in the order they were connected
	People []PersonDetail `json:"people"`
	Ways   []OwnedWay     `json:"ways"`
	// OlderWays are the cards, ticked for anybody or not, left out of Ways because nobody used them since the
	// tracking start; their count is its length. It is empty without a start.
	OlderWays []OlderWay `json:"olderWays"`
	// TrackFrom is the day tracking starts, empty when everything is shown.
	TrackFrom Date `json:"trackFrom"`
	// Budgets are the budgets over time; Budget above describes the one in use, with the transfers to choose from.
	Budgets    BudgetList `json:"budgets"`
	Categories []Category `json:"categories"`
	// Rate is as Profile.Rate, for the budgets, whose amounts stay in the account's currency. Setup has none.
	Rate *RateLine `json:"rate"`
}

// BudgetPhase says where a budget stands against today.
type BudgetPhase string

const (
	BudgetLater   BudgetPhase = "later"   // its first day has not come
	BudgetNow     BudgetPhase = "now"     // it holds today
	BudgetEarlier BudgetPhase = "earlier" // the next one has begun
)

// BudgetEntry is a row of the list of budgets. A run of frozen periods that are alike shows as one.
type BudgetEntry struct {
	First    Date        `json:"first"` // empty for "from the beginning"; also what names it in the routes
	Last     Date        `json:"last"`  // the day before the next one begins; empty while it runs on
	Phase    BudgetPhase `json:"phase"`
	Matched  bool        `json:"matched"`
	Pick     string      `json:"pick"`   // RegularTransfer.ID, as stored: empty for one set by hand, and for a matched one that leaves the choice to the app; "gone" for an old frozen budget whose transfer is lost
	Amount   *Cents      `json:"amount"` // set by hand: the amount; matched: the latest transfer it follows by its last day or today, null when there is none
	Source   string      `json:"source"` // matched: RegularTransfer.From of that transfer; otherwise empty
	Account  string      `json:"-"`      // RegularTransfer.Account of that transfer
	Currency Currency    `json:"currency"`
	Rhythm
	Periods int `json:"periods"` // how many periods it has covered so far, cut short ones included; 0 for a later one
	// Translated is Amount in the reader's currency at Rate, the rate of the first period the budget was used
	// in, since today's would move the past. Both are null but for an earlier budget that can be translated:
	// the current and later ones go at Settings.Rate.
	Translated *Cents    `json:"translated"`
	Rate       *RateLine `json:"rate"`
}

// BudgetList is every budget, newest first, with the two the Settings row names. Both are null when none is.
// Next is the one that begins soonest after today.
type BudgetList struct {
	Entries []BudgetEntry `json:"entries"`
	Current *BudgetEntry  `json:"current"`
	Next    *BudgetEntry  `json:"next"`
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
	From   string `json:"from"`   // the bank's words, or the owner's name for Account to who may see it; or empty
	Own    bool   `json:"own"`    // from a left-out account of the owner's
	Last   Date   `json:"last"`   // when it last came
	Choice bool   `json:"choice"` // what the app would choose by itself: at most one, and always an own one
	InUse  bool   `json:"inUse"`  // the budget now: at most one, and none while the budget is set by hand

	// Account is the Account.Hash of the account From names, "" when it is not one of the person's own.
	Account string `json:"-"`
}

type BankStatus struct {
	ID int64 `json:"id"` // Connection.ID
	BankID
	Connected  bool            `json:"connected"`
	AccessEnds Date            `json:"accessEnds"`
	Updated    *time.Time      `json:"updated"`  // of its accounts that count the one read longest ago, or of all when none counts
	Accounts   []AccountChoice `json:"accounts"` // those read through it, so that each account is in one place only
	// Gone are others' accounts that do not count and a renewal left out: not listed, though disconnecting deletes them.
	Gone []GoneAccount `json:"gone"`
}

type GoneAccount struct {
	Name  string `json:"name"`
	Owner int64  `json:"owner"` // Person.ID
}

type AccountChoice struct {
	ID   string `json:"id"` // Account.Hash
	Name string `json:"name"`
	AccountLook
	Kind     AccountKind  `json:"kind"`
	Ending   string       `json:"ending"`   // the number's last four characters, or empty
	Currency string       `json:"currency"` // empty for an account in several, which cannot be ticked
	State    AccountState `json:"state"`    // only an open one can be ticked
	Counts   bool         `json:"counts"`
	// Owner is the Person.ID of an account that is not the admin's, of which only the id, name and Counts are given besides,
	// and the AccountLook where the admin may see it.
	Owner int64 `json:"owner,omitempty"`
}

type SetupStep string

const (
	SetupClaim    SetupStep = "claim"    // no admin yet
	SetupAdmin    SetupStep = "admin"    // the admin has no name yet
	SetupPeople   SetupStep = "people"   // no bank chosen yet
	SetupBank     SetupStep = "bank"     // chosen, not approved
	SetupAccounts SetupStep = "accounts" // approved, none counts yet
	SetupTracking SetupStep = "tracking" // an account counts and Installation.TrackingAsked is not set
	SetupBudget   SetupStep = "budget"
	SetupDone     SetupStep = "done" // for good, even when every bank is disconnected later
)

// Setup answers GET /api/setup. The step is worked out from what is stored, so setup can be
// left and picked up again.
type Setup struct {
	Step     SetupStep `json:"step"`
	Bank     BankID    `json:"bank"`     // the one last chosen, or empty
	Settings *Settings `json:"settings"` // null at the claim step, which must give nothing away
	Today    Date      `json:"today"`    // in the admin's time zone
	Earliest Date      `json:"earliest"` // the oldest day any entry read so far has; empty until one is read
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
	Name string `json:"name"`
}

type NewPerson struct {
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	LookBack LookBack `json:"lookBack"`
	Last4    string   `json:"last4"` // a card to give them, or empty
	Move     bool     `json:"move"`  // take Last4 from the member who holds it
}

// PersonChange leaves alone what is missing.
type PersonChange struct {
	Name     *string    `json:"name"`
	Email    *string    `json:"email"`
	LookBack *LookBack  `json:"lookBack"`
	Currency *string    `json:"currency"` // "" goes back to the account's currency; a member may change only their own
	TimeZone *string    `json:"timeZone"` // "" follows the device's time zone; a member may change only their own
	Pays     []WayOwner `json:"pays"`     // only the ways that change hands
	Move     bool       `json:"move"`     // take the cards in Pays from the members who hold them
}

// WayOwner gives a way of paying to a person. A card that was never used can be given too.
type WayOwner struct {
	Way
	Person int64 `json:"person"`
}

// AccountsChange holds every account that counts from now on.
type AccountsChange struct {
	Accounts []string `json:"accounts"` // AccountChoice.ID
	// Confirm are those of Accounts, the admin's own, that the admin was asked about and said yes to sharing.
	Confirm []string `json:"confirm"`
	// Was is every account that counted when the page was drawn.
	Was []string `json:"was"`
	TransferAnswer
}

// TransferAnswer goes with a change of the accounts that count, which can take from the budget the transfer it
// follows. Unless Agreed, such a change is refused with ProblemLosesTransfer.
type TransferAnswer struct {
	Agreed bool `json:"agreed"` // the person was told, and said yes
	Check  bool `json:"check"`  // only to know whether it would be refused so: a TransferCheck, and nothing is saved
}

// TransferCheck says whether the change takes from the budget the transfer it follows.
type TransferCheck struct {
	Loses bool `json:"loses"`
}

// ProblemLosesTransfer is a 409.
const ProblemLosesTransfer ProblemCode = "loses-transfer"

// CountView is the part of the view that knows what a choice of accounts does to the budget.
type CountView interface {
	// LosesTransfer says whether the budget, or a later one, could no longer follow its transfer if these
	// accounts, by Account.Hash, were those that count. It is the admin's; the caller checks that.
	LosesTransfer(ctx context.Context, counting []string) (bool, error)
}

// BudgetInput is a budget as the admin gives it, to add or to put in place of another.
type BudgetInput struct {
	First   Date   `json:"first"` // empty for "from the beginning"; a past, present or future day otherwise
	Matched bool   `json:"matched"`
	Pick    string `json:"pick"` // RegularTransfer.ID, or empty to leave the choice to the app
	// Set by hand, and left alone when matched:
	Amount Cents `json:"amount"` // more than zero
	// Every is always given. Day is taken from First when there is one (the weekday, or the day of the month,
	// 31 staying 31), and ignored; with no First it is the weekday or the day of the month the periods begin on.
	Rhythm
}

// TrackingChange is the new tracking start.
type TrackingChange struct {
	From Date `json:"from"` // empty goes back to tracking everything; never after today
}

// TrackingPreview says what a TrackingChange would do.
type TrackingPreview struct {
	Hidden int `json:"hidden"` // the purchases dated before From, whatever the start is now; the balance does not change
}

// CategoryInput adds a category or puts it in the place of one.
type CategoryInput struct {
	Name string `json:"name"`
	Icon string `json:"icon"` // one of CategoryIcons
}

// MerchantRename sets the name shown for a merchant, or goes back to the bank's own with an empty Name.
type MerchantRename struct {
	Merchant string `json:"merchant"` // the merchant's own name, as Purchase.Merchant
	Name     string `json:"name"`     // empty for the bank's own
	// Was is the custom name the page showed, empty for the bank's own; left out, nothing is compared.
	Was *string `json:"was"`
}

// PurchaseCategoryChange chooses a purchase's category: 0 is uncategorised, a Category.ID chooses one. The
// merchant's later purchases take the same.
type PurchaseCategoryChange struct {
	CategoryID *int64 `json:"categoryId"` // required
	Was        *int64 `json:"was"`        // Purchase.CategoryID as the page showed it; left out, nothing is compared
}

// BudgetOutlook says what a BudgetInput would do. For one that is not valid it is not given: the error is.
type BudgetOutlook struct {
	Rhythm        // the days periods of it begin on; for a matched one, those of its transfer
	Before  Date  `json:"before"`  // the day the budget before it ends, the day before its first; empty when none comes before
	Until   Date  `json:"until"`   // the day it ends, the day before the next one's first; empty while it runs on
	Opens   Date  `json:"opens"`   // matched, with a first day that is not one of its transfer's: the first day of its first full period, after a short one; otherwise empty
	Changes int   `json:"changes"` // how many periods already made it would change
	Span    *Span `json:"span"`    // the days of those periods, both ends included; null when Changes is 0
	// Hidden is how many of Changes are before the tracking start, and so not shown.
	Hidden int `json:"hidden"`
	// Length is the length of the periods that change: empty when they are of more than one.
	Length Length `json:"length"`
	// Goals is what goals would take of the budget, nil when they would take nothing.
	Goals *GoalsTake `json:"-"`
}

// GoalsTake is what goals would take from the first period they save from, which may begin today or wait for its transfer: Saving of its Budget,
// of which only the rest can be spent.
type GoalsTake struct {
	First, Last    Date
	Budget, Saving Cents
}

// BudgetBeginning is the word that stands for an empty first day in the address of a budget.
const BudgetBeginning = "beginning"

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
	ProblemBadRequest   ProblemCode = "bad-request"   // 400, with Field when one field is at fault
	ProblemForbidden    ProblemCode = "forbidden"     // 403
	ProblemOutOfReach   ProblemCode = "out-of-reach"  // 403, older than the look-back
	ProblemWrongCode    ProblemCode = "wrong-code"    // 403
	ProblemCodeLocked   ProblemCode = "code-locked"   // 403, until the app is started again
	ProblemNotFound     ProblemCode = "not-found"     // 404
	ProblemSetup        ProblemCode = "setup"         // 409, the site has no admin yet
	ProblemAdminFixed   ProblemCode = "admin-fixed"   // 409, removing the admin or changing their address
	ProblemClaimed      ProblemCode = "claimed"       // 409
	ProblemEmailTaken   ProblemCode = "email-taken"   // 409
	ProblemCardTaken    ProblemCode = "card-taken"    // 409, a CardTakenProblem
	ProblemNoneCounts   ProblemCode = "none-counts"   // 409, no account ticked
	ProblemCurrencies   ProblemCode = "currencies"    // 409, the accounts ticked are not all in one currency
	ProblemUnusable     ProblemCode = "unusable"      // 409, an account ticked anew cannot be read
	ProblemFuture       ProblemCode = "future"        // 400 with Field "from": a tracking start after today
	ProblemSameDay      ProblemCode = "same-day"      // 409 with Field "first": another budget begins on that day
	ProblemOnlyBudget   ProblemCode = "only-budget"   // 409, the only budget cannot be removed
	ProblemNameTaken    ProblemCode = "name-taken"    // 409, another category has that name
	ProblemUnitsFixed   ProblemCode = "units-fixed"   // 409, units typed over purchases or sales
	ProblemTickerFixed  ProblemCode = "ticker-fixed"  // 409, another ticker or currency under purchases or sales
	ProblemShortSale    ProblemCode = "short-sale"    // 409, a ShortSaleProblem
	ProblemNotPicture   ProblemCode = "not-a-picture" // 415
	ProblemReceiptsFull ProblemCode = "receipts-full" // 409
	ProblemTooLarge     ProblemCode = "too-large"     // 413, or 400 where a holding's figures are too large to sum
	ProblemUnavailable  ProblemCode = "unavailable"   // 502, the bank or Enable Banking did not answer
	ProblemInternal     ProblemCode = "internal"      // 500
)

// Problem is the body of every error under /api. The page does the wording. The one exception is the
// 403 without a valid proof or for an address that is nobody's: its body is empty.
type Problem struct {
	Code  ProblemCode `json:"code"`
	Field string      `json:"field"` // the JSON name of the field at fault, or empty
}

// CardTakenProblem is the Problem of a card that another member holds.
type CardTakenProblem struct {
	Problem
	Holder string `json:"holder"` // the member's name
	Last4  string `json:"last4"`
}

// ShortSaleProblem is the Problem of a change that leaves a sale without the units it sold.
type ShortSaleProblem struct {
	Problem
	Sale ShortSale `json:"sale"`
	Held Units     `json:"held"` // what there was to sell on its day
}

// ShortSale names the sale; its ID is empty when it is one being added.
type ShortSale struct {
	ID    string `json:"id"`
	Day   Date   `json:"day"`
	Units Units  `json:"units"`
}

// PurchaseNote is the body of a change to a purchase's note; an empty note removes it.
type PurchaseNote struct {
	Note *string `json:"note"` // required
	Was  *string `json:"was"`  // the note the page showed; left out, nothing is compared
}

// NoteChanged is the 409 of a note that was changed since the page showed it.
type NoteChanged struct {
	Problem
	Note string `json:"note"` // as it is now
}

// CategoryChanged is NoteChanged for a purchase's category.
type CategoryChanged struct {
	Problem
	CategoryID int64 `json:"categoryId"`
}

// Receipt is one of a purchase's receipts, as the viewer is told of it.
type Receipt struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // "photo", "pdf", or "" when not known
	Size int    `json:"size"` // bytes
	Day  Date   `json:"day"`  // the day it was added; empty when not known
	By   string `json:"by"`   // "you", "Claude" or a person's name; empty when not known
	// Address is where its contents are.
	Address string `json:"address"`
}

// PurchaseReceipt answers a receipt sent to a purchase.
type PurchaseReceipt struct {
	Receipt Receipt `json:"receipt"`
	Already bool    `json:"already"` // the purchase held this file, so nothing was added
}
