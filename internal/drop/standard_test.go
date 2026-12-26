package drop

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// public makes a public link for exactly these bytes.
func (a *app) public(purchase, content string) string {
	a.t.Helper()
	way, _, err := a.links.Make(1, purchase, a.what, "Till receipt", &File{Size: int64(len(content)), SHA256: sha256.Sum256([]byte(content))})
	if err != nil {
		a.t.Fatal(err)
	}
	return way.URL
}

// through gives one upload to a door and wants this answer, and returns the wait it asks for.
func (a *app) through(door http.Handler, link string, body io.Reader, status int, says string) (wait string) {
	a.t.Helper()
	_, token, _ := strings.Cut(link, "#")
	r := httptest.NewRequest(http.MethodPost, path, body)
	r.Header.Set(header, token)
	w := httptest.NewRecorder()
	door.ServeHTTP(w, r)
	if w.Code != status || !strings.Contains(w.Body.String(), says) {
		a.t.Errorf("got %d %s, want %d saying %q", w.Code, w.Body, status, says)
	}
	return w.Header().Get("Retry-After")
}

func (a *app) put(link, body string, status int, says string) string {
	a.t.Helper()
	return a.through(a.links, link, strings.NewReader(body), status, says)
}

// costly is the start of a PNG that says it takes more memory to open than one may.
func costly() string {
	head := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32([]byte("IHDR"), 3200), 3200)
	head = append(head, 16, 6, 0, 0, 1) // 16 bits, four channels, interlaced
	chunk := binary.BigEndian.AppendUint32(nil, 13)
	chunk = binary.BigEndian.AppendUint32(append(chunk, head...), crc32.ChecksumIEEE(head))
	return "\x89PNG\r\n\x1a\n" + string(chunk)
}

const (
	lookFirst = "Look with get_purchase whether the file is there."
	forAnew   = "send the same file"
)

// What a link takes and refuses, what counts as one of its tries, what it holds while a file arrives, and what
// its log lines say.
func TestWhatAnUploadLinkTakesRefusesAndLogs(t *testing.T) {
	t.Parallel()
	for name, check := range map[string]func(*testing.T, *app){
		"bound size": func(t *testing.T, a *app) {
			link := a.public("p", pdf)
			for _, body := range []io.Reader{strings.NewReader(pdf + "more"), strings.NewReader(pdf[1:]), io.MultiReader(strings.NewReader(pdf))} {
				a.through(a.links, link, body, http.StatusUnprocessableEntity, "not the size this link was made for")
			}
			a.put(link, pdf, http.StatusOK, `"kind":"pdf"`)

			// Another size is answered with none of the body read.
			_, token, _ := strings.Cut(a.public("q", pdf), "#")
			r := httptest.NewRequest(http.MethodPost, path, unread{t})
			r.Header.Set(header, token)
			r.ContentLength = 1000
			w := httptest.NewRecorder()
			a.links.ServeHTTP(w, r)
			if w.Code != http.StatusUnprocessableEntity {
				t.Errorf("got %d %s", w.Code, w.Body)
			}
		},
		"bound file": func(t *testing.T, a *app) {
			link := a.public("p", pdf)
			// Not even what says it is a form or no picture: other bytes are never opened.
			same := strings.Repeat("x", len(pdf))
			a.put(link, same, http.StatusUnprocessableEntity, "not the file the link was made for")
			if a.count("p") != 0 {
				t.Errorf("kept %v", a.kept)
			}
			a.put(link, pdf, http.StatusOK, `"already_there":false`)
		},
		"given back": func(t *testing.T, a *app) {
			notOne := "GIF89a"
			a.put(a.public("p", notOne), notOne, http.StatusUnsupportedMediaType, "Make a JPEG, PNG or PDF of it and ask create_receipt_link once for a new link with its size and SHA-256")
			a.put(a.public("p", costly()), costly(), http.StatusRequestEntityTooLarge, "Make a smaller copy and ask create_receipt_link once for a new link")
			link := a.link("p")
			a.put(link, costly(), http.StatusRequestEntityTooLarge, "Send a smaller copy to the same link")
			// A failure of the app's own is no try.
			a.set(func() { a.fail = io.ErrClosedPipe })
			for range maxTries + 1 {
				a.put(link, pdf, http.StatusInternalServerError, "try the same link again")
			}
			a.set(func() { a.fail = nil })
			a.put(link, pdf, http.StatusOK, "")
		},
		"five tries": func(_ *testing.T, a *app) {
			link := a.public("p", pdf)
			for range maxTries - 1 {
				a.put(link, strings.Repeat("x", len(pdf)), http.StatusUnprocessableEntity, "Send that very file")
			}
			a.put(link, strings.Repeat("x", len(pdf)), http.StatusUnprocessableEntity, "That was this link's last try")
			a.put(link, pdf, http.StatusNotFound, "create_receipt_link")
		},
		"stored once": func(t *testing.T, a *app) {
			link := a.public("p", pdf)
			a.put(link, pdf, http.StatusOK, `"already_there":false`)
			a.put(link, pdf, http.StatusNotFound, lookFirst)
			// One for another app answers its own file again, as ever.
			link = a.link("p")
			a.put(link, pdf, http.StatusOK, `"already_there":true`)
			a.put(link, pdf, http.StatusOK, `"already_there":true`)
			if a.count("p") != 1 {
				t.Errorf("%d receipts", a.count("p"))
			}
		},
		"late": func(_ *testing.T, a *app) {
			public, lateOne, forApps, lateApps := a.public("a", pdf), a.public("b", pdf), a.link("c"), a.link("d")
			a.set(func() { a.now = a.now.Add(PublicLife - time.Second) })
			a.put(public, pdf, http.StatusOK, "")
			a.set(func() { a.now = a.now.Add(time.Second) })
			a.put(lateOne, pdf, http.StatusNotFound, lookFirst)
			a.set(func() { a.now = a.now.Add(AppLife - PublicLife - time.Second) })
			a.put(forApps, pdf, http.StatusOK, "")
			a.set(func() { a.now = a.now.Add(time.Second) })
			a.put(lateApps, pdf, http.StatusNotFound, forAnew)
		},
		"wrong door": func(t *testing.T, a *app) {
			public, forApps := a.public("p", pdf), a.link("p")
			for range maxTries + 1 {
				a.through(a.links.PublicDoor(), forApps, strings.NewReader(pdf), http.StatusNotFound, lookFirst)
				a.through(a.links.AppsDoor(), public, strings.NewReader(pdf), http.StatusNotFound, forAnew)
			}
			// With a door of their own, the apps' links are not taken at the site's address either.
			a.links.at.AppsDoor = true
			a.put(forApps, pdf, http.StatusNotFound, lookFirst)
			a.put(public, pdf, http.StatusOK, "")
			a.through(a.links.AppsDoor(), forApps, strings.NewReader(pdf), http.StatusOK, `"already_there":true`)
			a.through(a.links.PublicDoor(), a.public("q", pdf), strings.NewReader(pdf), http.StatusOK, "")
		},
		"busy": func(_ *testing.T, a *app) {
			both := door{public: true, app: true}
			taken := []key{}
			for i := range maxForOne {
				link := a.link("p")
				if i%2 == 0 {
					link = a.public("p", pdf)
				}
				_, token, _ := strings.Cut(link, "#")
				k := key(sha256.Sum256([]byte(token)))
				if _, _, _, no := a.links.claim(k, both, int64(len(pdf))); no != nil {
					a.t.Fatal(no)
				}
				taken = append(taken, k)
			}
			link := a.public("p", pdf)
			for range maxTries + 1 {
				if wait := a.put(link, pdf, http.StatusServiceUnavailable, "the same link"); wait != "10" {
					a.t.Errorf("Retry-After is %q", wait)
				}
			}
			another, _, err := a.links.Make(2, "q", "", "", nil)
			if err != nil {
				a.t.Fatal(err)
			}
			a.put(another.URL, pdf, http.StatusOK, "")
			a.links.release(taken[0], 1, int64(len(pdf)), false, false)
			a.put(link, pdf, http.StatusOK, "")
		},
		"no room": func(t *testing.T, a *app) {
			size := int64(len(pdf))
			link, other := a.public("p", pdf), a.public("q", pdf)
			a.links.room = func() (int64, error) { return size - 1, nil }
			for range maxTries + 1 {
				if wait := a.put(link, pdf, http.StatusServiceUnavailable, "no room"); wait != "30" {
					t.Errorf("Retry-After is %q", wait)
				}
			}
			// What is already on its way leaves less.
			a.links.room = func() (int64, error) { return 2*size - 1, nil }
			_, token, _ := strings.Cut(other, "#")
			k := key(sha256.Sum256([]byte(token)))
			if _, _, _, no := a.links.claim(k, door{public: true}, size); no != nil {
				t.Fatal(no)
			}
			a.put(link, pdf, http.StatusServiceUnavailable, "no room")
			a.links.release(k, 1, size, false, false)
			a.put(link, pdf, http.StatusOK, "")
		},
		"slow": func(t *testing.T, a *app) {
			for size, want := range map[int64]time.Duration{0: 30 * time.Second, 1 << 20: 34 * time.Second, 3 << 20: 42 * time.Second} {
				if got := a.links.allowed(size); got != want {
					t.Errorf("%d bytes have %v, want %v", size, got, want)
				}
			}
		},
		"cleared": func(t *testing.T, a *app) {
			a.put(a.public("p", pdf), pdf, http.StatusOK, "")
			a.put(a.link("p"), "", http.StatusBadRequest, "No file came.")
			if l := a.links; l.running != 0 || l.coming != 0 || len(l.byPerson) != 0 {
				t.Errorf("after the uploads %d, %d bytes and %v are still held", l.running, l.coming, l.byPerson)
			}
			before := a.link("p")
			a.links = New(Address{}, a.reach, a, slog.New(slog.DiscardHandler))
			a.put(before, pdf, http.StatusNotFound, "create_receipt_link")
		},
		"log": func(t *testing.T, a *app) {
			public := a.public("p", pdf)
			forApps := a.link("p")
			a.put(public, pdf+"x", http.StatusUnprocessableEntity, "")
			a.put(public, strings.Repeat("x", len(pdf)), http.StatusUnprocessableEntity, "")
			a.put(public, pdf, http.StatusOK, "")
			a.put(forApps, "GIF89a", http.StatusUnsupportedMediaType, "")
			a.put(public, pdf, http.StatusNotFound, "")

			lines := regexp.MustCompile(`msg="upload link" link=([0-9a-f]{12}) kind=(\w+) bytes=(\d+) outcome=("[^"]*"|\w+)`).FindAllStringSubmatch(a.log.String(), -1)
			got := []string{}
			for _, line := range lines {
				got = append(got, strings.Join(line[2:], " "))
			}
			size := strconv.Itoa(len(pdf))
			want := []string{
				"public " + size + " made", "app 0 made", "public " + strconv.Itoa(len(pdf)+1) + ` "wrong size"`,
				"public " + size + ` "wrong file"`, "public " + size + " stored", `app 6 "wrong kind"`,
			}
			if !slices.Equal(got, want) {
				t.Errorf("the log says %q, want %q", got, want)
			}
			_, token, _ := strings.Cut(public, "#")
			sum := sha256.Sum256([]byte(token))
			file := sha256.Sum256([]byte(pdf))
			for _, secret := range []string{token, "Till receipt", hex.EncodeToString(file[:])} {
				if strings.Contains(a.log.String(), secret) {
					t.Errorf("the log holds %q", secret)
				}
			}
			if len(lines) > 0 && lines[0][1] != hex.EncodeToString(sum[:6]) {
				t.Errorf("the link is told apart by %s", lines[0][1])
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check(t, newApp(t))
		})
	}
}

// unread is a body that must not be asked for.
type unread struct{ t *testing.T }

func (u unread) Read([]byte) (int, error) {
	u.t.Error("the body was read")
	return 0, io.EOF
}
