package web

import (
	"net/http"
	"strconv"

	"github.com/rossetv/budget/internal/model"
)

func (s *server) trends(w http.ResponseWriter, r *http.Request, me model.Person) error {
	q := r.URL.Query()
	by := model.TrendBy(q.Get("by"))
	if by == "" {
		by = model.TrendWeek
	}
	var category int64
	if c := q.Get("category"); c != "" {
		id, err := strconv.ParseInt(c, 10, 64)
		if err != nil || id <= 0 {
			return badField("category")
		}
		category = id
	}
	page, err := s.view.Trends(r.Context(), me, by, category)
	if err != nil {
		return asProblem(err)
	}
	return writeJSON(w, page)
}
