package web

import (
	"net/http"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// maxBudget is far above any household's budget, in minor units, and keeps sums of it from overflowing.
const maxBudget = 1_000_000_000_000

// maxPick is far longer than any transfer's id.
const maxPick = 200

func (s *server) setTracking(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	c, err := trackingChange(r)
	if err != nil {
		return err
	}
	if err := s.reader.SetTracking(r.Context(), c.From); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) previewTracking(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	c, err := trackingChange(r)
	if err != nil {
		return err
	}
	preview, err := s.view.PreviewTracking(r.Context(), c)
	if err != nil {
		return err
	}
	return writeJSON(w, preview)
}

func trackingChange(r *http.Request) (model.TrackingChange, error) {
	var in struct {
		From *model.Date `json:"from"`
	}
	if err := decode(r, &in); err != nil {
		return model.TrackingChange{}, err
	}
	// Without it the body asks for nothing, and must not clear the start.
	if in.From == nil {
		return model.TrackingChange{}, badField("from")
	}
	c := model.TrackingChange{From: *in.From}
	if c.From != "" && !validDay(c.From) {
		return c, badField("from")
	}
	return c, nil
}

func validDay(d model.Date) bool {
	t, err := time.Parse(time.DateOnly, string(d))
	return err == nil && model.DateOf(t) == d
}

func (s *server) addBudget(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	e, err := budgetEdit(r, model.BudgetOpAdd, false)
	if err != nil {
		return err
	}
	if err := s.reader.ChangeBudgets(r.Context(), e); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) changeBudget(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	e, err := budgetEdit(r, model.BudgetOpChange, true)
	if err != nil {
		return err
	}
	if err := s.reader.ChangeBudgets(r.Context(), e); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) removeBudget(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	was, err := budgetFirst(r)
	if err != nil {
		return err
	}
	if err := s.reader.ChangeBudgets(r.Context(), model.BudgetEdit{Op: model.BudgetOpRemove, Was: was}); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) previewAddBudget(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	return s.previewBudget(w, r, model.BudgetOpAdd, false)
}

func (s *server) previewChangeBudget(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	return s.previewBudget(w, r, model.BudgetOpChange, true)
}

func (s *server) previewBudget(w http.ResponseWriter, r *http.Request, op model.BudgetOp, named bool) error {
	e, err := budgetEdit(r, op, named)
	if err != nil {
		return err
	}
	outlook, err := s.view.PreviewBudgets(r.Context(), e)
	if err != nil {
		return err
	}
	return writeJSON(w, outlook)
}

// budgetFirst reads {first}: a day, or the word for a budget with none. Anything else names no budget.
func budgetFirst(r *http.Request) (model.Date, error) {
	first := model.Date(r.PathValue("first"))
	switch {
	case first == model.BudgetBeginning:
		return "", nil
	case validDay(first):
		return first, nil
	}
	return "", model.ErrNotFound
}

// budgetEdit reads a budget and checks what the rules would refuse, so that the page learns which field is at fault.
func budgetEdit(r *http.Request, op model.BudgetOp, named bool) (model.BudgetEdit, error) {
	e := model.BudgetEdit{Op: op}
	if named {
		var err error
		if e.Was, err = budgetFirst(r); err != nil {
			return e, err
		}
	}
	in := &e.Input
	if err := decode(r, in); err != nil {
		return e, err
	}
	if in.First != "" && !validDay(in.First) {
		return e, badField("first")
	}
	if len(in.Pick) > maxPick {
		return e, badField("pick")
	}
	if in.Matched {
		return e, nil
	}
	if in.Amount <= 0 || in.Amount > maxBudget {
		return e, badField("amount")
	}
	// A first day gives the day of the rhythm, so the one sent is not looked at.
	switch in.Every {
	case model.Daily:
		if in.First == "" && in.Day != 0 {
			return e, badField("day")
		}
	case model.Weekly:
		if in.First == "" && (in.Day < 1 || in.Day > 7) {
			return e, badField("day")
		}
	case model.Monthly:
		if in.First == "" && (in.Day < 1 || in.Day > 31) {
			return e, badField("day")
		}
	default:
		return e, badField("every")
	}
	return e, nil
}
