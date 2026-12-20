package mcp

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The tools' answers, as far as the tests look at them.
type foundAnswer struct {
	Total     int    `json:"total"`
	Next      string `json:"next"`
	Purchases []struct {
		ID             string `json:"id"`
		Amount         money  `json:"amount"`
		CategoryID     int64  `json:"categoryId"`
		CategorySource string `json:"categorySource"`
		Untrusted      struct {
			Name string `json:"name"`
		} `json:"untrusted"`
	} `json:"purchases"`
}

func (f foundAnswer) names() []string {
	var out []string
	for _, p := range f.Purchases {
		out = append(out, p.Untrusted.Name)
	}
	return out
}

func TestAMemberWithAShortLookBackSeesNothingOlderInAnyOfTheBrowsingTools(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	sam, alex := h.claude("sam@example.com"), h.claude("alex@example.com")
	const old = "Winter Market"

	var all, mine foundAnswer
	call(t, alex, "find_purchases", map[string]any{"text": old}, &all)
	call(t, sam, "find_purchases", map[string]any{"text": old}, &mine)
	if all.Total != 1 || mine.Total != 0 {
		t.Fatalf("the winter purchase: the admin finds %d, the member %d", all.Total, mine.Total)
	}

	var cats categories
	call(t, sam, "list_categories", map[string]any{"from": "2026-12-01"}, &cats)
	if n := cats.Uncategorised.Count; n > 4 || cats.VisibleFrom != "2027-04-05" {
		t.Errorf("categories: %d uncategorised, visible from %q", n, cats.VisibleFrom)
	}
	var shops merchants
	call(t, sam, "list_merchants", nil, &shops)
	for _, m := range shops.Merchants {
		if m.Untrusted.Merchant == old {
			t.Errorf("the member is shown %s", old)
		}
	}
	var months totals
	call(t, sam, "spending_totals", map[string]any{"group_by": "month"}, &months)
	for _, g := range months.Groups {
		if g.Key == "2026-12" {
			t.Errorf("the member is shown December: %+v", g)
		}
	}
	for _, tool := range []string{"list_categories", "find_purchases", "list_merchants"} {
		var r refusal
		if _, failed := call(t, sam, tool, map[string]any{"from": "2026-12-01", "to": "2026-12-31"}, &r); !failed || r.Error.VisibleFrom != "2027-04-05" {
			t.Errorf("%s for a span past their look-back: failed %v, %+v", tool, failed, r)
		}
	}
	var r refusal
	if _, failed := call(t, sam, "spending_totals", map[string]any{"group_by": "month", "from": "2026-12-01", "to": "2026-12-31"}, &r); !failed {
		t.Error("spending_totals gave a span past the look-back")
	}
	if _, failed := call(t, sam, "spending_totals", map[string]any{"group_by": "month", "compare_from": "2026-12-01", "compare_to": "2026-12-31"}, &r); !failed || r.Error.VisibleFrom != "2027-04-05" {
		t.Errorf("spending_totals compared with a span past the look-back: %+v", r)
	}
	var part totals
	said, failed := call(t, sam, "spending_totals", map[string]any{"group_by": "month", "compare_from": "2026-12-01", "compare_to": "2027-05-31"}, &part)
	if failed || part.VisibleFrom != "2027-04-05" || !strings.Contains(said, "2027-04-05") {
		t.Errorf("a comparison starting before the look-back: failed %v, from %q: %s", failed, part.VisibleFrom, said)
	}
}

func TestFindPurchasesPagesReachEveryMatchOnceAndNextEndsWithTheLast(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.crowd("2027-05-04", 230, "Bulk Mart")
	alex := h.claude("alex@example.com")

	seen := map[string]bool{}
	args := map[string]any{"text": "bulk mart"}
	pages := 0
	for {
		var page foundAnswer
		call(t, alex, "find_purchases", args, &page)
		pages++
		if page.Total != 230 || len(page.Purchases) > 100 {
			t.Fatalf("page %d: total %d, %d purchases", pages, page.Total, len(page.Purchases))
		}
		for _, p := range page.Purchases {
			if seen[p.ID] {
				t.Fatalf("%s came twice", p.ID)
			}
			seen[p.ID] = true
		}
		if page.Next == "" {
			break
		}
		if pages > 5 {
			t.Fatal("next never ends")
		}
		args = map[string]any{"text": "bulk mart", "next": page.Next}
	}
	if len(seen) != 230 || pages != 3 {
		t.Errorf("%d purchases in %d pages, want 230 in 3", len(seen), pages)
	}
	var r refusal
	if _, failed := call(t, alex, "find_purchases", map[string]any{"next": "abc"}, &r); !failed || r.Error.Field != "next" {
		t.Errorf("a made-up next: %+v", r)
	}
}

func TestUncategorisedLeavesOutWhatTheShopGivesACategory(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.must(h.store.SetMerchantCategory(t.Context(), "Harbour Bakery", new(int64(1))))
	alex := h.claude("alex@example.com")

	var none foundAnswer
	call(t, alex, "find_purchases", map[string]any{"uncategorised": true}, &none)
	if slices.Contains(none.names(), "Harbour Bakery") || !slices.Contains(none.names(), canaryShop) {
		t.Errorf("uncategorised: %v", none.names())
	}
	var groceries foundAnswer
	call(t, alex, "find_purchases", map[string]any{"category_id": 1}, &groceries)
	if len(groceries.Purchases) != 1 || groceries.Purchases[0].CategorySource != "merchant" || groceries.Purchases[0].CategoryID != 1 {
		t.Errorf("groceries: %+v", groceries)
	}
	var cats categories
	call(t, alex, "list_categories", nil, &cats)
	if cats.Uncategorised.Count != none.Total || cats.Categories[0].Count != 1 {
		t.Errorf("list_categories says %d uncategorised and %d in the first, find says %d and 1", cats.Uncategorised.Count, cats.Categories[0].Count, none.Total)
	}
}

func TestMinAndMaxAreDecimalAmountsInMajorUnitsAndBadOnesAreRefused(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")

	var big foundAnswer
	call(t, alex, "find_purchases", map[string]any{"min": "100"}, &big)
	if big.Total != 2 {
		t.Errorf("min 100 finds %v, want the canary and the rent", big.names())
	}
	var mid foundAnswer
	call(t, alex, "find_purchases", map[string]any{"min": "19.99", "max": "42.10"}, &mid)
	if !slices.Equal(mid.names(), []string{"Harbour Bakery", "Corner Grocer", "Winter Market"}) {
		t.Errorf("19.99 to 42.10 finds %v", mid.names())
	}
	for _, bad := range []string{"abc", "1.234", "1,5", "", "--1", "1e3"} {
		var r refusal
		if _, failed := call(t, alex, "find_purchases", map[string]any{"min": bad}, &r); !failed || r.Error.Field != "min" {
			t.Errorf("min %q was not refused: %+v", bad, r)
		}
	}
}

func TestSpendingTotalsWithAComparisonGivesBothSidesAndTheDifference(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")
	var out totals
	call(t, alex, "spending_totals", map[string]any{
		"group_by": "month", "from": "2027-05-01", "to": "2027-05-31", "compare_from": "2026-12-01", "compare_to": "2026-12-31",
	}, &out)
	if out.Other == nil || out.Other.Count != 1 || out.Other.Total.Amount != "30.00" || len(out.Groups) != 2 {
		t.Fatalf("%+v", out)
	}
	total, _ := strconv.ParseFloat(out.Total.Amount, 64)
	diff, _ := strconv.ParseFloat(out.Diff.Amount, 64)
	if d := total - 30 - diff; d > 0.001 || d < -0.001 {
		t.Errorf("total %v less 30.00 is not the difference %v", total, diff)
	}
	var r refusal
	if _, failed := call(t, alex, "spending_totals", map[string]any{"group_by": "colour"}, &r); !failed || r.Error.Field != "group_by" {
		t.Errorf("an unknown grouping: %+v", r)
	}
	if _, failed := call(t, alex, "spending_totals", map[string]any{"group_by": "week", "compare_from": "tomorrow"}, &r); !failed || r.Error.Field != "compare_from" {
		t.Errorf("a bad compare day: %+v", r)
	}
}

func TestPurchasesNameTheirCategoryAndWhereItCameFrom(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")
	var found foundAnswer
	call(t, alex, "find_purchases", map[string]any{"text": "grocer"}, &found)
	h.must(h.store.SetPurchaseCategory(t.Context(), found.Purchases[0].ID, new(int64(1))))
	var one onePurchase
	call(t, alex, "get_purchase", map[string]any{"id": found.Purchases[0].ID}, &one)
	if p := one.Purchase; p.CategoryID != 1 || p.CategorySource != "own" || p.Category == "" || strings.TrimSpace(p.CustomName) != "" {
		t.Errorf("%+v", p)
	}
}
