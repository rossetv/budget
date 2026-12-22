package view

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestAMemberIsGivenTheirWaysAsIdentityAndNetworkAlone(t *testing.T) {
	t.Parallel()
	h := tracked(t)
	card := model.WayOwner{Way: model.Way{Kind: model.WayCard, Last4: "1111"}, Person: h.sam.ID}
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Pays: []model.WayOwner{card}}))
	got, err := h.Me(t.Context(), h.sam)
	h.must(err)
	w, ok := wayOf(got, "1111")
	if !ok {
		t.Fatalf("the member's ways: %+v", got.Ways)
	}
	if w.Network != "visa" || w.LastUsed != "" || w.LastShop != "" || len(w.Shops) != 0 {
		t.Errorf("the member's card carries more than identity and network: %+v", w)
	}
}

func TestAMemberIsGivenACardUsedOnlyBeforeTrackingBegan(t *testing.T) {
	t.Parallel()
	h := tracked(t)
	card := model.WayOwner{Way: model.Way{Kind: model.WayCard, Last4: "3333"}, Person: h.sam.ID}
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Pays: []model.WayOwner{card}}))
	got, err := h.Me(t.Context(), h.sam)
	h.must(err)
	if w, ok := wayOf(got, "3333"); !ok || w.Network != "visa" || w.Person != h.sam.ID {
		t.Errorf("the member's ways: %+v", got.Ways)
	}
}

func wayOf(m Me, last4 string) (model.OwnedWay, bool) {
	for _, w := range m.Ways {
		if w.Last4 == last4 {
			return w, true
		}
	}
	return model.OwnedWay{}, false
}

func TestTheAdminIsGivenAnUnassignedCardUsedOnlyBeforeTrackingBegan(t *testing.T) {
	t.Parallel()
	h := tracked(t)
	got, err := h.Me(t.Context(), h.alex)
	h.must(err)
	w, ok := wayOf(got, "3333")
	if !ok || w.Network != "visa" || w.LastUsed != "" || w.LastShop != "" || len(w.Shops) != 0 {
		t.Errorf("the admin's ways: %+v", got.Ways)
	}
}
