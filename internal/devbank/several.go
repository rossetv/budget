package devbank

import (
	"fmt"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// SampleBank is a second bank with several accounts. It is on the list of banks once it has a ledger.
const SampleBank = "Sample Bank"

// The accounts of Several beside Main and Pocket, by Account.Hash.
const (
	Current    = "c2FtcGxlLWJhbmsvY3VycmVudA=="
	Savings    = "c2FtcGxlLWJhbmsvc2F2aW5ncw=="
	Dollars    = "c2FtcGxlLWJhbmsvZG9sbGFycw=="
	CreditCard = "c2FtcGxlLWJhbmsvY2FyZA=="
	SamsOwn    = "c2FtcGxlLWJhbmsvc2Ft"
)

// Several is Example Bank and Sample Bank on Wednesday 10 February 2027, with accounts of every kind, and
// in the pocket the payments of a household that repeat. February's heating is for this much.
func Several(heating model.Cents) (example, sample Ledger) {
	at := time.Date(2027, time.February, 10, 12, 30, 0, 0, Zone)
	var mainAccount, pocket []entry
	number := 0
	// add books one entry, money out when the amount is below 0.
	add := func(to *[]entry, day model.Date, amount model.Cents, currency, kind, name, text string) entry {
		number++
		t, err := time.ParseInLocation("2006-01-02 15:04", string(day)+" 10:00", Zone)
		if err != nil {
			panic(err)
		}
		way, side := "CRDT", "debtor"
		if amount < 0 {
			way, side, amount = "DBIT", "creditor", -amount
		}
		e := line(entry{
			"entry_reference":        fmt.Sprintf("%08x-7365-4000-8000-%012x", t.Unix(), number),
			"transaction_amount":     money(amount, currency),
			"creditor":               party(""),
			"debtor":                 party(""),
			"bank_transaction_code":  code(kind, nil),
			"credit_debit_indicator": way,
			"status":                 model.StatusBooked,
			"booking_date":           string(day),
			"value_date":             string(day),
			"remittance_information": []string{text},
		})
		e[side] = party(name)
		*to = append(*to, e)
		return e
	}
	buy := func(to *[]entry, day model.Date, amount model.Cents, shop, category, card string) {
		e := add(to, day, -amount, "EUR", "CARD_PAYMENT", shop, shop)
		e["merchant_category_code"] = category
		e["debtor_account_additional_identification"] = []map[string]any{
			{"identification": card, "scheme_name": "CPAN", "issuer": "MASTERCARD"},
		}
	}
	pays := func(amount model.Cents, name string, days ...model.Date) {
		for _, day := range days {
			add(&pocket, day, amount, "EUR", "TRANSFER", name, name)
		}
	}

	months := func(amount model.Cents, name string, day int) {
		for _, month := range []string{"2026-11", "2026-12", "2027-01"} {
			pays(amount, name, model.Date(fmt.Sprintf("%s-%02d", month, day)))
		}
	}
	pays(3150_00, "Example Employer", "2026-10-25", "2026-11-25", "2026-12-25", "2027-01-25")
	months(160_00, "Evening classes", 4)
	pays(160_00, "Evening classes", "2027-02-04")
	months(-980_00, "Example Lettings", 1)
	pays(-980_00, "Example Lettings", "2027-02-01")
	months(-72_00, "Heating", 6)
	pays(-heating, "Heating", "2027-02-06")
	months(-24_00, "Water", 18)
	months(-38_00, "Internet", 22)
	months(-56_00, "Tram pass", 2)
	pays(-56_00, "Tram pass", "2027-02-02")
	months(-22_00, "Choir", 11)
	months(-9_00, "Film club", 19)
	// The budget: every Friday from the pocket to the current account. What the current account says of it
	// differs each time, so that only the pocket's side is a payment that repeats.
	for day := model.Date("2026-11-06"); day <= "2027-02-05"; day = day.AddDays(7) {
		add(&pocket, day, -260_00, "EUR", "TRANSFER", "", "To Main account")
		add(&mainAccount, day, 260_00, "EUR", "TRANSFER", "", "Top-up of "+string(day))
	}
	buy(&mainAccount, "2027-01-26", 62_15, "Green Basket", "5411", "2222")
	buy(&mainAccount, "2027-01-29", 14_80, "Harbour Cafe", "5812", "1111")
	buy(&mainAccount, "2027-02-02", 48_30, "Green Basket", "5411", "1111")
	buy(&mainAccount, "2027-02-06", 5_40, "City Trams", "4111", "2222")
	buy(&mainAccount, "2027-02-09", 23_90, "Harbour Cafe", "5812", "2222")

	var current, savings, dollars, card, own []entry
	buy(&current, "2027-01-19", 31_20, "Maple Hardware", "5251", "3333")
	buy(&current, "2027-02-04", 18_60, "Birch Pharmacy", "5912", "3333")
	add(&savings, "2027-01-12", 500_00, "EUR", "TRANSFER", "Lantern Insurance", "Claim paid")
	add(&dollars, "2027-01-07", 320_00, "USD", "TRANSFER", "Juniper Studio", "Invoice 14")
	add(&dollars, "2027-01-22", -320_00, "USD", "TRANSFER", "Foxglove Travel", "Booking")
	buy(&card, "2027-01-17", 74_00, "Lantern Books", "5942", "4444")
	add(&card, "2027-02-01", 74_00, "EUR", "TRANSFER", "", "Card repayment")
	add(&own, "2027-01-20", 60_00, "EUR", "TRANSFER", "Jamie Example", "Tickets")
	add(&own, "2027-02-07", -60_00, "EUR", "TRANSFER", "Willow Garden Centre", "Seeds and pots")

	const holder = "Alex Robin Sample"
	account := func(hash, holder, details, kind, currency, iban, number string, balance model.Cents, entries []entry) book {
		id := map[string]any{"iban": nil, "other": nil}
		switch {
		case iban != "":
			id["iban"] = iban
		case number != "":
			id["other"] = map[string]any{"identification": number, "scheme_name": "BBAN", "issuer": nil}
		}
		return book{entries: entries, balance: balance, about: entry{
			"identification_hash": hash, "name": holder, "details": details, "cash_account_type": kind,
			"currency": currency, "account_id": id, "usage": "PRIV",
		}}
	}
	example = Ledger{bank: Example, at: at, accounts: []book{
		account(Main, holder, "Main account", "CACC", "EUR", "IE29AIBK93115212345678", "", 342_80, mainAccount),
		account(Pocket, holder, "Budget", "SVGS", "EUR", "", "", 2140_60, pocket),
	}}
	sample = Ledger{bank: SampleBank, at: at, accounts: []book{
		account(Current, holder, "Current account", "CACC", "EUR", "", "90000000009012", 212_40, current),
		account(Savings, holder, "Savings", "SVGS", "EUR", "", "9000000000d377", 6200_00, savings),
		account(Dollars, holder, "Dollar savings", "SVGS", "USD", "", "90000000004321", 0, dollars),
		account(CreditCard, holder, "Credit card", "CARD", "EUR", "", "90000000004444", 0, card),
		account(SamsOwn, "Sam Sample", "Pocket money", "CACC", "EUR", "", "90000000007777", 0, own),
	}}
	return example, sample
}
