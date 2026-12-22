package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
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
	h.must(h.store.SetPurchaseCategory(ctx, nearby, cat))
	h.must(h.store.SetPurchaseCategory(ctx, old, cat))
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
	sets := func(category string) purchasesChanged {
		var out purchasesChanged
		call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": category}}}, &out)
		return out
	}
	shown := func() model.Purchase {
		l, err := h.view.Purchase(t.Context(), h.sam, id)
		h.must(err)
		return l.Purchases[0]
	}

	out := sets(fmt.Sprint(cat))
	if len(out.Changed) != 1 || out.Changed[0].After == nil || out.Changed[0].After.Untrusted.Category != "Odds" || out.Changed[0].After.Source != "claude" ||
		out.Changed[0].Before.Source != "none" || out.Changed[0].Before.Put != "shop" {
		t.Errorf("own: %+v", out)
	}
	if out = sets(fmt.Sprint(cat)); len(out.Unchanged) != 1 || len(out.Changed) != 0 {
		t.Errorf("the same twice: %+v", out)
	}
	if out = sets("none"); len(out.Changed) != 1 || out.Changed[0].After.Source != "claude" || out.Changed[0].Before.Put != fmt.Sprint(cat) || shown().CategoryID != 0 {
		t.Errorf("none: %+v", out)
	}
	var bad refusal
	if _, failed := call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": "merchant"}}}, &bad); !failed || bad.Error.Code != model.ProblemBadRequest {
		t.Errorf("a follow-the-shop choice gave %+v", bad)
	}
}

func TestPurchaseCategoriesCanBePutBackFromTheBeforeValues(t *testing.T) {
	h := newHome(t)
	ctx := t.Context()
	sam := h.claude(h.sam.Email)
	cat, was := h.newCategory("Odds"), h.newCategory("Was")
	plain, picked := h.idOf("Corner Grocer"), h.idOf("Harbour Bakery")
	h.must(h.store.SetPurchaseCategory(ctx, picked, was))
	shown := func() []int64 {
		var out []int64
		for _, id := range []string{plain, picked} {
			l, err := h.view.Purchase(ctx, h.alex, id)
			h.must(err)
			out = append(out, l.Purchases[0].CategoryID)
		}
		return out
	}
	before := shown()

	var done purchasesChanged
	call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{
		{"purchase_id": plain, "category": fmt.Sprint(cat)}, {"purchase_id": picked, "category": fmt.Sprint(cat)},
	}}, &done)
	if len(done.Changed) != 2 {
		t.Fatalf("change: %+v", done)
	}
	var undo []map[string]any
	for _, c := range done.Changed {
		undo = append(undo, map[string]any{"purchase_id": c.PurchaseID, "category": c.Before.Put})
	}
	call(t, sam, "set_purchase_categories", map[string]any{"changes": undo}, &purchasesChanged{})
	if now := shown(); now[0] != before[0] || now[1] != before[1] {
		t.Errorf("was %v, now %v", before, now)
	}
}

func (h *home) shopDefault(merchant string) int64 {
	row, err := (&tools{view: h.view, me: h.alex}).merchantRow(h.t.Context(), merchant)
	h.must(err)
	return row.CategoryID
}

// follower sets Corner Grocer's default and reads in a new purchase of the shop, which follows that default.
func (h *home) follower(def int64, amount model.Cents) string {
	ctx := h.t.Context()
	known := map[string]bool{}
	list, err := h.view.Purchases(ctx, h.alex, "", "")
	h.must(err)
	for _, p := range list.Purchases {
		known[p.ID] = true
	}
	h.must(h.store.SetMerchantCategory(ctx, "Corner Grocer", &def))
	h.alsoRead(shop(bought("2027-05-05", "2222", amount), "Corner Grocer"))
	list, err = h.view.Purchases(ctx, h.alex, "", "")
	h.must(err)
	for _, p := range list.Purchases {
		if !known[p.ID] && p.Merchant == "Corner Grocer" {
			return p.ID
		}
	}
	h.t.Fatal("no new purchase")
	return ""
}

func (h *home) purchaseNow(id string) model.Purchase {
	l, err := h.view.Purchase(h.t.Context(), h.alex, id)
	h.must(err)
	return l.Purchases[0]
}

func TestAPersonsPickSetToTheSameCategoryIsUnchangedAndStaysTheirs(t *testing.T) {
	h := newHome(t)
	cat := h.newCategory("Odds")
	id := h.idOf("Corner Grocer")
	h.must(h.store.SetPurchaseCategory(t.Context(), id, cat))
	var out purchasesChanged
	call(t, h.claude(h.sam.Email), "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": fmt.Sprint(cat)}}}, &out)
	if len(out.Unchanged) != 1 || len(out.Changed) != 0 {
		t.Fatalf("answer: %+v", out)
	}
	if got := h.purchaseNow(id).CategorySet; got != "person" {
		t.Errorf("set by %q, want person", got)
	}
}

func TestAShopFollowingPurchasePickedTheSameCategoryBecomesClaudes(t *testing.T) {
	h := newHome(t)
	cat := h.newCategory("Odds")
	id := h.follower(cat, 777)
	if got := h.purchaseNow(id); got.CategoryID != cat || got.CategorySet != "shop" {
		t.Fatalf("setup: %d %q", got.CategoryID, got.CategorySet)
	}
	var out purchasesChanged
	call(t, h.claude(h.sam.Email), "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": fmt.Sprint(cat)}}}, &out)
	if len(out.Changed) != 1 || out.Changed[0].Before.Source != "shop" || out.Changed[0].After == nil || out.Changed[0].After.Source != "claude" {
		t.Fatalf("answer: %+v", out)
	}
}

func TestPicksOfOneShopMoveNeitherTheShopsDefaultNorOtherPurchases(t *testing.T) {
	h := newHome(t)
	cat, was := h.newCategory("Odds"), h.newCategory("Was")
	first := h.follower(was, 777)
	twin := h.follower(was, 888)
	var out purchasesChanged
	call(t, h.claude(h.sam.Email), "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": first, "category": fmt.Sprint(cat)}}}, &out)
	if len(out.Changed) != 1 {
		t.Fatalf("answer: %+v", out)
	}
	if got := h.shopDefault("Corner Grocer"); got != was {
		t.Errorf("the shop's default moved to %d, want %d", got, was)
	}
	if p := h.purchaseNow(twin); p.CategoryID != was || p.CategorySet != "shop" {
		t.Errorf("the other purchase changed: %d %q", p.CategoryID, p.CategorySet)
	}
}

func TestShopGivesAPurchaseBackToItsShopAndPutValuesRoundTrip(t *testing.T) {
	h := newHome(t)
	ctx := t.Context()
	sam := h.claude(h.sam.Email)
	cat, was := h.newCategory("Odds"), h.newCategory("Was")
	plain, picked := h.follower(was, 777), h.idOf("Harbour Bakery")
	h.must(h.store.SetPurchaseCategory(ctx, picked, was))
	type state struct {
		cat int64
		set string
	}
	read := func() []state {
		var out []state
		for _, id := range []string{plain, picked} {
			p := h.purchaseNow(id)
			out = append(out, state{p.CategoryID, p.CategorySet})
		}
		return out
	}
	before := read()
	var done purchasesChanged
	call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{
		{"purchase_id": plain, "category": fmt.Sprint(cat)}, {"purchase_id": picked, "category": "none"},
	}}, &done)
	if len(done.Changed) != 2 {
		t.Fatalf("change: %+v", done)
	}
	var undo []map[string]any
	for _, c := range done.Changed {
		undo = append(undo, map[string]any{"purchase_id": c.PurchaseID, "category": c.Before.Put})
	}
	if undo[0]["category"] != "shop" || undo[1]["category"] != fmt.Sprint(was) {
		t.Fatalf("put values: %v", undo)
	}
	call(t, sam, "set_purchase_categories", map[string]any{"changes": undo}, &purchasesChanged{})
	// A put value restores the category and where it came from, except that a person's pick put back is Claude's.
	before[1].set = "claude"
	if now := read(); now[0] != before[0] || now[1] != before[1] {
		t.Errorf("was %v, now %v", before, now)
	}
	var again purchasesChanged
	call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": plain, "category": "shop"}}}, &again)
	if len(again.Unchanged) != 1 {
		t.Errorf("shop on a purchase with no own category: %+v", again)
	}
}

func TestPickingNoneIsClaudesOwnAndUnchangedTheSecondTime(t *testing.T) {
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	sam := h.claude(h.sam.Email)
	var out purchasesChanged
	call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": "none"}}}, &out)
	if len(out.Changed) != 1 || out.Changed[0].After.Source != "claude" || out.Changed[0].After.Put != "none" {
		t.Fatalf("answer: %+v", out)
	}
	out = purchasesChanged{}
	call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": "none"}}}, &out)
	if len(out.Unchanged) != 1 {
		t.Errorf("second time: %+v", out)
	}
}

func TestSetPurchaseCategoriesAnswersWithNoShopsList(t *testing.T) {
	h := newHome(t)
	cat := h.newCategory("Odds")
	var out map[string]any
	call(t, h.claude(h.sam.Email), "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": h.idOf("Corner Grocer"), "category": fmt.Sprint(cat)}}}, &out)
	if _, has := out["shops"]; has || len(out) == 0 {
		t.Errorf("answer: %v", out)
	}
}

func TestAPurchaseDescriptionSaysItsReceiptKind(t *testing.T) {
	h := newHome(t)
	id := h.idOf("Corner Grocer")
	_, err := h.store.SetReceipt(t.Context(), id, []byte("\xff\xd8\xff\xe0 pretend photo \xff\xd9"))
	h.must(err)
	var out struct {
		Purchase struct {
			ReceiptKind string `json:"receiptKind"`
		} `json:"purchase"`
	}
	call(t, h.claude(h.sam.Email), "get_purchase", map[string]any{"id": id}, &out)
	if out.Purchase.ReceiptKind != "photo" {
		t.Errorf("receiptKind %q", out.Purchase.ReceiptKind)
	}
}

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
	if l, err := h.view.Purchase(t.Context(), h.sam, id); err != nil || l.Purchases[0].CategoryID != 0 {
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
	if l, err := h.view.Purchase(t.Context(), h.sam, id); err != nil || l.Purchases[0].CategoryID != 0 {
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
	if !out.Changed || out.Before != nil || out.After == nil || out.After.ID != cat {
		t.Fatalf("set: %+v", out)
	}
	if l, err := h.view.Purchase(t.Context(), h.sam, h.idOf("Corner Grocer")); err != nil || l.Purchases[0].CategoryID == cat {
		t.Errorf("the purchase already there took the shop's category: %+v %v", l, err)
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
			h.must(h.store.SetPurchaseCategory(t.Context(), p.ID, cat))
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
	var out refusal
	_, failed := call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{
		{"purchase_id": id, "category": "none"}, {"purchase_id": id, "category": "none"},
	}}, &out)
	if !failed || out.Error.Code != model.ProblemBadRequest || out.Error.Field != "changes" {
		t.Fatalf("answer: %+v", out)
	}
	if l, err := h.view.Purchase(t.Context(), h.sam, id); err != nil || l.Purchases[0].CategoryID != 0 {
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
	if !set.Changed || set.Untrusted.Merchant != "Corner Grocer" {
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
	if want := fmt.Sprintf("start with the category with id %d", cat); !strings.Contains(said, want) {
		t.Errorf("default sentence: %s", said)
	}
	said, _ = call(t, sam, "rename_merchant", map[string]any{"merchant": "Corner Grocer", "name": "The Grocer"}, &merchantRenamed{})
	if strings.Contains(said, "1 purchase now") {
		t.Errorf("rename sentence: %s", said)
	}
}

func TestAnIncomeCategoryCanBeAddedRenamedAndRemoved(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	sam := h.claude(h.sam.Email)
	icon := model.CategoryIcons[0]
	var made categoryAnswer
	call(t, sam, "create_category", map[string]any{"name": "Wages", "icon": icon, "income": true}, &made)
	var list struct {
		Categories []struct {
			ID     int64 `json:"id"`
			Income bool  `json:"income"`
		} `json:"categories"`
	}
	call(t, sam, "list_categories", nil, &list)
	var onIncome bool
	for _, c := range list.Categories {
		if c.ID == made.Category.ID {
			onIncome = c.Income
		}
	}
	if !onIncome {
		t.Fatalf("the new category is not on the income list: %+v", list)
	}
	var renamed categoryAnswer
	call(t, sam, "change_category", map[string]any{"id": made.Category.ID, "name": "Pay"}, &renamed)
	if !renamed.Changed || renamed.After.Untrusted.Name != "Pay" {
		t.Errorf("rename: %+v", renamed)
	}
	var gone categoryDeleted
	if _, failed := call(t, sam, "delete_category", map[string]any{"id": made.Category.ID}, &gone); failed || gone.Deleted.ID != made.Category.ID {
		t.Errorf("delete: %+v", gone)
	}
}

// salaryEntry is money in from one payer.
func salaryEntry() model.Entry {
	salary := bought("2027-05-03", "", 250000)
	salary.Kind, salary.Credit, salary.Card = model.EntryTransfer, true, model.Card{}
	salary.Creditor, salary.Debtor, salary.Reference = model.Party{}, model.Party{Name: "Example Employer"}, "in-salary"
	return salary
}

func (h *home) incomeCategory(name string) int64 {
	h.t.Helper()
	h.must(h.store.AddIncomeCategory(h.t.Context(), name, model.CategoryIcons[0]))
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

func TestACategoryOfTheOtherListFailsThatPurchaseOnlyAndSaysWhy(t *testing.T) {
	t.Parallel()
	h := newHome(t, salaryEntry())
	alex := h.claude(h.alex.Email)
	income, spend := h.incomeCategory("Wages"), h.newCategory("Odds")
	pay, grocer, bakery := h.idOf("Example Employer"), h.idOf("Corner Grocer"), h.idOf("Harbour Bakery")
	var out purchasesChanged
	call(t, alex, "set_purchase_categories", map[string]any{"changes": []map[string]any{
		{"purchase_id": pay, "category": fmt.Sprint(spend)},
		{"purchase_id": grocer, "category": fmt.Sprint(income)},
		{"purchase_id": bakery, "category": fmt.Sprint(spend)},
	}}, &out)
	if len(out.Failed) != 2 || len(out.Changed) != 1 || out.Changed[0].PurchaseID != bakery || !strings.Contains(out.Failed[0].Why, "other list") {
		t.Fatalf("answer: %+v", out)
	}
	var ok purchasesChanged
	call(t, alex, "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": pay, "category": fmt.Sprint(income)}}}, &ok)
	if len(ok.Changed) != 1 {
		t.Errorf("an income category on money in: %+v", ok)
	}
}

func TestAnIncomeCategoryOnAShopIsThePayersDefaultForLaterMoneyIn(t *testing.T) {
	t.Parallel()
	h := newHome(t, salaryEntry())
	alex := h.claude(h.alex.Email)
	income := h.incomeCategory("Wages")
	var out merchantDefault
	if _, failed := call(t, alex, "set_merchant_category", map[string]any{"merchant": "Example Employer", "category": fmt.Sprint(income)}, &out); failed || !out.Changed || out.After == nil || out.After.ID != income {
		t.Fatalf("set: %+v failed %v", out, failed)
	}
	first := h.idOf("Example Employer")
	later := salaryEntry()
	later.BookingDate, later.Reference = "2027-05-04", "in-salary-2"
	h.alsoRead(later)
	all, err := h.view.Purchases(t.Context(), h.alex, "", "")
	h.must(err)
	for _, p := range all.Purchases {
		if p.Merchant == "Example Employer" && p.ID != first && p.CategoryID != income {
			t.Errorf("the later pay took category %d, want %d", p.CategoryID, income)
		}
	}
}

func TestAnIncomeCategoryOnAShopWithNoMoneyInIsRefused(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	income := h.incomeCategory("Wages")
	var out refusal
	_, failed := call(t, h.claude(h.alex.Email), "set_merchant_category", map[string]any{"merchant": "Corner Grocer", "category": fmt.Sprint(income)}, &out)
	if !failed || out.Error.Code != model.ProblemBadRequest {
		t.Fatalf("answer %+v failed %v", out, failed)
	}
	d, _, err := h.view.MerchantDefaults(t.Context(), h.alex, "Corner Grocer")
	h.must(err)
	if d.Payer != nil {
		t.Errorf("a payer default was stored: %d", *d.Payer)
	}
}

func TestSettingThePayerCategoryTwiceReportsTheStoredOneAndNoChange(t *testing.T) {
	t.Parallel()
	h := newHome(t, salaryEntry())
	alex := h.claude(h.alex.Email)
	wages, bonus := h.incomeCategory("Wages"), h.incomeCategory("Bonus")
	set := func(id int64) merchantDefault {
		var out merchantDefault
		call(t, alex, "set_merchant_category", map[string]any{"merchant": "Example Employer", "category": fmt.Sprint(id)}, &out)
		return out
	}
	if first := set(wages); first.Before != nil || !first.Changed {
		t.Fatalf("first: %+v", first)
	}
	if same := set(wages); same.Changed || same.Before == nil || same.Before.ID != wages {
		t.Errorf("same again: %+v", same)
	}
	if moved := set(bonus); !moved.Changed || moved.Before == nil || moved.Before.ID != wages {
		t.Errorf("moved: %+v", moved)
	}
}

func TestNoneClearsAPayerDefaultAndBothWhenBothAreStored(t *testing.T) {
	t.Parallel()
	h := newHome(t, salaryEntry())
	alex := h.claude(h.alex.Email)
	wages := h.incomeCategory("Wages")
	var out merchantDefault
	call(t, alex, "set_merchant_category", map[string]any{"merchant": "Example Employer", "category": fmt.Sprint(wages)}, &out)
	if _, failed := call(t, alex, "set_merchant_category", map[string]any{"merchant": "Example Employer", "category": "none"}, &out); failed || !out.Changed || out.Before == nil || out.Before.ID != wages {
		t.Fatalf("clear: %+v failed %v", out, failed)
	}
	if d, _, err := h.view.MerchantDefaults(t.Context(), h.alex, "Example Employer"); err != nil || d.Payer != nil {
		t.Errorf("payer default left: %+v %v", d, err)
	}

	// A merchant with money in and a shop default: none clears both.
	both := salaryEntry()
	both.BookingDate, both.Reference = "2027-05-05", "in-refund"
	both.Credit, both.Debtor = false, model.Party{}
	both.Creditor = model.Party{Name: "Example Employer"}
	h.alsoRead(both)
	spend := h.newCategory("Odds")
	call(t, alex, "set_merchant_category", map[string]any{"merchant": "Example Employer", "category": fmt.Sprint(spend)}, &out)
	call(t, alex, "set_merchant_category", map[string]any{"merchant": "Example Employer", "category": fmt.Sprint(wages)}, &out)
	call(t, alex, "set_merchant_category", map[string]any{"merchant": "Example Employer", "category": "none"}, &out)
	if d, _, err := h.view.MerchantDefaults(t.Context(), h.alex, "Example Employer"); err != nil || d.Payer != nil || d.Shop != 0 {
		t.Errorf("defaults left: %+v %v", d, err)
	}
}

func TestAnIncomeDefaultForAPayerBeyondTheLookBackIsNotFound(t *testing.T) {
	t.Parallel()
	old := salaryEntry()
	old.BookingDate, old.Reference = "2026-12-12", "in-old"
	old.Debtor = model.Party{Name: "Old Employer"}
	h := newHome(t, old)
	income := h.incomeCategory("Wages")
	var out refusal
	_, failed := call(t, h.claude(h.sam.Email), "set_merchant_category", map[string]any{"merchant": "Old Employer", "category": fmt.Sprint(income)}, &out)
	if !failed || out.Error.Code != model.ProblemNotFound {
		t.Fatalf("answer %+v failed %v", out, failed)
	}
	if d, _, err := h.view.MerchantDefaults(t.Context(), h.alex, "Old Employer"); err != nil || d.Payer != nil {
		t.Errorf("stored for a hidden payer: %+v %v", d, err)
	}
}

func TestARulesOrFrozenPickSetToTheSameCategoryIsRewrittenAsClaudes(t *testing.T) {
	h := newHome(t)
	cat := h.newCategory("Odds")
	id := h.idOf("Corner Grocer")
	r, err := h.store.CreateRule(t.Context(), model.CategoryRule{Contains: "grocer", Band: model.BandAny, Category: cat})
	h.must(err)
	_, err = h.store.ApplyRule(t.Context(), r.ID, []string{id})
	h.must(err)
	if got := h.purchaseNow(id); got.CategoryID != cat || got.CategorySet != "rule" {
		t.Fatalf("setup: %d %q", got.CategoryID, got.CategorySet)
	}
	var out purchasesChanged
	call(t, h.claude(h.sam.Email), "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": fmt.Sprint(cat)}}}, &out)
	if len(out.Changed) != 1 || out.Changed[0].Before.Source != "rule" || out.Changed[0].After == nil || out.Changed[0].After.Source != "claude" {
		t.Fatalf("answer: %+v", out)
	}
}

func TestAFrozenPickConfirmedWithTheSameCategoryIsRewrittenAsClaudes(t *testing.T) {
	h := newHome(t)
	cat, other := h.newCategory("Odds"), h.newCategory("Ends")
	id := h.follower(cat, 1234)
	h.must(h.store.SetMerchantCategory(t.Context(), "Corner Grocer", &other))
	if got := h.purchaseNow(id); got.CategoryID != cat || got.CategorySet != "frozen" {
		t.Fatalf("setup: %d %q", got.CategoryID, got.CategorySet)
	}
	var out purchasesChanged
	call(t, h.claude(h.sam.Email), "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": fmt.Sprint(cat)}}}, &out)
	if len(out.Changed) != 1 || out.Changed[0].Before.Source != "frozen" || out.Changed[0].After == nil || out.Changed[0].After.Source != "claude" {
		t.Fatalf("answer: %+v", out)
	}
}

func TestSetPurchaseCategoriesDescriptionNamesTheSourceFieldsAndHowPuttingBackIsRecorded(t *testing.T) {
	h := newHome(t)
	res, err := h.claude(h.sam.Email).ListTools(t.Context(), nil)
	h.must(err)
	for _, tool := range res.Tools {
		if tool.Name != "set_purchase_categories" {
			continue
		}
		if strings.Contains(tool.Description, "categorySet") || !strings.Contains(tool.Description, "categorySource") ||
			!strings.Contains(tool.Description, "recorded as Claude's pick") {
			t.Errorf("description: %s", tool.Description)
		}
	}
}

// readCounter counts how often the statements are read.
type readCounter struct {
	model.Store
	reads atomic.Int32
}

func (c *readCounter) SeenEntries(ctx context.Context, p model.Person, spans []model.AccountSpan) ([]model.SeenEntry, error) {
	c.reads.Add(1)
	return c.Store.SeenEntries(ctx, p, spans)
}

func TestTheStatementsAreReadOnceForAllThePurchasesTheBudgetDoesNotHold(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.samsOwn()
	counter := &readCounter{Store: h.store}
	v := view.New(counter, func() time.Time { return noon })
	srv := httptest.NewServer(New(v, h.find, Changes{Store: h.store}, access.New(team, audiences), slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	h.url = srv.URL

	var out exclusionsChanged
	call(t, h.claude("sam@example.com"), "set_exclusions", map[string]any{"changes": []map[string]any{
		{"id": id, "excluded": true}, {"id": "no-such-1", "excluded": true}, {"id": "no-such-2", "excluded": true},
	}}, &out)
	if n := counter.reads.Load(); n != 1 || len(out.Failed) != 3 || out.Failed[0].Why == out.Failed[1].Why || out.Failed[1].Why != out.Failed[2].Why {
		t.Errorf("%d reads, %+v", n, out.Failed)
	}
}

func TestDeletingACategoryListsThePrivatePurchasesOfWhoeverDeletesItOnly(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := h.samsOwn()
	sam, alex := h.claude("sam@example.com"), h.claude("alex@example.com")
	for email, cs := range map[string]*sdk.ClientSession{"sam": sam, "alex": alex} {
		cat := h.newCategory("Flowers of " + email)
		var done purchasesChanged
		call(t, sam, "set_purchase_categories", map[string]any{"changes": []map[string]any{{"purchase_id": id, "category": fmtID(cat)}}}, &done)
		var out categoryDeleted
		call(t, cs, "delete_category", map[string]any{"id": cat}, &out)
		want := 0
		if email == "sam" {
			want = 1
		}
		if out.PurchasesTotal != want || len(out.PurchaseIDs) != want || len(out.Purchases) != want ||
			want == 1 && (out.PurchaseIDs[0] != id || out.Purchases[0].Amount.Amount != "7.00") {
			t.Errorf("%s is told %+v", email, out)
		}
	}
}
