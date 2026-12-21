package web

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

// reach refuses a purchase the person may not see, or that does not exist, as the category change does.
func (s *server) reach(r *http.Request, me model.Person) (string, error) {
	id := r.PathValue("id")
	if id == "" {
		return "", model.ErrNotFound
	}
	seen, err := s.view.Purchase(r.Context(), me, id)
	if err != nil {
		return "", err
	}
	if len(seen.Purchases) == 0 {
		return "", model.ErrNotFound
	}
	return id, nil
}

func (s *server) changeNote(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in model.PurchaseNote
	if err := decode(r, &in); err != nil {
		return err
	}
	note, err := model.CheckNote(in.Note)
	if err != nil {
		return asProblem(err)
	}
	id, err := s.reach(r, me)
	if err != nil {
		return err
	}
	if err := s.store.SetNote(r.Context(), id, note); err != nil {
		return err
	}
	return noContent(w)
}

// changeName gives one purchase a name of its own, for a row that names no merchant to rename: 1 to 30
// characters, or empty for none.
func (s *server) changeName(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in model.PurchaseName
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Name == nil {
		return badField("name")
	}
	name := strings.TrimSpace(*in.Name)
	if name != "" {
		if _, ok := validName(name); !ok {
			return badField("name")
		}
	}
	id, err := s.reach(r, me)
	if err != nil {
		return err
	}
	if err := s.store.SetName(r.Context(), id, name); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) showReceipt(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := s.reach(r, me)
	if err != nil {
		return err
	}
	jpeg, version, err := s.store.Receipt(r.Context(), id)
	if err != nil {
		return err
	}
	tag := `"` + version + `"`
	h := w.Header()
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", tag)
	if match := r.Header.Get("If-None-Match"); match != "" && (match == "*" || strings.Contains(match, tag)) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Type", "image/jpeg")
	_, _ = w.Write(jpeg)
	return nil
}

func (s *server) saveReceipt(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := s.reach(r, me)
	if err != nil {
		return err
	}
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(kind, "image/") {
		return errNotPicture
	}
	sent, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxReceiptBytes))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return errTooLarge
	case err != nil:
		return badField("")
	}
	jpeg, err := redrawReceipt(sent)
	if err != nil {
		return err
	}
	version, err := s.store.SetReceipt(r.Context(), id, jpeg)
	if err != nil {
		return err
	}
	return writeJSON(w, model.PurchaseReceipt{Receipt: view.ReceiptAddress(id, version)})
}

func (s *server) removeReceipt(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := s.reach(r, me)
	if err != nil {
		return err
	}
	if err := s.store.RemoveReceipt(r.Context(), id); err != nil {
		return err
	}
	return noContent(w)
}
