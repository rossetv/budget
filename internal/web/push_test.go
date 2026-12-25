package web

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/push"
	"github.com/rossetv/budget/internal/view"
)

const (
	endpointA = "https://fcm.googleapis.com/fcm/send/device-a"
	endpointB = "https://updates.push.services.mozilla.com/wpush/v2/device-b"
)

func subscription(endpoint, kinds string) string {
	return `{"endpoint":"` + endpoint + `","keys":{"p256dh":"pk","auth":"au"},"kinds":` + kinds + `}`
}

func withKey(t *testing.T, s *site, key *push.Key) {
	t.Helper()
	h, err := New(Parts{
		Store: s.store, Reader: s.reader, View: view.New(s.store, func() time.Time { return noon }, view.WithFX(s.rates)),
		Rates: s.rates, Access: access.New(team, audiences), Site: siteURL, Code: code,
		Log: slog.New(slog.NewTextHandler(s.logs, nil)), PushKey: key,
	})
	must(t, err)
	s.h = h
}

// pushSite is a household whose handler holds a push key.
func pushSite(t *testing.T) (*site, string) {
	t.Helper()
	s := household(t)
	s.setUp(t)
	key, err := push.LoadOrCreateKey(t.TempDir())
	must(t, err)
	withKey(t, s, key)
	return s, key.PublicKey()
}

func TestTheWorkerAndManifestAreServedWithTheirHeaders(t *testing.T) {
	t.Parallel()
	s := household(t)
	s.setUp(t)
	w := s.do(t, "GET", "/sw.js", sam, "")
	h := w.Header()
	if w.Code != 200 || h.Get("Content-Type") != "text/javascript; charset=utf-8" ||
		h.Get("Service-Worker-Allowed") != "/" || !strings.Contains(h.Get("Cache-Control"), "no-cache") {
		t.Errorf("sw.js: %d %v", w.Code, h)
	}
	w = s.do(t, "GET", "/manifest.webmanifest", sam, "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/manifest+json" {
		t.Errorf("manifest: %d %v", w.Code, w.Header())
	}
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil || m["display"] != "standalone" {
		t.Errorf("manifest body %q", w.Body.String())
	}
	for _, p := range []string{"/sw.js", "/manifest.webmanifest"} {
		wantEmptyForbidden(t, s.do(t, "GET", p, stranger, ""))
	}
}

// wantIcon fetches an icon as this person and checks that it is a square PNG, of this size if one is given.
func wantIcon(t *testing.T, s *site, path, email, size string) {
	t.Helper()
	w := s.do(t, "GET", path, email, "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Errorf("%s answered %d %q", path, w.Code, w.Header().Get("Content-Type"))
		return
	}
	icon, err := png.DecodeConfig(w.Body)
	got := fmt.Sprintf("%dx%d", icon.Width, icon.Height)
	if err != nil || icon.Width != icon.Height || size != "" && got != size {
		t.Errorf("%s is %s, want %s: %v", path, got, size, err)
	}
}

// Before the site is claimed the setup page is open to whoever reaches it, and so are its icons.
func TestEveryInstalledIconIsServedAtItsSize(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	var m struct {
		Icons []struct{ Src, Sizes string }
	}
	must(t, json.Unmarshal(s.do(t, "GET", "/manifest.webmanifest", stranger, "").Body.Bytes(), &m))
	if len(m.Icons) == 0 {
		t.Fatal("the manifest lists no icon")
	}
	for _, i := range m.Icons {
		wantIcon(t, s, i.Src, stranger, i.Sizes)
	}
}

func TestBothPagesHaveATabIcon(t *testing.T) {
	t.Parallel()
	app := household(t)
	app.setUp(t)
	link := regexp.MustCompile(`<link rel="icon"[^>]* href="([^"]+)"`)
	for _, page := range []struct {
		s           *site
		path, email string
	}{{app, "/", sam}, {newSite(t), "/setup", stranger}} {
		body := page.s.do(t, "GET", page.path, page.email, "").Body.String()
		found := link.FindStringSubmatch(body)
		if found == nil {
			t.Errorf("%s has no tab icon", page.path)
			continue
		}
		wantIcon(t, page.s, found[1], page.email, "")
	}
}

// An iPhone asks for the Home Screen icon without the sign-in, so an address there would be refused.
func TestBothPagesCarryTheHomeScreenIcon(t *testing.T) {
	t.Parallel()
	app := household(t)
	app.setUp(t)
	for _, page := range []struct {
		s           *site
		path, email string
	}{{app, "/", sam}, {newSite(t), "/setup", stranger}} {
		w := page.s.do(t, "GET", page.path, page.email, "")
		_, rest, _ := strings.Cut(w.Body.String(), `<link rel="apple-touch-icon" href="data:image/png;base64,`)
		encoded, _, _ := strings.Cut(rest, `"`)
		body, err := base64.StdEncoding.DecodeString(encoded)
		must(t, err)
		icon, err := png.DecodeConfig(bytes.NewReader(body))
		if err != nil || icon.Width != 180 || icon.Height != 180 {
			t.Errorf("%s: the icon is %dx%d: %v", page.path, icon.Width, icon.Height, err)
		}
		if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self' blob: data:;") {
			t.Errorf("%s: the policy %q refuses the icon", page.path, csp)
		}
	}
}

func TestThePolicyAllowsTheManifestAndWorkerFromTheSiteOnly(t *testing.T) {
	t.Parallel()
	s := household(t)
	csp := s.do(t, "GET", "/api/profile", sam, "").Header().Get("Content-Security-Policy")
	for _, want := range []string{"manifest-src 'self'", "worker-src 'self'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("the policy %q lacks %s", csp, want)
		}
	}
}

func TestAPushDeviceNeedsAKnownServiceAndSaneKinds(t *testing.T) {
	t.Parallel()
	s, _ := pushSite(t)
	for name, body := range map[string]string{
		"http":     subscription("http://fcm.googleapis.com/x", "[1]"),
		"foreign":  subscription("https://evil.example.test/x", "[1]"),
		"no kinds": subscription(endpointA, "[]"),
		"bad kind": subscription(endpointA, "[7]"),
	} {
		if w := s.do(t, "PUT", "/api/push", sam, body); w.Code != http.StatusBadRequest {
			t.Errorf("%s answered %d", name, w.Code)
		}
	}
	if w := s.do(t, "PUT", "/api/push", sam, subscription(endpointA, "[1,5]")); w.Code != http.StatusNoContent {
		t.Fatalf("a member's device answered %d", w.Code)
	}
}

func TestAnotherPersonTakingAnEndpointReplacesTheRow(t *testing.T) {
	t.Parallel()
	s, key := pushSite(t)
	s.do(t, "PUT", "/api/push", alex, subscription(endpointA, "[1,2]"))
	s.do(t, "PUT", "/api/push", sam, subscription(endpointA, "[3]"))
	if ds, _ := s.store.PushDevices(t.Context(), s.alex.ID); len(ds) != 0 {
		t.Errorf("Alex still holds %d", len(ds))
	}
	ds, _ := s.store.PushDevices(t.Context(), s.sam.ID)
	if len(ds) != 1 || ds[0].Kinds != 1<<2 || ds[0].ServerKey != key {
		t.Errorf("Sam holds %+v", ds)
	}
}

func TestDeleteOnlyRemovesMyOwnDevice(t *testing.T) {
	t.Parallel()
	s, _ := pushSite(t)
	s.do(t, "PUT", "/api/push", alex, subscription(endpointA, "[1]"))
	s.do(t, "DELETE", "/api/push", sam, `{"endpoint":"`+endpointA+`"}`)
	if ds, _ := s.store.PushDevices(t.Context(), s.alex.ID); len(ds) != 1 {
		t.Fatal("Sam removed Alex's device")
	}
	if w := s.do(t, "DELETE", "/api/push", alex, `{"endpoint":"`+endpointA+`"}`); w.Code != http.StatusNoContent {
		t.Fatalf("answered %d", w.Code)
	}
	if ds, _ := s.store.PushDevices(t.Context(), s.alex.ID); len(ds) != 0 {
		t.Error("the device stayed")
	}
}

func TestCheckAnswersForMineAndDropsAnotherPersonsRow(t *testing.T) {
	t.Parallel()
	s, _ := pushSite(t)
	s.do(t, "PUT", "/api/push", alex, subscription(endpointA, "[2,4]"))
	check := func(email string) (out struct {
		Mine       bool  `json:"mine"`
		Kinds      []int `json:"kinds"`
		KeyMatches bool  `json:"keyMatches"`
	}) {
		w := s.do(t, "POST", "/api/push/check", email, `{"endpoint":"`+endpointA+`"}`)
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
			t.Fatalf("check answered %d %q", w.Code, w.Body.String())
		}
		return out
	}
	if got := check(alex); !got.Mine || !got.KeyMatches || len(got.Kinds) != 2 || got.Kinds[0] != 2 || got.Kinds[1] != 4 {
		t.Errorf("own check %+v", got)
	}
	if got := check(sam); got.Mine {
		t.Errorf("Sam's check says mine %+v", got)
	}
	if ds, _ := s.store.PushDevices(t.Context(), s.alex.ID); len(ds) != 0 {
		t.Error("Alex's row was kept")
	}
}

func TestTheLatePlanKindIsKeptAndGivenBack(t *testing.T) {
	t.Parallel()
	s, _ := pushSite(t)
	if w := s.do(t, "PUT", "/api/push", sam, subscription(endpointA, "[6]")); w.Code != http.StatusNoContent {
		t.Fatalf("answered %d", w.Code)
	}
	w := s.do(t, "POST", "/api/push/check", sam, `{"endpoint":"`+endpointA+`"}`)
	if !strings.Contains(w.Body.String(), `"kinds":[6]`) {
		t.Errorf("answered %q", w.Body.String())
	}
}

func TestAKeyThatIsNotTheCurrentOneDoesNotMatch(t *testing.T) {
	t.Parallel()
	s, _ := pushSite(t)
	s.do(t, "PUT", "/api/push", sam, subscription(endpointB, "[1]"))
	other, err := push.LoadOrCreateKey(t.TempDir())
	must(t, err)
	withKey(t, s, other)
	w := s.do(t, "POST", "/api/push/check", sam, `{"endpoint":"`+endpointB+`"}`)
	if !strings.Contains(w.Body.String(), `"mine":true`) || !strings.Contains(w.Body.String(), `"keyMatches":false`) {
		t.Errorf("answered %q", w.Body.String())
	}
}

func TestTheProfileCarriesThePublicKey(t *testing.T) {
	t.Parallel()
	s, key := pushSite(t)
	var p struct {
		PushKey string `json:"pushKey"`
	}
	w := s.do(t, "GET", "/api/profile", sam, "")
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || p.PushKey != key || key == "" {
		t.Errorf("pushKey %q, want %q", p.PushKey, key)
	}
}

func TestTheLastZoneIsWrittenOnlyWhenItChanges(t *testing.T) {
	t.Parallel()
	s := household(t)
	s.setUp(t)
	get := func(zone string) {
		r := request(t, "GET", "/api/profile", sam, "")
		r.Header.Set("X-Time-Zone", zone)
		if w := s.serve(r); w.Code != 200 {
			t.Fatalf("answered %d", w.Code)
		}
	}
	last := func() string {
		p, err := s.store.PersonByEmail(t.Context(), sam)
		must(t, err)
		return p.LastZone
	}
	get("Europe/Dublin")
	if last() != "Europe/Dublin" {
		t.Fatalf("zone %q", last())
	}
	get("Mars/Base")
	if last() != "Europe/Dublin" {
		t.Errorf("a bad zone was kept: %q", last())
	}
	get("Pacific/Auckland")
	if last() != "Pacific/Auckland" {
		t.Errorf("a new zone was not kept: %q", last())
	}
}
