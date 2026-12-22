package web

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
)

func noteOnPage(t *testing.T, s *site, who, id string) model.Purchase {
	t.Helper()
	w := s.do(t, "GET", "/api/period?ago=0", who, "")
	if w.Code != http.StatusOK {
		t.Fatalf("period: %d %s", w.Code, w.Body.String())
	}
	var page model.PeriodPage
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	for _, d := range page.Period.Days {
		for _, p := range d.Purchases {
			if p.ID == id {
				return p
			}
		}
	}
	t.Fatalf("purchase %s is not on the page", id)
	return model.Purchase{}
}

func TestANoteIsSavedOnOneLineTrimmedAndLimited(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one")
	path := "/api/purchases/" + ids[0] + "/note"
	put := func(who, body string) *httptest.ResponseRecorder { return s.do(t, "PUT", path, who, body) }

	// A member and the admin both may write.
	if w := put(sam, `{"note":"  milk\nand eggs \r\n "}`); w.Code != http.StatusNoContent {
		t.Fatalf("member: %d %s", w.Code, w.Body.String())
	}
	if got := noteOnPage(t, s, sam, ids[0]).Note; got != "milk and eggs" {
		t.Errorf("the note is %q", got)
	}
	if w := put(alex, `{"note":"from admin"}`); w.Code != http.StatusNoContent {
		t.Fatalf("admin: %d %s", w.Code, w.Body.String())
	}
	if got := noteOnPage(t, s, alex, ids[0]).Note; got != "from admin" {
		t.Errorf("the note is %q", got)
	}

	if w := put(sam, `{"note":"`+strings.Repeat("é", 200)+`"}`); w.Code != http.StatusNoContent {
		t.Errorf("200 characters got %d", w.Code)
	}
	w := put(sam, `{"note":"`+strings.Repeat("é", 201)+`"}`)
	wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
	if problemIn(t, w).Field != "note" {
		t.Errorf("the field is %q", problemIn(t, w).Field)
	}
	wantProblem(t, put(sam, `{}`), http.StatusBadRequest, model.ProblemBadRequest)

	if w := put(sam, `{"note":"  "}`); w.Code != http.StatusNoContent {
		t.Fatalf("clear: %d", w.Code)
	}
	if got := noteOnPage(t, s, sam, ids[0]).Note; got != "" {
		t.Errorf("the note is still %q", got)
	}
}

func TestAReceiptIsKeptAsAJPEGAndServedWithItsVersion(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one")
	path := "/api/purchases/" + ids[0] + "/receipt"
	send := func(who, kind string, body []byte) *httptest.ResponseRecorder {
		r := request(t, "PUT", path, who, "")
		r.Body = readCloser(body)
		r.ContentLength = int64(len(body))
		r.Header.Set("Content-Type", kind)
		return s.serve(r)
	}
	wantProblem(t, s.do(t, "GET", path, sam, ""), http.StatusNotFound, model.ProblemNotFound)

	w := send(sam, "image/png", pngOf(t, image.NewRGBA(image.Rect(0, 0, 40, 30))))
	if w.Code != http.StatusOK {
		t.Fatalf("put: %d %s", w.Code, w.Body.String())
	}
	var saved model.PurchaseReceipt
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(saved.Receipt, path+"?v=") {
		t.Fatalf("the address is %q", saved.Receipt)
	}
	if got := noteOnPage(t, s, alex, ids[0]).Receipt; got != saved.Receipt {
		t.Errorf("the page has %q, not %q", got, saved.Receipt)
	}

	got := s.do(t, "GET", path, alex, "")
	if got.Code != http.StatusOK || got.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("get: %d %s", got.Code, got.Header().Get("Content-Type"))
	}
	if _, err := jpeg.Decode(bytes.NewReader(got.Body.Bytes())); err != nil {
		t.Errorf("not a JPEG: %v", err)
	}
	if got.Header().Get("Cache-Control") != "private, no-cache" {
		t.Errorf("Cache-Control is %q", got.Header().Get("Cache-Control"))
	}
	version, _ := url.Parse(saved.Receipt)
	tag := got.Header().Get("ETag")
	if tag != `"`+version.Query().Get("v")+`"` {
		t.Errorf("the ETag %s is not the address's version", tag)
	}
	r := request(t, "GET", path, sam, "")
	r.Header.Set("If-None-Match", tag)
	if again := s.serve(r); again.Code != http.StatusNotModified || again.Body.Len() != 0 {
		t.Errorf("a matching tag got %d with %d bytes", again.Code, again.Body.Len())
	}

	wantProblem(t, send(sam, "text/plain", []byte("hello")), http.StatusUnsupportedMediaType, model.ProblemNotPicture)
	wantProblem(t, send(sam, "image/png", []byte("not a picture")), http.StatusUnsupportedMediaType, model.ProblemNotPicture)
	wantProblem(t, send(sam, "image/jpeg", bytes.Repeat([]byte{0xff}, receipt.MaxReceiptBytes+1)), http.StatusRequestEntityTooLarge, model.ProblemTooLarge)

	if w := s.do(t, "DELETE", path, sam, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", w.Code)
	}
	wantProblem(t, s.do(t, "GET", path, sam, ""), http.StatusNotFound, model.ProblemNotFound)
	if got := noteOnPage(t, s, sam, ids[0]).Receipt; got != "" {
		t.Errorf("the page still has %q", got)
	}
}

func TestAMemberPastTheLookBackReachesNoNoteReceiptOrExclusion(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one")
	ctx := t.Context()
	l, err := s.store.Ledger(ctx)
	must(t, err)
	var ticks int64
	for _, a := range l.Accounts {
		if a.Hash == "main" {
			ticks = a.Ticks
		}
	}
	must(t, noKeys(s.store.SaveRead(ctx, model.Read{Connection: l.Connections[0].ID, At: noon, Accounts: []model.AccountRead{{
		Account: "main", Ticks: ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 10000},
		Entries: []model.Entry{{Account: "main", Reference: "old", Status: model.StatusBooked, Amount: 700, Currency: "EUR",
			Kind: model.EntryCard, BookingDate: "2026-06-01", Creditor: model.Party{Name: "Kestrel Market"}}},
	}}})))
	l, err = s.store.Ledger(ctx)
	must(t, err)
	var old string
	for _, e := range l.Entries {
		if e.Reference == "old" {
			old = e.ID()
		}
	}
	if old == "" || old == ids[0] {
		t.Fatal("the old purchase was not stored")
	}
	must(t, s.store.SetNote(ctx, old, "secret"))
	if _, err := s.store.SetReceipt(ctx, old, []byte("x")); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/purchases/" + old + "/receipt", ""},
		{"DELETE", "/api/purchases/" + old + "/receipt", ""},
		{"PUT", "/api/purchases/" + old + "/note", `{"note":"mine"}`},
		{"PUT", "/api/purchases/" + old + "/excluded", `{"excluded":true}`},
	} {
		wantProblem(t, s.do(t, c.method, c.path, sam, c.body), http.StatusForbidden, model.ProblemOutOfReach)
	}
	if note, _ := s.store.Attachments(ctx); note[[2]string{"main", entryKey(l, old)}].Note != "secret" {
		t.Error("a refused change was kept")
	}
	if w := s.do(t, "GET", "/api/purchases/"+old+"/receipt", alex, ""); w.Code != http.StatusOK {
		t.Errorf("the admin got %d", w.Code)
	}
}

func entryKey(l model.Ledger, id string) string {
	for _, e := range l.Entries {
		if e.ID() == id {
			return e.Key
		}
	}
	return ""
}

func readCloser(b []byte) *nopCloser { return &nopCloser{bytes.NewReader(b)} }

type nopCloser struct{ *bytes.Reader }

func (nopCloser) Close() error { return nil }

func pngOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAPDFReceiptIsKeptAsSentAndServedOnlyAsADownload(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one")
	path := "/api/purchases/" + ids[0] + "/receipt"
	send := func(kind string, body []byte) *httptest.ResponseRecorder {
		r := request(t, "PUT", path, sam, "")
		r.Body = readCloser(body)
		r.ContentLength = int64(len(body))
		r.Header.Set("Content-Type", kind)
		return s.serve(r)
	}
	pdf := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")

	wantProblem(t, send("application/pdf", []byte("PK\x03\x04word/document.xml")), http.StatusUnsupportedMediaType, model.ProblemNotPicture)
	wantProblem(t, send("application/pdf", []byte("%PDF-1.4\nno end marker")), http.StatusUnsupportedMediaType, model.ProblemNotPicture)
	wantProblem(t, send("application/pdf", append(append([]byte{}, pdf...), make([]byte, receipt.MaxReceiptBytes)...)), http.StatusRequestEntityTooLarge, model.ProblemTooLarge)
	wantProblem(t, s.do(t, "GET", path, sam, ""), http.StatusNotFound, model.ProblemNotFound)

	if w := send("application/pdf", pdf); w.Code != http.StatusOK {
		t.Fatalf("put: %d %s", w.Code, w.Body.String())
	}
	got := s.do(t, "GET", path, sam, "")
	if got.Code != http.StatusOK || !bytes.Equal(got.Body.Bytes(), pdf) {
		t.Fatalf("get: %d with %d bytes, want the PDF as sent", got.Code, got.Body.Len())
	}
	for name, want := range map[string]string{
		"Content-Type":            "application/pdf",
		"Content-Disposition":     `attachment; filename="receipt.pdf"`,
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "sandbox; default-src 'none'",
		"Cache-Control":           "private, no-cache",
	} {
		if got.Header().Get(name) != want {
			t.Errorf("%s is %q, want %q", name, got.Header().Get(name), want)
		}
	}
	if got.Header().Get("ETag") == "" {
		t.Error("no ETag")
	}
	if n := noteOnPage(t, s, sam, ids[0]); !strings.HasPrefix(n.Receipt, path+"?v=") {
		t.Errorf("the page has %q", n.Receipt)
	}
}
