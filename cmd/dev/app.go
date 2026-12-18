package main

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

// parts is what the app is built from. Every check in them is the real one.
type parts struct {
	store  model.Store
	reader model.Reader
	view   *view.View
	access *access.Checker
	site   string
	now    func() time.Time // the household's clock, which the figures go by
	log    *slog.Logger
}

const pages = "internal/web/static"

// newApp is the one place where the app's handler is plugged in. While there is none, it serves the page's
// own files, with the made-up answer of each state among them.
func newApp(parts) http.Handler { return http.FileServer(http.Dir(pages)) }
