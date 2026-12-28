package web

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

const (
	keptForAYear = "private, max-age=31536000, immutable"
	askedAgain   = "private, no-cache"
)

func versionOf(w *httptest.ResponseRecorder) string {
	sum := sha256.Sum256(w.Body.Bytes())
	return hex.EncodeToString(sum[:12])
}

// wantKept asks for an address and checks that its v is the hash of what it serves.
func wantKept(t *testing.T, s *site, email, address string) string {
	t.Helper()
	u, err := url.Parse(address)
	must(t, err)
	w := s.do(t, "GET", address, email, "")
	if w.Code != http.StatusOK {
		t.Errorf("%s gave %d", address, w.Code)
		return ""
	}
	if v := u.Query().Get("v"); v != versionOf(w) {
		t.Errorf("%s: the file's hash is %s", address, versionOf(w))
	}
	if got := w.Header().Get("Cache-Control"); got != keptForAYear {
		t.Errorf("%s: Cache-Control is %q", address, got)
	}
	return w.Body.String()
}

func TestBothPagesNameEveryFileByItsContent(t *testing.T) {
	t.Parallel()
	app := household(t)
	app.setUp(t)
	named := regexp.MustCompile(`/static/[^"' )]*`)
	preloaded := regexp.MustCompile(`rel="preload"\s+href="([^"]*)"`)
	inSheet := regexp.MustCompile(`url\(['"]?([^'")]*)`)
	for _, page := range []struct {
		s           *site
		path, email string
	}{{app, "/", sam}, {newSite(t), "/setup", stranger}} {
		body := page.s.do(t, "GET", page.path, page.email, "").Body.String()
		addresses := named.FindAllString(body, -1)
		if len(addresses) < 5 {
			t.Fatalf("%s names only %v", page.path, addresses)
		}
		fonts := map[string]bool{}
		for _, address := range addresses {
			content := wantKept(t, page.s, page.email, address)
			sheet, err := url.Parse(address)
			must(t, err)
			if !strings.HasSuffix(sheet.Path, ".css") {
				continue
			}
			for _, found := range inSheet.FindAllStringSubmatch(content, -1) {
				if strings.HasPrefix(found[1], "data:") || strings.HasPrefix(found[1], "#") {
					continue
				}
				ref, err := url.Parse(found[1])
				must(t, err)
				to := sheet.ResolveReference(ref).String()
				wantKept(t, page.s, page.email, to)
				fonts[to] = true
			}
		}
		links := preloaded.FindAllStringSubmatch(body, -1)
		if len(links) == 0 {
			t.Errorf("%s preloads nothing", page.path)
		}
		// A preload under another address than the sheet's would fetch the font twice.
		for _, link := range links {
			if !fonts[link[1]] {
				t.Errorf("%s preloads %s, which no sheet asks for", page.path, link[1])
			}
		}
	}
}

func TestOnlyAFilesOwnHashIsKeptWithoutAsking(t *testing.T) {
	t.Parallel()
	s := household(t)
	own := func(path string) string { return versionOf(s.do(t, "GET", path, sam, "")) }
	kit := own("/static/kit.js")
	for address, want := range map[string]string{
		"/static/kit.js?v=" + kit:                                 keptForAYear,
		"/static/kit.js":                                          askedAgain,
		"/static/kit.js?v=":                                       askedAgain,
		"/static/kit.js?v=" + own("/sw.js"):                       askedAgain,
		"/static/kit.js?v=" + kit[:8]:                             askedAgain,
		"/sw.js?v=" + own("/sw.js"):                               askedAgain,
		"/manifest.webmanifest?v=" + own("/manifest.webmanifest"): askedAgain,
	} {
		w := s.do(t, "GET", address, sam, "")
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != want || w.Header().Get("ETag") == "" {
			t.Errorf("%s: %d, Cache-Control %q, ETag %q, want %q", address, w.Code, w.Header().Get("Cache-Control"), w.Header().Get("ETag"), want)
		}
	}
	if w := s.do(t, "GET", "/static/kit.js?v="+kit, stranger, ""); w.Code != http.StatusForbidden || w.Header().Get("Cache-Control") == keptForAYear {
		t.Errorf("a stranger with the hash got %d, %q", w.Code, w.Header().Get("Cache-Control"))
	}
}
