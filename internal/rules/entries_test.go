package rules

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestOnlyWhatLeavesTheHouseholdIsSpending(t *testing.T) {
	const at = "2026-05-13 10:00"
	transfer := func(to model.Party, text ...string) model.Entry {
		return model.Entry{Code: "TRANSFER", Amount: 4100, Creditor: to, Text: text}
	}
	cases := []struct {
		name string
		e    model.Entry
		cost model.Cents // 0 when it is not listed
		way  model.WayKind
	}{
		{"own name at another bank, in other letters", transfer(model.Party{Name: "ROBIN  EXAMPLE", IBAN: "DE89370400440532013000"}), 0, ""},
		{"own name abroad, in the text alone", transfer(model.Party{}, "Robin Example"), 0, ""},
		{"an approved account's IBAN", transfer(model.Party{Name: "Joint", IBAN: "IE29AIBK93115212345678"}), 0, ""},
		{"a pocket that is not approved", transfer(model.Party{}, "To EUR Holidays"), 0, ""},
		{"a person whose name is like a currency", transfer(model.Party{}, "To ANA Example"), 4100, model.WayTransfer},
		{"a person who has an account, with an odd note", transfer(model.Party{Name: "Ana", OtherID: "x1"}, "To EUR"), 4100, model.WayTransfer},
		{"a company without an account", transfer(model.Party{Name: "Northlight Energy"}, "Bill 12"), 4100, model.WayDebit},
		{"a company with an account", transfer(model.Party{Name: "Harbour Joinery", IBAN: "DE89370400440532013000"}), 4100, model.WayTransfer},
		{"a card payment turned round", model.Entry{Code: "CARD_PAYMENT", Credit: true, Amount: 900, Card: model.Card{Last4: "2222"}}, -900, model.WayCard},
		{"money from someone else", model.Entry{Code: "TRANSFER", Credit: true, Amount: 900, Debtor: model.Party{Name: "Ana"}}, 0, ""},
		{"a declined entry", model.Entry{Code: "CARD_PAYMENT", Status: "RJCT", Amount: 900}, 0, ""},
		{"a pending entry", model.Entry{Code: "CARD_PAYMENT", Status: "PDNG", Amount: 900}, 900, model.WayOther},
	}
	for _, c := range cases {
		h := newHistory(t)
		h.add(h.clock(at), c.e)
		list := h.asOf(at).Purchases()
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

func TestWhatTheBankLeavesOutMatchesNoOwnAccount(t *testing.T) {
	h := newHistory(t)
	h.Entries = []model.Entry{{Status: "PDNG", Code: "TRANSFER", Amount: 700, BookingDate: "2026-05-13", Creditor: model.Party{OtherID: "x1"}}}
	h.Traces = []model.Trace{{Account: "savings", Amount: 700, BookingDate: "2026-05-13"}}
	h.Accounts = append(h.Accounts, model.Account{Hash: "savings"})
	if n := len(h.asOf("2026-05-13 10:00").Purchases()); n != 1 {
		t.Errorf("%d purchases, want 1", n)
	}
}

func TestPurchasesWithoutATimeComeLastInTheirDay(t *testing.T) {
	h := newHistory(t)
	noReference := model.Entry{Status: "PDNG", Code: "CARD_PAYMENT", Amount: 1, BookingDate: "2026-05-13"}
	h.Entries = append(h.Entries, noReference)
	h.buy("2026-05-13 09:00", 2)
	h.buy("2026-05-14 00:20", 3) // booked the day before, since the bank counts days in UTC
	h.buy("2026-05-13 18:00", 4)
	h.buy("2026-05-14 08:00", 5)
	h.Entries = append(h.Entries, model.Entry{Reference: "not a time", Status: "BOOK", Code: "CARD_PAYMENT", Amount: 6, BookingDate: "2026-05-13"})
	b := h.asOf("2026-05-14 12:00")
	want := []model.Cents{5, 4, 2, 1, 3, 6}
	for i, p := range b.Purchases() {
		if p.Cost != want[i] || p.At.IsZero() != (i > 2) {
			t.Errorf("place %d: %d at %v, want %d", i, p.Cost, p.At, want[i])
		}
	}
	if days := b.Week(0).Days; len(days) != 2 || days[0].Total != 5 || days[1].Total != 16 {
		t.Errorf("days %+v", days)
	}
}

func TestAnOriginalAmountIsNeverGuessed(t *testing.T) {
	pounds := func(change func(*model.Entry)) model.Entry {
		e := model.Entry{Code: "CARD_PAYMENT", Amount: 2945, Exchange: &model.Exchange{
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
		{"a fee inside the euro amount", pounds(func(e *model.Entry) { e.Exchange.InstructedAmount = "28.00" }), &model.Original{Currency: "GBP"}},
		{"money back", pounds(func(e *model.Entry) { e.Code, e.Credit = "CARD_REFUND", true }), &model.Original{Currency: "GBP"}},
		{"a rate the other way round", pounds(func(e *model.Entry) { e.Exchange.Currency = "GBP" }), nil},
		{"no rate", pounds(func(e *model.Entry) { e.Exchange = nil }), nil},
	}
	for _, c := range cases {
		got := PaidIn(c.e)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
