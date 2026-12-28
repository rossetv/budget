package mcp

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// savings gives Alex an account of their own that nobody else sees, read a month ago.
func (h *home) savings(currency string, entries ...model.Entry) {
	h.t.Helper()
	ctx := h.t.Context()
	l, err := h.store.Ledger(ctx)
	h.must(err)
	saved := model.Account{Hash: "saved", UID: "uid-saved", Name: "Rainy Day", Kind: model.AccountSavings, Currency: currency, State: model.AccountOpen}
	main := l.Accounts[0]
	conn, err := h.store.SaveApproval(ctx, l.Connections[0].ID, model.BankID{Country: "IE", Name: "Example Bank"},
		model.Session{ID: "s-2", ValidUntil: noon.AddDate(0, 0, 90), Accounts: []model.Account{main, saved}})
	h.must(err)
	l, err = h.store.Ledger(ctx)
	h.must(err)
	i := slices.IndexFunc(l.Accounts, func(a model.Account) bool { return a.Hash == "saved" })
	for j := range entries {
		entries[j].Account = "saved"
	}
	h.must(noKeys(h.store.SaveRead(ctx, model.Read{Connection: conn, At: noon.Add(-30 * 24 * time.Hour), Accounts: []model.AccountRead{{
		Account: "saved", Ticks: l.Accounts[i].Ticks, State: model.AccountOpen, Entries: entries,
	}}})))
}

func monthly(name, amount string, day int, more map[string]any) map[string]any {
	line := map[string]any{"name": name, "amount": amount, "every": "month", "monthday": day}
	for k, v := range more {
		line[k] = v
	}
	return line
}

func lineNamed(t *testing.T, p planAnswer, name string) planLine {
	t.Helper()
	i := slices.IndexFunc(p.Lines, func(l planLine) bool { return l.Untrusted.Name == name })
	if i < 0 {
		t.Fatalf("no line %q in %+v", name, p.Lines)
	}
	return p.Lines[i]
}

func TestThePlanSaysWhatIsLeftLateAndNotKnownAndTakesAPickedPayment(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.savings("EUR")
	alex := h.claude("alex@example.com")

	var added planAdded
	_, failed := call(t, alex, "add_plan_lines", map[string]any{"lines": []any{
		monthly("Salary", "2000.00", 25, map[string]any{"incoming": true}),
		monthly("Flat", "500.00", 2, map[string]any{"account": "main"}),
		monthly("Cleaner", "40.00", 1, map[string]any{"by_hand": true}),
		monthly("Insurance", "10.00", 3, map[string]any{"account": "saved"}),
	}}, &added)
	if failed || len(added.Lines) != 4 {
		t.Fatalf("add: failed %v, %+v", failed, added)
	}

	var plan planAnswer
	said, _ := call(t, alex, "get_plan", nil, &plan)
	if plan.Left == nil || plan.Left.Amount != "1450.00" || !strings.Contains(said, "1450.00") {
		t.Errorf("left over %+v, said %q", plan.Left, said)
	}
	flat := lineNamed(t, plan, "Flat")
	if flat.Status != "late" || lineNamed(t, plan, "Cleaner").Status != "late" || lineNamed(t, plan, "Insurance").Status != "unknown" {
		t.Errorf("statuses: %+v", plan.Lines)
	}
	if !strings.Contains(said, "2 lines are late") || !strings.Contains(said, "1 line cannot be told") {
		t.Errorf("said %q", said)
	}

	var r refusal
	if _, failed := call(t, alex, "tick_plan_line", map[string]any{"id": flat.ID, "due": "2027-05-09", "mark": "paid"}, &r); !failed || r.Error.Field != "due" {
		t.Errorf("a day it does not fall due on: %+v", r)
	}
	var picks planPayments
	call(t, alex, "list_plan_line_payments", map[string]any{"id": flat.ID, "due": "2027-05-02"}, &picks)
	i := slices.IndexFunc(picks.Payments, func(p planPayment) bool { return p.Amount.Amount == "850.00" })
	if i < 0 {
		t.Fatalf("payments %+v", picks)
	}
	var ticked planChanged
	call(t, alex, "tick_plan_line", map[string]any{"id": flat.ID, "due": "2027-05-02", "mark": "paid", "payment": picks.Payments[i].ID}, &ticked)
	if ticked.Before == nil || ticked.Before.Status != "late" || ticked.After == nil || ticked.After.Status != "paid" || ticked.After.Times[0].Amount.Amount != "850.00" {
		t.Errorf("ticked %+v", ticked)
	}
	stored, err := h.store.Plan(t.Context(), h.alex, h.alex.ID)
	h.must(err)
	if stored.Lines[1].Words == "" || len(stored.Ticks) != 1 || stored.Ticks[0].Account != "main" || stored.Ticks[0].Day != "2027-05-02" {
		t.Errorf("kept words %q, ticks %+v", stored.Lines[1].Words, stored.Ticks)
	}
}

// Sam's line goes through an account Alex shows Sam and not Jamie, who is shown Sam's plan.
func TestASharedPlanIsOnlyLookedAtAndTellsNothingOfAnAccountNotSeen(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.savings("EUR", shop(bought("2027-05-02", "", 1234), "Example Insurer"))
	jamie, err := h.store.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.com", LookBack: model.LookBackMonth})
	h.must(err)
	h.must(h.store.SetViewers(t.Context(), h.alex, "saved", []int64{h.sam.ID}))
	sam, other := h.claude("sam@example.com"), h.claude("jamie@example.com")

	var added planAdded
	call(t, sam, "add_plan_lines", map[string]any{"lines": []any{monthly("Cover", "12.30", 2, map[string]any{"account": "saved"})}}, &added)
	id := added.Lines[0].ID
	if times := added.Lines[0].Times; times[0].Amount == nil || times[0].Amount.Amount != "12.34" {
		t.Fatalf("the payment is not the line's: %+v", times)
	}
	h.must(h.store.SetPlanViewers(t.Context(), h.sam, []int64{jamie.ID}))

	var own, theirs planAnswer
	call(t, other, "get_plan", nil, &own)
	if len(own.Shared) != 1 || own.Shared[0].Name != "Sam" {
		t.Fatalf("whose plans Jamie may see: %+v", own.Shared)
	}
	call(t, other, "get_plan", map[string]any{"of": h.sam.ID}, &theirs)
	got, err := json.Marshal(theirs)
	h.must(err)
	if theirs.Mine || len(theirs.Lines) != 1 || theirs.Lines[0].Account != nil {
		t.Errorf("Sam's plan to Jamie: %s", got)
	}
	for _, private := range []string{"Rainy Day", "saved", "12.34"} {
		if strings.Contains(string(got), private) {
			t.Errorf("Jamie is told %q: %s", private, got)
		}
	}
	for tool, args := range map[string]map[string]any{
		"change_plan_line":        {"id": id, "name": "Mine now"},
		"remove_plan_line":        {"id": id},
		"tick_plan_line":          {"id": id, "due": "2027-05-02", "mark": "paid"},
		"list_plan_line_payments": {"id": id, "due": "2027-05-02"},
	} {
		var r refusal
		if _, failed := call(t, other, tool, args, &r); !failed || r.Error.Code != model.ProblemForbidden {
			t.Errorf("%s on someone else's line: %+v", tool, r)
		}
	}
}

func TestAChangedLineKeepsThePaymentFoundByItsAmountAndLearnsNothing(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")
	var added planAdded
	call(t, alex, "add_plan_lines", map[string]any{"lines": []any{
		monthly("Choir", "850.00", 2, map[string]any{"account": "main"}), monthly("Club", "500.00", 2, map[string]any{"account": "main"})}}, &added)
	var changed planChanged
	call(t, alex, "change_plan_line", map[string]any{"id": added.Lines[0].ID, "amount": "900.00"}, &changed)
	if a := changed.After; a == nil || a.Status != "paid" || a.Times[0].Amount.Amount != "850.00" {
		t.Errorf("after: %+v", a)
	}
	stored, err := h.store.Plan(t.Context(), h.alex, h.alex.ID)
	h.must(err)
	if stored.Lines[0].Words != "" {
		t.Errorf("learned %q", stored.Lines[0].Words)
	}

	// Picked for the other line, it leaves this one.
	var picks planPayments
	call(t, alex, "list_plan_line_payments", map[string]any{"id": added.Lines[1].ID, "due": "2027-05-02"}, &picks)
	i := slices.IndexFunc(picks.Payments, func(p planPayment) bool { return p.Untrusted.TicksOff == "Choir" })
	if i < 0 {
		t.Fatalf("payments %+v", picks)
	}
	call(t, alex, "tick_plan_line", map[string]any{"id": added.Lines[1].ID, "due": "2027-05-02", "mark": "paid", "payment": picks.Payments[i].ID}, &changed)
	var plan planAnswer
	call(t, alex, "get_plan", nil, &plan)
	if lineNamed(t, plan, "Choir").Status == "paid" || lineNamed(t, plan, "Club").Status != "paid" {
		t.Errorf("lines %+v", plan.Lines)
	}
}

func TestAnotherCurrencyNeverMultipliesALinesAmount(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.savings("JPY")
	alex := h.claude("alex@example.com")

	var added planAdded
	call(t, alex, "add_plan_lines", map[string]any{"lines": []any{monthly("Gym", "12.50", 5, nil)}}, &added)
	id := added.Lines[0].ID
	kept := func() model.PlanLine {
		t.Helper()
		plan, err := h.store.Plan(t.Context(), h.alex, h.alex.ID)
		h.must(err)
		return plan.Lines[0]
	}

	for _, to := range []map[string]any{{"account": "saved"}, {"currency": "JPY"}, {"currency": "BHD"}, {"currency": "GBP"}} {
		to["id"] = id
		var r refusal
		_, failed := call(t, alex, "change_plan_line", to, &r)
		if l := kept(); !failed || r.Error.Field != "amount" || l.Amount != 1250 || l.Currency != "EUR" || l.Account != "" {
			t.Errorf("%v: %+v, kept %d %s on %q", to, r, l.Amount, l.Currency, l.Account)
		}
	}
	var changed planChanged
	call(t, alex, "change_plan_line", map[string]any{"id": id, "currency": "EUR"}, &changed)
	if l := kept(); l.Amount != 1250 || l.Currency != "EUR" {
		t.Errorf("the same currency: %d %s", l.Amount, l.Currency)
	}
	call(t, alex, "change_plan_line", map[string]any{"id": id, "account": "saved", "amount": "2000"}, &changed)
	if l := kept(); l.Amount != 2000 || l.Currency != "JPY" {
		t.Errorf("with the amount: %d %s", l.Amount, l.Currency)
	}
}

func TestAnAmountOnAnAccountNoLongerSeenIsReadInTheLinesCurrency(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.savings("EUR")
	h.must(h.store.SetViewers(t.Context(), h.alex, "saved", []int64{h.sam.ID}))
	sam := h.claude("sam@example.com")

	var added planAdded
	call(t, sam, "add_plan_lines", map[string]any{"lines": []any{monthly("Cover", "12.00", 2, map[string]any{"account": "saved"})}}, &added)
	h.must(h.store.SetViewers(t.Context(), h.alex, "saved", []int64{}))

	var changed planChanged
	call(t, sam, "change_plan_line", map[string]any{"id": added.Lines[0].ID, "currency": "JPY", "amount": "15"}, &changed)
	if a := changed.After; a == nil || a.Amount.String() != "EUR 15.00" {
		t.Errorf("after: %+v", a)
	}
}

func TestAChangedLineKeepsWhatWasNotGivenAndABadOneIsRefusedInWords(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")

	var added planAdded
	call(t, alex, "add_plan_lines", map[string]any{"lines": []any{monthly("Gym", "30.00", 5, map[string]any{"section": "Health"})}}, &added)
	id := added.Lines[0].ID

	var changed planChanged
	call(t, alex, "change_plan_line", map[string]any{"id": id, "amount": "35.50"}, &changed)
	if a := changed.After; a == nil || a.Amount.Amount != "35.50" || a.Monthday != 5 || a.Untrusted.Name != "Gym" || a.Untrusted.Section != "Health" {
		t.Errorf("after the amount alone: %+v", a)
	}
	changed = planChanged{} // an omitted field would keep what was decoded before
	call(t, alex, "change_plan_line", map[string]any{"id": id, "every": "week", "weekday": 3}, &changed)
	if a := changed.After; a == nil || a.Every != "week" || a.Weekday != 3 || a.Monthday != 0 {
		t.Errorf("after the rhythm: %+v", a)
	}

	var r refusal
	if _, failed := call(t, alex, "change_plan_line", map[string]any{"id": id, "name": " "}, &r); !failed || r.Error.Message != "A name has 1 to 60 characters." {
		t.Errorf("no name: %+v", r)
	}

	var removed planChanged
	call(t, alex, "remove_plan_line", map[string]any{"id": id}, &removed)
	var plan planAnswer
	call(t, alex, "get_plan", nil, &plan)
	if removed.Before == nil || removed.Before.Untrusted.Name != "Gym" || len(plan.Lines) != 0 {
		t.Errorf("removed %+v, left %+v", removed, plan.Lines)
	}
}

func TestARepeatingPaymentAddedToThePlanIsNotOfferedAgain(t *testing.T) {
	t.Parallel()
	var past []model.Entry
	for _, day := range []model.Date{"2027-02-04", "2027-03-04", "2027-04-04"} {
		past = append(past, shop(bought(day, "1111", 1299), "Example Streaming"))
	}
	past = append(past, shop(bought("2027-05-04", "1111", 1299), "Example Streaming"))
	h := newHome(t, past...)
	alex := h.claude("alex@example.com")

	var found planRepeats
	call(t, alex, "list_repeating_payments_for_plan", nil, &found)
	i := slices.IndexFunc(found.Payments, func(p planRepeat) bool { return p.Untrusted.Name == "Example Streaming" })
	if i < 0 {
		t.Fatalf("found %+v", found)
	}
	p := found.Payments[i]
	var added planAdded
	call(t, alex, "add_plan_lines", map[string]any{"lines": []any{map[string]any{"name": p.Untrusted.Name, "amount": p.Amount.Amount,
		"every": p.Every, "monthday": p.Monthday, "account": p.Account, "words": p.Untrusted.Words}}}, &added)
	var after planRepeats
	call(t, alex, "list_repeating_payments_for_plan", nil, &after)
	if len(added.Lines) != 1 || added.Lines[0].Status != "paid" || len(after.Payments) != len(found.Payments)-1 {
		t.Errorf("added %+v, offered %d then %d", added.Lines, len(found.Payments), len(after.Payments))
	}
}

func TestTheRepeatingPaymentsNameTheLineThatMayAlreadyBeThem(t *testing.T) {
	t.Parallel()
	var past []model.Entry
	for _, day := range []model.Date{"2027-02-04", "2027-03-04", "2027-04-04", "2027-05-04"} {
		past = append(past, shop(bought(day, "1111", 1299), "Example Streaming"))
	}
	h := newHome(t, past...)
	alex := h.claude("alex@example.com")
	var added planAdded
	call(t, alex, "add_plan_lines", map[string]any{"lines": []any{map[string]any{"name": "Films", "amount": "12.99",
		"every": "month", "monthday": 4, "by_hand": true}}}, &added)

	var found planRepeats
	said, _ := call(t, alex, "list_repeating_payments_for_plan", nil, &found)
	if len(found.Payments) != 1 || found.Payments[0].Untrusted.Like != "Films" {
		t.Errorf("found %+v", found)
	}
	if said != "Repeating payments not in the plan yet: 0 payments." {
		t.Errorf("said %q", said)
	}
}

func TestThePlanSaysAPastOneOffIsStillUnpaid(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.store.SetClock(func() time.Time { return h.now })
	alex := h.claude("alex@example.com")
	var added planAdded
	call(t, alex, "add_plan_lines", map[string]any{"lines": []any{
		map[string]any{"name": "Sofa", "amount": "70.00", "every": "once", "start": "2027-02-01", "by_hand": true}}}, &added)

	var plan planAnswer
	said, _ := call(t, alex, "get_plan", nil, &plan)
	sofa := lineNamed(t, plan, "Sofa")
	if len(sofa.LateBefore) != 1 || sofa.LateBefore[0].Due != "2027-02-28" || sofa.LateBefore[0].State != "late" {
		t.Fatalf("got %+v", sofa)
	}
	if !strings.Contains(said, "1 line has an earlier time not shown as paid") {
		t.Errorf("said %q", said)
	}
	if sofa.AmountNow == nil || sofa.AmountNow.Amount != "70.00" || sofa.AmountNow.Currency != "EUR" {
		t.Errorf("in this person's currency: %+v", sofa.AmountNow)
	}

	call(t, alex, "tick_plan_line", map[string]any{"id": sofa.ID, "due": "2027-02-28", "mark": "paid"}, &struct{}{})
	var after planAnswer
	call(t, alex, "get_plan", nil, &after)
	if got := lineNamed(t, after, "Sofa"); got.TickedBefore == nil || got.TickedBefore.Due != "2027-02-28" || got.TickedBefore.State != "paid" {
		t.Errorf("ticked: %+v", got)
	}
}

func TestThePlanSaysATimeMayBePaidByAPaymentOfAPayeeNotYetKnown(t *testing.T) {
	t.Parallel()
	paid := bought("2027-05-02", "", 5800)
	paid.Kind, paid.Card, paid.Creditor = model.EntryTransfer, model.Card{}, model.Party{Name: "Northwind"}
	h := newHome(t, paid)
	alex := h.claude("alex@example.com")
	var added planAdded
	call(t, alex, "add_plan_lines", map[string]any{"lines": []any{
		monthly("Broadband", "52.00", 2, map[string]any{"account": "main", "varies": true})}}, &added)

	var plan planAnswer
	said, _ := call(t, alex, "get_plan", nil, &plan)
	got := lineNamed(t, plan, "Broadband").Times[0]
	if got.State != "due" || got.Maybe == nil || got.Maybe.Amount.String() != "EUR 58.00" || got.Maybe.Untrusted.Name != "Northwind" || got.Maybe.Day != "2027-05-02" {
		t.Fatalf("got %+v %+v", got, got.Maybe)
	}
	if !strings.Contains(said, "1 time may be paid") {
		t.Errorf("said %q", said)
	}
	// The id is the one tick_plan_line takes.
	var changed struct{}
	if _, failed := call(t, alex, "tick_plan_line", map[string]any{"id": added.Lines[0].ID, "due": "2027-05-02", "mark": "paid", "payment": got.Maybe.Payment}, &changed); failed {
		t.Error("the payment was refused")
	}
}

func TestThePlanSaysWhatOfLastMonthWasTickedByHand(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	now := h.now
	h.store.SetClock(func() time.Time { return h.now })
	alex := h.claude("alex@example.com")
	var added planAdded
	h.now = now.AddDate(0, -2, 0)
	call(t, alex, "add_plan_lines", map[string]any{"lines": []any{monthly("Lessons", "30.00", 28, map[string]any{"by_hand": true})}}, &added)
	h.now = now
	call(t, alex, "tick_plan_line", map[string]any{"id": added.Lines[0].ID, "due": "2027-04-28", "mark": "paid"}, &struct{}{})
	var plan planAnswer
	call(t, alex, "get_plan", nil, &plan)
	if got := lineNamed(t, plan, "Lessons").DoneBefore; len(got) != 1 || got[0].Due != "2027-04-28" || got[0].State != "paid" {
		t.Errorf("got %+v", got)
	}
}

func TestThePlanSaysWhatPartOfABillIsPaid(t *testing.T) {
	t.Parallel()
	half := bought("2027-05-02", "", 40000)
	half.Kind, half.Card, half.Creditor = model.EntryTransfer, model.Card{}, model.Party{Name: "Example Rent"}
	h := newHome(t, half)
	alex := h.claude("alex@example.com")
	call(t, alex, "add_plan_lines", map[string]any{"lines": []any{monthly("Rent", "800.00", 2, map[string]any{"account": "main"})}}, &planAdded{})
	var plan planAnswer
	call(t, alex, "get_plan", nil, &plan)
	got := lineNamed(t, plan, "Rent").Times[0]
	if got.State == "paid" || got.Part == nil || got.Part.Amount.Amount != "400.00" || got.Part.AmountNow == nil || len(got.Part.Payments) != 1 || got.Part.Payments[0].Day != "2027-05-02" {
		t.Errorf("got %+v %+v", got, got.Part)
	}
	if plan.Paid.Amount != "400.00" || plan.ToPay.Amount != "400.00" {
		t.Errorf("paid %v, to pay %v", plan.Paid, plan.ToPay)
	}
}

func TestARepeatingMoveBetweenOwnAccountsIsToldAsOne(t *testing.T) {
	t.Parallel()
	var past []model.Entry
	for _, day := range []model.Date{"2027-02-04", "2027-03-04", "2027-04-04", "2027-05-04"} {
		move := bought(day, "", 5000)
		move.Kind, move.Card, move.Creditor, move.Text = model.EntryTransfer, model.Card{}, model.Party{}, []string{"To EUR Savings"}
		past = append(past, move)
	}
	h := newHome(t, past...)

	var found planRepeats
	said, _ := call(t, h.claude("alex@example.com"), "list_repeating_payments_for_plan", nil, &found)
	if len(found.Payments) != 1 || !found.Payments[0].Own || found.Payments[0].Incoming {
		t.Errorf("found %+v", found)
	}
	// Nothing to add by itself is not counted as missing from the plan.
	if said != "Repeating payments not in the plan yet: 0 payments." {
		t.Errorf("said %q", said)
	}
}

func TestSayingAPaymentAskedAboutIsNotItEndsTheQuestionAndLeavesTheTimeUnpaid(t *testing.T) {
	t.Parallel()
	paid := bought("2027-05-02", "", 5800)
	paid.Kind, paid.Card, paid.Creditor = model.EntryTransfer, model.Card{}, model.Party{Name: "Northwind"}
	h := newHome(t, paid)
	alex := h.claude("alex@example.com")
	var added planAdded
	call(t, alex, "add_plan_lines", map[string]any{"lines": []any{
		monthly("Broadband", "52.00", 2, map[string]any{"account": "main", "varies": true})}}, &added)
	var plan planAnswer
	call(t, alex, "get_plan", nil, &plan)
	asked := lineNamed(t, plan, "Broadband").Times[0].Maybe
	if asked == nil {
		t.Fatal("nothing was asked")
	}
	no := map[string]any{"id": added.Lines[0].ID, "due": "2027-05-02", "mark": "not_paid", "payment": asked.Payment}
	var changed planChanged
	if _, failed := call(t, alex, "tick_plan_line", no, &changed); failed {
		t.Fatal("the answer No was refused")
	}
	if got := changed.After.Times[0]; got.Maybe != nil && got.Maybe.Payment == asked.Payment || got.State == "paid" || got.Amount != nil {
		t.Errorf("after: %+v %+v", got, got.Maybe)
	}
	stored, err := h.store.Plan(t.Context(), h.alex, h.alex.ID)
	h.must(err)
	if stored.Lines[0].Words != "" || len(stored.Ticks) != 1 || stored.Ticks[0].Paid || stored.Ticks[0].Amount != nil || stored.Ticks[0].Day != "2027-05-02" {
		t.Errorf("kept %+v %+v", stored.Lines[0], stored.Ticks)
	}
}
