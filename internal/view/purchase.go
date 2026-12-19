package view

import (
	"strings"

	"github.com/rossetv/budget/internal/model"
)

const (
	refundWords   = "Refund from "
	transferWords = "To "
)

func (s *sight) purchase(b model.Spending) model.Purchase {
	// Where a bank names only the household on both sides, as some do for money back, the other side is
	// not known and the text must say who it was.
	if s.ours(b.Other) {
		b.Other = model.Party{}
	}
	merchant := shop(b)
	rule := s.merchants[model.MerchantKey(merchant)]
	name := merchant
	if rule.Custom != "" {
		name = rule.Custom
	}
	category, categoryID, own, merchantCategoryID := s.categoryOf(b.Entry, rule)
	out := model.Purchase{
		ID:                 b.ID(),
		Reference:          b.Reference,
		Date:               b.Day(),
		Name:               name,
		Merchant:           merchant,
		Amount:             b.Cost,
		Pending:            b.Status != model.StatusBooked,
		By:                 s.owner(b.Way),
		Way:                b.Way,
		Network:            b.Card.Network,
		Original:           b.Original,
		BankText:           otherText(b.Text, merchant),
		IBAN:               b.Other.IBAN,
		Category:           category,
		CategoryID:         categoryID,
		OwnCategory:        own,
		MerchantCategoryID: merchantCategoryID,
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

// categoryOf settles a purchase's category: its own choice first, then the merchant's default, then the
// built-in category of the bank's merchant category code. A choice the person removed does not exist, and
// a choice of none says uncategorised whatever the others say. own is true when the purchase has a choice
// of its own; merchantCategoryID is the merchant's default, 0 when it has none.
func (s *sight) categoryOf(e model.Entry, rule model.Merchant) (name string, id int64, own bool, merchantCategoryID int64) {
	if _, ok := s.categories[rule.CategoryID]; ok && rule.CategoryID != 0 {
		merchantCategoryID = rule.CategoryID
	}
	switch {
	case e.Category != nil:
		own, id = true, *e.Category
	case merchantCategoryID != 0:
		id = merchantCategoryID
	default:
		id = model.DefaultCategoryFor(e.MerchantCode)
	}
	if c, ok := s.categories[id]; ok && id != 0 {
		name = c.Name
	} else {
		id = 0
	}
	return name, id, own, merchantCategoryID
}

func (s *sight) ours(p model.Party) bool {
	for _, a := range s.ledger.Accounts {
		if model.SameNumber(p.Number(), a.Number()) || p.Number() == "" && model.SameName(p.Name, a.Holder) {
			return true
		}
	}
	return false
}

// shop falls back on the text, which is where some banks name the shop of a refund, a fee, a cash machine
// and someone abroad.
func shop(b model.Spending) string {
	if name := strings.TrimSpace(b.Other.Name); name != "" {
		return name
	}
	for _, line := range b.Text {
		line = strings.TrimSpace(line)
		if b.Credit {
			line = strings.TrimPrefix(line, refundWords)
		}
		if line != "" {
			return line
		}
	}
	return ""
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
