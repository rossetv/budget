package fx

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	// DefaultBase is the source's bare host: www redirects, and no redirect is followed.
	DefaultBase  = "https://nationalbank.kz"
	fetchTimeout = 20 * time.Second
	maxBody      = 1 << 20
)

type feed struct {
	Info  []string `xml:"info"`
	Items []struct {
		Title       string `xml:"title"`
		Description string `xml:"description"`
		Quant       string `xml:"quant"`
	} `xml:"item"`
}

// source asks the National Bank of Kazakhstan for the rates of one day.
type source struct {
	base   string
	client *http.Client
}

func newSource(base string) *source {
	return &source{
		base: base,
		// Through HTTPS_PROXY, and by a transport of its own, as the bank's client is, so that nothing
		// else that replaces the default one can stand between the app and the source.
		client: &http.Client{
			Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment},
			Timeout:       fetchTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// day gives tenge for one unit of each currency the source names for the day. A day it answers
// for without rates gives an empty map and no error.
func (s *source) day(ctx context.Context, d model.Date) (map[string]float64, error) {
	t, err := time.Parse(time.DateOnly, string(d))
	if err != nil {
		return nil, fmt.Errorf("bad day %q", d)
	}
	u := s.base + "/rss/get_rates.cfm?fdate=" + url.QueryEscape(t.Format("02.01.2006"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the source answered %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBody {
		return nil, errors.New("the source's answer is too large")
	}
	var f feed
	if err := xml.Unmarshal(body, &f); err != nil {
		return nil, fmt.Errorf("reading the source's answer: %w", err)
	}
	out := map[string]float64{}
	for _, it := range f.Items {
		code := strings.ToUpper(strings.TrimSpace(it.Title))
		v, ok := perUnit(it.Description, it.Quant)
		if code == "" || code == "KZT" || !ok {
			continue
		}
		out[code] = v
	}
	if len(out) == 0 && (len(f.Items) > 0 || len(f.Info) == 0) {
		return nil, errors.New("the source's answer holds no usable rate")
	}
	// A day that lacks a currency the app offers is asked again rather than kept as it is.
	for _, code := range model.OwnCurrencies {
		if _, ok := out[code]; !ok && code != "KZT" && len(out) > 0 {
			return nil, fmt.Errorf("the source's answer holds no usable rate for %s", code)
		}
	}
	return out, nil
}

func perUnit(tenge, quant string) (float64, bool) {
	a, err1 := strconv.ParseFloat(strings.TrimSpace(tenge), 64)
	q, err2 := strconv.ParseFloat(strings.TrimSpace(quant), 64)
	if err1 != nil || err2 != nil || a <= 0 || q <= 0 || math.IsInf(a, 0) || math.IsInf(q, 0) {
		return 0, false
	}
	v := a / q
	return v, v > 0 && !math.IsInf(v, 0)
}
