package web

import (
	"net/http"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestPlanADayFarFromTodayIsRefused(t *testing.T) {
	t.Parallel()
	s, _ := planSite(t)
	id := s.addLine(t, `{"name":"Rent","account":"own","amount":500,"currency":"EUR","every":"month","monthday":25,"weekday":0}`)
	path := "/api/plan/lines/" + id
	// The line falls due on each of these.
	for _, due := range []string{"3000-01-25", "1999-01-25"} {
		for _, c := range []struct{ method, path, body string }{
			{"GET", path + "/payments?due=" + due, ""},
			{"PUT", path + "/tick", `{"due":"` + due + `","paid":true}`},
		} {
			w := s.do(t, c.method, c.path, alex, c.body)
			wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
			if got := problemIn(t, w).Field; got != "due" {
				t.Errorf("%s %s: field %q", c.method, c.path, got)
			}
		}
	}
	if w := s.do(t, "GET", path+"/payments?due=2037-01-25", alex, ""); w.Code != http.StatusOK {
		t.Errorf("a day within the bound: got %d %q", w.Code, w.Body.String())
	}
}
