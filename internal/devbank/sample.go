package devbank

import (
	"maps"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// Plain is Sample Savings on the same Tuesday as First: one account in this currency, and much less said
// about each entry than Example Bank says. Its codes are numbers nobody else uses; it gives the day a
// purchase was made beside the day it was booked, and never a time, a card or an available balance. Its
// entries have no reference, but for a purchase and its refund that share one.
func Plain(currency string) Ledger {
	about := named(unpack[map[string][]entry]("accounts.json")[Sample][0], Everyday)
	about["currency"] = currency
	return Ledger{bank: Sample, at: begins, booked: true, accounts: []book{{
		about:   about,
		made:    []func(time.Time) []entry{func(at time.Time) []entry { return plain(at, currency) }},
		balance: 1412_77,
	}}}
}

// plain makes 13 weeks of entries up to the day of at, by how many days back each falls.
func plain(at time.Time, currency string) []entry {
	today := model.DateOf(at.In(Zone))
	var out []entry
	add := func(back int, credit bool, amount model.Cents, code, name string, e entry) {
		day := today.AddDays(-back)
		e = maps.Clone(e)
		e["transaction_amount"] = money(amount, currency)
		e["bank_transaction_code"] = map[string]any{"description": nil, "code": code, "sub_code": nil}
		e["credit_debit_indicator"] = "DBIT"
		side := "creditor"
		if credit {
			e["credit_debit_indicator"], side = "CRDT", "debtor"
		}
		e[side] = party(name)
		e["transaction_date"] = string(day)
		if _, ok := e["status"]; !ok {
			if back == 0 {
				e["status"] = model.StatusPending
			} else {
				e["status"] = model.StatusBooked
				e["booking_date"] = string(day.AddDays(1))
				e["value_date"] = string(day.AddDays(1))
			}
		}
		if _, ok := e["remittance_information"]; !ok {
			e["remittance_information"] = []string{name}
		}
		out = append(out, line(e))
	}
	none := entry{}
	for back := range 91 {
		if back%2 == 0 {
			add(back, false, 18_40+model.Cents(back*37%900), "201", "PANTRY LANE", none)
		}
		switch back % 7 {
		case 3:
			add(back, false, 52_10+model.Cents(back%5*100), "201", "ROADSIDE FUEL", entry{"merchant_category_code": "5541"})
		case 5:
			// Two alike in everything, as two coffees bought together are.
			coffee := entry{"merchant_category_code": "5812"}
			add(back, false, 3_80, "201", "HARBOUR CAFE", coffee)
			add(back, false, 3_80, "201", "HARBOUR CAFE", coffee)
		}
		switch back % 30 {
		case 12:
			add(back, false, 64_00, "220", "LAKESIDE ENERGY", entry{"merchant_category_code": "4900"})
		case 20:
			add(back, false, 150_00, "301", "ALEX ROBIN SAMPLE", entry{
				"creditor_account":       map[string]any{"iban": "GB82WEST12345698765432", "other": nil},
				"remittance_information": []string{"Savings"},
			})
		}
		if back%14 == 9 {
			add(back, false, 40_00, "401", "CASH CORNER ST", entry{"merchant_category_code": "6011"})
		}
	}
	shared := entry{"entry_reference": "0000004471", "merchant_category_code": "5942"}
	add(33, false, 24_99, "201", "LANTERN BOOKS", shared)
	add(31, true, 24_99, "202", "LANTERN BOOKS", shared)
	add(45, true, 35_00, "302", "JAMIE EXAMPLE", entry{"remittance_information": []string{"Tickets"}})
	// A fee the bank books with no booking date, only the day its value counts from.
	add(60, false, 2_50, "900", "MONTHLY FEE", entry{
		"status": model.StatusBooked, "value_date": string(today.AddDays(-59)),
	})
	return out
}
