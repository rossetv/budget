package rules

import (
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func rowOf(t *testing.T, r *Rules, key string) model.Spending {
	t.Helper()
	for _, s := range r.Spending() {
		if s.Key == key {
			return s
		}
	}
	t.Fatalf("row %s is not listed", key)
	return model.Spending{}
}

func TestEveryKindOfEntryIsListedAndTheAppLeavesOutWhatIsNotPlain(t *testing.T) {
	h := usual(t)
	add := func(at string, e model.Entry) string { return h.add(h.clock(at), e).Key }
	repay := add("2026-03-26 10:00", model.Entry{Kind: model.EntryTransfer, Amount: 7000, Creditor: model.Party{Name: "Alex Example", IBAN: someIBAN}})
	pocket := add("2026-03-26 10:01", model.Entry{Kind: model.EntryTransfer, Amount: 3000, Text: []string{"To EUR Savings"}})
	exchange := add("2026-03-26 10:02", model.Entry{Kind: model.EntryExchange, Amount: 900})
	check := add("2026-03-26 10:03", model.Entry{Kind: model.EntryCard, Card: model.Card{Last4: "1111"}})
	cancelled := add("2026-03-26 10:04", model.Entry{Kind: model.EntryCard, Status: "CNCL", Amount: 800})
	declined := add("2026-03-26 10:05", model.Entry{Kind: model.EntryCard, Status: "RJCT", Amount: 800})
	scheduled := add("2026-03-26 10:06", model.Entry{Kind: model.EntryTransfer, Status: "SCHD", Amount: 800})
	other := add("2026-03-26 10:07", model.Entry{Kind: model.EntryOther, Status: "OTHR", Amount: 800})
	foreign := add("2026-03-26 10:08", model.Entry{Kind: model.EntryCard, Currency: "GBP", Amount: 1234, Card: model.Card{Last4: "1111"}})
	foreignCancelled := add("2026-03-26 10:09", model.Entry{Kind: model.EntryCard, Currency: "GBP", Status: "CNCL", Amount: 500})
	h.balance(30000)
	r := h.asOf("2026-03-27 12:00")

	if s := rowOf(t, r, repay); s.Kind != model.KindPlain || s.Excluded || s.Cost != 7000 {
		t.Errorf("a repayment to the owner's name at an unconnected account: %+v", s)
	}
	for name, c := range map[string]struct {
		key  string
		kind model.Kind
	}{
		"pocket": {pocket, model.KindMove}, "exchange": {exchange, model.KindExchange}, "check": {check, model.KindCheck},
		"cancelled": {cancelled, model.KindCancelled}, "declined": {declined, model.KindDeclined},
		"scheduled": {scheduled, model.KindScheduled}, "other": {other, model.KindOther},
	} {
		if s := rowOf(t, r, c.key); s.Kind != c.kind || !s.Excluded || s.ExcludedBy != model.ExcludedApp || s.Spent() != 0 {
			t.Errorf("%s: %+v", name, s)
		}
	}
	for name, key := range map[string]string{"foreign": foreign, "foreign and cancelled": foreignCancelled} {
		s := rowOf(t, r, key)
		if s.Kind != model.KindForeign || !s.Excluded || s.Locked != model.LockedCurrency || s.Cost != 0 || s.Original == nil || s.Original.Currency != "GBP" {
			t.Errorf("%s: %+v", name, s)
		}
	}
	if got := r.Period(0).Spent; got != 7000 {
		t.Errorf("spent %d, want only the repayment", got)
	}
}

func TestAPersonsChoiceMovesTheFiguresAndOnlyForWhatCanBeCounted(t *testing.T) {
	h := usual(t)
	buy := h.add(h.clock("2026-03-26 12:00"), model.Entry{Kind: model.EntryCard, Amount: 9000, Card: model.Card{Last4: "1111"}})
	pocket := h.add(h.clock("2026-03-26 13:00"), model.Entry{Kind: model.EntryTransfer, Amount: 3000, Text: []string{"To EUR Savings"}})
	foreign := h.add(h.clock("2026-03-26 14:00"), model.Entry{Kind: model.EntryCard, Currency: "GBP", Amount: 1000})
	h.balance(60000)
	now := func(ex map[[2]string]bool) (model.Now, model.Cents, *Rules) {
		h.Exclusions = ex
		r := h.asOf("2026-03-27 12:00")
		return r.Now(), r.Period(0).Spent, r
	}
	base, baseSpent, _ := now(nil)
	if baseSpent != 9000 {
		t.Fatalf("spent %d", baseSpent)
	}

	left, spent, r := now(map[[2]string]bool{{"main", buy.Key}: true})
	if s := rowOf(t, r, buy.Key); !s.Excluded || s.ExcludedBy != model.ExcludedPerson {
		t.Errorf("excluded purchase: %+v", s)
	}
	if spent != 0 || left.BudgetLeft != base.BudgetLeft+9000 || left.Extra != base.Extra-9000 {
		t.Errorf("excluding a purchase: spent %d, left %d, extra %d, from left %d, extra %d", spent, left.BudgetLeft, left.Extra, base.BudgetLeft, base.Extra)
	}

	_, spent, r = now(map[[2]string]bool{{"main", pocket.Key}: false, {"main", foreign.Key}: false})
	if s := rowOf(t, r, pocket.Key); s.Excluded || s.Kind != model.KindMove || s.Spent() != 3000 {
		t.Errorf("included pocket move: %+v", s)
	}
	if s := rowOf(t, r, foreign.Key); !s.Excluded || s.Locked != model.LockedCurrency {
		t.Errorf("a foreign row cannot be included: %+v", s)
	}
	if spent != 12000 {
		t.Errorf("spent %d, want the purchase and the included move", spent)
	}
}

func TestIncomeNeverChangesWhatWasSpent(t *testing.T) {
	h := usual(t)
	h.buy("2026-03-26 12:00", 5000)
	h.paid("Larkspur Design Ltd", "2026-03-27 09:00", 210000)
	paid := h.Entries[len(h.Entries)-1]
	h.balance(250000)
	for _, ex := range []map[[2]string]bool{nil, {{"main", paid.Key}: false}, {{"main", paid.Key}: true}} {
		h.Exclusions = ex
		r := h.asOf("2026-03-27 12:00")
		if got := r.Period(0).Spent; got != 5000 {
			t.Errorf("exclusions %v: spent %d, want 5000", ex, got)
		}
		if s := rowOf(t, r, paid.Key); s.As != model.FlowIncome || s.Cost != -210000 {
			t.Errorf("paid row %+v", s)
		}
	}
}

func TestAStoredMoveWithNoOtherSideNoLongerHidesATransfer(t *testing.T) {
	h := newHistory(t)
	e := h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000, Creditor: model.Party{Name: "Alex Example", IBAN: someIBAN}})
	h.Kept.Moves = []model.Move{{Account: "main", Key: e.Key}}
	if s := rowOf(t, h.asOf("2026-05-14 12:00"), e.Key); s.Kind != model.KindPlain || s.Excluded {
		t.Errorf("a kept move without an other side still hides it: %+v", s)
	}
}

func TestExclusionsNeverChangeWhichTransfersAreOwnMoves(t *testing.T) {
	h := newHistory(t)
	out := h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Amount: 6000})
	in := h.add(h.clock("2026-05-12 09:00"), model.Entry{Kind: model.EntryTransfer, Credit: true, Amount: 6000, Account: "main"})
	h.Traces = []model.Trace{{Account: "savings", Key: "a", Credit: true, Amount: 6000, Currency: "EUR", Day: "2026-05-12"}}
	plain := h.asOf("2026-05-14 12:00")
	h.Exclusions = map[[2]string]bool{{"main", out.Key}: true, {"main", in.Key}: true}
	with := h.asOf("2026-05-14 12:00")
	if len(plain.Keep().Moves) != len(with.Keep().Moves) || len(plain.Keep().Moves) == 0 {
		t.Fatalf("moves %+v, with exclusions %+v", plain.Keep().Moves, with.Keep().Moves)
	}
	for _, k := range []string{out.Key, in.Key} {
		if a, b := rowOf(t, plain, k), rowOf(t, with, k); a.Kind != b.Kind {
			t.Errorf("%s: kind %q, with an exclusion %q", k, a.Kind, b.Kind)
		}
	}
	if x, y := plain.payments, with.payments; len(x.streams()) != len(y.streams()) {
		t.Errorf("exclusions changed the top-up arrivals")
	}
}

func TestAPocketMoveStaysAMoveWhenItsPocketAccountIsGone(t *testing.T) {
	h := usual(t)
	h.Accounts = append(h.Accounts, model.Account{Hash: "pounds", Connection: 1, Holder: "Alex Example", Name: "Pounds", OtherID: "S-9", Currency: "GBP", State: model.AccountOpen})
	h.buy("2026-03-26 12:00", 4000)
	move := h.add(h.clock("2026-03-26 13:00"), model.Entry{Kind: model.EntryTransfer, Amount: 3000, Text: []string{"To GBP Savings"}})
	h.balance(60000)
	before := h.asOf("2026-03-27 12:00")
	if s := rowOf(t, before, move.Key); s.Kind != model.KindMove || !s.Excluded {
		t.Fatalf("the move is not recognised while the account exists: %+v", s)
	}
	h.Kept = before.Keep()
	h.Accounts = slices.DeleteFunc(slices.Clone(h.Accounts), func(a model.Account) bool { return a.Hash == "pounds" })

	after := h.asOf("2026-03-27 12:00")
	if s := rowOf(t, after, move.Key); s.Kind != model.KindMove || !s.Excluded {
		t.Errorf("a remembered move is lost with its account: %+v", s)
	}
	if got, want := after.Period(0).Spent, before.Period(0).Spent; got != want {
		t.Errorf("spent %d, was %d", got, want)
	}
}

func TestRowsAfterTheCurrentPeriodAreNotListed(t *testing.T) {
	h := usual(t)
	h.buy("2026-03-26 12:00", 4000)
	h.balance(60000)
	base := h.asOf("2026-03-27 12:00")
	last := base.Period(0).Last
	spent := base.Period(0).Spent
	day := func(d model.Date, at string) string { return string(d) + " " + at }

	later := h.add(h.clock(day(last.AddDays(3), "10:00")), model.Entry{Kind: model.EntryCard, Amount: 1500, Card: model.Card{Last4: "1111"}})
	planned := h.add(h.clock(day(last.AddDays(5), "10:00")), model.Entry{Kind: model.EntryTransfer, Status: model.StatusScheduled, Amount: 800})
	soon := h.add(h.clock(day(last, "10:00")), model.Entry{Kind: model.EntryTransfer, Status: model.StatusScheduled, Amount: 700})

	r := h.asOf("2026-03-27 12:00")
	listed := map[string]bool{}
	for _, s := range r.Spending() {
		listed[s.Key] = true
		if ago := r.Ago(s.Day()); ago < 0 || ago > r.Oldest() {
			t.Errorf("row %s on %s is %d periods ago, outside 0..%d", s.Key, s.Day(), ago, r.Oldest())
		}
	}
	if listed[later.Key] || listed[planned.Key] {
		t.Errorf("rows after the current period are listed: booked %v, scheduled %v", listed[later.Key], listed[planned.Key])
	}
	if !listed[soon.Key] {
		t.Errorf("a scheduled row later in the current period is not listed")
	}
	if got := r.Period(0).Spent; got != spent {
		t.Errorf("spent %d, was %d", got, spent)
	}
}
