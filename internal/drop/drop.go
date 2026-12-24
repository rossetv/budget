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
	"slices"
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

// Reach gives no error for a purchase that the person of this id may change now, and model.ErrNotFound when they
// may not or are no longer one of the people. what differs between two purchases that surely are not one, where an
// id can pass from one to another; it is empty where it cannot.
type Reach func(ctx context.Context, person int64, purchase string) (what string, err error)

// Store keeps the receipts, as model.Store says.
type Store interface {
	AddReceipt(ctx context.Context, purchase string, r model.NewReceipt) (added model.StoredReceipt, already bool, err error)
	HasReceiptSent(ctx context.Context, purchase, hash string) (bool, error)
	ListReceipts(ctx context.Context, purchase string) ([]model.StoredReceipt, error)
}

// Links makes the links and serves them. They are kept in memory alone, so a restart ends them all.
type Links struct {
	site     string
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
	what     string // as Reach gave it when the link was made
	name     string
	expires  time.Time
	tries    int
	sending  bool
	// Once the link has done its work: the model.SentHash of the file, and the receipt that holds it.
	sent    string
	receipt int64
	repeats int // the uploads taken since then, at most maxTries
}

// New takes the site's address, such as https://budget.example.test.
func New(site string, reach Reach, store Store, log *slog.Logger) *Links {
	return &Links{site: site, reach: reach, store: store, log: log, now: time.Now, readWait: readWait, links: map[key]*link{}}
}

// Way is one link and how to send a file over it.
type Way struct {
	// URL is the whole link. What follows # is the token, for the header: it is never sent as part of an address.
	URL string
	// Command sends the file FILE and shows the status as well, since a sign-in page in front of the app answers
	// with a redirect and no text.
	Command string
}

// Example is what a link looks like.
func Example() Way { return wayTo("https://<host>", "<token>") }

func wayTo(site, token string) Way {
	address := site + path
	return Way{
		URL:     address + "#" + token,
		Command: `curl -sS --fail-with-body -w '\n%{http_code}\n' -X POST -H '` + header + `: ` + token + `' --data-binary @FILE '` + address + `'`,
	}
}

// Make gives a new link, which adds one receipt of this name to this purchase for this person. what is what Reach
// gives for the purchase now.
func (l *Links) Make(person int64, purchase, what, name string) (way Way, expires time.Time, err error) {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)

	l.mu.Lock()
	defer l.mu.Unlock()
	now, waiting, all := l.now(), 0, 0
	var done *key // the oldest link that has done its work
	for k, one := range l.links {
		switch {
		case !now.Before(one.expires):
			delete(l.links, k)
		case one.sent != "":
			if done == nil || one.expires.Before(l.links[*done].expires) {
				done = &k
			}
		default:
			all++
			if one.person == person {
				waiting++
			}
		}
	}
	if waiting >= maxWaiting || all >= maxLinks {
		return Way{}, time.Time{}, ErrTooMany
	}
	// Those that are done count for no limit, but make room so that the map stays bounded.
	if len(l.links) >= maxLinks && done != nil {
		delete(l.links, *done)
	}
	expires = now.Add(Life)
	l.links[sha256.Sum256([]byte(token))] = &link{person: person, purchase: purchase, what: what, name: name, expires: expires}
	return wayTo(l.site, token), expires, nil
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
	errMethod = &refusal{status: http.StatusMethodNotAllowed, problem: "This address takes only a POST.", next: "Send the file's bytes as the body of one POST; " + orSkip}
	errDead   = &refusal{status: http.StatusNotFound, problem: "This link is unknown, used or expired.", next: "Ask create_receipt_link once for a new link and send the same file: one already there is answered as there. If that fails too, skip this receipt and report it."}
	// errUsed reads as errDead, but leaves the link to answer its own file again.
	errUsed = &refusal{status: errDead.status, problem: errDead.problem, next: errDead.next}
	// errLost must not have the file sent over a new link, which could add a removed receipt again.
	errLost     = &refusal{status: http.StatusGone, problem: "This link has added its file, and can no longer look at the purchase.", next: "Do not send the file again: report that this link added it."}
	errEnough   = &refusal{status: http.StatusGone, problem: "This link has added its file and takes no more.", next: "Stop sending to it: report that this link added it."}
	errMoved    = &refusal{status: http.StatusNotFound, problem: "This link's purchase may have changed its id, so nothing was added.", next: "Find the purchase again in a list and ask create_receipt_link once for a new link; " + orSkip}
	errRemoved  = &refusal{status: http.StatusGone, problem: "The file is no longer on this purchase, where it once was, and nothing was added.", next: "Do not add it again: skip this one and report it."}
	errFull     = &refusal{status: http.StatusConflict, problem: fmt.Sprintf("The purchase is full: it takes %d receipts at most.", model.MaxReceipts), next: "Skip this one and report it."}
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
	// Neither is known where the file was removed and then added again by another way.
	ReceiptID    int64  `json:"receipt_id,omitempty"`
	Name         string `json:"name,omitempty"`
	Kind         string `json:"kind"` // photo or pdf
	AlreadyThere bool   `json:"already_there"`
	Receipts     int    `json:"receipts"` // how many the purchase now holds
}

// Before serves everything that begins with /drop, though only /drop itself takes a file, and leaves the rest to next. It stands before a ServeMux, which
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
	// Without the headers, which hold the token, and the path, where somebody may have put it.
	l.log.Info("receipt link", "method", r.Method, "status", status, "duration", time.Since(start).Round(time.Millisecond))
}

func (l *Links) take(w http.ResponseWriter, r *http.Request) (attached, *refusal) {
	if r.URL.Path != path {
		leaveUnread(w)
		return attached{}, errDead
	}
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
	out, err := l.receive(w, r, k, one)
	over := errors.Is(err, errDead) || errors.Is(err, errFull) || errors.Is(err, errMoved)
	done, spent := l.release(k, over)
	switch {
	case err == nil:
		return out, nil
	case done && errors.Is(err, errDead):
		return attached{}, errLost
	case !errors.As(err, &no):
		l.log.Error("receipt link failed", "err", err)
		no = errInside
	}
	if spent {
		last := *no
		last.next, last.wait = lastTry, 0
		no = &last
	}
	return attached{}, no
}

// tokenOf gives the token sent, and nothing, which no link has, for none or several.
func tokenOf(r *http.Request) string {
	if sent := r.Header.Values(header); len(sent) == 1 {
		return sent[0]
	}
	return ""
}

// receive adds the file of one upload to the link's purchase, or answers for the one the link has added.
func (l *Links) receive(w http.ResponseWriter, r *http.Request, k key, one link) (out attached, err error) {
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
	var kept []byte
	var refused error
	if one.sent == "" {
		kept, refused = checked(sent, r.Header.Get("Content-Type"))
	}

	// The file is in, so a sender who hangs up now changes nothing.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), storeWait)
	defer cancel()
	if err := l.reached(ctx, one); err != nil {
		return attached{}, err
	}
	if one.sent != "" {
		out, err = l.again(ctx, one, sent)
	} else if refused != nil {
		err = refused
	} else {
		out, err = l.add(ctx, k, one, sent, kept)
	}
	switch {
	case errors.Is(err, model.ErrNotFound):
		return attached{}, errDead
	case errors.Is(err, model.ErrReceiptsFull):
		return attached{}, errFull
	}
	return out, err
}

func (l *Links) add(ctx context.Context, k key, one link, sent, kept []byte) (attached, error) {
	added, already, err := l.store.AddReceipt(ctx, one.purchase, model.NewReceipt{Image: kept, Sent: sent, Name: one.name, By: one.person, Via: model.ReceiptViaClaude})
	if err != nil {
		return attached{}, err
	}
	// Before anything else can fail, so that the link never adds twice.
	l.finish(k, model.SentHash(sent), added.ID)
	all, err := l.store.ListReceipts(ctx, one.purchase)
	if err != nil {
		return attached{}, err
	}
	return attached{PurchaseID: one.purchase, ReceiptID: added.ID, Name: added.Name, Kind: added.Kind, AlreadyThere: already, Receipts: len(all)}, nil
}

// again answers a link that has done its work, and adds nothing.
func (l *Links) again(ctx context.Context, one link, sent []byte) (attached, error) {
	if model.SentHash(sent) != one.sent {
		return attached{}, errUsed
	}
	all, err := l.store.ListReceipts(ctx, one.purchase)
	if err != nil {
		return attached{}, err
	}
	// What is sent may be a PNG, which is no kind a receipt is kept as.
	kind := receipt.Kind(sent)
	if kind != receipt.KindPDF {
		kind = receipt.KindPhoto
	}
	out := attached{PurchaseID: one.purchase, Kind: kind, AlreadyThere: true, Receipts: len(all)}
	// By id first: a file may be held as a receipt that was sent as other bytes of the same picture.
	if i := slices.IndexFunc(all, func(r model.StoredReceipt) bool { return r.ID == one.receipt }); i >= 0 {
		out.ReceiptID, out.Name, out.Kind = all[i].ID, all[i].Name, all[i].Kind
		return out, nil
	}
	has, err := l.store.HasReceiptSent(ctx, one.purchase, one.sent)
	if err != nil {
		return attached{}, err
	}
	if !has {
		return attached{}, errRemoved
	}
	return out, nil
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
	// Each repeat reads a whole file, so whoever holds the link gets only a few.
	case one.sent != "" && one.repeats >= maxTries:
		return link{}, errEnough
	case one.sending:
		return link{}, errSending
	case l.running >= maxAtOnce:
		return link{}, errBusy
	}
	one.sending = true
	one.tries++
	if one.sent != "" {
		one.repeats++
	}
	l.running++
	return *one, nil
}

// finish keeps a link known once it has done its work.
func (l *Links) finish(k key, sent string, receiptID int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if one := l.links[k]; one != nil {
		one.sent, one.receipt = sent, receiptID
	}
}

// release gives the upload's place back, and says whether the link has done its work, and whether it has used up
// its tries without doing it.
func (l *Links) release(k key, over bool) (done, spent bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running--
	if one := l.links[k]; one != nil {
		one.sending = false
		// A link that has done its work is kept until it expires: forgotten, it would read as unknown, which has
		// the file sent over a new link, and that brings back a removed receipt.
		done = one.sent != ""
		spent = !done && !over && one.tries >= maxTries
		if !done && (over || spent) {
			delete(l.links, k)
		}
	}
	return done, spent
}

func (l *Links) reached(ctx context.Context, one link) error {
	what, err := l.reach(ctx, one.person, one.purchase)
	switch {
	case errors.Is(err, model.ErrNotFound):
		return errDead
	case err != nil:
		return err
	case what == one.what:
		return nil
	case one.sent != "":
		return errDead
	}
	return errMoved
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
