package view

import (
	"context"
	"fmt"
	"maps"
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

func TestSearchCoversTheAccountsThePersonSeesAndNamesEach(t *testing.T) {
	t.Parallel()
	recent, old := ownEntry(1200, "2027-05-02"), ownEntry(900, "2027-01-10")
	h := privately(t, recent, old)

	accounts := func(p model.Person) []string {
		var out []string
		for _, row := range h.search(p, model.SearchQuery{}).Rows {
			out = append(out, fmt.Sprintf("%s %d %v", row.Account, row.Amount, row.Private))
		}
		return out
	}
	both := []string{"Main account 500 false", "Own account 1200 true", "Own account 900 true"}
	if got := accounts(h.alex); !slices.Equal(got, both) {
		t.Errorf("alex: %v", got)
	}
	if got := accounts(h.sam); !slices.Equal(got, both[:2]) {
		t.Errorf("sam, whose look-back is a month: %v", got)
	}
	if got := accounts(h.jamie); !slices.Equal(got, both[:1]) {
		t.Errorf("jamie: %v", got)
	}
	r := h.search(h.alex, model.SearchQuery{Categories: []int64{model.CategoryGroceries}, Persons: []int64{h.alex.ID}})
	if r.Count != 3 || r.Total != 2600 {
		t.Errorf("the shop's category and the owner reach the private rows: count %d total %d", r.Count, r.Total)
	}
}

// pairRates knows the rate between the pairs it names, and no other.
type pairRates map[string]float64

func (pairRates) Wake() {}

func (r pairRates) Rate(_ context.Context, from, to string, day model.Date) (model.Rate, error) {
	v := r[from+" "+to]
	if v == 0 {
		return model.Rate{}, model.ErrNoRate
	}
	return model.Rate{Value: v, Day: day}, nil
}

func TestSearchTotalsLeaveOutMoneyInAndACurrencyWithNoRate(t *testing.T) {
	t.Parallel()
	wage := ownEntry(90000, "2027-05-02")
	wage.Credit, wage.Kind, wage.Card = true, model.EntryTransfer, model.Card{}
	pounds, francs := ownEntry(1000, "2027-05-02"), ownEntry(3000, "2027-05-01")
	pounds.Currency, francs.Currency = "GBP", "CHF"
	h := privately(t, wage, pounds, francs)
	h.with(pairRates{"GBP EUR": 1.2})

	r := h.search(h.alex, model.SearchQuery{})
	if r.Count != 4 || r.Total != 500+1200 || r.Currency.Code != "EUR" {
		t.Fatalf("count %d total %d %s", r.Count, r.Total, r.Currency.Code)
	}
	rows := map[model.Cents]model.Purchase{}
	for _, row := range r.Rows {
		rows[row.Amount] = row
	}
	if p := rows[1200]; p.Paid == nil || *p.Paid != 1000 || p.Currency != nil || p.Rate.From.Code != "GBP" {
		t.Errorf("converted: %+v", p)
	}
	if p := rows[3000]; p.Currency == nil || p.Currency.Code != "CHF" || p.Paid != nil {
		t.Errorf("no rate: %+v", p)
	}
	if got := rows[-90000]; got.As != model.FlowIncome {
		t.Errorf("money in: %+v", rows)
	}
	r = h.search(h.alex, model.SearchQuery{Min: true})
	if r.Count != 0 {
		t.Errorf("20 or more: %d rows, %+v", r.Count, r.Rows)
	}
}

func TestSearchFindsForTheOwnerTheCountedRowsFromBeforeTheTrackingStart(t *testing.T) {
	t.Parallel()
	h := privately(t)
	old := bought("2027-01-10", "1111", 700)
	h.read(h.conn, counted("main", 100000, old))
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackFrom = "2027-05-01" }))

	r := h.search(h.alex, model.SearchQuery{})
	if r.Count != 2 || r.Total != 500+700 || r.Rows[1].Amount != 700 || r.Rows[1].Private {
		t.Errorf("alex: count %d total %d %+v", r.Count, r.Total, r.Rows)
	}
	// The total reaches back further than tracking does, whichever rows the page holds.
	if past := h.search(h.alex, model.SearchQuery{Page: 1}); !r.Older || !past.Older || len(past.Rows) != 0 {
		t.Errorf("alex: older %v, and %v on a page with %d rows", r.Older, past.Older, len(past.Rows))
	}
	// Sam has a look-back, Jamie has none: neither owns the account.
	for _, p := range []model.Person{h.sam, h.jamie} {
		if r := h.search(p, model.SearchQuery{}); r.Count != 1 || r.Total != 500 || r.Older {
			t.Errorf("%s: count %d total %d older %v", p.Name, r.Count, r.Total, r.Older)
		}
	}
}

func TestSearchOfABudgetInTengeKeepsTheBanksAmounts(t *testing.T) {
	t.Parallel()
	h := newHome(t, tuesday)
	main := account("main", "Main account", "IE29AIBK93115212345678")
	main.Currency = "KZT"
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), main)
	h.count("main")
	bill := bought("2027-05-03", "1111", 1500000)
	bill.Currency = "KZT"
	h.read(conn, counted("main", 100000, bill))
	h.setUp()

	r := h.search(h.alex, model.SearchQuery{Text: "15000", Min: true})
	if r.Currency != model.CurrencyOf("KZT") || r.Count != 1 || r.Total != 1500000 {
		t.Errorf("%+v count %d total %d", r.Currency, r.Count, r.Total)
	}
}

func TestSearchAddsNoRowOfNothingToWhatTheBudgetLists(t *testing.T) {
	t.Parallel()
	// A card check on the account that does not count, and a purchase there in another currency than its own,
	// which has no amount in it and is shown by what was paid.
	abroad := ownIn("GBP", 1000, "2027-05-01")
	h := privately(t, ownEntry(0, "2027-05-02"), ownEntry(1200, "2027-05-02"))
	h.read(h.conn, counted("main", 100000, bought("2027-05-03", "1111", 0), bought("2027-01-10", "1111", 0)), leftOut("own", abroad))
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackFrom = "2027-05-01" }))

	var got []string
	for _, p := range h.search(h.alex, model.SearchQuery{}).Rows {
		got = append(got, fmt.Sprintf("%s %s %d %s", p.Date, p.Account, p.Amount, p.Kind))
	}
	// The counted account's own check is listed, as the budget lists it.
	want := []string{"2027-05-03 Main account 500 ", "2027-05-03 Main account 0 check", "2027-05-02 Own account 1200 ", "2027-05-01 Own account 0 foreign"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("alex finds %v", got)
	}
}

func TestSearchTellsAccountsOfOneNameApartByTheirEndings(t *testing.T) {
	t.Parallel()
	h := newHome(t, tuesday)
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90),
		account("main", "Main account, Current, EUR, ending 5678", "IE29AIBK93115212345678"),
		account("own", "Main account, Current, EUR, ending 0000", ownIBAN),
		account("rent", "Rent, Current, EUR, ending 0001", "IE29AIBK93115212340001"),
		// Two pockets with no number, in one currency, which only a count tells apart.
		account("pot", "Pot, EUR", ""), account("jar", "Pot, Current, EUR", ""))
	h.count("main")
	at := func(account string, amount model.Cents) model.Entry {
		e := bought("2027-05-02", "1111", amount)
		e.Account = account
		return e
	}
	h.read(conn, counted("main", 1, at("main", 100)), leftOut("own", at("own", 200)), leftOut("rent", at("rent", 300)),
		leftOut("pot", at("pot", 400)), leftOut("jar", at("jar", 500)))
	h.setUp()

	got := map[model.Cents]string{}
	for _, p := range h.search(h.alex, model.SearchQuery{}).Rows {
		got[p.Amount] = p.Account
	}
	want := map[model.Cents]string{100: "Main account ending 5678", 200: "Main account ending 0000", 300: "Rent",
		400: "Pot (2)", 500: "Pot"}
	if !maps.Equal(got, want) {
		t.Errorf("found in %v", got)
	}
}

func TestSearchingForAWholeNumberListsThoseOfExactlyItBeforeThoseNearIt(t *testing.T) {
	t.Parallel()
	at := func(day model.Date, shop string, amount model.Cents) model.Entry {
		e := bought(day, "1111", amount)
		e.Creditor.Name = shop
		return e
	}
	entries := []model.Entry{
		at("2027-04-01", "Older Exact", 30000),
		at("2027-03-31", "Oldest Exact", 30000),
		at("2027-05-03", "Unit 300", 500),
	}
	for i := range model.PageSize {
		entries = append(entries, at("2027-05-02", "Near Shop", model.Cents(30001+i)))
	}
	h, _ := oneAccount(t, tuesday, 10000000, entries...)

	first := h.search(h.alex, model.SearchQuery{Text: "300"})
	if got := names(first)[:4]; !slices.Equal(got, []string{"Older Exact", "Oldest Exact", "Unit 300", "Near Shop"}) {
		t.Errorf("first page begins %v", got)
	}
	second := h.search(h.alex, model.SearchQuery{Text: "300", Page: 1})
	if got := names(second); !slices.Equal(got, []string{"Near Shop", "Near Shop", "Near Shop"}) || second.More {
		t.Errorf("second page: %v, more %v", got, second.More)
	}
	found, err := h.Find(t.Context(), h.alex, Filter{Text: "300"}, 0)
	h.must(err)
	if got := found.Purchases[0].Merchant; got != "Older Exact" {
		t.Errorf("Find begins with %q", got)
	}
	rest, err := h.Find(t.Context(), h.alex, Filter{Text: "300"}, model.PageSize)
	h.must(err)
	if len(rest.Purchases) != 3 || rest.Purchases[2].Merchant != "Near Shop" {
		t.Errorf("Find's second page: %d rows", len(rest.Purchases))
	}
	if got := names(h.search(h.alex, model.SearchQuery{Text: "300.00"})); !slices.Equal(got, []string{"Older Exact", "Oldest Exact"}) {
		t.Errorf("with decimals: %v", got)
	}
}
