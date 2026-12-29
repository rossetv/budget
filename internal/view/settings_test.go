package view

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func TestSettingsSayWhenABankWithNothingCountedWasLastRead(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-05-04T11:30:00Z")
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("pocket", "Pocket", ""))
	h.read(conn, model.AccountRead{Account: "pocket", State: model.AccountOpen, NoBalance: true})
	h.now = h.now.Add(time.Hour)
	s, err := h.Settings(t.Context())
	h.must(err)
	got := s.Banks[0].Updated
	if got == nil || got.Format(time.RFC3339) != "2027-05-04T11:30:00Z" {
		t.Errorf("Settings says the bank was read at %v", got)
	}
}

// twoHeld is a household with the shared account and one of the admin's given to Sam, at a second bank.
func twoHeld(t *testing.T) *home {
	t.Helper()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("theirs", "Everyday, Current, EUR, ending 1111", "IE29AIBK93115212341111"))
	h.read(conn, counted("theirs", 4200))
	h.must(h.store.GiveAccount(t.Context(), h.alex, "theirs", h.sam.ID))
	return h
}

func TestSettingsSayOnlyTheNameAndOwnerOfSomeoneElsesAccount(t *testing.T) {
	t.Parallel()
	h := twoHeld(t)
	s, err := h.Settings(t.Context())
	h.must(err)
	got := s.Banks[1]
	if want := (model.AccountChoice{ID: "theirs", Name: "Everyday, Current, EUR, ending 1111", Owner: h.sam.ID}); len(got.Accounts) != 1 || got.Accounts[0] != want {
		t.Errorf("the admin gets %+v, want %+v", got.Accounts, want)
	}
	if got.Updated != nil {
		t.Errorf("and is told it was read at %v", got.Updated)
	}
	if own := s.Banks[0].Accounts[0]; own.Owner != 0 || own.Ending != "5678" || own.Currency != "EUR" {
		t.Errorf("the admin's own account shows %+v", own)
	}
}

func TestSettingsNameAnothersAccountARenewalLeftOutForDisconnectingAlone(t *testing.T) {
	t.Parallel()
	h := twoHeld(t)
	before, err := h.Settings(t.Context())
	h.must(err)
	if gone := before.Banks[1].Gone; gone == nil || len(gone) != 0 {
		t.Errorf("with every account listed, gone is %#v, not an empty list", gone)
	}
	h.approve(before.Banks[1].ID, "Sample Bank", h.now.AddDate(0, 0, 90), account("other", "Other", ""))
	s, err := h.Settings(t.Context())
	h.must(err)
	got := s.Banks[1]
	want := []model.GoneAccount{{Name: "Everyday, Current, EUR, ending 1111", Owner: h.sam.ID}}
	if !slices.Equal(got.Gone, want) || len(got.Accounts) != 1 || got.Accounts[0].ID != "other" {
		t.Errorf("the admin gets %+v and %+v gone", got.Accounts, got.Gone)
	}
}

func TestATopUpFromAnAccountTheAdminCannotSeeIsNamedByTheStatement(t *testing.T) {
	t.Parallel()
	var entries []model.Entry
	for _, day := range []model.Date{"2027-04-14", "2027-04-21", "2027-04-28"} {
		e := bought(day, "", 5000)
		e.Credit, e.Kind, e.Creditor, e.Card = true, model.EntryTransfer, model.Party{}, model.Card{}
		e.Debtor = model.Party{Name: "Statement Words", IBAN: "IE29AIBK93115212340000"}
		entries = append(entries, e)
	}
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000, entries...)
	h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("source", "Private Name", "IE29AIBK93115212340000"))
	from := func() string {
		s, err := h.Settings(t.Context())
		h.must(err)
		if len(s.Budget.Transfers) != 1 {
			t.Fatalf("got %d transfers", len(s.Budget.Transfers))
		}
		return s.Budget.Transfers[0].From
	}
	if got := from(); got != "Private Name" {
		t.Errorf("from the admin's own account: %q", got)
	}
	h.must(h.store.GiveAccount(t.Context(), h.alex, "source", h.sam.ID))
	if got := from(); got != "Statement Words" {
		t.Errorf("from Sam's account: %q", got)
	}
}

func TestTheAdminIsNotToldThatTheTransferComesFromAnAccountTheyCannotSee(t *testing.T) {
	t.Parallel()
	in, out := topUps("2027-04-12", "2027-04-19", "2027-04-26", "2027-05-03")
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000, in...)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("savings", "Private Name", "IE29AIBK93115212340000"))
	h.read(conn, leftOut("savings", out...))
	loses := func() bool {
		got, err := h.LosesTransfer(t.Context(), []string{"main", "savings"})
		h.must(err)
		return got
	}
	if !loses() {
		t.Error("putting in the admin's own account the transfer comes from asks nothing")
	}
	h.must(h.store.GiveAccount(t.Context(), h.alex, "savings", h.sam.ID))
	if loses() {
		t.Error("asking about Sam's private account says the transfer comes from it")
	}
	s, err := h.Settings(t.Context())
	h.must(err)
	if len(s.Budget.Transfers) != 1 || !s.Budget.Transfers[0].InUse {
		t.Fatalf("the budget follows none of %+v", s.Budget.Transfers)
	}
	sent, err := json.Marshal([]any{s.Budget, s.Budgets})
	h.must(err)
	if strings.Contains(string(sent), `"savings"`) {
		t.Errorf("Settings gives the account away: %s", sent)
	}
	h.must(h.store.SetViewers(t.Context(), h.sam, "savings", []int64{h.alex.ID}))
	if !loses() {
		t.Error("once everyone sees it, nothing is asked")
	}
}

func TestAnAccountThePickedPayOnceCameIntoIsAskedAboutBeforeItGoesIn(t *testing.T) {
	t.Parallel()
	pay := func(account string, days ...model.Date) (out []model.Entry) {
		for i, day := range days {
			out = append(out, model.Entry{Account: account, Reference: fmt.Sprintf("%s-%d", account, i), Status: model.StatusBooked, Credit: true, Amount: 45000,
				Currency: "EUR", Kind: model.EntryTransfer, BookingDate: day, Debtor: model.Party{Name: "Sample Studio", IBAN: "DE89370400440532013000"}})
		}
		return out
	}
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000, pay("main", "2027-04-12", "2027-04-19", "2027-04-26", "2027-05-03")...)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("old", "Old", "IE29AIBK93115212340000"), account("other", "Other", "IE29AIBK93115212340001"))
	old := pay("old", "2027-03-01", "2027-03-08", "2027-03-15", "2027-03-22")
	h.read(conn, counted("old", 500, old...), counted("other", 500))
	inUse := func() bool {
		s, err := h.Settings(t.Context())
		h.must(err)
		return slices.ContainsFunc(s.Budget.Transfers, func(r model.RegularTransfer) bool { return r.InUse })
	}
	s, err := h.Settings(t.Context())
	h.must(err)
	if len(s.Budget.Transfers) != 1 {
		t.Fatalf("transfers %+v", s.Budget.Transfers)
	}
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Matched: true, Pick: s.Budget.Transfers[0].ID}}}}, nil
	}))
	if !inUse() {
		t.Fatal("the budget does not follow the pay")
	}
	for account, want := range map[string]bool{"old": true, "other": false} {
		if got, err := h.LosesTransfer(t.Context(), []string{"main", account}); err != nil || got != want {
			t.Errorf("putting in %s loses it: %v, %v, want %v", account, got, err, want)
		}
	}
	// And so it is, once it is in and read.
	h.count("main", "old")
	h.read(conn, counted("old", 500, old...))
	if inUse() {
		t.Error("the budget still follows the pay, so the question was for nothing")
	}
}

func TestMoneyFromAnAccountCarriesTheOwnersNameForWhoMaySeeIt(t *testing.T) {
	t.Parallel()
	ibans := map[string]string{"one": "IE29AIBK93115212340001", "two": "IE29AIBK93115212340002"}
	var entries []model.Entry
	for i, day := range []model.Date{"2027-04-14", "2027-04-21", "2027-04-28"} {
		for hash, amount := range map[string]model.Cents{"one": 9000, "two": 5000} {
			e := bought(day, "", amount)
			e.Reference = fmt.Sprintf("%s-%d", hash, i)
			e.Credit, e.Kind, e.Creditor, e.Card = true, model.EntryTransfer, model.Party{}, model.Card{}
			e.Debtor = model.Party{Name: "Statement " + hash, IBAN: ibans[hash]}
			entries = append(entries, e)
		}
	}
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000, entries...)
	h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("one", "Pot", ibans["one"]), account("two", "Pot", ibans["two"]))

	// named is where the money is said to come from, and figures is everything else said about the budget.
	named := func() (from []string, figures string) {
		s, err := h.Settings(t.Context())
		h.must(err)
		if len(s.Budget.Transfers) != 2 || s.Budgets.Current == nil || len(s.Budgets.Entries) != 1 {
			t.Fatalf("got %d transfers and %d budgets", len(s.Budget.Transfers), len(s.Budgets.Entries))
		}
		for i := range s.Budget.Transfers {
			from = append(from, s.Budget.Transfers[i].From)
			s.Budget.Transfers[i].From = ""
		}
		from = append(from, s.Budgets.Current.Source, s.Budgets.Entries[0].Source)
		s.Budgets.Current.Source, s.Budgets.Entries[0].Source = "", ""
		period := h.period(h.alex, 0).Period
		// A move is named by its account, so that name follows the account's.
		for _, day := range period.Days {
			for i, p := range day.Purchases {
				if p.MoveName != "" {
					day.Purchases[i].Name, day.Purchases[i].MoveName = "", ""
				}
			}
		}
		return from, asJSON(t, []any{s.Budget, s.Budgets, period})
	}
	want := func(when string, names ...string) {
		t.Helper()
		if got, _ := named(); !slices.Equal(got, names) {
			t.Errorf("%s: the money is from %q, want %q", when, got, names)
		}
	}

	want("before any naming", "Pot", "Pot", "Pot", "Pot")
	_, before := named()
	h.must(h.store.NameAccount(t.Context(), h.alex, "one", "Bills, joint"))
	h.must(h.store.NameAccount(t.Context(), h.alex, "two", "Treats"))
	want("the admin's own", "Bills, joint", "Treats", "Bills, joint", "Bills, joint")
	if _, after := named(); after != before {
		t.Errorf("a name changed a figure:\n%s\nwant\n%s", after, before)
	}

	h.must(h.store.GiveAccount(t.Context(), h.alex, "one", h.sam.ID))
	h.must(h.store.NameAccount(t.Context(), h.sam, "one", "Rainy day money"))
	want("one of them Sam's", "Statement one", "Treats", "Statement one", "Statement one")
	h.must(h.store.SetViewers(t.Context(), h.sam, "one", []int64{h.alex.ID}))
	want("Sam lets the admin see it", "Rainy day money", "Treats", "Rainy day money", "Rainy day money")
}

// A bank's own id for an account is no number its owner knows.
func TestSettingsShowTheEndOfAnIBANOrACardNumberAlone(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000)
	numbered := func(hash, number string) model.Account {
		a := account(hash, "Savings", "")
		a.OtherID = number
		return a
	}
	h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90),
		numbered("internal", "3ad9b48e-d31f-4efc-9a94-623de0bcd377"), numbered("masked", "XXXX XXXX XXXX 4444"), numbered("number", "90000000009012"))
	s, err := h.Settings(t.Context())
	h.must(err)
	got := map[string]string{}
	for _, b := range s.Banks {
		for _, a := range b.Accounts {
			got[a.ID] = a.Ending
		}
	}
	want := map[string]string{"main": "5678", "internal": "", "masked": "4444", "number": "9012"}
	if !maps.Equal(got, want) {
		t.Errorf("the endings are %v, want %v", got, want)
	}
}

func TestMoneyFromAnOwnAccountIsNamedWithoutItsTypeCurrencyAndEnding(t *testing.T) {
	t.Parallel()
	var entries []model.Entry
	for _, day := range []model.Date{"2027-04-14", "2027-04-21", "2027-04-28"} {
		e := bought(day, "", 5000)
		e.Credit, e.Kind, e.Creditor, e.Card = true, model.EntryTransfer, model.Party{}, model.Card{}
		e.Debtor = model.Party{Name: "Statement Words", IBAN: "IE29AIBK93115212340000"}
		entries = append(entries, e)
	}
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000, entries...)
	h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("source", "Holidays, Current, EUR, ending 0000", "IE29AIBK93115212340000"))
	s, err := h.Settings(t.Context())
	h.must(err)
	if len(s.Budget.Transfers) != 1 || s.Budget.Transfers[0].From != "Holidays" {
		t.Errorf("the transfers are %+v, want one from Holidays", s.Budget.Transfers)
	}
}

func TestSettingsSayTheRateOfTheAdminsOwnCurrencyForTheBudgets(t *testing.T) {
	t.Parallel()
	h := translated(t, fakeRates{"2027-04-01": 500})
	plain, err := h.Settings(t.Context())
	h.must(err)
	if plain.Rate != nil {
		t.Errorf("in the account's currency there is nothing to translate: %+v", plain.Rate)
	}
	h.currency(h.alex, "KZT")
	s, err := h.Settings(t.Context())
	h.must(err)
	if s.Rate == nil || s.Rate.Rate != 500 || s.Rate.From.Code != "EUR" || s.Rate.To.Code != "KZT" || s.Rate.Why != "" {
		t.Errorf("%+v", s.Rate)
	}
	if s.Budget.Currency.Code != "EUR" {
		t.Errorf("amounts stay in the account's currency, not %s", s.Budget.Currency.Code)
	}
}

// Removing a person deletes their plan and what they keep by hand, so setup is told that there is some.
func TestSetupSaysWhoHasAPlanOrThingsKeptByHandAndNothingMore(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000)
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.SetUp = false }))
	has := func() []bool {
		s, err := h.Setup(t.Context())
		h.must(err)
		var out []bool
		for _, p := range s.Settings.People {
			if p.ID == h.sam.ID {
				out = append(out, p.Keeps)
			}
		}
		return out
	}
	if got := has(); !slices.Equal(got, []bool{false}) {
		t.Fatalf("with nothing of theirs, setup says %v", got)
	}
	line := h.planLines(h.sam, model.PlanLine{Name: "Rent", Amount: 100, Currency: "EUR", Every: model.EveryMonth, Monthday: 1})
	if got := has(); !slices.Equal(got, []bool{true}) {
		t.Errorf("with a plan, setup says %v", got)
	}
	s, err := h.Settings(t.Context())
	h.must(err)
	if slices.ContainsFunc(s.People, func(p model.PersonDetail) bool { return p.Keeps }) {
		t.Error("Settings says it too")
	}
	h.must(h.store.RemovePlanLine(t.Context(), h.sam, line[0]))
	_, err = h.store.AddAsset(t.Context(), h.sam, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "EUR", SetOn: "2027-04-20"})
	h.must(err)
	if got := has(); !slices.Equal(got, []bool{true}) {
		t.Errorf("with cash kept by hand, setup says %v", got)
	}
}

func TestSettingsGiveEarlierBudgetsTheRateOfTheFirstPeriodTheyWereUsedIn(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-04-13", "2222", 99), bought("2027-05-03", "2222", 30840))
	h.with(fakeRates{"2027-04-12": 420, "2027-04-20": 450, "2027-04-26": 480})
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackFrom = "2027-04-13" }))
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{
			budgetOf("", 40000, model.Weekly, 1),
			budgetOf("2027-04-19", 30000, model.Weekly, 1),
			budgetOf("2027-05-03", 20000, model.Weekly, 1),
		}}, nil
	}))
	h.currency(h.alex, "KZT")
	s, err := h.Settings(t.Context())
	h.must(err)
	if len(s.Budgets.Entries) != 3 {
		t.Fatalf("budgets %+v", s.Budgets.Entries)
	}
	now, second, first := s.Budgets.Entries[0], s.Budgets.Entries[1], s.Budgets.Entries[2]
	if now.Translated != nil || now.Rate != nil {
		t.Errorf("the present budget goes at today's rate, given once: %+v", now)
	}
	// The week of 19 April ends on the 25th, and the rate of the 20th is named as it is five days older.
	if second.Translated == nil || *second.Translated != 135000 || second.Rate.Rate != 450 || second.Rate.Day != "2027-04-20" {
		t.Errorf("the second budget %+v", second)
	}
	// Tracking began inside the week of 12 April.
	if first.Translated == nil || *first.Translated != 168000 || first.Rate.Rate != 420 || first.Rate.To.Code != "KZT" {
		t.Errorf("the first budget %+v", first)
	}
	if *first.Amount != 40000 || first.Currency.Code != "EUR" {
		t.Errorf("the account's amount stays: %+v", first)
	}

	for name, set := range map[string]func(){
		"no rate is known":           func() { h.with(fakeRates{}) },
		"the account's own currency": func() { h.currency(h.alex, "") },
	} {
		set()
		s, err := h.Settings(t.Context())
		h.must(err)
		for _, e := range s.Budgets.Entries {
			if e.Translated != nil || e.Rate != nil {
				t.Errorf("%s: %+v", name, e)
			}
		}
	}
}

func TestDisconnectingIsAskedAboutWhereTheAccountTheTransferComesIntoGoesWithTheBank(t *testing.T) {
	t.Parallel()
	var pay []model.Entry
	for i, day := range []model.Date{"2027-04-12", "2027-04-19", "2027-04-26", "2027-05-03"} {
		pay = append(pay, model.Entry{Account: "main", Reference: fmt.Sprint("pay-", i), Status: model.StatusBooked, Credit: true, Amount: 45000,
			Currency: "EUR", Kind: model.EntryTransfer, BookingDate: day, Debtor: model.Party{Name: "Sample Studio", IBAN: "DE89370400440532013000"}})
	}
	h, first := oneAccount(t, "2027-05-04T12:00:00Z", 1000, pay...)
	other := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("other", "Other", "IE29AIBK93115212340000"))
	h.count("main", "other")
	h.read(other, counted("other", 500))
	s, err := h.Settings(t.Context())
	h.must(err)
	if len(s.Budget.Transfers) != 1 {
		t.Fatalf("transfers %+v", s.Budget.Transfers)
	}
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Matched: true, Pick: s.Budget.Transfers[0].ID}}}}, nil
	}))
	loses := func(connection int64) bool {
		got, err := h.LosesTransferWithout(t.Context(), connection)
		h.must(err)
		return got
	}
	if !loses(first) {
		t.Error("disconnecting the bank the transfer comes into asks nothing")
	}
	if loses(other) {
		t.Error("disconnecting a bank it has nothing to do with is asked about")
	}
	h.approve(0, "Second Bank", h.now.AddDate(0, 0, 90), account("main", "Main account", "IE29AIBK93115212345678"))
	if loses(first) {
		t.Error("an account that stays through another bank is asked about")
	}
}
