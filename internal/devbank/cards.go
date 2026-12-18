package devbank

import (
	"fmt"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// Cards are the digits of the 25 made-up cards of Cards, in the order they were made.
var Cards = func() []string {
	out := make([]string, 25)
	for i := range out {
		out[i] = fmt.Sprintf("%04d", 4101+i)
	}
	return out
}()

// The cards of Cards: the first 14 are used lately, the next 6 only long ago, and the last 5 never.
const (
	usedLately  = 14
	usedLongAgo = 20
)

var shops = []string{
	"Pantry Lane", "Harbour Cafe", "Lantern Books", "Roadside Fuel", "Tidewater Grill", "Maple Hardware",
	"Quiet Corner Bakery", "Birch Pharmacy", "Copper Kettle", "Willow Garden Centre", "North Pier Fish Bar",
	"Juniper Toys", "Saffron Table", "Brick Oven Pizza", "Foxglove Flowers", "Ledger and Co Stationers",
}

// WithCards is a ledger whose current account is also paid for with 25 made-up cards, Cards: 14 used
// within the last six weeks, 6 used only about 12 weeks back, and 5 never. Each shop has its own name, and a
// card is used at several. It is made for the ledger's moment, so it moves with it.
func (l Ledger) WithCards() Ledger {
	l.accounts = append([]book(nil), l.accounts...)
	l.accounts[0].made = append(append([]func(time.Time) []entry(nil), l.accounts[0].made...), cardPurchases)
	return l
}

// cardPurchases are each card's, by how many days back; none is dated after at.
func cardPurchases(at time.Time) []entry {
	var out []entry
	y, m, d := at.Date()
	for i, last4 := range Cards[:usedLongAgo] {
		backs := []int{1 + i*2, 9 + i*2, 20 + i}
		if i >= usedLately {
			backs = []int{70 + i, 71 + i}
		}
		for k, back := range backs {
			t := time.Date(y, m, d-back, 9+k, i, 0, 0, Zone)
			if t.After(at) {
				continue
			}
			shop := shops[(i*3+k)%len(shops)]
			day := string(model.DateOf(t.UTC()))
			out = append(out, line(entry{
				"entry_reference":        fmt.Sprintf("%08x-6361-4000-8000-%012x", t.Unix(), i*10+k),
				"transaction_amount":     money(model.Cents(6_00+i*131+k*517), "EUR"),
				"creditor":               party(shop),
				"debtor":                 party("ALEX ROBIN SAMPLE"),
				"bank_transaction_code":  code("CARD_PAYMENT", nil),
				"credit_debit_indicator": "DBIT",
				"status":                 model.StatusBooked,
				"booking_date":           day,
				"value_date":             day,
				"remittance_information": []string{shop},
				"debtor_account_additional_identification": []map[string]any{
					{"identification": last4, "scheme_name": "CPAN", "issuer": "MASTERCARD"},
				},
			}))
		}
	}
	return out
}
