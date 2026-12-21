package view

import (
	"context"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// Rules gives the category rules in the order they are tried, the categories and the account's currency.
func (v *View) Rules(ctx context.Context, p model.Person) (model.RulesPage, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return model.RulesPage{}, err
	}
	rules, err := v.store.Rules(ctx)
	if err != nil {
		return model.RulesPage{}, err
	}
	cats, err := v.store.Categories(ctx)
	if err != nil {
		return model.RulesPage{}, err
	}
	if rules == nil {
		rules = []model.CategoryRule{}
	}
	return model.RulesPage{Rules: rules, Categories: cats, Currency: s.money.rules.Currency()}, nil
}

// PreviewRule says what a rule that came last would do to the purchases the person may see.
func (v *View) PreviewRule(ctx context.Context, p model.Person, d model.RuleDraft) (model.RulePreview, error) {
	rule, existing, err := v.draft(ctx, d)
	if err != nil {
		return model.RulePreview{}, err
	}
	s, err := v.look(ctx, p)
	if err != nil {
		return model.RulePreview{}, err
	}
	cands, err := s.candidates(ctx)
	if err != nil {
		return model.RulePreview{}, err
	}
	preview, _ := classify(rule, existing, cands)
	return trimPreview(preview), nil
}

// CreateRule keeps the rule last. With Past set it also gives the purchases the person may see the rule's
// category, except where a hand pick or an earlier rule stands; the preview is of what it changed.
func (v *View) CreateRule(ctx context.Context, p model.Person, d model.RuleDraft) (model.CategoryRule, model.RulePreview, error) {
	draft, existing, err := v.draft(ctx, d)
	if err != nil {
		return model.CategoryRule{}, model.RulePreview{}, err
	}
	s, err := v.look(ctx, p)
	if err != nil {
		return model.CategoryRule{}, model.RulePreview{}, err
	}
	cands, err := s.candidates(ctx)
	if err != nil {
		return model.CategoryRule{}, model.RulePreview{}, err
	}
	draft.Position = 0
	rule, err := v.store.CreateRule(ctx, draft)
	if err != nil {
		return model.CategoryRule{}, model.RulePreview{}, err
	}
	preview, ids := classify(rule, existing, cands)
	preview = trimPreview(preview)
	if d.Past && len(ids) > 0 {
		if _, err := v.store.ApplyRule(ctx, rule.ID, ids); err != nil {
			return rule, preview, err
		}
	}
	return rule, preview, nil
}

// CategoriseNew gives each new purchase the category of the first rule that takes it, for the whole household.
func (v *View) CategoriseNew(ctx context.Context, keys []model.EntryKey) error {
	if len(keys) == 0 {
		return nil
	}
	fresh := make(map[model.EntryKey]bool, len(keys))
	for _, k := range keys {
		fresh[k] = true
	}
	return v.categorise(ctx,
		func(c candidate) bool { return fresh[model.EntryKey{Account: c.account, Key: c.key}] },
		func(candidate, model.CategoryRule, *time.Location) bool { return true })
}

// CatchUp categorises the purchases that never got their rule, as when a read's categorising failed or the app
// stopped before it ran: those with no category row that a rule takes. Whether the rule reaches past purchases
// or not, it takes only purchases booked after the day it was made, in the household's zone: the store does not
// say when a purchase first came in, and what the rule did for the past was done once, when it was made.
func (v *View) CatchUp(ctx context.Context) error {
	return v.categorise(ctx,
		func(candidate) bool { return true },
		func(c candidate, r model.CategoryRule, loc *time.Location) bool {
			return c.purchase.Date > model.DateOf(time.Unix(r.Created, 0).In(loc))
		})
}

// categorise gives each wanted candidate that has no category row the first rule that usable lets take it.
func (v *View) categorise(ctx context.Context, wanted func(candidate) bool, usable func(candidate, model.CategoryRule, *time.Location) bool) error {
	rules, err := v.store.Rules(ctx)
	if err != nil || len(rules) == 0 {
		return err
	}
	s, err := v.lookAs(ctx, isAdmin)
	if err != nil {
		return err
	}
	cands, err := s.candidates(ctx)
	if err != nil {
		return err
	}
	byRule := map[int64][]string{}
	var order []int64
	for _, c := range cands {
		if c.source != model.SourceNone || !wanted(c) {
			continue
		}
		own := slices.DeleteFunc(slices.Clone(rules), func(r model.CategoryRule) bool { return !usable(c, r, s.at.Location()) })
		if r, ok := model.FirstRule(own, c.name, c.amount); ok {
			if byRule[r.ID] == nil {
				order = append(order, r.ID)
			}
			byRule[r.ID] = append(byRule[r.ID], c.purchase.ID)
		}
	}
	for _, id := range order {
		if _, err := v.store.ApplyRule(ctx, id, byRule[id]); err != nil {
			return err
		}
	}
	return nil
}

// draft checks a draft and gives it as a rule that comes after the existing ones.
func (v *View) draft(ctx context.Context, d model.RuleDraft) (model.CategoryRule, []model.CategoryRule, error) {
	bad := func(field, message string) error { return &model.FieldError{Field: field, Message: message} }
	key, ok := model.NewRuleKey(d.Contains)
	switch {
	case !ok:
		return model.CategoryRule{}, nil, bad("contains", "Say which shop names the rule takes.")
	case d.Band != model.BandAny && d.Band != model.BandUnder && d.Band != model.BandOver:
		return model.CategoryRule{}, nil, bad("band", "Choose any amount, under an amount or an amount or more.")
	case d.Band == model.BandAny && d.Amount != nil:
		return model.CategoryRule{}, nil, bad("amount", "Any amount takes no figure.")
	case d.Band != model.BandAny && (d.Amount == nil || *d.Amount <= 0):
		return model.CategoryRule{}, nil, bad("amount", "Give an amount above nothing.")
	}
	cats, err := v.store.Categories(ctx)
	if err != nil {
		return model.CategoryRule{}, nil, err
	}
	if !slices.ContainsFunc(cats, func(c model.Category) bool { return c.ID == d.Category && !c.Income }) {
		return model.CategoryRule{}, nil, bad("category", "Choose one of the spending categories.")
	}
	existing, err := v.store.Rules(ctx)
	if err != nil {
		return model.CategoryRule{}, nil, err
	}
	last := 0
	for _, r := range existing {
		last = max(last, r.Position)
	}
	return model.CategoryRule{Position: last + 1, Contains: d.Contains, Key: key, Band: d.Band, Amount: d.Amount,
		Category: d.Category, Past: d.Past, Created: v.now().Unix()}, existing, nil
}

// candidate is a purchase a rule may take: money out that is counted, never a move between own accounts.
type candidate struct {
	purchase     model.Purchase
	account, key string
	name         string
	amount       model.Cents // in the account's currency
	current      int64
	source       string
	by           int64
}

func (s *sight) candidates(ctx context.Context) ([]candidate, error) {
	list := model.PurchaseList{Purchases: []model.Purchase{}}
	var out []candidate
	for _, b := range s.money.spending() {
		if b.As != model.FlowSpending || b.Excluded || b.Kind != model.KindPlain {
			continue
		}
		pu := s.purchase(b)
		name := pu.Name
		if name == "" {
			name = pu.Merchant
		}
		list.Purchases = append(list.Purchases, pu)
		out = append(out, candidate{account: b.Account, key: b.Key, name: name, amount: b.Amount,
			current: pu.CategoryID, source: b.CategorySource, by: b.CategoryRule})
	}
	if err := s.translate(ctx, &list); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].purchase = list.Purchases[i]
	}
	return out, nil
}

// previewRows is how many purchases each list of a preview carries; the counts stay whole.
const previewRows = 50

// trimPreview keeps the newest previewRows purchases across both lists, each of which comes newest first.
func trimPreview(p model.RulePreview) model.RulePreview {
	if len(p.Changes)+len(p.Stays) <= previewRows {
		return p
	}
	var changes []model.RuleChange
	var stays []model.RuleStay
	for len(changes)+len(stays) < previewRows {
		i, j := len(changes), len(stays)
		// A change goes first when the two are booked the same day.
		if j >= len(p.Stays) || (i < len(p.Changes) && p.Changes[i].Purchase.Date >= p.Stays[j].Purchase.Date) {
			changes = append(changes, p.Changes[i])
		} else {
			stays = append(stays, p.Stays[j])
		}
	}
	p.Changes, p.Stays = changes, stays
	return p
}

// classify sorts what the rule matches, and names the ids it would write.
func classify(rule model.CategoryRule, existing []model.CategoryRule, cands []candidate) (model.RulePreview, []string) {
	preview := model.RulePreview{Changes: []model.RuleChange{}, Stays: []model.RuleStay{}}
	var ids []string
	for _, c := range cands {
		if !rule.Matches(c.name, c.amount) {
			continue
		}
		preview.Matches++
		switch model.Classify(rule, existing, c.current, c.source, c.by) {
		case model.OutcomeChange:
			preview.Change++
			preview.Changes = append(preview.Changes, model.RuleChange{Purchase: c.purchase, From: c.current})
			ids = append(ids, c.purchase.ID)
		case model.OutcomeSame:
			preview.Same++
			preview.Stays = append(preview.Stays, model.RuleStay{Purchase: c.purchase, From: c.current, Why: model.StaySame})
		case model.OutcomeKeptHand:
			preview.Kept++
			preview.Stays = append(preview.Stays, model.RuleStay{Purchase: c.purchase, From: c.current, Why: model.StayHand})
		default:
			preview.Kept++
			preview.Stays = append(preview.Stays, model.RuleStay{Purchase: c.purchase, From: c.current, Why: model.StayRule})
		}
	}
	return preview, ids
}
