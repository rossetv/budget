package web

import (
	"image"
	"net/http"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// A note, a receipt and a new merchant name belong to any row of the list, not only to a purchase.
func TestNotesReceiptsAndRenamesWorkOnEveryKindOfRow(t *testing.T) {
	t.Parallel()
	row := func(ref string, kind model.EntryKind, amount model.Cents) model.Entry {
		return model.Entry{Account: "main", Reference: ref, Status: model.StatusBooked, Amount: amount, Currency: "EUR",
			Kind: kind, BookingDate: "2027-03-01"}
	}
	income := row("pay", model.EntryTransfer, 250000)
	income.Credit, income.Debtor = true, model.Party{Name: "Example Employer"}
	move := row("move", model.EntryTransfer, 1000)
	move.Creditor = model.Party{Name: "Alex Example", IBAN: "IE29AIBK93115212345678"}
	check := row("check", model.EntryCard, 0)
	check.Creditor, check.Card = model.Party{Name: "Card Check Shop"}, model.Card{Last4: "1111"}
	s, ids := withEntries(t, []model.Entry{income, move, check})

	kinds := map[model.Kind]string{}
	flows := map[model.Flow]string{}
	for _, id := range ids {
		p := noteOnPage(t, s, alex, id)
		kinds[p.Kind], flows[p.As] = id, id
	}
	for _, k := range []model.Kind{model.KindMove, model.KindCheck} {
		if kinds[k] == "" {
			t.Fatalf("no %q row among the sample rows: %v", k, kinds)
		}
	}
	if flows[model.FlowIncome] == "" {
		t.Fatalf("no income row among the sample rows: %v", flows)
	}

	for name, id := range map[string]string{"income": flows[model.FlowIncome], "move": kinds[model.KindMove], "check": kinds[model.KindCheck]} {
		before := noteOnPage(t, s, alex, id)
		if w := s.do(t, "PUT", "/api/purchases/"+id+"/note", sam, `{"note":"about the `+name+`"}`); w.Code != http.StatusNoContent {
			t.Fatalf("%s note: %d %s", name, w.Code, w.Body.String())
		}
		r := request(t, "PUT", "/api/purchases/"+id+"/receipt", sam, "")
		body := pngOf(t, image.NewRGBA(image.Rect(0, 0, 10, 10)))
		r.Body, r.ContentLength = readCloser(body), int64(len(body))
		r.Header.Set("Content-Type", "image/png")
		if w := s.serve(r); w.Code != http.StatusOK {
			t.Fatalf("%s receipt: %d %s", name, w.Code, w.Body.String())
		}
		wantName := "Renamed " + name
		// A row naming no merchant has none to rename, so it takes a name of its own.
		method, path, rename := "PATCH", "/api/merchants", `{"merchant":"`+before.Merchant+`","name":"`+wantName+`"}`
		if before.Merchant == "" {
			method, path, rename = "PUT", "/api/purchases/"+id+"/name", `{"name":"`+wantName+`"}`
		}
		if w := s.do(t, method, path, sam, rename); w.Code != http.StatusNoContent {
			t.Fatalf("%s rename: %d %s", name, w.Code, w.Body.String())
		}
		after := noteOnPage(t, s, alex, id)
		if after.Note != "about the "+name || after.Receipt == "" || after.Name != wantName {
			t.Errorf("%s row after: note %q, receipt %q, name %q, want %q", name, after.Note, after.Receipt, after.Name, wantName)
		}
	}
}
