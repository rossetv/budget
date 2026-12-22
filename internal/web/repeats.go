package web

import (
	"net/http"

	"github.com/rossetv/budget/internal/model"
)

func (s *server) repeatRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/plan/repeats", s.person(s.repeats))
}

func (s *server) repeats(w http.ResponseWriter, r *http.Request, me model.Person) error {
	list, err := s.view.Repeats(r.Context(), me)
	if err != nil {
		return err
	}
	return writeJSON(w, list)
}
