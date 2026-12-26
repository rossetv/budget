// Package drop takes a receipt over a one-time link. The link's token is the only proof, so this is the one place
// where a stranger can send a body: an unknown token is answered with the body unread, and neither an address nor
// a header is ever logged.
//
// A public link takes one exact file from outside, a link for another app whatever that app holds. Which of the two
// a door takes is set by where it listens, never by what the sender says.
package drop

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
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
	"syscall"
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
	// AppLife is how long a link for another app works, and PublicLife how long one with its file named does. An
	// upload that began in time may finish.
	AppLife    = 15 * time.Minute
	PublicLife = 5 * time.Minute
	// maxWaiting leaves one person room for a run of a few dozen receipts.
	maxWaiting = 50
	maxLinks   = 200
	maxTries   = 5
	// maxAtOnce bounds the files held in memory together, and maxForOne those of one person.
	maxAtOnce = 8
	maxForOne = 4
	// A file has readWait to arrive, and a second more for each leastRate bytes, so that a slow sender soon gives
	// its place back.
	readWait  = 30 * time.Second
	leastRate = 256 << 10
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

// Address is where the links point, and what this installation has set up.
type Address struct {
	Site string // such as https://budget.example.test
	// Upload is where a file comes from outside, such as https://drop.example.test/budget; the site's /drop when empty.
	Upload string
	// AppsDoor says the other apps have a door of their own, so the site's /drop takes public links alone.
	AppsDoor bool
	Data     string // the folder whose disk must have room for an upload; not asked when empty
}

// File is the one file a public link takes.
type File struct {
	Size   int64
	SHA256 [sha256.Size]byte
}

// Links makes the links and serves them. They are kept in memory alone, so a restart ends them all.
type Links struct {
	at       Address
	reach    Reach
	store    Store
	log      *slog.Logger
	now      func() time.Time
	room     func() (int64, error) // the bytes free; nil where not asked
	readWait time.Duration

	mu       sync.Mutex
	links    map[key]*link
	running  int
	byPerson map[int64]int // the uploads under way of each
	coming   int64         // the bytes those uploads may still bring
}

// key is the SHA-256 of a token, which itself is kept nowhere.
type key [sha256.Size]byte

type link struct {
	person   int64
	purchase string
	what     string // as Reach gave it when the link was made
	name     string
	file     *File // nil for a link for another app
	expires  time.Time
	tries    int
	sending  bool
	// Once the link has done its work: the model.SentHash of the file, and the receipt that holds it.
	sent    string
	receipt int64
	repeats int // the uploads taken since then, at most maxTries
}

// door says which links are taken where a request arrives.
type door struct{ public, app bool }

func (d door) takes(one *link) bool { return one.file != nil && d.public || one.file == nil && d.app }

// unknown is the one answer a door gives for every link it does not take.
func (d door) unknown() *refusal {
	if d.app {
		return errDead
	}
	return errGone
}

// New makes the links of one installation.
func New(at Address, reach Reach, store Store, log *slog.Logger) *Links {
	if at.Upload == "" {
		at.Upload = at.Site + path
	}
	l := &Links{at: at, reach: reach, store: store, log: log, now: time.Now, readWait: readWait, links: map[key]*link{}, byPerson: map[int64]int{}}
	if at.Data != "" {
		l.room = func() (int64, error) { return free(at.Data) }
	}
	return l
}

func free(folder string) (int64, error) {
	var disk syscall.Statfs_t
	if err := syscall.Statfs(folder, &disk); err != nil {
		return 0, err
	}
	return int64(disk.Bavail) * blockSize(fragmentSize(&disk), int64(disk.Bsize)), nil //nolint:unconvert // Bsize is narrower on some systems
}

// blockSize is what free blocks are counted in: some file systems, FUSE shares among them, have a Bsize far larger.
func blockSize(frsize, bsize int64) int64 {
	if frsize > 0 {
		return frsize
	}
	return bsize
}

// Way is one link and how to send a file over it.
type Way struct {
	// URL is the whole link. What follows # is the token, for the header: it is never sent as part of an address.
	URL string
	// Command sends the file FILE and shows the status as well, since a sign-in page in front of the app answers
	// with a redirect and no text. A link for another app has none.
	Command string
}

// Example is what a public link looks like.
func Example() Way { return wayTo("https://<host>"+path, "<token>") }

func wayTo(address, token string) Way {
	return Way{
		URL:     address + "#" + token,
		Command: `curl -sS --fail-with-body -w '\n%{http_code}\n' -X POST -H '` + header + `: ` + token + `' --data-binary @FILE '` + address + `'`,
	}
}

// Make gives a new link, which adds one receipt of this name to this purchase for this person. what is what Reach
// gives for the purchase now. With file the link is public and takes that file alone; without, it is for another
// app.
func (l *Links) Make(person int64, purchase, what, name string, file *File) (way Way, expires time.Time, err error) {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	k := key(sha256.Sum256([]byte(token)))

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
	life, size := AppLife, int64(0)
	if file != nil {
		life, size = PublicLife, file.Size
		way = wayTo(l.at.Upload, token)
	} else {
		way = Way{URL: l.at.Site + path + "#" + token}
	}
	expires = now.Add(life)
	l.links[k] = &link{person: person, purchase: purchase, what: what, name: name, file: file, expires: expires}
	l.note(k, file != nil, size, "made")
	return way, expires, nil
}

// note writes what became of a link, which is told apart without holding its token.
func (l *Links) note(k key, public bool, bytes int64, outcome string) {
	kind := "app"
	if public {
		kind = "public"
	}
	l.log.Info("upload link", "link", hex.EncodeToString(k[:6]), "kind", kind, "bytes", bytes, "outcome", outcome)
}

// refusal is an answer other than a 200. next tells a sender with nobody to ask what to do, and outcome is what the
// log says of it.
type refusal struct {
	status        int
	problem, next string
	outcome       string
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

	smaller = "Send a smaller copy to the same link, or skip this receipt and report it."
	// A public link takes its own file alone, so another copy needs a link of its own.
	newFacts     = " and ask create_receipt_link once for a new link with its size and SHA-256, or skip this receipt and report it."
	sameFileElse = "Send that very file, or ask create_receipt_link once for a new link with this file's size and SHA-256; " + orSkip
)

var (
	errMethod = &refusal{status: http.StatusMethodNotAllowed, problem: "This address takes only a POST.", next: "Send the file's bytes as the body of one POST; " + orSkip}
	errDead   = &refusal{status: http.StatusNotFound, problem: "This link is unknown, used or expired.", next: "Ask create_receipt_link once for a new link and send the same file: one already there is answered as there. If that fails too, skip this receipt and report it.", outcome: "failed"}
	// errGone is errDead over a public link, which may have added its file.
	errGone = &refusal{status: errDead.status, problem: errDead.problem, next: "Look with get_purchase whether the file is there. Only if it is not, ask create_receipt_link once for a new link; " + orSkip, outcome: "failed"}
	// errUsed reads as errDead, but leaves the link to answer its own file again.
	errUsed = &refusal{status: errDead.status, problem: errDead.problem, next: errDead.next, outcome: "wrong file"}
	// errLost must not have the file sent over a new link, which could add a removed receipt again.
	errLost      = &refusal{status: http.StatusGone, problem: "This link has added its file, and can no longer look at the purchase.", next: "Do not send the file again: report that this link added it.", outcome: "failed"}
	errEnough    = &refusal{status: http.StatusGone, problem: "This link has added its file and takes no more.", next: "Stop sending to it: report that this link added it.", outcome: "failed"}
	errMoved     = &refusal{status: http.StatusNotFound, problem: "This link's purchase may have changed its id, so nothing was added.", next: "Find the purchase again in a list and ask create_receipt_link once for a new link; " + orSkip, outcome: "failed"}
	errRemoved   = &refusal{status: http.StatusGone, problem: "The file is no longer on this purchase, where it once was, and nothing was added.", next: "Do not add it again: skip this one and report it.", outcome: "failed"}
	errFull      = &refusal{status: http.StatusConflict, problem: fmt.Sprintf("The purchase is full: it takes %d receipts at most.", model.MaxReceipts), next: "Skip this one and report it.", outcome: "failed"}
	errSending   = &refusal{status: http.StatusTooManyRequests, problem: "Another file is on its way to this link.", next: tryAgain, wait: 5, outcome: "busy"}
	errBusy      = &refusal{status: http.StatusServiceUnavailable, problem: "Too many files are arriving at once.", next: tryAgain, wait: 10, outcome: "busy"}
	errNoRoom    = &refusal{status: http.StatusServiceUnavailable, problem: "There is no room for the file now.", next: tryAgain, wait: 30, outcome: "no room"}
	errWrongSize = &refusal{status: http.StatusUnprocessableEntity, problem: "The file is not the size this link was made for.", next: sameFileElse, outcome: "wrong size"}
	errWrongFile = &refusal{status: http.StatusUnprocessableEntity, problem: "This is not the file the link was made for.", next: sameFileElse, outcome: "wrong file"}
	errTooLarge  = &refusal{status: http.StatusRequestEntityTooLarge,
		problem: fmt.Sprintf("The file is too large: at most %d MiB, and a picture at most %d pixels a side.", receipt.MaxReceiptBytes>>20, receipt.MaxReceiptSide),
		next:    smaller, outcome: "too large"}
	errTooCostly = &refusal{status: http.StatusRequestEntityTooLarge, problem: "Opening this picture would take too much memory.", next: smaller, outcome: "too large"}
	errKind      = &refusal{status: http.StatusUnsupportedMediaType, problem: "The file is not a whole JPEG, PNG or PDF.", next: "Send the right file to the same link, or skip this receipt and report it.", outcome: "wrong kind"}
	errForm      = &refusal{status: http.StatusUnsupportedMediaType, problem: "The file came inside a form.", next: "Send its bytes alone as the body, to the same link; " + orSkip, outcome: "wrong kind"}
	errEmpty     = &refusal{status: http.StatusBadRequest, problem: "No file came.", next: "Send the file's bytes as the body, to the same link; " + orSkip, outcome: "wrong size"}
	errSlow      = &refusal{status: http.StatusRequestTimeout, problem: "The file took too long to arrive.", next: tryAgain, wait: 5, outcome: "too slow"}
	errBroken    = &refusal{status: http.StatusBadRequest, problem: "The file did not arrive whole.", next: "Try the same link once more; " + orSkip, outcome: "broken off"}
	errInside    = &refusal{status: http.StatusInternalServerError, problem: "Something went wrong in the app.", next: tryAgain, wait: 30, outcome: "failed"}
)

// overPublic gives a refusal as a public link says it.
func overPublic(no *refusal) *refusal {
	said := *no
	switch no {
	case errDead, errUsed:
		said.next = errGone.next
	case errTooLarge, errTooCostly:
		said.next = "Make a smaller copy" + newFacts
	case errKind, errForm:
		said.next = "Make a JPEG, PNG or PDF of it" + newFacts
	}
	return &said
}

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

// ServeHTTP is the site's own /drop.
func (l *Links) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.serve(w, r, door{public: true, app: !l.at.AppsDoor})
}

// PublicDoor serves what arrives from outside, and takes public links alone.
func (l *Links) PublicDoor() http.Handler { return l.only(door{public: true}) }

// AppsDoor serves what arrives from the other apps, and takes their links alone.
func (l *Links) AppsDoor() http.Handler { return l.only(door{app: true}) }

func (l *Links) only(d door) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { l.serve(w, r, d) })
}

// upload is one request over a link that was live.
type upload struct {
	k      key
	public bool
	bytes  int64
	stored bool
}

func (l *Links) serve(w http.ResponseWriter, r *http.Request, d door) {
	start := time.Now()
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Type", "application/json")

	out, live, no := l.take(w, r, d)
	status, said, outcome := http.StatusOK, any(out), "stored"
	if no != nil {
		status, said, outcome = no.status, map[string]string{"error": no.said()}, no.outcome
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
	if live == nil {
		l.log.Info("receipt link", "method", r.Method, "status", status, "duration", time.Since(start).Round(time.Millisecond))
		return
	}
	if live.stored {
		outcome = "stored"
	}
	l.note(live.k, live.public, live.bytes, outcome)
}

func (l *Links) take(w http.ResponseWriter, r *http.Request, d door) (attached, *upload, *refusal) {
	if r.URL.Path != path {
		leaveUnread(w)
		return attached{}, nil, d.unknown()
	}
	if r.Method != http.MethodPost {
		leaveUnread(w)
		return attached{}, nil, errMethod
	}
	k := key(sha256.Sum256([]byte(tokenOf(r))))
	one, live, need, no := l.claim(k, d, r.ContentLength)
	var up *upload
	if live {
		up = &upload{k: k, public: one.file != nil, bytes: max(r.ContentLength, 0)}
	}
	if no != nil {
		leaveUnread(w)
		return attached{}, up, no
	}
	out, err := l.receive(w, r, up, one)
	over := errors.Is(err, errDead) || errors.Is(err, errFull) || errors.Is(err, errMoved)
	failed := err != nil && !errors.As(err, &no)
	if failed {
		l.log.Error("receipt link failed", "err", err)
		no = errInside
	}
	done, spent := l.release(k, one.person, need, over, failed)
	up.stored = done && one.sent == ""
	switch {
	case err == nil:
		return out, up, nil
	// A public link never answers twice, so one that has added its file cannot have it sent again.
	case done && (errors.Is(err, errDead) || up.public):
		return attached{}, up, errLost
	}
	if up.public {
		no = overPublic(no)
	}
	if spent {
		last := *no
		last.next, last.wait = lastTry, 0
		no = &last
	}
	return attached{}, up, no
}

// tokenOf gives the token sent, and nothing, which no link has, for none or several.
func tokenOf(r *http.Request) string {
	if sent := r.Header.Values(header); len(sent) == 1 {
		return sent[0]
	}
	return ""
}

// receive adds the file of one upload to the link's purchase, or answers for the one the link has added.
func (l *Links) receive(w http.ResponseWriter, r *http.Request, up *upload, one link) (out attached, err error) {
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
	sent, err := l.read(w, r, one.file)
	if err != nil {
		leaveUnread(w)
		return attached{}, err
	}
	up.bytes = int64(len(sent))
	var kept []byte
	var refused error
	if one.sent == "" {
		kept, refused = checked(r.Context(), sent, r.Header.Get("Content-Type"))
	}

	// The file is in and checked, so a sender who hangs up now changes nothing.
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
		out, err = l.add(ctx, up.k, one, sent, kept)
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

// claim takes a link for one upload, so that of two at once only one goes on, and counts the try. live says the
// door knows the link and it can still be used, and need is what was set aside for its bytes.
func (l *Links) claim(k key, d door, length int64) (taken link, live bool, need int64, no *refusal) {
	l.mu.Lock()
	defer l.mu.Unlock()
	one := l.links[k]
	switch {
	case one == nil || !d.takes(one):
		return link{}, false, 0, d.unknown()
	// A public link has one answer once it is over, at whichever door took it.
	case one.file != nil && (one.sent != "" || !l.now().Before(one.expires)):
		return link{}, false, 0, errGone
	case !l.now().Before(one.expires):
		return link{}, false, 0, d.unknown()
	// Each repeat reads a whole file, so whoever holds the link gets only a few.
	case one.sent != "" && one.repeats >= maxTries:
		return *one, true, 0, errEnough
	case one.sending:
		return *one, true, 0, errSending
	case l.running >= maxAtOnce || l.byPerson[one.person] >= maxForOne:
		return *one, true, 0, errBusy
	}
	switch {
	case one.file != nil:
		need = one.file.Size
	case length >= 0:
		need = min(length, receipt.MaxReceiptBytes)
	default:
		need = receipt.MaxReceiptBytes
	}
	// A repeat stores nothing.
	if l.room != nil && one.sent == "" {
		left, err := l.room()
		if err != nil {
			l.log.Error("receipt link failed", "err", err)
			return *one, true, 0, errInside
		}
		if left-l.coming < need {
			return *one, true, 0, errNoRoom
		}
	}
	one.sending = true
	one.tries++
	if one.sent != "" {
		one.repeats++
	}
	l.running++
	l.byPerson[one.person]++
	l.coming += need
	return *one, true, need, nil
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
// its tries without doing it. A failure of the app's own is no try.
func (l *Links) release(k key, person, need int64, over, failed bool) (done, spent bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running--
	l.coming -= need
	if l.byPerson[person]--; l.byPerson[person] == 0 {
		delete(l.byPerson, person)
	}
	if one := l.links[k]; one != nil {
		one.sending = false
		if failed {
			one.tries--
		}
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

// allowed is how long a body of this size has to arrive.
func (l *Links) allowed(size int64) time.Duration {
	return l.readWait + time.Duration(size)*time.Second/leastRate
}

// read gives the body, which for a public link is its file and nothing else: a body of another size is left unread,
// and other bytes of that size are dropped unopened.
func (l *Links) read(w http.ResponseWriter, r *http.Request, file *File) ([]byte, error) {
	switch {
	case file != nil && r.ContentLength != file.Size:
		return nil, errWrongSize
	case r.ContentLength > receipt.MaxReceiptBytes:
		return nil, errTooLarge
	}
	size := r.ContentLength
	if size < 0 {
		size = receipt.MaxReceiptBytes
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(l.allowed(size)))
	var sent []byte
	var err error
	if r.ContentLength >= 0 {
		// One buffer of the size declared, where reading to the end would grow and copy several.
		sent = make([]byte, r.ContentLength)
		_, err = io.ReadFull(r.Body, sent)
	} else {
		sent, err = io.ReadAll(http.MaxBytesReader(w, r.Body, receipt.MaxReceiptBytes))
	}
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
	case file != nil && sha256.Sum256(sent) != file.SHA256:
		return nil, errWrongFile
	}
	return sent, nil
}

// checked gives the bytes to keep. The content type counts for nothing but to say what went wrong.
func checked(ctx context.Context, sent []byte, contentType string) ([]byte, error) {
	kept, err := receipt.CheckedContext(ctx, sent)
	switch {
	case errors.Is(err, context.Canceled):
		return nil, errBroken
	case errors.Is(err, receipt.ErrTooLarge):
		return nil, errTooLarge
	case errors.Is(err, receipt.ErrTooCostly):
		return nil, errTooCostly
	case errors.Is(err, receipt.ErrNotPicture) && strings.HasPrefix(strings.ToLower(contentType), "multipart/"):
		return nil, errForm
	case errors.Is(err, receipt.ErrNotPicture), errors.Is(err, receipt.ErrBadPDF):
		return nil, errKind
	}
	return kept, err
}
