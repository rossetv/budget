// Package prices gets the market closes of shares and funds from Alpha Vantage.
package prices

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	// DefaultBase is where the source answers.
	DefaultBase  = "https://www.alphavantage.co"
	fetchTimeout = 20 * time.Second
	maxBody      = 1 << 20
	// A round of lookups runs from this hour UTC to the same hour the next day.
	roundHour = 6
)

// The source gives only the model's price errors. The key travels in the address and the source may quote
// it in its answer, so none of them carries anything of either: errors get logged.

// match is one share or fund in the source's answer to a search.
type match struct {
	Symbol   string `json:"1. symbol"`
	Name     string `json:"2. name"`
	Exchange string `json:"4. region"`
	Currency string `json:"8. currency"` // the source's own code, GBX included
}

// Close is a market close: its day, and the price of one in millionths of Currency(listedIn).
type Close struct {
	Day   model.Date
	Price int64
}

// Currency is the currency a price is given in for something listed in listedIn.
func Currency(listedIn string) string {
	if listedIn == "GBX" {
		return "GBP"
	}
	return listedIn
}

// Source asks Alpha Vantage.
type Source struct {
	base   string
	client *http.Client
}

// NewSource makes a source that answers at base.
func NewSource(base string) *Source {
	return &Source{
		base: base,
		client: &http.Client{
			// No connection is left idle: net/http logs what arrives on one, and the source may quote the key.
			Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true},
			Timeout:       fetchTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Search gives the listings that match term; none is an empty list and no error.
func (s *Source) Search(ctx context.Context, key, term string) ([]model.Listing, error) {
	var a struct {
		Matches []match `json:"bestMatches"`
	}
	err := s.ask(ctx, url.Values{"function": {"SYMBOL_SEARCH"}, "keywords": {term}, "apikey": {key}}, &a)
	if errors.Is(err, model.ErrUnknownSymbol) || err == nil && a.Matches == nil {
		return nil, model.ErrPriceSource
	}
	if err != nil {
		return nil, err
	}
	out := []model.Listing{}
	for _, l := range a.Matches {
		if l.Symbol != "" && l.Currency != "" {
			out = append(out, model.Listing(l))
		}
	}
	return out, nil
}

// roundStart is when the round that now falls in began.
func roundStart(now time.Time) time.Time {
	y, m, d := now.UTC().Add(-roundHour * time.Hour).Date()
	return time.Date(y, m, d, roundHour, 0, 0, 0, time.UTC)
}

// Daily gives the last close of symbol before the day of the round now falls in. So lookups in a round
// answer alike, unless the source itself learns of a close late.
func (s *Source) Daily(ctx context.Context, key, symbol, listedIn string, now time.Time) (Close, error) {
	days, err := s.days(ctx, dailySeries, key, symbol, listedIn, now)
	if err != nil {
		return Close{}, err
	}
	// An older day is not the last close, so it does not stand in.
	last := days[len(days)-1]
	if last.Price == 0 {
		return Close{}, model.ErrPriceSource
	}
	return last, nil
}

// DailySeries gives the closes of about the last hundred trading days, oldest first, up to the one
// Daily would give.
func (s *Source) DailySeries(ctx context.Context, key, symbol, listedIn string, now time.Time) ([]Close, error) {
	return s.priced(ctx, dailySeries, key, symbol, listedIn, now)
}

// Weekly gives the close of each week, oldest first, each dated by its last trading day so far.
func (s *Source) Weekly(ctx context.Context, key, symbol, listedIn string, now time.Time) ([]Close, error) {
	return s.priced(ctx, weeklySeries, key, symbol, listedIn, now)
}

// Monthly gives the close of each month, as Weekly does of each week.
func (s *Source) Monthly(ctx context.Context, key, symbol, listedIn string, now time.Time) ([]Close, error) {
	return s.priced(ctx, monthlySeries, key, symbol, listedIn, now)
}

// series is one of the source's time series: the call that asks for it and where its days are answered.
type series struct{ function, field string }

var (
	dailySeries   = series{"TIME_SERIES_DAILY", "Time Series (Daily)"}
	weeklySeries  = series{"TIME_SERIES_WEEKLY", "Weekly Time Series"}
	monthlySeries = series{"TIME_SERIES_MONTHLY", "Monthly Time Series"}
)

// priced is days without those that have no price; a series with none left is an error.
func (s *Source) priced(ctx context.Context, of series, key, symbol, listedIn string, now time.Time) ([]Close, error) {
	days, err := s.days(ctx, of, key, symbol, listedIn, now)
	if err != nil {
		return nil, err
	}
	days = slices.DeleteFunc(days, func(c Close) bool { return c.Price == 0 })
	if len(days) == 0 {
		return nil, model.ErrPriceSource
	}
	return days, nil
}

// days asks for a series and gives its days before that of the round now falls in, at least one, oldest
// first. A day whose price is missing, nothing or unreadable has the price 0.
func (s *Source) days(ctx context.Context, of series, key, symbol, listedIn string, now time.Time) ([]Close, error) {
	q := url.Values{"function": {of.function}, "symbol": {symbol}, "apikey": {key}}
	if of == dailySeries {
		// The full series is refused to a free key.
		q.Set("outputsize", "compact")
	}
	var a map[string]json.RawMessage
	if err := s.ask(ctx, q, &a); err != nil {
		return nil, err
	}
	var rows map[string]struct {
		Close string `json:"4. close"`
	}
	if json.Unmarshal(a[of.field], &rows) != nil {
		return nil, model.ErrPriceSource
	}
	// A price in pence has two places fewer to move to be millionths of a pound.
	places := 6
	if listedIn == "GBX" {
		places = 4
	}
	last := roundStart(now).AddDate(0, 0, -1).Format(time.DateOnly)
	var out []Close
	for day, row := range rows {
		if _, err := time.Parse(time.DateOnly, day); err != nil || day > last {
			continue
		}
		price, ok := scaled(row.Close, places)
		if !ok {
			price = 0
		}
		out = append(out, Close{Day: model.Date(day), Price: price})
	}
	if len(out) == 0 {
		return nil, model.ErrPriceSource
	}
	slices.SortFunc(out, func(a, b Close) int { return cmp.Compare(a.Day, b.Day) })
	return out, nil
}

// ask makes one call and decodes the answer into out, unless the answer is a refusal.
func (s *Source) ask(ctx context.Context, q url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/query?"+q.Encode(), nil)
	if err != nil {
		return model.ErrPriceSource
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return model.ErrPriceSource
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusTooManyRequests {
		return model.ErrNoLookups
	}
	if resp.StatusCode != http.StatusOK {
		return model.ErrPriceSource
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return model.ErrPriceSource
	}
	// The source refuses with status 200 and one of these in place of what was asked for.
	var r struct {
		Error       string `json:"Error Message"`
		Information string `json:"Information"`
		Note        string `json:"Note"`
	}
	if json.Unmarshal(body, &r) != nil {
		return model.ErrPriceSource
	}
	if r.Error != "" || r.Information != "" || r.Note != "" {
		return refusal(r.Error, strings.ToLower(r.Information+r.Note))
	}
	if json.Unmarshal(body, out) != nil {
		return model.ErrPriceSource
	}
	return nil
}

func refusal(message, information string) error {
	switch {
	// Two calls that came too close. The text names premium plans and the daily limit too, so this is first.
	case strings.Contains(information, "per second"), strings.Contains(information, "per minute"),
		strings.Contains(information, "spreading out"):
		return model.ErrTooSoon
	case strings.Contains(information, "premium endpoint"):
		return model.ErrPriceSource
	case strings.Contains(information, "**demo** api key"):
		return model.ErrKeyRefused
	case strings.Contains(information, "rate limit"), strings.Contains(information, "requests per day"):
		return model.ErrNoLookups
	case strings.Contains(strings.ToLower(message), "apikey"):
		return model.ErrKeyRefused
	case message != "":
		return model.ErrUnknownSymbol
	}
	return model.ErrPriceSource
}

// scaled reads a plain decimal as a whole number of 10^-places, rounding half up, and takes only
// what is above nothing.
func scaled(text string, places int) (int64, bool) {
	whole, frac, point := strings.Cut(text, ".")
	if whole == "" || point && frac == "" || strings.Trim(whole+frac, "0123456789") != "" {
		return 0, false
	}
	frac += strings.Repeat("0", places+1)
	n, err := strconv.ParseInt(whole+frac[:places], 10, 64)
	// Far above any price, and leaves the rounding room.
	if err != nil || n >= 1e18 {
		return 0, false
	}
	if frac[places] >= '5' {
		n++
	}
	return n, n > 0
}
