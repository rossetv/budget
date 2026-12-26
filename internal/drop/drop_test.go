package drop

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
	"github.com/rossetv/budget/internal/web"
)

const (
	pdf   = "%PDF-1.4\na receipt\n%%EOF\n"
	other = "%PDF-1.4\nanother\n%%EOF\n"
)

// app stands for the rest of the app behind real links on the real server.
type app struct {
	t     *testing.T
	links *Links
	url   string
	log   *bytes.Buffer // read it once the server is closed

	mu        sync.Mutex
	now       time.Time
	checks    int
	gone      int // the check from which on the person is gone; 0 for never
	fail      error
	broken    bool
	what      string        // what reach says the purchase is
	hold      chan struct{} // when set, the store waits for it to close
	held      chan struct{} // closes once the store waits
	kept      map[string][]file
	next      int64
	uncounted bool  // listing fails
	unlisted  error // what listing gives instead
}

type file struct {
	model.StoredReceipt
	sent, image string
}

func newApp(t *testing.T) *app {
	t.Helper()
	a := &app{t: t, now: time.Now(), kept: map[string][]file{}, log: &bytes.Buffer{}}
	log := slog.New(slog.NewTextHandler(a.log, nil))
	a.links = New(Address{}, a.reach, a, log)
	a.links.now = func() time.Time { a.mu.Lock(); defer a.mu.Unlock(); return a.now }
	srv := httptest.NewUnstartedServer(a.links)
	srv.Config = web.NewServer("", a.links, log)
	srv.Start()
	t.Cleanup(srv.Close)
	a.url = srv.URL
	return a
}

func (a *app) set(change func()) { a.mu.Lock(); defer a.mu.Unlock(); change() }

func (a *app) reach(context.Context, int64, string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.checks++; a.gone > 0 && a.checks >= a.gone {
		return "", model.ErrNotFound
	}
	return a.what, nil
}

// AddReceipt does as the store does: the same file or the same picture once, and no more than the most.
func (a *app) AddReceipt(_ context.Context, purchase string, n model.NewReceipt) (model.StoredReceipt, bool, error) {
	a.mu.Lock()
	hold, held, fail, broken := a.hold, a.held, a.fail, a.broken
	a.mu.Unlock()
	if hold != nil {
		close(held)
		<-hold
	}
	if broken {
		panic("secret " + purchase)
	}
	if fail != nil {
		return model.StoredReceipt{}, false, fail
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, f := range a.kept[purchase] {
		if f.sent == model.SentHash(n.Sent) || f.image == string(n.Image) {
			return f.StoredReceipt, true, nil
		}
	}
	if len(a.kept[purchase]) >= model.MaxReceipts {
		return model.StoredReceipt{}, false, model.ErrReceiptsFull
	}
	a.next++
	f := file{model.StoredReceipt{ID: a.next, Kind: receipt.Kind(n.Image), Name: n.Name, By: n.By, Via: n.Via}, model.SentHash(n.Sent), string(n.Image)}
	a.kept[purchase] = append(a.kept[purchase], f)
	return f.StoredReceipt, false, nil
}

func (a *app) ListReceipts(_ context.Context, purchase string) (all []model.StoredReceipt, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.uncounted {
		return nil, errors.New("the disk is full")
	}
	if a.unlisted != nil {
		return nil, a.unlisted
	}
	for _, f := range a.kept[purchase] {
		all = append(all, f.StoredReceipt)
	}
	return all, nil
}

func (a *app) HasReceiptSent(_ context.Context, purchase, hash string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.ContainsFunc(a.kept[purchase], func(f file) bool { return f.sent == hash }), nil
}

func (a *app) count(purchase string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.kept[purchase])
}

func (a *app) link(purchase string) string {
	a.t.Helper()
	way, _, err := a.links.Make(1, purchase, a.what, "Till receipt", nil)
	if err != nil {
		a.t.Fatal(err)
	}
	return way.URL
}

// want posts and gives the wait the answer asks for.
func (a *app) want(address, body string, status int, says string) (wait string) {
	a.t.Helper()
	address, token, _ := strings.Cut(address, "#")
	req, err := http.NewRequest(http.MethodPost, a.url+address, strings.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	if token != "" {
		req.Header.Set(header, token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	got, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != status || !strings.Contains(string(got), says) {
		a.t.Errorf("got %d %s, want %d saying %q", resp.StatusCode, got, status, says)
	}
	return resp.Header.Get("Retry-After")
}

func TestALinkEndsAfterItsLifeAndMakesRoomForAnother(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	late, inTime := a.link("late"), a.link("in time")
	for i := range maxWaiting - 2 {
		a.link(fmt.Sprint("another ", i))
	}
	if _, _, err := a.links.Make(1, "one too many", "", "", nil); !errors.Is(err, ErrTooMany) {
		t.Errorf("one more than may wait gave %v", err)
	}
	if _, _, err := a.links.Make(2, "somebody else's", "", "", nil); err != nil {
		t.Errorf("one person's links take another's place: %v", err)
	}
	a.set(func() { a.now = a.now.Add(AppLife - time.Second) })
	a.want(inTime, pdf, http.StatusOK, `"kind":"pdf"`)
	a.set(func() { a.now = a.now.Add(time.Second) })
	a.want(late, pdf, http.StatusNotFound, "create_receipt_link")
	a.want(inTime, pdf, http.StatusNotFound, "create_receipt_link")
	a.link("after the others ended")
	if a.count("late") != 0 || len(a.links.links) != 1 {
		t.Errorf("%d links are left, and %v kept", len(a.links.links), a.kept)
	}
}

func TestTwoLinksForOnePurchaseAreOpenSideBySide(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	older, newer := a.link("p"), a.link("p")
	a.want(older, pdf, http.StatusOK, `"receipts":1`)
	a.want(newer, other, http.StatusOK, `"receipts":2`)
}

// sideways is a 64x48 JPEG whose EXIF orientation says to show it 48x64.
func sideways(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 64, 48)), nil); err != nil {
		t.Fatal(err)
	}
	exif := "\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"
	return b.String()[:2] + exif + b.String()[2:]
}

func TestASidewaysPhotoIsKeptUprightAndOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	photo := sideways(t)
	a.want(a.link("p"), photo, http.StatusOK, `"already_there":false`)
	a.want(a.link("p"), photo, http.StatusOK, `"already_there":true`)
	if a.count("p") != 1 {
		t.Fatalf("%d receipts", a.count("p"))
	}
	if size, err := jpeg.DecodeConfig(strings.NewReader(a.kept["p"][0].image)); err != nil || size.Width != 48 || size.Height != 64 {
		t.Errorf("kept %dx%d, %v", size.Width, size.Height, err)
	}
}

func TestTheSameFileAgainIsThereOnceAndAnyOtherIsRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	link := a.link("p")
	a.want(link, pdf, http.StatusOK, `{"purchase_id":"p","receipt_id":1,"name":"Till receipt","kind":"pdf","already_there":false,"receipts":1}`)
	if f := a.kept["p"][0]; f.By != 1 || f.Via != model.ReceiptViaClaude {
		t.Errorf("added by %d via %q", f.By, f.Via)
	}
	const there = `{"purchase_id":"p","receipt_id":1,"name":"Till receipt","kind":"pdf","already_there":true,"receipts":1}`
	a.want(link, pdf, http.StatusOK, there)
	a.want(link, other, http.StatusNotFound, "This link is unknown, used or expired.")
	a.want(link, "GIF89a", http.StatusNotFound, "create_receipt_link")
	a.want(a.link("p"), pdf, http.StatusOK, there)
	if a.count("p") != 1 {
		t.Errorf("%d receipts", a.count("p"))
	}
}

func TestAUsedLinkAnswersAFewRepeatsAndThenReadsNoMore(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	link := a.link("p")
	a.want(link, pdf, http.StatusOK, "")
	for range maxTries {
		a.want(link, pdf, http.StatusOK, `"already_there":true`)
	}
	checks := a.checks
	for range 2 {
		a.want(link, pdf, http.StatusGone, `"This link has added its file and takes no more. Stop sending to it: report that this link added it."`)
	}
	if a.checks != checks {
		t.Errorf("a repeat past the last one was still looked into")
	}
}

func TestAUsedLinkNeverAddsARemovedReceiptAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	link := a.link("p")
	a.want(link, pdf, http.StatusOK, "")
	a.set(func() { a.kept["p"] = nil })
	for range maxTries {
		a.want(link, pdf, http.StatusGone, `"The file is no longer on this purchase, where it once was, and nothing was added. Do not add it again: skip this one and report it."`)
	}
	if a.count("p") != 0 {
		t.Errorf("%d receipts", a.count("p"))
	}
	a.set(func() { a.now = a.now.Add(AppLife) })
	a.want(link, pdf, http.StatusNotFound, "create_receipt_link")
}

func TestAUsedLinkFindsItsFileHoweverItIsHeld(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	held := a.link("held")
	a.set(func() { a.kept["held"] = []file{{model.StoredReceipt{ID: 90, Kind: "pdf", Name: "Receipt"}, "", pdf}} })
	a.want(held, pdf, http.StatusOK, `"receipt_id":90`)
	a.want(held, pdf, http.StatusOK, `"receipt_id":90`)

	again := a.link("added again")
	a.want(again, pdf, http.StatusOK, "")
	a.set(func() { a.kept["added again"][0].ID = 91 })
	a.want(again, pdf, http.StatusOK, `{"purchase_id":"added again","kind":"pdf","already_there":true,"receipts":1}`)

	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	redrawn := a.link("redrawn")
	a.want(redrawn, picture.String(), http.StatusOK, "")
	a.set(func() { a.kept["redrawn"][0].ID = 92 })
	a.want(redrawn, picture.String(), http.StatusOK, `"kind":"photo"`)
}

func TestAnUploadWhoseCountFailedIsNotAddedAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	link := a.link("p")
	a.set(func() { a.uncounted = true })
	a.want(link, pdf, http.StatusInternalServerError, "the same link")
	a.set(func() { a.uncounted, a.kept["p"] = false, nil })
	a.want(link, pdf, http.StatusGone, "nothing was added")
}

func TestALinkThatAddsOnItsLastTryIsNotSpent(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	link := a.link("p")
	for range maxTries - 1 {
		a.want(link, "", http.StatusBadRequest, "No file came.")
	}
	a.set(func() { a.uncounted = true })
	a.want(link, pdf, http.StatusInternalServerError, "try the same link again")
	a.set(func() { a.uncounted = false })
	a.want(link, pdf, http.StatusOK, `"already_there":true`)
}

func TestAFullPurchaseTakesNoMoreButStillKnowsItsOwn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for i := range model.MaxReceipts {
		a.want(a.link("p"), fmt.Sprintf("%%PDF-1.4\n%d\n%%%%EOF\n", i), http.StatusOK, "")
	}
	link := a.link("p")
	a.want(link, pdf, http.StatusConflict, `"The purchase is full: it takes 10 receipts at most. Skip this one and report it."`)
	a.want(link, pdf, http.StatusNotFound, "create_receipt_link")
	a.want(a.link("p"), "%PDF-1.4\n3\n%%EOF\n", http.StatusOK, `"already_there":true,"receipts":10`)
}

func TestAUsedLinkThatLosesSightOfThePurchaseIsKeptAndNeverHasTheFileSentAgain(t *testing.T) {
	t.Parallel()
	const lost = `"This link has added its file, and can no longer look at the purchase. Do not send the file again: report that this link added it."`
	// The check before the body and the one after it.
	for _, from := range []int{3, 4} {
		a := newApp(t)
		link := a.link("p")
		a.want(link, pdf, http.StatusOK, "")
		a.set(func() { a.gone = from })
		a.want(link, pdf, http.StatusGone, lost)
		if a.checks != from {
			t.Errorf("%d checks, want %d", a.checks, from)
		}
		a.set(func() { a.gone = 0 })
		a.want(link, pdf, http.StatusOK, `"already_there":true`)
	}
}

// A pending purchase can be booked, and so change its id, between the file being added and counted.
func TestAPurchaseThatGoesJustAfterTheFileIsAddedLeavesTheLinkUsed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	link := a.link("p")
	a.set(func() { a.unlisted = model.ErrNotFound })
	a.want(link, pdf, http.StatusGone, "Do not send the file again")
	a.want(link, pdf, http.StatusGone, "Do not send the file again")
}

func TestLinksThatAreDoneCountForNoLimitAndTheOldestMakesRoom(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first := a.link("first")
	a.want(first, pdf, http.StatusOK, "")
	a.set(func() { a.now = a.now.Add(time.Second) })
	second := a.link("second")
	a.want(second, pdf, http.StatusOK, "")
	for i := range maxWaiting {
		a.link(fmt.Sprint(i))
	}
	for i := range maxLinks - maxWaiting - 2 {
		if _, _, err := a.links.Make(int64(i+2), "p", "", "", nil); err != nil {
			t.Fatal(err)
		}
	}
	a.want(first, pdf, http.StatusOK, "")
	if _, _, err := a.links.Make(-1, "p", "", "", nil); err != nil {
		t.Fatal(err)
	}
	a.want(first, pdf, http.StatusNotFound, "create_receipt_link")
	a.want(second, pdf, http.StatusOK, "")
	if len(a.links.links) != maxLinks {
		t.Errorf("%d links are held", len(a.links.links))
	}
}

func TestThereIsABoundOnAllLinksTogether(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for i := range maxLinks {
		if _, _, err := a.links.Make(int64(i), "p", "", "", nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := a.links.Make(-1, "p", "", "", nil); !errors.Is(err, ErrTooMany) {
		t.Errorf("one more gave %v", err)
	}
}

func TestASlowSenderSoonGivesItsPlaceBack(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.links.readWait = 100 * time.Millisecond
	slow := a.link("slow")
	conn, err := net.Dial("tcp", strings.TrimPrefix(a.url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, _ = io.WriteString(conn, "POST /drop HTTP/1.1\r\nHost: x\r\nX-Upload-Token: "+strings.TrimPrefix(slow, "/drop#")+"\r\nContent-Length: 1000\r\n\r\n%PDF-")
	answer, _ := io.ReadAll(conn)
	if !strings.HasPrefix(string(answer), "HTTP/1.1 408 ") || !strings.Contains(string(answer), "the same link") {
		t.Errorf("the slow sender got %q", answer)
	}
	if a.links.running != 0 {
		t.Errorf("%d uploads still hold a place", a.links.running)
	}
	a.links.readWait = 10 * time.Second
	a.want(slow, pdf, http.StatusOK, "")
}

func TestFreeBlocksAreCountedInTheFragmentSizeWhereThereIsOne(t *testing.T) {
	t.Parallel()
	if got := blockSize(4<<10, 1<<20); got != 4<<10 {
		t.Errorf("with a fragment size %d", got)
	}
	if got := blockSize(0, 4<<10); got != 4<<10 {
		t.Errorf("with none %d", got)
	}
}

func TestTheSizeDeclaredGivesASlowSenderItsTime(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	// Nearly none of its own, so that the size alone, a second for these bytes, gives the time.
	a.links.readWait = 10 * time.Millisecond
	file := "%PDF-1.4\n" + strings.Repeat(" ", leastRate-15) + "%%EOF\n"
	conn, err := net.Dial("tcp", strings.TrimPrefix(a.url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, _ = fmt.Fprintf(conn, "POST /drop HTTP/1.1\r\nHost: x\r\nX-Upload-Token: %s\r\nContent-Length: %d\r\nExpect: 100-continue\r\n\r\n",
		strings.TrimPrefix(a.link("p"), "/drop#"), len(file))
	answer := bufio.NewReader(conn)
	// The server says to go on when it begins to read, so the pause falls inside the time it gives.
	if line, err := answer.ReadString('\n'); !strings.HasPrefix(line, "HTTP/1.1 100 ") {
		t.Fatalf("got %q, %v", line, err)
	}
	_, _ = answer.ReadString('\n')
	time.Sleep(200 * time.Millisecond)
	_, _ = io.WriteString(conn, file)
	if line, err := answer.ReadString('\n'); !strings.HasPrefix(line, "HTTP/1.1 200 ") {
		t.Errorf("the slow sender got %q, %v", line, err)
	}
}

func TestWhileOneFileIsTakenAnotherWaitsAndThenFindsTheLinkUsed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	hold, held := make(chan struct{}), make(chan struct{})
	a.set(func() { a.hold, a.held = hold, held })
	link := a.link("p")
	var first sync.WaitGroup
	first.Go(func() { a.want(link, pdf, http.StatusOK, "") })
	<-held
	if wait := a.want(link, pdf, http.StatusTooManyRequests, "Wait 5 seconds, then try the same link again"); wait != "5" {
		t.Errorf("Retry-After is %q", wait)
	}
	a.links.mu.Lock()
	a.links.running = maxAtOnce
	a.links.mu.Unlock()
	if wait := a.want(a.link("q"), pdf, http.StatusServiceUnavailable, "Wait 10 seconds, then try the same link again"); wait != "10" {
		t.Errorf("with every place taken Retry-After is %q", wait)
	}
	close(hold)
	first.Wait()
	a.want(link, pdf, http.StatusOK, `"already_there":true`)
	if a.count("p") != 1 {
		t.Errorf("%d receipts", a.count("p"))
	}
}

func TestAFailureInsideIsToldAsOneAndKeepsTheLinkAndItsPlace(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	link := a.link("purchase-7")
	a.set(func() { a.fail = errors.New("the disk is full") })
	if wait := a.want(link, pdf, http.StatusInternalServerError, "Wait 30 seconds, then try the same link again"); wait != "30" {
		t.Errorf("Retry-After is %q", wait)
	}
	a.set(func() { a.fail, a.broken = nil, true })
	a.want(link, pdf, http.StatusInternalServerError, "the same link")
	a.set(func() { a.broken = false })
	a.want(link, pdf, http.StatusOK, "")
	if a.links.running != 0 {
		t.Errorf("%d uploads still hold a place", a.links.running)
	}
	http.DefaultClient.CloseIdleConnections()
	if log := a.log.String(); !strings.Contains(log, "the disk is full") || strings.Contains(log, "secret") || strings.Contains(log, strings.TrimPrefix(link, "/drop#")) {
		t.Errorf("the log is\n%s", log)
	}
}

func TestEveryRefusalHasAnEndForASenderWithNobodyToAsk(t *testing.T) {
	t.Parallel()
	spent := *errKind
	spent.next = lastTry
	skip := []*refusal{errFull, errRemoved, errLost, errEnough}
	all := []*refusal{errMethod, errDead, errGone, errUsed, errLost, errEnough, errMoved, errRemoved, errFull, errSending, errBusy, errNoRoom, errWrongSize, errWrongFile, errTooLarge, errTooCostly, errKind, errForm, errEmpty, errSlow, errBroken, errInside, &spent}
	for _, no := range []*refusal{errDead, errTooLarge, errTooCostly, errKind, errForm} {
		all = append(all, overPublic(no))
	}
	for _, no := range all {
		if !strings.HasSuffix(no.said(), "skip this receipt and report it.") && !slices.Contains(skip, no) {
			t.Errorf("%d goes on for ever: %s", no.status, no.said())
		}
		if len(no.said()) > 250 {
			t.Errorf("%d says %d characters", no.status, len(no.said()))
		}
	}
}

// Programs that send files read these.
func TestWhatSendersRelyOnDoesNotMove(t *testing.T) {
	t.Parallel()
	for no, want := range map[*refusal]string{
		errTooLarge: "The file is too large: at most 3 MiB, and a picture at most 3200 pixels a side. Send a smaller copy to the same link, or skip this receipt and report it.",
		errSending:  "Another file is on its way to this link. Wait 5 seconds, then try the same link again, three times at most; if that fails too, skip this receipt and report it.",
		errBusy:     "Too many files are arriving at once. Wait 10 seconds, then try the same link again, three times at most; if that fails too, skip this receipt and report it.",

		errTooCostly:             "Opening this picture would take too much memory. Send a smaller copy to the same link, or skip this receipt and report it.",
		overPublic(errTooCostly): "Opening this picture would take too much memory. Make a smaller copy and ask create_receipt_link once for a new link with its size and SHA-256, or skip this receipt and report it.",
	} {
		if no.said() != want {
			t.Errorf("%d says %q", no.status, no.said())
		}
	}
	if errTooLarge.status != 413 || errSending.status != 429 || errBusy.status != 503 {
		t.Error("a status moved")
	}
	way := wayTo("https://budget.example.test/drop", "t")
	if way.URL != "https://budget.example.test/drop#t" || !strings.Contains(way.Command, "-X POST -H 'X-Upload-Token: t' --data-binary @FILE 'https://budget.example.test/drop'") {
		t.Errorf("a link is %+v", way)
	}
	if AppLife != 15*time.Minute || PublicLife != 5*time.Minute || maxWaiting != 50 || maxLinks != 200 || maxTries != 5 || maxAtOnce != 8 || maxForOne != 4 ||
		readWait != 30*time.Second || leastRate != 256<<10 || receipt.MaxReceiptBytes != 3<<20 {
		t.Error("a limit moved")
	}
}

func TestSomebodyRemovedWhileTheirFileArrivesAttachesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.gone = 2
	a.want(a.link("p"), pdf, http.StatusNotFound, "create_receipt_link")
	if a.checks != 2 || a.count("p") != 0 {
		t.Errorf("after %d checks, kept %v", a.checks, a.kept)
	}
}
