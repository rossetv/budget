package model

import "strings"

// RuleBand says which amounts a category rule takes.
type RuleBand string

const (
	BandAny   RuleBand = "any"
	BandUnder RuleBand = "under"
	BandOver  RuleBand = "over" // the amount or more
)

// RulesPage is the rules in the order they are tried, with the categories they name and the currency of
// their amounts (the account's, whatever a person views in).
type RulesPage struct {
	Rules      []CategoryRule `json:"rules"`
	Categories []Category     `json:"categories"`
	Currency   Currency       `json:"currency"`
	// Limited is set when the person's look-back hides some past purchases, which a rule they make then
	// leaves as they are.
	Limited bool `json:"limited"`
}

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

// Where a purchase's category came from.
const (
	SourceNone   = ""       // no row
	SourceHand   = "hand"   // picked by a person
	SourcePin    = "pin"    // remembered for the merchant
	SourceRule   = "rule"   // put by a category rule
	SourceClaude = "claude" // picked by Claude for one purchase
)

// RuleOutcome says what a rule does to one purchase it matches.
type RuleOutcome int

const (
	OutcomeChange     RuleOutcome = iota // the rule's category would be written
	OutcomeSame                          // already in the rule's category
	OutcomeKeptHand                      // picked by hand: never overwritten
	OutcomeKeptHigher                    // put by a rule that comes earlier in the order
)

// NewRuleKey returns the key of a rule's text, and false when nothing is left of it.
func NewRuleKey(contains string) (string, bool) {
	k := MerchantKey(contains)
	return k, k != ""
}

// Matches says whether a money-out purchase of this name and size, in the account's currency, falls under the rule.
func (r CategoryRule) Matches(name string, amount Cents) bool {
	if r.Key == "" || !strings.Contains(MerchantKey(name), r.Key) {
		return false
	}
	switch r.Band {
	case BandUnder:
		return r.Amount != nil && amount < *r.Amount
	case BandOver:
		return r.Amount != nil && amount >= *r.Amount
	}
	return true
}

// FirstRule returns the matching rule that comes first in the order.
func FirstRule(rules []CategoryRule, name string, amount Cents) (CategoryRule, bool) {
	var best CategoryRule
	found := false
	for _, r := range rules {
		if r.Matches(name, amount) && (!found || r.Position < best.Position) {
			best, found = r, true
		}
	}
	return best, found
}

// Classify says what rule does to a purchase now in category current (0 for none, or the merchant's remembered one when it has no row) with the given source and,
// for a rule source, the id of the rule that put it. A hand pick, or Claude's, is always kept.
func Classify(rule CategoryRule, rules []CategoryRule, current int64, source string, currentRule int64) RuleOutcome {
	switch source {
	case SourceHand, SourceClaude:
		return OutcomeKeptHand
	case SourceNone:
		if current == rule.Category {
			return OutcomeSame
		}
		return OutcomeChange
	}
	if source == SourceRule {
		for _, r := range rules {
			if r.ID == currentRule && r.Position < rule.Position {
				return OutcomeKeptHigher
			}
		}
	}
	if current == rule.Category {
		return OutcomeSame
	}
	return OutcomeChange
}
