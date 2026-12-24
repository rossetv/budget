package web

import (
	"encoding/json"
	"image"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

const jamie = stranger // a member of this household who is ticked on nothing

// privateSite is a household with Alex's counted "main" and private "own", which Sam (a month's look-back) is
// ticked on. It gives the ids of main's purchase, own's recent one and own's old one, all from the same shop.
func privateSite(t *testing.T) (s *site, shared, recent, old string) {
	t.Helper()
	s = household(t)
	ctx := t.Context()
	_, err := s.store.AddPerson(ctx, model.NewPerson{Name: "Jamie", Email: jamie})
	must(t, err)
	account := func(hash, iban string) model.Account {
		return model.Account{Hash: hash, UID: "uid-" + hash, Holder: "Alex Example", Name: hash, Kind: model.AccountCurrent,
			IBAN: iban, Currency: "EUR", State: model.AccountOpen}
	}
	conn, err := s.store.SaveApproval(ctx, 0, model.BankID{Country: "IE", Name: "Example Bank"}, model.Session{
		ID: "approval", ValidUntil: noon.AddDate(0, 3, 0),
		Accounts: []model.Account{account("main", "IE29AIBK93115212345678"), account("own", "IE29AIBK93115212340000")},
	})
	must(t, err)
	must(t, s.store.Count(ctx, model.CountChoice{Accounts: []string{"main"}, Confirmed: []string{"main"}}, func(model.Ledger) model.Kept { return model.Kept{} }))
	l, err := s.store.Ledger(ctx)
	must(t, err)
	entry := func(account, ref string, day model.Date, amount model.Cents) model.Entry {
		return model.Entry{Account: account, Reference: ref, Status: model.StatusBooked, Amount: amount, Currency: "EUR",
			Kind: model.EntryCard, BookingDate: day, Creditor: model.Party{Name: "Kestrel Market"}, Card: model.Card{Last4: "1111"}}
	}
	var reads []model.AccountRead
	for _, a := range l.Accounts {
		read := model.AccountRead{Account: a.Hash, Ticks: a.Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 10000}}
		if a.Hash == "main" {
			read.Entries = []model.Entry{entry("main", "shared", "2027-03-01", 500)}
		} else {
			read.Entries = []model.Entry{entry("own", "recent", "2027-03-01", 600), entry("own", "old", "2026-06-01", 700)}
		}
		reads = append(reads, read)
	}
	must(t, noKeys(s.store.SaveRead(ctx, model.Read{Connection: conn, At: noon, Accounts: reads})))
	s.setUp(t)
	must(t, s.store.SetViewers(ctx, s.alex, "own", []int64{s.sam.ID}))
	entries, err := s.store.SeenEntries(ctx, s.alex, []model.AccountSpan{{Account: "main"}, {Account: "own"}})
	must(t, err)
	ids := map[string]string{}
	for _, e := range entries {
		ids[e.Reference] = e.ID()
	}
	return s, ids["shared"], ids["recent"], ids["old"]
}

// everyRoute asks every route that takes a purchase's id, and gives each answer's status and body.
func everyRoute(t *testing.T, s *site, who, id, receipt string) []string {
	t.Helper()
	var out []string
	for _, c := range []struct{ method, path, body string }{
		{"GET", "", ""},
		{"PUT", "/category", `{"categoryId":1}`},
		{"PUT", "/note", `{"note":"mine"}`},
		{"GET", "/receipts/" + receipt, ""},
		{"POST", "/receipts", "picture"},
		{"DELETE", "/receipts/" + receipt, ""},
		{"PUT", "/excluded", `{"excluded":true}`},
	} {
		w := s.do(t, c.method, "/api/purchases/"+id+c.path, who, c.body)
		out = append(out, c.method+c.path+" "+http.StatusText(w.Code)+" "+w.Body.String())
	}
	return out
}

func unknownToAll(t *testing.T, s *site, who, id, receipt string) {
	t.Helper()
	want, got := everyRoute(t, s, who, "no-such-purchase", receipt), everyRoute(t, s, who, id, receipt)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s: %s, but an unknown id gets %s", who, got[i], want[i])
		}
	}
}

func TestAPrivatePurchaseAnswersEveryoneElseAsAnUnknownID(t *testing.T) {
	t.Parallel()
	s, _, recent, old := privateSite(t)
	added, _, err := s.store.AddReceipt(t.Context(), recent, model.NewReceipt{Image: []byte("%PDF-1.4 kept")})
	must(t, err)
	its := strconv.FormatInt(added.ID, 10)

	unknownToAll(t, s, jamie, recent, its)
	unknownToAll(t, s, jamie, old, its)
	unknownToAll(t, s, sam, old, its)
	p, err := s.store.PersonByEmail(t.Context(), jamie)
	must(t, err)
	limit := model.LookBackMonth
	must(t, s.store.ChangePerson(t.Context(), p.ID, model.PersonChange{LookBack: &limit}))
	unknownToAll(t, s, jamie, recent, its)

	must(t, s.store.SetViewers(t.Context(), s.alex, "own", nil))
	unknownToAll(t, s, sam, recent, its)
	// A file that would be taken, so that only the refusal of the purchase can turn it away.
	for _, who := range []string{jamie, sam} {
		want := sendReceipt(t, s, who, "no-such-purchase", "application/pdf", "", pdfNumbered(1))
		if w := sendReceipt(t, s, who, recent, "application/pdf", "", pdfNumbered(1)); w.Code != want.Code || w.Body.String() != want.Body.String() {
			t.Errorf("%s sends a receipt: %d %s, unknown gets %d %s", who, w.Code, w.Body, want.Code, want.Body)
		}
	}

	kept, err := s.store.ListReceipts(t.Context(), recent)
	must(t, err)
	if len(kept) != 1 || kept[0].ID != added.ID {
		t.Errorf("after the refusals the purchase holds %+v", kept)
	}
}

func TestAPrivatePurchaseTakesACategoryNoteAndReceiptForItsOwnerAndViewers(t *testing.T) {
	t.Parallel()
	s, shared, recent, old := privateSite(t)
	path := "/api/purchases/" + recent
	before := noteOnPage(t, s, alex, shared)

	for _, who := range []string{sam, alex} {
		w := s.do(t, "PUT", path+"/category", who, `{"categoryId":2}`)
		var got model.Purchase
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil {
			t.Fatalf("%s category: %d %s", who, w.Code, w.Body)
		}
		if !got.Private || got.AccountID != "own" || got.Account != "own" || got.CategoryID != 2 {
			t.Errorf("%s gets %+v", who, got)
		}
		if w := s.do(t, "PUT", path+"/note", who, `{"note":"mine"}`); w.Code != http.StatusNoContent {
			t.Errorf("%s note: %d %s", who, w.Code, w.Body)
		}
		added := addedReceipt(t, sendReceipt(t, s, who, recent, "image/png", "", pngOf(t, image.NewRGBA(image.Rect(0, 0, 2, 2)))))
		if w := s.do(t, "GET", added.Receipt.Address, who, ""); w.Code != http.StatusOK {
			t.Errorf("%s reads the receipt: %d", who, w.Code)
		}
		if w := s.do(t, "DELETE", added.Receipt.Address, who, ""); w.Code != http.StatusNoContent {
			t.Errorf("%s removes the receipt: %d", who, w.Code)
		}
		// Leaving out of the budget means nothing for what is not in it.
		want := s.do(t, "PUT", "/api/purchases/no-such-purchase/excluded", who, `{"excluded":true}`)
		if w := s.do(t, "PUT", path+"/excluded", who, `{"excluded":true}`); w.Code != want.Code || w.Body.String() != want.Body.String() {
			t.Errorf("%s leaves it out: %d %s, unknown gets %d %s", who, w.Code, w.Body, want.Code, want.Body)
		}
	}
	if after := noteOnPage(t, s, alex, shared); after.CategoryID != before.CategoryID || after.Note != "" {
		t.Errorf("the shared purchase of the same shop changed: %+v", after)
	}
	if w := s.do(t, "PUT", "/api/purchases/"+old+"/note", alex, `{"note":"mine"}`); w.Code != http.StatusNoContent {
		t.Errorf("the owner's old row: %d %s", w.Code, w.Body)
	}
}

func TestAPurchaseIsReadByItsIDOnlyWithinReach(t *testing.T) {
	t.Parallel()
	s, _, recent, old := privateSite(t)

	for _, who := range []string{alex, sam} {
		w := s.do(t, "GET", "/api/purchases/"+recent, who, "")
		var got model.PurchaseList
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Purchases) != 1 {
			t.Fatalf("%s: %d %s", who, w.Code, w.Body)
		}
		p := got.Purchases[0]
		if p.ID != recent || p.Amount != 600 || p.Account != "own" || !p.Private || got.Currency.Code != "EUR" {
			t.Errorf("%s gets %+v in %q", who, p, got.Currency.Code)
		}
	}
	for _, c := range []struct{ why, who, id string }{
		{"past a look-back", sam, old},
		{"of a private account", jamie, recent},
		{"unknown", alex, "no-such-purchase"},
	} {
		want := s.do(t, "GET", "/api/purchases/no-such-purchase", c.who, "")
		w := s.do(t, "GET", "/api/purchases/"+c.id, c.who, "")
		if w.Code < 400 || w.Code != want.Code || w.Body.String() != want.Body.String() || strings.Contains(w.Body.String(), "Kestrel") {
			t.Errorf("%s: %d %s, an unknown id gets %d %s", c.why, w.Code, w.Body, want.Code, want.Body)
		}
	}
}

func TestSearchNamesTheAccountOfAPrivatePurchase(t *testing.T) {
	t.Parallel()
	s, _, recent, _ := privateSite(t)

	for who, want := range map[string]int{alex: 3, sam: 2, jamie: 1} {
		w := s.do(t, "GET", "/api/search", who, "")
		var got model.SearchResult
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil {
			t.Fatalf("%s: %d %s", who, w.Code, w.Body)
		}
		if got.Count != want {
			t.Errorf("%s finds %d, want %d: %s", who, got.Count, want, w.Body)
		}
		for _, p := range got.Rows {
			if p.ID == recent && (p.Account != "own" || !p.Private) {
				t.Errorf("%s: %+v", who, p)
			}
		}
	}
}
