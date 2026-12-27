package web

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// goalSite is a household with a weekly budget of 20.00, a balance of 100.00 and one purchase of 5.00.
func goalSite(t *testing.T) (s *site, purchase string) {
	t.Helper()
	s, ids := withEntries(t, []model.Entry{entry("kettle", "EUR", false)})
	s.store.SetClock(func() time.Time { return noon })
	must(t, s.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Amount: 2000, Currency: "EUR", Rhythm: model.DefaultRhythm}}}}, nil
	}))
	return s, ids[0]
}

// goalAnswer is the body of a 200 answer.
func goalAnswer[T any](t *testing.T, s *site, method, path, email, body string) (out T) {
	t.Helper()
	w := s.do(t, method, path, email, body)
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatalf("%s %s: got %d %q", method, path, w.Code, w.Body.String())
	}
	return out
}

// addKettle adds a goal of 30.00 as Sam and gives its path.
func addKettle(t *testing.T, s *site) (path string, goal model.GoalRow) {
	t.Helper()
	added := goalAnswer[model.GoalChange](t, s, "POST", "/api/goals", sam, `{"name":"Kettle","price":3000,"token":"a-of-a-made-up-save"}`)
	if added.Before != nil || added.After == nil {
		t.Fatalf("added %+v", added)
	}
	return fmt.Sprintf("/api/goals/%d", added.After.ID), *added.After
}

func TestAMemberDoesEveryGoalAction(t *testing.T) {
	t.Parallel()
	s, purchase := goalSite(t)
	path, goal := addKettle(t, s)
	if len(goal.Owners) != 1 || goal.Owners[0] != s.sam.ID {
		t.Errorf("owners %v", goal.Owners)
	}

	was, err := json.Marshal(goal.GoalDetails)
	must(t, err)
	edit := fmt.Sprintf(`{"name":"Teapot","price":4000,"target":"","category":%d,"note":"","owners":[%d],"was":%s}`, goal.Category, s.sam.ID, was)
	if got := goalAnswer[model.GoalChange](t, s, "PUT", path, sam, edit); got.After.Name != "Teapot" {
		t.Errorf("changed to %+v", got.After)
	}
	if got := goalAnswer[model.GoalChange](t, s, "PUT", path+"/saving", sam, `{"amount":300}`); got.After.Saving != 300 {
		t.Errorf("saving %+v", got.After)
	}
	goalAnswer[model.GoalChange](t, s, "POST", path+"/moves", sam, `{"kind":"put-in","amount":1000,"token":"b-of-a-made-up-save"}`)
	got := goalAnswer[model.GoalChange](t, s, "POST", path+"/moves", sam, `{"kind":"take-out","amount":400,"token":"c-of-a-made-up-save"}`)
	if got.After.Saved != 600 || got.After.History[0].Person != s.sam.ID {
		t.Errorf("after the moves %+v", got.After)
	}
	list := goalAnswer[model.PurchaseList](t, s, "GET", path+"/purchases", sam, "")
	if len(list.Purchases) != 1 || list.Purchases[0].ID != purchase {
		t.Errorf("may pick %+v", list.Purchases)
	}
	got = goalAnswer[model.GoalChange](t, s, "PUT", path+"/bought", sam, fmt.Sprintf(`{"purchase":%q}`, purchase))
	if got.After.State != model.GoalBought || got.After.Purchase != purchase {
		t.Errorf("bought %+v", got.After)
	}
	if got = goalAnswer[model.GoalChange](t, s, "PUT", path+"/bought", sam, `{"purchase":null}`); got.After.Purchase != "" {
		t.Errorf("untied %+v", got.After)
	}
	if got = goalAnswer[model.GoalChange](t, s, "DELETE", path, sam, ""); got.After != nil {
		t.Errorf("removed %+v", got.After)
	}
	if page := goalAnswer[model.GoalsPage](t, s, "GET", "/api/goals", sam, ""); len(page.Goals) != 0 || page.Me != s.sam.ID {
		t.Errorf("the page %+v", page)
	}
}

func TestAMemberIsToldTheCategoryOfAGoalsName(t *testing.T) {
	t.Parallel()
	s, _ := goalSite(t)
	got := goalAnswer[model.GoalSuggestion](t, s, "POST", "/api/goals/plan", sam, `{"name":"Summer trip","price":3000}`)
	if got.Category != model.CategoryTravel {
		t.Errorf("guessed %d", got.Category)
	}
}

func TestEveryGoalComesWithTheAmountsToStartFromForIt(t *testing.T) {
	t.Parallel()
	s, _ := goalSite(t)
	addKettle(t, s)
	page := goalAnswer[struct {
		Goals []struct {
			Presets []map[string]any `json:"presets"`
		} `json:"goals"`
	}](t, s, "GET", "/api/goals", sam, "")
	// €1, €2 and €3 of the €20 budget, with nothing usually left to go by.
	want := []map[string]any{{"kind": "easy", "amount": 100.0}, {"kind": "balanced", "amount": 200.0}, {"kind": "fast", "amount": 300.0}}
	if len(page.Goals) != 1 || !reflect.DeepEqual(page.Goals[0].Presets, want) {
		t.Errorf("the goals %+v", page.Goals)
	}
}

func TestGoalsAreRefusedToTheSignedOut(t *testing.T) {
	t.Parallel()
	s, _ := goalSite(t)
	for _, route := range []string{
		"GET /api/goals", "POST /api/goals", "POST /api/goals/plan", "POST /api/goals/settle", "PUT /api/goals/1", "PUT /api/goals/1/saving", "POST /api/goals/1/moves",
		"GET /api/goals/1/moves", "GET /api/goals/1/purchases", "PUT /api/goals/1/bought", "DELETE /api/goals/1",
	} {
		method, path, _ := strings.Cut(route, " ")
		if w := s.do(t, method, path, "", ""); w.Code != http.StatusForbidden {
			t.Errorf("%s: got %d", route, w.Code)
		}
	}
}

// The same table holds test/goals-tries.mjs, which walks the page's own rules, to the same answers.
func TestWhatBecomesOfSavesWhateverOrderTheyComeIn(t *testing.T) {
	t.Parallel()
	type answer struct {
		Status int    `json:"status"`
		Code   string `json:"code"`
		State  string `json:"state"`
		Replay bool   `json:"replay"`
		Token  string `json:"token"`
		Stored *struct {
			Kind   string      `json:"kind"`
			Name   string      `json:"name"`
			Amount model.Cents `json:"amount"`
			Saving model.Cents `json:"saving"`
		} `json:"stored"`
	}
	var table struct {
		Stories []struct {
			Name  string `json:"name"`
			Steps []struct {
				Do    string         `json:"do"`
				By    string         `json:"by"`
				Goal  *string        `json:"goal"`
				Token string         `json:"token"`
				Ask   map[string]any `json:"ask"`
				Says  answer         `json:"says"`
			} `json:"steps"`
			Holds map[string]model.Cents `json:"holds"`
			Saves map[string]model.Cents `json:"saves"`
		} `json:"stories"`
	}
	text, err := os.ReadFile("testdata/goal-tries.json")
	must(t, err)
	must(t, json.Unmarshal(text, &table))
	for _, story := range table.Stories {
		t.Run(story.Name, func(t *testing.T) {
			t.Parallel()
			s, _ := goalSite(t)
			ids := map[string]int64{"": 999}
			for i, step := range story.Steps {
				ask, method, path, by := step.Ask, "POST", "/api/goals", sam
				if ask == nil {
					ask = map[string]any{}
				}
				token := step.Token + "-of-a-made-up-save"
				ask["token"] = token
				switch step.Do {
				case "settle":
					path += "/settle"
				case "put-in", "take-out":
					ask["kind"] = step.Do
					path += fmt.Sprintf("/%d/moves", ids[*step.Goal])
				case "saving", "pause", "resume":
					method = "PUT"
					path += fmt.Sprintf("/%d/saving", ids[*step.Goal])
				case "remove":
					method = "DELETE"
					path += fmt.Sprintf("/%d", ids[*step.Goal])
				}
				if step.By == "alex" {
					by = alex
				}
				body, err := json.Marshal(ask)
				must(t, err)
				w := s.do(t, method, path, by, string(body))
				got := answer{Status: w.Code}
				if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
					t.Fatalf("step %d: %d %q", i+1, w.Code, w.Body.String())
				}
				want := step.Says
				want.Token = token
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("step %d: got %+v %+v, want %+v %+v", i+1, got, got.Stored, want, want.Stored)
				}
				for _, g := range goalAnswer[model.GoalsPage](t, s, "GET", "/api/goals", sam, "").Goals {
					ids[g.Name] = g.ID
				}
			}
			holds, saves := map[string]model.Cents{}, map[string]model.Cents{}
			for _, g := range goalAnswer[model.GoalsPage](t, s, "GET", "/api/goals", sam, "").Goals {
				holds[g.Name], saves[g.Name] = g.Saved, g.Saving
			}
			if !reflect.DeepEqual(holds, story.Holds) {
				t.Errorf("in the end %v, want %v", holds, story.Holds)
			}
			if story.Saves != nil && !reflect.DeepEqual(saves, story.Saves) {
				t.Errorf("in the end they take %v, want %v", saves, story.Saves)
			}
		})
	}
}

func TestAGoalRefusalSaysWhatIsWrong(t *testing.T) {
	t.Parallel()
	s, _ := goalSite(t)
	path, _ := addKettle(t, s)

	stale := `{"name":"Teapot","price":3000,"owners":[1],"was":{"name":"Urn","price":3000},"token":"c-of-a-made-up-save"}`
	w := s.do(t, "PUT", path, sam, stale)
	wantProblem(t, w, http.StatusConflict, model.ProblemChanged)
	wantVoid(t, w)

	w = s.do(t, "POST", "/api/goals", sam, `{"name":" ","price":3000,"token":"n-of-a-made-up-save"}`)
	wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
	if field := problemIn(t, w).Field; field != "name" {
		t.Errorf("the field is %q", field)
	}
	wantProblem(t, s.do(t, "DELETE", "/api/goals/999", sam, ""), http.StatusNotFound, model.ProblemNotFound)

	w = s.do(t, "POST", path+"/moves", sam, `{"kind":"take-out","amount":1,"token":"d-of-a-made-up-save"}`)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"message":"That is more than there is."`) {
		t.Errorf("taking out of nothing: got %d %q", w.Code, w.Body.String())
	}

	goalAnswer[model.GoalChange](t, s, "POST", path+"/moves", sam, `{"kind":"put-in","amount":3000,"token":"e-of-a-made-up-save"}`)
	w = s.do(t, "PUT", path+"/saving", sam, `{"amount":300}`)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "price is already saved") {
		t.Errorf("saving for a price that is saved: got %d %q", w.Code, w.Body.String())
	}
}

func TestALowerGoalPriceAnswersWithWhatWentBack(t *testing.T) {
	t.Parallel()
	s, _ := goalSite(t)
	path, goal := addKettle(t, s)
	goalAnswer[model.GoalChange](t, s, "POST", path+"/moves", sam, `{"kind":"put-in","amount":2000,"token":"f-of-a-made-up-save"}`)
	was, err := json.Marshal(goal.GoalDetails)
	must(t, err)
	edit := func(wasSaved int) string {
		return fmt.Sprintf(`{"name":"Kettle","price":500,"owners":[%d],"was":%s,"wasSaved":%d}`, s.sam.ID, was, wasSaved)
	}
	wantProblem(t, s.do(t, "PUT", path, sam, edit(0)), http.StatusConflict, model.ProblemChanged)
	if got := goalAnswer[map[string]any](t, s, "PUT", path, sam, edit(2000)); got["back"] != 1500.0 {
		t.Errorf("back %v", got["back"])
	}
}

// wantVoid says that a refusal told what became of the save's token, so that nothing has to ask.
func wantVoid(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if !strings.Contains(w.Body.String(), `"state":"void"`) {
		t.Errorf("nothing is said of its token: %q", w.Body.String())
	}
}

func TestAGoalRequestMadeFromWhatIsNoLongerShownIsRefusedAsChanged(t *testing.T) {
	t.Parallel()
	s, purchase := goalSite(t)
	path, _ := addKettle(t, s)
	goalAnswer[model.GoalChange](t, s, "POST", path+"/moves", sam, `{"kind":"put-in","amount":1000,"token":"b-of-a-made-up-save"}`)
	picked := fmt.Sprintf(`{"purchase":%q,"was":{"state":"no-plan","purchase":""}}`, purchase)
	for _, c := range []struct{ method, path, stale, right string }{
		{"PUT", path + "/saving", `{"amount":300,"was":{"target":"","saving":100,"resume":0}}`, `{"amount":300,"was":{"target":"","saving":0,"resume":0}}`},
		{"PUT", path + "/bought", `{"purchase":null,"was":{"state":"bought","purchase":""}}`, picked},
		{"DELETE", path, `{"was":{"saved":1000}}`, `{"was":{"saved":0}}`}, // released when it was bought
	} {
		w := s.do(t, c.method, c.path, sam, fmt.Sprintf(`{"token":%q,`, rand.Text())+c.stale[1:])
		wantProblem(t, w, http.StatusConflict, model.ProblemChanged)
		wantVoid(t, w)
		goalAnswer[model.GoalChange](t, s, c.method, c.path, sam, c.right)
	}
	wantProblem(t, s.do(t, "DELETE", path, sam, `{"was":{"saved":0}}`), http.StatusNotFound, model.ProblemNotFound)
}

func TestAMemberReadsAllOfAGoalsHistory(t *testing.T) {
	t.Parallel()
	s, _ := goalSite(t)
	path, _ := addKettle(t, s)
	goalAnswer[model.GoalChange](t, s, "POST", path+"/moves", sam, `{"kind":"put-in","amount":1000,"token":"b-of-a-made-up-save"}`)
	got := goalAnswer[model.GoalHistory](t, s, "GET", path+"/moves", sam, "")
	if len(got.History) != 1 || got.History[0].Amount != 1000 || got.Currency.Code != "EUR" {
		t.Errorf("%+v", got)
	}
	wantProblem(t, s.do(t, "GET", "/api/goals/999/moves", sam, ""), http.StatusNotFound, model.ProblemNotFound)
}

func TestAGoalAmountTypedInAnotherCurrencyIsRefusedAsChanged(t *testing.T) {
	t.Parallel()
	s, _ := goalSite(t)
	typed := func(currency string) string {
		return fmt.Sprintf(`{"name":"Kettle","price":3000,"token":"%s-of-a-made-up-save","currency":%[1]q}`, currency)
	}
	wantProblem(t, s.do(t, "POST", "/api/goals", sam, typed("GBP")), http.StatusConflict, model.ProblemChanged)
	goalAnswer[model.GoalChange](t, s, "POST", "/api/goals", sam, typed("EUR"))
}
