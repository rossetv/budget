package model

import "testing"

func ptr(c Cents) *Cents { return &c }

func rule(id int64, pos int, contains string, band RuleBand, amt *Cents, cat int64) CategoryRule {
	k, _ := NewRuleKey(contains)
	return CategoryRule{ID: id, Position: pos, Contains: contains, Key: k, Band: band, Amount: amt, Category: cat}
}

func TestNewRuleKeyRefusesEmpty(t *testing.T) {
	if _, ok := NewRuleKey("  \t "); ok {
		t.Fatal("blank text gave a key")
	}
	if k, ok := NewRuleKey(" Station  CAFE"); !ok || k != "station cafe" {
		t.Fatalf("got %q %v", k, ok)
	}
}

func TestMatchesIgnoresCaseAndSpacing(t *testing.T) {
	r := rule(1, 1, "cafe", BandAny, nil, 5)
	if !r.Matches("Station  CAFE", 100) {
		t.Fatal("should match")
	}
	if r.Matches("Bakery", 100) {
		t.Fatal("should not match")
	}
}

func TestMatchesBandEdges(t *testing.T) {
	under := rule(1, 1, "x", BandUnder, ptr(1000), 5)
	over := rule(2, 2, "x", BandOver, ptr(1000), 5)
	for _, c := range []struct {
		amt         Cents
		under, over bool
	}{{999, true, false}, {1000, false, true}, {1001, false, true}} {
		if under.Matches("x", c.amt) != c.under || over.Matches("x", c.amt) != c.over {
			t.Fatalf("amount %d: under %v over %v", c.amt, under.Matches("x", c.amt), over.Matches("x", c.amt))
		}
	}
}

func TestFirstRuleTakesLowestPosition(t *testing.T) {
	rules := []CategoryRule{rule(1, 3, "shop", BandAny, nil, 1), rule(2, 1, "shop", BandAny, nil, 2), rule(3, 2, "zzz", BandAny, nil, 3)}
	got, ok := FirstRule(rules, "Shop", 10)
	if !ok || got.ID != 2 {
		t.Fatalf("got %+v %v", got, ok)
	}
	if _, ok := FirstRule(rules, "nothing", 10); ok {
		t.Fatal("matched nothing")
	}
}

func TestClassify(t *testing.T) {
	mine := rule(5, 5, "x", BandAny, nil, 9)
	higher := rule(2, 2, "x", BandAny, nil, 7)
	lower := rule(8, 8, "x", BandAny, nil, 7)
	rules := []CategoryRule{higher, mine, lower}
	cases := []struct {
		name    string
		cur     int64
		source  string
		curRule int64
		want    RuleOutcome
	}{
		{"no row", 0, SourceNone, 0, OutcomeChange},
		{"no row, already remembered in the rule's category", 9, SourceNone, 0, OutcomeSame},
		{"pin", 3, SourcePin, 0, OutcomeChange},
		{"pin already there", 9, SourcePin, 0, OutcomeSame},
		{"hand", 3, SourceHand, 0, OutcomeKeptHand},
		{"hand in the same category", 9, SourceHand, 0, OutcomeKeptHand},
		{"claude", 3, SourceClaude, 0, OutcomeKeptHand},
		{"rule above", 7, SourceRule, higher.ID, OutcomeKeptHigher},
		{"rule below", 7, SourceRule, lower.ID, OutcomeChange},
		{"rule deleted", 7, SourceRule, 99, OutcomeChange},
		{"rule below already there", 9, SourceRule, lower.ID, OutcomeSame},
	}
	for _, c := range cases {
		if got := Classify(mine, rules, c.cur, c.source, c.curRule); got != c.want {
			t.Errorf("%s: got %d want %d", c.name, got, c.want)
		}
	}
}

func TestShadowingRefusesASaveThatLeavesALaterRuleNothing(t *testing.T) {
	saved := []CategoryRule{rule(1, 1, "cafe", BandAny, nil, 5), rule(2, 2, "fuel", BandOver, ptr(4000), 6)}
	err := Shadowing(saved, rule(1, 1, "fuel", BandAny, nil, 5))
	if err == nil || err.Error() != `Rule 2, "fuel", would never match.` {
		t.Fatalf("covering the later rule: %v", err)
	}
	// One that could not be reached before the save is no reason to refuse it.
	dead := []CategoryRule{rule(1, 1, "fuel", BandAny, nil, 5), rule(2, 2, "fuel", BandOver, ptr(4000), 6)}
	if err := Shadowing(dead, rule(1, 1, "fue", BandAny, nil, 5)); err != nil {
		t.Fatalf("widening over a rule already dead: %v", err)
	}
	above := []CategoryRule{rule(3, 1, "uel", BandAny, nil, 5), rule(1, 2, "cafe", BandAny, nil, 5), rule(2, 3, "fuel", BandAny, nil, 6)}
	if err := Shadowing(above, rule(1, 2, "fue", BandAny, nil, 5)); err != nil {
		t.Fatalf("a later rule dead under one above: %v", err)
	}
}
