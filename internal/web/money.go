package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// maxAgo is past any history a bank gives, so that a bigger number is a mistake.
const maxAgo = 100_000

// refreshWait stays under the time Cloudflare gives the app to answer. The page asks again while the
// figures are still loading.
var refreshWait = 90 * time.Second

// maxBudget is far above any household's budget, in minor units, and keeps sums of it from overflowing.
const maxBudget = 1_000_000_000_000

func (s *server) period(w http.ResponseWriter, r *http.Request, me model.Person) error {
	ago := 0
	if text := r.URL.Query().Get("ago"); text != "" {
		var err error
		if ago, err = strconv.Atoi(text); err != nil || ago < 0 || ago > maxAgo {
			return badField("ago")
		}
	}
	page, err := s.view.Period(r.Context(), me, ago)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

// refresh answers with the figures once every bank has answered or failed, or as they stand when that takes
// too long; the read then goes on without the request. How each bank did is in the store, so an error here
// is the app's own.
func (s *server) refresh(w http.ResponseWriter, r *http.Request, me model.Person) error {
	read := make(chan error, 1)
	v := visitor(r)
	go func() { read <- s.reader.Refresh(context.WithoutCancel(r.Context()), v) }()
	wait := time.NewTimer(refreshWait)
	defer wait.Stop()
	select {
	case err := <-read:
		if err != nil {
			return err
		}
	case <-wait.C:
	case <-r.Context().Done():
		return nil // nobody is left to answer, and the read goes on
	}
	page, err := s.view.Period(r.Context(), me, 0)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

func (s *server) profile(w http.ResponseWriter, r *http.Request, me model.Person) error {
	p, err := s.view.Profile(r.Context(), me)
	if err != nil {
		return err
	}
	return writeJSON(w, p)
}

func (s *server) settings(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	settings, err := s.view.Settings(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, settings)
}

func (s *server) changeSettings(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	var c model.SettingsChange
	if err := decode(r, &c); err != nil {
		return err
	}
	if c.TimeZone == nil {
		return noContent(w)
	}
	if !validTimeZone(*c.TimeZone) {
		return badField("timeZone")
	}
	if err := s.store.UpdateInstallation(r.Context(), func(i *model.Installation) { i.TimeZone = *c.TimeZone }); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) count(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	var c model.AccountsChange
	if err := decode(r, &c); err != nil {
		return err
	}
	if err := s.reader.Count(r.Context(), c.Accounts, visitor(r)); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) setBudget(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	c, err := budgetChange(r)
	if err != nil {
		return err
	}
	if err := s.reader.SetBudget(r.Context(), c); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) previewBudget(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	c, err := budgetChange(r)
	if err != nil {
		return err
	}
	preview, err := s.view.PreviewBudget(r.Context(), c)
	if err != nil {
		return err
	}
	return writeJSON(w, preview)
}

// budgetChange checks what the rules would refuse, so that the page learns which field is at fault.
func budgetChange(r *http.Request) (model.BudgetChange, error) {
	var c model.BudgetChange
	if err := decode(r, &c); err != nil || c.Matched {
		return c, err
	}
	if c.Amount <= 0 || c.Amount > maxBudget {
		return c, badField("amount")
	}
	switch c.Every {
	case model.Daily:
		if c.Day != 0 {
			return c, badField("day")
		}
	case model.Weekly:
		if c.Day < 1 || c.Day > 7 {
			return c, badField("day")
		}
	case model.Monthly:
		if c.Day < 1 || c.Day > 31 {
			return c, badField("day")
		}
	default:
		return c, badField("every")
	}
	return c, nil
}

// bankFailure is a bank or Enable Banking that did not answer, which only the admin's own asking reports.
func bankFailure(err error) error {
	for _, known := range []error{model.ErrUnavailable, model.ErrRefused, model.ErrAccessEnded, model.ErrUnreadable} {
		if errors.Is(err, known) {
			return problemOf(http.StatusBadGateway, model.ProblemUnavailable, "")
		}
	}
	return err
}

func (s *server) banks(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	country := r.URL.Query().Get("country")
	if country != "" && !validCountry(country) {
		return badField("country")
	}
	list, err := s.reader.Banks(r.Context(), country)
	if err != nil {
		return bankFailure(err)
	}
	return writeJSON(w, list)
}

func (s *server) disconnect(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.reader.Disconnect(r.Context(), id, visitor(r)); err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) connect(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	var c model.ConnectRequest
	if err := decode(r, &c); err != nil {
		return err
	}
	switch {
	case c.Connection < 0:
		return badField("connection")
	case c.Connection == 0 && !validCountry(c.Country):
		return badField("country")
	case c.Connection == 0 && (c.Name == "" || len(c.Name) > 200):
		return badField("name")
	}
	state, err := s.reader.Prepare(r.Context(), c)
	if err != nil {
		return bankFailure(err)
	}
	return writeJSON(w, model.ConnectResponse{URL: "/connect/start?" + url.Values{"state": {state}}.Encode()})
}

func validCountry(c string) bool {
	return len(c) == 2 && 'A' <= c[0] && c[0] <= 'Z' && 'A' <= c[1] && c[1] <= 'Z'
}
