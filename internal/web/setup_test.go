package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func claimWith(t *testing.T, typed string) *http.Request {
	t.Helper()
	return request(t, "POST", "/api/setup/claim", stranger, `{"code":"`+typed+`"}`)
}

func TestTheRightCodeMakesTheAdmin(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	if w := s.serve(claimWith(t, "abcd-2345 ")); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	p, err := s.store.PersonByEmail(t.Context(), stranger)
	if err != nil || !p.Admin {
		t.Fatalf("the claimer is %+v, %v", p, err)
	}
	// Nobody else can claim it afterwards, with the code or without.
	w := s.do(t, "POST", "/api/setup/claim", sam, `{"code":"`+code+`"}`)
	wantEmptyForbidden(t, w)
	wantProblem(t, s.serve(claimWith(t, code)), http.StatusConflict, model.ProblemClaimed)
}

func TestTheCodeLocksOnTheFifthWrongOne(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for i := range 4 {
		wantProblem(t, s.serve(claimWith(t, "WRONG"+strings.Repeat("2", i))), http.StatusForbidden, model.ProblemWrongCode)
	}
	wantProblem(t, s.serve(claimWith(t, "ZZZZ9999")), http.StatusForbidden, model.ProblemCodeLocked)
	// The lock holds for the right code too.
	wantProblem(t, s.serve(claimWith(t, code)), http.StatusForbidden, model.ProblemCodeLocked)
	if people, err := s.store.People(t.Context()); err != nil || len(people) != 0 {
		t.Errorf("the site was claimed: %v %v", people, err)
	}
}

func TestAnEmptyCodeClaimsNothing(t *testing.T) {
	t.Parallel()
	c := &claim{code: plainCode("")}
	if err := c.try(""); err == nil {
		t.Error("an empty code claimed the site")
	}
}

func TestSetupCodesAreEightOfTheLetters(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for range 50 {
		c := SetupCode()
		if len(c) != 8 || strings.Trim(c, codeLetters) != "" {
			t.Fatalf("the code %q", c)
		}
		seen[c] = true
	}
	if len(seen) < 50 {
		t.Error("codes repeat")
	}
}

func TestPagesLeadWhereSetupStands(t *testing.T) {
	t.Parallel()
	s := household(t)
	want := func(path, email, to string) {
		t.Helper()
		w := s.do(t, "GET", path, email, "")
		switch {
		case to == "" && (w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "text/html")):
			t.Errorf("%s for %s gave %d", path, email, w.Code)
		case to != "" && (w.Code != http.StatusSeeOther || w.Header().Get("Location") != to):
			t.Errorf("%s for %s gave %d to %q, want %s", path, email, w.Code, w.Header().Get("Location"), to)
		}
	}
	want("/", alex, "/setup")
	want("/setup", alex, "")
	want("/", sam, "")
	want("/setup", sam, "/")

	s.setUp(t)
	want("/", alex, "")
	want("/setup", alex, "/")
}

func TestSetupEndsOnlyOnceAnAccountCounts(t *testing.T) {
	t.Parallel()
	s := household(t)
	wantProblem(t, s.do(t, "POST", "/api/setup/done", alex, ""), http.StatusConflict, model.ProblemNoneCounts)

	// The only account a bank approves counts by itself.
	_, err := s.store.SaveApproval(t.Context(), 0, model.BankID{Country: "IE", Name: "Example Bank"}, model.Session{
		ID: "session-1", ValidUntil: noon.Add(90 * 24 * time.Hour),
		Accounts: []model.Account{{Hash: "hash-main", UID: "uid-main", Name: "Main", Currency: "EUR", State: model.AccountOpen}},
	})
	must(t, err)
	if w := s.do(t, "POST", "/api/setup/done", alex, ""); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	i, err := s.store.Installation(t.Context())
	if err != nil || !i.SetUp {
		t.Errorf("setup is not done: %+v %v", i, err)
	}
}

func TestTheAdminStep(t *testing.T) {
	t.Parallel()
	s := household(t)
	for _, c := range []struct{ body, field string }{
		{`{"name":"","timeZone":"Europe/Dublin"}`, "name"},
		{`{"name":"` + strings.Repeat("x", 31) + `","timeZone":"Europe/Dublin"}`, "name"},
		{`{"name":"Alex","timeZone":"Nowhere/Here"}`, "timeZone"},
		{`{"name":"Alex","timeZone":"Local"}`, "timeZone"},
	} {
		w := s.do(t, "POST", "/api/setup/admin", alex, c.body)
		wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
		if got := problemIn(t, w).Field; got != c.field {
			t.Errorf("%s: the field is %q", c.body, got)
		}
	}
	if w := s.do(t, "POST", "/api/setup/admin", alex, `{"name":"Alexandra","timeZone":"Pacific/Auckland"}`); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	i, err := s.store.Installation(t.Context())
	must(t, err)
	p, err := s.store.PersonByEmail(t.Context(), alex)
	must(t, err)
	if i.TimeZone != "Pacific/Auckland" || p.Name != "Alexandra" {
		t.Errorf("saved %q and %q", i.TimeZone, p.Name)
	}
}
