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
	l := readAgain(t, s, waitingMeal("final", model.StatusBooked, 2000))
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

func TestASheetOpenOnOneShopNeverWritesToAnother(t *testing.T) {
	t.Parallel()
	zebra := waitingMeal("", "PDNG", 2000)
	zebra.Creditor.Name = "Zebra Shop"
	s, _ := withEntries(t, []model.Entry{waitingMeal("", "PDNG", 2000), zebra})
	before := s.do(t, "GET", "/api/period?ago=0", sam, "")
	var page model.PeriodPage
	must(t, json.Unmarshal(before.Body.Bytes(), &page))
	ids := map[string]string{}
	for _, d := range page.Period.Days {
		for _, p := range d.Purchases {
			ids[p.Merchant] = p.ID
		}
	}
	readAgain(t, s, waitingMeal("final", model.StatusBooked, 2000), zebra)
	w := s.do(t, "PUT", "/api/purchases/"+ids["Kestrel Market"]+"/note", sam, `{"note":"for Kestrel"}`)
	if w.Code != http.StatusNoContent {
		t.Fatalf("note: %d %s", w.Code, w.Body)
	}
	after := s.do(t, "GET", "/api/period?ago=0", sam, "")
	page = model.PeriodPage{}
	must(t, json.Unmarshal(after.Body.Bytes(), &page))
	for _, d := range page.Period.Days {
		for _, p := range d.Purchases {
			if (p.Note != "") != (p.Merchant == "Kestrel Market") {
				t.Errorf("%s has the note %q", p.Merchant, p.Note)
			}
		}
	}
}

func wantConflict(t *testing.T, s *site, path, body, now string) {
	t.Helper()
	w := s.do(t, "PUT", path, sam, body)
	if w.Code != http.StatusConflict || w.Body.String() != now+"\n" {
		t.Errorf("%s: got %d %s, want 409 %s", body, w.Code, w.Body, now)
	}
}

func TestAChangeFromAStaleSheetIsRefusedAndShowsWhatIsThere(t *testing.T) {
	t.Parallel()
	s, ids := withEntries(t, []model.Entry{waitingMeal("one", model.StatusBooked, 500)})
	path := "/api/purchases/" + ids[0]
	ok := func(method, path, body string, status int) {
		t.Helper()
		if w := s.do(t, method, path, sam, body); w.Code != status {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}

	ok("PUT", path+"/note", `{"note":"from the phone","was":""}`, http.StatusNoContent)
	wantConflict(t, s, path+"/note", `{"note":"mine","was":""}`, `{"code":"changed","field":"","note":"from the phone"}`)
	wantConflict(t, s, path+"/note", `{"note":"","was":"older"}`, `{"code":"changed","field":"","note":"from the phone"}`)
	// Sent again after a lost answer, and written over what was looked at.
	ok("PUT", path+"/note", `{"note":"from the phone","was":""}`, http.StatusNoContent)
	ok("PUT", path+"/note", `{"note":"mine","was":" from the phone "}`, http.StatusNoContent)
	ok("PUT", path+"/note", `{"note":"two\nlines","was":"mine"}`, http.StatusNoContent)
	ok("PUT", path+"/note", `{"note":"as before","was":"two\nlines"}`, http.StatusNoContent)
	if got := purchaseAt(t, s, ids[0]).Note; got != "as before" {
		t.Errorf("the note is %q", got)
	}

	ok("PUT", path+"/category", `{"categoryId":2,"was":0}`, http.StatusOK)
	wantConflict(t, s, path+"/category", `{"categoryId":3,"was":0}`, `{"code":"changed","field":"","categoryId":2}`)
	ok("PUT", path+"/category", `{"categoryId":2,"was":0}`, http.StatusOK)
	ok("PUT", path+"/category", `{"categoryId":3,"was":2}`, http.StatusOK)
	if got := purchaseAt(t, s, ids[0]).CategoryID; got != 3 {
		t.Errorf("the category is %d", got)
	}

	shop := func(name, was string) string {
		return `{"merchant":"Kestrel Market","name":"` + name + `","was":"` + was + `"}`
	}
	ok("PATCH", "/api/merchants", shop("Kestrel", ""), http.StatusNoContent)
	w := s.do(t, "PATCH", "/api/merchants", sam, shop("Corner", ""))
	if want := `{"code":"changed","field":""}` + "\n"; w.Code != http.StatusConflict || w.Body.String() != want {
		t.Errorf("rename: %d %s", w.Code, w.Body)
	}
	ok("PATCH", "/api/merchants", shop("Kestrel", ""), http.StatusNoContent)
	ok("PATCH", "/api/merchants", shop("Corner", "Kestrel"), http.StatusNoContent)
	if got := purchaseAt(t, s, ids[0]).Name; got != "Corner" {
		t.Errorf("the name is %q", got)
	}
}
