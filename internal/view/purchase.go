package view

import (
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
	category, categoryID := s.categoryOf(b.Entry, rule)
	out := model.Purchase{
		ID:         b.ID(),
		Reference:  b.Reference,
		Date:       b.Day(),
		Name:       name,
		Merchant:   merchant,
		Amount:     b.Cost,
		Pending:    b.Status != model.StatusBooked,
		By:         s.owner(b.Way),
		Way:        b.Way,
		Network:    b.Card.Network,
		Original:   b.Original,
		BankText:   otherText(b.Text, merchant),
		IBAN:       other.IBAN,
		Category:   category,
		CategoryID: categoryID,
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

// categoryOf settles a purchase's category: its own row first, where none means uncategorised, else the one
// remembered for its merchant. A category the person removed does not exist.
func (s *sight) categoryOf(e model.Entry, rule model.Merchant) (name string, id int64) {
	if e.Category != nil {
		id = *e.Category
	} else {
		id = rule.CategoryID
	}
	if c, ok := s.categories[id]; ok && id != 0 {
		return c.Name, id
	}
	return "", 0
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
