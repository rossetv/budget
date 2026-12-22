package view

import (
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// searched is a household on Tuesday 4 May 2027: Alex (card 1111) and Sam (card 2222, a month's look-back)
// each paid, one purchase is from January and one is on a card nobody owns.
func searched(t *testing.T) *home {
	t.Helper()
	at := func(day model.Date, card, shop string, amount model.Cents) model.Entry {
		e := bought(day, card, amount)
		e.Creditor.Name = shop
		return e
	}
	h, _ := oneAccount(t, tuesday, 100000,
		at("2027-05-03", "1111", "Kestrel Market", 2235),
		at("2027-05-02", "2222", "Tidewater Cafe", 1200),
		at("2027-04-20", "1111", "Plain Shop", 3000),
		at("2027-04-10", "9999", "Stranger Ltd", 400),
		at("2027-01-10", "2222", "Ancient Ltd", 1999),
	)
	for _, c := range []struct {
		shop     string
		category int64
	}{{"Kestrel Market", model.CategoryGroceries}, {"Tidewater Cafe", model.CategoryEatingOut}} {
		for _, p := range h.purchases(h.alex).Purchases {
			if p.Merchant == c.shop {
				h.must(h.store.SetPurchaseCategory(t.Context(), p.ID, c.category))
			}
		}
	}
	return h
}

func (h *home) search(p model.Person, q model.SearchQuery) model.SearchResult {
	h.t.Helper()
	r, err := h.Search(h.t.Context(), p, q)
	h.must(err)
	return r
}

func names(r model.SearchResult) []string {
	var out []string
	for _, p := range r.Rows {
		out = append(out, p.Merchant)
	}
	return out
}

func TestSearchMatchesTheNoteAndTheCategoryName(t *testing.T) {
	t.Parallel()
	h := searched(t)
	for _, p := range h.purchases(h.alex).Purchases {
		if p.Merchant == "Plain Shop" {
			h.must(h.store.SetNote(t.Context(), p.ID, "Birthday Present"))
		}
	}
	if got := names(h.search(h.alex, model.SearchQuery{Text: "birthday"})); !slices.Equal(got, []string{"Plain Shop"}) {
		t.Errorf("note: %v", got)
	}
	if got := names(h.search(h.alex, model.SearchQuery{Text: "EATING"})); !slices.Equal(got, []string{"Tidewater Cafe"}) {
		t.Errorf("category: %v", got)
	}
}

func TestSearchMatchesAnAmountInTheAccountCurrencyAndAsShown(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-05-03", "1111", 2235), bought("2027-05-02", "1111", 1200))
	h.currency(h.alex, "KZT")
	h.with(fakeRates{"2027-05-02": 500})
	for _, typed := range []string{"22.35", "22,35", "€22.35", "11175"} {
		got := names(h.search(h.alex, model.SearchQuery{Text: typed}))
		if len(got) != 1 || got[0] != "Corner Grocer" {
			t.Errorf("%q: %v", typed, got)
		}
	}
	if got := names(h.search(h.alex, model.SearchQuery{Text: "22.3"})); len(got) != 0 {
		t.Errorf("a part of an amount matched: %v", got)
	}
}

func TestSearchCombinesPersonAndCategoryChipsAndTheMinimum(t *testing.T) {
	t.Parallel()
	h := searched(t)
	cats := []int64{model.CategoryGroceries, model.CategoryEatingOut}
	if got := names(h.search(h.alex, model.SearchQuery{Persons: []int64{h.alex.ID}, Categories: cats})); !slices.Equal(got, []string{"Kestrel Market"}) {
		t.Errorf("person and category: %v", got)
	}
	if got := names(h.search(h.alex, model.SearchQuery{Persons: []int64{h.alex.ID, h.sam.ID}, Categories: cats})); !slices.Equal(got, []string{"Kestrel Market", "Tidewater Cafe"}) {
		t.Errorf("either person: %v", got)
	}
	if got := names(h.search(h.alex, model.SearchQuery{Min: true})); !slices.Equal(got, []string{"Kestrel Market", "Plain Shop"}) {
		t.Errorf("min in EUR: %v", got)
	}
}

func TestSearchMinimumInTengeIsTenThousand(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000,
		bought("2027-05-03", "1111", 2235), // 11175 tenge
		bought("2027-05-02", "1111", 1500), // 7500 tenge
	)
	h.currency(h.alex, "KZT")
	h.with(fakeRates{"2027-05-02": 500})
	r := h.search(h.alex, model.SearchQuery{Min: true})
	if r.Currency.Code != "KZT" || r.Count != 1 || r.Total != 11175 {
		t.Errorf("%s count %d total %d", r.Currency.Code, r.Count, r.Total)
	}
}

func TestSearchOfAMemberStopsAtTheirLookBack(t *testing.T) {
	t.Parallel()
	h := searched(t)
	if got := names(h.search(h.sam, model.SearchQuery{Text: "ancient"})); len(got) != 0 {
		t.Errorf("sam found %v", got)
	}
	if got := names(h.search(h.alex, model.SearchQuery{Text: "ancient"})); len(got) != 1 {
		t.Errorf("alex found %v", got)
	}
}

func TestSearchTotalsCoverEveryMatchAndEveryPerson(t *testing.T) {
	t.Parallel()
	h := searched(t)
	r := h.search(h.alex, model.SearchQuery{})
	if r.Count != 5 || r.Total != 2235+1200+3000+400+1999 {
		t.Fatalf("count %d total %d", r.Count, r.Total)
	}
	if got := names(r); got[0] != "Kestrel Market" || got[4] != "Ancient Ltd" {
		t.Errorf("order %v", got)
	}
	share := map[int64]model.PersonShare{}
	for _, s := range r.Persons {
		share[s.Person] = s
	}
	if len(r.Persons) != 2 || share[h.alex.ID].Total != 5635 || share[h.alex.ID].Count != 3 || share[h.sam.ID].Total != 3199 || share[h.sam.ID].Count != 2 {
		t.Errorf("persons %+v", r.Persons)
	}
	only := h.search(h.alex, model.SearchQuery{Text: "tidewater"})
	if len(only.Persons) != 2 || share[h.alex.ID].Person == 0 || only.Persons[0].Count+only.Persons[1].Count != 1 {
		t.Errorf("zero shares: %+v", only.Persons)
	}
}

func TestSearchPagesAHundredAtATimeButTotalsAllOfThem(t *testing.T) {
	t.Parallel()
	var entries []model.Entry
	for i := range 120 {
		entries = append(entries, bought("2027-05-03", "1111", model.Cents(100+i)))
	}
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	first, second := h.search(h.alex, model.SearchQuery{}), h.search(h.alex, model.SearchQuery{Page: 1})
	if len(first.Rows) != 100 || !first.More || len(second.Rows) != 20 || second.More || first.Count != 120 || second.Count != 120 {
		t.Errorf("%d %v %d %v count %d", len(first.Rows), first.More, len(second.Rows), second.More, first.Count)
	}
}

func TestSearchWithNothingMatchingIsEmptyNotNull(t *testing.T) {
	t.Parallel()
	h := searched(t)
	r := h.search(h.alex, model.SearchQuery{Text: "zzz"})
	if r.Rows == nil || len(r.Rows) != 0 || r.Count != 0 || r.Total != 0 || r.More {
		t.Errorf("%+v", r)
	}
}
