package model

// Coach is what the piggy goes by beside the figures. It holds only what this person may see.
type Coach struct {
	Week   Date         `json:"week"`   // first day of the week piles are swept by: rules.LimitWindow(LimitWeek, ...)
	Lines  []CoachLine  `json:"lines"`  // the most money over first
	Marks  []CoachMark  `json:"marks"`  // purchases of this period that are more than ordinary
	Quiet  int          `json:"quiet"`  // whole days without spending up to yesterday; 0 when today has some, or the bank was not read today
	Since  Date         `json:"since"`  // the first of those days; empty with none
	Before *CoachBefore `json:"before"` // the period before; null when it cannot be told whole
}

// CoachLine is a category and how far it is over its line: the limit, or 1.5 times the usual month without one.
type CoachLine struct {
	Category int64      `json:"category"`
	Set      bool       `json:"set"`   // a limit the household set; false: against what is usual
	First    Date       `json:"first"` // the window's first day
	State    LimitState `json:"state"` // "" with no limit
	Share    float64    `json:"share"` // spent over the line, two decimals
	Step     int        `json:"step"`  // 0 not over, 1 just over, 2 well over, 3 far over
	Spent    bool       `json:"spent"` // a purchase that is no bill was made there since Week; in Bills & utilities, any
}

// CoachMarkKind says why a purchase is more than ordinary.
type CoachMarkKind string

const (
	MarkBill   CoachMarkKind = "bill"   // a regular payment, a direct debit or bills and utilities
	MarkFourth CoachMarkKind = "fourth" // the fourth visit to a shop in seven days, more than it usually gets
	MarkSpared CoachMarkKind = "spared" // health and beauty, which nothing is said about
)

type CoachMark struct {
	ID   string        `json:"id"` // Purchase.ID
	Kind CoachMarkKind `json:"kind"`
}

type CoachBefore struct {
	First    Date   `json:"first"`
	Every    Length `json:"every"` // as Period.Every
	LeftOver Cents  `json:"leftOver"`
}
