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

func (s *server) settings(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	settings, err := s.view.Settings(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, settings)
}

func (s *server) count(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var c model.AccountsChange
	if err := decode(r, &c); err != nil {
		return err
	}
	if c.Was == nil {
		return badField("was")
	}
	was, err := s.stood(r.Context(), me, c.Was)
	if err != nil {
		return err
	}
	if done, err := s.askTransfer(w, r, s.losesWith(c.Accounts), c.TransferAnswer); done || err != nil {
		return err
	}
	if err := s.reader.Count(r.Context(), model.CountChoice{Accounts: c.Accounts, Confirmed: c.Confirm, Was: was}, visitor(r)); err != nil {
		return err
	}
	return noContent(w)
}

// losesWith asks askTransfer's question of a choice of accounts.
func (s *server) losesWith(counting []string) func(context.Context) (bool, error) {
	return func(ctx context.Context) (bool, error) { return s.view.LosesTransfer(ctx, counting) }
}

// askTransfer refuses a change that takes from the budget the transfer it follows, until the admin has
// agreed to that. Where they only check, it answers and is done.
func (s *server) askTransfer(w http.ResponseWriter, r *http.Request, ask func(context.Context) (bool, error), answer model.TransferAnswer) (done bool, err error) {
	loses := false
	if answer.Check || !answer.Agreed {
		if loses, err = ask(r.Context()); err != nil {
			return false, err
		}
	}
	switch {
	case answer.Check:
		return true, writeJSON(w, model.TransferCheck{Loses: loses})
	case loses:
		return false, problemOf(http.StatusConflict, model.ProblemLosesTransfer, "")
	}
	return false, nil
}

// stood is how the accounts that count now, or counted when the page was drawn, must stand for its list to hold.
func (s *server) stood(ctx context.Context, me model.Person, counted []string) (map[string]model.Standing, error) {
	seen, err := s.store.SeenAccounts(ctx, me)
	if err != nil {
		return nil, err
	}
	people, err := s.store.People(ctx)
	if err != nil {
		return nil, err
	}
	was := map[string]model.Standing{}
	here := map[string]bool{}
	for _, a := range seen {
		here[a.Hash] = true
		if !a.Counts {
			continue
		}
		// Everyone but its owner sees one that counts.
		var viewers []int64
		for _, p := range people {
			if p.ID != a.Owner {
				viewers = append(viewers, p.ID)
			}
		}
		was[a.Hash] = model.Standing{People: viewers}
	}
	for _, hash := range counted {
		// Disconnected or hidden since: answered alike, so that neither is told apart.
		if !here[hash] {
			return nil, model.ErrChanged
		}
		standing := was[hash]
		standing.Counts = true
		was[hash] = standing
	}
	return was, nil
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
	var answer model.TransferAnswer
	// With no body, nothing has been agreed to.
	if r.ContentLength != 0 {
		if err := decode(r, &answer); err != nil {
			return err
		}
	}
	loses := func(ctx context.Context) (bool, error) { return s.view.LosesTransferWithout(ctx, id) }
	if done, err := s.askTransfer(w, r, loses, answer); done || err != nil {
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
