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
	if want := []string{"Savings", "Savings", "Savings (2)"}; !slices.Equal(names, want) {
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
