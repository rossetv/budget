package web

import (
	"net/http"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

func (s *server) regular(w http.ResponseWriter, r *http.Request, me model.Person) error {
	page, err := s.view.Regular(r.Context(), me)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

func (s *server) leaveOut(w http.ResponseWriter, r *http.Request, me model.Person) error {
	return s.setLeftOut(w, r, me, true)
}

func (s *server) countIn(w http.ResponseWriter, r *http.Request, me model.Person) error {
	return s.setLeftOut(w, r, me, false)
}

// setLeftOut only takes a stream the person's own list holds, so that no other text is stored.
func (s *server) setLeftOut(w http.ResponseWriter, r *http.Request, me model.Person, out bool) error {
	stream := r.PathValue("stream")
	page, err := s.view.Regular(r.Context(), me)
	if err != nil {
		return err
	}
	known := func(list []model.RegularPayment) bool {
		return slices.ContainsFunc(list, func(p model.RegularPayment) bool { return p.Stream == stream })
	}
	if stream == "" || (!known(page.Coming) && !known(page.Later) && !known(page.Stopped)) {
		return model.ErrNotFound
	}
	if err := s.store.SetLeftOut(r.Context(), stream, out); err != nil {
		return err
	}
	page, err = s.view.Regular(r.Context(), me)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}
