package web

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

// Why the price source could not be used, one code each.
const (
	problemNoPriceKey    model.ProblemCode = "no-price-key"   // 409
	problemKeyRefused    model.ProblemCode = "key-refused"    // 409
	problemNoLookups     model.ProblemCode = "no-lookups"     // 429, until tomorrow
	problemTooSoon       model.ProblemCode = "too-soon"       // 429, try again in a minute
	problemUnknownTicker model.ProblemCode = "unknown-ticker" // 404
	problemPriceSource   model.ProblemCode = "price-source"   // 502
)

// maxTicker is far above any ticker or symbol, and keeps what is sent on to the source short.
const maxTicker = 64

// keyShape is what a key can be made of; the source's own are letters and digits.
var keyShape = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

var priceProblems = []struct {
	err    error
	status int
	code   model.ProblemCode
}{
	{model.ErrNoPriceKey, http.StatusConflict, problemNoPriceKey},
	{model.ErrKeyRefused, http.StatusConflict, problemKeyRefused},
	{model.ErrNoLookups, http.StatusTooManyRequests, problemNoLookups},
	{model.ErrTooSoon, http.StatusTooManyRequests, problemTooSoon},
	{model.ErrUnknownSymbol, http.StatusNotFound, problemUnknownTicker},
	{model.ErrPriceSource, http.StatusBadGateway, problemPriceSource},
}

func priceProblem(err error) error {
	for _, p := range priceProblems {
		if errors.Is(err, p.err) {
			return problemOf(p.status, p.code, "")
		}
	}
	return err
}

func (s *server) priceRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/tickers", s.person(s.tickers))
	mux.Handle("GET /api/tickers/price", s.person(s.tickerPrice))
	mux.Handle("GET /api/price-key", s.admin(s.priceKey))
	mux.Handle("PUT /api/price-key", s.admin(s.setPriceKey))
	mux.Handle("DELETE /api/price-key", s.admin(s.removePriceKey))
}

// asked reads what someone typed from the query, which the request log leaves out.
func asked(r *http.Request, name string) (string, error) {
	v := strings.TrimSpace(r.URL.Query().Get(name))
	if v == "" || len(v) > maxTicker {
		return "", badField(name)
	}
	return v, nil
}

func (s *server) tickers(w http.ResponseWriter, r *http.Request, p model.Person) error {
	q, err := asked(r, "q")
	if err != nil {
		return err
	}
	found, err := s.prices.Search(model.Asking(r.Context(), p), q)
	if err != nil {
		return priceProblem(model.PriceErrorFor(p, err))
	}
	return writeJSON(w, found)
}

func (s *server) tickerPrice(w http.ResponseWriter, r *http.Request, p model.Person) error {
	symbol, err := asked(r, "symbol")
	if err != nil {
		return err
	}
	quote, err := s.prices.Price(model.Asking(r.Context(), p), symbol)
	if err != nil {
		return priceProblem(model.PriceErrorFor(p, err))
	}
	return writeJSON(w, quote)
}

func (s *server) priceKey(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	status, err := s.prices.Status(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, status)
}

func (s *server) setPriceKey(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	var in struct {
		Key string `json:"key"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	key := strings.TrimSpace(in.Key)
	if !keyShape.MatchString(key) {
		return badField("key")
	}
	status, err := s.prices.SetKey(r.Context(), key)
	if err != nil {
		return priceProblem(err)
	}
	return writeJSON(w, status)
}

func (s *server) removePriceKey(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	if err := s.prices.RemoveKey(r.Context()); err != nil {
		return err
	}
	return noContent(w)
}
