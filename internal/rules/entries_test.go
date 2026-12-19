package rules

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const someIBAN = "DE89370400440532013000"

func TestOnlyWhatLeavesTheHouseholdIsSpending(t *testing.T) {
	const at = "2026-05-13 10:00"
	transfer := func(to model.Party, text ...string) model.Entry {
		return model.Entry{Kind: model.EntryTransfer, Amount: 4100, Creditor: to, Text: text}
	}
	cases := []struct {
		name string
		e    model.Entry
		cost model.Cents // 0 when it is not listed
		way  model.WayKind
	}{
		{"the owner at another bank, in other letters", transfer(model.Party{Name: "EXAMPLE  alex", IBAN: someIBAN}), 0, ""},
		{"the owner abroad, named in the text alone", model.Entry{Kind: model.EntryUnknown, Amount: 4100, Creditor: model.Party{Name: "Alex Example"}}, 0, ""},
		{"an approved account's number", transfer(model.Party{Name: "Joint", OtherID: "S-2"}), 0, ""},
		{"a pocket that is not approved, in an approved account's currency", transfer(model.Party{}, "To EUR Holidays"), 0, ""},
		{"words like a pocket in a currency no account has", transfer(model.Party{}, "To GBP Trip"), 4100, model.WayTransfer},
		{"a person whose name is like a currency", transfer(model.Party{}, "To ANA Example"), 4100, model.WayTransfer},
		{"a person with an account and an odd note", transfer(model.Party{Name: "Ana", OtherID: "x1"}, "To EUR"), 4100, model.WayTransfer},
		{"a direct debit the bank marks", model.Entry{Kind: model.EntryDebit, Amount: 4100, Creditor: model.Party{Name: "Northlight Energy"}}, 4100, model.WayDebit},
		{"money back on a card the bank gives no kind for", model.Entry{Credit: true, Amount: 900, Card: model.Card{Last4: "2222"}}, -900, model.WayCard},
		{"a card payment turned round", model.Entry{Kind: model.EntryCard, Credit: true, Amount: 900, Card: model.Card{Last4: "2222"}}, -900, model.WayCard},
		{"a card without its digits", model.Entry{Kind: model.EntryCard, Amount: 900}, 900, model.WayOther},
		{"a fee", model.Entry{Kind: model.EntryOther, Amount: 300}, 300, model.WayOther},
		{"money from someone else", model.Entry{Kind: model.EntryTransfer, Credit: true, Amount: 900, Debtor: model.Party{Name: "Jamie"}}, 0, ""},
		{"an exchange", model.Entry{Kind: model.EntryExchange, Amount: 900}, 0, ""},
		{"a card check", model.Entry{Kind: model.EntryCard, Card: model.Card{Last4: "1111"}}, 0, ""},
		{"a declined entry", model.Entry{Kind: model.EntryCard, Status: "RJCT", Amount: 900}, 0, ""},
		{"a pending entry", model.Entry{Kind: model.EntryCard, Status: model.StatusPending, Amount: 900}, 900, model.WayOther},
	}
	for _, c := range cases {
		h := newHistory(t)
		h.add(h.clock(at), c.e)
		list := h.asOf(at).Spending()
		if c.cost == 0 {
			if len(list) != 0 {
				t.Errorf("%s: listed as %+v", c.name, list[0].Way)
			}
			continue
		}
		if len(list) != 1 || list[0].Cost != c.cost || list[0].Way.Kind != c.way {
			t.Errorf("%s: got %+v, want %d by %s", c.name, list, c.cost, c.way)
		}
	}
}

func TestADirectDebitIsGuessedOnlyWhereTheBankNamesAccountsAndMarksNoDebits(t *testing.T) {
	bill := model.Entry{Kind: model.EntryTransfer, Amount: 4100, Creditor: model.Party{Name: "Northlight Energy"}}
	cases := []struct {
		name  string
		other model.Entry
		want  model.WayKind
	}{
		{"names accounts", model.Entry{Kind: model.EntryTransfer, Amount: 1000, Creditor: model.Party{Name: "Jamie", IBAN: someIBAN}}, model.WayDebit},
		{"names none", model.Entry{Kind: model.EntryTransfer, Amount: 1000, Creditor: model.Party{Name: "Jamie"}}, model.WayTransfer},
		{"marks direct debits", model.Entry{Kind: model.EntryDebit, Amount: 1000, Creditor: model.Party{Name: "Gym", IBAN: someIBAN}}, model.WayTransfer},
	}
	for _, c := range cases {
		h := newHistory(t)
		h.add(h.clock("2026-05-12 09:00"), c.other)
		h.add(h.clock("2026-05-13 09:00"), bill)
		if got := h.asOf("2026-05-13 12:00").Spending()[0].Way.Kind; got != c.want {
			t.Errorf("a bank that %s: the bill is %s, want %s", c.name, got, c.want)
		}
	}
}

func TestAMatchingEntryElsewhereMakesAnOwnTransfer(t *testing.T) {
	out := model.Entry{Kind: model.EntryTransfer, Amount: 6000, Reference: "shared"}
	trace := func(change func(*model.Trace)) model.Trace {
		x := model.Trace{Account: "savings", Key: "in", Credit: true, Amount: 6000, Currency: "EUR", Day: "2026-05-14"}
		change(&x)
		return x
	}
	cases := []struct {
		name   string
		traces []model.Trace
		listed int
	}{
		{"a few days apart", []model.Trace{trace(func(*model.Trace) {})}, 0},
		{"too far apart", []model.Trace{trace(func(x *model.Trace) { x.Day = "2026-05-18" })}, 1},
		{"the same way round", []model.Trace{trace(func(x *model.Trace) { x.Credit = false })}, 1},
		{"another amount", []model.Trace{trace(func(x *model.Trace) { x.Amount = 6001 })}, 1},
		{"another currency", []model.Trace{trace(func(x *model.Trace) { x.Currency = "GBP" })}, 1},
		{"from someone named", []model.Trace{trace(func(x *model.Trace) { x.Named = model.NamedSomeone })}, 1},
		{"from an account that is not the owner's", []model.Trace{trace(func(x *model.Trace) { x.Other = model.MarkNumber("savings", someIBAN) })}, 1},
		{"paid to someone named", []model.Trace{trace(func(x *model.Trace) { x.Credit, x.Account = false, "main" })}, 1},
		{"from the owner's account by its mark", []model.Trace{trace(func(x *model.Trace) { x.Other = model.MarkNumber("savings", ownIBAN) })}, 0},
	}
	for _, c := range cases {
		h := newHistory(t)
		h.add(h.clock("2026-05-12 09:00"), out)
		h.Traces = c.traces
		if n := len(h.asOf("2026-05-14 12:00").Spending()); n != c.listed {
			t.Errorf("%s: %d listed, want %d", c.name, n, c.listed)
		}
	}
	h := newHistory(t)
	h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000, Creditor: model.Party{Name: "Jamie"}})
	h.Traces = []model.Trace{trace(func(*model.Trace) {})}
	if n := len(h.asOf("2026-05-14 12:00").Spending()); n != 1 {
		t.Errorf("a payment to someone named was taken for an own transfer")
	}
}

func TestOnlyAnOutAndAnInMakeAPair(t *testing.T) {
	h := newHistory(t)
	h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000})
	h.add(h.clock("2026-05-12 10:00"), model.Entry{Kind: model.EntryTransfer, Credit: true, Amount: 6000})
	h.add(h.clock("2026-05-12 11:00"), model.Entry{Kind: model.EntryTransfer, Credit: true, Amount: 7000})
	h.Traces = []model.Trace{{Account: "savings", Key: "in", Credit: true, Amount: 7000, Currency: "EUR", Day: "2026-05-12"}}
	r := h.asOf("2026-05-14 12:00")
	if len(r.Spending()) != 1 || len(r.Keep().Moves) != 0 {
		t.Errorf("listed %d, moves %+v", len(r.Spending()), r.Keep().Moves)
	}
}

func TestEachSideMatchesOnce(t *testing.T) {
	h := newHistory(t)
	h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000})
	h.add(h.clock("2026-05-13 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000})
	h.Traces = []model.Trace{{Account: "savings", Key: "in", Credit: true, Amount: 6000, Currency: "EUR", Day: "2026-05-13"}}
	list := h.asOf("2026-05-14 12:00").Spending()
	if len(list) != 1 || list[0].Day() != "2026-05-12" {
		t.Errorf("listed %+v, want the one a day off", list)
	}
}

func TestTheNearestPairIsTakenAndTheSameReferenceFirst(t *testing.T) {
	h := newHistory(t)
	out := h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000})
	h.Traces = []model.Trace{
		{Account: "holidays", Key: "a", Reference: "another", Credit: true, Amount: 6000, Currency: "EUR", Day: "2026-05-13"},
		{Account: "savings", Key: "b", Reference: out.Reference, Credit: true, Amount: 6000, Currency: "EUR", Day: "2026-05-13"},
		// Two traces alone are never a pair, though nearer to each other.
		{Account: "holidays", Key: "c", Amount: 6000, Currency: "EUR", Day: "2026-05-13"},
	}
	moves := h.asOf("2026-05-14 12:00").Keep().Moves
	if len(moves) != 2 || moves[0] != (model.Move{Account: "savings", Key: "b", Other: "main"}) || moves[1] != (model.Move{Account: "main", Key: out.Key, Other: "savings"}) {
		t.Errorf("moves %+v", moves)
	}
}

func TestASharedReferenceAloneIsNoTransfer(t *testing.T) {
	h := newHistory(t)
	h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryCard, Amount: 6000, Card: model.Card{Last4: "1111"}})
	h.Traces = []model.Trace{{Account: "savings", Key: "in", Reference: h.Entries[0].Reference, Credit: true, Amount: 6000, Currency: "EUR", Day: "2026-05-12"}}
	if n := len(h.asOf("2026-05-14 12:00").Spending()); n != 1 {
		t.Errorf("%d listed, want the card purchase", n)
	}
}

func TestAMoveOnceRecognisedStaysSo(t *testing.T) {
	h := newHistory(t)
	e := h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000})
	h.Kept.Moves = []model.Move{{Account: "main", Key: e.Key, Other: "gone"}}
	r := h.asOf("2026-05-14 12:00")
	if len(r.Spending()) != 0 || len(r.Keep().Moves) != 1 {
		t.Errorf("spending %+v, moves %+v", r.Spending(), r.Keep().Moves)
	}
}

func TestPurchasesWithoutATimeComeLastInTheirDay(t *testing.T) {
	h := newHistory(t)
	h.Entries = append(h.Entries, model.Entry{Account: "main", Key: "a", Status: model.StatusPending, Kind: model.EntryCard, Amount: 1, Currency: "EUR", BookingDate: "2026-05-13"})
	h.buy("2026-05-13 09:00", 2)
	h.buy("2026-05-14 00:20", 3) // booked the day before, since the bank counts days in UTC; its time falls on the next day in Dublin
	h.buy("2026-05-13 18:00", 4)
	h.buy("2026-05-14 08:00", 5)
	h.Entries = append(h.Entries, model.Entry{Account: "main", Key: "b", Reference: "not a time", Status: model.StatusBooked, Kind: model.EntryCard, Amount: 6, Currency: "EUR", BookingDate: "2026-05-13"})
	made := h.add(h.clock("2026-05-14 08:30"), model.Entry{Kind: model.EntryCard, Amount: 7})
	h.Entries[len(h.Entries)-1].TransactionDate = "2026-05-12"
	r := h.asOf("2026-05-14 12:00")
	want := []model.Cents{5, 3, 4, 2, 1, 6, 7}
	for i, s := range r.Spending() {
		if s.Cost != want[i] || s.At.IsZero() != (i > 3 && i != 6) {
			t.Errorf("place %d: %d at %v, want %d", i, s.Cost, s.At, want[i])
		}
	}
	if got := r.Spending()[1].At.Format("2006-01-02 15:04"); got != "2026-05-14 00:20" {
		t.Errorf("the purchase booked the day before shows its time at %s, want 00:20 the next day in Dublin", got)
	}
	if got := r.Spending()[6].At.Format("2006-01-02 15:04"); got != "2026-05-14 08:30" {
		t.Errorf("the purchase made on 2026-05-12 shows its time at %s, want 08:30 in Dublin", got)
	}
	if r.Spending()[6].Day() != "2026-05-12" || made.Day() == "2026-05-12" {
		t.Errorf("the day the purchase was made is not its day")
	}
}

func TestAPurchaseGivesItsTimeInThePersonsZoneAcrossTheBanksDay(t *testing.T) {
	utc := func(day string) time.Time {
		v, err := time.Parse("2006-01-02 15:04", day)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	h := newHistory(t)
	h.add(utc("2026-01-15 19:30"), model.Entry{Kind: model.EntryCard, Amount: 500})
	h.add(utc("2026-01-15 12:00"), model.Entry{Kind: model.EntryCard, Amount: 600})
	h.add(utc("2026-01-15 02:30"), model.Entry{Kind: model.EntryCard, Amount: 700})
	noTime := func(key, reference string, amount model.Cents) model.Entry {
		return model.Entry{Account: "main", Key: key, Reference: reference, Status: model.StatusBooked, Kind: model.EntryCard, Amount: amount, Currency: "EUR", BookingDate: "2026-01-15"}
	}
	h.Entries = append(h.Entries, noTime("short", "abc", 800), noTime("not-hex", "not a time", 900), noTime("year-1970", "0000004471", 1000))
	l := h.Ledger
	l.Accounts = slices.Clone(l.Accounts)
	read := utc("2026-01-16 12:00")
	l.Accounts[0].LastRead = read
	cases := []struct {
		zone  string
		at    map[model.Cents]string
		order []model.Cents
	}{
		{"Europe/Dublin", map[model.Cents]string{500: "2026-01-15 19:30", 600: "2026-01-15 12:00", 700: "2026-01-15 02:30"}, []model.Cents{500, 600, 700, 900, 800, 1000}},
		{"Asia/Almaty", map[model.Cents]string{500: "2026-01-16 00:30", 600: "2026-01-15 17:00", 700: "2026-01-15 07:30"}, []model.Cents{500, 600, 700, 900, 800, 1000}},
		{"America/New_York", map[model.Cents]string{500: "2026-01-15 14:30", 600: "2026-01-15 07:00", 700: "2026-01-14 21:30"}, []model.Cents{500, 600, 700, 900, 800, 1000}},
	}
	for _, c := range cases {
		got := New(l, read.In(zone(t, c.zone))).Spending()
		if len(got) != len(c.order) {
			t.Errorf("%s: %d listed, want %d", c.zone, len(got), len(c.order))
			continue
		}
		for i, s := range got {
			if s.Cost != c.order[i] {
				t.Errorf("%s place %d: %d, want %d", c.zone, i, s.Cost, c.order[i])
			}
			if s.Day() != "2026-01-15" {
				t.Errorf("%s place %d: day %s, want the bank's 2026-01-15", c.zone, i, s.Day())
			}
			want, timed := c.at[s.Cost]
			if timed != !s.At.IsZero() {
				t.Errorf("%s cost %d: at %v, want timed %v", c.zone, s.Cost, s.At, timed)
			} else if timed && s.At.Format("2006-01-02 15:04") != want {
				t.Errorf("%s cost %d: at %s, want %s", c.zone, s.Cost, s.At.Format("2006-01-02 15:04"), want)
			}
		}
	}
}

func TestATimeIsShownAtMostAMonthFromTheEntrysDayInUTC(t *testing.T) {
	utc := func(day string) time.Time {
		v, err := time.Parse("2006-01-02 15:04", day)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	h := newHistory(t)
	noTime := func(key, reference string, amount model.Cents) model.Entry {
		return model.Entry{Account: "main", Key: key, Reference: reference, Status: model.StatusBooked, Kind: model.EntryCard, Amount: amount, Currency: "EUR", BookingDate: "2026-01-15"}
	}
	// 6992572e is 2026-02-15 23:30 UTC, 31 days after the bank day.
	// 6992653e is 2026-02-16 00:30 UTC, 32 days after it, though still the 15th in New York.
	h.Entries = append(h.Entries, noTime("month-after", "6992572e", 500), noTime("month-and-a-day-after", "6992653e", 600))
	l := h.Ledger
	l.Accounts = slices.Clone(l.Accounts)
	read := utc("2026-01-16 12:00")
	l.Accounts[0].LastRead = read
	cases := []struct {
		zone string
		at   string
	}{
		{"Europe/Dublin", "2026-02-15 23:30"},
		{"Asia/Almaty", "2026-02-16 04:30"},
		{"America/New_York", "2026-02-15 18:30"},
	}
	for _, c := range cases {
		got := New(l, read.In(zone(t, c.zone))).Spending()
		var monthAfter, andADay *model.Spending
		for i := range got {
			switch got[i].Cost {
			case 500:
				monthAfter = &got[i]
			case 600:
				andADay = &got[i]
			}
		}
		if monthAfter == nil || andADay == nil {
			t.Errorf("%s: got %+v, want both entries", c.zone, got)
			continue
		}
		if got := monthAfter.At.Format("2006-01-02 15:04"); got != c.at {
			t.Errorf("%s: 31 days away shows %s, want %s", c.zone, got, c.at)
		}
		if !andADay.At.IsZero() {
			t.Errorf("%s: 32 days away shows %s, want no time", c.zone, andADay.At.Format("2006-01-02 15:04"))
		}
	}
}

func TestAnOriginalAmountIsNeverGuessed(t *testing.T) {
	pounds := func(change func(*model.Entry)) model.Entry {
		e := model.Entry{Kind: model.EntryCard, Amount: 2945, Exchange: &model.Exchange{
			Currency: "EUR", Rate: "0.8500000000000000", InstructedCurrency: "EUR", InstructedAmount: "29.45",
		}}
		change(&e)
		return e
	}
	cases := []struct {
		name string
		e    model.Entry
		want *model.Original
	}{
		{"a plain purchase", pounds(func(*model.Entry) {}), &model.Original{Currency: "GBP", Amount: "25.03"}},
		{"a fee inside the amount", pounds(func(e *model.Entry) { e.Exchange.InstructedAmount = "28.00" }), &model.Original{Currency: "GBP"}},
		{"money back", pounds(func(e *model.Entry) { e.Credit = true }), &model.Original{Currency: "GBP"}},
		{"a rate the other way round", pounds(func(e *model.Entry) { e.Exchange.Currency = "GBP" }), nil},
		{"no rate", pounds(func(e *model.Entry) { e.Exchange = nil }), nil},
	}
	for _, c := range cases {
		got := paidIn(c.e, model.CurrencyOf("EUR"), reference().Currencies)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestNothingIsGuessedForAnAccountInAnotherCurrency(t *testing.T) {
	// In the packed list a pound buys about 209 yen, so a guess would name the yen.
	e := model.Entry{Kind: model.EntryCard, Amount: 1000, Exchange: &model.Exchange{Currency: "GBP", Rate: "208.89"}}
	if got := paidIn(e, model.CurrencyOf("GBP"), reference().Currencies); got != nil {
		t.Errorf("from a rate alone: %+v", got)
	}
}

func TestTheBanksOwnOriginalAmountIsShown(t *testing.T) {
	dollars := func(change func(*model.Entry)) model.Entry {
		e := model.Entry{Kind: model.EntryCard, Amount: 1150, Exchange: &model.Exchange{
			Currency: "EUR", Rate: "1.0730", InstructedCurrency: "USD", InstructedAmount: "12.34",
		}}
		change(&e)
		return e
	}
	cases := []struct {
		name string
		e    model.Entry
		base string
		want *model.Original
	}{
		{"with a rate", dollars(func(*model.Entry) {}), "EUR", &model.Original{Currency: "USD", Amount: "12.34"}},
		{"without a rate", dollars(func(e *model.Entry) { e.Exchange.Rate = "" }), "EUR", &model.Original{Currency: "USD", Amount: "12.34"}},
		{"money back", dollars(func(e *model.Entry) { e.Credit = true }), "EUR", &model.Original{Currency: "USD", Amount: "12.34"}},
		{"to fewer decimals than the currency has", dollars(func(e *model.Entry) { e.Exchange.InstructedAmount = "12.5" }), "EUR", &model.Original{Currency: "USD", Amount: "12.50"}},
		{"an amount that is no number", dollars(func(e *model.Entry) { e.Exchange.InstructedAmount = "twelve" }), "EUR", &model.Original{Currency: "USD"}},
		{"from an account in pounds", dollars(func(e *model.Entry) { e.Exchange.Currency = "GBP" }), "GBP", &model.Original{Currency: "USD", Amount: "12.34"}},
		{"a currency that is no code", dollars(func(e *model.Entry) { e.Exchange.InstructedCurrency = "us dollar" }), "EUR", nil},
	}
	for _, c := range cases {
		got := paidIn(c.e, model.CurrencyOf(c.base), reference().Currencies)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestOnlyMoneyBackOnACardOrForADirectDebitIsARefund(t *testing.T) {
	cases := []struct {
		name string
		e    model.Entry
		cost model.Cents // 0 when it is not listed
	}{
		{"cash paid in", model.Entry{Kind: model.EntryCash, Credit: true, Amount: 20000}, 0},
		{"a refund of a purchase made in the bank's app", model.Entry{Kind: model.EntryCard, Credit: true, Amount: 2500, Debtor: model.Party{Name: "Harbour Cafe"}}, -2500},
		{"interest", model.Entry{Kind: model.EntryOther, Credit: true, Amount: 312}, 0},
		{"a direct debit paid back", model.Entry{Kind: model.EntryDebit, Credit: true, Amount: 4100, Debtor: model.Party{Name: "Northlight Energy"}}, -4100},
	}
	for _, c := range cases {
		h := newHistory(t)
		h.add(h.clock("2026-05-11 09:00"), model.Entry{Kind: model.EntryDebit, Amount: 4100, Creditor: model.Party{Name: "Northlight Energy"}})
		h.add(h.clock("2026-05-13 10:00"), c.e)
		r := h.asOf("2026-05-13 12:00")
		var costs []model.Cents
		for _, s := range r.Spending() {
			costs = append(costs, s.Cost)
		}
		want := []model.Cents{4100}
		if c.cost != 0 {
			want = []model.Cents{c.cost, 4100}
		}
		if !slices.Equal(costs, want) || r.Period(0).Spent != 4100+c.cost {
			t.Errorf("%s: listed %v and spent %d, want %v", c.name, costs, r.Period(0).Spent, want)
		}
	}
}

// Every request works the figures out again, so matching must grow with the history, not with its square.
func TestMatchingAYearsLongDailyTopUpGrowsWithTheHistory(t *testing.T) {
	took := func(days int) time.Duration {
		h := newHistory(t)
		for i := range days {
			h.pocketIn("savings", string(model.Date("2020-01-01").AddDays(i))+" 06:00", 4000)
		}
		s := newSorter(h.Ledger, "EUR")
		fastest := time.Duration(math.MaxInt64)
		for range 3 {
			start := time.Now()
			found := s.pairs(h.Entries, h.Traces)
			fastest = min(fastest, time.Since(start))
			if len(found) != days {
				t.Fatalf("%d of %d days matched", len(found), days)
			}
		}
		return fastest
	}
	short, long := took(250), took(1000)
	// Growing with the history gives about 4, with its square about 16; 10 leaves room for a busy runner.
	if long > 10*short {
		t.Errorf("four times the history took %.1f times as long", float64(long)/float64(short))
	}
}

// The packed rates are renewed only with the app, so with time they say less and less about a rate.
func TestAnOriginalIsNamedOnlyWhileThePackedRatesAreRecent(t *testing.T) {
	published, err := time.Parse(time.DateOnly, reference().Date)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		months int
		named  bool
	}{{0, true}, {5, true}, {7, false}} {
		h := newHistory(t)
		day := published.AddDate(0, c.months, 0).Format(time.DateOnly)
		h.add(h.clock(day+" 09:00"), model.Entry{Kind: model.EntryCard, Amount: 2945, Card: model.Card{Last4: "1111"}, Exchange: &model.Exchange{Currency: "EUR", Rate: "0.8500000000000000"}})
		got := h.asOf(day + " 12:00").Spending()[0].Original
		if (got != nil) != c.named || got != nil && *got != (model.Original{Currency: "GBP", Amount: "25.03"}) {
			t.Errorf("%d months after the rates were published: %+v", c.months, got)
		}
	}
}

func TestAnAccountConnectedTwiceIsAlwaysNamedTheSame(t *testing.T) {
	h := newHistory(t)
	h.Accounts = append(h.Accounts, model.Account{Hash: "again", Connection: 2, Holder: "Alex Example", Name: "Sample Savings", OtherID: "S-1", Currency: "EUR", State: model.AccountOpen})
	e := h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000, Creditor: model.Party{OtherID: "S-1"}})
	for range 20 {
		if moves := h.asOf("2026-05-14 12:00").Keep().Moves; len(moves) != 1 || moves[0] != (model.Move{Account: "main", Key: e.Key, Other: "again"}) {
			t.Fatalf("moves %+v", moves)
		}
	}
}

func TestAHandedInTableNamesACurrencyOnlyWhileRecent(t *testing.T) {
	h := newHistory(t)
	h.add(h.clock("2027-08-02 09:00"), model.Entry{Kind: model.EntryCard, Amount: 2945, Card: model.Card{Last4: "1111"}, Exchange: &model.Exchange{Currency: "EUR", Rate: "0.8500000000000000"}})
	for _, c := range []struct {
		date  string
		named bool
	}{{"2027-08-02", true}, {"2027-02-01", false}} {
		table := reference()
		table.Date = c.date
		if got := NewWith(h.Ledger, h.clock("2027-08-02 12:00"), table).Spending()[0].Original; (got != nil) != c.named {
			t.Errorf("a table of %s gives %+v", c.date, got)
		}
	}
}
