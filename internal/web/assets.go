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
	mux.Handle("GET /api/assets/{id}", s.person(s.holding))
	mux.Handle("PUT /api/assets/{id}", s.person(s.changeAsset))
	mux.Handle("DELETE /api/assets/{id}", s.person(s.removeAsset))
	mux.Handle("PUT /api/assets/{id}/viewers", s.person(s.setAssetViewers))
	mux.Handle("POST /api/assets/{id}/moves", s.person(s.addMoves))
	mux.Handle("PUT /api/assets/{id}/moves/{move}", s.person(s.changeMove))
	mux.Handle("DELETE /api/assets/{id}/moves/{move}", s.person(s.removeMove))
	mux.Handle("PUT /api/assets/{id}/count", s.person(s.setCount))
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

func (s *server) addAsset(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in model.AssetInput
	if err := decode(r, &in); err != nil {
		return err
	}
	in, err := s.view.CheckAsset(r.Context(), me, in)
	if err != nil {
		return asProblem(err)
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
	var in model.AssetInput
	if err := decode(r, &in); err != nil {
		return err
	}
	in, err := s.view.CheckChange(r.Context(), me, r.PathValue("id"), in)
	if err != nil {
		return asProblem(err)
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

func (s *server) holding(w http.ResponseWriter, r *http.Request, me model.Person) error {
	page, err := s.view.Holding(r.Context(), me, r.PathValue("id"))
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

// maxAtOnce is the most purchases and sales one request can add.
const maxAtOnce = 500

func (s *server) addMoves(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		Moves     []model.ShareMove `json:"moves"`
		SkipKnown bool              `json:"skip_known"`
		Dry       bool              `json:"dry"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if len(in.Moves) > maxAtOnce {
		// The view refuses none too, and only once it has found the holding to be theirs.
		in.Moves = nil
	}
	change, err := s.view.AddMoves(r.Context(), me, r.PathValue("id"), in.Moves, in.SkipKnown, in.Dry)
	return writeChange(w, change, err)
}

func (s *server) changeMove(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		Move model.ShareMove `json:"move"`
		Dry  bool            `json:"dry"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	change, err := s.view.ChangeMove(r.Context(), me, r.PathValue("id"), r.PathValue("move"), in.Move, in.Dry)
	return writeChange(w, change, err)
}

func (s *server) removeMove(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		Dry bool `json:"dry"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	change, err := s.view.RemoveMove(r.Context(), me, r.PathValue("id"), r.PathValue("move"), in.Dry)
	return writeChange(w, change, err)
}

func (s *server) setCount(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		Units *model.Units `json:"units"`
		Day   model.Date   `json:"day"`
		Clear bool         `json:"clear"`
		Dry   bool         `json:"dry"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	id := r.PathValue("id")
	if in.Clear && in.Units == nil && in.Day == "" {
		change, err := s.view.ClearCount(r.Context(), me, id, in.Dry)
		return writeChange(w, change, err)
	}
	// Units left out, or sent with clear, become a count the view refuses once it has found the holding to be theirs.
	units := model.Units(-1)
	if in.Units != nil && !in.Clear {
		units = *in.Units
	}
	change, err := s.view.SetCount(r.Context(), me, id, units, in.Day, in.Dry)
	return writeChange(w, change, err)
}

func writeChange(w http.ResponseWriter, change model.HoldingChange, err error) error {
	if err != nil {
		return asProblem(err)
	}
	return writeJSON(w, change)
}
