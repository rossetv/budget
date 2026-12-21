package view

import (
	"context"
	"net/url"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

const (
	refundWords   = model.RefundPrefix
	transferWords = "To "
)

func (s *sight) purchase(b model.Spending) model.Purchase {
	other := model.OtherParty(b.Entry, s.ledger.Accounts)
	merchant := model.MerchantOf(b.Entry, s.ledger.Accounts)
	rule := s.merchants[model.MerchantKey(merchant)]
	name := merchant
	if rule.Custom != "" {
		name = rule.Custom
	}
	category, categoryID := s.categoryOf(b, rule)
	out := model.Purchase{
		ID:         b.ID(),
		Reference:  b.Reference,
		Date:       b.Day(),
		Name:       name,
		Merchant:   merchant,
		Amount:     b.Cost,
		Pending:    b.Status != model.StatusBooked,
		Way:        b.Way,
		Network:    b.Card.Network,
		Original:   b.Original,
		BankText:   otherText(b.Text, merchant),
		IBAN:       other.IBAN,
		Category:   category,
		CategoryID: categoryID,
		Kind:       b.Kind,
		As:         b.As,
		Excluded:   b.Excluded,
		ExcludedBy: b.ExcludedBy,
		Locked:     b.Locked,
		TopUp:      b.TopUp,
	}
	if !faceless(b) {
		out.By = s.owner(b.Way)
	}
	if a, ok := s.attachments[[2]string{b.Account, b.Key}]; ok {
		out.Note = a.Note
		if a.Receipt != "" {
			out.Receipt = ReceiptAddress(out.ID, a.Receipt)
		}
	}
	for _, a := range s.ledger.Accounts {
		if a.Hash == b.Account {
			out.Account = a.Name
		}
	}
	if !b.At.IsZero() {
		out.Time = b.At.Format("15:04")
	}
	return out
}

// faceless says that nobody's face goes on a row: money in, and lines that only move or check money.
func faceless(b model.Spending) bool {
	switch b.Kind {
	case model.KindMove, model.KindExchange, model.KindCheck, model.KindForeign:
		return true
	}
	return b.As == model.FlowIncome
}

// categoryOf settles a row's category from the list its flow uses: its own pick first, where none means
// uncategorised, else a matched top-up's allowance category, else the one remembered for its merchant or
// payer. A category the person removed does not exist, and a pick from the other list shows as none.
func (s *sight) categoryOf(b model.Spending, rule model.Merchant) (name string, id int64) {
	income := b.As == model.FlowIncome
	switch {
	case b.Category != nil:
		id = *b.Category
	case income && b.TopUp:
		for _, c := range s.categoryList() {
			if c.Allowance {
				id = c.ID
			}
		}
	case income && rule.IncomeCategoryID != nil:
		id = *rule.IncomeCategoryID
	case !income:
		id = rule.CategoryID
	}
	if c, ok := s.categories[id]; ok && id != 0 && c.Income == income {
		return c.Name, id
	}
	return "", 0
}

// CategoryFits says whether the category belongs to the list the row takes: income for money in, spending
// for the rest. It gives model.ErrNotFound for a row the person cannot see, model.ErrNoCategory for a category
// that does not exist and model.ErrWrongList for one of the other list.
func (v *View) CategoryFits(ctx context.Context, p model.Person, id string, category int64) error {
	s, err := v.look(ctx, p)
	if err != nil {
		return err
	}
	for _, b := range s.money.spending() {
		if b.ID() != id {
			continue
		}
		c, ok := s.categories[category]
		switch {
		case !ok:
			return model.ErrNoCategory
		case c.Income != (b.As == model.FlowIncome):
			return model.ErrWrongList
		}
		return nil
	}
	return model.ErrNotFound
}

// otherText leaves out the lines that only say the name again, and the rest as the bank wrote it.
func otherText(text []string, name string) string {
	var other []string
	for _, line := range text {
		if plain := plainText(line); plain != "" && plain != plainText(name) &&
			plain != plainText(refundWords+name) && plain != plainText(transferWords+name) {
			other = append(other, line)
		}
	}
	return strings.Join(other, "\n")
}

// plainText ignores capitals and spacing, in which a bank's name and text often differ.
func plainText(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// ReceiptAddress is where a purchase's receipt photo is served; the version busts caches when it changes.
func ReceiptAddress(id, version string) string {
	return "/api/purchases/" + url.PathEscape(id) + "/receipt?v=" + url.QueryEscape(version)
}
