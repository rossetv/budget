package web

import (
	"net/http"
	"strconv"

	"github.com/rossetv/budget/internal/model"
)

// insightsRange reads ?range=, a week when it is left out.
func insightsRange(r *http.Request) (model.InsightsRange, error) {
	switch rng := model.InsightsRange(r.URL.Query().Get("range")); rng {
	case "":
		return model.InsightsWeek, nil
	case model.InsightsWeek, model.InsightsMonth:
		return rng, nil
	}
	return "", badField("range")
}

func (s *server) insights(w http.ResponseWriter, r *http.Request, me model.Person) error {
	rng, err := insightsRange(r)
	if err != nil {
		return err
	}
	page, err := s.view.Insights(r.Context(), me, rng)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

func (s *server) insightsTop(w http.ResponseWriter, r *http.Request, me model.Person) error {
	rng, err := insightsRange(r)
	if err != nil {
		return err
	}
	page, err := s.view.InsightsTop(r.Context(), me, rng)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

func (s *server) insightsCategories(w http.ResponseWriter, r *http.Request, me model.Person) error {
	rng, err := insightsRange(r)
	if err != nil {
		return err
	}
	page, err := s.view.InsightsCategories(r.Context(), me, rng)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

func (s *server) insightsPlaces(w http.ResponseWriter, r *http.Request, me model.Person) error {
	rng, err := insightsRange(r)
	if err != nil {
		return err
	}
	page, err := s.view.InsightsPlaces(r.Context(), me, rng)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

// insightsPurchases lists the purchases of one category or one place, and wants exactly one of them.
func (s *server) insightsPurchases(w http.ResponseWriter, r *http.Request, me model.Person) error {
	rng, err := insightsRange(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	category, place := q.Get("category"), q.Get("place")
	var page model.InsightsPurchases
	switch {
	case (category == "") == (place == ""):
		return badField("category")
	case category != "":
		id, perr := strconv.ParseInt(category, 10, 64)
		if perr != nil {
			return badField("category")
		}
		page, err = s.view.InsightsCategoryPurchases(r.Context(), me, rng, id)
	default:
		page, err = s.view.InsightsPlacePurchases(r.Context(), me, rng, place)
	}
	if err != nil {
		return err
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
