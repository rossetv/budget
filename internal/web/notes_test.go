package web

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"mime"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
	"github.com/rossetv/budget/internal/store"
	"github.com/rossetv/budget/internal/view"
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

func sendReceipt(t *testing.T, s *site, who, id, kind, name string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	r := request(t, "POST", "/api/purchases/"+id+"/receipts", who, "")
	r.Body, r.ContentLength = readCloser(body), int64(len(body))
	r.Header.Set("Content-Type", kind)
	if name != "" {
		r.Header.Set("X-Receipt-Name", name)
	}
	return s.serve(r)
}

func addedReceipt(t *testing.T, w *httptest.ResponseRecorder) model.PurchaseReceipt {
	t.Helper()
	var out model.PurchaseReceipt
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatalf("add: %d %s", w.Code, w.Body.String())
	}
	return out
}

func pdfNumbered(n int) []byte { return fmt.Appendf(nil, "%%PDF-1.4\n%d\n%%%%EOF\n", n) }

func TestAPictureReceiptThatWouldTakeTooMuchMemoryIsRefusedAsSuch(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one")
	// The start of a PNG of 3200 x 3200, 16 bits, four channels, interlaced.
	head := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32([]byte("IHDR"), 3200), 3200)
	head = append(head, 16, 6, 0, 0, 1)
	sent := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), head...)
	sent = binary.BigEndian.AppendUint32(sent, crc32.ChecksumIEEE(head))
	wantProblem(t, sendReceipt(t, s, sam, ids[0], "image/png", "", sent), http.StatusRequestEntityTooLarge, "too-costly")
}

func TestAReceiptIsKeptAsAJPEGAndServedWithItsTag(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one")

	added := addedReceipt(t, sendReceipt(t, s, sam, ids[0], "image/png", "Till%20slip", pngOf(t, image.NewRGBA(image.Rect(0, 0, 40, 30)))))
	path := added.Receipt.Address
	if !strings.HasPrefix(path, "/api/purchases/"+ids[0]+"/receipts/") || added.Already {
		t.Fatalf("added %+v", added)
	}
	if added.Receipt.Name != "Till slip" || added.Receipt.Kind != "photo" || added.Receipt.Size == 0 || added.Receipt.Day == "" {
		t.Errorf("the receipt is %+v", added.Receipt)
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
	tag := got.Header().Get("ETag")
	if tag == "" {
		t.Fatal("no ETag")
	}
	r := request(t, "GET", path, sam, "")
	r.Header.Set("If-None-Match", tag)
	if again := s.serve(r); again.Code != http.StatusNotModified || again.Body.Len() != 0 {
		t.Errorf("a matching tag got %d with %d bytes", again.Code, again.Body.Len())
	}

	wantProblem(t, sendReceipt(t, s, sam, ids[0], "text/plain", "", []byte("hello")), http.StatusUnsupportedMediaType, model.ProblemNotPicture)
	wantProblem(t, sendReceipt(t, s, sam, ids[0], "image/png", "", []byte("not a picture")), http.StatusUnsupportedMediaType, model.ProblemNotPicture)
	wantProblem(t, sendReceipt(t, s, sam, ids[0], "image/jpeg", "", bytes.Repeat([]byte{0xff}, receipt.MaxReceiptBytes+1)), http.StatusRequestEntityTooLarge, model.ProblemTooLarge)

	if w := s.do(t, "DELETE", path, sam, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", w.Code)
	}
	wantProblem(t, s.do(t, "GET", path, sam, ""), http.StatusNotFound, model.ProblemNotFound)
	wantProblem(t, s.do(t, "DELETE", path, sam, ""), http.StatusNotFound, model.ProblemNotFound)
	if got := noteOnPage(t, s, sam, ids[0]).Receipts; len(got) != 0 {
		t.Errorf("the page still has %+v", got)
	}
}

func TestAReceiptIsNotReachedThroughAnotherPurchase(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one", "two")
	added := addedReceipt(t, sendReceipt(t, s, sam, ids[0], "application/pdf", "", pdfNumbered(1)))
	number := "/receipts/" + strconv.FormatInt(added.Receipt.ID, 10)

	for _, method := range []string{"GET", "DELETE"} {
		unknown := s.do(t, method, "/api/purchases/no-such-purchase"+number, alex, "")
		wantProblem(t, unknown, http.StatusNotFound, model.ProblemNotFound)
		for _, path := range []string{ids[1] + number, ids[0] + "/receipts/first"} {
			if w := s.do(t, method, "/api/purchases/"+path, alex, ""); w.Code != unknown.Code || w.Body.String() != unknown.Body.String() {
				t.Errorf("%s %s: %d %s", method, path, w.Code, w.Body)
			}
		}
	}
	if w := s.do(t, "GET", added.Receipt.Address, alex, ""); w.Code != http.StatusOK {
		t.Errorf("its own purchase gets %d", w.Code)
	}
}

func TestAReceiptSentAgainIsKeptOnceAndAnEleventhIsRefused(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one")
	send := func(n int) *httptest.ResponseRecorder {
		return sendReceipt(t, s, sam, ids[0], "application/pdf", "", pdfNumbered(n))
	}
	first := addedReceipt(t, send(0))
	if again := addedReceipt(t, send(0)); !again.Already || again.Receipt != first.Receipt {
		t.Errorf("sent again: %+v, first %+v", again, first)
	}
	for n := 1; n < model.MaxReceipts; n++ {
		addedReceipt(t, send(n))
	}
	wantProblem(t, send(model.MaxReceipts), http.StatusConflict, model.ProblemReceiptsFull)
	if again := addedReceipt(t, send(0)); !again.Already {
		t.Errorf("sent again when full: %+v", again)
	}
	got := noteOnPage(t, s, sam, ids[0]).Receipts
	if len(got) != model.MaxReceipts || got[0] != first.Receipt {
		t.Errorf("the page has %d receipts: %+v", len(got), got)
	}
}

func TestAReceiptPickedUnderAnotherPersonIsNotAdded(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one")
	send := func(who, person, id string) *httptest.ResponseRecorder {
		r := request(t, "POST", "/api/purchases/"+id+"/receipts", who, "")
		r.Body, r.ContentLength = readCloser(pdfNumbered(1)), int64(len(pdfNumbered(1)))
		r.Header.Set("Content-Type", "application/pdf")
		r.Header.Set("X-Receipt-Person", person)
		return s.serve(r)
	}
	me := func(who string) string {
		var page model.PeriodPage
		if err := json.Unmarshal(s.serve(request(t, "GET", "/api/period?ago=0", who, "")).Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(page.Me, 10)
	}
	// Told from a purchase that is not there, which would offer the file to whoever is asking.
	wantProblem(t, send(sam, me(sam)+"0", "nothing"), http.StatusConflict, "another-person")
	wantProblem(t, send(sam, me(sam)+"0", ids[0]), http.StatusConflict, "another-person")
	if got := noteOnPage(t, s, sam, ids[0]).Receipts; len(got) != 0 {
		t.Errorf("another person's file was added: %+v", got)
	}
	addedReceipt(t, send(sam, me(sam), ids[0]))
}

func TestADownloadIsNamedAfterItsReceiptAndToldApart(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one")
	photo := pngOf(t, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	cases := []struct {
		header, kind string
		body         []byte
		name, file   string
	}{
		{"Slip%2F1", "application/pdf", pdfNumbered(1), "Slip/1", "Slip-1.pdf"},
		{"slip%2F1", "application/pdf", pdfNumbered(2), "slip/1", "slip-1 2.pdf"},
		{"Slip%5C1", "application/pdf", pdfNumbered(3), "Slip\\1", "Slip-1 3.pdf"},
		{"Slip%2F1", "image/png", photo, "Slip/1", "Slip-1.jpg"},
		{"Caf%C3%A9%20%22%D1%87%D0%B5%D0%BA%22", "application/pdf", pdfNumbered(4), `Café "чек"`, `Café "чек".pdf`},
		{"", "application/pdf", pdfNumbered(5), "Receipt", "Receipt.pdf"},
		{"%zz", "application/pdf", pdfNumbered(6), "Receipt", "Receipt 2.pdf"},
		{"%FF", "application/pdf", pdfNumbered(7), "Receipt", "Receipt 3.pdf"},
	}
	var added []model.Receipt
	for _, c := range cases {
		got := addedReceipt(t, sendReceipt(t, s, sam, ids[0], c.kind, c.header, c.body)).Receipt
		if got.Name != c.name {
			t.Errorf("header %q is kept as %q, want %q", c.header, got.Name, c.name)
		}
		added = append(added, got)
	}
	fileOf := func(path string) string {
		w := s.do(t, "GET", path, sam, "")
		if w.Header().Get("Content-Disposition") == "" {
			return ""
		}
		how, params, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
		if err != nil || how != "attachment" {
			t.Fatalf("%q: %v", w.Header().Get("Content-Disposition"), err)
		}
		return params["filename"]
	}
	for i, c := range cases {
		if got := fileOf(added[i].Address + "?download"); got != c.file {
			t.Errorf("%q downloads as %q, want %q", c.name, got, c.file)
		}
	}
	if got := fileOf(added[3].Address); got != "" {
		t.Errorf("a photo shown is given the file name %q", got)
	}
}

func TestAReceiptSaysWhoAddedItToEachViewer(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one")
	if got := addedReceipt(t, sendReceipt(t, s, sam, ids[0], "application/pdf", "", pdfNumbered(1))).Receipt.By; got != "you" {
		t.Errorf("the sender is told %q", got)
	}
	p, err := s.store.PersonByEmail(t.Context(), sam)
	must(t, err)
	for who, want := range map[string]string{sam: "you", alex: p.Name} {
		if got := noteOnPage(t, s, who, ids[0]).Receipts; len(got) != 1 || got[0].By != want {
			t.Errorf("%s sees %+v, want it by %q", who, got, want)
		}
	}
}

func TestAPurchaseWithSeveralReceiptsIsOnceInListsAndTotals(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one", "two")
	read := func() (model.PeriodPage, model.SearchResult) {
		var page model.PeriodPage
		var list model.SearchResult
		for path, v := range map[string]any{"/api/period?ago=0": &page, "/api/search": &list} {
			w := s.do(t, "GET", path, sam, "")
			if w.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", path, w.Code, w.Body)
			}
			must(t, json.Unmarshal(w.Body.Bytes(), v))
		}
		for _, d := range page.Period.Days {
			for i := range d.Purchases {
				d.Purchases[i].Receipts = nil
			}
		}
		for i := range list.Rows {
			list.Rows[i].Receipts = nil
		}
		return page, list
	}
	page, list := read()
	if len(list.Rows) != 2 {
		t.Fatalf("%d purchases listed", len(list.Rows))
	}
	for n := range 3 {
		addedReceipt(t, sendReceipt(t, s, sam, ids[0], "application/pdf", "", pdfNumbered(n)))
	}
	if after, afterList := read(); !reflect.DeepEqual(after, page) || !reflect.DeepEqual(afterList, list) {
		t.Errorf("receipts changed more than the receipts: %+v %+v", after.Period, afterList)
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
	kept, _, err := s.store.AddReceipt(ctx, old, model.NewReceipt{Image: []byte("x")})
	must(t, err)
	its := "/api/purchases/" + old + "/receipts/" + strconv.FormatInt(kept.ID, 10)

	for _, c := range []struct{ method, path, body string }{
		{"GET", its, ""},
		{"POST", "/api/purchases/" + old + "/receipts", "picture"},
		{"DELETE", its, ""},
		{"PUT", "/api/purchases/" + old + "/note", `{"note":"mine"}`},
		{"PUT", "/api/purchases/" + old + "/excluded", `{"excluded":true}`},
	} {
		wantProblem(t, s.do(t, c.method, c.path, sam, c.body), http.StatusForbidden, model.ProblemOutOfReach)
	}
	if note, _ := s.store.Attachments(ctx); note[[2]string{"main", entryKey(l, old)}].Note != "secret" {
		t.Error("a refused change was kept")
	}
	if w := s.do(t, "GET", its, alex, ""); w.Code != http.StatusOK {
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
	send := func(kind string, body []byte) *httptest.ResponseRecorder {
		return sendReceipt(t, s, sam, ids[0], kind, "", body)
	}
	pdf := []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")

	wantProblem(t, send("application/pdf", []byte("PK\x03\x04word/document.xml")), http.StatusUnsupportedMediaType, model.ProblemNotPicture)
	wantProblem(t, send("application/pdf", []byte("%PDF-1.4\nno end marker")), http.StatusUnsupportedMediaType, model.ProblemNotPicture)
	wantProblem(t, send("application/pdf", append(append([]byte{}, pdf...), make([]byte, receipt.MaxReceiptBytes)...)), http.StatusRequestEntityTooLarge, model.ProblemTooLarge)
	if got := noteOnPage(t, s, sam, ids[0]).Receipts; len(got) != 0 {
		t.Errorf("a refused file was kept: %+v", got)
	}

	path := addedReceipt(t, send("application/pdf", pdf)).Receipt.Address
	got := s.do(t, "GET", path, sam, "")
	if got.Code != http.StatusOK || !bytes.Equal(got.Body.Bytes(), pdf) {
		t.Fatalf("get: %d with %d bytes, want the PDF as sent", got.Code, got.Body.Len())
	}
	for name, want := range map[string]string{
		"Content-Type":            "application/pdf",
		"Content-Disposition":     "attachment; filename=Receipt.pdf",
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
	if n := noteOnPage(t, s, sam, ids[0]); len(n.Receipts) != 1 || n.Receipts[0].Address != path {
		t.Errorf("the page has %+v", n.Receipts)
	}
}

// slowBody changes something while the upload is still on its way.
type slowBody struct {
	meanwhile func()
	rest      *bytes.Reader
}

func (b *slowBody) Read(p []byte) (int, error) {
	if b.meanwhile != nil {
		b.meanwhile()
		b.meanwhile = nil
	}
	return b.rest.Read(p)
}

func (*slowBody) Close() error { return nil }

func TestAReceiptIsNotAddedWhenSightEndsWhileItArrives(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		end func(t *testing.T, s *site)
		// gone says the sender is no longer a member; else they are answered as for a purchase that is not there.
		gone bool
	}{
		"the account is no longer shared": {end: func(t *testing.T, s *site) {
			must(t, s.store.SetViewers(t.Context(), s.alex, "own", nil))
		}},
		"the member is removed": {gone: true, end: func(t *testing.T, s *site) {
			must(t, s.store.RemovePerson(t.Context(), s.sam.ID))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, _, recent, _ := privateSite(t)
			r := request(t, "POST", "/api/purchases/"+recent+"/receipts", sam, "")
			r.Body = &slowBody{meanwhile: func() { c.end(t, s) }, rest: bytes.NewReader(pdfNumbered(1))}
			r.ContentLength = -1
			r.Header.Set("Content-Type", "application/pdf")
			w := s.serve(r)

			if c.gone {
				wantProblem(t, w, http.StatusNotFound, model.ProblemNotFound)
			} else if unknown := s.do(t, "GET", "/api/purchases/nothing", sam, ""); w.Code != unknown.Code || w.Body.String() != unknown.Body.String() {
				t.Errorf("got %d %s, an unknown purchase gets %d %s", w.Code, w.Body, unknown.Code, unknown.Body)
			}
			kept, err := s.store.ListReceipts(t.Context(), recent)
			must(t, err)
			if len(kept) != 0 {
				t.Errorf("kept %+v", kept)
			}
		})
	}
}

// bookedAway stops finding a purchase once it holds a receipt, as when a pending one is booked right after.
type bookedAway struct {
	model.View
	store *store.Store
}

func (v *bookedAway) Purchase(ctx context.Context, p model.Person, id string) (model.PurchaseList, error) {
	if kept, err := v.store.ListReceipts(ctx, id); err != nil || len(kept) > 0 {
		return model.PurchaseList{}, model.ErrNotFound
	}
	return v.View.Purchase(ctx, p, id)
}

func TestAReceiptThatWasAddedIsAnsweredEvenWhenItsPurchaseHasGone(t *testing.T) {
	t.Parallel()
	v := &bookedAway{}
	s, ids := withEntries(t, []model.Entry{{Account: "main", Reference: "one", Status: model.StatusBooked, Amount: 500,
		Currency: "EUR", Kind: model.EntryCard, BookingDate: "2027-03-01", Creditor: model.Party{Name: "Kestrel Market"}}}, v)
	v.View, v.store = view.New(s.store, func() time.Time { return noon }), s.store

	got := addedReceipt(t, sendReceipt(t, s, sam, ids[0], "application/pdf", "Slip", pdfNumbered(1)))
	if got.Already || got.Receipt.Name != "Slip" || got.Receipt.Kind != "pdf" || got.Receipt.By != "you" ||
		got.Receipt.Day == "" || !strings.HasPrefix(got.Receipt.Address, "/api/purchases/"+ids[0]+"/receipts/") {
		t.Errorf("answered %+v", got)
	}
}
