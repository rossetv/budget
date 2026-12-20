package mcp

import (
	"context"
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

func (t *tools) categoryWrites(s *sdk.Server) {
	writeSchema(s, "create_category", categorySchema(map[string]any{
		"name": map[string]any{"type": "string", "description": "1 to 30 characters"},
	}, "name", "icon"), "Add a category to the household's categories, with an icon from the app's list of category icons."+shared+" Any signed-in person may. The answer is the new category with its id, to use in set_purchase_categories and set_merchant_category.", false, t.createCategory)
	writeSchema(s, "change_category", categorySchema(map[string]any{
		"id":   map[string]any{"type": "integer", "description": "the category's id from list_categories"},
		"name": map[string]any{"type": "string", "description": "the new name, 1 to 30 characters"},
	}, "id"), "Rename a category, change its icon, or both, by its id from list_categories."+shared+" Its purchases stay in it. The answer says what it was and what it is now; if nothing differs it says nothing changed.", false, t.changeCategory)
	write(s, "delete_category", "Delete a category by its id from list_categories."+shared+" Every purchase that had it chosen for itself, and every shop that had it as its default, loses it, including ones this person cannot see. The answer lists, of those, the purchases this person can see whose own category it was and the shops they can see that had it as default, so they can be put back with create_category, set_purchase_categories and set_merchant_category. Deleting a built-in category also uncategorises the purchases that showed it from the bank's own code; those cannot be put back, because a category made again gets a new id, and the answer counts the ones this person can see.", true, t.deleteCategory)
	write(s, "set_purchase_categories", fmt.Sprintf("Put a category on purchases, up to %d in one call, each by its id from a list of purchases. For each, category is a category id from list_categories as a string, \"none\" to make it uncategorised even if its shop has a default, or \"merchant\" to drop the choice made for it so that it follows its shop's default and the bank's code.", maxChanges)+shared+" Every category id is checked first and a wrong one refuses the whole call, as does naming one purchase twice. Then each purchase goes through on its own: the answer lists the ones changed with what each was and is now, the ones that already had it, and the ones that failed with why (a purchase this person cannot see is reported as not found). Each before value's put is what to send as category to put that purchase back.", false, t.setPurchaseCategories)
	write(s, "rename_merchant", "Set the name shown for a shop, for every purchase from it. merchant is the bank's own name for the shop as purchases show it; an empty name goes back to the bank's own."+shared+" The answer says the custom name before and after and how many of this person's purchases show it.", false, t.renameMerchant)
	write(s, "set_merchant_category", "Set the default category of a shop, by the bank's own name for it as purchases show it. category is a category id as a string, or \"none\" to remove the default. Purchases from it that have a category of their own keep it."+shared+" The answer says the default before and after and how many of this person's purchases now follow it.", false, t.setMerchantCategory)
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
	Name string `json:"name" jsonschema:"1 to 30 characters"`
	Icon string `json:"icon" jsonschema:"one of the app's category icons"`
}

func (t *tools) createCategory(ctx context.Context, in newCategory) (any, string, error) {
	if !model.ValidIcon(in.Icon) {
		return nil, "", unknownIcon()
	}
	name, icon, err := model.CheckCategory(model.CategoryInput{Name: in.Name, Icon: in.Icon})
	if err != nil {
		return nil, "", err
	}
	if err := t.store.AddCategory(ctx, name, icon); err != nil {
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
	Purchases      []lostPurchase `json:"purchases"`      // the visible ones whose own category it was
	PurchasesTotal int            `json:"purchasesTotal"` // how many of them
	PurchaseIDs    []string       `json:"purchaseIds"`    // every one of them, though Purchases stops early
	BankCoded      int            `json:"bankCoded"`      // visible purchases that showed it from the bank's code, which cannot be put back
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
	sum, err := t.view.MerchantSummary(ctx, t.me, "", "")
	if err != nil {
		return nil, "", err
	}
	out := categoryDeleted{Deleted: refOf(c), Purchases: []lostPurchase{}, PurchaseIDs: []string{}, Merchants: []lostMerchant{}}
	shown, basis := all.Purchases, all.Basis
	for _, f := range shown {
		if f.Source == view.SourceBank {
			out.BankCoded++
		}
		if !f.OwnCategory {
			continue
		}
		out.PurchasesTotal++
		out.PurchaseIDs = append(out.PurchaseIDs, f.ID)
		if len(out.Purchases) < maxRows {
			out.Purchases = append(out.Purchases, lostPurchase{ID: f.ID, Date: f.Date, Amount: amount(f.Amount, basis.Currency), Untrusted: lostNames{shortened(f.Name)}})
		}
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
	said := fmt.Sprintf("Deleted the category with id %d. It was chosen for %s and was the default of %s; these can be put back with create_category, set_purchase_categories and set_merchant_category.",
		c.ID, plural(out.PurchasesTotal, "purchase"), plural(len(out.Merchants), "shop"))
	if t.me.LookBack != model.LookBackEverything {
		said += " Purchases this person cannot see may also have lost it; they are not listed."
	}
	if out.PurchasesTotal > len(out.Purchases) {
		said += fmt.Sprintf(" Detail is given for the first %d purchases only; purchaseIds holds all %d.", len(out.Purchases), out.PurchasesTotal)
	}
	if out.BankCoded > 0 {
		said += fmt.Sprintf(" Purchases that showed it from the bank's own merchant code: %d. They are now uncategorised and cannot be put back, because a category made again gets a new id.", out.BankCoded)
	}
	return out, said, nil
}

type purchaseChange struct {
	PurchaseID string `json:"purchase_id" jsonschema:"the purchase's id, from a list of purchases"`
	Category   string `json:"category" jsonschema:"a category id as a string, or \"none\", or \"merchant\""`
}

type purchaseChanges struct {
	Changes []purchaseChange `json:"changes" jsonschema:"the purchases and the category each is to have"`
}

type categoryState struct {
	Untrusted  stateName `json:"untrusted"`
	CategoryID int64     `json:"categoryId"`
	Source     string    `json:"source"` // own, own-none, merchant, bank or none
	Put        string    `json:"put"`    // the category to pass to put it back as it is
}

type stateName struct {
	Category string `json:"category"` // empty when it has none
}

func stateOf(p model.Purchase) categoryState {
	put := "merchant"
	switch {
	case p.OwnCategory && p.CategoryID == 0:
		put = "none"
	case p.OwnCategory:
		put = strconv.FormatInt(p.CategoryID, 10)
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

// pick reads a category choice: nil follows the shop, a pointer to 0 is none, otherwise an id.
func pick(field, s string, merchantOK bool) (*int64, error) {
	switch s {
	case "none":
		zero := int64(0)
		return &zero, nil
	case "merchant":
		if merchantOK {
			return nil, nil
		}
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		what := `a category id as a string, or "none"`
		if merchantOK {
			what += `, or "merchant"`
		}
		return nil, badInput{field, "category is " + what + "."}
	}
	return &id, nil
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
	wants := make([]*int64, len(in.Changes))
	for i, c := range in.Changes {
		if len(c.PurchaseID) == 0 || len(c.PurchaseID) > 200 {
			return nil, "", badInput{"changes", "each change needs the id of a purchase."}
		}
		if wants[i], err = pick("changes", c.Category, true); err != nil {
			return nil, "", err
		}
		if wants[i] != nil && *wants[i] != 0 {
			if _, ok := categoryByID(list, *wants[i]); !ok {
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
	found, err := t.view.PurchasesByID(ctx, t.me, ids)
	if err != nil {
		return nil, "", err
	}
	out := purchasesChanged{Changed: []changedPurchase{}, Unchanged: []string{}, Failed: []failedPurchase{}}
	for i, c := range in.Changes {
		if found[i].Found == nil {
			out.Failed = append(out.Failed, failedPurchase{c.PurchaseID, "No such purchase."})
			continue
		}
		cur, want := found[i].Found.Purchase, wants[i]
		if want == nil && !cur.OwnCategory || want != nil && cur.OwnCategory && cur.CategoryID == *want {
			out.Unchanged = append(out.Unchanged, c.PurchaseID)
			continue
		}
		if err := t.store.SetPurchaseCategory(ctx, c.PurchaseID, want); err != nil {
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
		if now, err := t.view.PurchasesByID(ctx, t.me, changedIDs); err == nil {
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
	Following int          `json:"following"` // this person's purchases from it without a category of their own
	Changed   bool         `json:"changed"`
}

func (t *tools) setMerchantCategory(ctx context.Context, in merchantCategory) (any, string, error) {
	want, err := pick("category", in.Category, false)
	if err != nil {
		return nil, "", err
	}
	if want != nil && *want == 0 {
		want = nil
	}
	list, err := t.categoryList(ctx)
	if err != nil {
		return nil, "", err
	}
	var after *categoryRef
	if want != nil {
		c, ok := categoryByID(list, *want)
		if !ok {
			return nil, "", model.ErrNoCategory
		}
		r := refOf(c)
		after = &r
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
	mine, err := t.view.FindAll(ctx, t.me, view.Filter{Merchant: row.Merchant})
	if err != nil {
		return nil, "", err
	}
	following := 0
	if after != nil {
		for _, f := range mine.Purchases {
			if !f.OwnCategory {
				following++
			}
		}
	}
	out := merchantDefault{Untrusted: merchantName{shortened(row.Merchant)}, Before: before, After: after, Following: following}
	if row.CategoryID == 0 && want == nil || want != nil && row.CategoryID == *want {
		return out, "Nothing changed: it already has that default.", nil
	}
	if err := t.store.SetMerchantCategory(ctx, row.Merchant, want); err != nil {
		return nil, "", err
	}
	out.Changed = true
	if after == nil {
		return out, "Removed the shop's default category.", nil
	}
	return out, fmt.Sprintf("The shop now defaults to category %d. Purchases that follow it: %d.", after.ID, following), nil
}
