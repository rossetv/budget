package web

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
	"github.com/rossetv/budget/internal/view"
)

const problemTooCostly model.ProblemCode = "too-costly"         // 413
const problemAnotherPerson model.ProblemCode = "another-person" // 409

// seen is the purchase the request names, refused when the person may not see it or it does not exist, as the
// category change does.
func (s *server) seen(r *http.Request, me model.Person) (model.PurchaseList, error) {
	id := s.named(r)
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

// named is the id of the purchase the request names: as it is now, for a page opened while it was pending.
func (s *server) named(r *http.Request) string { return s.store.Followed(r.PathValue("id")) }

// reach is seen for a change that needs only the purchase's id.
func (s *server) reach(r *http.Request, me model.Person) (string, error) {
	list, err := s.seen(r, me)
	if err != nil {
		return "", err
	}
	return list.Purchases[0].ID, nil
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
	var was []string
	if in.Was != nil {
		was = []string{*in.Was}
	}
	err = s.store.SetNote(r.Context(), id, note, was...)
	var stale *model.StaleError
	if errors.As(err, &stale) {
		writeJSONStatus(w, http.StatusConflict, model.NoteChanged{Problem: model.Problem{Code: model.ProblemChanged}, Note: stale.Now})
		return nil
	}
	if err != nil {
		return err
	}
	return noContent(w)
}

// receiptNamed is the purchase and the number of its receipt that the request names. The purchase comes first, so
// that someone who may not see it learns nothing of its receipts.
func (s *server) receiptNamed(r *http.Request, me model.Person) (string, int64, error) {
	id, err := s.reach(r, me)
	if err != nil {
		return "", 0, err
	}
	number, err := strconv.ParseInt(r.PathValue("receipt"), 10, 64)
	if err != nil {
		return "", 0, model.ErrNotFound
	}
	return id, number, nil
}

func (s *server) showReceipt(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, number, err := s.receiptNamed(r, me)
	if err != nil {
		return err
	}
	_, stored, err := s.store.GetReceipt(r.Context(), id, number)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(stored)
	tag := `"` + hex.EncodeToString(sum[:6]) + `"`
	h := w.Header()
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", tag)
	h.Set("X-Content-Type-Options", "nosniff")
	isPDF := receipt.Kind(stored) == receipt.KindPDF
	if isPDF {
		// A PDF can carry script, so it is only ever downloaded, and sandboxed should it be opened.
		h.Set("Content-Type", "application/pdf")
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	} else {
		h.Set("Content-Type", "image/jpeg")
	}
	if isPDF || r.URL.Query().Has("download") {
		all, err := s.store.ListReceipts(r.Context(), id)
		if err != nil {
			return err
		}
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": downloadName(all, number)}))
	}
	if match := r.Header.Get("If-None-Match"); match != "" && (match == "*" || strings.Contains(match, tag)) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	_, _ = w.Write(stored)
	return nil
}

// downloadName is the file name of one of a purchase's receipts, told apart from those before it of the same name.
func downloadName(all []model.StoredReceipt, number int64) string {
	taken := map[string]bool{}
	for _, one := range all {
		base := strings.Map(func(c rune) rune {
			if c == '/' || c == '\\' || unicode.IsControl(c) {
				return '-'
			}
			return c
		}, one.Name)
		ending := ".jpg"
		if one.Kind == receipt.KindPDF {
			ending = ".pdf"
		}
		name := base + ending
		// Some file systems ignore capitals.
		for n := 2; taken[strings.ToLower(name)]; n++ {
			name = base + " " + strconv.Itoa(n) + ending
		}
		if one.ID == number {
			return name
		}
		taken[strings.ToLower(name)] = true
	}
	return ""
}

func (s *server) addReceipt(w http.ResponseWriter, r *http.Request, me model.Person) error {
	// A file waits on a device, where someone else may have signed in since it was picked. Asked first, as the answer
	// for a purchase out of their sight would have the file offered to them.
	if by := r.Header.Get("X-Receipt-Person"); by != "" && by != strconv.FormatInt(me.ID, 10) {
		return problemOf(http.StatusConflict, problemAnotherPerson, "")
	}
	if _, err := s.reach(r, me); err != nil {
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
		stored, err = receipt.RedrawContext(r.Context(), sent)
	}
	if err != nil {
		return receiptProblem(err)
	}
	// A header, as an address is written to a proxy's log. One that cannot be read leaves the name to the store.
	name, err := url.PathUnescape(r.Header.Get("X-Receipt-Name"))
	if err != nil || !utf8.ValidString(name) {
		name = ""
	}
	// An upload can take long enough for the sharing or the membership to change, or the purchase to book.
	id, err := s.reach(r, me)
	if err != nil {
		if errors.Is(err, view.ErrNobody) {
			return model.ErrNotFound
		}
		return err
	}
	added, already, err := s.store.AddReceipt(r.Context(), id,
		model.NewReceipt{Image: stored, Sent: sent, Name: name, By: me.ID, Via: model.ReceiptViaPerson})
	if err != nil {
		return err
	}
	return writeJSON(w, model.PurchaseReceipt{Receipt: s.shown(r, me, id, added), Already: already})
}

// shown is a stored receipt as the purchase lists it. The purchase may have been booked since, under another id,
// and the receipt must still be answered as added.
func (s *server) shown(r *http.Request, me model.Person, id string, kept model.StoredReceipt) model.Receipt {
	if list, err := s.seen(r, me); err == nil {
		for _, one := range list.Purchases[0].Receipts {
			if one.ID == kept.ID {
				return one
			}
		}
	}
	out := model.Receipt{ID: kept.ID, Name: kept.Name, Kind: kept.Kind, Size: kept.Size,
		Address: "/api/purchases/" + url.PathEscape(id) + "/receipts/" + strconv.FormatInt(kept.ID, 10)}
	if !kept.At.IsZero() {
		out.Day = model.DateOf(kept.At.In(model.TimeZone(r.Context())))
	}
	switch {
	case kept.Via == model.ReceiptViaClaude:
		out.By = "Claude"
	case kept.By == me.ID:
		out.By = "you"
	}
	return out
}

func (s *server) removeReceipt(w http.ResponseWriter, r *http.Request, me model.Person) error {
	id, number, err := s.receiptNamed(r, me)
	if err != nil {
		return err
	}
	if err := s.store.DeleteReceipt(r.Context(), id, number); err != nil {
		return err
	}
	return noContent(w)
}

// receiptProblem turns the receipt package's refusals into the answers the API gives; any other error stays.
func receiptProblem(err error) error {
	switch {
	case errors.Is(err, receipt.ErrTooLarge):
		return errTooLarge
	case errors.Is(err, receipt.ErrTooCostly):
		return problemOf(http.StatusRequestEntityTooLarge, problemTooCostly, "")
	case errors.Is(err, receipt.ErrNotPicture), errors.Is(err, receipt.ErrBadPDF):
		return errNotPicture
	}
	return err
}
