package web

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
	"github.com/rossetv/budget/internal/view"
)

// seen is the purchase the request names, refused when the person may not see it or it does not exist, as the
// category change does.
func (s *server) seen(r *http.Request, me model.Person) (model.PurchaseList, error) {
	id := r.PathValue("id")
	if id == "" {
		return model.PurchaseList{}, model.ErrNotFound
	}
	list, err := s.view.Purchase(r.Context(), me, id)
	if err != nil {
		return model.PurchaseList{}, err
	}
	if len(list.Purchases) == 0 {
		return model.PurchaseList{}, model.ErrNotFound
	}
	return list, nil
}

// reach is seen for a change that needs only the purchase's id.
func (s *server) reach(r *http.Request, me model.Person) (string, error) {
	if _, err := s.seen(r, me); err != nil {
		return "", err
	}
	return r.PathValue("id"), nil
}

func (s *server) seePurchase(w http.ResponseWriter, r *http.Request, me model.Person) error {
	list, err := s.seen(r, me)
	if err != nil {
		return err
	}
	return writeJSON(w, list)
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

func (s *server) showReceipt(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := s.reach(r, me)
	if err != nil {
		return err
	}
	stored, version, err := s.store.Receipt(r.Context(), id)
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
	h.Set("X-Content-Type-Options", "nosniff")
	if receipt.Kind(stored) == receipt.KindPDF {
		// A PDF can carry script, so it is only ever downloaded, and sandboxed should it be opened.
		h.Set("Content-Type", "application/pdf")
		h.Set("Content-Disposition", `attachment; filename="receipt.pdf"`)
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	} else {
		h.Set("Content-Type", "image/jpeg")
	}
	_, _ = w.Write(stored)
	return nil
}

func (s *server) saveReceipt(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, err := s.reach(r, me)
	if err != nil {
		return err
	}
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	isPDF := kind == "application/pdf"
	if err != nil || (!isPDF && !strings.HasPrefix(kind, "image/")) {
		return errNotPicture
	}
	sent, err := io.ReadAll(http.MaxBytesReader(w, r.Body, receipt.MaxReceiptBytes))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return errTooLarge
	case err != nil:
		return badField("")
	}
	stored := sent
	if isPDF {
		err = receipt.CheckPDF(sent)
	} else {
		stored, err = receipt.Redraw(sent)
	}
	if err != nil {
		return receiptProblem(err)
	}
	version, err := s.store.SetReceipt(r.Context(), id, stored)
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

// receiptProblem turns the receipt package's refusals into the answers the API gives; any other error stays.
func receiptProblem(err error) error {
	switch {
	case errors.Is(err, receipt.ErrTooLarge):
		return errTooLarge
	case errors.Is(err, receipt.ErrNotPicture), errors.Is(err, receipt.ErrBadPDF):
		return errNotPicture
	}
	return err
}
