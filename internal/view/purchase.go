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
	name := shop(b)
	out := model.Purchase{
		ID:        b.ID(),
		Reference: b.Reference,
		Date:      b.Day(),
		Name:      name,
		Amount:    b.Cost,
		Pending:   b.Status != model.StatusBooked,
		By:        s.owner(b.Way),
		Way:       b.Way,
		Network:   b.Card.Network,
		Original:  b.Original,
		BankText:  otherText(b.Text, name),
		IBAN:      b.Other.IBAN,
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
