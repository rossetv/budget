package web

import (
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// given is what the owner of the account has called it, and the icon they gave it.
func given(t *testing.T, s *site, account string) (name, icon string) {
	t.Helper()
	l, err := s.store.Ledger(t.Context())
	must(t, err)
	for _, a := range l.Accounts {
		if a.Hash == account {
			return a.Given, a.Icon
		}
	}
	t.Fatalf("no account %q", account)
	return "", ""
}

func cardNames(t *testing.T, s *site) map[string]string {
	t.Helper()
	names, err := s.store.CardNames(t.Context())
	must(t, err)
	return names
}

func TestOnlyTheOwnerNamesAnAccountOrGivesItAnIcon(t *testing.T) {
	t.Parallel()
	s, _ := accountSite(t)
	body := `{"name":"  Holiday pot ","icon":"piggy"}`
	// Sam may see "main", and is neither its owner nor the admin.
	wantProblem(t, s.do(t, "PATCH", "/api/accounts/main", sam, body), http.StatusNotFound, model.ProblemNotFound)
	if w := s.do(t, "PATCH", "/api/accounts/main", alex, body); w.Code != http.StatusNoContent {
		t.Fatalf("the owner: %d %q", w.Code, w.Body.String())
	}
	if name, icon := given(t, s, "main"); name != "Holiday pot" || icon != "piggy" {
		t.Errorf("saved %q %q", name, icon)
	}
	// A stranger to the account, an unknown one, and a stranger to the app.
	for _, path := range []string{"/api/accounts/own", "/api/accounts/none"} {
		wantProblem(t, s.do(t, "PATCH", path, sam, body), http.StatusNotFound, model.ProblemNotFound)
	}
	if w := s.do(t, "PATCH", "/api/accounts/own", "stranger@example.test", body); w.Code != http.StatusForbidden {
		t.Errorf("someone not in the app: %d", w.Code)
	}
	// The admin does not own what is now Sam's, shared with them or not.
	must(t, s.store.GiveAccount(t.Context(), s.alex, "own", s.sam.ID))
	wantProblem(t, s.do(t, "PATCH", "/api/accounts/own", alex, body), http.StatusNotFound, model.ProblemNotFound)
	if w := s.do(t, "PATCH", "/api/accounts/own", sam, `{"icon":"car"}`); w.Code != http.StatusNoContent {
		t.Fatalf("a member who owns it: %d %q", w.Code, w.Body.String())
	}
	if name, icon := given(t, s, "own"); name != "" || icon != "car" {
		t.Errorf("saved %q %q", name, icon)
	}
}

func TestAnAccountsNameAndIconAreCheckedBeforeEitherIsSaved(t *testing.T) {
	t.Parallel()
	s, _ := accountSite(t)
	long := strings.Repeat("é", 30)
	for _, name := range []string{long, strings.Repeat("🐷", 30), "A"} {
		w := s.do(t, "PATCH", "/api/accounts/main", alex, `{"name":"`+name+`"}`)
		if got, _ := given(t, s, "main"); w.Code != http.StatusNoContent || got != name {
			t.Errorf("%q: %d, saved %q", name, w.Code, got)
		}
	}
	for _, body := range []string{
		`{"name":"` + long + `é"}`, `{"name":"` + strings.Repeat("🐷", 31) + `"}`, `{"name":"a\tb","icon":"car"}`,
		`{"name":"Good","icon":"rocket"}`, `{"name":"Good","icon":""}`, `{}`, `{"name":null}`, `{"name":"Good","colour":"red"}`,
	} {
		wantProblem(t, s.do(t, "PATCH", "/api/accounts/main", alex, body), http.StatusBadRequest, model.ProblemBadRequest)
	}
	if name, icon := given(t, s, "main"); name != "A" || icon != "" {
		t.Errorf("after the refused ones: %q %q", name, icon)
	}
}

func TestAnEmptyNameOrTheBanksOwnGivesTheBanksNameBack(t *testing.T) {
	t.Parallel()
	s, _ := accountSite(t)
	const bank = "Everyday money for the whole family"
	approve(t, s, "Other Bank", bank+", EUR")
	for _, account := range []struct{ id, bankName string }{{"main", "main"}, {bank + ", EUR", bank}} {
		path := "/api/accounts/" + strings.ReplaceAll(account.id, " ", "%20")
		for _, clear := range []string{"  ", " " + account.bankName + " "} {
			if w := s.do(t, "PATCH", path, alex, `{"name":"Mine"}`); w.Code != http.StatusNoContent {
				t.Fatalf("naming: %d %q", w.Code, w.Body.String())
			}
			w := s.do(t, "PATCH", path, alex, `{"name":"`+clear+`"}`)
			if name, _ := given(t, s, account.id); w.Code != http.StatusNoContent || name != "" {
				t.Errorf("%q: %d %q, left as %q", clear, w.Code, w.Body.String(), name)
			}
		}
	}
}

func TestOnlyTheAdminNamesACard(t *testing.T) {
	t.Parallel()
	s, _ := accountSite(t)
	wantProblem(t, s.do(t, "PATCH", "/api/cards/1111", sam, `{"name":"Sam's"}`), http.StatusForbidden, model.ProblemForbidden)
	for _, c := range []struct{ last4, body string }{
		{"111", `{"name":"x"}`}, {"11111", `{"name":"x"}`}, {"11a1", `{"name":"x"}`},
		{"1111", `{}`}, {"1111", `{"name":"` + strings.Repeat("x", 31) + `"}`}, {"1111", `{"name":"x","icon":"car"}`},
	} {
		wantProblem(t, s.do(t, "PATCH", "/api/cards/"+c.last4, alex, c.body), http.StatusBadRequest, model.ProblemBadRequest)
	}
	if got := cardNames(t, s); len(got) != 0 {
		t.Fatalf("saved %v", got)
	}
	if w := s.do(t, "PATCH", "/api/cards/1111", alex, `{"name":" Food card "}`); w.Code != http.StatusNoContent {
		t.Fatalf("naming: %d %q", w.Code, w.Body.String())
	}
	if got := cardNames(t, s); !maps.Equal(got, map[string]string{"1111": "Food card"}) {
		t.Errorf("saved %v", got)
	}
}

func TestAnEmptyCardNameOrItsOwnLabelClearsIt(t *testing.T) {
	t.Parallel()
	s, _ := accountSite(t)
	l, err := s.store.Ledger(t.Context())
	must(t, err)
	for _, a := range l.Accounts {
		if a.Hash == "main" {
			_, err = s.store.SaveRead(t.Context(), model.Read{Connection: a.Connection, At: noon, Accounts: []model.AccountRead{{
				Account: a.Hash, Ticks: a.Ticks, State: model.AccountOpen, Entries: []model.Entry{{
					Account: a.Hash, Reference: "r", Status: model.StatusBooked, Amount: 100, Currency: "EUR", Kind: model.EntryCard,
					BookingDate: "2027-03-01", Card: model.Card{Network: "mastercard", Last4: "1111"},
				}},
			}}})
			must(t, err)
		}
	}
	for _, clear := range []string{"", "Mastercard 1111", "Card 1111"} {
		must(t, s.store.NameCard(t.Context(), "1111", "Food card"))
		w := s.do(t, "PATCH", "/api/cards/1111", alex, `{"name":"`+clear+`"}`)
		if got := cardNames(t, s); w.Code != http.StatusNoContent || len(got) != 0 {
			t.Errorf("%q: %d %q, left %v", clear, w.Code, w.Body.String(), got)
		}
	}
}
