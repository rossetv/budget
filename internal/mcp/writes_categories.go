package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

// maxChanges is how many purchases one call may put a category on.
const maxChanges = 50

const shared = " This is a real change, shared by the whole household, not a draft."

// followsAtOnce completes "no purchase already there changed", which is true of the budget's purchases only.
const followsAtOnce = " This person's private purchases with no category of their own follow it at once."

const privateToo = " A purchase with private true (on an account that does not count) is changed the same way, and seen only by those who see that account."

func (t *tools) categoryWrites(s *sdk.Server) {
	writeSchema(s, "create_category", categorySchema(map[string]any{
		"name":   map[string]any{"type": "string", "description": "1 to 30 characters"},
		"income": map[string]any{"type": "boolean", "description": "true to add it to the list for money in; otherwise it goes on the spending list"},
	}, "name", "icon"), "Add a category, with an icon from the app's list of category icons. By default it goes on the spending list, which spending and refunds take; with income true it goes on the income list, which money in takes."+shared+" Any signed-in person may. The answer is the new category with its id, to use in set_purchase_categories and set_merchant_category.", false, t.createCategory)
	writeSchema(s, "change_category", categorySchema(map[string]any{
		"id":   map[string]any{"type": "integer", "description": "the category's id from list_categories"},
		"name": map[string]any{"type": "string", "description": "the new name, 1 to 30 characters"},
	}, "id"), "Rename a category on either list, change its icon, or both, by its id from list_categories."+shared+" Its purchases stay in it. The answer says what it was and what it is now; if nothing differs it says nothing changed.", false, t.changeCategory)
	write(s, "delete_category", "Delete a category of either list by its id from list_categories."+shared+" Every purchase that had it chosen for itself, and every shop that had it as its default, loses it, including ones this person cannot see. The answer lists the purchases this person can see that showed it (chosen for themselves or taken from their shop's default), of the budget and of accounts that do not count, and the shops they can see that had it as default. After create_category, put purchases back with set_purchase_categories, which changes only those purchases and never a shop's default, then use set_merchant_category to set each shop's default as you want it.", true, t.deleteCategory)
	write(s, "set_purchase_categories", fmt.Sprintf("Put a category on purchases, up to %d in one call, each by its id from a list of purchases. For each, category is a category id from list_categories as a string, \"none\" to make it uncategorised, or \"shop\" to take the purchase's own category away so that it follows its shop's default again. Spending and refunds take a category of the spending list, money in one of the income list (income true in list_categories); a purchase given one of the other list fails on its own with that said. Only the purchase itself changes: no shop's default ever moves and no other purchase of the shop is touched; set_merchant_category is how to change a shop's default. Each purchase shows who set its category as categorySource, and in before and after as source (person, claude, rule, frozen, shop or none), so a person's or a rule's pick can be seen before it is replaced.", maxChanges)+shared+privateToo+" Every category id is checked first and a wrong one refuses the whole call, as does naming one purchase twice. Then each purchase goes through on its own: the answer lists the ones changed with what each was and is now (category and source), the ones that already had it as their own, and the ones that failed with why (a purchase this person cannot see is reported as not found). Each before value's put is what to send as category to put that purchase back; putting back restores the category, recorded as Claude's pick.", false, t.setPurchaseCategories)
	write(s, "rename_merchant", "Set the name shown for a shop, for every purchase from it. merchant is the bank's own name for the shop as purchases show it; an empty name goes back to the bank's own."+shared+" The answer says the custom name before and after and how many of the budget's purchases that this person can see show it.", false, t.renameMerchant)
	write(s, "set_merchant_category", "Set what a shop's later purchases start with, by the bank's own name for it as purchases show it. category is a category id as a string, or \"none\" to remove it. With a spending category it is what the shop's spending starts with; with an income category it is what money in from that payer starts with, and it is refused for a shop this person sees no money in from. \"none\" removes the spending default, and the payer default too when one is stored. No purchase of the budget already there changes."+followsAtOnce+shared+" The answer says the category before and after.", false, t.setMerchantCategory)
}

type categoryRef struct {
	ID        int64   `json:"id"`
	Icon      string  `json:"icon"`
	Untrusted refName `json:"untrusted"`
}

type refName struct {
	Name string `json:"name"`
}

// categoryList gives every category of the household, which anyone may see.
func (t *tools) categoryList(ctx context.Context) ([]model.Category, error) {
	sum, err := t.view.CategorySummary(ctx, t.me, "", "")
	if err != nil {
		return nil, err
	}
	out := make([]model.Category, 0, len(sum.Categories))
	for _, c := range sum.Categories {
		out = append(out, c.Category)
	}
	return out, nil
}

func categoryByID(list []model.Category, id int64) (model.Category, bool) {
	i := slices.IndexFunc(list, func(c model.Category) bool { return c.ID == id })
	if i < 0 {
		return model.Category{}, false
	}
	return list[i], true
}

func refOf(c model.Category) categoryRef {
	return categoryRef{ID: c.ID, Icon: c.Icon, Untrusted: refName{shortened(c.Name)}}
}

// writeSchema is write for a tool whose input schema is given instead of read from its input type.
func writeSchema[In any](s *sdk.Server, name string, schema map[string]any, description string, destructive bool, run func(context.Context, In) (any, string, error)) {
	serve(s, &sdk.Tool{Name: name, Description: description, InputSchema: schema, Annotations: &sdk.ToolAnnotations{
		ReadOnlyHint: false, IdempotentHint: false, DestructiveHint: &destructive, OpenWorldHint: &no,
	}}, run)
}

func unknownIcon() error {
	return badInput{"icon", "icon must be one of: " + strings.Join(model.CategoryIcons, ", ") + "."}
}

// categorySchema is the input schema of the tools that take a category icon, with the app's icons as the
// choices; props are the other properties as JSON schema, and required the ones that must be given.
func categorySchema(props map[string]any, required ...string) map[string]any {
	props["icon"] = map[string]any{"type": "string", "enum": model.CategoryIcons, "description": "the category's icon"}
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

type newCategory struct {
	Name   string `json:"name" jsonschema:"1 to 30 characters"`
	Icon   string `json:"icon" jsonschema:"one of the app's category icons"`
	Income bool   `json:"income,omitempty" jsonschema:"true to add it to the list for money in"`
}

func (t *tools) createCategory(ctx context.Context, in newCategory) (any, string, error) {
	if !model.ValidIcon(in.Icon) {
		return nil, "", unknownIcon()
	}
	name, icon, err := model.CheckCategory(model.CategoryInput{Name: in.Name, Icon: in.Icon})
	if err != nil {
		return nil, "", err
	}
	add := t.store.AddCategory
	if in.Income {
		add = t.store.AddIncomeCategory
	}
	if err := add(ctx, name, icon); err != nil {
		return nil, "", err
	}
	list, err := t.categoryList(ctx)
	if err != nil {
		return nil, "", err
	}
	for _, c := range list {
		if strings.EqualFold(c.Name, name) {
			return map[string]categoryRef{"category": refOf(c)}, fmt.Sprintf("Added the category with id %d.", c.ID), nil
		}
	}
	return nil, "", fmt.Errorf("the new category is not in the list")
}

type categoryChange struct {
	ID   int64   `json:"id" jsonschema:"the category's id from list_categories"`
	Name *string `json:"name,omitempty" jsonschema:"the new name, 1 to 30 characters"`
	Icon *string `json:"icon,omitempty" jsonschema:"the new icon, one of the app's category icons"`
}

type categoryChanged struct {
	Before  categoryRef `json:"before"`
	After   categoryRef `json:"after"`
	Changed bool        `json:"changed"`
}

func (t *tools) changeCategory(ctx context.Context, in categoryChange) (any, string, error) {
	if in.Name == nil && in.Icon == nil {
		return nil, "", badInput{"name", "give a new name, a new icon, or both."}
	}
	list, err := t.categoryList(ctx)
	if err != nil {
		return nil, "", err
	}
	before, ok := categoryByID(list, in.ID)
	if !ok {
		return nil, "", model.ErrNoCategory
	}
	want := model.CategoryInput{Name: before.Name, Icon: before.Icon}
	if in.Name != nil {
		want.Name = *in.Name
	}
	if in.Icon != nil {
		if !model.ValidIcon(*in.Icon) {
			return nil, "", unknownIcon()
		}
		want.Icon = *in.Icon
	}
	name, icon, err := model.CheckCategory(want)
	if err != nil {
		return nil, "", err
	}
	after := model.Category{ID: before.ID, Name: name, Icon: icon}
	out := categoryChanged{Before: refOf(before), After: refOf(after)}
	if after == before {
		return out, "Nothing changed: the category already has that name and icon.", nil
	}
	if err := t.store.RenameCategory(ctx, in.ID, name, icon); err != nil {
		return nil, "", err
	}
	out.Changed = true
	return out, fmt.Sprintf("Changed the category with id %d.", before.ID), nil
}

type categoryID struct {
	ID int64 `json:"id" jsonschema:"the category's id from list_categories"`
}

type lostPurchase struct {
	ID        string     `json:"id"`
	Date      model.Date `json:"date"`
	Amount    money      `json:"amount"`
	Untrusted lostNames  `json:"untrusted"`
}

type lostNames struct {
	Name string `json:"name"`
}

type lostMerchant struct {
	Untrusted lostShop `json:"untrusted"`
}

type lostShop struct {
	Merchant string `json:"merchant"`
	Name     string `json:"name"`
}

type categoryDeleted struct {
	Deleted        categoryRef    `json:"deleted"`
	Purchases      []lostPurchase `json:"purchases"`      // the visible ones that showed it
	PurchasesTotal int            `json:"purchasesTotal"` // how many of them
	PurchaseIDs    []string       `json:"purchaseIds"`    // every one of them, though Purchases stops early
	Merchants      []lostMerchant `json:"merchants"`      // the visible shops that had it as default
}

func (t *tools) deleteCategory(ctx context.Context, in categoryID) (any, string, error) {
	list, err := t.categoryList(ctx)
	if err != nil {
		return nil, "", err
	}
	c, ok := categoryByID(list, in.ID)
	if !ok {
		return nil, "", model.ErrNoCategory
	}
	all, err := t.view.FindAll(ctx, t.me, view.Filter{CategoryID: in.ID})
	if err != nil {
		return nil, "", err
	}
	// Only this person's own view of the accounts that do not count: nothing may tell of anyone else's.
	private, currency, err := t.view.Private(ctx, t.me, func(model.Entry) bool { return true })
	if err != nil {
		return nil, "", err
	}
	sum, err := t.view.MerchantSummary(ctx, t.me, "", "")
	if err != nil {
		return nil, "", err
	}
	out := categoryDeleted{Deleted: refOf(c), Purchases: []lostPurchase{}, PurchaseIDs: []string{}, Merchants: []lostMerchant{}}
	lost := func(f model.Purchase, cur model.Currency) {
		if f.CategoryID != c.ID {
			return
		}
		if f.Currency != nil {
			cur = *f.Currency
		}
		out.PurchasesTotal++
		out.PurchaseIDs = append(out.PurchaseIDs, f.ID)
		if len(out.Purchases) < maxRows {
			out.Purchases = append(out.Purchases, lostPurchase{ID: f.ID, Date: f.Date, Amount: amount(f.Amount, cur), Untrusted: lostNames{shortened(f.Name)}})
		}
	}
	for _, f := range all.Purchases {
		lost(f.Purchase, all.Currency)
	}
	for _, f := range private {
		lost(f, currency)
	}
	for _, m := range sum.Merchants {
		if m.CategoryID == in.ID {
			shop := lostShop{Merchant: shortened(m.Merchant), Name: shortened(m.Merchant)}
			if m.Custom != "" {
				shop.Name = shortened(m.Custom)
			}
			out.Merchants = append(out.Merchants, lostMerchant{shop})
		}
	}
	if err := t.store.RemoveCategory(ctx, in.ID); err != nil {
		return nil, "", err
	}
	said := fmt.Sprintf("Deleted the category with id %d. It was shown by %s and the default of %s that this person can see; after create_category, put purchases back with set_purchase_categories, which changes only the purchases, then set each shop's default as wanted with set_merchant_category.",
		c.ID, plural(out.PurchasesTotal, "purchase"), plural(len(out.Merchants), "shop"))
	if t.me.LookBack != model.LookBackEverything {
		said += " Purchases this person cannot see may also have lost it; they are not listed."
	}
	if out.PurchasesTotal > len(out.Purchases) {
		said += fmt.Sprintf(" Detail is given for the first %d purchases only; purchaseIds holds all %d.", len(out.Purchases), out.PurchasesTotal)
	}
	return out, said, nil
}

type purchaseChange struct {
	PurchaseID string `json:"purchase_id" jsonschema:"the purchase's id, from a list of purchases"`
	Category   string `json:"category" jsonschema:"a category id as a string, \"none\", or \"shop\" to follow the shop's default again"`
}

type purchaseChanges struct {
	Changes []purchaseChange `json:"changes" jsonschema:"the purchases and the category each is to have"`
}

type categoryState struct {
	Untrusted  stateName `json:"untrusted"`
	CategoryID int64     `json:"categoryId"`
	Source     string    `json:"source"` // who set it: person, claude, rule, frozen, shop or none
	Put        string    `json:"put"`    // the category to pass to put it back as it is: an id, "none" or "shop"
}

type stateName struct {
	Category string `json:"category"` // empty when it has none
}

// hasOwnRow tells whether the purchase has a category of its own, set by someone, and not the shop's.
func hasOwnRow(p model.Purchase) bool {
	switch view.SourceOf(p) {
	case "person", "claude", "rule", "frozen":
		return true
	}
	return false
}

// mineOrClaudes tells whether a person or Claude set the purchase's own category, which a rule or a freeze did not.
func mineOrClaudes(p model.Purchase) bool {
	s := view.SourceOf(p)
	return s == "person" || s == "claude"
}

func stateOf(p model.Purchase) categoryState {
	put := "shop"
	if hasOwnRow(p) {
		put = "none"
		if p.CategoryID != 0 {
			put = strconv.FormatInt(p.CategoryID, 10)
		}
	}
	return categoryState{Untrusted: stateName{shortened(p.Category)}, CategoryID: p.CategoryID, Source: string(view.SourceOf(p)), Put: put}
}

type changedPurchase struct {
	PurchaseID string         `json:"purchase_id"`
	Before     categoryState  `json:"before"`
	After      *categoryState `json:"after,omitempty"`
}

type failedPurchase struct {
	PurchaseID string `json:"purchase_id"`
	Why        string `json:"why"`
}

type purchasesChanged struct {
	Changed   []changedPurchase `json:"changed"`
	Unchanged []string          `json:"unchanged"`
	Failed    []failedPurchase  `json:"failed"`
}

// toShop is the category value that takes a purchase's own category away so that it follows its shop again.
const toShop = "shop"

// pick reads a category choice: 0 is none, otherwise an id.
func pick(field, s string) (int64, error) {
	if s == "none" {
		return 0, nil
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, badInput{field, `category is a category id as a string, "none", or "shop".`}
	}
	return id, nil
}

func (t *tools) setPurchaseCategories(ctx context.Context, in purchaseChanges) (any, string, error) {
	if len(in.Changes) == 0 {
		return nil, "", badInput{"changes", "give at least one change."}
	}
	if len(in.Changes) > maxChanges {
		return nil, "", tooMany{fmt.Sprintf("At most %d purchases can be changed in one call, and nothing was changed: send them in groups.", maxChanges)}
	}
	list, err := t.categoryList(ctx)
	if err != nil {
		return nil, "", err
	}
	wants := make([]int64, len(in.Changes))
	for i, c := range in.Changes {
		if len(c.PurchaseID) == 0 || len(c.PurchaseID) > 200 {
			return nil, "", badInput{"changes", "each change needs the id of a purchase."}
		}
		if c.Category == toShop {
			continue
		}
		if wants[i], err = pick("changes", c.Category); err != nil {
			return nil, "", err
		}
		if wants[i] != 0 {
			if _, ok := categoryByID(list, wants[i]); !ok {
				return nil, "", model.ErrNoCategory
			}
		}
	}
	ids := make([]string, len(in.Changes))
	for i, c := range in.Changes {
		ids[i] = c.PurchaseID
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			return nil, "", badInput{"changes", "each purchase can be named only once in a call, and nothing was changed."}
		}
		seen[id] = true
	}
	found, err := t.lookup(ctx, ids)
	if err != nil {
		return nil, "", err
	}
	out := purchasesChanged{Changed: []changedPurchase{}, Unchanged: []string{}, Failed: []failedPurchase{}}
	for i, c := range in.Changes {
		if found[i].Found == nil {
			out.Failed = append(out.Failed, failedPurchase{c.PurchaseID, "No such purchase."})
			continue
		}
		cur, pick := found[i].Found.Purchase, wants[i]
		own := hasOwnRow(cur)
		var err error
		switch {
		case c.Category == toShop && !own, c.Category != toShop && mineOrClaudes(cur) && cur.CategoryID == pick:
			out.Unchanged = append(out.Unchanged, c.PurchaseID)
			continue
		case c.Category == toShop:
			err = t.store.ClearPurchaseCategory(ctx, c.PurchaseID)
		default:
			err = t.store.SetPurchaseCategoryOnly(ctx, c.PurchaseID, pick, model.SourceClaude)
		}
		if err != nil {
			out.Failed = append(out.Failed, failedPurchase{c.PurchaseID, t.whyFailed(ctx, err)})
			continue
		}
		out.Changed = append(out.Changed, changedPurchase{PurchaseID: c.PurchaseID, Before: stateOf(cur)})
	}
	if len(out.Changed) > 0 {
		changedIDs := make([]string, len(out.Changed))
		for i, c := range out.Changed {
			changedIDs[i] = c.PurchaseID
		}
		if now, err := t.lookup(ctx, changedIDs); err == nil {
			for i := range out.Changed {
				if now[i].Found != nil {
					st := stateOf(now[i].Found.Purchase)
					out.Changed[i].After = &st
				}
			}
		}
	}
	said := fmt.Sprintf("Changed %s, %d already had it, %d failed.", plural(len(out.Changed), "purchase"), len(out.Unchanged), len(out.Failed))
	if len(out.Changed) == 0 && len(out.Failed) == 0 {
		said = "Nothing changed: every purchase already had it."
	}
	return out, said, nil
}

// lookup is View.PurchasesByID with the purchases of accounts that do not count, which this person may change
// too. A row of a counted account that the budget leaves out stays unfound: a change to it would be shared.
func (t *tools) lookup(ctx context.Context, ids []string) ([]view.Lookup, error) {
	found, err := t.view.PurchasesByID(ctx, t.me, ids)
	if err != nil {
		return nil, err
	}
	missing := map[string]bool{}
	for _, l := range found {
		if l.Found == nil {
			missing[l.ID] = true
		}
	}
	if len(missing) == 0 {
		return found, nil
	}
	private, _, err := t.view.Private(ctx, t.me, func(e model.Entry) bool { return missing[e.ID()] })
	if err != nil {
		return nil, err
	}
	for _, p := range private {
		for i := range found {
			if found[i].ID == p.ID {
				found[i].Found = &view.Found{Purchase: p, Source: view.SourceOf(p)}
			}
		}
	}
	return found, nil
}

// whyFailed says why one purchase failed. A purchase this person cannot see and one that does not exist are
// told the same way, so that nobody learns which it was. An internal failure goes to the log as a call's own
// would, once.
func (t *tools) whyFailed(ctx context.Context, err error) string {
	p := problemOf(err)
	if p.Code == model.ProblemInternal {
		if n, ok := ctx.Value(noteKey{}).(*note); ok && n.err == nil {
			n.err = err
		}
	}
	if errors.Is(err, model.ErrWrongList) {
		return "That category is on the other list: spending and refunds take a spending category, money in an income category."
	}
	if p.Code == model.ProblemOutOfReach || p.Code == model.ProblemNotFound {
		return "No such purchase."
	}
	return p.Message
}

type merchantRename struct {
	Merchant string `json:"merchant" jsonschema:"the bank's own name for the shop, as purchases show it in merchant"`
	Name     string `json:"name" jsonschema:"the name to show, 1 to 30 characters; empty goes back to the bank's own name"`
}

type merchantName struct {
	Merchant string `json:"merchant"`
}

type renamedNames struct {
	Merchant string `json:"merchant"`
	Before   string `json:"before"` // the custom name; empty when the bank's own showed
	After    string `json:"after"`
}

type merchantRenamed struct {
	Untrusted renamedNames `json:"untrusted"`
	Purchases int          `json:"purchases"` // this person's purchases from it
	Changed   bool         `json:"changed"`
}

// merchantRow gives the shop's row among what this person may see, and not-found when there is none. The
// shop may be named by the bank's name or by its custom one.
func (t *tools) merchantRow(ctx context.Context, merchant string) (view.MerchantRow, error) {
	key, seen, err := t.view.ResolveMerchant(ctx, t.me, merchant)
	if err != nil {
		return view.MerchantRow{}, err
	}
	if !seen {
		return view.MerchantRow{}, model.ErrNotFound
	}
	sum, err := t.view.MerchantSummary(ctx, t.me, "", "")
	if err != nil {
		return view.MerchantRow{}, err
	}
	i := slices.IndexFunc(sum.Merchants, func(m view.MerchantRow) bool { return m.Key == key })
	if i < 0 {
		return view.MerchantRow{}, model.ErrNotFound
	}
	return sum.Merchants[i], nil
}

func (t *tools) renameMerchant(ctx context.Context, in merchantRename) (any, string, error) {
	name := strings.TrimSpace(in.Name)
	if name != "" {
		var err error
		if name, err = model.CheckName(name); err != nil {
			return nil, "", err
		}
	}
	row, err := t.merchantRow(ctx, in.Merchant)
	if err != nil {
		return nil, "", err
	}
	out := merchantRenamed{Untrusted: renamedNames{shortened(row.Merchant), shortened(row.Custom), shortened(name)}, Purchases: row.Count}
	if row.Custom == name {
		return out, "Nothing changed: it already shows that name.", nil
	}
	if err := t.store.RenameMerchant(ctx, row.Merchant, name); err != nil {
		return nil, "", err
	}
	out.Changed = true
	said := fmt.Sprintf("The new name now shows on %s.", plural(row.Count, "purchase"))
	if name == "" {
		said = fmt.Sprintf("The bank's own name now shows on %s.", plural(row.Count, "purchase"))
	}
	return out, said, nil
}

type merchantCategory struct {
	Merchant string `json:"merchant" jsonschema:"the bank's own name for the shop, as purchases show it in merchant"`
	Category string `json:"category" jsonschema:"a category id as a string, or \"none\" to remove the default"`
}

type merchantDefault struct {
	Untrusted merchantName `json:"untrusted"`
	Before    *categoryRef `json:"before"` // null when it had no default
	After     *categoryRef `json:"after"`
	Changed   bool         `json:"changed"`
}

func (t *tools) setMerchantCategory(ctx context.Context, in merchantCategory) (any, string, error) {
	want, err := pick("category", in.Category)
	if err != nil {
		return nil, "", err
	}
	list, err := t.categoryList(ctx)
	if err != nil {
		return nil, "", err
	}
	var after *categoryRef
	if want != 0 {
		c, ok := categoryByID(list, want)
		if !ok {
			return nil, "", model.ErrNoCategory
		}
		r := refOf(c)
		after = &r
		if c.Income {
			return t.setPayerCategory(ctx, in.Merchant, want, after, list)
		}
	}
	var payer *int64
	if want == 0 {
		d, seen, err := t.view.MerchantDefaults(ctx, t.me, in.Merchant)
		if err != nil {
			return nil, "", err
		}
		if seen && d.Payer != nil {
			if d.Shop == 0 {
				if err := t.store.SetPayerCategory(ctx, d.Key, nil); err != nil {
					return nil, "", err
				}
				out := merchantDefault{Untrusted: merchantName{shortened(in.Merchant)}, Before: payerRef(list, d.Payer), Changed: true}
				return out, "Money in from this payer now starts uncategorised; none of the budget's already there changed." + followsAtOnce, nil
			}
			payer = d.Payer
		}
	}
	row, err := t.merchantRow(ctx, in.Merchant)
	if err != nil {
		return nil, "", err
	}
	var before *categoryRef
	if c, ok := categoryByID(list, row.CategoryID); ok {
		r := refOf(c)
		before = &r
	}
	out := merchantDefault{Untrusted: merchantName{shortened(row.Merchant)}, Before: before, After: after}
	if row.CategoryID == want {
		return out, "Nothing changed: it already starts with that category.", nil
	}
	var remembered *int64
	if want != 0 {
		remembered = &want
	}
	if err := t.store.SetMerchantCategory(ctx, row.Merchant, remembered); err != nil {
		return nil, "", err
	}
	out.Changed = true
	if after == nil {
		said := "The shop's later purchases start uncategorised; none of the budget's already there changed." + followsAtOnce
		if payer != nil {
			if err := t.store.SetPayerCategory(ctx, row.Key, nil); err != nil {
				return nil, "", err
			}
			said = "The shop's later purchases and the money in from it both start uncategorised; none of the budget's already there changed." + followsAtOnce
		}
		return out, said, nil
	}
	return out, fmt.Sprintf("The shop's later purchases start with the category with id %d; none of the budget's already there changed.", after.ID) + followsAtOnce, nil
}

// setPayerCategory sets the income category that money in from a payer starts with. A shop the person sees
// no money in from has no payer default to set.
func (t *tools) setPayerCategory(ctx context.Context, merchant string, want int64, after *categoryRef, list []model.Category) (any, string, error) {
	d, seen, err := t.view.MerchantDefaults(ctx, t.me, merchant)
	if err != nil {
		return nil, "", err
	}
	if !seen {
		return nil, "", model.ErrNotFound
	}
	if !d.HasPaid {
		return nil, "", &model.FieldError{Field: "category", Message: "That shop has no money in from it, so an income category does not apply: use a spending category for it."}
	}
	out := merchantDefault{Untrusted: merchantName{shortened(merchant)}, Before: payerRef(list, d.Payer), After: after}
	if d.Payer != nil && *d.Payer == want {
		return out, "Nothing changed: money in from this payer already starts with that category.", nil
	}
	if err := t.store.SetPayerCategory(ctx, d.Key, &want); err != nil {
		return nil, "", err
	}
	out.Changed = true
	return out, fmt.Sprintf("Money in from this payer later starts with the income category with id %d; none of the budget's already there changed.", want) + followsAtOnce, nil
}

func payerRef(list []model.Category, id *int64) *categoryRef {
	if id == nil {
		return nil
	}
	c, ok := categoryByID(list, *id)
	if !ok {
		return nil
	}
	r := refOf(c)
	return &r
}
