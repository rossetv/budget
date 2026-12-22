package web

import (
	"errors"
	"net/http"

	"github.com/rossetv/budget/internal/model"
)

type rulesPage = model.RulesPage

func (s *server) rulesPage(r *http.Request, me model.Person) (rulesPage, error) {
	return s.view.Rules(r.Context(), me)
}

func (s *server) rules(w http.ResponseWriter, r *http.Request, me model.Person) error {
	page, err := s.rulesPage(r, me)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

func (s *server) previewRule(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var d model.RuleDraft
	if err := decode(r, &d); err != nil {
		return err
	}
	preview, err := s.view.PreviewRule(r.Context(), me, d)
	if err != nil {
		return asProblem(err)
	}
	return writeJSON(w, preview)
}

func (s *server) addRule(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var d model.RuleDraft
	if err := decode(r, &d); err != nil {
		return err
	}
	rule, preview, err := s.view.CreateRule(r.Context(), me, d)
	if err != nil {
		return asProblem(err)
	}
	page, err := s.rulesPage(r, me)
	if err != nil {
		return err
	}
	return writeJSON(w, struct {
		Rule    model.CategoryRule   `json:"rule"`
		Preview model.RulePreview    `json:"preview"`
		Rules   []model.CategoryRule `json:"rules"`
	}{rule, preview, page.Rules})
}

func (s *server) orderRules(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := s.store.ReorderRules(r.Context(), in.IDs); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return badField("ids")
		}
		return err
	}
	return s.rules(w, r, me)
}

func (s *server) removeRule(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.store.DeleteRule(r.Context(), id); err != nil {
		return err
	}
	return s.rules(w, r, me)
}
