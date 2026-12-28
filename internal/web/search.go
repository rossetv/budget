package web

import (
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/rossetv/budget/internal/model"
)

// maxSearch is far above anything a person types to find a purchase.
const maxSearch = 200

// maxPage is far past the last page of any household, and its first row's number still fits an int.
const maxPage = 100_000

func (s *server) search(w http.ResponseWriter, r *http.Request, me model.Person) error {
	v := r.URL.Query()
	q := model.SearchQuery{Text: v.Get("q")}
	if utf8.RuneCountInString(q.Text) > maxSearch {
		return badField("q")
	}
	var err error
	if q.Persons, err = ids(v["person"], "person"); err != nil {
		return err
	}
	if q.Categories, err = ids(v["category"], "category"); err != nil {
		return err
	}
	switch v.Get("min") {
	case "", "0":
	case "1":
		q.Min = true
	default:
		return badField("min")
	}
	if p := v.Get("page"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > maxPage {
			return badField("page")
		}
		q.Page = n
	}
	result, err := s.view.Search(r.Context(), me, q)
	if err != nil {
		return asProblem(err)
	}
	return writeJSON(w, result)
}

// ids reads the numbers a filter was given; anything else is refused, naming the filter.
func ids(values []string, field string) ([]int64, error) {
	var out []int64
	for _, v := range values {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			return nil, badField(field)
		}
		out = append(out, id)
	}
	return out, nil
}
