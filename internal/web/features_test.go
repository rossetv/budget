package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// streams is a view whose regular payments are fixed; it says which are left out as the real one does.
type streams struct {
	model.View
	s *site
}

func (v *streams) Regular(ctx context.Context, _ model.Person) (model.RegularPage, error) {
	out, err := v.s.store.LeftOut(ctx)
	if err != nil {
		return model.RegularPage{}, err
	}
	pay := func(stream string) model.RegularPayment {
		return model.RegularPayment{Stream: stream, Name: "Gym", Cadence: model.CadenceMonthly, LeftOut: slices.Contains(out, stream)}
	}
	return model.RegularPage{Coming: []model.RegularPayment{pay("gym-1")}, Stopped: []model.RegularPayment{pay("old-2")}}, nil
}

func answer[T any](t *testing.T, w *httptest.ResponseRecorder, status int) T {
	t.Helper()
	if w.Code != status {
		t.Fatalf("got %d %s, want %d", w.Code, w.Body.String(), status)
	}
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("not the expected JSON: %v", err)
	}
	return v
}

func wantField(t *testing.T, w *httptest.ResponseRecorder, field string) {
	t.Helper()
	wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
	if p := problemIn(t, w); p.Field != field {
		t.Errorf("field %q, want %q", p.Field, field)
	}
}

func spendingCategory(t *testing.T, s *site) (spending, income int64) {
	t.Helper()
	cats, err := s.store.Categories(t.Context())
	must(t, err)
	for _, c := range cats {
		if c.Income && income == 0 {
			income = c.ID
		}
		if !c.Income && spending == 0 {
			spending = c.ID
		}
	}
	if spending == 0 || income == 0 {
		t.Fatal("the household has no spending or no income category")
	}
	return spending, income
}

func TestRegularPaymentsAreListedAndLeftOut(t *testing.T) {
	t.Parallel()
	v := &streams{}
	s := household(t, v)
	v.s = s
	for _, who := range []string{alex, sam} {
		page := answer[model.RegularPage](t, s.do(t, "GET", "/api/regular", who, ""), http.StatusOK)
		if len(page.Coming) != 1 {
			t.Fatalf("%s sees %d coming", who, len(page.Coming))
		}
	}
	page := answer[model.RegularPage](t, s.do(t, "PUT", "/api/regular/gym-1/out", sam, ""), http.StatusOK)
	if !page.Coming[0].LeftOut {
		t.Error("the answer does not show the payment left out")
	}
	if out, _ := s.store.LeftOut(t.Context()); !slices.Equal(out, []string{"gym-1"}) {
		t.Errorf("left out %v", out)
	}
	// A stream that has stopped can be left out too.
	answer[model.RegularPage](t, s.do(t, "PUT", "/api/regular/old-2/out", alex, ""), http.StatusOK)
	page = answer[model.RegularPage](t, s.do(t, "DELETE", "/api/regular/gym-1/out", alex, ""), http.StatusOK)
	if page.Coming[0].LeftOut {
		t.Error("the answer still shows the payment left out")
	}
	if out, _ := s.store.LeftOut(t.Context()); !slices.Equal(out, []string{"old-2"}) {
		t.Errorf("left out %v", out)
	}
	for _, method := range []string{"PUT", "DELETE"} {
		wantProblem(t, s.do(t, method, "/api/regular/made-up/out", alex, ""), http.StatusNotFound, model.ProblemNotFound)
	}
	if out, _ := s.store.LeftOut(t.Context()); slices.Contains(out, "made-up") {
		t.Error("a stream that is not in the list was stored")
	}
}

func TestLimitsAreSetAndRemovedByAnyone(t *testing.T) {
	t.Parallel()
	s, _ := withPurchase(t, "one")
	spending, income := spendingCategory(t, s)
	path := "/api/limits/" + itoa(spending)
	page := answer[model.Limits](t, s.do(t, "GET", "/api/limits", sam, ""), http.StatusOK)
	if len(page.Rows) != 0 || len(page.Unset) == 0 {
		t.Fatalf("a new household has %d limits and %d without", len(page.Rows), len(page.Unset))
	}
	for _, c := range []struct{ body, field string }{
		{`{"amount":0,"every":"month"}`, "amount"},
		{`{"amount":-5,"every":"month"}`, "amount"},
		{`{"amount":5000,"every":"year"}`, "every"},
		{`{"amount":5000}`, "every"},
		{`{"amount":"lots","every":"month"}`, "amount"},
		{`{"amount":5000,"every":"month","extra":1}`, ""},
	} {
		wantField(t, s.do(t, "PUT", path, alex, c.body), c.field)
	}
	wantField(t, s.do(t, "PUT", "/api/limits/"+itoa(income), alex, `{"amount":5000,"every":"week"}`), "categoryId")
	wantField(t, s.do(t, "PUT", "/api/limits/9999", alex, `{"amount":5000,"every":"week"}`), "categoryId")
	wantProblem(t, s.do(t, "PUT", "/api/limits/abc", alex, `{"amount":5000,"every":"week"}`), http.StatusNotFound, model.ProblemNotFound)

	page = answer[model.Limits](t, s.do(t, "PUT", path, sam, `{"amount":5000,"every":"month"}`), http.StatusOK)
	if len(page.Rows) != 1 || page.Rows[0].Category != spending || page.Rows[0].Limit != 5000 || page.Rows[0].Every != model.LimitMonth {
		t.Fatalf("rows %+v", page.Rows)
	}
	page = answer[model.Limits](t, s.do(t, "PUT", path, alex, `{"amount":700,"every":"week"}`), http.StatusOK)
	if len(page.Rows) != 1 || page.Rows[0].Limit != 700 || page.Rows[0].Every != model.LimitWeek {
		t.Fatalf("a second set does not replace: %+v", page.Rows)
	}
	page = answer[model.Limits](t, s.do(t, "DELETE", path, sam, ""), http.StatusOK)
	if len(page.Rows) != 0 {
		t.Errorf("the limit is still there: %+v", page.Rows)
	}
}

func TestTrendsAndSearchTakeOnlyValidAsking(t *testing.T) {
	t.Parallel()
	s, _ := withPurchase(t, "one", "two")
	spending, _ := spendingCategory(t, s)
	for _, who := range []string{alex, sam} {
		for _, q := range []string{"", "?by=month", "?by=week&category=" + itoa(spending)} {
			answer[model.Trends](t, s.do(t, "GET", "/api/trends"+q, who, ""), http.StatusOK)
		}
	}
	days := "/api/insights/purchases?category=" + itoa(spending) + "&first="
	answer[model.InsightsPurchases](t, s.do(t, "GET", days+"2027-02-01&last=2027-02-28", alex, ""), http.StatusOK)
	wantField(t, s.do(t, "GET", days+"April&last=2027-04-30", alex, ""), "first")
	wantField(t, s.do(t, "GET", days+"2027-02-01", alex, ""), "last")
	wantField(t, s.do(t, "GET", days+"2027-02-28&last=2027-02-01", alex, ""), "last")
	wantField(t, s.do(t, "GET", days+"2026-10-01&last=2027-02-28", alex, ""), "last")
	wantField(t, s.do(t, "GET", days+"9999-12-01&last=9999-12-31", alex, ""), "first")
	wantField(t, s.do(t, "GET", "/api/trends?by=year", alex, ""), "by")
	wantField(t, s.do(t, "GET", "/api/trends?category=abc", alex, ""), "category")

	found := answer[model.SearchResult](t, s.do(t, "GET", "/api/search?q=kestrel&person="+itoa(s.alex.ID)+"&person="+itoa(s.sam.ID)+"&min=0&page=0", alex, ""), http.StatusOK)
	if found.Count != 2 {
		t.Errorf("found %d purchases, want 2", found.Count)
	}
	answer[model.SearchResult](t, s.do(t, "GET", "/api/search?category="+itoa(spending)+"&min=1", sam, ""), http.StatusOK)
	for q, field := range map[string]string{
		"person=abc": "person", "person=1&person=x": "person", "person=-1": "person", "category=1.5": "category",
		"min=yes": "min", "page=-1": "page", "page=two": "page",
	} {
		wantField(t, s.do(t, "GET", "/api/search?"+q, alex, ""), field)
	}
}

func TestRulesAreMadePreviewedOrderedAndDeleted(t *testing.T) {
	t.Parallel()
	s, _ := withPurchase(t, "one")
	spending, income := spendingCategory(t, s)
	draft := func(contains string) string {
		return `{"contains":"` + contains + `","band":"any","amount":null,"category":` + itoa(spending) + `,"past":false}`
	}
	type created struct {
		Rule    model.CategoryRule   `json:"rule"`
		Preview model.RulePreview    `json:"preview"`
		Rules   []model.CategoryRule `json:"rules"`
	}
	if page := answer[rulesPage](t, s.do(t, "GET", "/api/rules", sam, ""), http.StatusOK); len(page.Rules) != 0 || len(page.Categories) == 0 {
		t.Fatalf("a new household has %d rules and %d categories", len(page.Rules), len(page.Categories))
	}

	preview := answer[model.RulePreview](t, s.do(t, "POST", "/api/rules/preview", sam, draft("kestrel")), http.StatusOK)
	if preview.Matches != 1 {
		t.Errorf("the preview matches %d, want 1", preview.Matches)
	}
	if page := answer[rulesPage](t, s.do(t, "GET", "/api/rules", alex, ""), http.StatusOK); len(page.Rules) != 0 {
		t.Error("a preview kept a rule")
	}
	for _, c := range []struct{ body, field string }{
		{draft("   "), "contains"},
		{`{"contains":"a","band":"sideways","amount":null,"category":` + itoa(spending) + `}`, "band"},
		{`{"contains":"a","band":"over","amount":null,"category":` + itoa(spending) + `}`, "amount"},
		{`{"contains":"a","band":"any","amount":100,"category":` + itoa(spending) + `}`, "amount"},
		{`{"contains":"a","band":"any","amount":null,"category":` + itoa(income) + `}`, "category"},
		{`{"contains":"a","band":"any","amount":null,"category":4000}`, "category"},
		{`{"contains":"a","band":"any","extra":true}`, ""},
	} {
		for _, path := range []string{"/api/rules", "/api/rules/preview"} {
			wantField(t, s.do(t, "POST", path, alex, c.body), c.field)
		}
	}

	first := answer[created](t, s.do(t, "POST", "/api/rules", sam, draft("kestrel")), http.StatusOK)
	second := answer[created](t, s.do(t, "POST", "/api/rules", alex, `{"contains":"tesco","band":"over","amount":2000,"category":`+itoa(spending)+`,"past":false}`), http.StatusOK)
	if first.Rule.ID == 0 || len(second.Rules) != 2 || second.Rule.Band != model.BandOver {
		t.Fatalf("created %+v then %+v", first, second)
	}

	wantField(t, s.do(t, "PUT", "/api/rules/order", alex, `{"ids":[`+itoa(first.Rule.ID)+`]}`), "ids")
	wantField(t, s.do(t, "PUT", "/api/rules/order", alex, `{"ids":[`+itoa(first.Rule.ID)+`,999]}`), "ids")
	page := answer[rulesPage](t, s.do(t, "PUT", "/api/rules/order", sam, `{"ids":[`+itoa(second.Rule.ID)+`,`+itoa(first.Rule.ID)+`]}`), http.StatusOK)
	if len(page.Rules) != 2 || page.Rules[0].ID != second.Rule.ID {
		t.Errorf("the order did not change: %+v", page.Rules)
	}
	wider := answer[created](t, s.do(t, "POST", "/api/rules", sam, draft("kes")), http.StatusOK)
	dead := answer[model.RuleExistsProblem](t, s.do(t, "PUT", "/api/rules/order", sam, `{"ids":[`+itoa(second.Rule.ID)+`,`+itoa(wider.Rule.ID)+`,`+itoa(first.Rule.ID)+`]}`), http.StatusBadRequest)
	if dead.Message != `Rule 2, "kestrel", would never match.` {
		t.Errorf("a move that leaves a rule nothing: %+v", dead)
	}
	s.do(t, "DELETE", "/api/rules/"+itoa(wider.Rule.ID), sam, "")

	wantProblem(t, s.do(t, "DELETE", "/api/rules/999", alex, ""), http.StatusNotFound, model.ProblemNotFound)
	wantProblem(t, s.do(t, "DELETE", "/api/rules/abc", alex, ""), http.StatusNotFound, model.ProblemNotFound)
	page = answer[rulesPage](t, s.do(t, "DELETE", "/api/rules/"+itoa(second.Rule.ID), sam, ""), http.StatusOK)
	if len(page.Rules) != 1 || page.Rules[0].ID != first.Rule.ID {
		t.Errorf("after the delete: %+v", page.Rules)
	}
}

func TestRemovingACategoryTakesWhatItsUsesSaid(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one", "two")
	category, _ := spendingCategory(t, s)
	uses := "/api/categories/" + itoa(category) + "/uses"
	if got := answer[model.CategoryUses](t, s.do(t, "GET", uses, sam, ""), http.StatusOK); got.Purchases != 0 || got.Limit || got.Rules != 0 {
		t.Errorf("an unused category answers %+v", got)
	}
	must(t, s.store.SetPurchaseCategoryOnly(t.Context(), ids[0], category, model.SourceHand))
	answer[model.Limits](t, s.do(t, "PUT", "/api/limits/"+itoa(category), sam, `{"amount":5000,"every":"week"}`), http.StatusOK)
	rule := `{"contains":"elsewhere","band":"any","amount":null,"category":` + itoa(category) + `,"past":false}`
	if w := s.do(t, "POST", "/api/rules", sam, rule); w.Code/100 != 2 {
		t.Fatalf("the rule: %d %s", w.Code, w.Body.String())
	}
	if got := answer[model.CategoryUses](t, s.do(t, "GET", uses, alex, ""), http.StatusOK); got.Purchases != 1 || !got.Limit || got.Rules != 1 {
		t.Errorf("a category with one purchase, a limit and a rule answers %+v", got)
	}

	if w := s.do(t, "DELETE", "/api/categories/"+itoa(category), sam, ""); w.Code != http.StatusNoContent {
		t.Fatalf("removing it: %d %s", w.Code, w.Body.String())
	}
	limits, err := s.store.Limits(t.Context())
	must(t, err)
	rules, err := s.store.Rules(t.Context())
	must(t, err)
	if len(limits) != 0 || len(rules) != 0 {
		t.Errorf("%d limits and %d rules outlive their category", len(limits), len(rules))
	}
	for _, id := range []string{itoa(category), "0", "x"} {
		if w := s.do(t, "GET", "/api/categories/"+id+"/uses", alex, ""); w.Code != http.StatusNotFound {
			t.Errorf("the uses of category %s: %d, want 404", id, w.Code)
		}
	}
}

func TestFeatureChangesFromAnotherSiteAreRefused(t *testing.T) {
	t.Parallel()
	v := &streams{}
	s := household(t, v)
	v.s = s
	for _, c := range []struct{ method, path, body string }{
		{"PUT", "/api/regular/gym-1/out", ""},
		{"DELETE", "/api/regular/gym-1/out", ""},
		{"PUT", "/api/limits/1", `{"amount":5000,"every":"week"}`},
		{"DELETE", "/api/limits/1", ""},
		{"POST", "/api/rules", `{"contains":"a","band":"any","amount":null,"category":1,"past":false}`},
		{"POST", "/api/rules/preview", `{"contains":"a","band":"any","amount":null,"category":1,"past":false}`},
		{"PUT", "/api/rules/order", `{"ids":[]}`},
		{"DELETE", "/api/rules/1", ""},
	} {
		r := request(t, c.method, c.path, alex, c.body)
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		wantProblem(t, s.serve(r), http.StatusForbidden, model.ProblemForbidden)
	}
	if out, _ := s.store.LeftOut(t.Context()); len(out) != 0 {
		t.Errorf("a cross-site change left out %v", out)
	}
}

func TestARuleIsChangedAndRefusedInWords(t *testing.T) {
	t.Parallel()
	s, _ := withPurchase(t, "one")
	spending, _ := spendingCategory(t, s)
	draft := func(contains string) string {
		return `{"contains":"` + contains + `","band":"any","amount":null,"category":` + itoa(spending) + `,"past":false}`
	}
	type saved struct {
		Rule  model.CategoryRule   `json:"rule"`
		Rules []model.CategoryRule `json:"rules"`
	}
	first := answer[saved](t, s.do(t, "POST", "/api/rules", alex, draft("kestrel")), http.StatusOK)
	answer[saved](t, s.do(t, "POST", "/api/rules", alex, draft("tesco")), http.StatusOK)
	path := "/api/rules/" + itoa(first.Rule.ID)

	for _, w := range []*httptest.ResponseRecorder{
		s.do(t, "POST", "/api/rules", sam, draft("tesco")),
		s.do(t, "POST", "/api/rules/preview", sam, draft("tesco")),
		s.do(t, "PUT", path, sam, draft("tesco")),
	} {
		got := answer[model.RuleExistsProblem](t, w, http.StatusBadRequest)
		if got.Code != model.ProblemRuleExists || got.Field != "contains" || got.Message != `Rule 2, "tesco", already takes these.` || got.Category != spending {
			t.Errorf("%+v", got)
		}
	}
	changed := answer[saved](t, s.do(t, "PUT", path, sam, draft("waitrose")), http.StatusOK)
	if changed.Rule.ID != first.Rule.ID || changed.Rule.Position != 1 || len(changed.Rules) != 2 || changed.Rules[0].Contains != "waitrose" {
		t.Errorf("%+v", changed)
	}
	wantProblem(t, s.do(t, "PUT", "/api/rules/999", sam, draft("lidl")), http.StatusNotFound, model.ProblemNotFound)
}

func TestALimitTypedInAnotherCurrencyIsRefusedAsChanged(t *testing.T) {
	t.Parallel()
	s, _ := withPurchase(t, "one")
	spending, _ := spendingCategory(t, s)
	w := s.do(t, "PUT", "/api/limits/"+itoa(spending), sam, `{"amount":5000,"every":"month","currency":"GBP"}`)
	wantProblem(t, w, http.StatusConflict, model.ProblemChanged)
}
