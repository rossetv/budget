package model

// LookBack is how far into the past a person may see.
type LookBack string

const (
	LookBackPeriod     LookBack = "period" // the current one only
	LookBackMonth      LookBack = "1m"
	LookBackQuarter    LookBack = "3m"
	LookBackYear       LookBack = "12m"
	LookBackEverything LookBack = "all"
)

type Person struct {
	ID       int64 // never given to anyone else, even after removal
	Admin    bool
	Name     string // empty for an admin who has claimed the site and not yet given a name
	Email    string // lower case
	LookBack LookBack
	Colour   int    // 0 for the admin; a new member gets the lowest number nobody has
	Picture  string // changes whenever the picture does; empty without one
	Currency string // the code they chose to see amounts in, from OwnCurrencies or the account's own; empty until they choose
	TimeZone string // an IANA zone they chose instead of their device's, such as Europe/Dublin; empty follows the device
	LastZone string `json:"-"` // the zone the person's device last sent; empty before any
}

// OwnCurrencies are the currencies a person may choose, besides the account's own.
var OwnCurrencies = []string{"EUR", "USD", "GBP", "KZT"}

type WayKind string

const (
	WayCard     WayKind = "card" // only with its last four digits
	WayDebit    WayKind = "debit"
	WayTransfer WayKind = "transfer"
	WayOther    WayKind = "other" // everything else, such as a bank fee or a card without its digits
)

// Way is a way of paying. Last4 is set for cards only.
type Way struct {
	Kind  WayKind `json:"kind"`
	Last4 string  `json:"last4"`
	// Name is the card's own name, set only on what is sent: a Way is also a map key, without it.
	Name string `json:"name,omitempty"`
}

// Installation is what the admin chose for the whole site.
type Installation struct {
	Bank  BankID // the one last sent for approval, so that setup can be picked up again
	SetUp bool   // the admin went through every step; it stays so
	// TrackFrom is the first day purchases are shown; empty shows everything. Never after the day it was set.
	TrackFrom Date
	// TrackingAsked says setup has asked "Track from when?", whatever the answer. An installation that was
	// set up before the question existed has it set.
	TrackingAsked bool
}
