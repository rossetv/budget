package model

import "strings"

// RefundPrefix is how some banks begin the text of money back.
const RefundPrefix = "Refund from "

// OtherParty gives the other side of an entry paid from its account, among all the accounts the household
// has. Where a bank names only the household on the other side, as some do for money back, the other side
// is not known and the result is empty.
func OtherParty(e Entry, accounts []Account) Party {
	var from Account
	for _, a := range accounts {
		if a.Hash == e.Account {
			from = a
		}
	}
	p := from.OtherSide(e)
	for _, a := range accounts {
		if SameNumber(p.Number(), a.Number()) || p.Number() == "" && SameName(p.Name, a.Holder) {
			return Party{}
		}
	}
	return p
}

// MerchantOf names who an entry was paid to, or came back from: the other side's name, else the first line of
// the bank's text, which is where some banks name the shop of a refund, a fee, a cash machine and someone
// abroad. The store and the page both take the merchant's key from it, so that they agree on every entry.
func MerchantOf(e Entry, accounts []Account) string {
	if name := strings.TrimSpace(OtherParty(e, accounts).Name); name != "" {
		return name
	}
	for _, line := range e.Text {
		line = strings.TrimSpace(line)
		if e.Credit {
			line = strings.TrimPrefix(line, RefundPrefix)
		}
		if line != "" {
			return line
		}
	}
	return ""
}
