package web

import (
	"net/http"

	"github.com/rossetv/budget/internal/model"
)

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
	c, err := model.CheckTracking(in.From)
	return c, asProblem(err)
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
	case model.ValidDay(first):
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
	return e, asProblem(model.CheckBudget(*in))
}
