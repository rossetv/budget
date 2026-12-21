package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

func spendOf(page model.PeriodPage) model.Cents { return page.Period.Spent }

func periodOf(t *testing.T, s *site, who string) model.PeriodPage {
	t.Helper()
	w := s.do(t, "GET", "/api/period?ago=0", who, "")
	if w.Code != http.StatusOK {
		t.Fatalf("period: %d %s", w.Code, w.Body.String())
	}
	var page model.PeriodPage
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	return page
}

func entry(ref, currency string, credit bool) model.Entry {
	e := model.Entry{
		Account: "main", Reference: ref, Status: model.StatusBooked, Amount: 500, Currency: currency,
		Kind: model.EntryCard, BookingDate: "2027-03-01", Creditor: model.Party{Name: "Kestrel Market"},
		Card: model.Card{Last4: "1111"},
	}
	if credit {
		e.Kind, e.Credit, e.Card = model.EntryTransfer, true, model.Card{}
		e.Creditor, e.Debtor = model.Party{}, model.Party{Name: "Example Employer"}
	}
	return e
}

func idOf(t *testing.T, s *site, ref string) string {
	t.Helper()
	l, err := s.store.Ledger(t.Context())
	must(t, err)
	for _, e := range l.Entries {
		if e.Reference == ref {
			return e.ID()
		}
	}
	t.Fatalf("no entry %s", ref)
	return ""
}

func TestAnyPersonExcludesATransactionAndTheFiguresFollow(t *testing.T) {
	t.Parallel()
	s, ids := withPurchase(t, "one")
	path := "/api/purchases/" + ids[0] + "/excluded"
	before := spendOf(periodOf(t, s, sam))
	if before == 0 {
		t.Fatal("the purchase is not counted to begin with")
	}
	if w := s.do(t, "PUT", path, sam, `{"excluded":true}`); w.Code != http.StatusNoContent {
		t.Fatalf("exclude: %d %s", w.Code, w.Body.String())
	}
	page := periodOf(t, s, alex)
	if got := noteOnPage(t, s, alex, ids[0]); !got.Excluded || got.ExcludedBy != model.ExcludedPerson {
		t.Errorf("the row after excluding: %+v", got)
	}
	if spendOf(page) != 0 {
		t.Errorf("spent %d with the only purchase left out", spendOf(page))
	}
	if w := s.do(t, "PUT", path, sam, `{"excluded":false}`); w.Code != http.StatusNoContent {
		t.Fatalf("count: %d %s", w.Code, w.Body.String())
	}
	if got := spendOf(periodOf(t, s, alex)); got != before {
		t.Errorf("spent %d after counting it again, want %d", got, before)
	}
	if w := s.do(t, "PUT", path, sam, `{}`); w.Code != http.StatusBadRequest {
		t.Errorf("a body without the choice: %d", w.Code)
	}
	if w := s.do(t, "PUT", "/api/purchases/nothing/excluded", alex, `{"excluded":true}`); w.Code != http.StatusNotFound {
		t.Errorf("an unknown purchase: %d", w.Code)
	}
}

func TestAForeignCurrencyRowCannotBeExcludedOrCounted(t *testing.T) {
	t.Parallel()
	s, _ := withEntries(t, []model.Entry{entry("usd", "USD", false)})
	id := idOf(t, s, "usd")
	for _, body := range []string{`{"excluded":true}`, `{"excluded":false}`} {
		w := s.do(t, "PUT", "/api/purchases/"+id+"/excluded", sam, body)
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "another currency") {
			t.Errorf("%s: %d %q", body, w.Code, w.Body.String())
		}
	}
}

// lockedView gives every purchase the lock it is set to, as the matched top-up has.
type lockedView struct {
	model.View
	lock model.Locked
}

func (v *lockedView) Purchase(ctx context.Context, p model.Person, id string) (model.PurchaseList, error) {
	l, err := v.View.Purchase(ctx, p, id)
	for i := range l.Purchases {
		l.Purchases[i].Locked = v.lock
	}
	return l, err
}

func TestTheMatchedTopUpCannotBeExcluded(t *testing.T) {
	t.Parallel()
	stub := &lockedView{lock: model.LockedTopUp}
	s, ids := withEntries(t, []model.Entry{entry("top", "EUR", true)}, stub)
	stub.View = view.New(s.store, func() time.Time { return noon })
	w := s.do(t, "PUT", "/api/purchases/"+ids[0]+"/excluded", sam, `{"excluded":true}`)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "sets the budget") {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
	if got, _ := s.store.Ledger(t.Context()); len(got.Exclusions) != 0 {
		t.Errorf("the refusal stored %v", got.Exclusions)
	}
}

func TestIncomeCategoriesAreAddedByAnyPersonAndAPickMustFitTheRow(t *testing.T) {
	t.Parallel()
	s, _ := withEntries(t, []model.Entry{entry("shop", "EUR", false), entry("pay", "EUR", true)})
	shop, pay := idOf(t, s, "shop"), idOf(t, s, "pay")
	if w := s.do(t, "POST", "/api/categories", sam, `{"name":"Side work","icon":"paw","income":true}`); w.Code != http.StatusNoContent {
		t.Fatalf("add: %d %s", w.Code, w.Body.String())
	}
	if w := s.do(t, "POST", "/api/categories", sam, `{"name":"Pets","icon":"paw"}`); w.Code != http.StatusNoContent {
		t.Fatalf("add spending: %d %s", w.Code, w.Body.String())
	}
	var salary, pets int64
	for _, c := range periodOf(t, s, sam).Categories {
		switch c.Name {
		case "Side work":
			salary = c.ID
			if !c.Income {
				t.Errorf("Side work is not on the income list: %+v", c)
			}
		case "Pets":
			pets = c.ID
			if c.Income {
				t.Errorf("Pets is on the income list: %+v", c)
			}
		}
	}
	put := func(id string, category int64) int {
		return s.do(t, "PUT", "/api/purchases/"+id+"/category", sam, fmt.Sprintf(`{"categoryId":%d}`, category)).Code
	}
	if got := put(pay, pets); got != http.StatusBadRequest {
		t.Errorf("a spending category on money in: %d", got)
	}
	if got := put(shop, salary); got != http.StatusBadRequest {
		t.Errorf("an income category on a purchase: %d", got)
	}
	if got := noteOnPage(t, s, sam, pay); got.CategoryID != 0 {
		t.Errorf("a refused pick was stored: %+v", got)
	}
	if got := put(pay, salary); got != http.StatusOK {
		t.Fatalf("income pick: %d", got)
	}
	if got := noteOnPage(t, s, sam, pay); got.CategoryID != salary {
		t.Errorf("the row after the pick: %+v", got)
	}
	l, err := s.store.Ledger(t.Context())
	must(t, err)
	var kept bool
	for _, x := range l.Merchants {
		kept = kept || x.IncomeCategoryID != nil && *x.IncomeCategoryID == salary
	}
	if !kept {
		t.Errorf("the payer's default was not set: %+v", l.Merchants)
	}
}
