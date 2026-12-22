package web

import (
	"errors"
	"maps"
	"net/http"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

func (s *server) assetRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/currencies", s.person(s.currencies))
	mux.Handle("POST /api/assets", s.person(s.addAsset))
	mux.Handle("PUT /api/assets/{id}", s.person(s.changeAsset))
	mux.Handle("DELETE /api/assets/{id}", s.person(s.removeAsset))
	mux.Handle("PUT /api/assets/{id}/viewers", s.person(s.setAssetViewers))
}

// currencies names those a thing can be offered in: the ones of the newest rates kept, the tenge the
// source counts in and does not list, and the person's own.
func (s *server) currencies(w http.ResponseWriter, r *http.Request, me model.Person) error {
	// No day is after this one, so it asks for the newest there is.
	newest, err := s.store.RatesOn(r.Context(), "9999-12-31")
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return err
	}
	codes := slices.AppendSeq([]string{"KZT"}, maps.Keys(newest.PerUnit))
	if me.Currency != "" {
		codes = append(codes, me.Currency)
	}
	slices.Sort(codes)
	return writeJSON(w, slices.Compact(codes))
}

func (s *server) assetInput(r *http.Request, me model.Person) (model.AssetInput, error) {
	var in model.AssetInput
	if err := decode(r, &in); err != nil {
		return in, err
	}
	in, err := s.view.CheckAsset(r.Context(), me, in)
	return in, asProblem(err)
}

func (s *server) addAsset(w http.ResponseWriter, r *http.Request, me model.Person) error {
	in, err := s.assetInput(r, me)
	if err != nil {
		return err
	}
	id, err := s.store.AddAsset(r.Context(), me, in)
	if err != nil {
		return err
	}
	s.keepShown(r, me, in)
	return writeJSON(w, struct {
		ID string `json:"id"`
	}{id})
}

func (s *server) changeAsset(w http.ResponseWriter, r *http.Request, me model.Person) error {
	in, err := s.assetInput(r, me)
	if err != nil {
		return err
	}
	if err := s.store.ChangeAsset(r.Context(), me, r.PathValue("id"), in); err != nil {
		return err
	}
	s.keepShown(r, me, in)
	return noContent(w)
}

// keepShown gives new shares the price their owner was just shown. The thing is saved by now, so a failure is only
// logged: an error would have it added twice.
func (s *server) keepShown(r *http.Request, me model.Person, in model.AssetInput) {
	if in.Symbol == "" {
		return
	}
	if err := s.prices.KeepShown(model.Asking(r.Context(), me)); err != nil {
		s.log.Error("a share price was not kept", "err", err)
	}
}

func (s *server) removeAsset(w http.ResponseWriter, r *http.Request, me model.Person) error {
	if err := s.store.RemoveAsset(r.Context(), me, r.PathValue("id")); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) setAssetViewers(w http.ResponseWriter, r *http.Request, me model.Person) error {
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
	if err := s.store.SetAssetViewers(r.Context(), me, r.PathValue("id"), in.People, in.Was); err != nil {
		return err
	}
	return noContent(w)
}
