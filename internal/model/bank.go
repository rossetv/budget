// Package model holds the types the app's packages share, the JSON the page receives
// and sends, and the interfaces between packages. docs/contract.md has the rest of the contract.
package model

import (
	"encoding/json"
	"strings"
	"time"
)

// The bank's own status codes. A booked entry is kept for good. Entries with any other status last until
// the next read of their account, which replaces them. Only booked and pending ones are counted; Bank gives
// an amount the bank only holds as pending.
const (
	StatusBooked  = "BOOK"
	StatusPending = "PDNG"

	StatusCancelled = "CNCL"
	StatusRejected  = "RJCT"
	StatusScheduled = "SCHD"
)

// EntryKind is what the bank's codes say an entry is. Bank works it out, as each bank has its own codes.
type EntryKind string

const (
	EntryUnknown  EntryKind = "" // no code, or one nobody knows
	EntryCard     EntryKind = "card"
	EntryCash     EntryKind = "cash"
	EntryDebit    EntryKind = "debit" // only where the bank itself marks direct debits
	EntryTransfer EntryKind = "transfer"
	EntryExchange EntryKind = "exchange"
	EntryOther    EntryKind = "other" // known to be none of these, such as a fee
)

// Entry is one line of an account. It is stored for every open account, whether it counts or not.
type Entry struct {
	Account         string // Account.Hash
	Key             string // tells it from the account's other entries. Store.SaveRead fills it
	Reference       string // the bank's, which some banks leave empty or give to several entries
	Status          string
	Credit          bool  // money coming in
	Amount          Cents // never negative; Credit gives the direction
	Currency        string
	Kind            EntryKind
	BookingDate     Date // never empty: Bank.Entries fills it when the bank sends none
	TransactionDate Date // the day it was made, empty when the bank does not say
	ValueDate       Date
	Creditor        Party
	Debtor          Party
	Card            Card
	Text            []string // the bank's free text, written by strangers
	Exchange        *Exchange
	MerchantCode    string          // the bank's ISO 18245 merchant category code, empty when it sends none
	Raw             json.RawMessage // exactly what the bank sent; not filled by Store.Ledger
	// Category is the category a person chose for this entry alone. Nil follows the merchant's default and
	// then the bank's code; a pointer to 0 says uncategorised whatever the merchant or the bank say.
	Category *int64
	// CategorySource says where Category came from: SourceHand, SourcePin or SourceRule, empty with no own row.
	// CategoryRule is the rule's id for SourceRule.
	CategorySource string `json:"-"`
	CategoryRule   int64  `json:"-"`
}

// Day is the day an entry counts on.
func (e Entry) Day() Date {
	if e.TransactionDate != "" {
		return e.TransactionDate
	}
	return e.BookingDate
}

// ID names an entry of any account, for the page and for Claude. It changes when a pending one is booked. A
// pending entry's key holds only its place among those of the same day and amount, which another takes after a
// read, so its id holds what else tells it apart too. An Entry of an account and key alone names a booked one.
func (e Entry) ID() string {
	if e.Status == "" || e.Status == StatusBooked {
		return digest(e.Account, e.Key)
	}
	return digest(e.Account, e.Key+"\n"+e.Content())
}

// Content is what tells apart entries that are alike in reference, day and money.
func (e Entry) Content() string {
	data, _ := json.Marshal([]any{e.Creditor, e.Debtor, e.Card, e.Text})
	return string(data)
}

type Party struct {
	Name    string
	IBAN    string
	OtherID string // the account's number where the bank gives no IBAN
}

// Card is empty when the entry was not made with a card, or the bank does not say with which.
type Card struct {
	Last4   string
	Network string // "visa", "mastercard", or the bank's own word in lower case
}

// Exchange is the rate of a purchase in another currency, and what was paid in it.
// The bank may name the account's own currency and give no original amount, whatever was paid.
type Exchange struct {
	Currency           string
	Rate               string // a decimal number, as sent
	InstructedCurrency string
	InstructedAmount   string
}

// Trace is all the shared figures see of an entry of an account that does not count: enough to find the
// other side of an own transfer, and no shop, name, text or account number. Only a booked entry that can
// be a transfer leaves one.
type Trace struct {
	Account     string
	Key         string // as Entry.Key
	Reference   string // as Entry.Reference: both sides of a transfer can carry the same
	Credit      bool
	Amount      Cents
	Currency    string
	BookingDate Date
	Day         Date   // as Entry.Day
	Named       Named  // whom the bank names on the other side
	Other       string // MarkNumber of the other side's account number, empty when the bank gives none
}

// Named says whom an entry names on its other side, without keeping the name.
type Named string

const (
	NamedNobody  Named = ""
	NamedOwner   Named = "owner" // the holder of an approved account
	NamedSomeone Named = "someone"
)

type AccountKind string

const (
	AccountOther   AccountKind = ""
	AccountCurrent AccountKind = "current"
	AccountSavings AccountKind = "savings"
	AccountCard    AccountKind = "card"
	AccountLoan    AccountKind = "loan"
)

// AccountState says whether an account can be read.
type AccountState string

const (
	AccountOpen        AccountState = "open"
	AccountClosed      AccountState = "closed"
	AccountBlocked     AccountState = "blocked"
	AccountUnreadable  AccountState = "unreadable"   // the bank answers, but not for this account
	AccountNotApproved AccountState = "not-approved" // the latest approval leaves it out
)

// Account is one account the bank approved. It is one however many approvals reach it: UID is of one
// approval, Hash is the bank's own and lasts.
type Account struct {
	Hash       string
	Connection int64  // the approval it is read through; Store picks it
	UID        string // what Bank asks with, empty once the bank has ended access or its session is gone
	Holder     string // the owner's name, which recognises their accounts at other banks
	Name       string // never empty: Bank makes one up from the kind and the number
	Given      string // the owner's own name for it, "" for none
	Icon       string // one of AccountIcons, "" for the card
	Kind       AccountKind
	IBAN       string
	OtherID    string // the account's number where there is no IBAN
	Currency   string // empty for an account that holds several, which cannot count
	State      AccountState

	Counts      bool
	Owner       int64     // Person.ID, the admin's for an account nobody else has been given
	Viewers     []int64   // the people ticked on it; empty while it counts, as everyone sees it
	CatchUp     bool      // the next read is a full one, and leaves older traces alone
	TracedFrom  Date      // no entry booked before it is given a trace it does not have, "" for no limit
	Waiting     Date      // the booking date of its oldest stored entry not yet booked, "" for none
	Ticks       int64     // goes up each time it is ticked or unticked, so that a read can tell it began before
	LastRead    time.Time // of the entries; zero until they were read since it was last ticked or unticked
	BalanceRead time.Time // of Balance, which a read can leave as it was; zero while the balance is unknown
	Balance               // the one that came with entries, which is all the budget uses
	Shown       Balance   // the newest the bank gave, with entries or without, for the Accounts pages
	ShownRead   time.Time // of Shown; zero while it is unknown
	FullRefused bool      // the bank refused this account's full history, under the approval it has now
	// OwedSign is the sign of a card's booked balance that means money is owed: -1 or 1, and 0 until two moves of its balance have agreed.
	OwedSign int
}

// Number is what other accounts' entries name this one by.
func (a Account) Number() string { return Party{IBAN: a.IBAN, OtherID: a.OtherID}.Number() }

// Tail is the last four characters of the number, whatever kind of number it is.
func (a Account) Tail() string {
	n := strings.Join(strings.Fields(a.Number()), "")
	return n[max(0, len(n)-4):]
}

// Ending is the tail of an IBAN or of a card or account number, and empty for a bank's own id, which nobody
// knows an account by. It is all of a number that may be shown.
func (a Account) Ending() string {
	if a.IBAN == "" && strings.Trim(a.OtherID, "0123456789Xx*- ") != "" {
		return ""
	}
	return a.Tail()
}

// InFigures is false as well for an account ticked a moment ago, whose balance is not known yet.
func (a Account) InFigures() bool {
	return a.Counts && !a.LastRead.IsZero() && !a.BalanceRead.IsZero()
}

// Balance is asked for every account. It is unknown, never 0, until read: see Account.BalanceRead.
type Balance struct {
	Amount Cents
	Booked bool // this is the booked balance, not an available or expected one
}

// Session is one finished approval.
type Session struct {
	ID         string
	ValidUntil time.Time
	Accounts   []Account // what the store knows better, such as Counts, is empty
}

type BankID struct {
	Country string `json:"country"` // two letters, such as IE
	Name    string `json:"name"`    // as Enable Banking writes it, which is also the name shown
}

type BankInfo struct {
	BankID
	MaxAccess time.Duration // the longest approval the bank gives
}

// Connection is one bank's approval, renewed or not. A bank can have two, for two people's logins.
type Connection struct {
	ID         int64 // never given to another one
	Bank       BankID
	AccessEnds time.Time
	Try
}

// Connected says whether the bank may still be read.
func (c Connection) Connected(now time.Time) bool { return !c.Ended && now.Before(c.AccessEnds) }

// Try is where asking one bank stands. When it last answered is Account.LastRead.
type Try struct {
	LastTry  time.Time
	NextTry  time.Time // set only after a refusal or a failure: nobody asks this bank before it
	Failures int       // in a row
	Ended    bool      // the bank ended access, possibly before AccessEnds, or its session is not here
}

// Visitor is the person waiting for a read. The bank counts reads without one as
// background reads and allows only a few of those a day.
type Visitor struct {
	IP        string
	UserAgent string
}

// Read is what one read of one bank gave. An account the bank did not get to answer for is not in it.
type Read struct {
	Connection int64
	At         time.Time
	Accounts   []AccountRead
}

// AccountRead holds the entries of every account in full: Store.SaveRead makes the traces.
// It must hold whole booking days. Saving it drops the stored entries not booked that it does not hold, so it
// must reach back to the oldest of them, or that one goes, as with a bank that gives only 90 days.
type AccountRead struct {
	Account   string // Account.Hash
	Ticks     int64  // Account.Ticks when the read began
	State     AccountState
	NoBalance bool    // the entries were read and the balance was not: the stored one stays
	Balance           // unless NoBalance
	Entries   []Entry // none unless State is open
	// NoEntries says the entries could not be read: only State and Account.Shown are saved.
	NoEntries   bool
	FullRefused bool // the bank has just refused the full history, and gave only the recent entries
}
