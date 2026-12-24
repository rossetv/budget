// Package drop takes a receipt over a one-time link. The link's token is the only proof, so this is the one place
// where a stranger can send a body: an unknown token is answered with the body unread, and neither an address nor
// a header is ever logged.
package drop

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
)

const (
	// path is where every file goes, with the link's token in the header.
	path   = "/drop"
	header = "X-Upload-Token"
	// olderPath takes the same tokens, each at the end of the address.
	olderPath = path + "/"
	// handOutOlder has links made for olderPath; both ways are taken whatever it is.
	handOutOlder = false
)

const (
	// Life is how long a link works.
	Life = 15 * time.Minute
	// maxWaiting leaves one person room for a run of a few dozen receipts.
	maxWaiting = 50
	maxLinks   = 200
	maxTries   = 5
	// maxAtOnce bounds the files held in memory together.
	maxAtOnce = 8
	// readWait is the time a file has to arrive, so that a slow sender soon gives its place back.
	readWait = 30 * time.Second
	// storeWait bounds the checks and the store once the file is in.
	storeWait = 15 * time.Second
)

// ErrTooMany means as many links are waiting as may.
var ErrTooMany = errors.New("too many receipt links are waiting")

// Reach gives nil for a purchase that the person of this id may change now, and model.ErrNotFound when they may
// not or are no longer one of the people.
type Reach func(ctx context.Context, person int64, purchase string) error

// Store keeps the receipts.
type Store interface {
	// ReplaceReceipt puts one where there is none or in place of that of version was, and gives model.ErrChanged,
	// changing nothing, when another is there.
	ReplaceReceipt(ctx context.Context, purchase, was string, data []byte) (replaced bool, err error)
}

// Links makes the links and serves them. They are kept in memory alone, so a restart ends them all.
type Links struct {
	site     string
	older    bool // hand out links for olderPath
	reach    Reach
	store    Store
	log      *slog.Logger
	now      func() time.Time
	readWait time.Duration

	mu      sync.Mutex
	links   map[key]*link
	running int
}

// key is the SHA-256 of a token, which itself is kept nowhere.
type key [sha256.Size]byte

type link struct {
	person   int64
	purchase string
	was      string // the version of the receipt it had when the link was made, empty for none
	expires  time.Time
	tries    int
	sending  bool
}

// New takes the site's address, such as https://budget.example.test.
func New(site string, reach Reach, store Store, log *slog.Logger) *Links {
	return &Links{site: site, older: handOutOlder, reach: reach, store: store, log: log, now: time.Now, readWait: readWait, links: map[key]*link{}}
}

// Way is one link and how to send a file over it.
type Way struct {
	// URL is the whole link. What follows # is the token, for the header: it is never sent as part of an address.
	URL string
	// Command sends the file FILE and shows the status as well, since a sign-in page in front of the app answers
	// with a redirect and no text.
	Command string
	Note    string // what else its sender must know, empty for nothing
}

// Example is what a link handed out looks like.
func Example() Way { return wayTo("https://<host>", "<token>", handOutOlder) }

func wayTo(site, token string, older bool) Way {
	const curl = `curl -sS --fail-with-body -w '\n%{http_code}\n' -X POST `
	if older {
		address := site + olderPath + token
		return Way{URL: address, Command: curl + `--data-binary @FILE '` + address + `'`}
	}
	address := site + path
	return Way{
		URL:     address + "#" + token,
		Command: curl + `-H '` + header + `: ` + token + `' --data-binary @FILE '` + address + `'`,
		Note:    "The address alone, without the header, is refused. ",
	}
}

// Make gives a new link, which puts one receipt on this purchase for this person. was is the version
// of the receipt they were told it has, the only one the link may replace, and empty for none. It ends their older
// link for this purchase, unless a file is on its way over that one.
func (l *Links) Make(person int64, purchase, was string) (way Way, expires time.Time, err error) {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)

	l.mu.Lock()
	defer l.mu.Unlock()
	now, waiting := l.now(), 0
	for k, one := range l.links {
		switch {
		case !now.Before(one.expires), one.person == person && one.purchase == purchase && !one.sending:
			delete(l.links, k)
		case one.person == person:
			waiting++
		}
	}
	if waiting >= maxWaiting || len(l.links) >= maxLinks {
		return Way{}, time.Time{}, ErrTooMany
	}
	expires = now.Add(Life)
	l.links[sha256.Sum256([]byte(token))] = &link{person: person, purchase: purchase, was: was, expires: expires}
	return wayTo(l.site, token, l.older), expires, nil
}

// refusal is an answer other than a 200. next tells a sender with nobody to ask what to do.
type refusal struct {
	status        int
	problem, next string
	wait          int // seconds to wait first, said in the text too, as few senders are shown a header
}

func (r *refusal) Error() string { return r.problem }

func (r *refusal) said() string {
	if r.wait > 0 {
		return fmt.Sprintf("%s Wait %d seconds, then %s", r.problem, r.wait, r.next)
	}
	return r.problem + " " + r.next
}

// Every way on ends, as a run with nobody there would otherwise go on for ever.
const (
	orSkip = "if that fails too, skip this receipt and report it."
	// tryAgain follows the seconds to wait.
	tryAgain = "try the same link again, three times at most; " + orSkip
	askAnew  = "ask create_receipt_link once for a new link; " + orSkip
	// lastTry takes the place of next once the link is spent.
	lastTry = "That was this link's last try: " + askAnew
)

var (
	errMethod   = &refusal{status: http.StatusMethodNotAllowed, problem: "This address takes only a POST.", next: "Send the file's bytes as the body of one POST; " + orSkip}
	errDead     = &refusal{status: http.StatusNotFound, problem: "This link is unknown, used or expired.", next: "If the file may have arrived already, see with get_purchase whether the purchase has a receipt. If not, " + askAnew}
	errNewer    = &refusal{status: http.StatusConflict, problem: "The purchase got another receipt since this link was made, so nothing was replaced.", next: "Skip this one and report it."}
	errSending  = &refusal{status: http.StatusTooManyRequests, problem: "Another file is on its way to this link.", next: tryAgain, wait: 5}
	errBusy     = &refusal{status: http.StatusServiceUnavailable, problem: "Too many files are arriving at once.", next: tryAgain, wait: 5}
	errTooLarge = &refusal{status: http.StatusRequestEntityTooLarge,
		problem: fmt.Sprintf("The file is too large: at most %d MiB, and a picture at most %d pixels a side.", receipt.MaxReceiptBytes>>20, receipt.MaxReceiptSide),
		next:    "Send a smaller copy to the same link, or skip this receipt and report it."}
	errKind   = &refusal{status: http.StatusUnsupportedMediaType, problem: "The file is not a whole JPEG, PNG or PDF.", next: "Send the right file to the same link, or skip this receipt and report it."}
	errForm   = &refusal{status: http.StatusUnsupportedMediaType, problem: "The file came inside a form.", next: "Send its bytes alone as the body, to the same link; " + orSkip}
	errEmpty  = &refusal{status: http.StatusBadRequest, problem: "No file came.", next: "Send the file's bytes as the body, to the same link; " + orSkip}
	errSlow   = &refusal{status: http.StatusRequestTimeout, problem: "The file took too long to arrive.", next: tryAgain, wait: 5}
	errBroken = &refusal{status: http.StatusBadRequest, problem: "The file did not arrive whole.", next: "Try the same link once more; " + orSkip}
	errInside = &refusal{status: http.StatusInternalServerError, problem: "Something went wrong in the app.", next: tryAgain, wait: 30}
)

// attached is all that whoever holds a link learns of the purchase.
type attached struct {
	PurchaseID string `json:"purchase_id"`
	Replaced   bool   `json:"replaced"` // it had a receipt, which this one took the place of
	Kind       string `json:"kind"`     // photo or pdf
}

// Before serves everything that begins with /drop and leaves the rest to next. It stands before a ServeMux, which
// would answer a path such as /drop//x itself, once it had waited for the body.
func (l *Links) Before(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, path) {
			l.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (l *Links) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Type", "application/json")

	out, no := l.take(w, r)
	status, said := http.StatusOK, any(out)
	if no != nil {
		status, said = no.status, map[string]string{"error": no.said()}
		if no.wait > 0 {
			h.Set("Retry-After", strconv.Itoa(no.wait))
		}
		if no.status == http.StatusMethodNotAllowed {
			h.Set("Allow", http.MethodPost)
		}
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(said)
	// Without the path and the headers, which hold the token.
	l.log.Info("receipt link", "method", r.Method, "status", status, "duration", time.Since(start).Round(time.Millisecond))
}

func (l *Links) take(w http.ResponseWriter, r *http.Request) (attached, *refusal) {
	if r.Method != http.MethodPost {
		leaveUnread(w)
		return attached{}, errMethod
	}
	k := key(sha256.Sum256([]byte(tokenOf(r))))
	one, no := l.claim(k)
	if no != nil {
		leaveUnread(w)
		return attached{}, no
	}
	out, err := l.receive(w, r, one)
	over := err == nil || errors.Is(err, errDead) || errors.Is(err, errNewer)
	l.release(k, over)
	switch {
	case err == nil:
		return out, nil
	case !errors.As(err, &no):
		l.log.Error("receipt link failed", "err", err)
		no = errInside
	}
	if one.tries >= maxTries && !over {
		last := *no
		last.next, last.wait = lastTry, 0
		no = &last
	}
	return attached{}, no
}

// tokenOf gives what the request holds in the place of a token, and nothing, which no link has, for none or several.
func tokenOf(r *http.Request) string {
	if r.URL.Path != path {
		token, _ := strings.CutPrefix(r.URL.Path, olderPath)
		return token
	}
	if sent := r.Header.Values(header); len(sent) == 1 {
		return sent[0]
	}
	return ""
}

// receive puts the file of one upload on the link's purchase.
func (l *Links) receive(w http.ResponseWriter, r *http.Request, one link) (out attached, err error) {
	defer func() {
		if p := recover(); p != nil {
			// The value can hold anything, so only its type is written.
			out, err = attached{}, fmt.Errorf("panic of type %T", p)
		}
	}()
	if err := l.reached(r.Context(), one); err != nil {
		leaveUnread(w)
		return attached{}, err
	}
	sent, err := l.read(w, r)
	if err != nil {
		leaveUnread(w)
		return attached{}, err
	}
	kept, refused := checked(sent, r.Header.Get("Content-Type"))

	// The file is in, so a sender who hangs up now changes nothing.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), storeWait)
	defer cancel()
	if err := l.reached(ctx, one); err != nil {
		return attached{}, err
	}
	if refused != nil {
		return attached{}, refused
	}
	replaced, err := l.store.ReplaceReceipt(ctx, one.purchase, one.was, kept)
	switch {
	case errors.Is(err, model.ErrNotFound):
		return attached{}, errDead
	case errors.Is(err, model.ErrChanged):
		return attached{}, errNewer
	case err != nil:
		return attached{}, err
	}
	return attached{PurchaseID: one.purchase, Replaced: replaced, Kind: receipt.Kind(kept)}, nil
}

// leaveUnread has the answer sent at once, where the server would first read on through the body for as long as the
// sender likes to take. The connection closes, as the deadline would cut off the next request on it.
func leaveUnread(w http.ResponseWriter) {
	w.Header().Set("Connection", "close")
	_ = http.NewResponseController(w).SetReadDeadline(time.Now())
}

// claim takes a link for one upload, so that of two at once only one goes on, and counts the try.
func (l *Links) claim(k key) (link, *refusal) {
	l.mu.Lock()
	defer l.mu.Unlock()
	one := l.links[k]
	switch {
	case one == nil || !l.now().Before(one.expires):
		return link{}, errDead
	case one.sending:
		return link{}, errSending
	case l.running >= maxAtOnce:
		return link{}, errBusy
	}
	one.sending = true
	one.tries++
	l.running++
	return *one, nil
}

func (l *Links) release(k key, over bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running--
	if one := l.links[k]; one != nil {
		one.sending = false
		if over || one.tries >= maxTries {
			delete(l.links, k)
		}
	}
}

func (l *Links) reached(ctx context.Context, one link) error {
	err := l.reach(ctx, one.person, one.purchase)
	if errors.Is(err, model.ErrNotFound) {
		return errDead
	}
	return err
}

func (l *Links) read(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	if r.ContentLength > receipt.MaxReceiptBytes {
		return nil, errTooLarge
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(l.readWait))
	sent, err := io.ReadAll(http.MaxBytesReader(w, r.Body, receipt.MaxReceiptBytes))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return nil, errTooLarge
	case errors.Is(err, os.ErrDeadlineExceeded):
		return nil, errSlow
	case err != nil:
		return nil, errBroken
	case len(sent) == 0:
		return nil, errEmpty
	}
	return sent, nil
}

// checked gives the bytes to keep. The content type counts for nothing but to say what went wrong.
func checked(sent []byte, contentType string) ([]byte, error) {
	kept, err := receipt.Checked(sent)
	switch {
	case errors.Is(err, receipt.ErrTooLarge):
		return nil, errTooLarge
	case errors.Is(err, receipt.ErrNotPicture) && strings.HasPrefix(strings.ToLower(contentType), "multipart/"):
		return nil, errForm
	case errors.Is(err, receipt.ErrNotPicture), errors.Is(err, receipt.ErrBadPDF):
		return nil, errKind
	}
	return kept, err
}
