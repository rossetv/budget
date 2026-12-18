// Package model holds the types the app's packages share, the JSON the page receives
// and sends, and the interfaces between packages. docs/contract.md has the rest of the contract.
package model

import (
	"encoding/json"
	"time"
)

// Cents is an amount in hundredths of its currency, which is the euro unless a Currency beside it says otherwise.
type Cents int64

// The bank's own status codes. A booked entry is kept for good. Entries with any other status last until
// the next read of their account, which replaces them. Only booked and pending ones are counted.
const (
	StatusBooked  = "BOOK"
	StatusPending = "PDNG"
)

// Entry is one line of an account. It is stored only while its account is the shown one, and kept
// when another account is shown later. Account and Reference together identify it: both sides of a
// transfer between two accounts carry the same reference.
type Entry struct {
	Account     string // Account.Hash
	Reference   string // empty only before booking, when the bank has not given it a lasting one
	Status      string
	Credit      bool   // money coming in
	Amount      Cents  // never negative; Credit gives the direction
	Currency    string // always EUR in the shown account
	Code        string // the bank's kind of entry, such as CARD_PAYMENT, TRANSFER or EXCHANGE
	BookingDate Date   // never empty: Bank.Entries fills it when the bank sends none
	ValueDate   Date
	Creditor    Party
	Debtor      Party
	Card        Card
	Text        []string // the bank's free text, written by strangers
	Exchange    *Exchange
	Raw         json.RawMessage // exactly what the bank sent; not filled by Store.Entries
}

type Party struct {
	Name    string
	IBAN    string
	OtherID string // the account's id where the bank gives no IBAN
}

// Card is empty when the entry was not made with a card.
type Card struct {
	Last4   string
	Network string // "visa", "mastercard", or the bank's own word in lower case
}

// Exchange is the rate of a purchase in another currency.
// The bank may name EUR as the currency and give no original amount, whatever was paid.
type Exchange struct {
	Currency           string
	Rate               string // a decimal number, as sent
	InstructedCurrency string
	InstructedAmount   string
}

// Trace is all the app stores of an entry read while its account is not the shown one. Only booked
// entries leave one. It has no place for a shop, a name or a text, because those must not be stored.
// Amounts are compared only within one currency.
type Trace struct {
	Account     string
	Reference   string
	Credit      bool
	Amount      Cents
	Currency    string
	BookingDate Date
}

// Account is one account the bank approved. UID changes with each approval; Hash does not.
type Account struct {
	UID      string
	Hash     string
	Holder   string // the owner's name, which recognises their accounts at other banks
	Name     string
	IBAN     string
	Currency string
}

// Session is one approval by the bank.
type Session struct {
	ID         string
	ValidUntil time.Time
	Accounts   []Account
}

type BankID struct {
	Country string `json:"country"` // two letters, such as IE
	Name    string `json:"name"`    // as Enable Banking writes it, which is also the name shown
}

type BankInfo struct {
	BankID
	MaxAccess time.Duration // the longest approval the bank gives
}

// Visitor is the person waiting for a read. The bank counts reads without one as
// background reads and allows only a few of those a day.
type Visitor struct {
	IP        string
	UserAgent string
}

// Read is what one complete read of the bank gave. It must reach back to the oldest stored entry
// that is not booked, because saving it drops those it does not hold.
type Read struct {
	At      time.Time
	Balance Cents // the available balance
	Entries []Entry
	Traces  []Trace
}

// Sync is where reading the bank stands.
type Sync struct {
	LastSuccess time.Time // zero until the shown account has been read in full
	LastTry     time.Time
	NextTry     time.Time // set only after a refusal or a failure: nobody asks the bank before it
	Failures    int       // in a row
	Ended       bool      // the bank ended access, possibly before Session.ValidUntil
	Balance     Cents     // from the last success
}
