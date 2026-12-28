// Package web serves the page, its API and the bank's way back, and decides who may do what.
// docs/contract.md lists every path.
package web

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/push"
)

// Parts is what the handler is built from.
type Parts struct {
	Store  model.Store
	Reader model.Reader
	View   model.View
	Rates  model.Rates
	Prices model.Prices
	Access *access.Checker
	Site   string // such as https://budget.example.test
	// Code claims the site for its admin. Whoever starts the app makes it with SetupCode and writes it in
	// the log; an empty one claims nothing.
	Code string
	Log  *slog.Logger
	// PushKey signs the alerts; its public half goes to the page. Without one the page is given none.
	PushKey *push.Key
	Weather model.Weather
}

type server struct {
	store  model.Store
	reader model.Reader
	view   model.View
	goals  model.GoalView
	rates  model.Rates
	prices model.Prices
	sky    model.Weather
	access *access.Checker
	claim  *claim
	log    *slog.Logger
	// pushKey is the public half of the alert key, as the browser subscribes with it.
	pushKey string
}

// New gives the handler for every path but /mcp, /drop and /health.
func New(p Parts) (http.Handler, error) {
	s := &server{
		store: p.Store, reader: p.Reader, view: p.View, rates: p.Rates, prices: p.Prices, sky: p.Weather, access: p.Access,
		claim: &claim{code: plainCode(p.Code)}, log: p.Log,
	}
	// The app's view does goals too; a narrower one serves every other path.
	s.goals, _ = p.View.(model.GoalView)
	if p.PushKey != nil {
		s.pushKey = p.PushKey.PublicKey()
	}
	guard := http.NewCrossOriginProtection()
	if err := guard.AddTrustedOrigin(p.Site); err != nil {
		return nil, fmt.Errorf("the site's address: %w", err)
	}
	// A stranger learns nothing more from a change sent from elsewhere than from any other request.
	guard.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := s.caller(r, access.Site); errors.Is(err, errStranger) || (err == nil && c.claimed && !c.known) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		writeProblem(w, http.StatusForbidden, model.ProblemForbidden, "")
	}))
	return s.logged(secured(withClientZone(guard.Handler(s.routes())))), nil
}

// Routes is the route table New serves, for the test that has to have an answer for every route. It has
// no store behind it, so nothing may be asked of it.
func Routes() *http.ServeMux { return (&server{}).routes() }

// withClientZone keeps the browser's time zone on the request, for the handlers to fall back on.
func withClientZone(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(model.WithClientTimeZone(r.Context(), r.Header.Get("X-Time-Zone"))))
	})
}

func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /setup", s.setupPage)
	mux.HandleFunc("GET /static/", s.static)
	mux.HandleFunc("GET /sw.js", s.serviceWorker)
	mux.HandleFunc("GET /manifest.webmanifest", s.manifest)
	mux.HandleFunc("GET /connect/start", s.connectStart)
	mux.HandleFunc("GET /connect/callback", s.connectReturn)

	mux.Handle("GET /api/period", s.person(s.period))
	mux.Handle("GET /api/insights", s.person(s.insights))
	mux.Handle("GET /api/insights/categories", s.person(s.insightsCategories))
	mux.Handle("GET /api/insights/places", s.person(s.insightsPlaces))
	mux.Handle("GET /api/insights/purchases", s.person(s.insightsPurchases))
	mux.Handle("GET /api/insights/day", s.person(s.insightsDay))
	mux.Handle("POST /api/refresh", s.person(s.refresh))
	mux.Handle("POST /api/weather", s.person(s.weather))
	mux.Handle("GET /api/profile", s.person(s.profileWithKey))
	mux.Handle("PATCH /api/people/{id}", s.person(s.changePerson))
	mux.Handle("GET /api/people/{id}/picture", s.person(s.picture))
	mux.Handle("PUT /api/people/{id}/picture", s.person(s.savePicture))
	mux.Handle("DELETE /api/people/{id}/picture", s.person(s.removePicture))
	mux.Handle("POST /api/people", s.admin(s.addPerson))
	mux.Handle("DELETE /api/people/{id}", s.admin(s.removePerson))
	mux.Handle("GET /api/settings", s.admin(s.settings))
	mux.Handle("PUT /api/accounts", s.admin(s.count))
	mux.Handle("PUT /api/tracking", s.admin(s.setTracking))
	mux.Handle("POST /api/tracking/preview", s.admin(s.previewTracking))
	mux.Handle("POST /api/budgets", s.admin(s.addBudget))
	mux.Handle("PUT /api/budgets/{first}", s.admin(s.changeBudget))
	mux.Handle("DELETE /api/budgets/{first}", s.admin(s.removeBudget))
	mux.Handle("POST /api/budgets/preview", s.admin(s.previewAddBudget))
	mux.Handle("POST /api/budgets/{first}/preview", s.admin(s.previewChangeBudget))
	mux.Handle("GET /api/regular", s.person(s.regular))
	mux.Handle("PUT /api/regular/{stream}/out", s.person(s.leaveOut))
	mux.Handle("DELETE /api/regular/{stream}/out", s.person(s.countIn))
	mux.Handle("GET /api/limits", s.person(s.limits))
	mux.Handle("PUT /api/limits/{category}", s.person(s.setLimit))
	mux.Handle("DELETE /api/limits/{category}", s.person(s.removeLimit))
	mux.Handle("GET /api/trends", s.person(s.trends))
	mux.Handle("GET /api/search", s.person(s.search))
	mux.Handle("GET /api/rules", s.person(s.rules))
	mux.Handle("POST /api/rules", s.person(s.addRule))
	mux.Handle("POST /api/rules/preview", s.person(s.previewRule))
	mux.Handle("PUT /api/rules/order", s.person(s.orderRules))
	mux.Handle("PUT /api/rules/{id}", s.person(s.changeRule))
	mux.Handle("DELETE /api/rules/{id}", s.person(s.removeRule))
	mux.Handle("PUT /api/push", s.person(s.savePush))
	mux.Handle("DELETE /api/push", s.person(s.removePush))
	mux.Handle("POST /api/push/check", s.person(s.checkPush))
	mux.Handle("POST /api/categories", s.person(s.addCategory))
	mux.Handle("GET /api/categories/{id}/uses", s.person(s.categoryUses))
	mux.Handle("PATCH /api/categories/{id}", s.person(s.changeCategory))
	mux.Handle("DELETE /api/categories/{id}", s.person(s.removeCategory))
	mux.Handle("PATCH /api/merchants", s.person(s.renameMerchant))
	mux.Handle("GET /api/purchases/{id}", s.person(s.seePurchase))
	mux.Handle("PUT /api/purchases/{id}/category", s.person(s.changePurchaseCategory))
	mux.Handle("PUT /api/purchases/{id}/excluded", s.person(s.changeExcluded))
	mux.Handle("PUT /api/purchases/{id}/note", s.person(s.changeNote))
	mux.Handle("POST /api/purchases/{id}/receipts", s.person(s.addReceipt))
	mux.Handle("GET /api/purchases/{id}/receipts/{receipt}", s.person(s.showReceipt))
	mux.Handle("DELETE /api/purchases/{id}/receipts/{receipt}", s.person(s.removeReceipt))
	mux.Handle("GET /api/banks", s.admin(s.banks))
	mux.Handle("DELETE /api/banks/{id}", s.admin(s.disconnect))
	mux.Handle("POST /api/connect", s.admin(s.connect))
	mux.HandleFunc("GET /api/setup", s.setup)
	mux.HandleFunc("POST /api/setup/claim", s.claimSite)
	mux.Handle("POST /api/setup/admin", s.admin(s.setupAdmin))
	mux.Handle("POST /api/setup/done", s.admin(s.setupDone))
	s.accountRoutes(mux)
	s.assetRoutes(mux)
	s.priceRoutes(mux)
	s.planRoutes(mux)
	s.goalRoutes(mux)
	s.repeatRoutes(mux)
	// Anything else under /api, a known path with another method included, is a Problem too.
	mux.Handle("/api/", s.person(func(http.ResponseWriter, *http.Request, model.Person) error {
		return problemOf(http.StatusNotFound, model.ProblemNotFound, "")
	}))
	return mux
}

// NewServer gives the server for the handler. Its write timeout leaves a refresh its whole wait.
func NewServer(addr string, h http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      refreshWait + 10*time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

// pageRules allows only the site's own files, and the page's own picture drafts and icon.
const pageRules = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; " +
	"img-src 'self' blob: data:; connect-src 'self'; manifest-src 'self'; worker-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

// secured puts the headers every answer carries. Handlers change them where they need to.
func secured(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", pageRules)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(self), payment=(), usb=(), serial=(), bluetooth=(), interest-cohort=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// logged writes one line for each request. The query is left out: the bank's one-time code is in it.
func (s *server) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler { //nolint:errorlint // the server itself panics with this very value
					panic(v)
				}
				// The value can hold anything the handler had, so it is not written.
				s.log.Error("a request failed in the app itself", "method", r.Method, "path", loggedPath(r))
				if sw.status == 0 {
					writeProblem(sw, http.StatusInternalServerError, model.ProblemInternal, "")
				}
			}
			if sw.status == 0 {
				sw.status = http.StatusOK
			}
			s.log.Info("request", "method", r.Method, "path", loggedPath(r), "status", sw.status,
				"duration", time.Since(start).Round(time.Millisecond))
		}()
		next.ServeHTTP(sw, r)
	})
}

// loggedPath is the request's path, without a card's last four digits: they are part of its route. A misspelt
// address of a receipt link ends up here too, and may hold its token.
func loggedPath(r *http.Request) string {
	if strings.Contains(strings.ToLower(r.URL.Path), "/drop") {
		return "/drop/{token}"
	}
	if strings.HasPrefix(path.Clean(r.URL.Path), "/api/cards/") {
		return "/api/cards/{last4}"
	}
	return r.URL.Path
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// errStranger is a request without a valid proof, or from an address that is nobody's.
var errStranger = errors.New("no valid proof, or nobody's address")

// caller is whoever sent a request.
type caller struct {
	model.Person
	email   string
	known   bool // one of the people
	claimed bool // the site has an admin
}

func (s *server) caller(r *http.Request, part access.Part) (caller, error) {
	email, err := s.access.Email(r.Header, part)
	if err != nil {
		// The error names no address or proof, and says when an audience tag is wrong.
		s.log.Info("refused a sign-in", "path", loggedPath(r), "err", err)
		return caller{}, errStranger
	}
	p, err := s.store.PersonByEmail(r.Context(), email)
	switch {
	case err == nil:
		return caller{Person: p, email: email, known: true, claimed: true}, nil
	case !errors.Is(err, model.ErrNotFound):
		return caller{}, err
	}
	people, err := s.store.People(r.Context())
	return caller{email: email, claimed: len(people) > 0}, err
}

// visitor is the person waiting, for the bank. Cloudflare names the browser's address.
func visitor(r *http.Request) model.Visitor {
	ip := r.Header.Get("Cf-Connecting-Ip")
	if net.ParseIP(ip) == nil {
		ip, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	return model.Visitor{IP: ip, UserAgent: r.UserAgent()}
}

// back is the page the bank's approval leads back to.
func (s *server) back(r *http.Request) (string, error) {
	i, err := s.store.Installation(r.Context())
	if err != nil {
		return "", err
	}
	if i.SetUp {
		return "/", nil
	}
	return "/setup", nil
}
