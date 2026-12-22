package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestTrackingIsSetByTheAdminAndAFutureDayIsRefused(t *testing.T) {
	t.Parallel()
	s := household(t)
	if w := s.do(t, "PUT", "/api/tracking", alex, `{"from":"2027-01-04"}`); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	if s.reader.from != "2027-01-04" {
		t.Errorf("the day is %q", s.reader.from)
	}
	s.do(t, "PUT", "/api/tracking", alex, `{"from":""}`)
	if s.reader.from != "" {
		t.Errorf("an empty day tracks everything, not %q", s.reader.from)
	}
	s.reader.failure = model.ErrFuture
	w := s.do(t, "PUT", "/api/tracking", alex, `{"from":"2999-01-01"}`)
	wantProblem(t, w, http.StatusBadRequest, model.ProblemFuture)
	if problemIn(t, w).Field != "from" {
		t.Errorf("the field is %q", problemIn(t, w).Field)
	}
	s.reader.from, s.reader.failure = "2027-01-04", nil
	for _, body := range []string{`{}`, `{"from":null}`} {
		for _, path := range []string{"/api/tracking", "/api/tracking/preview"} {
			method := "PUT"
			if strings.HasSuffix(path, "preview") {
				method = "POST"
			}
			w := s.do(t, method, path, alex, body)
			wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
			if problemIn(t, w).Field != "from" || s.reader.from != "2027-01-04" {
				t.Errorf("%s %s %s: field %q, start %q", method, path, body, problemIn(t, w).Field, s.reader.from)
			}
		}
	}
	for _, from := range []string{"yesterday", "2027-13-01", "2027-1-4"} {
		w := s.do(t, "PUT", "/api/tracking", alex, `{"from":"`+from+`"}`)
		wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
	}
}

func TestBudgetsAreEditedByTheirFirstDay(t *testing.T) {
	t.Parallel()
	s := household(t)
	body := `{"first":"2027-02-01","matched":false,"amount":15000,"every":"month","day":9}`
	if w := s.do(t, "POST", "/api/budgets", alex, body); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	if e := s.reader.edit; e.Op != model.BudgetOpAdd || e.Input.First != "2027-02-01" || e.Input.Amount != 15000 {
		t.Errorf("the edit is %+v", e)
	}
	s.do(t, "PUT", "/api/budgets/2027-01-04", alex, body)
	if e := s.reader.edit; e.Op != model.BudgetOpChange || e.Was != "2027-01-04" {
		t.Errorf("the change is %+v", e)
	}
	s.do(t, "PUT", "/api/budgets/beginning", alex, `{"matched":true}`)
	if e := s.reader.edit; e.Was != "" || !e.Input.Matched {
		t.Errorf("the budget with no first day is %+v", e)
	}
	s.do(t, "DELETE", "/api/budgets/2027-01-04", alex, "")
	if e := s.reader.edit; e.Op != model.BudgetOpRemove || e.Was != "2027-01-04" {
		t.Errorf("the removal is %+v", e)
	}
	wantProblem(t, s.do(t, "DELETE", "/api/budgets/nonsense", alex, ""), http.StatusNotFound, model.ProblemNotFound)
}

func TestTheStoresRefusalsOfABudgetAreTheirOwnCodes(t *testing.T) {
	t.Parallel()
	s := household(t)
	for _, c := range []struct {
		err    error
		status int
		code   model.ProblemCode
		field  string
	}{
		{model.ErrSameDay, http.StatusConflict, model.ProblemSameDay, "first"},
		{model.ErrOnlyBudget, http.StatusConflict, model.ProblemOnlyBudget, ""},
		{model.ErrNotFound, http.StatusNotFound, model.ProblemNotFound, ""},
	} {
		s.reader.failure = c.err
		w := s.do(t, "POST", "/api/budgets", alex, `{"matched":true,"pick":"gone"}`)
		wantProblem(t, w, c.status, c.code)
		if problemIn(t, w).Field != c.field {
			t.Errorf("%v: the field is %q", c.err, problemIn(t, w).Field)
		}
	}
}

func TestAFirstDayGivesTheDayOfTheRhythmSoOnlyWithoutOneIsItChecked(t *testing.T) {
	t.Parallel()
	s := household(t)
	if w := s.do(t, "POST", "/api/budgets", alex, `{"first":"2027-02-01","amount":100,"every":"week","day":0}`); w.Code != http.StatusNoContent {
		t.Errorf("a first day with no day gave %d", w.Code)
	}
	w := s.do(t, "POST", "/api/budgets", alex, `{"first":"2027-02-31","amount":100,"every":"week"}`)
	wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
	if problemIn(t, w).Field != "first" {
		t.Errorf("the field is %q", problemIn(t, w).Field)
	}
}

func TestChoosingAnotherCurrencyWakesTheRatesAndTheAccountsOwnIsKeptAsEmpty(t *testing.T) {
	t.Parallel()
	s := household(t)
	own := fmt.Sprintf("/api/people/%d", s.sam.ID)
	wantProblem(t, s.do(t, "PATCH", own, sam, `{"currency":"XXX"}`), http.StatusBadRequest, model.ProblemBadRequest)
	if s.rates.woken.Load() != 0 {
		t.Fatal("a refused choice woke the rates")
	}
	if w := s.do(t, "PATCH", own, sam, `{"currency":"KZT"}`); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	if p, _ := s.store.PersonByEmail(t.Context(), sam); p.Currency != "KZT" || s.rates.woken.Load() != 1 {
		t.Errorf("the currency is %q, woken %d times", p.Currency, s.rates.woken.Load())
	}
	s.do(t, "PATCH", own, sam, `{"currency":""}`)
	if p, _ := s.store.PersonByEmail(t.Context(), sam); p.Currency != "" || s.rates.woken.Load() != 1 {
		t.Errorf("going back left %q, woken %d times", p.Currency, s.rates.woken.Load())
	}
}

func TestAMemberMayChooseOnlyTheirOwnCurrency(t *testing.T) {
	t.Parallel()
	s := household(t)
	other := fmt.Sprintf("/api/people/%d", s.alex.ID)
	wantProblem(t, s.do(t, "PATCH", other, sam, `{"currency":"USD"}`), http.StatusForbidden, model.ProblemForbidden)
	wantProblem(t, s.do(t, "PATCH", fmt.Sprintf("/api/people/%d", s.sam.ID), sam, `{"currency":"USD","lookBack":"all"}`),
		http.StatusForbidden, model.ProblemForbidden)
	if w := s.do(t, "PATCH", fmt.Sprintf("/api/people/%d", s.sam.ID), alex, `{"currency":"USD"}`); w.Code != http.StatusNoContent {
		t.Errorf("the admin choosing for Sam got %d", w.Code)
	}
}

func TestAPeriodBeforeTheTrackingStartIsNotFound(t *testing.T) {
	t.Parallel()
	s := household(t, notTracked{})
	s.setUp(t)
	wantProblem(t, s.do(t, "GET", "/api/period?ago=3", sam, ""), http.StatusNotFound, model.ProblemNotFound)
}

type notTracked struct{ model.View }

func (notTracked) Period(context.Context, model.Person, int) (model.PeriodPage, error) {
	return model.PeriodPage{}, &model.NotTrackedError{From: "2027-01-04"}
}

func TestTheAccountsOwnCurrencyIsKeptAsEmptyAndWakesNothing(t *testing.T) {
	t.Parallel()
	s := household(t)
	main := model.Account{Hash: "main", UID: "uid-main", Holder: "Alex Example", Name: "Main", Kind: model.AccountCurrent,
		IBAN: "IE29AIBK93115212345678", Currency: "EUR", State: model.AccountOpen}
	_, err := s.store.SaveApproval(t.Context(), 0, model.BankID{Country: "IE", Name: "Example Bank"},
		model.Session{ID: "approval", ValidUntil: noon.AddDate(0, 3, 0), Accounts: []model.Account{main}})
	must(t, err)
	must(t, s.store.Count(t.Context(), model.CountChoice{Accounts: []string{"main"}, Confirmed: []string{"main"}}, func(model.Ledger) model.Kept { return model.Kept{} }))
	own := fmt.Sprintf("/api/people/%d", s.sam.ID)
	s.do(t, "PATCH", own, sam, `{"currency":"USD"}`)
	if w := s.do(t, "PATCH", own, sam, `{"currency":"EUR"}`); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	if p, _ := s.store.PersonByEmail(t.Context(), sam); p.Currency != "" || s.rates.woken.Load() != 1 {
		t.Errorf("the currency is %q, woken %d times", p.Currency, s.rates.woken.Load())
	}
}
