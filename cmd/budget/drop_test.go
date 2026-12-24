package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/devaccess"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
	"github.com/rossetv/budget/internal/store"
)

const sam = "sam@example.com"

// shopping is the running app with a counted account that Alex, the admin, and Sam both see. It has one purchase
// of this week and one of a hundred days ago.
type shopping struct {
	*app
	t           *testing.T
	sign        *devaccess.Access
	samID       int64
	recent, old string
	tokens      []string // of every link made, none of which may be logged
}

func newShopping(t *testing.T) *shopping {
	t.Helper()
	s := &shopping{t: t, sign: signIn(t)}
	dir := t.TempDir()
	withStore(t, dir, func(ctx context.Context, st *store.Store) error {
		if _, err := st.Claim(ctx, alex); err != nil {
			return err
		}
		member, err := st.AddPerson(ctx, model.NewPerson{Name: "Sam", Email: sam, LookBack: model.LookBackEverything})
		if err != nil {
			return err
		}
		s.samID = member.ID
		main := model.Account{Hash: "main", UID: "uid-main", Holder: "Alex Example", Name: "Main", Kind: model.AccountCurrent,
			IBAN: "IE29AIBK93115212345678", Currency: "EUR", State: model.AccountOpen}
		id, err := st.SaveApproval(ctx, 0, model.BankID{Country: "IE", Name: "Example Bank"},
			model.Session{ID: "approval", ValidUntil: time.Now().AddDate(0, 3, 0), Accounts: []model.Account{main}})
		if err != nil {
			return err
		}
		if err := st.Count(ctx, model.CountChoice{Accounts: []string{"main"}, Confirmed: []string{"main"}}, func(model.Ledger) model.Kept { return model.Kept{} }); err != nil {
			return err
		}
		l, err := st.Ledger(ctx)
		if err != nil {
			return err
		}
		bought := func(shop string, daysAgo int) model.Entry {
			return model.Entry{Account: "main", Reference: shop, Status: model.StatusBooked, Amount: 1999, Currency: "EUR", Kind: model.EntryCard,
				BookingDate: model.DateOf(time.Now().UTC().AddDate(0, 0, -daysAgo)), Creditor: model.Party{Name: shop}, Card: model.Card{Last4: "1111", Network: "visa"}}
		}
		if err := noKeys(st.SaveRead(ctx, model.Read{Connection: id, At: time.Now(), Accounts: []model.AccountRead{{
			Account: "main", Ticks: l.Accounts[0].Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 5000},
			Entries: []model.Entry{bought("Corner Grocer", 1), bought("Winter Market", 100)},
		}}})); err != nil {
			return err
		}
		if l, err = st.Ledger(ctx); err != nil {
			return err
		}
		for _, e := range l.Entries {
			if e.Creditor.Name == "Corner Grocer" {
				s.recent = e.ID()
			} else {
				s.old = e.ID()
			}
		}
		return st.UpdateInstallation(ctx, func(i *model.Installation) { i.SetUp, i.TrackingAsked = true, true })
	})
	s.app = startApp(t, dir)
	return s
}

func (s *shopping) proof(email string, part access.Part) string {
	s.t.Helper()
	p, err := s.sign.Proof(email, part)
	if err != nil {
		s.t.Fatal(err)
	}
	return p
}

type linkAnswer struct {
	HasReceipt   bool   `json:"has_receipt"`
	ReceiptKind  string `json:"receipt_kind"`
	URL          string `json:"url"`
	ExpiresAt    string `json:"expires_at"`
	Instructions string `json:"instructions"`
}

// link asks for one as this person's Claude, and gives it at the address the test serves.
func (s *shopping) link(email, purchase string) (string, linkAnswer) {
	s.t.Helper()
	_, body := send(s.t, "POST", s.site+"/mcp", s.proof(email, access.MCP),
		fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_receipt_link","arguments":{"purchase_id":%q}}}`, purchase))
	var got struct {
		Result struct {
			IsError           bool
			StructuredContent linkAnswer
		}
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil || got.Result.IsError {
		s.t.Fatalf("no link: %v %s", err, body)
	}
	token, ok := strings.CutPrefix(got.Result.StructuredContent.URL, "https://budget.example.test/drop#")
	if !ok || !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(token) {
		s.t.Fatalf("the link is %q", got.Result.StructuredContent.URL)
	}
	s.tokens = append(s.tokens, token)
	return s.site + "/drop#" + token, got.Result.StructuredContent
}

type dropped struct {
	status int
	header http.Header
	body   string
	// What a 200 holds.
	PurchaseID string `json:"purchase_id"`
	Replaced   bool   `json:"replaced"`
	Kind       string `json:"kind"`
	// What anything else holds.
	Error string `json:"error"`
}

// post sends a file as a program that takes a link does: what follows # goes in the header.
func post(t *testing.T, address string, file []byte, contentType string) dropped {
	t.Helper()
	address, token, _ := strings.Cut(address, "#")
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("X-Upload-Token", token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	d := dropped{status: resp.StatusCode, header: resp.Header, body: string(body)}
	if err := json.Unmarshal(body, &d); err != nil {
		t.Fatalf("the answer %d is %q", d.status, body)
	}
	if h := resp.Header; h.Get("Cache-Control") != "no-store" || h.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("the answer %d has the headers %v", d.status, h)
	}
	return d
}

func (s *shopping) want(address string, file []byte, contentType string, status int, says string) dropped {
	s.t.Helper()
	d := post(s.t, address, file, contentType)
	if d.status != status || !strings.Contains(d.Error, says) || (status != http.StatusOK) != (d.Error != "") {
		s.t.Errorf("got %d %s, want %d saying %q", d.status, d.body, status, says)
	}
	return d
}

// stored is the receipt as the page is given it, empty while there is none.
func (s *shopping) stored(purchase string) string {
	s.t.Helper()
	status, body := send(s.t, "GET", s.site+"/api/purchases/"+purchase+"/receipt", s.proof(alex, access.Site), "")
	if status != http.StatusOK {
		return ""
	}
	return body
}

func (s *shopping) asAdmin(method, path, body string) {
	s.t.Helper()
	if status, said := send(s.t, method, s.site+path, s.proof(alex, access.Site), body); status != http.StatusNoContent {
		s.t.Fatalf("%s %s gave %d %s", method, path, status, said)
	}
}

const (
	newLink  = "create_receipt_link"
	sameLink = "the same link"
	pdfFile  = "%PDF-1.4\na receipt\n%%EOF\n"
)

func photoOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestAReceiptGoesOverALinkToItsPurchaseOnceAndTheLogHoldsNoLink(t *testing.T) {
	s := newShopping(t)
	first, made := s.link(sam, s.recent)
	if ends, err := time.Parse(time.RFC3339, made.ExpiresAt); err != nil || time.Until(ends) > 15*time.Minute || time.Until(ends) < 14*time.Minute {
		t.Errorf("it expires at %q", made.ExpiresAt)
	}
	if made.HasReceipt || !strings.Contains(made.Instructions, "-H 'X-Upload-Token: "+s.tokens[0]+"' --data-binary @FILE 'https://budget.example.test/drop' ") || !strings.Contains(made.Instructions, "add budget.example.test under") {
		t.Errorf("made: %+v", made)
	}
	if got := s.want(first, []byte(pdfFile), "", http.StatusOK, ""); got.body != fmt.Sprintf(`{"purchase_id":%q,"replaced":false,"kind":"pdf"}`+"\n", s.recent) {
		t.Errorf("the answer is %s", got.body)
	}
	if got := s.stored(s.recent); got != pdfFile {
		t.Errorf("the purchase has the receipt %q", got)
	}
	again := s.want(first, photoOf(t, 20, 20), "", http.StatusNotFound, newLink)
	unknown := s.want(s.site+"/drop#"+strings.Repeat("A", 43), []byte(pdfFile), "", http.StatusNotFound, newLink)
	if again.body != unknown.body {
		t.Errorf("a used link says %s, an unknown one %s", again.body, unknown.body)
	}

	second, made := s.link(alex, s.recent)
	if !made.HasReceipt || made.ReceiptKind != "pdf" || !strings.HasPrefix(made.Instructions, "This purchase already has a receipt") {
		t.Errorf("a link for a purchase with a receipt: %+v", made)
	}
	// What curl and a mail program may say of the file counts for nothing.
	if got := s.want(second, photoOf(t, 2000, 1000), "application/x-www-form-urlencoded", http.StatusOK, ""); !got.Replaced || got.Kind != "photo" {
		t.Errorf("replacing: %s", got.body)
	}
	if size, err := jpeg.DecodeConfig(strings.NewReader(s.stored(s.recent))); err != nil || size.Width != 1600 {
		t.Errorf("the photo was not redrawn: %+v %v", size, err)
	}

	misspelt := s.tokens[0]
	for _, path := range []string{"/Drop/", "/drop%2F", "//drop/", "/x/drop/", "/api/drop/", "/drop%23", "/Drop%23", "/drop?"} {
		_, _ = send(t, "POST", s.site+path+misspelt, "", "")
	}
	for _, path := range []string{"/Drop#", "/#", "/api/profile#", "/mcp#", "/connect/start#"} {
		address, _, _ := strings.Cut(path, "#")
		s.raw("POST " + address + " HTTP/1.1\r\nHost: x\r\nX-Upload-Token: " + misspelt + "\r\nContent-Length: 0\r\n\r\n")
		s.raw("POST " + address + " HTTP/1.1\r\nHost: x\r\nX-Upload-Token: " + misspelt + "\x01\r\nX Upload Token " + misspelt + "\r\n\r\n")
	}
	log := s.log.String()
	if !strings.Contains(log, `msg="receipt link" method=POST status=200`) || !strings.Contains(log, "path=/drop/{token}") {
		t.Errorf("the uploads are not in the log:\n%s", log)
	}
	for _, token := range s.tokens {
		if strings.Contains(log, token) {
			t.Errorf("the log holds a link:\n%s", log)
		}
	}
}

func TestARefusedFileLeavesTheLinkForTheRightOne(t *testing.T) {
	s := newShopping(t)
	address, _ := s.link(sam, s.recent)
	form := "--x\r\nContent-Disposition: form-data; name=\"file\"; filename=\"r.pdf\"\r\n\r\n" + pdfFile + "\r\n--x--\r\n"
	s.want(address, []byte("GIF89a, say"), "image/jpeg", http.StatusUnsupportedMediaType, sameLink)
	s.want(address, []byte(form), "multipart/form-data; boundary=x", http.StatusUnsupportedMediaType, "inside a form")
	s.want(address, []byte("%PDF-1.4 cut sh"), "", http.StatusUnsupportedMediaType, sameLink)
	s.want(address, bytes.Repeat([]byte("%PDF-"), receipt.MaxReceiptBytes/5+1), "", http.StatusRequestEntityTooLarge, "at most 3 MiB")
	if got := s.stored(s.recent); got != "" {
		t.Errorf("a refused file was kept: %q", got)
	}
	s.want(address, []byte(pdfFile), "", http.StatusOK, "")

	address, _ = s.link(sam, s.recent)
	for try := range 5 {
		says := sameLink
		if try == 4 {
			says = newLink
		}
		s.want(address, nil, "", http.StatusBadRequest, says)
	}
	s.want(address, photoOf(t, 20, 20), "", http.StatusNotFound, newLink)
	if got := s.stored(s.recent); got != pdfFile {
		t.Error("a spent link replaced the receipt")
	}
}

func TestOfManyUploadsAtOnceOverOneLinkOneIsAttached(t *testing.T) {
	s := newShopping(t)
	address, _ := s.link(sam, s.recent)
	file := photoOf(t, 1500, 1500)
	var wait sync.WaitGroup
	answers := make([]dropped, 6)
	for i := range answers {
		wait.Go(func() { answers[i] = post(t, address, file, "") })
	}
	wait.Wait()
	attached := 0
	for _, d := range answers {
		switch d.status {
		case http.StatusOK:
			attached++
		case http.StatusNotFound:
		case http.StatusTooManyRequests:
			if d.header.Get("Retry-After") == "" {
				t.Error("a 429 does not say how long to wait")
			}
		default:
			t.Errorf("got %d %s", d.status, d.body)
		}
	}
	if attached != 1 {
		t.Errorf("%d uploads were attached", attached)
	}
}

const newerThere = "The purchase got another receipt since this link was made, so nothing was replaced. Skip this one and report it."

// putReceipt adds one on the page, as this person.
func (s *shopping) putReceipt(email, purchase, file string) {
	s.t.Helper()
	req, err := http.NewRequestWithContext(s.t.Context(), http.MethodPut, s.site+"/api/purchases/"+purchase+"/receipt", strings.NewReader(file))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set(access.Header, s.proof(email, access.Site))
	req.Header.Set("Content-Type", "application/pdf")
	resp, err := client.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		s.t.Fatalf("the page's receipt was answered %d", resp.StatusCode)
	}
}

func TestALinkNeverReplacesAReceiptItsMakerWasNotToldOf(t *testing.T) {
	s := newShopping(t)
	pdf := func(name string) string { return "%PDF-1.4\n" + name + "\n%%EOF\n" }
	blank, _ := s.link(sam, s.recent)
	s.putReceipt(alex, s.recent, pdf("by hand"))
	s.want(blank, []byte(pdf("late")), "", http.StatusConflict, newerThere)
	if got := s.stored(s.recent); got != pdf("by hand") {
		t.Errorf("the purchase has %q", got)
	}
	s.want(blank, []byte(pdf("late")), "", http.StatusNotFound, newLink)

	told, made := s.link(sam, s.recent)
	s.putReceipt(alex, s.recent, pdf("by hand, again"))
	if s.want(told, []byte(pdf("late")), "", http.StatusConflict, newerThere); !made.HasReceipt || s.stored(s.recent) != pdf("by hand, again") {
		t.Errorf("told of a receipt %v, the purchase has %q", made.HasReceipt, s.stored(s.recent))
	}
	told, _ = s.link(sam, s.recent)
	if got := s.want(told, []byte(pdf("wanted")), "", http.StatusOK, ""); !got.Replaced {
		t.Errorf("the one it was told of: %s", got.body)
	}
}

func TestOfTwoLinksForOnePurchaseUsedAtOnceTheSecondReplacesNothing(t *testing.T) {
	s := newShopping(t)
	for round := range 20 {
		var links [2]string
		links[0], _ = s.link(alex, s.recent)
		links[1], _ = s.link(sam, s.recent)
		files := [2]string{fmt.Sprintf("%%PDF-1.4\nalex %d\n%%%%EOF\n", round), fmt.Sprintf("%%PDF-1.4\nsam %d\n%%%%EOF\n", round)}
		var answers [2]dropped
		var wait sync.WaitGroup
		for i := range links {
			wait.Go(func() { answers[i] = post(t, links[i], []byte(files[i]), "") })
		}
		wait.Wait()
		won := 0
		if answers[1].status == http.StatusOK {
			won = 1
		}
		if answers[won].status != http.StatusOK || answers[won].Replaced || answers[1-won].status != http.StatusConflict || s.stored(s.recent) != files[won] {
			t.Fatalf("round %d: %d %s and %d %s", round, answers[0].status, answers[0].body, answers[1].status, answers[1].body)
		}
		if status, _ := send(t, "DELETE", s.site+"/api/purchases/"+s.recent+"/receipt", s.proof(alex, access.Site), ""); status != http.StatusNoContent {
			t.Fatalf("removing it gave %d", status)
		}
	}
}

func TestALinkDiesWithItsMakersSightOfThePurchase(t *testing.T) {
	s := newShopping(t)
	outOfSight, _ := s.link(sam, s.old)
	stillSeen, _ := s.link(sam, s.recent)
	s.asAdmin("PATCH", fmt.Sprintf("/api/people/%d", s.samID), `{"lookBack":"1m"}`)
	unknown := s.want(s.site+"/drop#"+strings.Repeat("A", 43), []byte(pdfFile), "", http.StatusNotFound, newLink)
	if got := s.want(outOfSight, []byte(pdfFile), "", http.StatusNotFound, newLink); got.body != unknown.body {
		t.Errorf("past the look-back it says %s", got.body)
	}
	if got := s.stored(s.old); got != "" {
		t.Error("a purchase out of sight was given a receipt")
	}
	s.want(stillSeen, []byte(pdfFile), "", http.StatusOK, "")

	removed, _ := s.link(sam, s.recent)
	s.asAdmin("DELETE", fmt.Sprintf("/api/people/%d", s.samID), "")
	if got := s.want(removed, photoOf(t, 20, 20), "", http.StatusNotFound, newLink); got.body != unknown.body {
		t.Errorf("once its maker is removed it says %s", got.body)
	}
	if got := s.stored(s.recent); got != pdfFile {
		t.Error("the link of somebody removed replaced the receipt")
	}
}

// raw sends these bytes as they are and gives the status and headers, or 0 when no answer comes in time.
func (s *shopping) raw(request string) (status int, header http.Header) {
	s.t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(s.site, "http://"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(conn, request); err != nil {
		s.t.Fatal(err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return 0, nil
	}
	_ = resp.Body.Close()
	return resp.StatusCode, resp.Header
}

func TestAnUnknownLinkIsAnsweredWithoutItsBody(t *testing.T) {
	s := newShopping(t)
	for _, c := range []struct {
		method, body string
		status       int
	}{
		{"POST", "Content-Length: 1000\r\n\r\n", http.StatusNotFound},
		{"POST", "Content-Length: 1000\r\n\r\nsome of it", http.StatusNotFound},
		{"POST", "Transfer-Encoding: chunked\r\n\r\n", http.StatusNotFound},
		{"POST", "Expect: 100-continue\r\nContent-Length: 1000\r\n\r\n", http.StatusNotFound},
		{"PUT", "Content-Length: 1000\r\n\r\n", http.StatusMethodNotAllowed},
	} {
		if got, _ := s.raw(c.method + " /drop HTTP/1.1\r\nX-Upload-Token: " + strings.Repeat("A", 43) + "\r\nHost: budget.example.test\r\n" + c.body); got != c.status {
			t.Errorf("%s %q gave %d", c.method, c.body, got)
		}
	}
}

func TestATokenHeaderThatIsMissingDoubledOrMalformedIsAnUnknownLink(t *testing.T) {
	s := newShopping(t)
	link, _ := s.link(sam, s.recent)
	address, token, _ := strings.Cut(link, "#")
	unknown := s.want(address+"#"+strings.Repeat("A", 43), []byte(pdfFile), "", http.StatusNotFound, newLink)
	alone := s.want(address, []byte(pdfFile), "", http.StatusNotFound, newLink)
	if alone.body != unknown.body {
		t.Errorf("the address alone says %s, an unknown link %s", alone.body, unknown.body)
	}
	one := "X-Upload-Token: " + token + "\r\n"
	for name, c := range map[string]struct{ path, headers string }{
		"missing":             {"/drop", ""},
		"empty":               {"/drop", "X-Upload-Token:\r\n"},
		"doubled":             {"/drop", one + one},
		"beside another":      {"/drop", one + "X-Upload-Token: " + strings.Repeat("A", 43) + "\r\n"},
		"doubled in one line": {"/drop", "X-Upload-Token: " + token + ", " + token + "\r\n"},
		"with more":           {"/drop", "X-Upload-Token: " + token + "=\r\n"},
		"after the address":   {"/drop?" + token, ""},
		"another path":        {"/drop/", one},
		"yet another path":    {"/dropx", one},
	} {
		status, header := s.raw("POST " + c.path + " HTTP/1.1\r\nHost: x\r\n" + c.headers + "Content-Length: 1000\r\n\r\n")
		if status != http.StatusNotFound || header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s gave %d %v", name, status, header)
		}
	}
	s.want(link, []byte(pdfFile), "", http.StatusOK, "")
}

func TestATokenInTheAddressIsAPlain404AndIsNotLogged(t *testing.T) {
	s := newShopping(t)
	link, _ := s.link(sam, s.recent)
	address, token, _ := strings.Cut(link, "#")
	unknown := s.want(address+"#"+strings.Repeat("A", 43), []byte(pdfFile), "", http.StatusNotFound, newLink)
	for _, path := range []string{"/", "%2F", "//", "%23", "/x/"} {
		// With the header too, only the one address takes a file.
		for _, sent := range []string{address + path + token, address + path + token + "#" + token} {
			if got := s.want(sent, []byte(pdfFile), "", http.StatusNotFound, newLink); got.body != unknown.body {
				t.Errorf("%s says %s", path, got.body)
			}
		}
	}
	for _, method := range []string{"GET", "PUT", "OPTIONS"} {
		if status, _ := s.raw(method + " /drop/" + token + " HTTP/1.1\r\nHost: x\r\nContent-Length: 1000\r\n\r\n"); status != http.StatusNotFound {
			t.Errorf("%s gave %d", method, status)
		}
	}
	if strings.Contains(s.log.String(), token) {
		t.Errorf("the log holds the token:\n%s", s.log)
	}
	s.want(link, []byte(pdfFile), "", http.StatusOK, "")
}

func TestNothingUnderDropIsLeftToTheMuxWhichWouldReadTheBodyFirst(t *testing.T) {
	s := newShopping(t)
	for _, path := range []string{"/drop", "/drop/", "/drop//x", "/dropx", "/drop/../api/settings", "/drop/x/../y"} {
		status, header := s.raw("POST " + path + " HTTP/1.1\r\nHost: budget.example.test\r\nContent-Length: 1000\r\n\r\n")
		if status != http.StatusNotFound || header.Get("Cache-Control") != "no-store" || header.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s gave %d %v", path, status, header)
		}
	}
}

func TestTheRequestAfterARefusedLinkIsServedAsEver(t *testing.T) {
	s := newShopping(t)
	proof := s.proof(alex, access.Site)
	for range 5 {
		_, _ = send(t, "GET", s.site+"/drop/unknown", "", "")
		if status, body := send(t, "GET", s.site+"/api/period?ago=0", proof, ""); status != http.StatusOK {
			t.Fatalf("got %d %s", status, body)
		}
	}
}

func TestNoSpellingOfTheLinksPathOpensAnotherRoute(t *testing.T) {
	s := newShopping(t)
	link, _ := s.link(alex, s.recent)
	_, token, _ := strings.Cut(link, "#")
	for _, path := range []string{
		"/drop", "/drop/", "/drop//", "/drop/../api/settings", "/drop/%2e%2e/api/settings", "/drop/..%2fapi%2fsettings", "/drop/" + token + "/../../api/settings",
		"/drop/" + token + "%2f..%2f..%2fapi%2fsettings", "/drop/" + token + "/api/settings", "//drop/../api/settings", "/drop/..;/api/settings", "/drop/..\\api\\settings",
		"/%64rop/../api/settings", "/drop/../mcp", "/drop/api/settings", "/DROP/../api/settings", "http://budget.example.test/drop/../api/settings", "/api/settings?/drop/", "/api/settings#/drop/",
	} {
		for _, method := range []string{"GET", "POST", "PUT", "HEAD", "CONNECT", "OPTIONS"} {
			status, header := s.raw(method + " " + path + " HTTP/1.1\r\nHost: budget.example.test\r\nX-Upload-Token: " + strings.Repeat("A", 43) + "\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
			// A redirect only names the plain path, which asks for a proof as ever.
			moved := (status == http.StatusMovedPermanently || status == http.StatusTemporaryRedirect) && strings.HasPrefix(header.Get("Location"), "/")
			if status < 400 && !moved || status >= 500 {
				t.Errorf("%s %s gave %d %v", method, path, status, header)
			}
		}
	}
	s.want(link, []byte(pdfFile), "", http.StatusOK, "")
}
