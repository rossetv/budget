package rules

import (
	"math"
	"slices"
	"syscall"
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
		{"the owner's name at an account that is not connected, as with a card repayment", transfer(model.Party{Name: "EXAMPLE  alex", IBAN: someIBAN}), 4100, model.WayTransfer},
		{"the owner's name alone", model.Entry{Kind: model.EntryUnknown, Amount: 4100, Creditor: model.Party{Name: "Alex Example"}}, 4100, model.WayOther},
		{"an approved account's number", transfer(model.Party{Name: "Joint", OtherID: "S-2"}), 0, ""},
		{"a pocket that is not approved, in an approved account's currency", transfer(model.Party{}, "To EUR Holidays"), 0, ""},
		{"words like a pocket in a currency no account has", transfer(model.Party{}, "To GBP Trip"), 4100, model.WayTransfer},
		{"a person whose name is like a currency", transfer(model.Party{}, "To ANA Example"), 4100, model.WayTransfer},
		{"a person with an account and an odd note", transfer(model.Party{Name: "Ana", OtherID: "x1"}, "To EUR"), 4100, model.WayTransfer},
		{"a direct debit the bank marks", model.Entry{Kind: model.EntryDebit, Amount: 4100, Creditor: model.Party{Name: "Northlight Energy"}}, 4100, model.WayDebit},
		{"refund on a card the bank gives no kind for", model.Entry{Credit: true, Amount: 900, Card: model.Card{Last4: "2222"}}, -900, model.WayCard},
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
		list := countedRows(h.asOf(at))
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
		{"names accounts only in repayments to the owner's own name", model.Entry{Kind: model.EntryTransfer, Amount: 1000, Creditor: model.Party{Name: "EXAMPLE  alex", IBAN: someIBAN}}, model.WayTransfer},
		{"marks direct debits", model.Entry{Kind: model.EntryDebit, Amount: 1000, Creditor: model.Party{Name: "Gym", IBAN: someIBAN}}, model.WayTransfer},
	}
	for _, c := range cases {
		h := newHistory(t)
		h.add(h.clock("2026-05-12 09:00"), c.other)
		h.add(h.clock("2026-05-13 09:00"), bill)
		if got := countedRows(h.asOf("2026-05-13 12:00"))[0].Way.Kind; got != c.want {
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
		if n := len(countedRows(h.asOf("2026-05-14 12:00"))); n != c.listed {
			t.Errorf("%s: %d listed, want %d", c.name, n, c.listed)
		}
	}
	h := newHistory(t)
	h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000, Creditor: model.Party{Name: "Jamie"}})
	h.Traces = []model.Trace{trace(func(*model.Trace) {})}
	if n := len(countedRows(h.asOf("2026-05-14 12:00"))); n != 1 {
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
	if len(countedRows(r)) != 1 || len(r.Keep().Moves) != 0 {
		t.Errorf("listed %d, moves %+v", len(countedRows(r)), r.Keep().Moves)
	}
}

func TestEachSideMatchesOnce(t *testing.T) {
	h := newHistory(t)
	h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000})
	h.add(h.clock("2026-05-13 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000})
	h.Traces = []model.Trace{{Account: "savings", Key: "in", Credit: true, Amount: 6000, Currency: "EUR", Day: "2026-05-13"}}
	list := countedRows(h.asOf("2026-05-14 12:00"))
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
	if n := len(countedRows(h.asOf("2026-05-14 12:00"))); n != 1 {
		t.Errorf("%d listed, want the card purchase", n)
	}
}

func TestAMoveOnceRecognisedStaysSo(t *testing.T) {
	h := newHistory(t)
	e := h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000})
	h.Kept.Moves = []model.Move{{Account: "main", Key: e.Key, Other: "gone"}}
	r := h.asOf("2026-05-14 12:00")
	if len(countedRows(r)) != 0 || len(r.Keep().Moves) != 1 {
		t.Errorf("spending %+v, moves %+v", countedRows(r), r.Keep().Moves)
	}
}

func TestPurchasesWithoutATimeComeLastInTheirDay(t *testing.T) {
	h := newHistory(t)
	h.Entries = append(h.Entries, model.Entry{Account: "main", Key: "a", Status: model.StatusPending, Kind: model.EntryCard, Amount: 1, Currency: "EUR", BookingDate: "2026-05-13"})
	h.buy("2026-05-13 09:00", 2)
	h.buy("2026-05-14 00:20", 3) // booked the day before, since the bank counts days in UTC
	h.buy("2026-05-13 18:00", 4)
	h.buy("2026-05-14 08:00", 5)
	h.Entries = append(h.Entries, model.Entry{Account: "main", Key: "b", Reference: "not a time", Status: model.StatusBooked, Kind: model.EntryCard, Amount: 6, Currency: "EUR", BookingDate: "2026-05-13"})
	made := h.add(h.clock("2026-05-14 08:30"), model.Entry{Kind: model.EntryCard, Amount: 7})
	h.Entries[len(h.Entries)-1].TransactionDate = "2026-05-12"
	r := h.asOf("2026-05-14 12:00")
	want := []model.Cents{5, 4, 2, 3, 1, 6, 7}
	for i, s := range countedRows(r) {
		if s.Cost != want[i] || s.At.IsZero() != (i > 2) {
			t.Errorf("place %d: %d at %v, want %d", i, s.Cost, s.At, want[i])
		}
	}
	if countedRows(r)[6].Day() != "2026-05-12" || made.Day() == "2026-05-12" {
		t.Errorf("the day the purchase was made is not its day")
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
		{"refund", dollars(func(e *model.Entry) { e.Credit = true }), "EUR", &model.Original{Currency: "USD", Amount: "12.34"}},
		{"to fewer decimals than the currency has", dollars(func(e *model.Entry) { e.Exchange.InstructedAmount = "12.5" }), "EUR", &model.Original{Currency: "USD", Amount: "12.50"}},
		{"an amount that is no number", dollars(func(e *model.Entry) { e.Exchange.InstructedAmount = "twelve" }), "EUR", &model.Original{Currency: "USD"}},
		{"from an account in pounds", dollars(func(e *model.Entry) { e.Exchange.Currency = "GBP" }), "GBP", &model.Original{Currency: "USD", Amount: "12.34"}},
		{"a currency that is no code", dollars(func(e *model.Entry) { e.Exchange.InstructedCurrency = "us dollar" }), "EUR", nil},
	}
	for _, c := range cases {
		got := paidIn(c.e, model.CurrencyOf(c.base), nil)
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
		for _, s := range countedRows(r) {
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
	// The processor time used so far: on a busy machine the clock also counts the wait for a turn.
	worked := func() time.Duration {
		var used syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &used); err != nil {
			t.Fatal(err)
		}
		return time.Duration(used.Utime.Nano() + used.Stime.Nano())
	}
	matching := func(days int, private bool) func() time.Duration {
		h := newHistory(t)
		for i := range days {
			h.pocketIn("savings", string(model.Date("2020-01-01").AddDays(i))+" 06:00", 4000)
		}
		s := newSorter(h.Ledger, "EUR")
		s.private = private
		return func() time.Duration {
			start := worked()
			found := s.pairs(h.Entries, h.Traces)
			took := worked() - start
			if len(found) != days {
				t.Fatalf("%d of %d days matched", len(found), days)
			}
			return took
		}
	}
	for _, private := range []bool{false, true} {
		matchShort, matchLong := matching(250, private), matching(1000, private)
		short, long := time.Duration(math.MaxInt64), time.Duration(math.MaxInt64)
		// Growing with the history gives about 4, with its square 12 to 16. A busy machine only ever adds to it, so
		// the fastest of each is compared, and tried again while they are too far apart. The short one is timed more
		// often, and the first rounds always run: a short time that is still too slow would hide a long one that is.
		for round := 1; round <= 25 && (round <= 3 || long > 10*short); round++ {
			for range 8 {
				short = min(short, matchShort())
			}
			long = min(long, matchLong())
		}
		if long > 10*short {
			t.Errorf("private %t: four times the history took %.1f times as long", private, float64(long)/float64(short))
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
