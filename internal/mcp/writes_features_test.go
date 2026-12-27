package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

type limitAnswer struct {
	Before *struct {
		Every string `json:"every"`
		Limit money  `json:"limit"`
	} `json:"before"`
	After *struct {
		Every string `json:"every"`
		Limit money  `json:"limit"`
	} `json:"after"`
}

type ruleAnswer struct {
	Rule    ruleRow `json:"rule"`
	Applied bool    `json:"applied"`
	Preview struct {
		Matches, Same, Kept, Changes int
	} `json:"preview"`
	Order  []int64 `json:"order"`
	Before []int64 `json:"before"`
	After  []int64 `json:"after"`
}

// refused makes a call that must fail and gives the problem.
func turnedDown(t *testing.T, h *home, who, tool string, args map[string]any) problem {
	t.Helper()
	var r refusal
	if _, failed := call(t, h.claude(who), tool, args, &r); !failed {
		t.Fatalf("%s was accepted with %v", tool, args)
	}
	return r.Error
}

func TestALimitIsSetChangedAndRemovedWithWhatItWasBeforeAndAfter(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude(h.alex.Email)
	cat := h.newCategory("Treats")
	var out limitAnswer
	call(t, alex, "set_category_limit", map[string]any{"category": cat, "amount": "150.00", "every": "week"}, &out)
	if out.Before != nil || out.After == nil || out.After.Limit.Amount != "150.00" || out.After.Every != "week" {
		t.Fatalf("setting: %+v", out)
	}
	call(t, alex, "set_category_limit", map[string]any{"category": cat, "amount": "400.00", "every": "month"}, &out)
	if out.Before == nil || out.Before.Limit.Amount != "150.00" || out.After.Limit.Amount != "400.00" || out.After.Every != "month" {
		t.Fatalf("changing: %+v", out)
	}
	call(t, alex, "remove_category_limit", map[string]any{"category": cat}, &out)
	if out.Before == nil || out.Before.Limit.Amount != "400.00" || out.After != nil {
		t.Fatalf("removing: %+v", out)
	}
	if p := turnedDown(t, h, h.alex.Email, "remove_category_limit", map[string]any{"category": cat}); p.Field != "category" {
		t.Errorf("removing none: %+v", p)
	}
}

func TestALimitNeedsASpendingCategoryAnAmountAndAWeekOrMonth(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	cat := h.newCategory("Treats")
	cats, err := h.store.Categories(h.t.Context())
	h.must(err)
	var income int64
	for _, c := range cats {
		if c.Income {
			income = c.ID
		}
	}
	for field, args := range map[string]map[string]any{
		"amount":   {"category": cat, "amount": "0", "every": "week"},
		"every":    {"category": cat, "amount": "10.00", "every": "day"},
		"category": {"category": income, "amount": "10.00", "every": "week"},
	} {
		if p := turnedDown(t, h, h.alex.Email, "set_category_limit", args); p.Field != field {
			t.Errorf("%s: %+v", field, p)
		}
	}
	if p := turnedDown(t, h, h.alex.Email, "set_category_limit", map[string]any{"category": 9999, "amount": "10.00", "every": "week"}); p.Code != model.ProblemNotFound {
		t.Errorf("unknown category: %+v", p)
	}
}

func TestARuleCreatedWithThePastKeepsAHandPickAndAnswersWhatChanged(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude(h.alex.Email)
	picked, ruled := h.newCategory("Picked"), h.newCategory("Ruled")
	var set purchasesChanged
	call(t, alex, "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": h.idOf("Harbour Bakery"), "category": fmt.Sprint(picked)}}}, &set)

	var preview ruleAnswer
	args := map[string]any{"contains": "harbour", "band": "any", "category": ruled, "past": true}
	call(t, alex, "preview_category_rule", args, &preview.Preview)
	if preview.Preview.Matches != 1 || preview.Preview.Kept != 1 || preview.Preview.Changes != 0 {
		t.Fatalf("preview: %+v", preview.Preview)
	}
	var rules rulesList
	call(t, alex, "list_category_rules", nil, &rules)
	if len(rules.Rules) != 0 {
		t.Fatal("a preview made a rule")
	}

	var made ruleAnswer
	call(t, alex, "create_category_rule", map[string]any{"contains": "canarywharf", "band": "over", "amount": "500.00", "category": ruled, "past": true}, &made)
	if made.Rule.ID == 0 || made.Rule.Band != "over" || made.Rule.Amount.Amount != "500.00" || !made.Applied || made.Preview.Changes != 1 || len(made.Order) != 1 {
		t.Fatalf("created: %+v", made)
	}
	l, err := h.view.Purchase(t.Context(), h.alex, h.idOf(canaryShop))
	if err != nil || l.Purchases[0].CategoryID != ruled {
		t.Errorf("the past purchase was not given the category: %+v %v", l.Purchases, err)
	}
	call(t, alex, "create_category_rule", args, &made)
	if made.Preview.Kept != 1 {
		t.Errorf("a hand pick was not kept: %+v", made)
	}
	if l, err := h.view.Purchase(t.Context(), h.alex, h.idOf("Harbour Bakery")); err != nil || l.Purchases[0].CategoryID != picked {
		t.Errorf("the hand pick was overridden: %+v %v", l.Purchases, err)
	}
}

type rulesList struct {
	Rules []ruleRow `json:"rules"`
}

func TestRulesAreReorderedAndDeletedAndDeletingIsMarkedDestructive(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude(h.alex.Email)
	cat := h.newCategory("Ruled")
	var a, b ruleAnswer
	call(t, alex, "create_category_rule", map[string]any{"contains": "one", "band": "any", "category": cat}, &a)
	call(t, alex, "create_category_rule", map[string]any{"contains": "two", "band": "any", "category": cat}, &b)

	var re ruleAnswer
	call(t, alex, "reorder_category_rules", map[string]any{"ids": []int64{b.Rule.ID, a.Rule.ID}}, &re)
	if !slices.Equal(re.Before, []int64{a.Rule.ID, b.Rule.ID}) || !slices.Equal(re.After, []int64{b.Rule.ID, a.Rule.ID}) {
		t.Fatalf("reorder: %+v", re)
	}
	if p := turnedDown(t, h, h.alex.Email, "reorder_category_rules", map[string]any{"ids": []int64{a.Rule.ID}}); p.Field != "ids" {
		t.Errorf("a short list: %+v", p)
	}

	var del struct {
		Order []int64 `json:"order"`
	}
	call(t, alex, "delete_category_rule", map[string]any{"id": b.Rule.ID}, &del)
	if !slices.Equal(del.Order, []int64{a.Rule.ID}) {
		t.Fatalf("delete: %+v", del)
	}
	if p := turnedDown(t, h, h.alex.Email, "delete_category_rule", map[string]any{"id": b.Rule.ID}); p.Code != model.ProblemNotFound {
		t.Errorf("deleting twice: %+v", p)
	}
}

func TestARuleThatTakesNoCategoryOrNoTextNamesTheFieldAtFault(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	cat := h.newCategory("Ruled")
	for field, args := range map[string]map[string]any{
		"contains": {"contains": " ", "band": "any", "category": cat},
		"band":     {"contains": "x", "band": "sideways", "category": cat},
		"amount":   {"contains": "x", "band": "under", "category": cat},
		"category": {"contains": "x", "band": "any", "category": 9999},
	} {
		if p := turnedDown(t, h, h.alex.Email, "create_category_rule", args); p.Field != field {
			t.Errorf("%s: %+v", field, p)
		}
	}
}

func TestAMembersRulePreviewNeverReachesBeforeTheirLookBack(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	cat := h.newCategory("Ruled")
	var seen, hidden struct{ Matches int }
	args := map[string]any{"contains": "winter", "band": "any", "category": cat}
	call(t, h.claude(h.alex.Email), "preview_category_rule", args, &seen)
	call(t, h.claude(h.sam.Email), "preview_category_rule", args, &hidden)
	if seen.Matches != 1 || hidden.Matches != 0 {
		t.Errorf("the admin matches %d, the member %d", seen.Matches, hidden.Matches)
	}
}

func TestARegularPaymentIsLeftOutAndBroughtBackOnlyFromTheOwnList(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.payRent()
	alex := h.claude(h.alex.Email)
	var got regularAnswer
	call(t, alex, "list_regular_payments", nil, &got)
	var stream string
	for _, p := range got.all() {
		if p.Name.Name == "Rentco Lettings" {
			stream = p.Stream
		}
	}
	if stream == "" {
		t.Fatal("no rent stream")
	}
	var out struct{ Before, After bool }
	call(t, alex, "set_regular_payment_left_out", map[string]any{"stream": stream, "left_out": true}, &out)
	if out.Before || !out.After {
		t.Fatalf("leaving out: %+v", out)
	}
	call(t, alex, "list_regular_payments", nil, &got)
	if i := slices.IndexFunc(got.all(), func(p regularItem) bool { return p.Stream == stream }); i < 0 || !got.all()[i].LeftOut {
		t.Errorf("the list does not show it left out")
	}
	call(t, alex, "set_regular_payment_left_out", map[string]any{"stream": stream, "left_out": false}, &out)
	if !out.Before || out.After {
		t.Fatalf("bringing back: %+v", out)
	}
	for _, who := range []string{h.alex.Email, h.sam.Email} {
		if p := turnedDown(t, h, who, "set_regular_payment_left_out", map[string]any{"stream": "weekly/made-up", "left_out": true}); p.Code != model.ProblemNotFound {
			t.Errorf("%s left out a stream that is in no list: %+v", who, p)
		}
	}
	// A member sees every stream of the household, so the rent is theirs to leave out; one stopped before their
	// look-back shows as "not seen lately" with no date or amount, and is theirs too.
	h.alsoRead(shop(bought("2027-01-10", "1111", 3000), "Oldgym"), shop(bought("2027-02-10", "1111", 3000), "Oldgym"),
		shop(bought("2027-03-10", "1111", 3000), "Oldgym"))
	sam := h.claude(h.sam.Email)
	var seen regularAnswer
	call(t, sam, "list_regular_payments", nil, &seen)
	if len(seen.Stopped) != 1 || seen.Stopped[0].Name.Name != "Oldgym" || seen.Stopped[0].LastSeen != "" || seen.Stopped[0].Amount.Amount != "0.00" {
		t.Fatalf("the member's stopped payments: %+v, all %+v", seen.Stopped, seen)
	}
	for _, s := range []string{stream, seen.Stopped[0].Stream} {
		call(t, sam, "set_regular_payment_left_out", map[string]any{"stream": s, "left_out": true}, &out)
		if out.Before || !out.After {
			t.Errorf("the member leaving out %s: %+v", s, out)
		}
	}
	if p := turnedDown(t, h, h.sam.Email, "set_regular_payment_left_out", map[string]any{"stream": "", "left_out": true}); p.Code != model.ProblemNotFound {
		t.Errorf("an empty stream: %+v", p)
	}
}

type failingApply struct{ model.Store }

func (failingApply) ApplyRule(context.Context, int64, []string) ([]string, error) {
	return nil, errors.New("disk full")
}

func TestARuleThatCannotBeAppliedToPastPurchasesIsStillReturnedAndSaidSo(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.view = view.New(failingApply{h.store}, func() time.Time { return noon })
	srv := httptest.NewServer(New(h.view, h.find, Changes{Store: h.store}, access.New(team, audiences), slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	h.url = srv.URL
	alex := h.claude(h.alex.Email)
	cat := h.newCategory("Ruled")

	var made ruleAnswer
	said, _ := call(t, alex, "create_category_rule", map[string]any{"contains": "canarywharf", "band": "any", "category": cat, "past": true}, &made)
	if made.Rule.ID == 0 || made.Applied || len(made.Order) != 1 {
		t.Fatalf("the rule made is not returned as not applied: %+v", made)
	}
	if !strings.Contains(said, "failed") || !strings.Contains(said, "delete_category_rule") {
		t.Errorf("the answer does not say applying failed and how to retry: %q", said)
	}
}

func TestARulePreviewAndTheRuleMadeCountEveryChangeBeyondTheListedFew(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var rows []model.Entry
	for i := range 60 {
		rows = append(rows, shop(bought("2027-05-03", "1111", model.Cents(100+i)), "Bulkshop"))
	}
	h.alsoRead(rows...)
	alex := h.claude(h.alex.Email)
	args := map[string]any{"contains": "bulkshop", "band": "any", "category": h.newCategory("Ruled"), "past": true}

	var preview ruleAnswer
	said, _ := call(t, alex, "preview_category_rule", args, &preview.Preview)
	if preview.Preview.Changes != 60 || !strings.Contains(said, "60 would change") {
		t.Errorf("preview counts %d changes, said %q", preview.Preview.Changes, said)
	}
	var made ruleAnswer
	said, _ = call(t, alex, "create_category_rule", args, &made)
	if !strings.Contains(said, "60 past purchases changed") {
		t.Errorf("made: %q", said)
	}
}

func TestARuleIsChangedInPlaceAndATwinIsRefusedByTheOtherRulesID(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude(h.alex.Email)
	cat := h.newCategory("Ruled")
	var a, b ruleAnswer
	call(t, alex, "create_category_rule", map[string]any{"contains": "one", "band": "any", "category": cat}, &a)
	call(t, alex, "create_category_rule", map[string]any{"contains": "two", "band": "any", "category": cat}, &b)

	twin := map[string]any{"contains": "one", "band": "any", "category": cat}
	for _, tool := range []string{"create_category_rule", "preview_category_rule"} {
		if p := turnedDown(t, h, h.alex.Email, tool, twin); p.Code != model.ProblemRuleExists || p.Message != fmt.Sprintf("The rule with id %d already takes these.", a.Rule.ID) {
			t.Errorf("%s: %+v", tool, p)
		}
	}
	var changed struct {
		Before, Rule ruleRow
	}
	call(t, alex, "update_category_rule", map[string]any{"id": a.Rule.ID, "contains": "three", "band": "any", "category": cat}, &changed)
	if changed.Rule.ID != a.Rule.ID || changed.Rule.Position != 1 || changed.Rule.Untrusted.Contains != "three" {
		t.Errorf("%+v", changed.Rule)
	}
	over := turnedDown(t, h, h.alex.Email, "update_category_rule", map[string]any{"id": a.Rule.ID, "contains": "tw", "band": "any", "category": cat})
	if over.Code != model.ProblemRuleExists || over.Message != fmt.Sprintf("The rule with id %d would never match.", b.Rule.ID) {
		t.Errorf("covering a later rule: %+v", over)
	}
	if p := turnedDown(t, h, h.alex.Email, "update_category_rule", map[string]any{"id": 9999, "contains": "x", "band": "any", "category": cat}); p.Code != model.ProblemNotFound {
		t.Errorf("an unknown id: %+v", p)
	}
}
