package view

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func (h *home) wantSeesMerchant(p model.Person, merchant string, want bool) {
	h.t.Helper()
	got, err := h.SeesMerchant(h.t.Context(), p, merchant)
	h.must(err)
	if got != want {
		h.t.Errorf("%s sees %q: %v, want %v", p.Name, merchant, got, want)
	}
}

func TestAShopOnlyAnUnsharedAccountHasIsSeenOnlyByThoseWhoSeeTheAccount(t *testing.T) {
	t.Parallel()
	quiet := ownEntry(1200, "2027-05-02")
	quiet.Creditor.Name = "Quiet Books"
	h := privately(t, quiet)

	h.wantSeesMerchant(h.alex, "quiet  books", true)
	h.wantSeesMerchant(h.sam, "Quiet Books", true)
	h.wantSeesMerchant(h.jamie, "Quiet Books", false)
	h.wantSeesMerchant(h.jamie, "Corner Grocer", true)
	h.wantSeesMerchant(h.alex, "Never Seen Shop", false)
}

func TestAShopFromBeforeTheTrackingStartIsStillSeenOnItsStatement(t *testing.T) {
	t.Parallel()
	old := bought("2027-01-10", "1111", 700)
	old.Creditor.Name = "Long Ago Bakery"
	h, _ := oneAccount(t, tuesday, 100000, old, bought("2027-05-03", "1111", 500))
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackFrom = "2027-05-01" }))

	h.wantSeesMerchant(h.alex, "Long Ago Bakery", true)
	// Older than Sam's look-back.
	h.wantSeesMerchant(h.sam, "Long Ago Bakery", false)
}
