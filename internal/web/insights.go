package web

import (
	"net/http"
	"strconv"

	"github.com/rossetv/budget/internal/model"
)

// ranged serves what get gives for the range of ?range=, a week when it is left out.
func ranged(w http.ResponseWriter, r *http.Request, get func(model.InsightsRange) (any, error)) error {
	rng := model.InsightsRange(r.URL.Query().Get("range"))
	switch rng {
	case "":
		rng = model.InsightsWeek
	case model.InsightsWeek, model.InsightsMonth:
	default:
		return badField("range")
	}
	page, err := get(rng)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

func (s *server) insights(w http.ResponseWriter, r *http.Request, me model.Person) error {
	return ranged(w, r, func(rng model.InsightsRange) (any, error) { return s.view.Insights(r.Context(), me, rng) })
}

func (s *server) insightsCategories(w http.ResponseWriter, r *http.Request, me model.Person) error {
	return ranged(w, r, func(rng model.InsightsRange) (any, error) { return s.view.InsightsCategories(r.Context(), me, rng) })
}

func (s *server) insightsPlaces(w http.ResponseWriter, r *http.Request, me model.Person) error {
	return ranged(w, r, func(rng model.InsightsRange) (any, error) { return s.view.InsightsPlaces(r.Context(), me, rng) })
}

// insightsPurchases lists the purchases of one category or one place, and wants exactly one of them. A category
// can be asked for by the days of a bar, ?first= and ?last=, in place of a range.
func (s *server) insightsPurchases(w http.ResponseWriter, r *http.Request, me model.Person) error {
	if r.URL.Query().Has("first") {
		return s.insightsCategoryBetween(w, r, me)
	}
	return ranged(w, r, func(rng model.InsightsRange) (any, error) {
		q := r.URL.Query()
		category, place := q.Get("category"), q.Get("place")
		switch {
		case (category == "") == (place == ""):
			return nil, badField("category")
		case category != "":
			id, err := strconv.ParseInt(category, 10, 64)
			if err != nil {
				return nil, badField("category")
			}
			return s.view.InsightsCategoryPurchases(r.Context(), me, rng, id)
		}
		return s.view.InsightsPlacePurchases(r.Context(), me, rng, place)
	})
}

func (s *server) insightsCategoryBetween(w http.ResponseWriter, r *http.Request, me model.Person) error {
	q := r.URL.Query()
	id, err := strconv.ParseInt(q.Get("category"), 10, 64)
	if err != nil {
		return badField("category")
	}
	first, err := model.ParseDate(q.Get("first"))
	if err != nil {
		return badField("first")
	}
	last, err := model.ParseDate(q.Get("last"))
	if err != nil {
		return badField("last")
	}
	page, err := s.view.InsightsCategoryBetween(r.Context(), me, model.InsightsSpan{First: first, Last: last}, id)
	if err != nil {
		return asProblem(err)
	}
	return writeJSON(w, page)
}

func (s *server) insightsDay(w http.ResponseWriter, r *http.Request, me model.Person) error {
	day, err := model.ParseDate(r.URL.Query().Get("date"))
	if err != nil {
		return badField("date")
	}
	page, err := s.view.InsightsDay(r.Context(), me, day)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}
