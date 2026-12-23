package view

import (
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// Pockets have no number, so no ending tells two of one name apart, and the page drops from the missing
// accounts every name that is also among those that cannot be read.
func TestPocketsOfOneNameAreToldApartByTheBanksNames(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		first, second     string // the bank's labels
		unusable, missing string
	}{
		"which differ": {"Car", "Trip", "Holiday (Car)", "Holiday (Trip)"},
		"equal too":    {"Car, Current, EUR", "Car, EUR", "Holiday", "Holiday (2)"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHome(t, tuesday)
			conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("one", c.first, ""), account("two", c.second, ""))
			h.count("one", "two")
			h.read(conn, counted("one", 1000))
			h.read(conn, model.AccountRead{Account: "one", State: model.AccountUnreadable})
			h.must(h.store.NameAccount(t.Context(), h.alex, "one", "Holiday"))
			h.must(h.store.NameAccount(t.Context(), h.alex, "two", "Holiday"))

			page := h.period(h.alex, 0)
			if !slices.Equal(page.Unusable, []string{c.unusable}) || !slices.Equal(page.Missing, []string{c.missing}) {
				t.Errorf("cannot be read %q, missing %q", page.Unusable, page.Missing)
			}
		})
	}
}
