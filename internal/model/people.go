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
}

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
}

// Installation is what the admin chose for the whole site.
type Installation struct {
	TimeZone string // such as Europe/Dublin; empty until setup asks for it
	Bank     BankID // the one last sent for approval, so that setup can be picked up again
	SetUp    bool   // the admin went through every step; it stays so
}
