package web

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

// parity knows every currency but XXX, all at one to one.
type parity struct{}

func (parity) Wake() {}

func (parity) Rate(_ context.Context, from, _ string, day model.Date) (model.Rate, error) {
	if from == "XXX" {
		return model.Rate{}, model.ErrNoRate
	}
	return model.Rate{Value: 1, Day: day}, nil
}

func assetSite(t *testing.T) *site {
	t.Helper()
	s := household(t)
	var err error
	s.h, err = New(Parts{
		Store: s.store, Reader: s.reader, Rates: parity{}, Access: access.New(team, audiences), Site: siteURL, Code: code,
		View: view.New(s.store, func() time.Time { return noon }, view.WithFX(parity{})), Log: slog.New(slog.NewTextHandler(s.logs, nil)),
	})
	must(t, err)
	return s
}

const drawer = `{"kind":"cash","name":" Drawer ","currency":"USD","amount":30000}`

func TestAnAssetIsAddedSharedChangedAndRemoved(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	w := s.do(t, "POST", "/api/assets", alex, drawer)
	var added struct{ ID string }
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &added) != nil || added.ID == "" {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	path := "/api/assets/" + added.ID
	for _, c := range []struct{ method, path, body string }{
		{"PUT", path + "/viewers", fmt.Sprintf(`{"people":[%d],"was":[]}`, s.sam.ID)},
		{"PUT", path, `{"kind":"cash","name":"Box","currency":"USD","amount":100}`},
	} {
		if w := s.do(t, c.method, c.path, alex, c.body); w.Code != http.StatusNoContent {
			t.Fatalf("%s %s: got %d %q", c.method, c.path, w.Code, w.Body.String())
		}
	}
	got, err := s.store.Assets(t.Context(), s.sam)
	must(t, err)
	if len(got) != 1 || got[0].Name != "Box" || got[0].Amount != 100 || got[0].SetOn == "" {
		t.Errorf("Sam sees %+v", got)
	}
	if w := s.do(t, "DELETE", path, alex, ""); w.Code != http.StatusNoContent {
		t.Fatalf("removing: got %d %q", w.Code, w.Body.String())
	}
	got, err = s.store.Assets(t.Context(), s.alex)
	must(t, err)
	if len(got) != 0 {
		t.Errorf("still kept: %+v", got)
	}
}

func TestSomeoneElsesAssetAnswersAsAMadeUpOne(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	id, err := s.store.AddAsset(t.Context(), s.alex, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "USD", SetOn: "2027-01-01"})
	must(t, err)
	check := func(who string) {
		t.Helper()
		for _, c := range []struct{ method, path, body string }{
			{"PUT", "", drawer},
			{"DELETE", "", ""},
			{"PUT", "/viewers", `{"people":[],"was":[]}`},
		} {
			theirs := s.do(t, c.method, "/api/assets/"+id+c.path, who, c.body)
			madeUp := s.do(t, c.method, "/api/assets/no-such-thing"+c.path, who, c.body)
			wantProblem(t, theirs, http.StatusNotFound, model.ProblemNotFound)
			if theirs.Body.String() != madeUp.Body.String() || theirs.Code != madeUp.Code || fmt.Sprint(theirs.Header()) != fmt.Sprint(madeUp.Header()) {
				t.Errorf("%s %s tells them apart: %d %q, %d %q", c.method, c.path, theirs.Code, theirs.Body.String(), madeUp.Code, madeUp.Body.String())
			}
		}
	}
	check(sam)
	// Being ticked lets them look, and no more.
	must(t, s.store.SetAssetViewers(t.Context(), s.alex, id, []int64{s.sam.ID}))
	check(sam)
}

func TestTickingNeedsAListOfPeople(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	id, err := s.store.AddAsset(t.Context(), s.alex, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "USD", SetOn: "2027-01-01"})
	must(t, err)
	must(t, s.store.SetAssetViewers(t.Context(), s.alex, id, []int64{s.sam.ID}))
	for field, body := range map[string]string{"people": `{"was":[]}`, "was": `{"people":[]}`} {
		w := s.do(t, "PUT", "/api/assets/"+id+"/viewers", alex, body)
		wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
		if got := problemIn(t, w).Field; got != field {
			t.Errorf("%s: field %q, want %q", body, got, field)
		}
	}
}

func TestAnAssetIsNotSharedFromAPageThatIsOutOfDate(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	id, err := s.store.AddAsset(t.Context(), s.alex, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "USD", SetOn: "2027-01-01"})
	must(t, err)
	w := s.do(t, "PUT", "/api/assets/"+id+"/viewers", alex, fmt.Sprintf(`{"people":[%d],"was":[%[1]d]}`, s.sam.ID))
	wantProblem(t, w, http.StatusConflict, model.ProblemChanged)
	if got, err := s.store.Assets(t.Context(), s.sam); err != nil || len(got) != 0 {
		t.Errorf("Sam sees %+v, %v", got, err)
	}
}

func TestABadAssetNamesTheFieldAtFault(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	for field, body := range map[string]string{
		"name":     `{"kind":"cash","name":"","currency":"USD"}`,
		"currency": `{"kind":"cash","name":"Drawer","currency":"XXX"}`,
		"units":    `{"kind":"shares","name":"Fund","currency":"EUR","units":0,"price":1}`,
	} {
		w := s.do(t, "POST", "/api/assets", alex, body)
		var p model.Problem
		if w.Code != http.StatusBadRequest || json.Unmarshal(w.Body.Bytes(), &p) != nil || p.Field != field {
			t.Errorf("%s: got %d %q", field, w.Code, w.Body.String())
		}
	}
}

func TestTheCurrenciesOfferedAreThoseOfTheNewestRates(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	offered := func(want string) {
		t.Helper()
		w := s.do(t, "GET", "/api/currencies", sam, "")
		if w.Code != http.StatusOK || w.Body.String() != want+"\n" {
			t.Errorf("got %d %q, want %s", w.Code, w.Body.String(), want)
		}
	}
	offered(`["KZT"]`)
	for day, code := range map[model.Date]string{"2027-01-04": "GBP", "2027-01-05": "USD"} {
		must(t, s.store.SaveRates(t.Context(), model.DayRates{Day: day, PerUnit: map[string]float64{code: 500, "EUR": 500}}, false))
	}
	mine := "CHF"
	must(t, s.store.ChangePerson(t.Context(), s.sam.ID, model.PersonChange{Currency: &mine}))
	offered(`["CHF","EUR","KZT","USD"]`)
}

func (f *fakePrices) KeepShown(ctx context.Context) error {
	return f.called(fmt.Sprintf("keep shown to %d", model.Asker(ctx)))
}

// askers is a fakePrices that notes whom each search and price was for.
type askers struct{ *fakePrices }

func (a askers) Search(ctx context.Context, _ string) ([]model.Listing, error) {
	return nil, a.called(fmt.Sprintf("search for %d", model.Asker(ctx)))
}

func (a askers) Price(ctx context.Context, _ string) (model.Quote, error) {
	return model.Quote{}, a.called(fmt.Sprintf("price for %d", model.Asker(ctx)))
}

func TestThePriceRoutesAndAddingSharesSayWhomTheyAreFor(t *testing.T) {
	t.Parallel()
	p := &fakePrices{}
	s := household(t)
	var err error
	s.h, err = New(Parts{
		Store: s.store, Reader: s.reader, Rates: parity{}, Prices: askers{p}, Access: access.New(team, audiences),
		Site: siteURL, Code: code,
		View: view.New(s.store, func() time.Time { return noon }, view.WithFX(parity{})), Log: slog.New(slog.NewTextHandler(s.logs, nil)),
	})
	must(t, err)
	s.do(t, "GET", "/api/tickers?q=exbd", sam, "")
	s.do(t, "GET", "/api/tickers/price?symbol=EXBF.AMS", sam, "")
	const shares = `{"kind":"shares","name":"Example Bond Fund","symbol":"EXBF.AMS","currency":"EUR","units":100000000}`
	w := s.do(t, "POST", "/api/assets", sam, shares)
	var made struct{ ID string }
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &made) != nil {
		t.Fatalf("adding gave %d %q", w.Code, w.Body.String())
	}
	if w := s.do(t, "PUT", "/api/assets/"+made.ID, sam, shares); w.Code != http.StatusNoContent {
		t.Fatalf("changing gave %d %q", w.Code, w.Body.String())
	}
	if want := []string{"search for 2", "price for 2", "keep shown to 2", "keep shown to 2"}; !slices.Equal(p.calls, want) {
		t.Errorf("asked %q", p.calls)
	}
}

// boughtShares gives Alex shares priced by hand, Sam ticked on them, with a purchase of 10 units; it gives the
// holding's path and the purchase's id.
func boughtShares(t *testing.T, s *site) (path, move string) {
	t.Helper()
	id, err := s.store.AddAsset(t.Context(), s.alex, model.AssetInput{Kind: model.AssetShares, Name: "Example World ETF",
		Currency: "EUR", Price: 20_000_000, Counted: 500_000_000, SetOn: "2027-03-01"})
	must(t, err)
	must(t, s.store.SetAssetViewers(t.Context(), s.alex, id, []int64{s.sam.ID}))
	path = "/api/assets/" + id
	added := changeIn(t, s.do(t, "POST", path+"/moves", alex, `{"moves":[`+purchase+`]}`))
	if len(added.Added) != 1 {
		t.Fatalf("added %+v", added)
	}
	return path, added.Added[0]
}

const purchase = `{"kind":"buy","day":"2027-03-02","units":1000000000,"price":10000000,"fee":100}`

func changeIn(t *testing.T, w *httptest.ResponseRecorder) model.HoldingChange {
	t.Helper()
	var c model.HoldingChange
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &c) != nil {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	return c
}

func holdingAs(t *testing.T, s *site, path, who string) (model.HoldingPage, string) {
	t.Helper()
	w := s.do(t, "GET", path, who, "")
	var page model.HoldingPage
	// The points are written as lists, which the model does not read back.
	body := struct {
		*model.HoldingPage
		Closes, Line any
	}{HoldingPage: &page}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &body) != nil {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	return page, w.Body.String()
}

func TestAHoldingsPageTellsOnlyItsOwnerOfTheMoves(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	path, move := boughtShares(t, s)
	page, _ := holdingAs(t, s, path, alex)
	if page.Own == nil || len(page.Own.Moves) != 1 || page.Own.Moves[0].ID != move {
		t.Errorf("Alex sees %+v", page.Own)
	}
	_, body := holdingAs(t, s, path, sam)
	if !strings.Contains(body, `"own":null`) {
		t.Errorf("Sam sees %s", body)
	}
	for _, word := range []string{"moves", "paid", "fee", "undated", "count", "grown", "made", "growth", move} {
		if strings.Contains(body, word) {
			t.Errorf("Sam is told %q: %s", word, body)
		}
	}
}

func TestSeveralMovesAreSavedTogetherOrNotAtAll(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	path, move := boughtShares(t, s)
	later := `{"id":"` + move + `","kind":"buy","day":"2027-03-03","units":100000000,"price":1,"fee":0}`
	for field, moves := range map[string]string{
		"moves.1.day": later + `,{"kind":"buy","day":"2027-04-01","units":1,"price":1}`,
		"moves":       "",
	} {
		w := s.do(t, "POST", path+"/moves", alex, `{"moves":[`+moves+`]}`)
		wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
		if got := problemIn(t, w).Field; got != field {
			t.Errorf("field %q, want %q", got, field)
		}
	}
	many := `{"moves":[` + strings.Repeat(later+",", 500) + later + `]}`
	w := s.do(t, "POST", path+"/moves", alex, many)
	wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
	if got := problemIn(t, w).Field; got != "moves" {
		t.Errorf("too many: field %q", got)
	}
	tried := changeIn(t, s.do(t, "POST", path+"/moves", alex, `{"moves":[`+later+`],"dry":true}`))
	if len(tried.Own.Moves) != 2 {
		t.Errorf("tried %+v", tried.Own.Moves)
	}
	if page, _ := holdingAs(t, s, path, alex); len(page.Own.Moves) != 1 {
		t.Errorf("saved %+v", page.Own.Moves)
	}
	// A row already there is left out when asked, and an id sent with a row is not the one it gets.
	saved := changeIn(t, s.do(t, "POST", path+"/moves", alex, `{"moves":[`+purchase+`,`+later+`],"skip_known":true}`))
	if len(saved.Known) != 1 || len(saved.Added) != 1 || saved.Added[0] == move {
		t.Errorf("saved %+v", saved)
	}
}

func TestAShortSaleProblemNamesTheSale(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	path, _ := boughtShares(t, s)
	w := s.do(t, "POST", path+"/moves", alex, `{"moves":[{"kind":"sell","day":"2027-03-03","units":1600000000,"price":1}]}`)
	wantProblem(t, w, http.StatusConflict, model.ProblemShortSale)
	var got model.ShortSaleProblem
	must(t, json.Unmarshal(w.Body.Bytes(), &got))
	if got.Sale != (model.ShortSale{Day: "2027-03-03", Units: 1_600_000_000}) || got.Held != 1_500_000_000 {
		t.Errorf("got %s", w.Body.String())
	}
}

func TestAMoveIsChangedAndRemoved(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	path, move := boughtShares(t, s)
	one := path + "/moves/" + move
	other := `{"kind":"buy","day":"2027-03-02","units":200000000,"price":10000000}`
	for _, c := range []struct {
		method, body string
		held         model.Units
	}{
		{"PUT", `{"move":` + other + `,"dry":true}`, 700_000_000},
		{"DELETE", `{"dry":true}`, 500_000_000},
		{"PUT", `{"move":` + other + `}`, 700_000_000},
		{"DELETE", `{}`, 500_000_000},
	} {
		if got := changeIn(t, s.do(t, c.method, one, alex, c.body)); got.Held != c.held {
			t.Errorf("%s %s: held %d, want %d", c.method, c.body, got.Held, c.held)
		}
		if strings.Contains(c.body, `"dry":true`) {
			if page, _ := holdingAs(t, s, path, alex); len(page.Own.Moves) != 1 || page.Own.Moves[0].Units != 1_000_000_000 {
				t.Errorf("%s %s was saved: %+v", c.method, c.body, page.Own.Moves)
			}
		}
	}
	if page, _ := holdingAs(t, s, path, alex); len(page.Own.Moves) != 0 {
		t.Errorf("still kept: %+v", page.Own.Moves)
	}
}

func TestTheCountOfAHoldingIsSetAndCleared(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	path, _ := boughtShares(t, s)
	set := changeIn(t, s.do(t, "PUT", path+"/count", alex, `{"units":2000000000,"day":"2027-03-03"}`))
	if set.Held != 2_000_000_000 {
		t.Errorf("set: %+v", set)
	}
	for _, body := range []string{`{"units":3000000000,"day":"2027-03-03","dry":true}`, `{"clear":true,"dry":true}`} {
		changeIn(t, s.do(t, "PUT", path+"/count", alex, body))
		if page, _ := holdingAs(t, s, path, alex); page.Own.Count == nil || page.Own.Count.Units != 2_000_000_000 {
			t.Errorf("%s was saved: %+v", body, page.Own.Count)
		}
	}
	for field, body := range map[string]string{
		"units": `{"clear":true,"units":1,"day":"2027-03-03"}`,
		"day":   `{"units":1}`,
	} {
		w := s.do(t, "PUT", path+"/count", alex, body)
		wantProblem(t, w, http.StatusBadRequest, model.ProblemBadRequest)
		if got := problemIn(t, w).Field; got != field {
			t.Errorf("%s: field %q, want %q", body, got, field)
		}
	}
	// A day alone is no count of none.
	wantProblem(t, s.do(t, "PUT", path+"/count", alex, `{"day":"2027-03-03"}`), http.StatusBadRequest, model.ProblemBadRequest)
	if got := changeIn(t, s.do(t, "PUT", path+"/count", alex, `{"clear":true}`)); got.Own.Count != nil || got.Held != 1_000_000_000 {
		t.Errorf("cleared: %+v", got)
	}
}

func TestSharesAtNothingCanBeRenamedAndRepriced(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	path, move := boughtShares(t, s)
	changeIn(t, s.do(t, "PUT", path+"/count", alex, `{"clear":true}`))
	changeIn(t, s.do(t, "DELETE", path+"/moves/"+move, alex, `{}`))
	w := s.do(t, "PUT", path, alex, `{"kind":"shares","name":"Fund","currency":"EUR","price":30000000,"units":0}`)
	if w.Code != http.StatusNoContent {
		t.Errorf("got %d %q", w.Code, w.Body.String())
	}
}

func TestAHoldingsUnitsAndTickerStayUnderPurchases(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	path, _ := boughtShares(t, s)
	const same = `{"kind":"shares","name":"Fund","currency":"EUR","price":20000000`
	wantProblem(t, s.do(t, "PUT", path, alex, same+`,"units":100000000}`), http.StatusConflict, model.ProblemUnitsFixed)
	wantProblem(t, s.do(t, "PUT", path, alex, `{"kind":"shares","name":"Fund","currency":"USD","price":1}`),
		http.StatusConflict, model.ProblemTickerFixed)
	if w := s.do(t, "PUT", path, alex, same+`}`); w.Code != http.StatusNoContent {
		t.Errorf("renaming: got %d %q", w.Code, w.Body.String())
	}
}

func TestOnlyTheOwnerWritesToAHolding(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	path, move := boughtShares(t, s)
	check := func(who string) {
		t.Helper()
		for _, c := range []struct{ method, path, body string }{
			{"PUT", "", `{"kind":"shares","name":"Fund","currency":"EUR","price":1,"units":1}`},
			{"POST", "/moves", `{"moves":[` + purchase + `]}`},
			{"POST", "/moves", `{"moves":[]}`},
			{"POST", "/moves", `{"moves":[` + strings.Repeat(purchase+",", 500) + purchase + `]}`},
			{"PUT", "/moves/" + move, `{"move":{}}`},
			{"DELETE", "/moves/" + move, `{}`},
			{"PUT", "/count", `{"units":1,"day":"2027-03-03"}`},
			{"PUT", "/count", `{"clear":true}`},
			{"PUT", "/count", `{"clear":true,"units":1}`},
		} {
			theirs := s.do(t, c.method, path+c.path, who, c.body)
			madeUp := s.do(t, c.method, "/api/assets/no-such-thing"+c.path, who, c.body)
			wantProblem(t, theirs, http.StatusNotFound, model.ProblemNotFound)
			if theirs.Body.String() != madeUp.Body.String() || theirs.Code != madeUp.Code {
				t.Errorf("%s %s tells them apart: %q, %d %q", c.method, c.path, theirs.Body.String(), madeUp.Code, madeUp.Body.String())
			}
		}
	}
	check(sam)
	must(t, s.store.SetAssetViewers(t.Context(), s.alex, strings.TrimPrefix(path, "/api/assets/"), []int64{}))
	check(sam)
	wantProblem(t, s.do(t, "GET", path, sam, ""), http.StatusNotFound, model.ProblemNotFound)
}

func TestAPurchaseTooLargeToSumIsAProblemOfItsOwn(t *testing.T) {
	t.Parallel()
	s := assetSite(t)
	path, _ := boughtShares(t, s)
	huge := fmt.Sprintf(`{"moves":[{"kind":"buy","day":"2027-03-02","units":%d,"price":%[1]d}]}`, model.MaxFigure)
	wantProblem(t, s.do(t, "POST", path+"/moves", alex, huge), http.StatusBadRequest, model.ProblemTooLarge)
}
