package web

import (
	"net/http"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestSearchRefusesAPageBeyondTheLast(t *testing.T) {
	t.Parallel()
	s := household(t)
	if w := s.do(t, "GET", "/api/search?page=100000", alex, ""); w.Code != http.StatusOK {
		t.Errorf("got %d %q", w.Code, w.Body.String())
	}
	for _, page := range []string{"100001", "92233720368547759"} {
		w := s.do(t, "GET", "/api/search?page="+page, alex, "")
		wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
		if got := problemIn(t, w).Field; got != "page" {
			t.Errorf("page %s: field %q", page, got)
		}
	}
}
