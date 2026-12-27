package view

import (
	"context"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// Rules gives the category rules in the order they are tried, the categories and the currency of the amounts.
func (v *View) Rules(ctx context.Context, p model.Person) (model.RulesPage, error) {
	s, err := v.goalSight(ctx, p)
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
	if s.conv.active() {
		for i, r := range rules {
			if r.Amount != nil {
				rules[i].Own, rules[i].Amount = r.Amount, s.conv.maybeTold(r.Amount)
			}
		}
	}
	return model.RulesPage{Rules: rules, Categories: cats, Currency: s.conv.currency(s.own), Rate: s.conv.line, Limited: s.money.since != ""}, nil
}

// PreviewRule says what a new rule, or one changed, would do to the purchases the person may see.
func (v *View) PreviewRule(ctx context.Context, p model.Person, d model.RuleDraft) (model.RulePreview, error) {
	gs, err := v.goalSight(ctx, p)
	if err != nil {
		return model.RulePreview{}, err
	}
	rule, existing, err := v.draft(ctx, gs, d)
	if err != nil {
		return model.RulePreview{}, err
	}
	cands, err := gs.candidates(ctx, true)
	if err != nil {
		return model.RulePreview{}, err
	}
	preview, _ := classify(rule, existing, cands)
	return trimPreview(preview), nil
}

// CreateRule keeps the rule last. With Past set it also gives the purchases the person may see the rule's
// category, except where a hand pick or an earlier rule stands; the preview is of what it changed.
func (v *View) CreateRule(ctx context.Context, p model.Person, d model.RuleDraft) (model.CategoryRule, model.RulePreview, error) {
	d.ID = 0
	return v.saveRule(ctx, p, d, v.store.CreateRule)
}

// UpdateRule changes the rule d names, which keeps its place, and applies it to the past as CreateRule does.
// What it categorised before and no longer takes keeps its category.
func (v *View) UpdateRule(ctx context.Context, p model.Person, d model.RuleDraft) (model.CategoryRule, model.RulePreview, error) {
	if d.ID <= 0 {
		return model.CategoryRule{}, model.RulePreview{}, model.ErrNotFound
	}
	return v.saveRule(ctx, p, d, v.store.UpdateRule)
}

func (v *View) saveRule(ctx context.Context, p model.Person, d model.RuleDraft,
	save func(context.Context, model.CategoryRule) (model.CategoryRule, error)) (model.CategoryRule, model.RulePreview, error) {
	gs, err := v.goalSight(ctx, p)
	if err != nil {
		return model.CategoryRule{}, model.RulePreview{}, err
	}
	draft, existing, err := v.draft(ctx, gs, d)
	if err != nil {
		return model.CategoryRule{}, model.RulePreview{}, err
	}
	cands, err := gs.candidates(ctx, true)
	if err != nil {
		return model.CategoryRule{}, model.RulePreview{}, err
	}
	rule, err := save(ctx, draft)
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

// CategoriseNew gives each new purchase that has no category row the category of the first rule that takes it,
// for the whole household. A purchase with a row, from a hand pick or a rule, is left as it is, so the same
// keys may be given again.
func (v *View) CategoriseNew(ctx context.Context, keys []model.EntryKey) error {
	if len(keys) == 0 {
		return nil
	}
	fresh := make(map[model.EntryKey]bool, len(keys))
	for _, k := range keys {
		fresh[k] = true
	}
	rules, err := v.store.Rules(ctx)
	if err != nil || len(rules) == 0 {
		return err
	}
	s, err := v.lookAs(ctx, isAdmin)
	if err != nil {
		return err
	}
	cands, err := s.candidates(ctx, false)
	if err != nil {
		return err
	}
	byRule := map[int64][]string{}
	var order []int64
	for _, c := range cands {
		if c.source != model.SourceNone || !fresh[model.EntryKey{Account: c.account, Key: c.key}] {
			continue
		}
		if r, ok := model.FirstRule(rules, c.name, c.amount); ok {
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

// draft checks a draft and gives it as a rule in the account's currency, in the place of the one it changes or
// after them all, with the other rules. A preview and a save both go by it, so they refuse the same.
func (v *View) draft(ctx context.Context, gs goalSight, d model.RuleDraft) (model.CategoryRule, []model.CategoryRule, error) {
	bad := func(field, message string) error { return &model.FieldError{Field: field, Message: message} }
	none := func(err error) (model.CategoryRule, []model.CategoryRule, error) {
		return model.CategoryRule{}, nil, err
	}
	key, ok := model.NewRuleKey(d.Contains)
	switch {
	case !ok:
		return none(bad("contains", "Say which shop names the rule takes."))
	case d.Band != model.BandAny && d.Band != model.BandUnder && d.Band != model.BandOver:
		return none(bad("band", "Choose any amount, under an amount or an amount or more."))
	case d.Band == model.BandAny && d.Amount != nil:
		return none(bad("amount", "Any amount takes no figure."))
	case d.Band != model.BandAny && (d.Amount == nil || *d.Amount <= 0):
		return none(bad("amount", "Give an amount above nothing."))
	}
	cats, err := v.store.Categories(ctx)
	if err != nil {
		return none(err)
	}
	if !slices.ContainsFunc(cats, func(c model.Category) bool { return c.ID == d.Category && !c.Income }) {
		return none(bad("category", "Choose one of the spending categories."))
	}
	existing, err := v.store.Rules(ctx)
	if err != nil {
		return none(err)
	}
	rule := model.CategoryRule{Contains: d.Contains, Key: key, Band: d.Band, Category: d.Category, Past: d.Past, Created: v.now().Unix()}
	var was *model.Cents
	if d.ID == 0 {
		for _, r := range existing {
			rule.Position = max(rule.Position, r.Position)
		}
		rule.Position++
	} else {
		i := slices.IndexFunc(existing, func(r model.CategoryRule) bool { return r.ID == d.ID })
		if i < 0 {
			return none(model.ErrNotFound)
		}
		old := existing[i]
		rule.ID, rule.Position, rule.Created, was = old.ID, old.Position, old.Created, old.Amount
	}
	if d.Amount != nil {
		if err := gs.readsAs(d.Currency); err != nil {
			return none(err)
		}
		own, err := gs.typed("amount", *d.Amount)
		if err != nil {
			return none(err)
		}
		// The figure left as it was shown stays as it is stored.
		if was != nil && *d.Amount == gs.conv.told(*was) {
			own = *was
		}
		if own <= 0 {
			return none(bad("amount", "Give an amount above nothing."))
		}
		rule.Amount = &own
	}
	if err := model.Shadowing(existing, rule); err != nil {
		return none(err)
	}
	return rule, slices.DeleteFunc(existing, func(r model.CategoryRule) bool { return r.ID == rule.ID }), nil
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

// candidates lists the purchases a rule may take. Only a list shown to a person needs the amounts translated, which
// asks for exchange rates that categorising has no use for.
func (s *sight) candidates(ctx context.Context, translated bool) ([]candidate, error) {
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
	if translated {
		if err := s.translate(ctx, &list); err != nil {
			return nil, err
		}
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
	changes, stays := []model.RuleChange{}, []model.RuleStay{}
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
