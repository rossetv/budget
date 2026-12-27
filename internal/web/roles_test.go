package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
)

func TestAMemberCanDoNoAdminAction(t *testing.T) {
	t.Parallel()
	// Every household is made alike, so the ids are the same in each.
	first := household(t)
	a, m := first.alex.ID, first.sam.ID
	for _, c := range []struct{ method, path, body string }{
		{"POST", "/api/people", `{"name":"Jamie","email":"jamie@example.com","lookBack":"1m","last4":""}`},
		{"DELETE", fmt.Sprintf("/api/people/%d", m), ""},
		{"PATCH", fmt.Sprintf("/api/people/%d", a), `{"name":"Lex"}`},
		{"PATCH", fmt.Sprintf("/api/people/%d", m), `{"email":"sam2@example.com"}`},
		{"PATCH", fmt.Sprintf("/api/people/%d", m), `{"lookBack":"all"}`},
		{"PATCH", fmt.Sprintf("/api/people/%d", m), `{"pays":[{"kind":"card","last4":"1111","person":` + fmt.Sprint(m) + `}]}`},
		{"PATCH", fmt.Sprintf("/api/people/%d", m), `{"name":"Sam","pays":[{"kind":"debit","last4":"","person":` + fmt.Sprint(m) + `}]}`},
		{"DELETE", fmt.Sprintf("/api/people/%d/picture", a), ""},
		{"GET", "/api/settings", ""},
		{"PUT", "/api/accounts", `{"accounts":["hash-main"],"was":[]}`},
		{"PUT", "/api/accounts/hash-main/owner", `{"person":2}`},
		{"POST", "/api/budgets", `{"matched":true,"pick":"","amount":0,"every":"week","day":1}`},
		{"POST", "/api/budgets/preview", `{"matched":true,"pick":"","amount":0,"every":"week","day":1}`},
		{"PUT", "/api/tracking", `{"from":"2027-01-04"}`},
		{"POST", "/api/tracking/preview", `{"from":"2027-01-04"}`},
		{"PUT", "/api/budgets/beginning", `{"matched":false,"amount":15000,"every":"week","day":1}`},
		{"PUT", "/api/budgets/2027-01-04", `{"first":"2027-01-04","matched":false,"amount":15000,"every":"week"}`},
		{"DELETE", "/api/budgets/2027-01-04", ""},
		{"POST", "/api/budgets/2027-01-04/preview", `{"matched":true}`},
		{"PATCH", fmt.Sprintf("/api/people/%d", a), `{"currency":"USD"}`},
		{"PATCH", fmt.Sprintf("/api/people/%d", m), `{"name":"Sam","currency":"USD","lookBack":"all"}`},
		{"GET", "/api/banks?country=IE", ""},
		{"DELETE", "/api/banks/1", ""},
		{"POST", "/api/connect", `{"connection":0,"country":"IE","name":"Example Bank"}`},
		{"POST", "/api/setup/admin", `{"name":"Sam"}`},
		{"POST", "/api/setup/done", ""},
		{"GET", "/api/setup", ""},
		{"GET", "/api/price-key", ""},
		{"PUT", "/api/price-key", `{"key":"EXAMPLEKEY"}`},
		{"DELETE", "/api/price-key", ""},
	} {
		t.Run(c.method+" "+c.path+" "+c.body, func(t *testing.T) {
			t.Parallel()
			s := household(t)
			wantProblem(t, s.do(t, c.method, c.path, sam, c.body), http.StatusForbidden, model.ProblemForbidden)
			if got := s.reader.asked(); len(got) > 0 {
				t.Errorf("the member's request reached the bank side: %v", got)
			}
			people, err := s.store.People(t.Context())
			must(t, err)
			if len(people) != 2 || people[0].Name != "Alex" || people[1].Email != sam || people[1].LookBack != model.LookBackMonth {
				t.Errorf("the member changed the people: %+v", people)
			}
			// The same request is the admin's to make, so the refusal above is the role's.
			// A failure in the app would hide whether the admin was let in.
			w := s.do(t, c.method, c.path, alex, c.body)
			if w.Code == http.StatusForbidden || w.Code >= http.StatusInternalServerError {
				t.Errorf("the admin was answered %d %q", w.Code, w.Body.String())
			}
			if c.path == "/api/price-key" && w.Code != http.StatusOK && w.Code != http.StatusNoContent {
				t.Errorf("the admin's key request was answered %d %q", w.Code, w.Body.String())
			}
		})
	}
}

func TestAMemberChangesTheirOwnName(t *testing.T) {
	t.Parallel()
	s := household(t)
	if w := s.do(t, "PATCH", fmt.Sprintf("/api/people/%d", s.sam.ID), sam, `{"name":"  Samira "}`); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	p, err := s.store.PersonByEmail(t.Context(), sam)
	must(t, err)
	if p.Name != "Samira" {
		t.Errorf("the name is %q", p.Name)
	}
}

func TestTheAdminCannotBeRemovedOrReaddressed(t *testing.T) {
	t.Parallel()
	s := household(t)
	path := fmt.Sprintf("/api/people/%d", s.alex.ID)
	wantProblem(t, s.do(t, "DELETE", path, alex, ""), http.StatusConflict, model.ProblemAdminFixed)
	wantProblem(t, s.do(t, "PATCH", path, alex, `{"email":"alex2@example.com"}`), http.StatusConflict, model.ProblemAdminFixed)
	if _, err := s.store.PersonByEmail(t.Context(), alex); err != nil {
		t.Errorf("the admin is gone or moved: %v", err)
	}
}

func TestStrangersAndWrongProofsGetAnEmptyForbidden(t *testing.T) {
	t.Parallel()
	s := household(t)
	s.setUp(t)
	paths := []struct{ method, path string }{
		{"GET", "/"}, {"GET", "/setup"}, {"GET", "/static/base.css"}, {"GET", "/api/period?ago=0"},
		{"GET", "/api/setup"}, {"POST", "/api/setup/claim"}, {"GET", "/api/nothing-here"},
		{"POST", "/api/refresh"}, {"PUT", "/api/tracking"}, {"POST", "/api/tracking/preview"},
		{"POST", "/api/budgets"}, {"PUT", "/api/budgets/beginning"}, {"DELETE", "/api/budgets/beginning"},
		{"POST", "/api/budgets/preview"}, {"POST", "/api/budgets/beginning/preview"}, {"PATCH", "/api/people/1"},
		{"GET", "/connect/start?state=state-1"}, {"GET", "/connect/callback?state=state-1&code=x"},
	}
	for _, p := range paths {
		home := access.Site
		other := access.Connect
		if strings.HasPrefix(p.path, "/connect/") {
			home, other = access.Connect, access.Site
		}
		for name, r := range map[string]*http.Request{
			"no proof":        requestFor(t, p.method, p.path, "", home, `{"code":"ABCD2345"}`),
			"cross-site":      fromElsewhere(requestFor(t, p.method, p.path, "", home, `{"code":"ABCD2345"}`)),
			"nobody's, cross": fromElsewhere(requestFor(t, p.method, p.path, stranger, home, `{"code":"ABCD2345"}`)),
			"nobody's":        requestFor(t, p.method, p.path, stranger, home, `{"code":"ABCD2345"}`),
			"other part":      requestFor(t, p.method, p.path, alex, other, `{"code":"ABCD2345"}`),
			"Claude's proof":  requestFor(t, p.method, p.path, alex, access.MCP, `{"code":"ABCD2345"}`),
			"member, connect": requestFor(t, p.method, p.path, sam, access.Connect, ""),
		} {
			if name == "member, connect" && home != access.Connect {
				continue
			}
			t.Run(p.method+" "+p.path+" "+name, func(t *testing.T) {
				wantEmptyForbidden(t, s.serve(r))
			})
		}
	}
	if got := s.reader.asked(); len(got) > 0 {
		t.Errorf("a refused request reached the bank side: %v", got)
	}
}

func fromElsewhere(r *http.Request) *http.Request {
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	return r
}

func TestBeforeTheClaimOnlySetupAnswers(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	wantProblem(t, s.do(t, "GET", "/api/period?ago=0", stranger, ""), http.StatusConflict, model.ProblemSetup)
	wantProblem(t, s.do(t, "GET", "/api/profile", stranger, ""), http.StatusConflict, model.ProblemSetup)
	if w := s.do(t, "GET", "/", stranger, ""); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/setup" {
		t.Errorf("/ gave %d to %q", w.Code, w.Header().Get("Location"))
	}
	for _, path := range []string{"/setup", "/static/setup.js", "/api/setup"} {
		if w := s.do(t, "GET", path, stranger, ""); w.Code != http.StatusOK {
			t.Errorf("%s gave %d", path, w.Code)
		}
	}
	w := s.do(t, "GET", "/api/setup", stranger, "")
	if want := `{"step":"claim","bank":{"country":"","name":""},"settings":null,"today":"","earliest":""}`; w.Body.String() != want+"\n" {
		t.Errorf("setup before the claim gave %s", w.Body.String())
	}
}

func TestSomeoneRemovedIsRefusedAtTheVeryNextRequest(t *testing.T) {
	t.Parallel()
	s := household(t)
	s.setUp(t)
	own := fmt.Sprintf("/api/people/%d/picture", s.sam.ID)
	if w := s.serve(s.putPicture(t, s.sam.ID, sam, "image/png", photo(t, 20, 20))); w.Code != http.StatusNoContent {
		t.Fatalf("before the removal: %d", w.Code)
	}
	for _, path := range []string{"/api/profile", "/api/period?ago=0", own} {
		if w := s.do(t, "GET", path, sam, ""); w.Code != http.StatusOK {
			t.Fatalf("before the removal, %s gave %d", path, w.Code)
		}
	}
	if w := s.do(t, "DELETE", fmt.Sprintf("/api/people/%d", s.sam.ID), alex, ""); w.Code != http.StatusNoContent {
		t.Fatalf("the removal gave %d", w.Code)
	}
	for _, path := range []string{"/api/profile", "/api/period?ago=0", own} {
		wantEmptyForbidden(t, s.do(t, "GET", path, sam, ""))
	}
	wantEmptyForbidden(t, s.serve(s.putPicture(t, s.sam.ID, sam, "image/png", photo(t, 20, 20))))
	if _, err := s.store.Picture(t.Context(), s.sam.ID); err == nil {
		t.Error("a picture of someone removed was kept")
	}
}

func TestATakenCardIsAnsweredWithWhoHoldsItAndMovedOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	s := household(t)
	member := fmt.Sprintf("/api/people/%d", s.sam.ID)
	if w := s.do(t, "PATCH", member, alex, `{"pays":[{"kind":"card","last4":"2222","person":`+fmt.Sprint(s.sam.ID)+`}]}`); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	add := `{"name":"Jamie","email":"jamie@example.com","last4":"2222"`
	w := s.do(t, "POST", "/api/people", alex, add+`}`)
	wantProblem(t, w, http.StatusConflict, model.ProblemCardTaken)
	if want := `{"code":"card-taken","field":"","holder":"Sam","last4":"2222"}`; strings.TrimSpace(w.Body.String()) != want {
		t.Errorf("got %s, want %s", w.Body.String(), want)
	}
	if w := s.do(t, "POST", "/api/people", alex, add+`,"move":true}`); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}

	back := `{"pays":[{"kind":"card","last4":"2222","person":` + fmt.Sprint(s.sam.ID) + `}]`
	wantProblem(t, s.do(t, "PATCH", member, alex, back+`}`), http.StatusConflict, model.ProblemCardTaken)
	// A member is told nothing of who holds a card.
	if w := s.do(t, "PATCH", member, sam, back+`}`); w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "Jamie") {
		t.Errorf("a member got %d %q", w.Code, w.Body.String())
	}
	if w := s.do(t, "PATCH", member, alex, back+`,"move":true}`); w.Code != http.StatusNoContent {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
}
