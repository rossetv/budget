package store

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func typed(name string) model.AssetInput {
	return model.AssetInput{Kind: model.AssetShares, Name: name, Currency: "EUR", Counted: 2e8, Price: 10_000_000, SetOn: "2027-02-01"}
}

func assets(t *testing.T, s *Store, p model.Person) []model.Asset {
	t.Helper()
	return get[[]model.Asset](t)(s.Assets(t.Context(), p))
}

func TestAnAssetIsItsOwnersAndTheirViewersOnly(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	jamie := add(t, s, "Jamie", "3333")
	id := get[string](t)(s.AddAsset(t.Context(), sam, typed("Fund")))
	if got := assets(t, s, alex); len(got) != 0 {
		t.Fatalf("the admin sees %+v", got)
	}
	must(t, s.SetAssetViewers(t.Context(), sam, id, []int64{jamie.ID, alex.ID, jamie.ID}))
	if got := assets(t, s, sam)[0].Viewers; !reflect.DeepEqual(got, []int64{alex.ID, jamie.ID}) {
		t.Errorf("the owner is told %v", got)
	}
	if got := assets(t, s, jamie); len(got) != 1 || got[0].Viewers != nil || got[0].Owner != sam.ID {
		t.Errorf("a viewer gets %+v", got)
	}
	// A viewer may not change anything, and is answered as for an id that does not exist.
	for _, id := range []string{id, "made-up"} {
		wantErr(t, s.ChangeAsset(t.Context(), jamie, id, typed("Mine")), model.ErrNotFound)
		wantErr(t, s.RemoveAsset(t.Context(), jamie, id), model.ErrNotFound)
		wantErr(t, s.SetAssetViewers(t.Context(), jamie, id, nil), model.ErrNotFound)
	}
	wantErr(t, s.SetAssetViewers(t.Context(), sam, id, []int64{sam.ID}), model.ErrNotFound)
	wantErr(t, s.SetAssetViewers(t.Context(), sam, id, []int64{9999}), model.ErrNotFound)
	if got := assets(t, s, sam)[0]; got.Name != "Fund" || len(got.Viewers) != 2 {
		t.Errorf("a refused call changed the asset: %+v", got)
	}
	must(t, s.RemoveAsset(t.Context(), sam, id))
	if got := assets(t, s, jamie); len(got) != 0 {
		t.Errorf("a removed asset is still seen: %+v", got)
	}
}

func TestAnAssetsDayMovesOnlyWithWhatItIsWorth(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	id := get[string](t)(s.AddAsset(t.Context(), alex, typed("Fund")))
	change := func(edit func(*model.AssetInput)) model.Date {
		t.Helper()
		a := assets(t, s, alex)[0].AssetInput
		edit(&a)
		a.SetOn = "2027-03-01"
		must(t, s.ChangeAsset(t.Context(), alex, id, a))
		return assets(t, s, alex)[0].SetOn
	}
	if got := change(func(a *model.AssetInput) { a.Counted = 5e8 }); got != "2027-02-01" {
		t.Errorf("changing the number of units moved the day to %s", got)
	}
	if got := change(func(a *model.AssetInput) { a.Name = "Renamed" }); got != "2027-02-01" {
		t.Errorf("renaming moved the day to %s", got)
	}
	if got := change(func(a *model.AssetInput) { a.Price = 11_000_000 }); got != "2027-03-01" {
		t.Errorf("a new price kept the day %s", got)
	}
	cash := get[string](t)(s.AddAsset(t.Context(), alex, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "USD", SetOn: "2027-02-01"}))
	must(t, s.ChangeAsset(t.Context(), alex, cash, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "USD", Amount: 100, SetOn: "2027-03-01"}))
	if got := assets(t, s, alex)[1]; got.SetOn != "2027-03-01" || got.Amount != 100 {
		t.Errorf("a new amount gives %+v", got)
	}
}

func TestAPriceAskedBeforeTheAssetWasMadeIsNotGiven(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	asked := func(symbol string, at time.Time) {
		t.Helper()
		_, err := s.db.ExecContext(t.Context(), `INSERT OR REPLACE INTO prices (symbol, listed_in, price, day, asked_at, answered_at)
			VALUES (?, 'GBX', 5000000, '2027-02-01', ?, ?)`, symbol, toMicros(at), toMicros(at))
		must(t, err)
	}
	asked("EXBF.AMS", time.Now().Add(-time.Hour))
	a := model.AssetInput{Kind: model.AssetShares, Name: "Fund", Symbol: "EXBF.AMS", Currency: "GBP", Counted: 1e8, SetOn: "2027-02-01"}
	id := get[string](t)(s.AddAsset(t.Context(), alex, a))
	if got := assets(t, s, alex)[0].Quote; got != nil {
		t.Fatalf("a price from before the asset is given: %+v", got)
	}
	asked("EXBF.AMS", time.Now().Add(time.Second))
	if got := assets(t, s, alex)[0].Quote; got == nil || got.Price != 5000000 || got.Currency != "GBX" || got.Day != "2027-02-01" {
		t.Fatalf("got the price %+v", got)
	}
	// Changing to a symbol asked before now shows nothing, as for a new asset.
	asked("EXEM.DEX", time.Now().Add(-time.Second))
	a.Symbol = "EXEM.DEX"
	must(t, s.ChangeAsset(t.Context(), alex, id, a))
	if got := assets(t, s, alex)[0].Quote; got != nil {
		t.Errorf("a new symbol shows a price asked before: %+v", got)
	}
}

func TestAPriceAnsweredBeforeTheAssetWasMadeIsNotGivenAfterAFailedAsk(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	// The price is one somebody else's holding brought; the ask since this one was made failed.
	_, err := s.db.ExecContext(t.Context(), `INSERT INTO prices (symbol, listed_in, price, day, asked_at, answered_at)
		VALUES ('EXBF.AMS', 'EUR', 5000000, '2027-02-01', ?, ?)`, toMicros(time.Now().Add(time.Hour)), toMicros(time.Now().Add(-time.Hour)))
	must(t, err)
	get[string](t)(s.AddAsset(t.Context(), alex, model.AssetInput{Kind: model.AssetShares, Name: "Fund", Symbol: "EXBF.AMS", Currency: "EUR", Counted: 1e8}))
	if got := assets(t, s, alex)[0].Quote; got != nil {
		t.Errorf("a price from before the asset is given: %+v", got)
	}
}

func TestAViewerOfAnAssetCanBeUnticked(t *testing.T) {
	t.Parallel()
	s, alex, sam := household(t)
	id := get[string](t)(s.AddAsset(t.Context(), alex, typed("Fund")))
	must(t, s.SetAssetViewers(t.Context(), alex, id, []int64{sam.ID}))
	must(t, s.SetAssetViewers(t.Context(), alex, id, nil))
	if got := assets(t, s, sam); len(got) != 0 {
		t.Errorf("Sam still sees %+v", got)
	}
}

func TestANewCurrencyOrSymbolMovesAnAssetsDay(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	held := model.AssetInput{Kind: model.AssetShares, Name: "Fund", Symbol: "EXBF.AMS", Currency: "EUR", Counted: 1e8, SetOn: "2027-02-01"}
	for name, edit := range map[string]func(*model.AssetInput){
		"currency": func(a *model.AssetInput) { a.Currency = "USD" },
		"symbol":   func(a *model.AssetInput) { a.Symbol = "EXEM.DEX" },
	} {
		id := get[string](t)(s.AddAsset(t.Context(), alex, held))
		a := held
		edit(&a)
		a.SetOn = "2027-03-01"
		must(t, s.ChangeAsset(t.Context(), alex, id, a))
		for _, got := range assets(t, s, alex) {
			if got.ID == id && got.SetOn != "2027-03-01" {
				t.Errorf("a new %s kept the day %s", name, got.SetOn)
			}
		}
	}
}

func TestAnotherSymbolOrCurrencyDropsTheFirstPriceAndIsLookedUpAnew(t *testing.T) {
	t.Parallel()
	s, alex, _ := household(t)
	held := model.AssetInput{Kind: model.AssetShares, Name: "Fund", Symbol: "EXBF.AMS", Currency: "EUR", Counted: 1e8, SetOn: "2027-02-01"}
	id := get[string](t)(s.AddAsset(t.Context(), alex, held))
	price := model.PriceRow{Listing: model.Listing{Currency: "EUR"}, Price: 5_000_000, Day: "2027-02-01"}
	waiting := func() []model.FirstLook {
		t.Helper()
		return get[[]model.FirstLook](t)(s.FirstLooks(t.Context(), time.Now().Add(-time.Hour)))
	}
	for name, edit := range map[string]func(*model.AssetInput){
		"currency": func(a *model.AssetInput) { a.Currency = "USD" },
		"symbol":   func(a *model.AssetInput) { a.Symbol = "EXEM.DEX" },
	} {
		must(t, s.ChangeAsset(t.Context(), alex, id, held))
		look := waiting()[0]
		must(t, s.SaveFirst(t.Context(), look, price))
		more := held
		more.Counted = 2e8
		must(t, s.ChangeAsset(t.Context(), alex, id, more))
		if got := assets(t, s, alex)[0].Quote; got == nil || got.Price != 5_000_000 || len(waiting()) != 0 {
			t.Fatalf("%s: with more units the price is %+v", name, got)
		}
		edit(&more)
		must(t, s.ChangeAsset(t.Context(), alex, id, more))
		// The answer of a look that began before the change.
		must(t, s.SaveFirst(t.Context(), look, price))
		if got := assets(t, s, alex)[0].Quote; got != nil || len(waiting()) != 1 {
			t.Errorf("a new %s shows %+v, and %d wait", name, got, len(waiting()))
		}
	}
}

func TestAHoldingKeepsItsFirstPriceUntilTheSharedOneIsAsLate(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	holdPriced(t, s, "older", "EXWE.DEX", noon.Add(-time.Hour))
	holdPriced(t, s, "added", "EXWE.DEX", noon.Add(time.Hour))
	alex := model.Person{ID: 1}
	listing := model.Listing{Symbol: "EXWE.DEX", Currency: "EUR"}
	look := get[[]model.FirstLook](t)(s.FirstLooks(t.Context(), noon))[0]
	must(t, s.SaveFirst(t.Context(), look, model.PriceRow{Listing: listing, Price: 9, Day: "2026-03-09"}))
	shown := func() (out []model.Micros) {
		t.Helper()
		for _, a := range assets(t, s, alex) {
			out = append(out, a.Quote.Price)
		}
		return out
	}
	// A round that answers after the holding was made, with a close older than its own.
	for _, round := range []struct {
		day   model.Date
		price model.Micros
		want  []model.Micros
	}{
		{"2026-03-08", 8, []model.Micros{8, 9}},
		{"2026-03-09", 10, []model.Micros{10, 10}},
	} {
		must(t, s.SavePrice(t.Context(), model.PriceRow{
			Listing: listing, Price: round.price, Day: round.day, AnsweredAt: noon.Add(2 * time.Hour),
		}))
		if got := shown(); !slices.Equal(got, round.want) {
			t.Errorf("with the shared close of %s, shows %v", round.day, got)
		}
	}
}
