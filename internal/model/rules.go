package model

import (
	"fmt"
	"slices"
	"strings"
)

// RuleBand says which amounts a category rule takes.
type RuleBand string

const (
	BandAny   RuleBand = "any"
	BandUnder RuleBand = "under"
	BandOver  RuleBand = "over" // the amount or more
)

// RulesPage is the rules in the order they are tried, with the categories they name and the currency of
// their amounts: the person's, or the account's with no rate.
type RulesPage struct {
	Rules      []CategoryRule `json:"rules"`
	Categories []Category     `json:"categories"`
	Currency   Currency       `json:"currency"`
	Rate       *RateLine      `json:"rate"` // null when there is nothing to translate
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
	Amount   *Cents   `json:"amount"` // in the account's currency, but in the page's on a RulesPage; null for BandAny
	Category int64    `json:"category"`
	Past     bool     `json:"past"`    // also applied to past purchases when made
	Created  int64    `json:"created"` // unix seconds
	// Own is Amount in the account's currency, there while a page translates Amount.
	Own *Cents `json:"own,omitempty"`
}

// covers says whether r takes every purchase that o takes, as far as the two rules alone tell.
func (r CategoryRule) covers(o CategoryRule) bool {
	switch {
	case !strings.Contains(o.Key, r.Key):
		return false
	case r.Band == BandAny:
		return true
	case r.Band != o.Band || r.Amount == nil || o.Amount == nil:
		return false
	case r.Band == BandUnder:
		return *o.Amount <= *r.Amount
	}
	return *o.Amount >= *r.Amount
}

// sameTest says that two rules take purchases by the same words and amount.
func (r CategoryRule) sameTest(o CategoryRule) bool {
	return r.Key == o.Key && r.Band == o.Band && (r.Amount == nil) == (o.Amount == nil) && (r.Amount == nil || *r.Amount == *o.Amount)
}

// Shadowing refuses r, at its position among others: identical to another in words and amount, left with nothing
// to take by an earlier one, or leaving a later one so where it was not. A rule saved as it already stands among
// others is not refused.
func Shadowing(others []CategoryRule, r CategoryRule) error {
	for _, o := range others {
		if o.ID == r.ID && r.ID != 0 && o.sameTest(r) && o.Category == r.Category {
			return nil
		}
	}
	for _, o := range others {
		if (r.ID == 0 || o.ID != r.ID) && (o.sameTest(r) || o.Position < r.Position && o.covers(r)) {
			return &RuleExistsError{Rule: o.ID, Position: o.Position, Contains: o.Contains, Category: o.Category}
		}
	}
	for _, o := range others {
		if o.ID != r.ID && o.Position > r.Position && r.covers(o) && !taken(others, o) {
			return leftNothing(o)
		}
	}
	return nil
}

// Reordering refuses an order, of every rule's id, that leaves a rule nothing to take where it had something,
// naming it by the place it holds now.
func Reordering(rules []CategoryRule, ids []int64) error {
	moved := slices.Clone(rules)
	for i := range moved {
		moved[i].Position = slices.Index(ids, moved[i].ID) + 1
	}
	for i, o := range moved {
		if taken(moved, o) && !taken(rules, rules[i]) {
			return leftNothing(rules[i])
		}
	}
	return nil
}

// taken says whether an earlier rule takes everything o would.
func taken(rules []CategoryRule, o CategoryRule) bool {
	return slices.ContainsFunc(rules, func(p CategoryRule) bool { return p.Position < o.Position && p.covers(o) })
}

func leftNothing(o CategoryRule) error {
	return &RuleExistsError{Rule: o.ID, Position: o.Position, Contains: o.Contains, Category: o.Category, Later: true}
}

// RuleExistsError is Shadowing's refusal, which names the other rule. Every person who may make rules sees all
// of them, so it tells nobody anything new.
type RuleExistsError struct {
	Rule     int64
	Position int
	Contains string
	Category int64
	// Later says that the other rule comes after the one refused, which would leave it nothing to take.
	Later bool
}

func (e *RuleExistsError) Error() string {
	if e.Later {
		return fmt.Sprintf("Rule %d, %q, would never match.", e.Position, e.Contains)
	}
	return fmt.Sprintf("Rule %d, %q, already takes these.", e.Position, e.Contains)
}

// ProblemRuleExists is the code of a RuleExistsError, 400 with Field "contains".
const ProblemRuleExists ProblemCode = "rule-exists"

// RuleExistsProblem is the Problem of a RuleExistsError: the sentence to show, the other rule and its category.
type RuleExistsProblem struct {
	Problem
	Message  string `json:"message"`
	Rule     int64  `json:"rule"`
	Category int64  `json:"category"`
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
