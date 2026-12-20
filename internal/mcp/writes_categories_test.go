package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rossetv/budget/internal/model"
)

// idOf finds the id of the purchase from a shop, as Alex sees every purchase.
func (h *home) idOf(shop string) string {
	h.t.Helper()
	list, err := h.view.Purchases(h.t.Context(), h.alex, "", "")
	h.must(err)
	for _, p := range list.Purchases {
		if p.Merchant == shop {
			return p.ID
		}
	}
	h.t.Fatalf("no purchase from %s", shop)
	return ""
}

func (h *home) newCategory(name string) int64 {
	h.t.Helper()
	h.must(h.store.AddCategory(h.t.Context(), name, model.CategoryIcons[0]))
	cats, err := h.store.Categories(h.t.Context())
	h.must(err)
	for _, c := range cats {
		if c.Name == name {
			return c.ID
		}
	}
	h.t.Fatalf("no category %s", name)
	return 0
}

type categoryAnswer struct {
	Category categoryRef `json:"category"`
	Before   categoryRef `json:"before"`
	After    categoryRef `json:"after"`
	Changed  bool        `json:"changed"`
}

func TestMemberManagesCategories(t *testing.T) {
	h := newHome(t)
	sam := h.claude(h.sam.Email)
	icon, other := model.CategoryIcons[0], model.CategoryIcons[1]

	var made categoryAnswer
	if _, failed := call(t, sam, "create_category", map[string]any{"name": " Coffee ", "icon": icon}, &made); failed || made.Category.Untrusted.Name != "Coffee" || made.Category.ID == 0 {
		t.Fatalf("create: %+v failed %v", made, failed)
	}
	var dup refusal
	if _, failed := call(t, sam, "create_category", map[string]any{"name": "coffee", "icon": icon}, &dup); !failed || dup.Error.Code != model.ProblemNameTaken {
		t.Fatalf("a taken name gave %+v", dup)
	}

	var renamed categoryAnswer
	call(t, sam, "change_category", map[string]any{"id": made.Category.ID, "name": "Espresso", "icon": other}, &renamed)
	if !renamed.Changed || renamed.Before.Untrusted.Name != "Coffee" || renamed.After.Untrusted.Name != "Espresso" || renamed.After.Icon != other {
		t.Fatalf("change: %+v", renamed)
	}
	var same categoryAnswer
	if said, _ := call(t, sam, "change_category", map[string]any{"id": made.Category.ID, "name": "Espresso"}, &same); same.Changed || same.After.Icon != other {
		t.Fatalf("a change to nothing: %s %+v", said, same)
	}
	var empty refusal
	if _, failed := call(t, sam, "change_category", map[string]any{"id": made.Category.ID}, &empty); !failed || empty.Error.Code != model.ProblemBadRequest {
		t.Fatalf("a change of nothing gave %+v", empty)
	}

	var gone categoryDeleted
	call(t, sam, "delete_category", map[string]any{"id": made.Category.ID}, &gone)
	if gone.Deleted.Untrusted.Name != "Espresso" {
		t.Fatalf("delete: %+v", gone)
	}
	var again refusal
	if _, failed := call(t, sam, "delete_category", map[string]any{"id": made.Category.ID}, &again); !failed || again.Error.Code != model.ProblemNotFound {
		t.Fatalf("deleting twice gave %+v", again)
	}
}

func TestDeleteListsOnlyWhatThePersonCanSee(t *testing.T) {
	h := newHome(t)
	ctx := t.Context()
	cat := h.newCategory("Odds")
	nearby, old := h.idOf("Corner Grocer"), h.idOf("Winter Market")
	h.must(h.store.SetPurchaseCategory(ctx, nearby, &cat))
	h.must(h.store.SetPurchaseCategory(ctx, old, &cat))
	h.must(h.store.SetMerchantCategory(ctx, "Corner Grocer", &cat))
	h.must(h.store.SetMerchantCategory(ctx, "Winter Market", &cat))

	var gone categoryDeleted
	call(t, h.claude(h.sam.Email), "delete_category", map[string]any{"id": cat}, &gone)
	if len(gone.Purchases) != 1 || gone.Purchases[0].ID != nearby || gone.Purchases[0].Amount.Amount != "19.99" {
		t.Errorf("purchases listed: %+v", gone.Purchases)
	}
	if len(gone.Merchants) != 1 || gone.Merchants[0].Untrusted.Merchant != "Corner Grocer" {
		t.Errorf("merchants listed: %+v", gone.Merchants)
	}
	p, err := h.view.Purchase(ctx, h.alex, old)
	h.must(err)
	if p.Purchases[0].CategoryID == cat {
		t.Error("the category is still on the purchase Sam cannot see")
	}
}

func TestSettingPurchaseCategories(t *testing.T) {
	h := newHome(t)
	sam := h.claude(h.sam.Email)
	cat := h.newCategory("Odds")
	id := h.idOf("Corner Grocer")
	sets := func(category string) (purchasesChanged, bool) {
		var out purchasesChanged
		_, failed := call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": category}}}, &out)
		return out, failed
	}
	shown := func() model.Purchase {
		l, err := h.view.Purchase(t.Context(), h.sam, id)
		h.must(err)
		return l.Purchases[0]
	}
	h.must(h.store.SetMerchantCategory(t.Context(), "Corner Grocer", ptr(model.CategoryGroceries)))

	out, _ := sets(fmt.Sprint(cat))
	if len(out.Changed) != 1 || out.Changed[0].After == nil || out.Changed[0].After.Untrusted.Category != "Odds" || out.Changed[0].After.Source != "own" ||
		out.Changed[0].Before.Source != "merchant" {
		t.Errorf("own: %+v", out)
	}
	if out, _ = sets(fmt.Sprint(cat)); len(out.Unchanged) != 1 || len(out.Changed) != 0 {
		t.Errorf("the same twice: %+v", out)
	}
	if out, _ = sets("none"); len(out.Changed) != 1 || out.Changed[0].After.Source != "own-none" || shown().CategoryID != 0 {
		t.Errorf("none: %+v", out)
	}
	if out, _ = sets("merchant"); len(out.Changed) != 1 || out.Changed[0].After.Source != "merchant" || shown().CategoryID != model.CategoryGroceries {
		t.Errorf("merchant: %+v", out)
	}
	if out, _ = sets("merchant"); len(out.Unchanged) != 1 {
		t.Errorf("merchant twice: %+v", out)
	}
}

func TestPurchaseCategoriesCanBePutBackFromTheBeforeValues(t *testing.T) {
	h := newHome(t)
	ctx := t.Context()
	sam := h.claude(h.sam.Email)
	cat := h.newCategory("Odds")
	ownNone, following := h.idOf("Corner Grocer"), h.idOf("Harbour Bakery")
	h.must(h.store.SetMerchantCategory(ctx, "Corner Grocer", ptr(model.CategoryGroceries)))
	h.must(h.store.SetMerchantCategory(ctx, "Harbour Bakery", ptr(model.CategoryGroceries)))
	h.must(h.store.SetPurchaseCategory(ctx, ownNone, ptr(int64(0))))
	stored := func() []model.Purchase {
		var out []model.Purchase
		for _, id := range []string{ownNone, following} {
			l, err := h.view.Purchase(ctx, h.sam, id)
			h.must(err)
			out = append(out, l.Purchases[0])
		}
		return out
	}
	was := stored()

	var done purchasesChanged
	call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{
		{"purchase_id": ownNone, "category": fmt.Sprint(cat)}, {"purchase_id": following, "category": fmt.Sprint(cat)},
	}}, &done)
	if len(done.Changed) != 2 {
		t.Fatalf("change: %+v", done)
	}
	var undo []map[string]any
	for _, c := range done.Changed {
		undo = append(undo, map[string]any{"purchase_id": c.PurchaseID, "category": c.Before.Put})
	}
	call(t, sam, "set_purchase_categories", map[string]any{"changes": undo}, &purchasesChanged{})
	now := stored()
	for i := range was {
		if now[i].OwnCategory != was[i].OwnCategory || now[i].CategoryID != was[i].CategoryID {
			t.Errorf("purchase %d: was own=%v category=%d, now own=%v category=%d", i, was[i].OwnCategory, was[i].CategoryID, now[i].OwnCategory, now[i].CategoryID)
		}
	}
	if done.Changed[0].Before.Source != "own-none" || done.Changed[0].Before.Put != "none" || done.Changed[1].Before.Put != "merchant" {
		t.Errorf("before: %+v", done.Changed)
	}
}

func ptr[T any](v T) *T { return &v }

func TestPurchaseBeyondLookBackIsNotFoundLikeAnUnknownOne(t *testing.T) {
	h := newHome(t)
	cat := h.newCategory("Odds")
	old := h.idOf("Winter Market")
	var out purchasesChanged
	call(t, h.claude(h.sam.Email), "set_purchase_categories", map[string]any{"changes": []map[string]any{
		{"purchase_id": old, "category": fmt.Sprint(cat)}, {"purchase_id": "no-such-id", "category": fmt.Sprint(cat)},
		{"purchase_id": h.idOf("Corner Grocer"), "category": fmt.Sprint(cat)},
	}}, &out)
	if len(out.Failed) != 2 || out.Failed[0].Why != out.Failed[1].Why || len(out.Changed) != 1 {
		t.Fatalf("answer: %+v", out)
	}
	l, err := h.view.Purchase(t.Context(), h.alex, old)
	h.must(err)
	if l.Purchases[0].CategoryID == cat {
		t.Error("the purchase beyond the look-back was changed")
	}
}

func TestUnknownCategoryRefusesTheWholeCall(t *testing.T) {
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	var out refusal
	_, failed := call(t, h.claude(h.sam.Email), "set_purchase_categories", map[string]any{"changes": []map[string]any{
		{"purchase_id": id, "category": "none"}, {"purchase_id": id, "category": "9999"},
	}}, &out)
	if !failed || out.Error.Code != model.ProblemNotFound {
		t.Fatalf("answer: %+v", out)
	}
	if l, err := h.view.Purchase(t.Context(), h.sam, id); err != nil || l.Purchases[0].OwnCategory {
		t.Errorf("the first change went through: %+v %v", l, err)
	}
}

func TestMoreThanFiftyChangesChangeNothing(t *testing.T) {
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	changes := make([]map[string]any, maxChanges+1)
	for i := range changes {
		changes[i] = map[string]any{"purchase_id": id, "category": "none"}
	}
	var out refusal
	if _, failed := call(t, h.claude(h.sam.Email), "set_purchase_categories", map[string]any{"changes": changes}, &out); !failed || out.Error.Code != ProblemTooMany {
		t.Fatalf("answer: %+v", out)
	}
	if l, err := h.view.Purchase(t.Context(), h.sam, id); err != nil || l.Purchases[0].OwnCategory {
		t.Errorf("a change went through: %+v %v", l, err)
	}
}

func TestRenamingAMerchant(t *testing.T) {
	h := newHome(t)
	sam := h.claude(h.sam.Email)
	var out merchantRenamed
	call(t, sam, "rename_merchant", map[string]any{"merchant": "corner grocer", "name": "The Grocer"}, &out)
	if !out.Changed || out.Untrusted.Before != "" || out.Untrusted.After != "The Grocer" || out.Purchases != 1 {
		t.Fatalf("rename: %+v", out)
	}
	if l, err := h.view.Purchase(t.Context(), h.sam, h.idOf("Corner Grocer")); err != nil || l.Purchases[0].Name != "The Grocer" {
		t.Errorf("shown: %+v %v", l, err)
	}
	var back merchantRenamed
	call(t, sam, "rename_merchant", map[string]any{"merchant": "Corner Grocer", "name": ""}, &back)
	if !back.Changed || back.Untrusted.Before != "The Grocer" || back.Untrusted.After != "" {
		t.Errorf("revert: %+v", back)
	}
	var none refusal
	if _, failed := call(t, sam, "rename_merchant", map[string]any{"merchant": "Winter Market", "name": "Cold"}, &none); !failed || none.Error.Code != model.ProblemNotFound {
		t.Errorf("a shop out of reach gave %+v", none)
	}
	var long refusal
	if _, failed := call(t, sam, "rename_merchant", map[string]any{"merchant": "Corner Grocer", "name": "This name is far too long to be a shop"}, &long); !failed || long.Error.Code != model.ProblemBadRequest {
		t.Errorf("a long name gave %+v", long)
	}
}

func TestSettingAMerchantCategory(t *testing.T) {
	h := newHome(t)
	sam := h.claude(h.sam.Email)
	cat := h.newCategory("Odds")
	var out merchantDefault
	call(t, sam, "set_merchant_category", map[string]any{"merchant": "Corner Grocer", "category": fmt.Sprint(cat)}, &out)
	if !out.Changed || out.Before != nil || out.After == nil || out.After.ID != cat || out.Following != 1 {
		t.Fatalf("set: %+v", out)
	}
	var same merchantDefault
	if call(t, sam, "set_merchant_category", map[string]any{"merchant": "Corner Grocer", "category": fmt.Sprint(cat)}, &same); same.Changed {
		t.Errorf("the same default again: %+v", same)
	}
	var cleared merchantDefault
	call(t, sam, "set_merchant_category", map[string]any{"merchant": "Corner Grocer", "category": "none"}, &cleared)
	if !cleared.Changed || cleared.Before == nil || cleared.Before.ID != cat || cleared.After != nil {
		t.Errorf("clear: %+v", cleared)
	}
	var hidden refusal
	if _, failed := call(t, sam, "set_merchant_category", map[string]any{"merchant": "Winter Market", "category": fmt.Sprint(cat)}, &hidden); !failed || hidden.Error.Code != model.ProblemNotFound {
		t.Errorf("a shop out of reach gave %+v", hidden)
	}
}

func TestCategoryWriteToolsAreOffered(t *testing.T) {
	h := newHome(t)
	res, err := h.claude(h.sam.Email).ListTools(t.Context(), nil)
	h.must(err)
	offered := map[string]bool{}
	for _, tool := range res.Tools {
		offered[tool.Name] = tool.Annotations != nil && !tool.Annotations.ReadOnlyHint
	}
	for _, name := range []string{"create_category", "change_category", "delete_category", "set_purchase_categories", "rename_merchant", "set_merchant_category"} {
		if !offered[name] {
			t.Errorf("%s is not offered as a write tool", name)
		}
	}
}

func TestDeletingABuiltInCategoryCountsWhatCannotComeBack(t *testing.T) {
	h := newHome(t)
	sam := h.claude(h.sam.Email)
	coded := func(day model.Date, cents model.Cents) model.Entry {
		e := shop(bought(day, "2222", cents), "Fresh Mart")
		e.MerchantCode = "5411"
		return e
	}
	h.alsoRead(coded("2027-05-04", 1111), coded("2027-05-04", 2222))

	var gone categoryDeleted
	said, failed := call(t, sam, "delete_category", map[string]any{"id": model.CategoryGroceries}, &gone)
	if failed || gone.BankCoded != 2 {
		t.Fatalf("bank-coded purchases counted %d, failed %v", gone.BankCoded, failed)
	}
	if !strings.Contains(said, "cannot be put back") {
		t.Errorf("the answer does not say they cannot be put back: %s", said)
	}
	tools, err := sam.ListTools(t.Context(), nil)
	h.must(err)
	for _, tool := range tools.Tools {
		if tool.Name == "delete_category" && !strings.Contains(tool.Description, "cannot be put back") {
			t.Errorf("the description does not warn: %s", tool.Description)
		}
	}
}

func TestDeleteNamesEveryPurchaseThatCanBePutBack(t *testing.T) {
	h := newHome(t)
	cat := h.newCategory("Odds")
	var entries []model.Entry
	for i := range maxRows + 5 {
		entries = append(entries, shop(bought("2027-05-04", "2222", model.Cents(100+i)), "Bulk Shop"))
	}
	h.alsoRead(entries...)
	list, err := h.view.Purchases(t.Context(), h.sam, "", "")
	h.must(err)
	want := 0
	for _, p := range list.Purchases {
		if p.Merchant == "Bulk Shop" {
			h.must(h.store.SetPurchaseCategory(t.Context(), p.ID, &cat))
			want++
		}
	}
	if want != maxRows+5 {
		t.Fatalf("set %d purchases, want %d", want, maxRows+5)
	}

	var gone categoryDeleted
	said, _ := call(t, h.claude(h.sam.Email), "delete_category", map[string]any{"id": cat}, &gone)
	if len(gone.PurchaseIDs) != want || gone.PurchasesTotal != want {
		t.Errorf("ids %d, total %d, want %d", len(gone.PurchaseIDs), gone.PurchasesTotal, want)
	}
	if len(gone.Purchases) != maxRows || !strings.Contains(said, "Detail is given for the first") {
		t.Errorf("detail for %d, and the answer said: %s", len(gone.Purchases), said)
	}
}

func TestAnInternalFailureOfOnePurchaseIsLogged(t *testing.T) {
	n := &note{}
	ctx := context.WithValue(context.Background(), noteKey{}, n)
	cause := errors.New("disk is gone")
	why := (&tools{}).whyFailed(ctx, cause)
	if !errors.Is(n.err, cause) {
		t.Errorf("the error was not handed to the log: %v", n.err)
	}
	if strings.Contains(why, "disk") {
		t.Errorf("the person is told the store's words: %s", why)
	}
}

func TestAPurchaseNamedTwiceRefusesTheCall(t *testing.T) {
	h := newHome(t)
	sam := h.claude(h.sam.Email)
	id := h.idOf("Corner Grocer")
	h.must(h.store.SetMerchantCategory(t.Context(), "Corner Grocer", ptr(model.CategoryGroceries)))
	var out refusal
	_, failed := call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{
		{"purchase_id": id, "category": "none"}, {"purchase_id": id, "category": "merchant"},
	}}, &out)
	if !failed || out.Error.Code != model.ProblemBadRequest || out.Error.Field != "changes" {
		t.Fatalf("answer: %+v", out)
	}
	if l, err := h.view.Purchase(t.Context(), h.sam, id); err != nil || l.Purchases[0].OwnCategory {
		t.Errorf("a change went through: %+v %v", l, err)
	}
}

func TestSetPurchaseCategoriesSaysWhatPutIsFor(t *testing.T) {
	h := newHome(t)
	res, err := h.claude(h.sam.Email).ListTools(t.Context(), nil)
	h.must(err)
	for _, tool := range res.Tools {
		if tool.Name == "set_purchase_categories" && !strings.Contains(tool.Description, "put that purchase back") {
			t.Errorf("the description does not say what put is for: %s", tool.Description)
		}
	}
}

func TestAShopIsFoundByItsCustomNameToo(t *testing.T) {
	h := newHome(t)
	sam := h.claude(h.sam.Email)
	cat := h.newCategory("Odds")
	var named merchantRenamed
	call(t, sam, "rename_merchant", map[string]any{"merchant": "Corner Grocer", "name": "The Grocer"}, &named)

	var set merchantDefault
	call(t, sam, "set_merchant_category", map[string]any{"merchant": "the GROCER", "category": fmt.Sprint(cat)}, &set)
	if !set.Changed || set.Untrusted.Merchant != "Corner Grocer" || set.Following != 1 {
		t.Errorf("set by the custom name: %+v", set)
	}
	var back merchantRenamed
	call(t, sam, "rename_merchant", map[string]any{"merchant": "The Grocer", "name": ""}, &back)
	if !back.Changed || back.Untrusted.Merchant != "Corner Grocer" || back.Untrusted.Before != "The Grocer" || back.Untrusted.After != "" {
		t.Errorf("renamed by the custom name: %+v", back)
	}
}

func TestACustomNameShownByTwoShopsIsRefusedAndABankNameWins(t *testing.T) {
	h := newHome(t)
	ctx := t.Context()
	alex := h.claude(h.alex.Email)
	h.must(h.store.RenameMerchant(ctx, "Corner Grocer", "The Shop"))
	h.must(h.store.RenameMerchant(ctx, "Winter Market", "The Shop"))
	var two refusal
	if _, failed := call(t, alex, "rename_merchant", map[string]any{"merchant": "The Shop", "name": "Mine"}, &two); !failed || two.Error.Code != model.ProblemBadRequest || two.Error.Field != "merchant" {
		t.Errorf("a shared custom name gave %+v", two)
	}
	var setTwo refusal
	if _, failed := call(t, alex, "set_merchant_category", map[string]any{"merchant": "the shop", "category": "none"}, &setTwo); !failed || setTwo.Error.Code != model.ProblemBadRequest {
		t.Errorf("a shared custom name on a default gave %+v", setTwo)
	}

	// A custom name equal to another shop's bank name leaves that bank name to mean its own shop.
	h.must(h.store.RenameMerchant(ctx, "Winter Market", "Corner Grocer"))
	var one merchantRenamed
	call(t, alex, "rename_merchant", map[string]any{"merchant": "corner grocer", "name": "Mine"}, &one)
	if !one.Changed || one.Untrusted.Merchant != "Corner Grocer" {
		t.Errorf("the bank's name did not win: %+v", one)
	}
}

func TestCategoryIconsAreListedInTheInputSchema(t *testing.T) {
	h := newHome(t)
	sam := h.claude(h.sam.Email)
	res, err := sam.ListTools(t.Context(), nil)
	h.must(err)
	seen := 0
	for _, tool := range res.Tools {
		if tool.Name != "create_category" && tool.Name != "change_category" {
			continue
		}
		seen++
		data, err := json.Marshal(tool.InputSchema)
		h.must(err)
		var schema struct {
			Properties map[string]struct {
				Enum []string `json:"enum"`
			} `json:"properties"`
		}
		h.must(json.Unmarshal(data, &schema))
		if got := schema.Properties["icon"].Enum; !slices.Equal(got, model.CategoryIcons) {
			t.Errorf("%s lists icons %v", tool.Name, got)
		}
	}
	if seen != 2 {
		t.Fatalf("saw %d category tools", seen)
	}
}

func TestAnUnknownIconIsRefusedWithTheIconsThatExist(t *testing.T) {
	h := newHome(t)
	sam := h.claude(h.sam.Email)
	res, err := sam.CallTool(t.Context(), &sdk.CallToolParams{Name: "create_category", Arguments: map[string]any{"name": "Coffee", "icon": "coffee"}})
	text := ""
	if err != nil {
		text = err.Error()
	} else {
		for _, c := range res.Content {
			text += c.(*sdk.TextContent).Text
		}
	}
	if !strings.Contains(text, model.CategoryIcons[0]) || !strings.Contains(text, model.CategoryIcons[len(model.CategoryIcons)-1]) {
		t.Errorf("the refusal does not name the icons: %s", text)
	}
}

func TestDeleteSaysOthersLostItOnlyForAPersonWhoCannotSeeEverything(t *testing.T) {
	h := newHome(t)
	for _, c := range []struct {
		email  string
		hidden bool
	}{{h.sam.Email, true}, {h.alex.Email, false}} {
		cat := h.newCategory("Odds " + c.email[:3])
		var gone categoryDeleted
		said, _ := call(t, h.claude(c.email), "delete_category", map[string]any{"id": cat}, &gone)
		if got := strings.Contains(said, "cannot see"); got != c.hidden {
			t.Errorf("%s: %q", c.email, said)
		}
	}
}

func TestTheSentencesAgreeWithTheirCounts(t *testing.T) {
	h := newHome(t)
	sam := h.claude(h.sam.Email)
	cat := h.newCategory("Odds")
	said, _ := call(t, sam, "set_merchant_category", map[string]any{"merchant": "Corner Grocer", "category": fmt.Sprint(cat)}, &merchantDefault{})
	if want := fmt.Sprintf("now defaults to category %d", cat); !strings.Contains(said, want) || strings.Contains(said, "from it follow") {
		t.Errorf("default sentence: %s", said)
	}
	said, _ = call(t, sam, "rename_merchant", map[string]any{"merchant": "Corner Grocer", "name": "The Grocer"}, &merchantRenamed{})
	if strings.Contains(said, "1 purchase now") {
		t.Errorf("rename sentence: %s", said)
	}
}
