package web

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func waitingMeal(reference, status string, amount model.Cents) model.Entry {
	return model.Entry{Account: "main", Reference: reference, Status: status, Amount: amount, Currency: "EUR",
		Kind: model.EntryCard, BookingDate: "2027-03-01", Creditor: model.Party{Name: "Kestrel Market"}}
}

// readAgain is the bank's next list for the Main account.
func readAgain(t *testing.T, s *site, entries ...model.Entry) model.Ledger {
	t.Helper()
	ctx := t.Context()
	l, err := s.store.Ledger(ctx)
	must(t, err)
	for _, a := range l.Accounts {
		if a.Hash == "main" {
			must(t, noKeys(s.store.SaveRead(ctx, model.Read{Connection: a.Connection, At: noon, Accounts: []model.AccountRead{{
				Account: "main", Ticks: a.Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: 10000}, Entries: entries,
			}}})))
		}
	}
	l, err = s.store.Ledger(ctx)
	must(t, err)
	return l
}

func purchaseAt(t *testing.T, s *site, id string) model.Purchase {
	t.Helper()
	w := s.do(t, "GET", "/api/purchases/"+id, sam, "")
	var list model.PurchaseList
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Purchases) != 1 {
		t.Fatalf("the purchase: %d %s", w.Code, w.Body)
	}
	return list.Purchases[0]
}

func TestASheetStillOpenOnAPendingPurchaseWritesToTheBookedOne(t *testing.T) {
	t.Parallel()
	s, ids := withEntries(t, []model.Entry{waitingMeal("", "PDNG", 2000)})
	old := "/api/purchases/" + ids[0]
	l := readAgain(t, s, waitingMeal("final", model.StatusBooked, 2300))
	if len(l.Entries) != 1 || l.Entries[0].ID() == ids[0] {
		t.Fatalf("the meal did not book under another id: %+v", l.Entries)
	}
	booked := l.Entries[0].ID()

	if w := s.do(t, "PUT", old+"/note", sam, `{"note":"birthday"}`); w.Code != http.StatusNoContent {
		t.Fatalf("note: %d %s", w.Code, w.Body)
	}
	if w := s.do(t, "PUT", old+"/category", sam, `{"categoryId":2}`); w.Code != http.StatusOK {
		t.Fatalf("category: %d %s", w.Code, w.Body)
	}
	got := addedReceipt(t, sendReceipt(t, s, sam, ids[0], "application/pdf", "Slip", pdfNumbered(1)))
	if w := s.do(t, "GET", got.Receipt.Address, sam, ""); w.Code != http.StatusOK {
		t.Errorf("the receipt: %d %s", w.Code, w.Body)
	}
	if w := s.do(t, "PUT", old+"/excluded", sam, `{"excluded":true}`); w.Code != http.StatusNoContent {
		t.Fatalf("excluded: %d %s", w.Code, w.Body)
	}
	p := purchaseAt(t, s, ids[0])
	if p.ID != booked || p.Note != "birthday" || p.CategoryID != 2 || !p.Excluded || len(p.Receipts) != 1 {
		t.Errorf("the booked purchase: %+v", p)
	}
}

func TestAnOldIDOfOneOfTwoAlikePendingPurchasesIsNotFound(t *testing.T) {
	t.Parallel()
	s, ids := withEntries(t, []model.Entry{waitingMeal("", "PDNG", 2000), waitingMeal("", "PDNG", 2000)})
	readAgain(t, s, waitingMeal("one", model.StatusBooked, 2000), waitingMeal("two", model.StatusBooked, 2000))
	for _, id := range ids {
		wantProblem(t, s.do(t, "PUT", "/api/purchases/"+id+"/note", alex, `{"note":"mine"}`), http.StatusNotFound, model.ProblemNotFound)
	}
}
