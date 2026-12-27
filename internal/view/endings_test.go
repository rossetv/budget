package view

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// An account saved earlier may still have the end of its bank's own id in its label.
func TestABanksOwnIDEndsNoNameAndAccountsAreStillToldApart(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000)
	held := func(hash, label, currency, id string) model.Account {
		a := account(hash, label, "")
		a.Currency, a.OtherID = currency, id
		return a
	}
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90),
		held("one", "Savings, Current, EUR, ending d377", "EUR", "3ad9b48e-d377"),
		held("two", "Savings, Current, EUR, ending d488", "EUR", "77b2c1a0-d488"),
		held("usd", "Savings, Current, USD, ending d599", "USD", "91c4e2b7-d599"))
	h.count("main", "one")
	h.read(conn, counted("one", 1, sent("one", "2027-05-03", 100, "Rent", model.Party{Name: "Example Lettings"})),
		counted("two", 1, sent("two", "2027-05-02", 200, "Gas", model.Party{Name: "Example Gas"})), counted("usd", 1))

	sent := h.everything(h.alex)
	for _, tail := range []string{"ending d377", "ending d488", "ending d599", `"ending":"d`} {
		if strings.Contains(sent, tail) {
			t.Errorf("%q is sent", tail)
		}
	}
	page, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	names := []string{}
	for _, a := range page.Accounts {
		if a.ID != "main" {
			names = append(names, a.Name)
		}
	}
	slices.Sort(names)
	if want := []string{"Savings (EUR)", "Savings (EUR) (2)", "Savings (USD)"}; !slices.Equal(names, want) {
		t.Errorf("listed as %q", names)
	}
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	two := slices.DeleteFunc(slices.Clone(s.ledger.Accounts), func(a model.Account) bool { return a.Hash != "one" && a.Hash != "usd" })
	told := s.toldApart(two, shortName)
	if want := map[string]string{"one": "Savings (EUR)", "usd": "Savings (USD)"}; !maps.Equal(told, want) {
		t.Errorf("told apart as %q", told)
	}
	found, err := h.Search(t.Context(), h.alex, model.SearchQuery{Text: "Example"})
	h.must(err)
	in := []string{}
	for _, row := range found.Rows {
		in = append(in, row.Account)
	}
	if len(in) != 2 || in[0] == in[1] || strings.Contains(strings.Join(in, ""), "ending") {
		t.Errorf("found in %q", in)
	}
}

// namesOf is what the page of all accounts calls each one but the main account, by its hash.
func namesOf(h *home, p model.Person) map[string]string {
	page, err := h.Accounts(h.t.Context(), p)
	h.must(err)
	names := map[string]string{}
	for _, a := range page.Accounts {
		if a.ID != "main" {
			names[a.ID] = a.Name
		}
	}
	return names
}

func TestAccountsOfOneNameAndNoNumberKeepTheirCurrency(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000)
	held := func(hash, currency string) model.Account {
		a := account(hash, "Savings, "+currency, "")
		a.Currency = currency
		return a
	}
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), held("eur", "EUR"), held("usd", "USD"))
	h.count("main", "eur")
	h.read(conn, counted("eur", 1))

	if got, want := namesOf(h, h.alex), map[string]string{"eur": "Savings (EUR)", "usd": "Savings (USD)"}; !maps.Equal(got, want) {
		t.Errorf("the admin reads %q", got)
	}
	settings, err := h.Settings(t.Context())
	h.must(err)
	offered := []string{}
	for _, bank := range settings.Banks {
		for _, a := range bank.Accounts {
			if a.ID != "main" {
				offered = append(offered, a.Name)
			}
		}
	}
	slices.Sort(offered)
	if want := []string{"Savings (EUR)", "Savings (USD)"}; !slices.Equal(offered, want) {
		t.Errorf("Settings offers %q", offered)
	}
	// Sam sees the one that counts alone, and nothing in its name tells of the other.
	if got, want := namesOf(h, h.sam), map[string]string{"eur": "Savings"}; !maps.Equal(got, want) {
		t.Errorf("a member reads %q", got)
	}
}

func TestSearchNamesTheBankOfTwoAccountsNothingElseTellsApart(t *testing.T) {
	t.Parallel()
	h := newHome(t, tuesday)
	one := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("one", "Savings, EUR", ""))
	two := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("two", "Savings, EUR", ""))
	at := func(account string, amount model.Cents) model.Entry {
		e := bought("2027-05-02", "1111", amount)
		e.Account = account
		return e
	}
	h.count("one")
	h.read(one, counted("one", 1, at("one", 100)))
	h.read(two, leftOut("two", at("two", 200)))
	h.setUp()

	got := map[model.Cents]string{}
	for _, p := range h.search(h.alex, model.SearchQuery{}).Rows {
		got[p.Amount] = p.Account
	}
	if want := map[model.Cents]string{100: "Savings, EUR (Example Bank)", 200: "Savings, EUR (Sample Bank)"}; !maps.Equal(got, want) {
		t.Errorf("found in %v", got)
	}
}

func TestAnAccountCountedAmongAlikeOnesKeepsItsNameWhereverItIsSaid(t *testing.T) {
	t.Parallel()
	var entries []model.Entry
	for _, day := range []model.Date{"2027-04-14", "2027-04-21", "2027-04-28"} {
		e := bought(day, "", 5000)
		e.Credit, e.Kind, e.Creditor, e.Card = true, model.EntryTransfer, model.Party{}, model.Card{}
		e.Debtor = model.Party{Name: "Statement Words", OtherID: "77b2c1a0-d488"}
		entries = append(entries, e)
	}
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000, entries...)
	// Two logins at one bank.
	for hash, id := range map[string]string{"one": "3ad9b48e-d377", "two": "77b2c1a0-d488"} {
		a := account(hash, "Savings, EUR", "")
		a.OtherID = id
		_, err := h.store.SaveApproval(t.Context(), 0, model.BankID{Country: "IE", Name: "Sample Bank"},
			model.Session{ID: hash, ValidUntil: h.now.AddDate(0, 0, 90), Accounts: []model.Account{a}})
		h.must(err)
	}

	s, err := h.Settings(t.Context())
	h.must(err)
	if len(s.Budget.Transfers) != 1 || s.Budget.Transfers[0].From != "Savings (2)" {
		t.Errorf("the transfers are %+v, want one from Savings (2)", s.Budget.Transfers)
	}

	h.must(h.store.NameAccount(t.Context(), h.alex, "one", "Holiday"))
	if got, want := namesOf(h, h.alex), map[string]string{"one": "Holiday", "two": "Savings (2)"}; !maps.Equal(got, want) {
		t.Errorf("with one named, they read %q", got)
	}
}

func TestAPurchaseNamesWhichOfTwoAlikeAccountsItIsFrom(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000)
	// Two logins at one bank.
	conns := map[string]int64{}
	for hash, id := range map[string]string{"one": "3ad9b48e-d377", "two": "77b2c1a0-d488"} {
		a := account(hash, "Savings, EUR", "")
		a.OtherID = id
		conn, err := h.store.SaveApproval(t.Context(), 0, model.BankID{Country: "IE", Name: "Sample Bank"},
			model.Session{ID: hash, ValidUntil: h.now.AddDate(0, 0, 90), Accounts: []model.Account{a}})
		h.must(err)
		conns[hash] = conn
	}
	h.count("main", "one", "two")
	for hash, amount := range map[string]model.Cents{"one": 100, "two": 200} {
		e := bought("2027-05-03", "1111", amount)
		e.Account = hash
		h.read(conns[hash], counted(hash, 1, e))
	}

	got := map[model.Cents]string{}
	for _, row := range h.period(h.alex, 0).Period.Days[0].Purchases {
		got[row.Amount] = row.Account
	}
	if want := map[model.Cents]string{100: "Savings", 200: "Savings (2)"}; !maps.Equal(got, want) {
		t.Errorf("the purchases are from %v", got)
	}
}

func TestAPurchaseNamesItsAccountAsTheListDoesBesideAPrivateOne(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 1000)
	conns := map[string]int64{}
	for hash, id := range map[string]string{"one": "3ad9b48e-d377", "two": "77b2c1a0-d488"} {
		a := account(hash, "Savings, EUR", "")
		a.OtherID = id
		conn, err := h.store.SaveApproval(t.Context(), 0, model.BankID{Country: "IE", Name: "Sample Bank"},
			model.Session{ID: hash, ValidUntil: h.now.AddDate(0, 0, 90), Accounts: []model.Account{a}})
		h.must(err)
		conns[hash] = conn
	}
	h.count("main", "two")
	e := bought("2027-05-03", "1111", 200)
	e.Account = "two"
	h.read(conns["two"], counted("two", 1, e))

	read := func(p model.Person) []string {
		page := h.period(p, 0)
		return append([]string{page.Period.Days[0].Purchases[0].Account}, page.Accounts...)
	}
	if got, want := read(h.alex), []string{"Savings (2)", "Main account", "Savings (2)"}; !slices.Equal(got, want) {
		t.Errorf("the admin reads %q", got)
	}
	if got, want := read(h.sam), []string{"Savings", "Main account", "Savings"}; !slices.Equal(got, want) {
		t.Errorf("a member who sees one of the two reads %q", got)
	}
}
