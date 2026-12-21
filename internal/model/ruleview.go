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
	Changes []RuleChange `json:"changes"` // would change: no category, or another one
	Same    int          `json:"same"`    // already in the rule's category
	Kept    int          `json:"kept"`    // picked by hand, or by a rule above
}
