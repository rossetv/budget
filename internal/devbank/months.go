package devbank

import (
	"fmt"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// The two cards the household spends with: Alex, who owns whatever is not Sam's, and Sam.
const (
	AlexCard = "1111"
	SamCard  = "2222"
)

// payment is one made-up payment out of the current account. A payment with no card is a direct debit.
type payment struct {
	at     time.Time
	name   string
	mcc    string // empty where the bank gives none
	card   string
	amount model.Cents
}

// Quiet leaves in the current account only what comes from the pocket, so that a state can say exactly what
// was spent. The pay stays, as it is made for the ledger's moment.
func (l Ledger) Quiet() Ledger {
	moves := l.topUps()
	l.accounts = slices.Clone(l.accounts)
	main := &l.accounts[0]
	main.entries = slices.DeleteFunc(slices.Clone(main.entries), func(e entry) bool { return !moves[reference(e)] })
	return l
}

// WithMonths adds eight months of everyday spending to the current account, up to the day before the ledger's own:
// groceries, cafes (which the bank gives no category for), fuel, fares and the like, by Alex and by Sam, a Harbour Deli
// that both buy from, and one week in which a piece of furniture takes the week over its budget. Among it are five
// payments that come regularly: a gym every Thursday, StreamBox on the 9th at 13.99 since its last payment and 11.99
// before, a phone plan by direct debit on the 6th, a magazine on the 15th that stopped two months ago and a library
// on the 20th. They are made for the ledger's moment, and leave the balance as it is.
func (l Ledger) WithMonths() Ledger {
	l.accounts = slices.Clone(l.accounts)
	main := &l.accounts[0]
	main.made = append(slices.Clone(main.made), func(at time.Time) []entry { return entries(append(regular(at), everyday(at)...), "6d6f") })
	return l
}

// Limited adds to the current account what the household spent today: 98.00 on eating out, 100.50 on groceries
// and 52.00 on fuel. It is made for the ledger's moment, and leaves the balance as it is.
func (l Ledger) Limited() Ledger {
	l.accounts = slices.Clone(l.accounts)
	main := &l.accounts[0]
	main.made = append(slices.Clone(main.made), func(at time.Time) []entry {
		var spent []payment
		for i, p := range []payment{
			{name: "Noodle House", mcc: "5812", amount: 41_00},
			{name: "Saffron Table", mcc: "5812", amount: 30_00},
			{name: "Noodle House", mcc: "5812", amount: 27_00},
			{name: "Pantry Lane", mcc: "5411", amount: 62_40},
			{name: "Corner Grocer", mcc: "5411", amount: 38_10},
			{name: "Roadside Fuel", mcc: "5541", amount: 52_00},
		} {
			p.at, p.card = at.Add(-time.Duration(i+1)*time.Minute), AlexCard
			if day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location()); p.at.Before(day) {
				p.at = day.Add(time.Duration(i) * time.Second) // so that a ledger just after midnight keeps them on its day
			}
			spent = append(spent, p)
		}
		return entries(spent, "6c69")
	})
	return l
}

// entries makes the bank's lines of payments. The kind says the made-up set they belong to, in their references.
func entries(payments []payment, kind string) []entry {
	out := make([]entry, 0, len(payments))
	for i, p := range payments {
		day := string(model.DateOf(p.at))
		e := entry{
			"entry_reference":        fmt.Sprintf("%08x-%s-4000-8000-%012x", p.at.Unix(), kind, i),
			"transaction_amount":     money(p.amount, "EUR"),
			"creditor":               party(p.name),
			"debtor":                 party(""),
			"bank_transaction_code":  code("DIRECT_DEBIT", nil),
			"credit_debit_indicator": "DBIT",
			"status":                 model.StatusBooked,
			"booking_date":           day,
			"value_date":             day,
			"transaction_date":       day,
			"remittance_information": []string{p.name},
		}
		if p.mcc != "" {
			e["merchant_category_code"] = p.mcc
		}
		if p.card != "" {
			e["bank_transaction_code"] = code("CARD_PAYMENT", nil)
			e["debtor"] = party("ALEX ROBIN SAMPLE")
			e["debtor_account_additional_identification"] = []map[string]any{
				{"identification": p.card, "scheme_name": "CPAN", "issuer": "MASTERCARD"},
			}
		}
		out = append(out, line(e))
	}
	return out
}

// monthly gives the day of each of the last eight months, newest first, that fell before at.
func monthly(at time.Time, day, hour int) []time.Time {
	var out []time.Time
	y, m, _ := at.Date()
	for back := range 9 {
		if t := time.Date(y, m-time.Month(back), day, hour, 0, 0, 0, Zone); t.Before(at) {
			out = append(out, t)
		}
	}
	return out
}

// regular makes the payments that come on the same day every week or month.
func regular(at time.Time) []payment {
	var out []payment
	y, m, d := at.Date()
	for back := 1; back <= 240; back++ {
		if t := time.Date(y, m, d-back, 18, 0, 0, 0, Zone); t.Weekday() == time.Thursday {
			out = append(out, payment{at: t, name: "Harbour Gym", mcc: "7997", card: AlexCard, amount: 12_00})
		}
	}
	for i, t := range monthly(at, 9, 10) {
		price := model.Cents(11_99)
		if i == 0 {
			price = 13_99
		}
		out = append(out, payment{at: t, name: "StreamBox", mcc: "5815", card: AlexCard, amount: price})
	}
	for _, t := range monthly(at, 6, 8) {
		out = append(out, payment{at: t, name: "Linkup Mobile", amount: 24_00})
	}
	for _, t := range monthly(at, 15, 9) {
		if t.Before(at.AddDate(0, 0, -65)) {
			out = append(out, payment{at: t, name: "Pocket Reads", mcc: "5994", card: SamCard, amount: 5_99})
		}
	}
	for _, t := range monthly(at, 20, 9) {
		out = append(out, payment{at: t, name: "Lantern Library", mcc: "8231", card: SamCard, amount: 4_50})
	}
	return out
}

// everyday makes the rest of the spending, by how many days back each falls, from one to 240.
func everyday(at time.Time) []payment {
	var out []payment
	y, m, d := at.Date()
	for back := 1; back <= 240; back++ {
		day := func(hour int) time.Time { return time.Date(y, m, d-back, hour, back%60, 0, 0, Zone) }
		buy := func(hour int, name, mcc string, amount model.Cents) {
			card := AlexCard
			if back%3 == 0 {
				card = SamCard
			}
			out = append(out, payment{at: day(hour), name: name, mcc: mcc, card: card, amount: amount})
		}
		if back%3 == 1 {
			buy(17, "Pantry Lane", "5411", 18_00+model.Cents(back*37%2200))
		}
		if back%5 == 2 {
			// Both of them buy at Harbour Deli, turn and turn about.
			card := AlexCard
			if back/5%2 == 1 {
				card = SamCard
			}
			out = append(out, payment{at: day(12), name: "Harbour Deli", mcc: "5411", card: card, amount: 6_50 + model.Cents(back*17%900)})
		}
		if back%4 == 0 {
			buy(8, "Station Cafe", "", 3_80+model.Cents(back*29%170))
		}
		if back%9 == 5 {
			buy(15, "Pier Cafe", "", 4_20+model.Cents(back*31%190))
		}
		if back%11 == 3 {
			buy(20, "Noodle House", "5812", 14_00+model.Cents(back*13%800))
		}
		if back%6 == 1 {
			buy(7, "City Trams", "4112", 2_80+model.Cents(back*11%90))
		}
		if back%13 == 4 {
			buy(16, "Roadside Fuel", "5541", 45_00+model.Cents(back*7%1500))
		}
		if back%17 == 5 {
			buy(21, "Picture House", "7832", 11_50+model.Cents(back*7%250))
		}
		if back%23 == 7 {
			buy(13, "Lantern Books", "5942", 19_00+model.Cents(back*43%900))
		}
		if back%19 == 9 {
			buy(11, "Tidy Chemist", "5912", 7_20+model.Cents(back*19%620))
		}
		if back%61 == 20 {
			buy(14, "Flatpack Depot", "5200", 64_90+model.Cents(back%97))
		}
		if back == 24 {
			buy(15, "Maple Furniture", "5712", 520_00)
		}
	}
	return out
}
