package view

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

// dayRates knows one rate to the euro for dollars and pounds, from one day.
type dayRates struct{ day model.Date }

func (dayRates) Wake() {}

func (r dayRates) Rate(_ context.Context, from, to string, day model.Date) (model.Rate, error) {
	perUnit := map[string]float64{"KZT": 1, "EUR": 500, "USD": 450, "GBP": 600}
	a, b := perUnit[from], perUnit[to]
	if from == to {
		return model.Rate{Value: 1, Day: day}, nil
	}
	if a == 0 || b == 0 {
		return model.Rate{}, model.ErrNoRate
	}
	return model.Rate{Value: a / b, Day: r.day}, nil
}

// shared makes the main account the household's budget.
func shared(h *home) {
	h.t.Helper()
	choice := model.CountChoice{Accounts: []string{"main"}, Confirmed: []string{"main"}}
	h.must(h.store.Count(h.t.Context(), choice, func(l model.Ledger) model.Kept { return rules.New(l, h.here()).Keep() }))
}

// typed is the ledger of shares that have only a count.
func typed(a model.Asset) model.ShareLedger {
	return model.ShareLedger{Counted: a.Counted, CountedOn: "2027-04-01"}
}

func holding(h *home, in model.AssetInput) {
	h.t.Helper()
	_, err := h.store.AddAsset(h.t.Context(), h.alex, in)
	h.must(err)
}

func TestAssetsAreWorthTheirAmountInThePersonsCurrency(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-04-20T12:00:00Z", 1000)
	shared(h)
	h.with(dayRates{day: "2027-04-10"})
	holding(h, model.AssetInput{Kind: model.AssetShares, Name: "Typed", Currency: "EUR", Counted: 3e8, Price: 10_000_000, SetOn: "2027-04-01"})
	holding(h, model.AssetInput{Kind: model.AssetCash, Name: "Dollars", Currency: "USD", Amount: 30000, SetOn: "2027-04-20"})
	holding(h, model.AssetInput{Kind: model.AssetCash, Name: "Francs", Currency: "CHF", Amount: 100, SetOn: "2027-04-20"})
	holding(h, model.AssetInput{Kind: model.AssetShares, Name: "Unpriced", Symbol: "EXBF.AMS", Currency: "EUR", Counted: 1e8, SetOn: "2027-04-20"})
	got, err := h.Assets(t.Context(), h.alex)
	h.must(err)
	// 30.00 typed, and 300.00 dollars at 450/500.
	if got.Total != 3000+27000 || got.Currency.Code != "EUR" {
		t.Errorf("the total is %d %s", got.Total, got.Currency.Code)
	}
	if want := []model.LeftOut{{ID: got.Assets[2].ID, Name: "Francs", Why: "no-rate"}, {ID: got.Assets[3].ID, Name: "Unpriced", Why: "no-price"}}; !reflect.DeepEqual(got.LeftOut, want) {
		t.Errorf("left out %+v", got.LeftOut)
	}
	typed, dollars, unpriced := got.Assets[0], got.Assets[1], got.Assets[3]
	if !typed.Typed || typed.PriceDay != "2027-04-01" || typed.RateDay != "" {
		t.Errorf("the typed price shows %+v", typed)
	}
	if dollars.RateDay != "2027-04-10" {
		t.Errorf("an old rate shows its day as %q", dollars.RateDay)
	}
	if unpriced.Price != nil || unpriced.Worth != nil {
		t.Errorf("a missing price is shown as %+v", unpriced)
	}
}

func TestAnAssetsPriceMustBeInItsCurrencyAndShowsItsAge(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-04-20T12:00:00Z", 1000)
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	quoted := func(currency, listedIn string, day model.Date) model.AssetRow {
		a := model.Asset{AssetInput: model.AssetInput{Kind: model.AssetShares, Symbol: "EXBF.AMS", Currency: currency, Counted: 1e8},
			Quote: &model.PriceRow{Listing: model.Listing{Currency: listedIn}, Price: 2_000_000, Day: day}}
		row, err := s.assetRow(t.Context(), a, typed(a), model.CurrencyOf(currency))
		h.must(err)
		return row
	}
	if got := quoted("EUR", "USD", "2027-04-19"); got.Price != nil || got.Worth != nil || *got.Why != "no-price" {
		t.Errorf("a price in dollars is used for a holding in euros: %+v", got)
	}
	if got := quoted("GBP", "GBX", "2027-04-15"); got.Worth == nil || *got.Worth != 200 || got.Old {
		t.Errorf("a price of pence five days old gives %+v", got)
	}
	if got := quoted("EUR", "EUR", "2027-04-14"); !got.Old || got.PriceDay != "2027-04-14" {
		t.Errorf("a price six days old gives %+v", got)
	}
}

func TestAssetWorthFollowsTheCurrencyThePersonChose(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-04-20T12:00:00Z", 1000)
	shared(h)
	h.with(dayRates{day: "2027-04-20"})
	chosen := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Currency: &chosen}))
	holding(h, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "EUR", Amount: 250, SetOn: "2027-04-20"})
	got, err := h.Assets(t.Context(), h.alex)
	h.must(err)
	// 2.50 euros at 500 are 1250 tenge, which are shown with no decimals.
	if got.Total != 1250 || got.Currency != (model.Currency{Code: "KZT"}) {
		t.Errorf("got %d %+v", got.Total, got.Currency)
	}
}

func TestAssetWorthWithoutASharedBudgetIsInTheOneCurrencyHeld(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T12:00:00Z")
	holding(h, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "USD", Amount: 100, SetOn: "2027-04-20"})
	got, err := h.Assets(t.Context(), h.alex)
	h.must(err)
	if got.Total != 100 || got.Currency.Code != "USD" {
		t.Errorf("one currency: %d %+v", got.Total, got.Currency)
	}
	holding(h, model.AssetInput{Kind: model.AssetCash, Name: "Coins", Currency: "GBP", Amount: 100, SetOn: "2027-04-20"})
	got, err = h.Assets(t.Context(), h.alex)
	h.must(err)
	if got.Total != 0 || len(got.LeftOut) != 2 || got.LeftOut[0].Why != "currencies" {
		t.Errorf("two currencies: %d %+v", got.Total, got.LeftOut)
	}
}

func TestAnAssetNeedsACurrencyWithARateAndIsSetToday(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T23:30:00Z")
	h.View = New(h.store, func() time.Time { return h.now }, WithFX(dayRates{day: "2027-04-20"}))
	cash := model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "USD"}
	got, err := h.CheckAsset(t.Context(), h.alex, cash)
	h.must(err)
	// The household is in Dublin, where it is already the 21st.
	if got.SetOn != "2027-04-21" {
		t.Errorf("set on %s", got.SetOn)
	}
	cash.Currency = "XXX"
	var f *model.FieldError
	if _, err := h.CheckAsset(t.Context(), h.alex, cash); !errors.As(err, &f) || f.Field != "currency" {
		t.Errorf("a currency with no rate gives %v", err)
	}
}

func TestAWorthOrSumTooLargeForThePageIsLeftOutAndNamed(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T12:00:00Z")
	h.with(dayRates{day: "2027-04-20"})
	euros := "EUR"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Currency: &euros}))
	cash := func(name, currency string, amount model.Cents) {
		holding(h, model.AssetInput{Kind: model.AssetCash, Name: name, Currency: currency, Amount: amount, SetOn: "2027-04-20"})
	}
	cash("Most", "EUR", model.MaxFigure)
	cash("One more", "EUR", 1)
	// 600 to the pound against 500 to the euro.
	cash("Converted", "GBP", model.MaxFigure)
	holding(h, model.AssetInput{Kind: model.AssetShares, Name: "Huge", Currency: "EUR", Counted: model.MaxFigure, Price: model.MaxFigure, SetOn: "2027-04-20"})
	// Ten million a unit: more than the page holds exactly, and less than a whole number does.
	holding(h, model.AssetInput{Kind: model.AssetShares, Name: "Large", Currency: "EUR", Counted: model.MaxFigure, Price: 1e13, SetOn: "2027-04-20"})
	got, err := h.Assets(t.Context(), h.alex)
	h.must(err)
	id := func(i int) string { return got.Assets[i].ID }
	want := []model.LeftOut{{ID: id(1), Name: "One more", Why: "too-large"}, {ID: id(2), Name: "Converted", Why: "too-large"}, {ID: id(3), Name: "Huge", Why: "too-large"}, {ID: id(4), Name: "Large", Why: "too-large"}}
	if got.Total != model.MaxFigure || !reflect.DeepEqual(got.LeftOut, want) {
		t.Errorf("the total is %d, left out %+v", got.Total, got.LeftOut)
	}
	if one, conv, large := got.Assets[1], got.Assets[2], got.Assets[4]; one.Worth == nil || conv.Worth != nil || large.Worth != nil {
		t.Errorf("only a worth that does not fit is withheld: %v, %v, %v", one.Worth, conv.Worth, large.Worth)
	}
}

func TestASymbolWithNoPriceYetIsNeverWorthNothing(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T12:00:00Z")
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	// The row is there as soon as the symbol is asked for, price or none.
	a := model.Asset{AssetInput: model.AssetInput{Kind: model.AssetShares, Symbol: "EXBF.AMS", Currency: "EUR", Counted: 1e8},
		Quote: &model.PriceRow{Listing: model.Listing{Currency: "EUR"}}}
	row, err := s.assetRow(t.Context(), a, typed(a), model.CurrencyOf("EUR"))
	h.must(err)
	if row.Price != nil || row.Worth != nil || row.Why == nil || *row.Why != "no-price" {
		t.Errorf("got %+v", row)
	}
}

func TestOnlyTheOwnerOfAnAssetIsToldWhoSeesIt(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T12:00:00Z")
	id, err := h.store.AddAsset(t.Context(), h.alex, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "EUR", SetOn: "2027-04-20"})
	h.must(err)
	h.must(h.store.SetAssetViewers(t.Context(), h.alex, id, []int64{h.sam.ID}))
	mine, err := h.Assets(t.Context(), h.alex)
	h.must(err)
	theirs, err := h.Assets(t.Context(), h.sam)
	h.must(err)
	if a := mine.Assets[0]; !a.Mine || !reflect.DeepEqual(a.Viewers, []int64{h.sam.ID}) {
		t.Errorf("the owner gets %+v", a)
	}
	if a := theirs.Assets[0]; a.Mine || a.Viewers != nil || a.Owner != h.alex.ID {
		t.Errorf("a viewer gets %+v", a)
	}
}

func TestAssetWorthWithoutASharedBudgetIsInTheChosenCurrency(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T12:00:00Z")
	h.with(dayRates{day: "2027-04-20"})
	chosen := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Currency: &chosen}))
	holding(h, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "EUR", Amount: 250, SetOn: "2027-04-20"})
	got, err := h.Assets(t.Context(), h.alex)
	h.must(err)
	if got.Total != 1250 || got.Currency != (model.Currency{Code: "KZT"}) {
		t.Errorf("got %d %+v", got.Total, got.Currency)
	}
}
