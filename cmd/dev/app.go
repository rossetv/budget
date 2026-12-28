package main

import (
	"log/slog"
	"net/http"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/drop"
	"github.com/rossetv/budget/internal/handover"
	"github.com/rossetv/budget/internal/mcp"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/push"
	"github.com/rossetv/budget/internal/reader"
	"github.com/rossetv/budget/internal/view"
	"github.com/rossetv/budget/internal/web"
)

// parts is what the app is built from. Every check in them is the real one.
type parts struct {
	store  model.Store
	reader *reader.Reader
	view   *view.View
	rates  model.Rates
	prices model.Prices
	access *access.Checker
	site   string
	code   string // the setup code, empty once setup is done
	log    *slog.Logger

	pushKey  *push.Key
	handover *handover.Client // nil where no other app is listed
	weather  model.Weather
}

// pages holds the page's files. Its states folder, of made-up answers, is served from disk here and never
// by the app itself.
const pages = "internal/web/static"

// newApp is the app as cmd/budget puts it together, with the made-up answers beside it.
func newApp(p parts) (http.Handler, error) {
	page, err := web.New(web.Parts{
		Store: p.store, Reader: p.reader, View: p.view, Rates: p.rates, Prices: p.prices, Access: p.access, Site: p.site, Code: p.code, Log: p.log, PushKey: p.pushKey, Weather: p.weather,
	})
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	links := drop.New(drop.Address{Site: p.site}, mcp.Reach(p.view, p.store.People), p.store, p.log)
	mux.Handle("/", page)
	mux.Handle("/mcp", mcp.New(p.view, p.store.PersonByEmail, mcp.Changes{Store: p.store, Reader: p.reader, Rates: p.rates, Prices: p.prices, Links: links, Handover: p.handover}, p.access, p.log))
	mux.Handle("GET /static/states/", http.StripPrefix("/static/", http.FileServer(http.Dir(pages))))
	return links.Before(mux), nil
}
