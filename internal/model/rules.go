package model

// RuleBand says which amounts a category rule takes.
type RuleBand string

const (
	BandAny   RuleBand = "any"
	BandUnder RuleBand = "under"
	BandOver  RuleBand = "over" // the amount or more
)

// CategoryRule puts a category on new purchases whose merchant contains a text, in the order of Position,
// lowest first; the first that matches wins.
type CategoryRule struct {
	ID       int64    `json:"id"`
	Position int      `json:"position"`
	Contains string   `json:"contains"`
	Key      string   `json:"key"` // MerchantKey of Contains
	Band     RuleBand `json:"band"`
	Amount   *Cents   `json:"amount"` // in the account's currency; null for BandAny
	Category int64    `json:"category"`
	Past     bool     `json:"past"`    // also applied to past purchases when made
	Created  int64    `json:"created"` // unix seconds
}
