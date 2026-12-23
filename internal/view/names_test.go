package view

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const theirLabel = "Everyday, Current, EUR, ending 1111"

// namedHome is a household where main counts and is called "Household pot", and where Sam owns an account
// nobody counts, calls it "Rainy day money" and has ticked Jamie on it. Alex, the admin, may not see it.
func namedHome(t *testing.T) (h *home, conn int64, jamie model.Person) {
	t.Helper()
	paid := []model.Entry{}
	for _, day := range []model.Date{"2026-09-25", "2026-10-25", "2026-11-25"} {
		paid = append(paid,
			paidOut("theirs", "gym"+string(day), day, 3000, model.Party{Name: "Example Gym"}),
			paidOut("theirs", "clean"+string(day), day, 5500, model.Party{Name: "Sample Cleaner"}))
	}
	h = newHome(t, "2026-12-22T12:00:00Z")
	main := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main account, Current, EUR, ending 5678", "IE29ZZZZ93115212345678"))
	h.count("main")
	h.read(main, counted("main", 10000, bought("2026-12-21", "1111", 500)))
	h.setUp()
	conn = h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("theirs", theirLabel, "IE29ZZZZ93115212341111"))
	h.read(conn, leftOut("theirs", paid...))
	h.must(h.store.GiveAccount(t.Context(), h.alex, "theirs", h.sam.ID))
	var err error
	jamie, err = h.store.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.com", LookBack: model.LookBackEverything})
	h.must(err)
	h.must(h.store.SetViewers(t.Context(), h.sam, "theirs", []int64{jamie.ID}))
	h.planLines(h.sam, monthlyLine("Gym", "theirs", 25, 3000))
	h.planLines(jamie, monthlyLine("Gym", "theirs", 25, 3000))
	h.must(h.store.NameAccount(t.Context(), h.alex, "main", "Household pot"))
	h.must(h.store.SetAccountIcon(t.Context(), h.alex, "main", "house"))
	h.must(h.store.NameAccount(t.Context(), h.sam, "theirs", "Rainy day money"))
	h.must(h.store.SetAccountIcon(t.Context(), h.sam, "theirs", "piggy"))
	return h, conn, jamie
}

// everything is all that names an account or a card to this person, as it is sent.
func (h *home) everything(p model.Person) string {
	h.t.Helper()
	accounts, err := h.Accounts(h.t.Context(), p)
	h.must(err)
	month := h.planOf(p, p)
	profile, err := h.Profile(h.t.Context(), p)
	h.must(err)
	all := []any{accounts, month, profile, h.period(p, 0), h.purchases(p), h.search(p, model.SearchQuery{}), h.repeats(p)}
	for _, a := range accounts.Accounts {
		page, err := h.Account(h.t.Context(), p, a.ID)
		h.must(err)
		entries, err := h.AccountEntries(h.t.Context(), p, a.ID, "")
		h.must(err)
		all = append(all, page, entries)
	}
	if p.Admin {
		settings, err := h.Settings(h.t.Context())
		h.must(err)
		all = append(all, settings)
	}
	return asJSON(h.t, all)
}

func TestTheOwnersNameAndIconReachOnlyThoseWhoMaySeeTheAccount(t *testing.T) {
	t.Parallel()
	h, _, jamie := namedHome(t)
	short := shortName(model.Account{Name: theirLabel, Kind: model.AccountCurrent, Currency: "EUR", IBAN: "IE29ZZZZ93115212341111"})
	for _, p := range []model.Person{h.sam, jamie} {
		page, err := h.Account(t.Context(), p, "theirs")
		h.must(err)
		if page.Name != "Rainy day money" || page.BankName != short || page.Icon != "piggy" {
			t.Errorf("%s: the page shows %q, %+v", p.Name, page.Name, page.AccountLook)
		}
		entries, err := h.AccountEntries(t.Context(), p, "theirs", "")
		h.must(err)
		if e := entries.Entries[0]; e.Account != "Rainy day money" || e.AccountIcon != "piggy" {
			t.Errorf("%s: a row is from %q with %q", p.Name, e.Account, e.AccountIcon)
		}
		rows := h.search(p, model.SearchQuery{Text: "Sample Cleaner"}).Rows
		if len(rows) == 0 || rows[0].Account != "Rainy day money" || rows[0].AccountIcon != "piggy" {
			t.Errorf("%s: search finds %+v", p.Name, rows)
		}
		if got := h.repeats(p); len(got) != 1 || got[0].Account.Name != "Rainy day money" {
			t.Errorf("%s: repeats %+v", p.Name, got)
		}
		if got := h.planOf(p, p).Lines[0].Account; got == nil || got.Name != "Rainy day money" {
			t.Errorf("%s: the plan's line leaves %+v", p.Name, got)
		}
		main := h.purchases(p).Purchases[0]
		if got := h.period(p, 0).Accounts; !slices.Equal(got, []string{"Household pot"}) || main.Account != "Household pot" || main.AccountIcon != "house" {
			t.Errorf("%s: the counted account is %q, on a purchase %q with %q", p.Name, got, main.Account, main.AccountIcon)
		}
	}

	hidden := func(when string) {
		t.Helper()
		got := h.everything(h.alex)
		for _, secret := range []string{"Rainy day money", "piggy"} {
			if strings.Contains(got, secret) {
				t.Errorf("%s the admin is told %q in %s", when, secret, got)
			}
		}
		if !strings.Contains(got, theirLabel) {
			t.Errorf("%s the admin is not given the bank's label", when)
		}
	}
	hidden("listed,")
	s, err := h.Settings(t.Context())
	h.must(err)
	if theirs := s.Banks[1].Accounts[0]; theirs.Name != theirLabel || theirs.AccountLook != (model.AccountLook{}) {
		t.Errorf("the admin's bank page has %+v", theirs)
	}
	if own := s.Banks[0].Accounts[0]; own.Name != "Household pot" || own.BankName != "Main account" || own.Icon != "house" {
		t.Errorf("the admin's own account on the bank page is %+v", own)
	}

	h.approve(s.Banks[1].ID, "Sample Bank", h.now.AddDate(0, 0, 90), account("other", "Other", ""))
	hidden("left out by a renewal,")
	sams, err := h.Accounts(t.Context(), h.sam)
	h.must(err)
	if len(sams.LeftOut) != 1 || sams.LeftOut[0].Name != "Rainy day money" {
		t.Errorf("Sam is told that %+v is gone", sams.LeftOut)
	}
}

func TestAMemberWhoMayNotSeeAnAccountIsToldNeitherItsNameNorItsIcon(t *testing.T) {
	t.Parallel()
	h, _, jamie := namedHome(t)
	h.must(h.store.SetViewers(t.Context(), h.sam, "theirs", nil))
	got := h.everything(jamie)
	for _, secret := range []string{"Rainy day money", "piggy", "Everyday"} {
		if strings.Contains(got, secret) {
			t.Errorf("Jamie is told %q in %s", secret, got)
		}
	}
}

func TestSearchNeverSwapsTheNamesOfTwoAccountsLabelledAlike(t *testing.T) {
	t.Parallel()
	h := newHome(t, tuesday)
	for _, hash := range []string{"one", "two"} {
		conn := h.approve(0, "Bank "+hash, h.now.AddDate(0, 0, 90), account(hash, "Everyday", ""))
		h.count(append([]string{"one"}, hash)...)
		e := bought("2027-05-03", "", 100)
		e.Account, e.Creditor.Name = hash, "Shop "+hash
		h.read(conn, counted(hash, 1, e))
	}
	of := func() map[string]string {
		got := map[string]string{}
		for _, row := range h.search(h.alex, model.SearchQuery{}).Rows {
			got[row.Merchant] = row.Account
		}
		return got
	}
	h.must(h.store.NameAccount(t.Context(), h.alex, "one", "Bills"))
	h.must(h.store.NameAccount(t.Context(), h.alex, "two", "Treats"))
	if got := of(); got["Shop one"] != "Bills" || got["Shop two"] != "Treats" {
		t.Errorf("search says %v", got)
	}
	h.must(h.store.NameAccount(t.Context(), h.alex, "two", "Bills"))
	if got := of(); got["Shop one"] != "Bills" || got["Shop two"] != "Bills" {
		t.Errorf("a name typed twice is shown as %v", got)
	}
}

func TestABalanceReadWithoutEntriesShowsOnTheAccountsPagesAndChangesNoBudgetFigure(t *testing.T) {
	t.Parallel()
	h, conn := oneAccount(t, tuesday, 100000, bought("2027-05-03", "1111", 500))
	entriesRead := h.now
	h.now = h.now.Add(48 * time.Hour)
	figures := func() string {
		page := h.period(h.alex, 0)
		settings, err := h.Settings(t.Context())
		h.must(err)
		return asJSON(t, []any{page.Period, page.Updated, page.Missing, page.State, settings.Budget, settings.Banks[0].Updated})
	}
	before := figures()
	h.read(conn, model.AccountRead{Account: "main", State: model.AccountOpen, NoEntries: true, Balance: model.Balance{Amount: 4200}})

	if after := figures(); after != before {
		t.Errorf("the budget went from\n%s\nto\n%s", before, after)
	}
	page, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	row := page.Accounts[0]
	if row.Balance == nil || *row.Balance != 4200 || row.Worth == nil || *row.Worth != 4200 || page.Total != 4200 {
		t.Errorf("shows %v, worth %v, total %d", row.Balance, row.Worth, page.Total)
	}
	if row.Trouble == nil || *row.Trouble != model.TroubleEntries || row.Read == nil || !row.Read.Equal(entriesRead) {
		t.Errorf("trouble %v, read %v", row.Trouble, row.Read)
	}
	if page.Oldest == nil || !page.Oldest.Equal(h.now) {
		t.Errorf("the total is of %v", page.Oldest)
	}
	h.now = h.now.AddDate(0, 0, 100)
	one, err := h.Account(t.Context(), h.alex, "main")
	h.must(err)
	if one.Trouble == nil || *one.Trouble != model.TroubleEnded {
		t.Errorf("once access has ended, trouble %v", one.Trouble)
	}
}

func TestAnAccountWhoseEntriesWereNeverReadShowsItsBalanceAndNoTimeOfReading(t *testing.T) {
	t.Parallel()
	h := newHome(t, tuesday)
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main account", ""))
	h.count("main")
	h.read(conn, model.AccountRead{Account: "main", State: model.AccountOpen, NoEntries: true})
	one, err := h.Account(t.Context(), h.alex, "main")
	h.must(err)
	if one.Balance == nil || *one.Balance != 0 || one.Read != nil || one.Trouble == nil || *one.Trouble != model.TroubleEntries {
		t.Errorf("balance %v, read %v, trouble %v", one.Balance, one.Read, one.Trouble)
	}
}

func TestAnOldBalanceIsMarkedOldHoweverNewTheEntries(t *testing.T) {
	t.Parallel()
	h, conn := oneAccount(t, tuesday, 100000)
	h.now = h.now.Add(25 * time.Hour)
	h.read(conn, model.AccountRead{Account: "main", State: model.AccountOpen, NoBalance: true})
	one, err := h.Account(t.Context(), h.alex, "main")
	h.must(err)
	if one.Trouble == nil || *one.Trouble != model.TroubleOld {
		t.Errorf("trouble %v", one.Trouble)
	}
}

func TestAnOldBalanceIsMarkedOldThoughItsTransactionsCouldNotBeRead(t *testing.T) {
	t.Parallel()
	h, conn := oneAccount(t, tuesday, 100000)
	h.now = h.now.Add(time.Hour)
	h.read(conn, model.AccountRead{Account: "main", State: model.AccountOpen, NoEntries: true})
	balanceRead := h.now
	h.now = h.now.AddDate(0, 0, 20)
	one, err := h.Account(t.Context(), h.alex, "main")
	h.must(err)
	if one.Trouble == nil || *one.Trouble != model.TroubleOld || one.Read == nil || !one.Read.Equal(balanceRead) {
		t.Errorf("trouble %v, read %v", one.Trouble, one.Read)
	}
}

func TestACardsNameGoesWithItWhereverItIsShownAndNowhereElse(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-03", "1111", 500), bought("2027-01-05", "3333", 700))
	h.must(h.store.NameCard(t.Context(), "1111", "Groceries card"))
	h.must(h.store.NameCard(t.Context(), "3333", "Old card"))
	h.trackFrom("2027-04-01")

	settings, err := h.Settings(t.Context())
	h.must(err)
	named := func(ways []model.OwnedWay) bool {
		return slices.ContainsFunc(ways, func(w model.OwnedWay) bool { return w.Last4 == "1111" && w.Name == "Groceries card" })
	}
	profile, err := h.Profile(t.Context(), h.alex)
	h.must(err)
	me, err := h.Me(t.Context(), h.alex)
	h.must(err)
	if !named(settings.Ways) || !named(profile.Ways) || !named(me.Ways) {
		t.Errorf("ways in settings %+v, profile %+v, me %+v", settings.Ways, profile.Ways, me.Ways)
	}
	if len(settings.OlderWays) != 1 || settings.OlderWays[0].Name != "Old card" {
		t.Errorf("older cards %+v", settings.OlderWays)
	}
	if !slices.ContainsFunc(me.Ways, func(w model.OwnedWay) bool { return w.Last4 == "3333" && w.Name == "Old card" }) {
		t.Errorf("the admin's older card is %+v", me.Ways)
	}
	if way := h.purchases(h.sam).Purchases[0].Way; way.Name != "Groceries card" || way.Last4 != "1111" {
		t.Errorf("Sam sees a purchase paid with %+v", way)
	}
	sams, err := h.Profile(t.Context(), h.sam)
	h.must(err)
	if got := asJSON(t, sams.Ways); strings.Contains(got, "Groceries card") || strings.Contains(got, "1111") {
		t.Errorf("Sam is offered %s", got)
	}
}

func TestMissingAndUnreadableAccountsOfOneNameAreToldApartByTheirEndings(t *testing.T) {
	t.Parallel()
	h := newHome(t, tuesday)
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90),
		account("one", "Everyday", "IE29ZZZZ93115212341111"), account("two", "Spare", "IE29ZZZZ93115212342222"))
	h.count("one", "two")
	h.read(conn, counted("one", 1000))
	h.read(conn, model.AccountRead{Account: "one", State: model.AccountUnreadable})
	h.must(h.store.NameAccount(t.Context(), h.alex, "one", "Bills"))
	h.must(h.store.NameAccount(t.Context(), h.alex, "two", "Bills"))

	page := h.period(h.alex, 0)
	if !slices.Equal(page.Unusable, []string{"Bills ending 1111"}) || !slices.Equal(page.Missing, []string{"Bills ending 2222"}) {
		t.Errorf("cannot be read %q, missing %q", page.Unusable, page.Missing)
	}
}

func TestAMissingAccountIsToldApartFromAHealthyOneOfItsNameInEveryList(t *testing.T) {
	t.Parallel()
	h := newHome(t, tuesday)
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90),
		account("one", "Everyday", "IE29ZZZZ93115212341111"), account("two", "Spare", "IE29ZZZZ93115212342222"))
	h.count("one", "two")
	h.read(conn, counted("one", 1000))
	h.must(h.store.NameAccount(t.Context(), h.alex, "one", "Bills"))
	h.must(h.store.NameAccount(t.Context(), h.alex, "two", "Bills"))

	page := h.period(h.sam, 0)
	if !slices.Equal(page.Accounts, []string{"Bills ending 1111", "Bills ending 2222"}) || !slices.Equal(page.Missing, []string{"Bills ending 2222"}) {
		t.Errorf("accounts %q, missing %q", page.Accounts, page.Missing)
	}
}

func TestRepeatsOnTwoAccountsOfOneNameSayWhichByTheirEndings(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2026-12-22T12:00:00Z")
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90),
		account("one", "Everyday", "IE29ZZZZ93115212341111"), account("two", "Spare", "IE29ZZZZ93115212342222"))
	h.count("one", "two")
	for hash, amount := range map[string]model.Cents{"one": 3000, "two": 5500} {
		paid := []model.Entry{}
		for _, day := range []model.Date{"2026-09-25", "2026-10-25", "2026-11-25"} {
			paid = append(paid, paidOut(hash, hash+string(day), day, amount, model.Party{Name: "Example Gym " + hash}))
		}
		h.read(conn, counted(hash, 10000, paid...))
		h.must(h.store.NameAccount(t.Context(), h.alex, hash, "Bills"))
	}

	got := map[string]string{}
	for _, r := range h.repeats(h.alex) {
		got[r.Account.ID] = r.Account.Name
	}
	if got["one"] != "Bills ending 1111" || got["two"] != "Bills ending 2222" {
		t.Errorf("repeats are on %q", got)
	}
}
