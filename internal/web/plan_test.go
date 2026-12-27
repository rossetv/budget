package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// planSite is the household with Alex's own account, holding a payment on the 2nd of this month and of the last.
func planSite(t *testing.T) (s *site, month model.Date) {
	t.Helper()
	s = assetSite(t)
	month = model.DateOf(noon)[:8] + "01"
	conn, err := s.store.SaveApproval(t.Context(), 0, model.BankID{Country: "IE", Name: "Example Bank"}, model.Session{
		ID: "s", ValidUntil: noon.AddDate(0, 0, 90), Accounts: []model.Account{
			{Hash: "own", UID: "uid-own", Name: "Own account", Kind: model.AccountCurrent, Currency: "EUR", State: model.AccountOpen},
		}})
	must(t, err)
	l, err := s.store.Ledger(t.Context())
	must(t, err)
	paid := func(day model.Date, amount model.Cents) model.Entry {
		return model.Entry{Account: "own", Reference: string(day), Status: model.StatusBooked, Amount: amount, Currency: "EUR",
			Kind: model.EntryTransfer, BookingDate: day, Creditor: model.Party{Name: "Corner Power"}}
	}
	_, err = s.store.SaveRead(t.Context(), model.Read{Connection: conn, At: noon, Accounts: []model.AccountRead{{
		Account: "own", State: model.AccountOpen, Ticks: l.Accounts[0].Ticks,
		Entries: []model.Entry{paid(month.AddDays(1), 1234), paid(month.AddDays(-27), 2000)},
	}}})
	must(t, err)
	return s, month
}

func (s *site) planMonth(t *testing.T, who string) model.PlanMonth {
	t.Helper()
	w := s.do(t, "GET", "/api/plan", who, "")
	var got model.PlanMonth
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	return got
}

// line is the body of a monthly line on Alex's own account, due on the 1st.
func line(name string, amount int) string {
	return fmt.Sprintf(`{"name":%q,"account":"own","amount":%d,"currency":"EUR","every":"month","monthday":1,"weekday":0}`, name, amount)
}

func (s *site) addLine(t *testing.T, body string) string {
	t.Helper()
	w := s.do(t, "POST", "/api/plan/lines", alex, "["+body+"]")
	var added struct{ IDs []string }
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &added) != nil || len(added.IDs) != 1 {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	return added.IDs[0]
}

func (s *site) must204(t *testing.T, method, path, body string) {
	t.Helper()
	if w := s.do(t, method, path, alex, body); w.Code != http.StatusNoContent {
		t.Fatalf("%s %s: got %d %q", method, path, w.Code, w.Body.String())
	}
}

func TestPlanATickByPaymentLetsTheNextOneTickItself(t *testing.T) {
	t.Parallel()
	s, month := planSite(t)
	// Neither the name nor the amount says which payment is the line's.
	path := "/api/plan/lines/" + s.addLine(t, strings.Replace(line("Heating", 2200), "{", `{"varies":true,`, 1))
	before := month.AddDays(-28)[:8] + "01"

	w := s.do(t, "GET", path+"/payments?due="+string(before), alex, "")
	var payments []model.PlanPayment
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &payments) != nil || len(payments) != 1 ||
		payments[0].Name != "Corner Power" || payments[0].Amount != 2000 {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	if got := s.planMonth(t, alex).Lines[0]; got.Times[0].Day != nil {
		t.Fatalf("already paid: %+v", got)
	}
	tick := func(due model.Date) string {
		return fmt.Sprintf(`{"due":%q,"paid":true,"payment":%q}`, due, payments[0].ID)
	}
	// The payment is outside this month's window.
	wantProblem(t, s.do(t, "PUT", path+"/tick", alex, tick(month)), http.StatusNotFound, model.ProblemNotFound)
	s.must204(t, "PUT", path+"/tick", tick(before))

	got := s.planMonth(t, alex).Lines[0]
	if got.Status != "paid" || got.Times[0].Amount == nil || *got.Times[0].Amount != 1234 || *got.Times[0].By != "bank" {
		t.Errorf("this month is %s: %+v", got.Status, got.Times)
	}
	plan, err := s.store.Plan(t.Context(), s.alex, s.alex.ID)
	must(t, err)
	if len(plan.Ticks) != 1 || *plan.Ticks[0].Amount != 2000 || plan.Lines[0].Words != "corner power" ||
		plan.Ticks[0].Account != "own" || plan.Ticks[0].Day != month.AddDays(-27) {
		t.Errorf("kept %+v", plan)
	}
}

func TestPlanALineIsAddedChangedTickedSharedAndRemoved(t *testing.T) {
	t.Parallel()
	s, month := planSite(t)
	path := "/api/plan/lines/" + s.addLine(t, line("Rent", 500))
	s.must204(t, "PUT", path, line("Flat", 700))
	s.must204(t, "PUT", path+"/tick", fmt.Sprintf(`{"due":%q,"paid":true,"amount":650}`, month))
	s.must204(t, "PUT", "/api/plan/viewers", fmt.Sprintf(`{"people":[%d],"was":[]}`, s.sam.ID))
	got := s.planMonth(t, alex)
	if got.Lines[0].Name != "Flat" || got.Out != 650 || got.Paid != 650 || len(got.Viewers) != 1 || got.Viewers[0] != s.sam.ID {
		t.Errorf("got %+v", got)
	}
	s.must204(t, "PUT", path+"/tick", fmt.Sprintf(`{"due":%q,"paid":null}`, month))
	if got := s.planMonth(t, alex); got.Paid != 0 {
		t.Errorf("still paid: %+v", got)
	}
	s.must204(t, "DELETE", path, "")
	if got := s.planMonth(t, alex); len(got.Lines) != 0 {
		t.Errorf("still there: %+v", got.Lines)
	}
}

func TestPlanIsNotSharedFromAPageThatIsOutOfDate(t *testing.T) {
	t.Parallel()
	s, _ := planSite(t)
	w := s.do(t, "PUT", "/api/plan/viewers", alex, fmt.Sprintf(`{"people":[%d],"was":[%[1]d]}`, s.sam.ID))
	wantProblem(t, w, http.StatusConflict, model.ProblemChanged)
	if got := s.planMonth(t, alex).Viewers; len(got) != 0 {
		t.Errorf("shared with %v", got)
	}
}

func TestPlanAStrangerAnswersAsAMadeUpPerson(t *testing.T) {
	t.Parallel()
	s, month := planSite(t)
	id := s.addLine(t, line("Rent", 500))
	for _, c := range []struct{ method, theirs, madeUp, body string }{
		{"GET", fmt.Sprintf("/api/plan?of=%d", s.alex.ID), "/api/plan?of=999", ""},
		{"GET", fmt.Sprintf("/api/plan?of=%d", s.alex.ID), "/api/plan?of=nobody", ""},
		{"PUT", "/api/plan/lines/" + id, "/api/plan/lines/nothing", `{"name":"Mine","amount":1,"currency":"EUR","every":"month","monthday":1}`},
		{"DELETE", "/api/plan/lines/" + id, "/api/plan/lines/nothing", ""},
		{"GET", "/api/plan/lines/" + id + "/payments?due=" + string(month), "/api/plan/lines/nothing/payments?due=" + string(month), ""},
		{"PUT", "/api/plan/lines/" + id + "/tick", "/api/plan/lines/nothing/tick", fmt.Sprintf(`{"due":%q,"paid":true}`, month)},
		{"PUT", "/api/plan/lines/" + id + "/tick", "/api/plan/lines/nothing/tick", fmt.Sprintf(`{"due":%q,"paid":true,"payment":"x"}`, month)},
	} {
		theirs, madeUp := s.do(t, c.method, c.theirs, sam, c.body), s.do(t, c.method, c.madeUp, sam, c.body)
		wantProblem(t, theirs, http.StatusNotFound, model.ProblemNotFound)
		if theirs.Body.String() != madeUp.Body.String() || theirs.Code != madeUp.Code || fmt.Sprint(theirs.Header()) != fmt.Sprint(madeUp.Header()) {
			t.Errorf("%s %s: got %d %q and %d %q", c.method, c.theirs, theirs.Code, theirs.Body.String(), madeUp.Code, madeUp.Body.String())
		}
	}
}

func TestPlanRefusalsSayWhatToDo(t *testing.T) {
	t.Parallel()
	s, month := planSite(t)
	full := "[" + strings.Repeat(line("Rent", 500)+",", 200) + line("Rent", 500) + "]"
	for body, say := range map[string]string{
		"[" + line("Rent", 0) + "]": "An amount is above 0.\n",
		full:                        "A plan holds at most 200 lines. Remove one to add another.\n",
	} {
		if w := s.do(t, "POST", "/api/plan/lines", alex, body); w.Code != http.StatusConflict || w.Body.String() != say {
			t.Errorf("got %d %q, want %q", w.Code, w.Body.String(), say)
		}
	}
	id := s.addLine(t, line("Rent", 500))
	for _, c := range []struct{ method, path, body, field string }{
		{"PUT", "/api/plan/lines/" + id + "/tick", `{"due":"soon","paid":true}`, "due"},
		{"PUT", "/api/plan/lines/" + id + "/tick", fmt.Sprintf(`{"due":%q,"paid":true}`, month.AddDays(1)), "due"},
		{"PUT", "/api/plan/lines/" + id + "/tick", fmt.Sprintf(`{"due":%q,"paid":false}`, month.AddDays(1)), "due"},
		{"PUT", "/api/plan/lines/" + id + "/tick", fmt.Sprintf(`{"due":%q,"payment":"x"}`, month), "paid"},
		{"PUT", "/api/plan/lines/" + id + "/tick", fmt.Sprintf(`{"due":%q,"paid":true,"payment":"x","amount":1}`, month), "amount"},
		{"GET", "/api/plan/lines/" + id + "/payments?due=" + string(month.AddDays(1)), "", "due"},
		{"PUT", "/api/plan/viewers", `{"was":[]}`, "people"},
		{"PUT", "/api/plan/viewers", `{"people":[]}`, "was"},
	} {
		w := s.do(t, c.method, c.path, alex, c.body)
		wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
		if got := problemIn(t, w).Field; got != c.field {
			t.Errorf("%s %s %s: field %q, want %q", c.method, c.path, c.body, got, c.field)
		}
	}
	// What was once said of such a day can still be taken back.
	s.must204(t, "PUT", "/api/plan/lines/"+id+"/tick", fmt.Sprintf(`{"due":%q,"paid":null}`, month.AddDays(1)))
}

func (s *site) learned(t *testing.T) string {
	t.Helper()
	plan, err := s.store.Plan(t.Context(), s.alex, s.alex.ID)
	must(t, err)
	return plan.Lines[0].Words
}

func TestPlanAChangedLineKeepsItsPaymentUntilSaidNotToBeIt(t *testing.T) {
	t.Parallel()
	s, month := planSite(t)
	// Found by its name.
	path := "/api/plan/lines/" + s.addLine(t, line("Power", 1234))
	s.must204(t, "PUT", path, line("Heating", 1500))
	is := func(status, by, words string) {
		t.Helper()
		got := s.planMonth(t, alex).Lines[0]
		if got.Status != status || got.Times[0].By == nil || *got.Times[0].By != by || s.learned(t) != words {
			t.Errorf("want %s by %s and %q, got %+v and %q", status, by, words, got.Times, s.learned(t))
		}
	}
	tick := func(paid string) {
		t.Helper()
		s.must204(t, "PUT", path+"/tick", fmt.Sprintf(`{"due":%q,"paid":%s}`, month, paid))
	}
	is("paid", "hand", "corner power")
	tick("null")
	is("paid", "bank", "corner power")
	tick("false")
	is("late", "hand", "")
	tick("null")
	is("paid", "bank", "corner power")
}

func TestPlanAPaymentFoundByItsAmountStaysThroughEveryChangeAndTeachesNothing(t *testing.T) {
	t.Parallel()
	s, month := planSite(t)
	s.store.SetClock(func() time.Time { return noon })
	path := "/api/plan/lines/" + s.addLine(t, line("Gym", 1234))
	onThe := func(day int) string {
		return strings.Replace(line("Fitness", 1500), `"monthday":1`, fmt.Sprintf(`"monthday":%d`, day), 1)
	}
	for _, body := range []string{line("Gym", 1500), line("Fitness", 1500), onThe(20), onThe(1)} {
		s.must204(t, "PUT", path, body)
		got := s.planMonth(t, alex)
		if x := got.Lines[0].Times[0]; got.Paid != 1234 || x.State != "paid" || x.Day == nil || *x.Day != month.AddDays(1) || s.learned(t) != "" {
			t.Errorf("after %s: %+v, learned %q", body, got.Lines[0], s.learned(t))
		}
	}
	s.must204(t, "PUT", path+"/tick", fmt.Sprintf(`{"due":%q,"paid":null}`, month))
	if got := s.planMonth(t, alex); got.Paid != 0 || got.Lines[0].Times[0].Day != nil {
		t.Errorf("taken back: %+v", got.Lines[0])
	}
}

func TestPlanAPaymentPickedForAnotherLineLeavesTheOneThatKeptIt(t *testing.T) {
	t.Parallel()
	s, month := planSite(t)
	first := "/api/plan/lines/" + s.addLine(t, line("Gym", 1234))
	s.must204(t, "PUT", first, line("Gym", 1500))
	second := "/api/plan/lines/" + s.addLine(t, line("Heating", 2200))
	var payments []model.PlanPayment
	w := s.do(t, "GET", second+"/payments?due="+string(month), alex, "")
	if json.Unmarshal(w.Body.Bytes(), &payments) != nil || len(payments) != 1 || payments[0].TicksOff != "Gym" {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	s.must204(t, "PUT", second+"/tick", fmt.Sprintf(`{"due":%q,"paid":true,"payment":%q}`, month, payments[0].ID))
	if got := s.planMonth(t, alex); got.Paid != 1234 || got.Lines[0].Status == "paid" || got.Lines[1].Status != "paid" {
		t.Errorf("got %+v", got.Lines)
	}
}

func TestPlanNoKeepsTheDayOfThePaymentItRefuses(t *testing.T) {
	t.Parallel()
	s, month := planSite(t)
	path := "/api/plan/lines/" + s.addLine(t, line("Heating", 2200))
	before := month.AddDays(-28)[:8] + "01"
	w := s.do(t, "GET", path+"/payments?due="+string(before), alex, "")
	var payments []model.PlanPayment
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &payments) != nil || len(payments) != 1 {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	s.must204(t, "PUT", path+"/tick", fmt.Sprintf(`{"due":%q,"paid":false,"payment":%q}`, before, payments[0].ID))
	plan, err := s.store.Plan(t.Context(), s.alex, s.alex.ID)
	must(t, err)
	if len(plan.Ticks) != 1 || plan.Ticks[0].Paid || plan.Ticks[0].Amount != nil || plan.Ticks[0].Account != "" ||
		plan.Ticks[0].Day != month.AddDays(-27) || plan.Lines[0].Words != "" {
		t.Errorf("kept %+v, words %q", plan.Ticks, plan.Lines[0].Words)
	}
}
