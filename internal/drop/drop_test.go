package drop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/web"
)

const pdf = "%PDF-1.4\na receipt\n%%EOF\n"

// app stands for the rest of the app behind real links on the real server.
type app struct {
	t     *testing.T
	links *Links
	url   string
	log   *bytes.Buffer // read it once the server is closed

	mu     sync.Mutex
	now    time.Time
	checks int
	gone   int // the check from which on the person is gone; 0 for never
	fail   error
	broken bool
	hold   chan struct{} // when set, the store waits for it to close
	held   chan struct{} // closes once the store waits
	kept   map[string]string
}

func newApp(t *testing.T) *app {
	t.Helper()
	a := &app{t: t, now: time.Now(), kept: map[string]string{}, log: &bytes.Buffer{}}
	log := slog.New(slog.NewTextHandler(a.log, nil))
	a.links = New("", a.reach, a, log)
	a.links.now = func() time.Time { a.mu.Lock(); defer a.mu.Unlock(); return a.now }
	srv := httptest.NewUnstartedServer(a.links)
	srv.Config = web.NewServer("", a.links, log)
	srv.Start()
	t.Cleanup(srv.Close)
	a.url = srv.URL
	return a
}

func (a *app) set(change func()) { a.mu.Lock(); defer a.mu.Unlock(); change() }

func (a *app) reach(context.Context, int64, string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.checks++; a.gone > 0 && a.checks >= a.gone {
		return model.ErrNotFound
	}
	return nil
}

func (a *app) ReplaceReceipt(_ context.Context, purchase, _ string, data []byte) (bool, error) {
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
		return false, fail
	}
	a.set(func() { a.kept[purchase] = string(data) })
	return false, nil
}

func (a *app) link(purchase string) string {
	a.t.Helper()
	way, _, err := a.links.Make(1, purchase, "")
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
	if _, _, err := a.links.Make(1, "one too many", ""); !errors.Is(err, ErrTooMany) {
		t.Errorf("one more than may wait gave %v", err)
	}
	if _, _, err := a.links.Make(2, "somebody else's", ""); err != nil {
		t.Errorf("one person's links take another's place: %v", err)
	}
	a.set(func() { a.now = a.now.Add(Life - time.Second) })
	a.want(inTime, pdf, http.StatusOK, `"kind":"pdf"`)
	a.set(func() { a.now = a.now.Add(time.Second) })
	a.want(late, pdf, http.StatusNotFound, "ask create_receipt_link once for a new link; if that fails too, skip this receipt and report it.")
	a.link("after the others ended")
	if a.kept["late"] != "" || len(a.links.links) != 1 {
		t.Errorf("%d links are left, and %v kept", len(a.links.links), a.kept)
	}
}

func TestANewLinkTakesThePlaceOfTheSamePersonsIdleOneForThePurchase(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	older, others := a.link("p"), a.link("q")
	theirs, _, err := a.links.Make(2, "p", "")
	if err != nil {
		t.Fatal(err)
	}
	newer := a.link("p")
	a.want(older, pdf, http.StatusNotFound, "create_receipt_link")
	for _, still := range []string{newer, others, theirs.URL} {
		a.want(still, pdf, http.StatusOK, "")
	}

	hold, held := make(chan struct{}), make(chan struct{})
	a.set(func() { a.hold, a.held = hold, held })
	busy := a.link("p")
	var first sync.WaitGroup
	first.Go(func() { a.want(busy, pdf, http.StatusOK, "") })
	<-held
	a.link("p")
	a.want(busy, pdf, http.StatusTooManyRequests, "")
	close(hold)
	first.Wait()
}

func TestTheOlderLinksCanStillBeHandedOut(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.links.older = true
	way, _, err := a.links.Make(1, "p", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := `curl -sS --fail-with-body -w '\n%{http_code}\n' -X POST --data-binary @FILE '` + way.URL + `'`; !strings.HasPrefix(way.URL, "/drop/") || way.Command != want || way.Note != "" {
		t.Errorf("handed out %+v", way)
	}
	a.want(way.URL, pdf, http.StatusOK, "")
}

func TestThereIsABoundOnAllLinksTogether(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for i := range maxLinks {
		if _, _, err := a.links.Make(int64(i), "p", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := a.links.Make(-1, "p", ""); !errors.Is(err, ErrTooMany) {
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
	if wait := a.want(a.link("q"), pdf, http.StatusServiceUnavailable, "Wait 5 seconds, then try the same link again"); wait != "5" {
		t.Errorf("with every place taken Retry-After is %q", wait)
	}
	close(hold)
	first.Wait()
	a.want(link, pdf, http.StatusNotFound, "create_receipt_link")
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
	for _, no := range []*refusal{errMethod, errDead, errNewer, errSending, errBusy, errTooLarge, errKind, errForm, errEmpty, errSlow, errBroken, errInside, &spent} {
		if !strings.HasSuffix(no.said(), "skip this receipt and report it.") && no != errNewer {
			t.Errorf("%d goes on for ever: %s", no.status, no.said())
		}
	}
	if want := "The purchase got another receipt since this link was made, so nothing was replaced. Skip this one and report it."; errNewer.said() != want {
		t.Errorf("a newer receipt is told as %q", errNewer.said())
	}
}

func TestSomebodyRemovedWhileTheirFileArrivesAttachesNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.gone = 2
	a.want(a.link("p"), pdf, http.StatusNotFound, "create_receipt_link")
	if a.checks != 2 || len(a.kept) != 0 {
		t.Errorf("after %d checks, kept %v", a.checks, a.kept)
	}
}
