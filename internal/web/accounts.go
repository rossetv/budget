package web

import (
	"cmp"
	"net/http"
	"slices"
	"strings"

	"github.com/rossetv/budget/internal/model"
)

func (s *server) accountRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/accounts", s.person(s.accounts))
	mux.Handle("GET /api/accounts/{id}", s.person(s.account))
	mux.Handle("GET /api/accounts/{id}/entries", s.person(s.accountEntries))
	mux.Handle("PUT /api/accounts/{id}/viewers", s.person(s.setViewers))
	mux.Handle("PUT /api/accounts/{id}/owner", s.admin(s.giveAccount))
	mux.Handle("PATCH /api/accounts/{id}", s.person(s.changeAccount))
	mux.Handle("PATCH /api/cards/{last4}", s.admin(s.renameCard))
}

func (s *server) accounts(w http.ResponseWriter, r *http.Request, me model.Person) error {
	page, err := s.view.Accounts(r.Context(), me)
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

func (s *server) account(w http.ResponseWriter, r *http.Request, me model.Person) error {
	page, err := s.view.Account(r.Context(), me, r.PathValue("id"))
	if err != nil {
		return err
	}
	return writeJSON(w, page)
}

func (s *server) accountEntries(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var before model.Date
	if q := r.URL.Query().Get("before"); q != "" {
		var err error
		if before, err = model.ParseDate(q); err != nil {
			return badField("before")
		}
	}
	entries, err := s.view.AccountEntries(r.Context(), me, r.PathValue("id"), before)
	if err != nil {
		return err
	}
	return writeJSON(w, entries)
}

// changeAccount is the owner's name and icon for an account. An empty name, or the bank's own, gives the
// bank's back.
func (s *server) changeAccount(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		Name *string `json:"name"`
		Icon *string `json:"icon"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Name == nil && in.Icon == nil {
		return badField("")
	}
	if in.Icon != nil && !model.ValidAccountIcon(*in.Icon) {
		return badField("icon")
	}
	ctx, id := r.Context(), r.PathValue("id")
	page, err := s.view.Account(ctx, me, id)
	if err != nil {
		return err
	}
	if !page.Mine {
		return model.ErrNotFound
	}
	var name string
	if in.Name != nil {
		if name = strings.TrimSpace(*in.Name); name == cmp.Or(page.BankName, page.Name) {
			name = ""
		}
		if name != "" {
			if name, err = model.CheckName(name); err != nil {
				return asProblem(err)
			}
		}
		if err := s.store.NameAccount(ctx, me, id, name); err != nil {
			return err
		}
	}
	if in.Icon != nil {
		if err := s.store.SetAccountIcon(ctx, me, id, *in.Icon); err != nil {
			return err
		}
	}
	return noContent(w)
}

// renameCard names the card ending in these digits. An empty name, or the label it has without one, removes it.
func (s *server) renameCard(w http.ResponseWriter, r *http.Request, _ model.Person) error {
	last4 := r.PathValue("last4")
	if !validLast4(last4) {
		return badField("last4")
	}
	var in struct {
		Name *string `json:"name"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Name == nil {
		return badField("name")
	}
	name := strings.TrimSpace(*in.Name)
	if name != "" {
		var err error
		if name, err = model.CheckName(name); err != nil {
			return asProblem(err)
		}
		l, err := s.store.Ledger(r.Context())
		if err != nil {
			return err
		}
		// As the pages label it: by its network, or as a card while the bank gives none.
		if name == "Card "+last4 || slices.ContainsFunc(l.Entries, func(e model.Entry) bool {
			n := e.Card.Network
			return e.Card.Last4 == last4 && n != "" && name == strings.ToUpper(n[:1])+n[1:]+" "+last4
		}) {
			name = ""
		}
	}
	if err := s.store.NameCard(r.Context(), last4, name); err != nil {
		return err
	}
	return noContent(w)
}

// setViewers is the "Who sees" page: who is ticked, and whether the account counts. Everyone sees one that
// counts, so ticking fewer goes with it no longer counting.
func (s *server) setViewers(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		People  []int64 `json:"people"`
		Was     []int64 `json:"was"`     // who saw it when the page was drawn
		Counted *bool   `json:"counted"` // whether it counted then
		Counts  *bool   `json:"counts"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.People == nil {
		return badField("people")
	}
	if in.Was == nil {
		return badField("was")
	}
	if in.Counted == nil {
		return badField("counted")
	}
	if in.Counts == nil {
		return badField("counts")
	}
	ctx, id := r.Context(), r.PathValue("id")
	seen, err := s.store.SeenAccounts(ctx, me)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(seen, func(a model.SeenAccount) bool { return a.Hash == id && a.Mine })
	if i < 0 {
		return model.ErrNotFound
	}
	people, err := s.store.People(ctx)
	if err != nil {
		return err
	}
	for _, ticked := range in.People {
		if ticked == me.ID || !slices.ContainsFunc(people, func(p model.Person) bool { return p.ID == ticked }) {
			return model.ErrNotFound
		}
	}
	hasAll := func(ids []int64) bool {
		return !slices.ContainsFunc(people, func(p model.Person) bool { return p.ID != me.ID && !slices.Contains(ids, p.ID) })
	}
	everyone := hasAll(in.People)
	counted, counts := seen[i].Counts, *in.Counts
	switch {
	case *in.Counted != counted, counted && !hasAll(in.Was):
		return model.ErrChanged
	case counts && !everyone && counted:
		return problemOf(http.StatusConflict, model.ProblemCounts, "")
	case counts && !everyone:
		return model.ErrNotShared
	case counts == counted && !counted:
		err = s.store.SetViewers(ctx, me, id, in.People, in.Was)
	case counts == counted:
	case !me.Admin && counted:
		return problemOf(http.StatusConflict, model.ProblemCounts, "")
	case !me.Admin:
		return errForbidden
	default:
		// The set is read now, so that a page left open changes this one account and no other.
		choice := model.CountChoice{Accounts: []string{}, Viewers: map[string][]int64{id: in.People}, Was: map[string]model.Standing{id: {People: in.Was, Counts: *in.Counted}}}
		for _, a := range seen {
			if a.Counts && a.Hash != id {
				choice.Accounts = append(choice.Accounts, a.Hash)
			}
		}
		if counts {
			choice.Accounts, choice.Confirmed = append(choice.Accounts, id), []string{id}
		}
		err = s.reader.Count(ctx, choice, visitor(r))
	}
	if err != nil {
		return err
	}
	return noContent(w)
}

func (s *server) giveAccount(w http.ResponseWriter, r *http.Request, me model.Person) error {
	var in struct {
		Person int64 `json:"person"`
	}
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.Person <= 0 {
		return badField("person")
	}
	if err := s.store.GiveAccount(r.Context(), me, r.PathValue("id"), in.Person); err != nil {
		return err
	}
	return noContent(w)
}
