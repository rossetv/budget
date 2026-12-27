package web

import (
	"errors"
	"net/http"
	"slices"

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
		return refusedRule(w, err)
	}
	return writeJSON(w, preview)
}

func (s *server) addRule(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var d model.RuleDraft
	if err := decode(r, &d); err != nil {
		return err
	}
	rule, preview, err := s.view.CreateRule(r.Context(), me, d)
	return s.answerRule(w, r, me, rule, preview, err)
}

func (s *server) changeRule(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, d, err := goalBody[model.RuleDraft](r)
	if err != nil {
		return err
	}
	d.ID = id
	rule, preview, err := s.view.UpdateRule(r.Context(), me, d)
	return s.answerRule(w, r, me, rule, preview, err)
}

// answerRule answers a saved rule, as the page has it, with what it did and the rules as they now stand.
func (s *server) answerRule(w http.ResponseWriter, r *http.Request, me model.Person, rule model.CategoryRule, preview model.RulePreview, err error) error {
	if err != nil {
		return refusedRule(w, err)
	}
	page, err := s.rulesPage(r, me)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(page.Rules, func(one model.CategoryRule) bool { return one.ID == rule.ID }); i >= 0 {
		rule = page.Rules[i]
	}
	return writeJSON(w, struct {
		Rule    model.CategoryRule   `json:"rule"`
		Preview model.RulePreview    `json:"preview"`
		Rules   []model.CategoryRule `json:"rules"`
	}{rule, preview, page.Rules})
}

// refusedRule answers why a draft cannot be a rule.
func refusedRule(w http.ResponseWriter, err error) error {
	var twin *model.RuleExistsError
	if !errors.As(err, &twin) {
		return asProblem(err)
	}
	writeJSONStatus(w, http.StatusBadRequest, model.RuleExistsProblem{
		Problem: model.Problem{Code: model.ProblemRuleExists, Field: "contains"},
		Message: twin.Error(), Rule: twin.Rule, Category: twin.Category,
	})
	return nil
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
		return refusedRule(w, err)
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
