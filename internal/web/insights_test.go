package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func insightsSite(t *testing.T) *site {
	t.Helper()
	row := func(ref, day, merchant string, amount model.Cents) model.Entry {
		return model.Entry{Account: "main", Reference: ref, Status: model.StatusBooked, Amount: amount, Currency: "EUR",
			Kind: model.EntryCard, BookingDate: model.Date(day), Creditor: model.Party{Name: merchant}, Card: model.Card{Last4: "1111"}}
	}
	s, _ := withEntries(t, []model.Entry{
		row("a", "2027-03-02", "Example Grocer", 1200),
		row("b", "2027-03-03", "Example Grocer", 800),
		row("c", "2027-03-03", "Example Cafe", 450),
		row("d", "2027-03-03", "", 300),
	})
	return s
}

var insightsPaths = []string{
	"/api/insights", "/api/insights/top", "/api/insights/categories", "/api/insights/places",
	"/api/insights/purchases?place=" + url.QueryEscape("example grocer"), "/api/insights/day?date=2027-03-03",
}

func TestInsightsAreForSignedInPeopleOnly(t *testing.T) {
	t.Parallel()
	s := insightsSite(t)
	for _, path := range insightsPaths {
		wantEmptyForbidden(t, s.do(t, "GET", path, "", ""))
		wantEmptyForbidden(t, s.do(t, "GET", path, stranger, ""))
	}
}

func TestInsightsAnswerEveryMemberWithFiguresAndNoOneToBlame(t *testing.T) {
	t.Parallel()
	s := insightsSite(t)
	who := map[string]bool{"person": true, "people": true, "who": true, "paidBy": true, "owner": true, "card": true, "last4": true, "way": true}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				if who[k] {
					t.Errorf("%s has %q", path, k)
				}
				walk(path+"."+k, x)
			}
		case []any:
			for _, x := range v {
				walk(path+"[]", x)
			}
		}
	}
	for _, email := range []string{alex, sam} {
		for _, path := range insightsPaths {
			w := s.do(t, "GET", path, email, "")
			if w.Code != http.StatusOK {
				t.Fatalf("%s: got %d %s", path, w.Code, w.Body.String())
			}
			var body any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			walk(path, body)
		}
	}
}

func TestInsightsRangeIsAWeekUnlessAMonthIsAsked(t *testing.T) {
	t.Parallel()
	s := insightsSite(t)
	for query, want := range map[string]model.InsightsRange{"": model.InsightsWeek, "?range=week": model.InsightsWeek, "?range=month": model.InsightsMonth} {
		var got model.InsightsTop
		w := s.do(t, "GET", "/api/insights/top"+query, sam, "")
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Range != want {
			t.Errorf("%q: got %q (%v), want %q", query, got.Range, err, want)
		}
	}
}

func TestInsightsRefuseWhatTheyCannotRead(t *testing.T) {
	t.Parallel()
	s := insightsSite(t)
	for _, path := range []string{
		"/api/insights?range=year", "/api/insights/top?range=day", "/api/insights/categories?range=x", "/api/insights/places?range=Week",
		"/api/insights/purchases?range=year&place=example+grocer",
		"/api/insights/purchases",
		"/api/insights/purchases?category=1&place=example+grocer",
		"/api/insights/purchases?category=one",
		"/api/insights/day", "/api/insights/day?date=2027-02-30", "/api/insights/day?date=3+March",
	} {
		wantProblem(t, s.do(t, "GET", path, sam, ""), http.StatusBadRequest, model.ProblemBadRequest)
	}
}

func TestInsightsPurchasesOfSomethingThatIsNotThereAreNotFound(t *testing.T) {
	t.Parallel()
	s := insightsSite(t)
	for _, path := range []string{"/api/insights/purchases?category=987654", "/api/insights/purchases?place=nowhere"} {
		wantProblem(t, s.do(t, "GET", path, sam, ""), http.StatusNotFound, model.ProblemNotFound)
	}
}

func TestInsightsPurchasesOfAPlaceAreThoseOfThatPlace(t *testing.T) {
	t.Parallel()
	s := insightsSite(t)
	var got model.InsightsPurchases
	w := s.do(t, "GET", "/api/insights/purchases?place=example+grocer", sam, "")
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Kind != "place" || got.Total != 2000 || len(got.Days) != 2 {
		t.Errorf("got %d %+v (%v)", w.Code, got, err)
	}
}

func TestInsightsPurchasesOfAPlaceWithNoMerchantAreReachedByItsKey(t *testing.T) {
	t.Parallel()
	s := insightsSite(t)
	var places model.InsightsPlaces
	if w := s.do(t, "GET", "/api/insights/places", sam, ""); json.Unmarshal(w.Body.Bytes(), &places) != nil {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	var key string
	var found bool
	for _, p := range places.Places {
		if p.Name == "" {
			key, found = p.Key, true
		}
	}
	if !found || key == "" {
		t.Fatalf("the purchase with no merchant is a place with key %q (found %v): %+v", key, found, places.Places)
	}
	var got model.InsightsPurchases
	w := s.do(t, "GET", "/api/insights/purchases?place="+url.QueryEscape(key), sam, "")
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK || got.Total != 300 {
		t.Errorf("got %d %+v (%v)", w.Code, got, err)
	}
}
