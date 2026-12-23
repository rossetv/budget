package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

func (s *server) goalRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/goals", s.person(s.goalsPage))
	mux.Handle("POST /api/goals", s.person(s.addGoal))
	// A POST, so that names stay out of addresses; it changes nothing.
	mux.Handle("POST /api/goals/plan", s.person(s.suggestGoalPlan))
	mux.Handle("PUT /api/goals/{id}", s.person(s.changeGoal))
	mux.Handle("PUT /api/goals/{id}/saving", s.person(s.setGoalSaving))
	mux.Handle("GET /api/goals/{id}/moves", s.person(s.goalMoves))
	mux.Handle("POST /api/goals/{id}/moves", s.person(s.moveGoalMoney))
	mux.Handle("GET /api/goals/{id}/purchases", s.person(s.goalPurchases))
	mux.Handle("PUT /api/goals/{id}/bought", s.person(s.markGoalBought))
	mux.Handle("DELETE /api/goals/{id}", s.person(s.removeGoal))
}

// goalRefusals are what a goal cannot do as things stand.
var goalRefusals = []error{
	model.ErrNotEnough, model.ErrNoRoom, model.ErrNoLeftover, model.ErrBought, model.ErrPurchaseTaken, model.ErrPurchaseHidden,
	model.ErrOtherCurrency, model.ErrPriceSaved,
}

// answerGoal writes v, or answers a refusal with a sentence, which the page shows as it is written.
func answerGoal(w http.ResponseWriter, v any, err error) error {
	if err == nil {
		return writeJSON(w, v)
	}
	for _, refusal := range goalRefusals {
		if errors.Is(err, refusal) {
			say := refusal.Error()
			http.Error(w, strings.ToUpper(say[:1])+say[1:]+".", http.StatusConflict)
			return nil
		}
	}
	return asProblem(err)
}

// goalBody reads which goal a request is about, and its body.
func goalBody[T any](r *http.Request) (id int64, in T, err error) {
	if id, err = pathID(r); err == nil {
		err = decode(r, &in)
	}
	return id, in, err
}

func (s *server) goalsPage(w http.ResponseWriter, r *http.Request, me model.Person) error {
	page, err := s.goals.Goals(r.Context(), me)
	return answerGoal(w, page, err)
}

func (s *server) addGoal(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in model.NewGoal
	if err := decode(r, &in); err != nil {
		return err
	}
	change, err := s.goals.AddGoal(r.Context(), me, in)
	return answerGoal(w, change, err)
}

func (s *server) suggestGoalPlan(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var ask model.GoalPlanAsk
	if err := decode(r, &ask); err != nil {
		return err
	}
	got, err := s.goals.SuggestGoalPlan(r.Context(), me, ask)
	return answerGoal(w, got, err)
}

func (s *server) changeGoal(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, in, err := goalBody[model.GoalEdit](r)
	if err != nil {
		return err
	}
	change, err := s.goals.ChangeGoal(r.Context(), me, id, in)
	return answerGoal(w, change, err)
}

func (s *server) setGoalSaving(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, in, err := goalBody[model.GoalSavingInput](r)
	if err != nil {
		return err
	}
	change, err := s.goals.SetGoalSaving(r.Context(), me, id, in)
	return answerGoal(w, change, err)
}

func (s *server) goalMoves(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	history, err := s.goals.GoalMoves(r.Context(), me, id)
	return answerGoal(w, history, err)
}

func (s *server) moveGoalMoney(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, in, err := goalBody[model.GoalMoneyInput](r)
	if err != nil {
		return err
	}
	change, err := s.goals.MoveGoalMoney(r.Context(), me, id, in)
	return answerGoal(w, change, err)
}

func (s *server) goalPurchases(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	list, err := s.goals.GoalPurchases(r.Context(), me, id)
	return answerGoal(w, list, err)
}

func (s *server) markGoalBought(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, in, err := goalBody[model.GoalBoughtInput](r)
	if err != nil {
		return err
	}
	change, err := s.goals.MarkGoalBought(r.Context(), me, id, in)
	return answerGoal(w, change, err)
}

func (s *server) removeGoal(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Was *model.GoalRemovedWas `json:"was"`
	}
	// A body may be left out, as for any other DELETE.
	if r.ContentLength != 0 {
		if err := decode(r, &in); err != nil {
			return err
		}
	}
	change, err := s.goals.RemoveGoal(r.Context(), me, id, in.Was)
	return answerGoal(w, change, err)
}
