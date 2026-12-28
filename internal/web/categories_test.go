package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// withPurchase is a household whose Main account holds these purchases from Kestrel Market.
func withPurchase(t *testing.T, references ...string) (*site, []string) {
	t.Helper()
	var entries []model.Entry
	for i, ref := range references {
		entries = append(entries, model.Entry{
			Account: "main", Reference: ref, Status: model.StatusBooked, Amount: 500 + model.Cents(i), Currency: "EUR",
			Kind: model.EntryCard, BookingDate: "2027-03-01", Creditor: model.Party{Name: "Kestrel Market"},
			Card: model.Card{Last4: "1111"},
		})
	}
	return withEntries(t, entries)
}

// withEntries is a household whose Main account holds these entries.
func withEntries(t *testing.T, entries []model.Entry, v ...model.View) (*site, []string) {
	t.Helper()
	s := household(t, v...)
	ctx := t.Context()
	main := model.Account{Hash: "main", UID: "uid-main", Holder: "Alex Example", Name: "Main", Kind: model.AccountCurrent,
		IBAN: "IE29AIBK93115212345678", Currency: "EUR", State: model.AccountOpen}
	conn, err := s.store.SaveApproval(ctx, 0, model.BankID{Country: "IE", Name: "Example Bank"},
		model.Session{ID: "approval", ValidUntil: noon.AddDate(0, 3, 0), Accounts: []model.Account{main}})
	must(t, err)
	must(t, s.store.Count(ctx, model.CountChoice{Accounts: []string{"main"}, Confirmed: []string{"main"}}, func(model.Ledger) model.Kept { return model.Kept{} }))
	l, err := s.store.Ledger(ctx)
	must(t, err)
	var ticks int64
	for _, a := range l.Accounts {
		if a.Hash == "main" {
			ticks = a.Ticks
		}
	}
	must(t, noKeys(s.store.SaveRead(ctx, model.Read{Connection: conn, At: noon, Accounts: []model.AccountRead{{
		Account: "main", Ticks: ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 10000}, Entries: entries,
	}}})))
	s.setUp(t)
	l, err = s.store.Ledger(ctx)
	must(t, err)
	var ids []string
	for _, e := range l.Entries {
		if e.Account == "main" {
			ids = append(ids, e.ID())
		}
	}
	return s, ids
}

func TestAnyPersonChangesTheCategories(t *testing.T) {
	t.Parallel()
	s, _ := withPurchase(t, "one")
	settings := func() model.Settings {
		t.Helper()
		w := s.do(t, "GET", "/api/settings", alex, "")
		if w.Code != http.StatusOK {
			t.Fatalf("settings: %d %s", w.Code, w.Body.String())
		}
		var out model.Settings
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	spending := 0
	for _, c := range settings().Categories {
		if !c.Income {
			spending++
		}
	}
	if spending != len(model.DefaultCategories) {
		t.Fatalf("a new household has %d spending categories, want the built-ins", spending)
	}

	for _, c := range []struct {
		body  string
		field string
	}{
		{`{"name":"","icon":"paw"}`, "name"},
		{`{"name":"Pets","icon":"no-such-icon"}`, "icon"},
	} {
		w := s.do(t, "POST", "/api/categories", alex, c.body)
		wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
		if p := problemIn(t, w); p.Field != c.field {
			t.Errorf("%s: field %q, want %q", c.body, p.Field, c.field)
		}
	}
	wantProblem(t, s.do(t, "POST", "/api/categories", sam, `{"name":"","icon":"paw"}`), http.StatusBadRequest, model.ProblemBadRequest)
	if w := s.do(t, "POST", "/api/categories", sam, `{"name":"Hobbies","icon":"paw"}`); w.Code != http.StatusNoContent {
		t.Fatalf("a member adding a category got %d %s", w.Code, w.Body.String())
	}
	var hobbies int64
	for _, c := range settings().Categories {
		if c.Name == "Hobbies" {
			hobbies = c.ID
		}
	}
	if hobbies == 0 {
		t.Fatal("the member's Hobbies was not added")
	}
	if w := s.do(t, "PATCH", "/api/categories/"+itoa(hobbies), sam, `{"name":"Crafts","icon":"drop"}`); w.Code != http.StatusNoContent {
		t.Fatalf("a member renaming a category got %d %s", w.Code, w.Body.String())
	}
	renamed := false
	for _, c := range settings().Categories {
		renamed = renamed || (c.ID == hobbies && c.Name == "Crafts" && c.Icon == "drop")
	}
	if !renamed {
		t.Error("the member's rename and new picture were not saved")
	}
	if w := s.do(t, "DELETE", "/api/categories/"+itoa(hobbies), sam, ""); w.Code != http.StatusNoContent {
		t.Fatalf("a member removing a category got %d %s", w.Code, w.Body.String())
	}
	for _, c := range settings().Categories {
		if c.ID == hobbies {
			t.Error("the member's category is still there after removing it")
		}
	}

	if w := s.do(t, "POST", "/api/categories", alex, `{"name":"Pets","icon":"paw"}`); w.Code != http.StatusNoContent {
		t.Fatalf("add: %d %s", w.Code, w.Body.String())
	}
	var pets int64
	for _, c := range settings().Categories {
		if c.Name == "Pets" {
			pets = c.ID
		}
	}
	if pets == 0 {
		t.Fatal("Pets was not added")
	}
	wantProblem(t, s.do(t, "POST", "/api/categories", alex, `{"name":"pets","icon":"paw"}`), http.StatusConflict, model.ProblemNameTaken)

	if w := s.do(t, "PATCH", "/api/categories/"+itoa(pets), alex, `{"name":"Animals","icon":"drop"}`); w.Code != http.StatusNoContent {
		t.Fatalf("rename: %d %s", w.Code, w.Body.String())
	}
	found := false
	for _, c := range settings().Categories {
		if c.ID == pets && c.Name == "Animals" && c.Icon == "drop" {
			found = true
		}
	}
	if !found {
		t.Error("Animals with its new picture was not saved")
	}
	wantProblem(t, s.do(t, "PATCH", "/api/categories/999", alex, `{"name":"Nothing","icon":"tag"}`), http.StatusNotFound, model.ProblemNotFound)
	if w := s.do(t, "DELETE", "/api/categories/"+itoa(pets), alex, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	wantProblem(t, s.do(t, "DELETE", "/api/categories/"+itoa(pets), alex, ""), http.StatusNotFound, model.ProblemNotFound)
}

func TestAPersonRenamesAMerchantAndGivesAPurchaseACategory(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one", "two", "three")
	purchase := func(id string) model.Purchase {
		t.Helper()
		w := s.do(t, "GET", "/api/period?ago=0", sam, "")
		if w.Code != http.StatusOK {
			t.Fatalf("period: %d %s", w.Code, w.Body.String())
		}
		var page model.PeriodPage
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		for _, d := range page.Period.Days {
			for _, p := range d.Purchases {
				if p.ID == id {
					return p
				}
			}
		}
		t.Fatalf("purchase %s is not on the page", id)
		return model.Purchase{}
	}
	put := func(id string, body string) model.Purchase {
		t.Helper()
		w := s.do(t, "PUT", "/api/purchases/"+id+"/category", sam, body)
		if w.Code != http.StatusOK {
			t.Fatalf("PUT %s: %d %s", body, w.Code, w.Body.String())
		}
		var p model.Purchase
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// A member may rename the merchant; the list then shows the new name and the bank's stays beside it.
	if w := s.do(t, "PATCH", "/api/merchants", sam, `{"merchant":"Kestrel Market","name":"Corner shop"}`); w.Code != http.StatusNoContent {
		t.Fatalf("rename: %d %s", w.Code, w.Body.String())
	}
	p := purchase(ids[0])
	if p.Name != "Corner shop" || p.Merchant != "Kestrel Market" || p.Category != "" {
		t.Fatalf("renamed purchase: %+v", p)
	}
	wantProblem(t, s.do(t, "PATCH", "/api/merchants", sam, `{"merchant":"","name":"x"}`), http.StatusBadRequest, model.ProblemBadRequest)
	if w := s.do(t, "PATCH", "/api/merchants", sam, `{"merchant":"Kestrel Market","name":"`+strings.Repeat("a", 31)+`"}`); w.Code != http.StatusBadRequest {
		t.Errorf("a 31-character name got %d", w.Code)
	}

	// A pick is for this purchase and the merchant's later ones; the ones already there keep what they show.
	got := put(ids[0], `{"categoryId":4}`)
	if got.Category != "Shopping" || got.CategoryID != 4 {
		t.Fatalf("pick: %+v", got)
	}
	if other := purchase(ids[1]); other.CategoryID != 0 {
		t.Errorf("another purchase of the merchant changed: %+v", other)
	}
	got = put(ids[1], `{"categoryId":0}`)
	if got.Category != "" || got.CategoryID != 0 {
		t.Fatalf("uncategorised: %+v", got)
	}
	if first := purchase(ids[0]); first.CategoryID != 4 {
		t.Errorf("an earlier pick changed: %+v", first)
	}

	// The category is required, and the merchant is not a field any more.
	for _, body := range []string{`{}`, `{"categoryId":null}`, `{"merchant":true,"categoryId":4}`} {
		wantProblem(t, s.do(t, "PUT", "/api/purchases/"+ids[0]+"/category", sam, body), http.StatusBadRequest, model.ProblemBadRequest)
	}

	wantProblem(t, s.do(t, "PUT", "/api/purchases/nothing/category", alex, `{"categoryId":4}`), http.StatusNotFound, model.ProblemNotFound)
	wantProblem(t, s.do(t, "PUT", "/api/purchases/nothing/category", sam, `{"categoryId":4}`), http.StatusForbidden, model.ProblemOutOfReach)
	wantBadField := s.do(t, "PUT", "/api/purchases/"+ids[0]+"/category", sam, `{"categoryId":999}`)
	wantProblem(t, wantBadField, http.StatusBadRequest, model.ProblemBadRequest)
	if p := problemIn(t, wantBadField); p.Field != "categoryId" {
		t.Errorf("missing category names field %q", p.Field)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// noKeys drops the new entries SaveRead names, for a test that needs only its error.
func noKeys(_ []model.EntryKey, err error) error { return err }

// The page sends what was typed as the name it replaces, which the server stored without its direction characters.
func TestAShopNameTypedWithDirectionCharactersCanBeRenamedAgain(t *testing.T) {
	t.Parallel()
	s, _ := withPurchase(t, "one")
	typed := "Corner\u202e shop"
	for _, body := range []string{
		`{"merchant":"Kestrel Market","name":"` + typed + `","was":""}`,
		`{"merchant":"Kestrel Market","name":"Bakery","was":"` + typed + `"}`,
	} {
		if w := s.do(t, "PATCH", "/api/merchants", sam, body); w.Code != http.StatusNoContent {
			t.Fatalf("rename %q: %d %s", body, w.Code, w.Body.String())
		}
	}
}

func TestOnlyAShopThatIsThereCanBeRenamed(t *testing.T) {
	t.Parallel()
	s, _ := withPurchase(t, "one")
	rename := func(merchant, name string) *httptest.ResponseRecorder {
		return s.do(t, "PATCH", "/api/merchants", sam, `{"merchant":"`+merchant+`","name":"`+name+`"}`)
	}
	for _, name := range []string{"Junk", ""} {
		wantProblem(t, rename("never seen shop", name), http.StatusNotFound, model.ProblemNotFound)
	}
	l, err := s.store.Ledger(t.Context())
	must(t, err)
	if len(l.Merchants) != 0 {
		t.Errorf("a refused rename left %+v", l.Merchants)
	}
}

func TestAShopsNewNameIsKeptWithoutWhatTurnsTextAround(t *testing.T) {
	t.Parallel()
	s, _ := withPurchase(t, "one")
	if w := s.do(t, "PATCH", "/api/merchants", sam, `{"merchant":"Kestrel Market","name":"\u202eCorner\u2069"}`); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	l, err := s.store.Ledger(t.Context())
	must(t, err)
	if len(l.Merchants) != 1 || l.Merchants[0].Custom != "Corner" {
		t.Errorf("the shop is kept as %+v", l.Merchants)
	}
}
