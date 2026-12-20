package model

import "testing"

func TestAnEntrysMerchantIsTheSameForPurchasesRefundsAndHouseholdNamedEntries(t *testing.T) {
	t.Parallel()
	mine := Account{Hash: "mine", Holder: "Alex Rowe", IBAN: "GB00MINE1"}
	savings := Account{Hash: "savings", Holder: "Alex Rowe", IBAN: "GB00SAVE2"}
	all := []Account{mine, savings}
	shop := Party{Name: "Kestrel Market"}
	household := Party{Name: "alex  ROWE"}

	for name, tc := range map[string]struct {
		e    Entry
		want string
	}{
		"a purchase":                     {Entry{Account: "mine", Creditor: shop}, "Kestrel Market"},
		"a refund the bank names itself": {Entry{Account: "mine", Credit: true, Debtor: shop}, "Kestrel Market"},
		"a refund the bank swaps sides of": {Entry{Account: "mine", Credit: true, Creditor: shop, Debtor: Party{Name: "Alex Rowe"}},
			"Kestrel Market"},
		"a refund naming only the household": {Entry{Account: "mine", Credit: true, Creditor: household, Debtor: household,
			Text: []string{"Refund from Kestrel Market"}}, "Kestrel Market"},
		"a purchase naming the household": {Entry{Account: "mine", Creditor: household, Text: []string{"  ", "Kestrel Market"}},
			"Kestrel Market"},
		"a payment to the other account": {Entry{Account: "mine", Creditor: Party{IBAN: "GB00SAVE2", Name: "Savings"}}, ""},
	} {
		if got := MerchantOf(tc.e, all); got != tc.want {
			t.Errorf("%s: merchant %q, want %q", name, got, tc.want)
		}
	}
}
