package view

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const ownIBAN = "IE29AIBK93115212340000"

// private is a household on Tuesday 4 May 2027 with Alex's account "own" that does not count beside the counted
// "main", both bought at Corner Grocer, whose default category is groceries. Sam (a month's look-back) is ticked
// on "own"; Jamie is ticked on nothing.
type private struct {
	*home
	jamie model.Person
	conn  int64
}

func privately(t *testing.T, own ...model.Entry) private {
	t.Helper()
	h := newHome(t, tuesday)
	jamie, err := h.store.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.com"})
	h.must(err)
	other := account("own", "Own account", ownIBAN)
	for i, e := range own {
		if i == 0 {
			other.Currency = e.Currency
		} else if e.Currency != other.Currency {
			other.Currency = ""
			break
		}
	}
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main account", "IE29AIBK93115212345678"), other)
	h.count("main")
	h.read(conn, counted("main", 100000, bought("2027-05-03", "1111", 500)), leftOut("own", own...))
	h.setUp()
	for _, p := range h.purchases(h.alex).Purchases {
		h.must(h.store.SetPurchaseCategory(t.Context(), p.ID, model.CategoryGroceries))
	}
	h.must(h.store.SetViewers(t.Context(), h.alex, "own", []int64{h.sam.ID}))
	return private{home: h, jamie: jamie, conn: conn}
}

// id is the id the store gave the entry of this amount.
func (h *home) idOf(amount model.Cents) string {
	h.t.Helper()
	entries, err := h.store.SeenEntries(h.t.Context(), h.alex, []model.AccountSpan{{Account: "main"}, {Account: "own"}})
	h.must(err)
	for _, e := range entries {
		if e.Amount == amount {
			return e.ID()
		}
	}
	h.t.Fatalf("no entry of %d", amount)
	return ""
}

func ownEntry(amount model.Cents, day model.Date) model.Entry {
	e := bought(day, "3333", amount)
	e.Account = "own"
	return e
}

func (h private) one(p model.Person, id string) model.Purchase {
	h.t.Helper()
	list, err := h.Purchase(h.t.Context(), p, id)
	h.must(err)
	if len(list.Purchases) != 1 {
		h.t.Fatalf("%s gets %d purchases", p.Name, len(list.Purchases))
	}
	return list.Purchases[0]
}

// unknown says that p is answered for id exactly as for an id that never existed.
func (h private) unknown(p model.Person, id string) {
	h.t.Helper()
	_, want := h.Purchase(h.t.Context(), p, "no such purchase")
	got, err := h.Purchase(h.t.Context(), p, id)
	if err == nil || want == nil || err.Error() != want.Error() || errors.Is(err, model.ErrNotFound) != errors.Is(want, model.ErrNotFound) {
		h.t.Errorf("%s gets %v %v, want the answer to an unknown id: %v", p.Name, got.Purchases, err, want)
	}
}

func TestAPrivatePurchaseOpensForItsOwnerAndTheTickedOnly(t *testing.T) {
	t.Parallel()
	recent, old := ownEntry(1200, "2027-05-02"), ownEntry(900, "2027-01-10")
	h := privately(t, recent, old)

	for _, p := range []model.Person{h.alex, h.sam} {
		got := h.one(p, h.idOf(1200))
		if !got.Private || got.AccountID != "own" || got.Account != "Own account" || got.Category == "" || got.CategoryID != model.CategoryGroceries || got.CategorySet != "shop" {
			t.Errorf("%s: %+v", p.Name, got)
		}
	}
	if got := h.one(h.sam, h.idOf(1200)); got.By != h.alex.ID {
		t.Errorf("paid by %d, want the account's owner", got.By)
	}
	h.one(h.alex, h.idOf(900))
	h.unknown(h.sam, h.idOf(900))
	h.unknown(h.jamie, h.idOf(1200))
	h.limit(h.jamie, model.LookBackMonth)
	h.unknown(h.jamie, h.idOf(1200))
	h.unknown(h.jamie, h.idOf(900))

	h.must(h.store.SetViewers(t.Context(), h.alex, "own", nil))
	h.unknown(h.sam, h.idOf(1200))
}

func TestAPrivatePurchaseShowsItsOwnPickOverTheShopsAndARuleNamesTheRest(t *testing.T) {
	t.Parallel()
	picked, ruled := ownEntry(1200, "2027-05-02"), ownEntry(1300, "2027-05-02")
	ruled.Creditor.Name = "Tidewater Cafe"
	h := privately(t, picked, ruled)
	h.must(h.store.SetPurchaseCategoryOnly(t.Context(), h.idOf(1200), model.CategoryEatingOut, model.SourceHand))
	_, _, err := h.CreateRule(t.Context(), h.alex, model.RuleDraft{Contains: "tidewater", Band: model.BandAny, Category: model.CategoryEatingOut})
	h.must(err)

	if got := h.one(h.alex, h.idOf(1200)); got.CategoryID != model.CategoryEatingOut || got.CategorySet != "person" {
		t.Errorf("own pick: %+v", got)
	}
	if got := h.one(h.alex, h.idOf(1300)); got.CategoryID != model.CategoryEatingOut || got.CategorySet != "rule" {
		t.Errorf("rule: %+v", got)
	}
}

func TestAPrivatePurchaseKeepsTheStatementsWordsAboutAnAccountNotSeen(t *testing.T) {
	t.Parallel()
	// The other side is Alex's main account, which counts, and Jamie's, which only Jamie sees.
	to := ownEntry(1200, "2027-05-02")
	to.Kind, to.Card = model.EntryTransfer, model.Card{}
	to.Creditor = model.Party{Name: "Jamie Fern", IBAN: "GB82WEST12345698765432"}
	h := privately(t, to)
	h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("jamies", "Jamie's", "GB82WEST12345698765432"))
	h.must(h.store.GiveAccount(t.Context(), h.alex, "jamies", h.jamie.ID))

	if got := h.one(h.sam, h.idOf(1200)); got.IBAN != "GB82WEST12345698765432" || got.Name != "Jamie Fern" {
		t.Errorf("%+v", got)
	}
}

func TestAnOwnerOpensACountedPurchaseFromBeforeTheTrackingStart(t *testing.T) {
	t.Parallel()
	old := bought("2027-01-10", "1111", 700)
	h, _ := oneAccount(t, tuesday, 100000, old, bought("2027-05-03", "1111", 500))
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackFrom = "2027-05-01" }))
	id := h.idOf(700)

	list, err := h.Purchase(t.Context(), h.alex, id)
	h.must(err)
	if len(list.Purchases) != 1 || list.Purchases[0].Private || list.Purchases[0].Amount != 700 || list.Purchases[0].Way.Last4 != "1111" {
		t.Errorf("%+v", list.Purchases)
	}
	var untracked *model.NotTrackedError
	if _, err := h.Purchase(t.Context(), h.sam, id); !errors.As(err, &untracked) {
		t.Errorf("sam gets %v", err)
	}
}

// ratesBy answers each rate asked for with what it returns.
type ratesBy func(from, to string, day model.Date) float64

func (ratesBy) Wake() {}

func (r ratesBy) Rate(_ context.Context, from, to string, day model.Date) (model.Rate, error) {
	return model.Rate{Value: r(from, to, day), Day: day}, nil
}

func ownIn(currency string, amount model.Cents, day model.Date) model.Entry {
	e := ownEntry(amount, day)
	e.Currency = currency
	return e
}

func TestAPrivateRowDatedFarAheadIsShownAndDoesNotHang(t *testing.T) {
	t.Parallel()
	h := privately(t, ownEntry(1200, "9999-12-31"))

	if got := h.one(h.alex, h.idOf(1200)); got.Date != "9999-12-31" {
		t.Errorf("by id: %+v", got)
	}
	h.unknown(h.alex, "another")
	if r := h.search(h.alex, model.SearchQuery{}); r.Count != 2 || r.Rows[0].Date != "9999-12-31" {
		t.Errorf("search: %+v", r.Rows)
	}
	got, err := h.AccountEntries(t.Context(), h.alex, "own", "")
	h.must(err)
	if len(got.Entries) != 1 || got.Entries[0].Date != "9999-12-31" {
		t.Errorf("statement: %+v", got.Entries)
	}
}

func TestAStatementInACurrencyShownWithoutCentsKeepsTheBanksAmounts(t *testing.T) {
	t.Parallel()
	h := privately(t, ownIn("KZT", 1500000, "2027-05-02"))

	got, err := h.AccountEntries(t.Context(), h.alex, "own", "")
	h.must(err)
	if got.Currency != model.CurrencyOf("KZT") || len(got.Entries) != 1 || got.Entries[0].Amount != 1500000 {
		t.Errorf("%+v %+v", got.Currency, got.Entries)
	}
}

func TestAPrivateRowAlreadyInTheChosenCurrencyIsShownAsTheRestAre(t *testing.T) {
	t.Parallel()
	h := privately(t, ownIn("KZT", 1500000, "2027-05-02"))
	h.currency(h.alex, "KZT")
	h.with(ratesBy(func(string, string, model.Date) float64 { return 500 }))

	r := h.search(h.alex, model.SearchQuery{Text: "15000"})
	if r.Currency.Decimals != 0 || r.Count != 1 || r.Total != 15000 || r.Rows[0].Paid != nil {
		t.Errorf("%+v total %d %+v", r.Currency, r.Total, r.Rows)
	}
}

func TestPrivateRowsAskForARateOnceAndOnTheirOwnDayBeforeTheBudgetsFirstPeriod(t *testing.T) {
	t.Parallel()
	h := privately(t,
		ownIn("USD", 1000, "2027-05-04"), ownIn("USD", 2000, "2027-05-03"), ownIn("USD", 3000, "2027-05-03"),
		ownIn("USD", 4000, "2027-01-10"))
	asked := 0
	h.with(ratesBy(func(_, _ string, day model.Date) float64 {
		asked++
		if day == "2027-01-10" {
			return 2
		}
		return 3
	}))

	amounts := map[model.Cents]model.Cents{}
	for _, row := range h.search(h.alex, model.SearchQuery{}).Rows {
		if row.Paid != nil {
			amounts[*row.Paid] = row.Amount
		}
	}
	if amounts[1000] != 3000 || amounts[4000] != 8000 {
		t.Errorf("converted to %v", amounts)
	}
	if asked != 2 {
		t.Errorf("%d rates asked for, want one for the period and one for the old day", asked)
	}
}

// Every private row here is worth 100 euros, or 50,000 tenge, and a counted one is too small to be listed as 20 or more.
func TestAPrivateAmountHasTheDecimalsOfTheAnswerItIsIn(t *testing.T) {
	t.Parallel()
	euro, tenge := model.CurrencyOf("EUR"), model.CurrencyOf("KZT")
	shownTenge := model.Shown("KZT")
	amount := map[string]model.Cents{"EUR": 10000, "KZT": 5000000}
	for _, c := range []struct {
		name   string
		budget string // the currency of the counted account; empty for none
		chosen string
		row    string
		in     model.Currency // of the search and by-id answers
		want   model.Cents
	}{
		{"tenge budget, euro row", "KZT", "", "EUR", tenge, 5000000},
		{"tenge budget chosen, euro row", "KZT", "KZT", "EUR", tenge, 5000000},
		{"tenge budget, tenge row", "KZT", "", "KZT", tenge, 5000000},
		{"tenge budget read in euros, euro row", "KZT", "EUR", "EUR", euro, 10000},
		{"tenge budget read in euros, tenge row", "KZT", "EUR", "KZT", euro, 10000},
		{"euro budget, euro row", "EUR", "", "EUR", euro, 10000},
		{"euro budget, tenge row", "EUR", "", "KZT", euro, 10000},
		{"euro budget read in tenge, euro row", "EUR", "KZT", "EUR", shownTenge, 50000},
		{"euro budget read in tenge, tenge row", "EUR", "KZT", "KZT", shownTenge, 50000},
		{"no budget read in tenge, euro row", "", "KZT", "EUR", shownTenge, 50000},
		{"no budget read in tenge, tenge row", "", "KZT", "KZT", tenge, 5000000},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := newHome(t, tuesday)
			main := account("main", "Main account", "IE29AIBK93115212345678")
			own := account("own", "Own account", ownIBAN)
			own.Currency = c.row
			accounts := []model.Account{own}
			if c.budget != "" {
				main.Currency = c.budget
				accounts = append(accounts, main)
			}
			conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), accounts...)
			row := ownIn(c.row, amount[c.row], "2027-05-02")
			reads := []model.AccountRead{leftOut("own", row)}
			if c.budget != "" {
				h.count("main")
				small := bought("2027-05-03", "1111", 100)
				small.Currency = c.budget
				reads = append(reads, counted("main", 100000, small))
			}
			h.read(conn, reads...)
			h.setUp()
			if c.chosen != "" {
				h.currency(h.alex, c.chosen)
			}
			h.with(ratesBy(func(from, _ string, _ model.Date) float64 {
				if from == "EUR" {
					return 500
				}
				return 0.002
			}))
			says := func(where string, p model.Purchase, in model.Currency) {
				if p.Amount != c.want || in != c.in || p.Rate != nil && p.Rate.To != c.in {
					t.Errorf("%s: %d in %+v, rate %+v; want %d in %+v", where, p.Amount, in, p.Rate, c.want, c.in)
				}
			}

			id := h.idOf(amount[c.row])
			list, err := h.Purchase(t.Context(), h.alex, id)
			h.must(err)
			says("by id", list.Purchases[0], list.Currency)

			typed := fmt.Sprint(int64(c.want))
			if c.in.Decimals == 2 {
				typed = fmt.Sprint(int64(c.want) / 100)
			}
			r := h.search(h.alex, model.SearchQuery{Min: true, Text: typed})
			if r.Count != 1 || r.Total != c.want {
				t.Errorf("search for %s of 20 or more: %d rows, total %d", typed, r.Count, r.Total)
			}
			for _, p := range h.search(h.alex, model.SearchQuery{}).Rows {
				if p.ID == id {
					says("search", p, r.Currency)
				}
			}

			statement, err := h.AccountEntries(t.Context(), h.alex, "own", "")
			h.must(err)
			if statement.Currency != model.CurrencyOf(c.row) || len(statement.Entries) != 1 || statement.Entries[0].Amount != amount[c.row] {
				t.Errorf("statement: %+v %+v", statement.Currency, statement.Entries)
			}
		})
	}
}

func TestAPurchaseTellsEachViewerWhoAddedItsReceipts(t *testing.T) {
	t.Parallel()
	h := privately(t)
	at := time.Date(2027, 5, 3, 12, 0, 0, 0, time.UTC)
	id := h.idOf(500)
	for _, r := range []model.NewReceipt{
		{By: h.alex.ID, Via: model.ReceiptViaPerson},
		{By: h.sam.ID, Via: model.ReceiptViaPerson},
		{By: h.sam.ID, Via: model.ReceiptViaClaude},
		{},
	} {
		r.At, r.Name = at, "Paper"
		r.Image = []byte(fmt.Sprintf("%%PDF-1.4 %d %s", r.By, r.Via))
		_, _, err := h.store.AddReceipt(t.Context(), id, r)
		h.must(err)
	}

	got := h.purchases(h.sam).Purchases[0].Receipts
	people, err := h.store.People(t.Context())
	h.must(err)
	want := []string{people[0].Name, "you", "Claude", ""}
	if len(got) != len(want) {
		t.Fatalf("%d receipts, want %d", len(got), len(want))
	}
	for i, r := range got {
		if r.By != want[i] || r.Day != "2027-05-03" || r.Name != "Paper" || r.Kind != "pdf" {
			t.Errorf("receipt %d is %+v, want it by %q", i, r, want[i])
		}
	}
}
