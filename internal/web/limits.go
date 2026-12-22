package web

import (
	"net/http"
	"strconv"

	"github.com/rossetv/budget/internal/model"
)

func (s *server) limits(w http.ResponseWriter, r *http.Request, me model.Person) error {
	page, err := s.view.Limits(r.Context(), me)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

// categoryParam reads {category}; one that cannot be an id is nobody's.
func categoryParam(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("category"), 10, 64)
	if err != nil || id <= 0 {
		return 0, model.ErrNotFound
	}
	return id, nil
}

// setLimit keeps the amount in the account's currency, in minor units like a budget.
func (s *server) setLimit(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := categoryParam(r)
	if err != nil {
		return err
	}
	var in struct {
		Amount model.Cents      `json:"amount"`
		Every  model.LimitEvery `json:"every"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Amount <= 0 || in.Amount > model.MaxBudget {
		return badField("amount")
	}
	if in.Every != model.LimitWeek && in.Every != model.LimitMonth {
		return badField("every")
	}
	if err := s.store.SetLimit(r.Context(), model.CategoryLimit{Category: id, Amount: in.Amount, Every: in.Every}); err != nil {
		return err
	}
	return s.limits(w, r, me)
}

func (s *server) removeLimit(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := categoryParam(r)
	if err != nil {
		return err
	}
	if err := s.store.RemoveLimit(r.Context(), id); err != nil {
		return err
	}
	return s.limits(w, r, me)
}
