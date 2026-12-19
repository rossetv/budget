package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestTheBanksReturnLeadsBackWithWhatCameOfIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		query  string
		added  bool
		finish error
		setUp  bool
		want   string
	}{
		{"renewed", "state=state-1&code=one-time", false, nil, true, "/?connect=done"},
		{"another bank", "state=state-1&code=one-time", true, nil, true, "/?connect=added"},
		{"during setup", "state=state-1&code=one-time", false, nil, false, "/setup?connect=done"},
		{"said no", "state=state-1&error=access_denied&code=one-time", false, model.ErrNotApproved, true, "/?connect=cancelled"},
		{"bank failed", "state=state-1&error=server_error&code=one-time", false, model.ErrNotApproved, true, "/?connect=failed"},
		{"no account", "state=state-1&code=one-time", false, model.ErrNoAccount, false, "/setup?connect=no-account"},
		{"not ours", "state=made-up&code=one-time", false, model.ErrUnknownReturn, true, "/?connect=failed"},
		{"bank down", "state=state-1&code=one-time", false, fmt.Errorf("open: %w", model.ErrUnavailable), true, "/?connect=failed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := household(t)
			if c.setUp {
				s.setUp(t)
			}
			s.reader.added, s.reader.finish = c.added, c.finish
			w := s.do(t, "GET", "/connect/callback?"+c.query, alex, "")
			if w.Code != http.StatusSeeOther || w.Header().Get("Location") != c.want {
				t.Errorf("got %d to %q, want %s", w.Code, w.Header().Get("Location"), c.want)
			}
		})
	}
}

func TestARefusalAtTheBankSendsNoCode(t *testing.T) {
	t.Parallel()
	s := household(t)
	s.do(t, "GET", "/connect/callback?state=state-1&error=access_denied&code=one-time", alex, "")
	if len(s.reader.codes) != 1 || s.reader.codes[0] != "" {
		t.Errorf("Finish got the codes %q", s.reader.codes)
	}
}

func TestTheAdminIsSentOnlyToAnHTTPSApprovalPage(t *testing.T) {
	t.Parallel()
	for start, want := range map[string]string{
		"https://bank.example.test/approve?x=1": "https://bank.example.test/approve?x=1",
		"http://bank.example.test/approve":      "/setup?connect=failed",
		"javascript:alert(1)":                   "/setup?connect=failed",
	} {
		s := household(t)
		s.reader.start = start
		w := s.do(t, "GET", "/connect/start?state=state-1", alex, "")
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != want {
			t.Errorf("%s: got %d to %q", start, w.Code, w.Header().Get("Location"))
		}
	}
}

func TestConnectingGivesTheStartAddress(t *testing.T) {
	t.Parallel()
	s := household(t)
	w := s.do(t, "POST", "/api/connect", alex, `{"connection":0,"country":"IE","name":"Example Bank"}`)
	var got model.ConnectResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.URL != "/connect/start?state=state-1" {
		t.Errorf("got %d %s", w.Code, w.Body.String())
	}
	for body, field := range map[string]string{
		`{"connection":0,"country":"ie","name":"Example Bank"}`: "country",
		`{"connection":0,"country":"IE","name":""}`:             "name",
		`{"connection":-1}`:  "connection",
		`{"connection":"1"}`: "connection",
	} {
		w := s.do(t, "POST", "/api/connect", alex, body)
		wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
		if got := problemIn(t, w).Field; got != field {
			t.Errorf("%s: the field is %q", body, got)
		}
	}
}

func TestWhatIsSentIsChecked(t *testing.T) {
	t.Parallel()
	s := household(t)
	samPath := fmt.Sprintf("/api/people/%d", s.sam.ID)
	for _, c := range []struct{ method, path, body, field string }{
		{"POST", "/api/people", `{"name":"` + strings.Repeat("é", 31) + `","email":"jamie@example.com"}`, "name"},
		{"POST", "/api/people", `{"name":"Jamie","email":"jamie"}`, "email"},
		{"POST", "/api/people", `{"name":"Jamie","email":"jamie@example.com","last4":"12a4"}`, "last4"},
		{"POST", "/api/people", `{"name":"Jamie","email":"jamie@example.com","lookBack":"2y"}`, "lookBack"},
		{"PATCH", samPath, `{"pays":[{"kind":"card","last4":"","person":2}]}`, "pays"},
		{"PATCH", samPath, `{"name":"Sam","colour":3}`, ""},
		{"POST", "/api/budgets", `{"matched":false,"amount":0,"every":"week","day":1}`, "amount"},
		{"POST", "/api/budgets", `{"matched":false,"amount":1000000000001,"every":"week","day":1}`, "amount"},
		{"POST", "/api/budgets", `{"matched":false,"amount":15000,"every":"week","day":8}`, "day"},
		{"POST", "/api/budgets", `{"matched":false,"amount":15000,"every":"year","day":1}`, "every"},
		{"POST", "/api/budgets/preview", `{"matched":false,"amount":15000,"every":"day","day":3}`, "day"},
		{"PATCH", "/api/people/1", `{"timeZone":"Mars/Base"}`, "timeZone"},
		{"GET", "/api/banks?country=Ireland", "", "country"},
	} {
		w := s.do(t, c.method, c.path, alex, c.body)
		wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
		if got := problemIn(t, w).Field; got != c.field {
			t.Errorf("%s %s: the field is %q, want %q", c.method, c.body, got, c.field)
		}
	}
	tooLong := `{"name":"` + strings.Repeat("a", maxJSON) + `","email":"jamie@example.com"}`
	wantProblem(t, s.do(t, "POST", "/api/people", alex, tooLong), http.StatusRequestEntityTooLarge, model.ProblemTooLarge)
	if got := s.reader.asked(); len(got) > 0 {
		t.Errorf("the bank side was asked: %v", got)
	}
}

// panicky fails in the middle of a request, holding something personal.
type panicky struct{ model.View }

func (panicky) Period(context.Context, model.Person, int) (model.PeriodPage, error) {
	panic("PANIC-CANARY-7731")
}

func TestAFailureInTheAppItselfIsAnsweredWithoutWhatItHeld(t *testing.T) {
	t.Parallel()
	s := household(t, panicky{})
	wantProblem(t, s.do(t, "GET", "/api/period?ago=0", sam, ""), http.StatusInternalServerError, model.ProblemInternal)
	if strings.Contains(s.logs.String(), "CANARY") {
		t.Errorf("the log holds what the failure held: %s", s.logs.String())
	}
}

// Nothing personal reaches the log: no name, address, amount or the bank's one-time code.
func TestTheLogHoldsNothingPersonal(t *testing.T) {
	t.Parallel()
	s := household(t)
	s.reader.finish = errors.New("the bank answered badly")
	s.reader.refresh = errors.New("the store is locked")
	const (
		name   = "Quentin Canary"
		email  = "quentin.canary@example.com"
		amount = "987654"
		bank   = "ONE-TIME-CANARY-4411"
	)
	for _, c := range []struct{ method, path, body string }{
		{"POST", "/api/people", `{"name":"` + name + `","email":"` + email + `","lookBack":"1m","last4":"4242"}`},
		{"POST", "/api/people", `{"name":"` + name + `","email":"` + email + `","lookBack":"1m","last4":""}`},
		{"PATCH", fmt.Sprintf("/api/people/%d", s.sam.ID), `{"name":"` + name + `","email":"` + email + `"}`},
		{"POST", "/api/budgets", `{"matched":false,"amount":` + amount + `,"every":"week","day":1}`},
		{"POST", "/api/budgets/preview", `{"matched":false,"amount":-` + amount + `,"every":"week","day":1}`},
		{"POST", "/api/refresh", ""},
		{"GET", "/api/period?ago=" + amount, ""},
		{"GET", "/connect/callback?state=state-1&code=" + bank, ""},
		{"GET", "/connect/callback?state=" + bank + "&code=" + bank, ""},
		{"GET", "/connect/start?state=" + bank, ""},
	} {
		s.do(t, c.method, c.path, alex, c.body)
	}
	got := s.logs.String()
	if !strings.Contains(got, "path=/connect/callback") || !strings.Contains(got, "status=500") {
		t.Fatalf("the requests were not logged:\n%s", got)
	}
	for _, secret := range []string{"Quentin", "canary", "CANARY", amount, alex, "Alex", "Sam"} {
		if strings.Contains(got, secret) {
			t.Errorf("the log holds %q:\n%s", secret, got)
		}
	}
}
