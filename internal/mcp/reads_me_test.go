package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

type meAnswer struct {
	Role                   string `json:"role"`
	UnassignedWaysAreYours bool   `json:"unassignedWaysAreYours"`
	Ways                   []struct {
		Way     string `json:"way"`
		Last4   string `json:"last4"`
		Network string `json:"network"`
	} `json:"ways"`
	Untrusted struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"untrusted"`
}

func TestWhoAmIGivesAMemberOnlyTheirOwnWays(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var raw json.RawMessage
	call(t, h.claude(h.sam.Email), "who_am_i", nil, &raw)
	var got meAnswer
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Role != "member" || got.UnassignedWaysAreYours || got.Untrusted.Name != "Sam" || got.Untrusted.Email != h.sam.Email {
		t.Errorf("the member: %+v", got)
	}
	if len(got.Ways) != 1 || got.Ways[0].Way != "card" || got.Ways[0].Last4 != "2222" || got.Ways[0].Network != "visa" {
		t.Errorf("the member's ways: %+v", got.Ways)
	}
	if s := strings.ToLower(string(raw)); strings.Contains(s, "alex") || strings.Contains(s, "1111") || strings.Contains(s, "3333") {
		t.Errorf("another person's details in %s", raw)
	}
}

func TestWhoAmIGivesAMemberTheirCardLastUsedBeforeTheirLookBack(t *testing.T) {
	t.Parallel()
	h := newHome(t, shop(bought("2026-12-10", "4444", 1500), "Winter Market"))
	// Sam's look-back is a month, so this card's only purchase is out of sight; it is Sam's all the same.
	old := model.WayOwner{Way: model.Way{Kind: model.WayCard, Last4: "4444"}, Person: h.sam.ID}
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Pays: []model.WayOwner{old}}))
	var got meAnswer
	call(t, h.claude(h.sam.Email), "who_am_i", nil, &got)
	cards := map[string]string{}
	for _, w := range got.Ways {
		cards[w.Way+w.Last4] = w.Network
	}
	if len(got.Ways) != 2 || cards["card2222"] == "" || cards["card4444"] == "" || cards["card1111"] != "" {
		t.Errorf("the member's ways: %+v", got.Ways)
	}
}

func TestWhoAmIGivesTheAdminEveryWayNoOtherPersonHas(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var got meAnswer
	call(t, h.claude(h.alex.Email), "who_am_i", nil, &got)
	if got.Role != "admin" || !got.UnassignedWaysAreYours || got.Untrusted.Name != "Alex" {
		t.Errorf("the admin: %+v", got)
	}
	// Cards 1111 and 3333, direct debit and bank transfer are nobody's by assignment, so the admin's; Sam's card is Sam's.
	cards := map[string]bool{}
	for _, w := range got.Ways {
		cards[w.Way+w.Last4] = true
	}
	if len(got.Ways) != 4 || !cards["card1111"] || !cards["card3333"] || cards["card2222"] {
		t.Errorf("the admin's ways: %+v", got.Ways)
	}
}

type mineList struct {
	Total struct {
		Amount string `json:"amount"`
	} `json:"total"`
	Purchases []struct {
		PaidByYou bool `json:"paidByYou"`
	} `json:"purchases"`
}

func TestMineKeepsOnlyThePersonsPurchasesInListPurchases(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	args := map[string]any{"from": "2027-05-01", "to": "2027-05-04"}
	var all, sam, alex mineList
	call(t, h.claude(h.alex.Email), "list_purchases", args, &all)
	args["mine"] = true
	call(t, h.claude(h.sam.Email), "list_purchases", args, &sam)
	call(t, h.claude(h.alex.Email), "list_purchases", args, &alex)

	if len(all.Purchases) != 4 || all.Total.Amount != "1899.74" {
		t.Fatalf("without mine: %d purchases, total %s", len(all.Purchases), all.Total.Amount)
	}
	if len(sam.Purchases) != 1 || sam.Total.Amount != "19.99" {
		t.Errorf("Sam's: %d purchases, total %s", len(sam.Purchases), sam.Total.Amount)
	}
	// All of it, less Sam's 19.99.
	if len(alex.Purchases) != 3 || alex.Total.Amount != "1879.75" {
		t.Errorf("Alex's: %d purchases, total %s", len(alex.Purchases), alex.Total.Amount)
	}
	for _, p := range append(sam.Purchases, alex.Purchases...) {
		if !p.PaidByYou {
			t.Error("a purchase of someone else came back with mine")
		}
	}
}

func TestMineKeepsOnlyThePersonsPurchasesInFindPurchases(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	find := func(email string, mine any, persons ...string) foundList {
		var out foundList
		args := map[string]any{"from": "2027-05-01", "to": "2027-05-04"}
		if mine != nil {
			args["mine"] = mine
		}
		if persons != nil {
			args["persons"] = persons
		}
		call(t, h.claude(email), "find_purchases", args, &out)
		return out
	}
	if all := find(h.alex.Email, nil); all.Total != 4 || all.Spent.Amount != "1899.74" {
		t.Errorf("without mine: %d, spent %s", all.Total, all.Spent.Amount)
	}
	if got := find(h.alex.Email, false); got.Total != 4 {
		t.Errorf("mine false: %d", got.Total)
	}
	if got := find(h.sam.Email, true); got.Total != 1 || got.Spent.Amount != "19.99" || len(got.People) != 2 || got.People[0].Count != 0 || got.People[1].Count != 1 {
		t.Errorf("Sam's: %+v", got)
	}
	if got := find(h.alex.Email, true); got.Total != 3 || got.Spent.Amount != "1879.75" {
		t.Errorf("Alex's: %d, spent %s", got.Total, got.Spent.Amount)
	}
	if got := find(h.alex.Email, true, "Sam"); got.Total != 0 {
		t.Errorf("mine with another person: %d", got.Total)
	}
}

func TestWhoAmISaysOneWayNotOneWays(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	var raw json.RawMessage
	said, _ := call(t, h.claude(h.sam.Email), "who_am_i", nil, &raw)
	if !strings.Contains(said, "with 1 way of paying assigned") {
		t.Errorf("said %q", said)
	}
}
