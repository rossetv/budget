package devbank

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// CarLoan is the loan of Swipe, by Account.Hash.
const CarLoan = "c2FtcGxlLWJhbmsvbG9hbg=="

// What SwipeEdges has beyond Swipe, each by Account.Hash.
const (
	Bills  = "c2FtcGxlLWJhbmsvYmlsbHM="
	Francs = "c2FtcGxlLWJhbmsvZnJhbmNz"
	Notice = "c2FtcGxlLXNhdmluZ3Mvbm90aWNl"
)

// Swipe is Example Bank and Sample Bank on Wednesday 10 February 2027 for a household with something of every
// kind: the budget's account and a pocket, a current account, two savings accounts, a card and a loan.
func Swipe() (example, sample Ledger) {
	example, sample, _ = swipe(-1)
	return example, sample
}

// SwipeEdges is Swipe with an overdrawn account, one in francs and a savings account at a third bank, as it
// stands at one of three reads of its card, from 0 to 2: with what is owed on it, then with a purchase more, then
// paid off and 20 euros over. Sample Bank gives only booked balances.
func SwipeEdges(step int) (example, sample, savings Ledger) { return swipe(step) }

// swipe makes the ledgers of SwipeEdges, or with a step below 0 those of Swipe.
func swipe(step int) (example, sample, savings Ledger) {
	at := time.Date(2027, time.February, 10, 12, 30, 0, 0, Zone)
	number := 0
	add := func(to *[]entry, day model.Date, hour string, amount model.Cents, currency, kind, name, text string) entry {
		number++
		t, err := time.ParseInLocation("2006-01-02 15:04", string(day)+" "+hour, Zone)
		if err != nil {
			panic(err)
		}
		way, side := "CRDT", "debtor"
		if amount < 0 {
			way, side, amount = "DBIT", "creditor", -amount
		}
		e := line(entry{
			"entry_reference":        fmt.Sprintf("%08x-7377-4000-8000-%012x", t.Unix(), number),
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
	buy := func(to *[]entry, day model.Date, hour string, amount model.Cents, shop, category, card string) {
		e := add(to, day, hour, -amount, "EUR", "CARD_PAYMENT", shop, shop)
		e["merchant_category_code"] = category
		e["debtor_account_additional_identification"] = []map[string]any{
			{"identification": card, "scheme_name": "CPAN", "issuer": "MASTERCARD"},
		}
	}

	var spend, pocket, current, rainy, dollars, card, loan []entry
	// The budget: every Friday from the current account.
	for day := model.Date("2026-11-06"); day <= "2027-02-05"; day = day.AddDays(7) {
		add(&current, day, "09:00", -260_00, "EUR", "TRANSFER", "", "To Main account")
		add(&spend, day, "09:00", 260_00, "EUR", "TRANSFER", "", "Weekly budget")
	}
	// Each week the same few shops, by the days after its Friday.
	for _, b := range []struct {
		day            int
		hour           string
		amount         model.Cents
		shop, category string
		card           string
	}{
		{0, "18:05", 41_20, "Green Basket", "5411", "2222"}, {1, "10:10", 5_40, "City Trams", "4111", "2222"},
		{1, "13:15", 23_90, "Harbour Cafe", "5812", "1111"}, {2, "11:20", 34_65, "Corner Hardware", "5251", "1111"},
		{3, "17:45", 52_35, "Green Basket", "5411", "1111"}, {4, "12:40", 18_40, "Harbour Cafe", "5812", "2222"},
		{5, "16:30", 27_80, "Juniper Pharmacy", "5912", "2222"}, {6, "19:10", 36_00, "Copper Kettle Inn", "5812", "1111"},
	} {
		for i, friday := 0, model.Date("2026-11-06"); friday < "2027-02-05"; i, friday = i+1, friday.AddDays(7) {
			buy(&spend, friday.AddDays(b.day), b.hour, b.amount+model.Cents((i*137+b.day*61)%900), b.shop, b.category, b.card)
		}
	}
	buy(&spend, "2027-02-06", "10:00", 5_40, "City Trams", "4111", "2222")
	buy(&spend, "2027-02-09", "10:00", 23_90, "Harbour Cafe", "5812", "2222")

	for _, month := range []string{"2026-11", "2026-12", "2027-01", "2027-02"} {
		on := func(day int) model.Date { return model.Date(fmt.Sprintf("%s-%02d", month, day)) }
		add(&current, on(1), "08:00", -980_00, "EUR", "TRANSFER", "Example Lettings", "Rent")
		add(&current, on(1), "08:05", -400_00, "EUR", "TRANSFER", "", "To Rainy day")
		add(&rainy, on(1), "08:05", 400_00, "EUR", "TRANSFER", "", "Own transfer")
		add(&current, on(3), "07:00", -210_00, "EUR", "TRANSFER", "Sample Bank", "Car loan")
		add(&loan, on(3), "07:00", 210_00, "EUR", "TRANSFER", "", "Own transfer")
		if month != "2027-02" {
			add(&current, on(25), "07:30", 3150_00, "EUR", "TRANSFER", "Example Employer", "Salary")
			add(&pocket, on(26), "09:00", 120_00, "EUR", "TRANSFER", "", "Put by")
			add(&current, on(18), "06:00", -38_00, "EUR", "TRANSFER", "Internet", "Internet")
		}
	}
	add(&rainy, "2026-12-31", "23:00", 29_04, "EUR", "INTEREST", "Interest", "Interest")
	add(&rainy, "2027-01-31", "23:00", 29_68, "EUR", "INTEREST", "Interest", "Interest")
	add(&rainy, "2027-01-14", "12:00", -150_00, "EUR", "TRANSFER", "", "To Main account")
	add(&dollars, "2026-12-12", "15:00", 500_00, "USD", "TRANSFER", "Juniper Studio", "Invoice 13")
	add(&dollars, "2027-01-07", "15:00", 320_00, "USD", "TRANSFER", "Juniper Studio", "Invoice 14")
	add(&dollars, "2027-01-22", "15:00", -200_00, "USD", "TRANSFER", "Foxglove Travel", "Booking")
	var francs, notice []entry
	add(&francs, "2027-01-05", "10:00", 640_00, "CHF", "TRANSFER", "Juniper Studio", "Invoice 12")
	add(&notice, "2026-12-01", "08:00", 2400_00, "EUR", "TRANSFER", "", "Opening deposit")
	add(&notice, "2027-01-02", "08:00", 600_00, "EUR", "TRANSFER", "", "Own transfer")
	// A line's reference counts the lines before it: what changes from step to step comes last, so that the next
	// read knows every other line again.
	owed, bought := model.Cents(-412_40), []model.Date{"2027-01-17", "2027-01-29", "2027-02-03"}
	// Early enough that the read after the last of them is weeks past it, or the payment would teach nothing.
	if step >= 0 {
		bought = []model.Date{"2027-01-08", "2027-01-09", "2027-01-10"}
	}
	buy(&card, bought[0], "14:00", 74_00, "Lantern Books", "5942", "4444")
	buy(&card, bought[1], "19:00", 212_40, "Foxglove Travel", "4722", "4444")
	buy(&card, bought[2], "20:15", 126_00, "Copper Kettle Inn", "5812", "4444")
	if step >= 1 {
		buy(&card, "2027-01-13", "13:00", 30_00, "Harbour Cafe", "5812", "4444")
		owed = -442_40
	}
	if step >= 2 {
		add(&card, "2027-02-09", "09:00", 462_40, "EUR", "TRANSFER", "", "Card payment")
		owed = 20_00
	}

	const holder = "Alex Robin Sample"
	account := func(hash, details, kind, currency, iban, digits string, balance model.Cents, entries []entry) book {
		id := map[string]any{"iban": nil, "other": nil}
		if iban != "" {
			id["iban"] = iban
		} else if digits != "" {
			id["other"] = map[string]any{"identification": digits, "scheme_name": "BBAN", "issuer": nil}
		}
		slices.SortStableFunc(entries, func(a, b entry) int { return cmp.Compare(timeOf(b).Unix(), timeOf(a).Unix()) })
		return book{entries: entries, balance: balance, about: entry{
			"identification_hash": hash, "name": holder, "details": details, "cash_account_type": kind,
			"currency": currency, "account_id": id, "usage": "PRIV",
		}}
	}
	example = Ledger{bank: Example, at: at, accounts: []book{
		account(Main, "Main account", "CACC", "EUR", "IE29AIBK93115212345678", "", 342_80, spend),
		account(Pocket, "Holiday pocket", "SVGS", "EUR", "", "", 840_00, pocket),
	}}
	sample = Ledger{bank: SampleBank, at: at, accounts: []book{
		account(Current, "Current account", "CACC", "EUR", "", "90000000009012", 2214_40, current),
		account(Savings, "Rainy day", "SVGS", "EUR", "", "90000000003107", 14250_00, rainy),
		account(Dollars, "Dollar savings", "SVGS", "USD", "", "90000000004321", 1620_00, dollars),
		account(CreditCard, "Credit card", "CARD", "EUR", "", "90000000004444", owed, card),
		account(CarLoan, "Car loan", "LOAN", "EUR", "", "90000000000009", -6200_00, loan),
	}}
	if step < 0 {
		return example, sample, Ledger{}
	}
	sample.booked = true
	sample.accounts = append(sample.accounts,
		account(Bills, "Bills account", "CACC", "EUR", "", "90000000005555", -35_00, nil),
		account(Francs, "Franc account", "CACC", "CHF", "", "90000000006666", 640_00, francs))
	savings = Ledger{bank: Sample, at: at, accounts: []book{
		account(Notice, "Notice savings", "SVGS", "EUR", "", "90000000007777", 3000_00, notice),
	}}
	return example, sample, savings
}

// Alone is the ledger with its first account only.
func (l Ledger) Alone() Ledger {
	l.accounts = l.accounts[:1:1]
	return l
}
