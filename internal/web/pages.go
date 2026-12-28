package web

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
)

// The page's files are taken by kind. The made-up answers in static/states are for the development
// program alone and must never be packed.
//
//go:embed static/*.html static/*.css static/*.js static/*.webmanifest static/*.png static/fonts
var files embed.FS

type file struct {
	body []byte
	kind string
	hash string
}

var kinds = map[string]string{
	".css":         "text/css; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".woff2":       "font/woff2",
	".txt":         "text/plain; charset=utf-8",
	".png":         "image/png",
	".webmanifest": "application/manifest+json",
}

// assets are the files under /static/, by their path. The two pages are served at their own addresses only.
var assets, indexPage, setupHTML = load()

// load reads the files and names each one, in the pages and the sheets, by the hash of what it holds. An
// address that says the hash is kept without asking again, so a changed file must get another one.
func load() (map[string]file, []byte, []byte) {
	all := make(map[string]file)
	add := func(name, kind string, body []byte) {
		sum := sha256.Sum256(body)
		all[name] = file{body: body, kind: kind, hash: hex.EncodeToString(sum[:12])}
	}
	sheets := make(map[string][]byte)
	err := fs.WalkDir(files, "static", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		kind, ok := kinds[path.Ext(name)]
		if !ok {
			return nil
		}
		body, err := files.ReadFile(name)
		if path.Ext(name) == ".css" {
			sheets["/"+name] = body
		} else {
			add("/"+name, kind, body)
		}
		return err
	})
	index, err1 := files.ReadFile("static/index.html")
	setup, err2 := files.ReadFile("static/setup.html")
	if err := errors.Join(err, err1, err2); err != nil {
		panic(err)
	}
	// A sheet names its fonts from where it lies, and has its own hash only once they are named.
	for name, body := range sheets {
		for font, f := range all {
			from := strings.TrimPrefix(font, "/static/")
			body = bytes.ReplaceAll(body, []byte("url("+from+")"), []byte("url("+from+"?v="+f.hash+")"))
		}
		add(name, kinds[".css"], body)
	}
	// An iPhone asks for this icon without the sign-in and would be refused, so each page carries it.
	const icon = "/static/apple-touch-icon.png"
	carried := "data:image/png;base64," + base64.StdEncoding.EncodeToString(all[icon].body)
	for _, page := range []*[]byte{&index, &setup} {
		*page = bytes.Replace(*page, []byte(icon), []byte(carried), 1)
		for name, f := range all {
			*page = bytes.ReplaceAll(*page, []byte(`"`+name+`"`), []byte(`"`+name+`?v=`+f.hash+`"`))
		}
	}
	return all, index, setup
}

func writePage(w http.ResponseWriter, page []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
}

// refuse answers a page that is not this person's with the same empty 403 as a missing proof.
func refuse(w http.ResponseWriter) { w.WriteHeader(http.StatusForbidden) }

func (s *server) pageFailed(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, errStranger) {
		refuse(w)
		return
	}
	s.log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	http.Error(w, "Something went wrong. Try again in a moment.", http.StatusInternalServerError)
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	c, err := s.caller(r, access.Site)
	switch {
	case err != nil:
		s.pageFailed(w, r, err)
		return
	case !c.claimed:
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	case !c.known:
		refuse(w)
		return
	case c.Admin:
		back, err := s.back(r)
		if err != nil {
			s.pageFailed(w, r, err)
			return
		}
		if back == "/setup" {
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
			return
		}
	}
	writePage(w, indexPage)
}

// setupPage is for anyone until the site is claimed, and then for the admin until setup is done.
func (s *server) setupPage(w http.ResponseWriter, r *http.Request) {
	c, err := s.caller(r, access.Site)
	switch {
	case err != nil:
		s.pageFailed(w, r, err)
		return
	case !c.claimed:
	case !c.known:
		refuse(w)
		return
	case !c.Admin:
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	default:
		back, err := s.back(r)
		if err != nil {
			s.pageFailed(w, r, err)
			return
		}
		if back == "/" {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
	}
	writePage(w, setupHTML)
}

// static serves the page's own files. They hold nothing personal, so the browser may keep them.
func (s *server) static(w http.ResponseWriter, r *http.Request) { s.serveAsset(w, r, r.URL.Path) }

// serviceWorker is served at the root so that its scope is the whole site. The browser's fetch of it carries
// the sign-in cookie, so it stays behind the same check as the other files.
func (s *server) serviceWorker(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Service-Worker-Allowed", "/")
	s.serveAsset(w, r, "/static/sw.js")
}

func (s *server) manifest(w http.ResponseWriter, r *http.Request) {
	s.serveAsset(w, r, "/static/manifest.webmanifest")
}

func (s *server) serveAsset(w http.ResponseWriter, r *http.Request, name string) {
	c, err := s.caller(r, access.Site)
	switch {
	case err != nil:
		s.pageFailed(w, r, err)
		return
	case c.claimed && !c.known:
		refuse(w)
		return
	}
	f, ok := assets[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", f.kind)
	// Only the file's own hash is kept for good: a page from before an update or a rollback must not pin what
	// is served now under its address. The two files at the root are asked for every time.
	keep := "private, no-cache"
	if r.URL.Path == name && r.URL.Query().Get("v") == f.hash {
		keep = "private, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", keep)
	w.Header().Set("ETag", `"`+f.hash+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(f.body))
}

// admitted lets the admin alone through the two /connect pages, with the proof for that part.
func (s *server) admitted(w http.ResponseWriter, r *http.Request) bool {
	c, err := s.caller(r, access.Connect)
	switch {
	case err != nil:
		s.pageFailed(w, r, err)
	case !c.known || !c.Admin:
		refuse(w)
	default:
		return true
	}
	return false
}

// connectStart sends the admin to the bank's approval page, for the state POST /api/connect gave.
func (s *server) connectStart(w http.ResponseWriter, r *http.Request) {
	if !s.admitted(w, r) {
		return
	}
	address, err := s.reader.Start(r.Context(), r.URL.Query().Get("state"))
	if err == nil {
		if u, bad := url.Parse(address); bad == nil && u.Scheme == "https" && u.Host != "" {
			http.Redirect(w, r, u.String(), http.StatusSeeOther)
			return
		}
	}
	s.returnTo(w, r, "failed")
}

// connectReturn is where the bank leads back. Its one-time code is never logged nor put in an error.
func (s *server) connectReturn(w http.ResponseWriter, r *http.Request) {
	if !s.admitted(w, r) {
		return
	}
	q := r.URL.Query()
	code := q.Get("code")
	if q.Get("error") != "" {
		code = ""
	}
	added, err := s.reader.Finish(r.Context(), q.Get("state"), code, visitor(r))
	result := "done"
	switch {
	case errors.Is(err, model.ErrNotApproved):
		result = "cancelled"
	case errors.Is(err, model.ErrNoAccount):
		result = "no-account"
	case err != nil:
		result = "failed"
	case added:
		result = "added"
	}
	// Only access_denied is the person saying no; any other error is the bank failing.
	if e := q.Get("error"); e != "" && e != "access_denied" {
		result = "failed"
	}
	s.returnTo(w, r, result)
}

func (s *server) returnTo(w http.ResponseWriter, r *http.Request, result string) {
	back, err := s.back(r)
	if err != nil {
		s.pageFailed(w, r, err)
		return
	}
	http.Redirect(w, r, back+"?"+url.Values{"connect": {result}}.Encode(), http.StatusSeeOther)
}
