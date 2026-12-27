package web

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

func (s *server) planRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/plan", s.person(s.plan))
	mux.Handle("POST /api/plan/lines", s.person(s.addPlanLines))
	mux.Handle("PUT /api/plan/lines/{id}", s.person(s.changePlanLine))
	mux.Handle("DELETE /api/plan/lines/{id}", s.person(s.removePlanLine))
	mux.Handle("GET /api/plan/lines/{id}/payments", s.person(s.planPayments))
	mux.Handle("PUT /api/plan/lines/{id}/tick", s.person(s.tickPlanLine))
	mux.Handle("PUT /api/plan/viewers", s.person(s.setPlanViewers))
}

// planRefused answers a line that cannot be kept with a sentence, which the page shows as it is written.
func planRefused(w http.ResponseWriter, err error) error {
	var say string
	switch {
	case errors.Is(err, model.ErrPlanFull):
		say = "A plan holds at most 200 lines. Remove one to add another."
	case errors.Is(err, model.ErrBadLine):
		why := strings.TrimPrefix(err.Error(), model.ErrBadLine.Error()+": ")
		say = strings.ToUpper(why[:1]) + why[1:] + "."
	default:
		return err
	}
	http.Error(w, say, http.StatusConflict)
	return nil
}

func (s *server) plan(w http.ResponseWriter, r *http.Request, me model.Person) error {
	of := me.ID
	if v := r.URL.Query().Get("of"); v != "" {
		var err error
		if of, err = strconv.ParseInt(v, 10, 64); err != nil {
			return model.ErrNotFound
		}
	}
	month, err := s.view.Plan(r.Context(), me, of)
	if err != nil {
		return err
	}
	return writeJSON(w, month)
}

func (s *server) addPlanLines(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var lines []model.PlanLine
	if err := decode(r, &lines); err != nil {
		return err
	}
	ids, err := s.store.AddPlanLines(r.Context(), me, lines)
	if err != nil {
		return planRefused(w, err)
	}
	return writeJSON(w, struct {
		IDs []string `json:"ids"`
	}{ids})
}

func (s *server) changePlanLine(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var line model.PlanLine
	if err := decode(r, &line); err != nil {
		return err
	}
	line.ID = r.PathValue("id")
	// Asked before the change, while the payments still fit the line.
	words, found, err := s.view.PlanFound(r.Context(), me, line)
	if err != nil {
		return err
	}
	if line.Words == "" {
		line.Words = words
	}
	if err := s.store.ChangePlanLine(r.Context(), me, line, found...); err != nil {
		return planRefused(w, err)
	}
	return noContent(w)
}

func (s *server) removePlanLine(w http.ResponseWriter, r *http.Request, me model.Person) error {
	if err := s.store.RemovePlanLine(r.Context(), me, r.PathValue("id")); err != nil {
		return err
	}
	return noContent(w)
}

// picks gives the payments that can be picked for one due time of the person's own line.
func (s *server) picks(r *http.Request, me model.Person, due model.Date) ([]model.PlanPayment, error) {
	if _, err := model.ParseDate(string(due)); err != nil {
		return nil, badField("due")
	}
	payments, err := s.view.PlanPayments(r.Context(), me, r.PathValue("id"), due)
	return payments, asProblem(err)
}

func (s *server) planPayments(w http.ResponseWriter, r *http.Request, me model.Person) error {
	payments, err := s.picks(r, me, model.Date(r.URL.Query().Get("due")))
	if err != nil {
		return err
	}
	return writeJSON(w, payments)
}

func (s *server) tickPlanLine(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		Due     model.Date   `json:"due"`
		Paid    *bool        `json:"paid"`
		Amount  *model.Cents `json:"amount"`
		Payment string       `json:"payment"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if _, err := model.ParseDate(string(in.Due)); err != nil {
		return badField("due")
	}
	if in.Payment != "" {
		// With paid false, the payment is the one said not to have paid it.
		switch {
		case in.Paid == nil:
			return badField("paid")
		case in.Amount != nil:
			return badField("amount")
		}
	}
	var words, from string
	var day model.Date
	var holder *model.PlanTick
	// What was said of a day the line no longer falls due on can still be taken back.
	if in.Paid != nil {
		payments, err := s.picks(r, me, in.Due)
		if err != nil {
			return err
		}
		if in.Payment != "" {
			i := slices.IndexFunc(payments, func(p model.PlanPayment) bool { return p.ID == in.Payment })
			if i < 0 {
				return model.ErrNotFound
			}
			day = payments[i].Day
			if *in.Paid {
				in.Amount, words, from, holder = &payments[i].Amount, payments[i].Words, payments[i].Account, payments[i].Holder
			}
		}
	}
	line := r.PathValue("id")
	// Said not to be the one the line's words found: the words are wrong. Asked before the tick hides the payment.
	var wrong bool
	if in.Paid != nil && !*in.Paid {
		var err error
		if wrong, err = s.view.PlanFoundByWords(r.Context(), me, line, in.Due); err != nil {
			return err
		}
	}
	// A payment ticks off one time only.
	if holder != nil {
		if err := s.store.TickPlanLine(r.Context(), me, holder.Line, holder.Due, nil, nil, "", ""); err != nil {
			return err
		}
	}
	if err := s.store.TickPlanLine(r.Context(), me, line, in.Due, in.Paid, in.Amount, from, day); err != nil {
		return planRefused(w, err)
	}
	// A payment with no words would only make the line forget the ones it has.
	if words != "" || wrong {
		if err := s.store.LearnWords(r.Context(), me, line, words, in.Due); err != nil {
			return err
		}
	}
	return noContent(w)
}

func (s *server) setPlanViewers(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		People []int64 `json:"people"`
		Was    []int64 `json:"was"` // who was ticked when the page was drawn
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.People == nil {
		return badField("people")
	}
	if in.Was == nil {
		return badField("was")
	}
	if err := s.store.SetPlanViewers(r.Context(), me, in.People, in.Was); err != nil {
		return err
	}
	return noContent(w)
}
