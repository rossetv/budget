package model

// EntryKey names one entry: its account's hash and its key.
type EntryKey struct {
	Account string
	Key     string
}

// RuleDraft is a rule as asked for, before it has an id or a place.
type RuleDraft struct {
	Contains string   `json:"contains"`
	Band     RuleBand `json:"band"`
	Amount   *Cents   `json:"amount"`
	Category int64    `json:"category"`
	Past     bool     `json:"past"`
}

// RuleChange is one purchase a rule would change, or has.
type RuleChange struct {
	Purchase Purchase `json:"purchase"`
	From     int64    `json:"from"` // the category it shows now, 0 for none
}

// RulePreview says what a rule matches among the purchases the person may see.
type RulePreview struct {
	Matches int          `json:"matches"`
	Changes []RuleChange `json:"changes"` // would change: no category, or another one; only the newest few
	Change  int          `json:"change"`  // how many would change, however many Changes lists
	Same    int          `json:"same"`    // already in the rule's category
	Kept    int          `json:"kept"`    // picked by hand, or by a rule above
	// Stays lists the Same and Kept purchases, newest first, and only the newest few.
	Stays []RuleStay `json:"stays"`
}

// RuleStay is one purchase a rule matches and leaves as it is.
type RuleStay struct {
	Purchase Purchase `json:"purchase"`
	From     int64    `json:"from"` // the category it shows now, 0 for none
	Why      string   `json:"why"`  // StaySame, StayHand or StayRule
}

const (
	StaySame = "same" // already in the rule's category
	StayHand = "hand" // picked by hand
	StayRule = "rule" // put by a rule that comes earlier
)
