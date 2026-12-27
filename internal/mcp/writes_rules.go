package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

// maxShownChanges keeps a preview short; the counts say the rest.
const maxShownChanges = 20

func (t *tools) ruleWrites(s *sdk.Server) {
	const private = " This person's private purchases with no category of their own or from their shop show a new rule's category at once, past or not, and are not counted."
	const draft = "contains is the text a purchase's name must contain; band is any, under or over (over includes the amount); amount is in major units, a decimal string such as \"20.00\", in this person's currency (the account's when there is no exchange rate), and is left out for any; category is a spending category's id, from list_categories."
	write(s, "preview_category_rule", "Say what a new rule would do, or with id what a change to that rule would, without saving it, to the budget's purchases that this person can see: how many it matches, which would change category (with the one they show now), how many are already in the category, and how many are kept because someone picked their category or a rule above takes them. It refuses what saving would: a rule identical to another, or one an earlier rule always takes first."+private+" "+draft, false, t.previewRule)
	write(s, "create_category_rule", "Make a rule that puts a category on purchases whose name contains a text; it is tried after the rules already there, and new purchases are given its category from now on. "+draft+" past true also gives it to the budget's purchases already there that this person can see, but never one whose category a person picked, nor one an earlier rule takes. Deleting the rule later does not undo that: the purchases keep the category, and the answer lists no ids to put them back by. So call preview_category_rule first, and when past purchases would change, tell the person how many and confirm with them before you create it with past true. The answer says what changed and the order of the rules after."+private+shared, false, t.createRule)
	write(s, "update_category_rule", "Change one category rule in place, keeping its position: id is the rule's, and every other field is given again as it should be. "+draft+" past true also gives the category to the budget's purchases already there, as create_category_rule does, so call preview_category_rule with the id first and confirm with the person. Purchases the rule categorised before and no longer takes keep their category. The answer says the rule before and after and what changed."+private+shared, false, t.updateRule)
	write(s, "reorder_category_rules", "Put the category rules in a new order, first tried first: ids is every rule's id, each once, as list_category_rules gives them. It refuses an order that would leave a rule nothing to take. The answer says the order before and after."+shared, false, t.reorderRules)
	write(s, "delete_category_rule", "Delete one category rule by its id. The budget's purchases it already gave a category keep it, but this person's private ones that showed it only because of the rule no longer do; new purchases are no longer given it. Say what will change and ask the person to confirm first."+shared, true, t.deleteRule)
}

type ruleIn struct {
	Contains string  `json:"contains" jsonschema:"the text a purchase's name must contain"`
	Band     string  `json:"band" jsonschema:"any, under or over"`
	Amount   *string `json:"amount,omitempty" jsonschema:"major units as a decimal string; leave out for any"`
	Category int64   `json:"category" jsonschema:"a spending category's id"`
	Past     bool    `json:"past,omitempty" jsonschema:"also give the category to purchases already there"`
}

type rulePreviewIn struct {
	ruleIn
	ID int64 `json:"id,omitempty" jsonschema:"the rule being changed, to preview the change"`
}

type ruleUpdateIn struct {
	ruleIn
	ID int64 `json:"id" jsonschema:"the rule's id, from list_category_rules"`
}

type shownChange struct {
	Date      model.Date `json:"date"`
	From      int64      `json:"from"` // the category it shows now, 0 for none
	Untrusted struct {
		Name string `json:"name"`
	} `json:"untrusted"`
}

type rulePreviewed struct {
	Matches int           `json:"matches"`
	Same    int           `json:"same"`
	Kept    int           `json:"kept"`
	Changes int           `json:"changes"`
	Shown   []shownChange `json:"shown"`
	// Limited says the counts are of what this person can see; older purchases are left as they are.
	Limited bool `json:"limited,omitempty"`
}

func previewOf(p model.RulePreview) rulePreviewed {
	out := rulePreviewed{Matches: p.Matches, Same: p.Same, Kept: p.Kept, Changes: p.Change, Shown: []shownChange{}}
	for _, c := range p.Changes[:min(len(p.Changes), maxShownChanges)] {
		s := shownChange{Date: c.Purchase.Date, From: c.From}
		s.Untrusted.Name = shortened(c.Purchase.Name)
		out.Shown = append(out.Shown, s)
	}
	return out
}

// draftOf reads a draft; the view checks the rest and names the field at fault.
func (t *tools) draftOf(ctx context.Context, in ruleIn) (model.RuleDraft, error) {
	d := model.RuleDraft{Contains: in.Contains, Band: model.RuleBand(in.Band), Category: in.Category, Past: in.Past}
	if in.Amount != nil {
		page, err := t.view.Rules(ctx, t.me)
		if err != nil {
			return d, err
		}
		decimals := page.Currency.Decimals
		d.Currency = page.Currency.Code
		if page.Currency.Code == "" {
			decimals = 2
		}
		if d.Amount, err = cents("amount", in.Amount, decimals); err != nil {
			return d, err
		}
	}
	return d, nil
}

func (t *tools) previewRule(ctx context.Context, in rulePreviewIn) (any, string, error) {
	d, err := t.draftOf(ctx, in.ruleIn)
	if err != nil {
		return nil, "", err
	}
	d.ID = in.ID
	p, err := t.view.PreviewRule(ctx, t.me, d)
	if err != nil {
		return nil, "", err
	}
	page, err := t.view.Rules(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	out := previewOf(p)
	out.Limited = page.Limited
	return out, fmt.Sprintf("Would match %s%s: %d would change, %d are already so, %d are kept.", plural(p.Matches, "purchase"), within(page.Limited), p.Change, p.Same, p.Kept), nil
}

type ruleCreated struct {
	Rule    ruleRow       `json:"rule"`
	Preview rulePreviewed `json:"preview"`
	Applied bool          `json:"applied"` // the purchases that would change were changed
	Order   []int64       `json:"order"`   // every rule's id, first tried first, after
}

func (t *tools) createRule(ctx context.Context, in ruleIn) (any, string, error) {
	d, err := t.draftOf(ctx, in)
	if err != nil {
		return nil, "", err
	}
	rule, p, err := t.view.CreateRule(ctx, t.me, d)
	failed := err != nil && rule.ID != 0
	if err != nil && !failed {
		return nil, "", err
	}
	page, err := t.view.Rules(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	shown := previewOf(p)
	shown.Limited = page.Limited
	out := ruleCreated{Rule: savedRow(rule, page), Preview: shown, Applied: in.Past && !failed, Order: ruleOrder(page.Rules)}
	said := fmt.Sprintf("Rule %d made, tried last.", rule.ID)
	if failed {
		// The rule exists, so a second create_category_rule would make a twin: to try again, delete it first.
		said += " Putting it on past purchases failed, so they may be unchanged. To try again, delete_category_rule this one and make it again."
	} else if in.Past {
		said += fmt.Sprintf(" %s%s changed. Deleting the rule does not put them back.", plural(p.Change, "past purchase"), within(page.Limited))
	}
	return out, said, nil
}

type ruleUpdated struct {
	Before  ruleRow       `json:"before"`
	Rule    ruleRow       `json:"rule"`
	Preview rulePreviewed `json:"preview"`
	Applied bool          `json:"applied"`
}

func (t *tools) updateRule(ctx context.Context, in ruleUpdateIn) (any, string, error) {
	page, err := t.view.Rules(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	i := slices.IndexFunc(page.Rules, func(r model.CategoryRule) bool { return r.ID == in.ID })
	if i < 0 {
		return nil, "", model.ErrNotFound
	}
	before := ruleRowOf(page.Rules[i], i+1, page)
	d, err := t.draftOf(ctx, in.ruleIn)
	if err != nil {
		return nil, "", err
	}
	d.ID = in.ID
	rule, p, err := t.view.UpdateRule(ctx, t.me, d)
	failed := err != nil && rule.ID != 0
	if err != nil && !failed {
		return nil, "", err
	}
	page, err = t.view.Rules(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	shown := previewOf(p)
	shown.Limited = page.Limited
	out := ruleUpdated{Before: before, Rule: savedRow(rule, page), Preview: shown, Applied: in.Past && !failed}
	said := fmt.Sprintf("Rule %d changed.", rule.ID)
	if failed {
		said += " Putting it on past purchases failed, so they may be unchanged. To try again, call update_category_rule again."
	} else if in.Past {
		said += fmt.Sprintf(" %s%s changed.", plural(p.Change, "past purchase"), within(page.Limited))
	}
	return out, said, nil
}

// savedRow is a rule just saved, as the list now has it.
func savedRow(rule model.CategoryRule, page model.RulesPage) ruleRow {
	for i, r := range page.Rules {
		if r.ID == rule.ID {
			return ruleRowOf(r, i+1, page)
		}
	}
	return ruleRowOf(rule, len(page.Rules), page)
}

// within says the figures leave out what the person cannot see.
func within(limited bool) string {
	if limited {
		return " of the budget's that this person can see"
	}
	return ""
}

// ruleRowOf is the rule as list_category_rules shows it, at the place given (1 is tried first).
func ruleRowOf(r model.CategoryRule, place int, page model.RulesPage) ruleRow {
	row := ruleRow{ID: r.ID, Position: place, Band: string(r.Band), Category: r.Category, Past: r.Past}
	if r.Amount != nil && r.Band != model.BandAny {
		m := both(*r.Amount, page.Currency, r.Own, accountCurrency(page.Rate))
		row.Amount = &m
	}
	row.Untrusted.Contains = shortened(r.Contains)
	for _, c := range page.Categories {
		if c.ID == r.Category {
			row.Untrusted.Category = shortened(c.Name)
		}
	}
	return row
}

func ruleOrder(rules []model.CategoryRule) []int64 {
	ids := make([]int64, len(rules))
	for i, r := range rules {
		ids[i] = r.ID
	}
	return ids
}

type reorderIn struct {
	IDs []int64 `json:"ids" jsonschema:"every rule's id, each once, first tried first"`
}

type reordered struct {
	Before []int64 `json:"before"`
	After  []int64 `json:"after"`
}

func (t *tools) reorderRules(ctx context.Context, in reorderIn) (any, string, error) {
	page, err := t.view.Rules(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	before := ruleOrder(page.Rules)
	if len(in.IDs) == 0 {
		return nil, "", badInput{"ids", "give every rule's id, each once."}
	}
	if err := t.store.ReorderRules(ctx, in.IDs); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, "", badInput{"ids", "ids must be every rule's id, each once, as list_category_rules gives them."}
		}
		return nil, "", err
	}
	page, err = t.view.Rules(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	return reordered{Before: before, After: ruleOrder(page.Rules)}, "The rules are in the new order.", nil
}

type ruleDeleteIn struct {
	ID int64 `json:"id" jsonschema:"the rule's id, from list_category_rules"`
}

type ruleDeleted struct {
	Before ruleRow `json:"before"`
	Order  []int64 `json:"order"` // every rule's id after
}

func (t *tools) deleteRule(ctx context.Context, in ruleDeleteIn) (any, string, error) {
	page, err := t.view.Rules(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	var gone *ruleRow
	for i, r := range page.Rules {
		if r.ID == in.ID {
			row := ruleRowOf(r, i+1, page)
			gone = &row
		}
	}
	if gone == nil {
		return nil, "", model.ErrNotFound
	}
	if err := t.store.DeleteRule(ctx, in.ID); err != nil {
		return nil, "", err
	}
	page, err = t.view.Rules(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	return ruleDeleted{Before: *gone, Order: ruleOrder(page.Rules)}, "The rule is deleted. The budget's purchases it already gave a category keep it; private ones of this person's that showed it only because of the rule no longer do.", nil
}
