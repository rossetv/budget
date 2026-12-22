package view

import (
	"maps"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// sinceFor gives the accounts a person sees and the day each is seen from.
func (h *home) sinceFor(p model.Person) map[string]model.Date {
	h.t.Helper()
	s, err := h.look(h.t.Context(), p)
	h.must(err)
	accounts, err := h.seen(h.t.Context(), s)
	h.must(err)
	since := map[string]model.Date{}
	for _, span := range spans(accounts) {
		since[span.Account] = span.Since
	}
	return since
}

func (h *home) wantSeen(p model.Person, want map[string]model.Date) {
	h.t.Helper()
	if got := h.sinceFor(p); !maps.Equal(got, want) {
		h.t.Errorf("%s sees %v, want %v", p.Email, got, want)
	}
}

func TestSeenAccountsStartWhereTheLookBackDoes(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2026-10-20T12:00:00Z")
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90),
		account("main", "Main account", "IE29AIBK93115212345678"), account("own", "Own account", "IE29AIBK93115212340000"))
	h.must(h.store.Count(t.Context(), model.CountChoice{Accounts: []string{"main"}, Confirmed: []string{"main"}}, func(model.Ledger) model.Kept { return model.Kept{} }))
	h.read(conn, counted("main", 100))
	h.setUp()
	h.must(h.store.SetViewers(t.Context(), h.alex, "own", []int64{h.sam.ID}))

	h.wantSeen(h.alex, map[string]model.Date{"main": "", "own": ""})
	h.wantSeen(h.sam, map[string]model.Date{"main": "2026-09-20", "own": "2026-09-20"})

	// The tracking start bounds only what counts.
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackFrom = "2026-10-05" }))
	h.wantSeen(h.alex, map[string]model.Date{"main": "", "own": ""})
	h.wantSeen(h.sam, map[string]model.Date{"main": "2026-10-05", "own": "2026-09-20"})

	h.limit(h.sam, model.LookBackEverything)
	h.wantSeen(h.sam, map[string]model.Date{"main": "2026-10-05", "own": ""})
}

func TestSeenAccountsAreThereWithNoSharedBudget(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2026-10-20T12:00:00Z")
	h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90),
		account("one", "One", "IE29AIBK93115212345678"), account("two", "Two", "IE29AIBK93115212340000"))
	h.must(h.store.SetViewers(t.Context(), h.alex, "two", []int64{h.sam.ID}))

	h.wantSeen(h.alex, map[string]model.Date{"one": "", "two": ""})
	h.wantSeen(h.sam, map[string]model.Date{"two": "2026-09-20"})
}
