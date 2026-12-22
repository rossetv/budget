package web

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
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
