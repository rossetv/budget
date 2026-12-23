package model

import (
	"errors"
	"strings"
	"testing"
)

func TestWorthOfAHoldingIsExactAndRoundedHalfUp(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		units    Units
		price    Micros
		currency string
		want     Cents
	}{
		{"a million units at a thousand", 1_000_000e8, 1_000_000_000, "EUR", 100_000_000_000},
		{"a third of a unit", 33_333_333, 100_000_000, "EUR", 3333},
		{"half a cent goes up", 1e8, 5_000, "EUR", 1},
		{"under half a cent goes down", 1e8, 4_999, "EUR", 0},
		{"a currency with no decimals", 3e8, 500_000, "JPY", 2},
	} {
		if got, ok := ValueOf(c.units, c.price, CurrencyOf(c.currency)); !ok || got != c.want {
			t.Errorf("%s: got %d %v, want %d", c.name, got, ok, c.want)
		}
	}
	if _, ok := ValueOf(MaxFigure, MaxFigure, CurrencyOf("EUR")); ok {
		t.Error("a worth that does not fit was given")
	}
}

func TestAssetInputsAreChecked(t *testing.T) {
	t.Parallel()
	shares := AssetInput{Kind: AssetShares, Name: "Example Bond Fund", Currency: "EUR", Counted: 1, Price: 1}
	cash := AssetInput{Kind: AssetCash, Name: "Drawer", Currency: "USD"}
	for _, c := range []struct {
		field string
		in    AssetInput
		edit  func(*AssetInput)
	}{
		{"", shares, func(*AssetInput) {}},
		{"", cash, func(*AssetInput) {}},
		{"", shares, func(a *AssetInput) { a.Symbol, a.Price = "EXBF.AMS", 0 }},
		{"", cash, func(a *AssetInput) { a.Name = strings.Repeat("é", 60) }},
		{"name", cash, func(a *AssetInput) { a.Name = "  " }},
		{"name", cash, func(a *AssetInput) { a.Name = strings.Repeat("é", 61) }},
		{"kind", cash, func(a *AssetInput) { a.Kind = "gold" }},
		{"currency", cash, func(a *AssetInput) { a.Currency = "usd" }},
		{"amount", cash, func(a *AssetInput) { a.Amount = -1 }},
		{"units", shares, func(a *AssetInput) { a.Counted = 0 }},
		{"price", shares, func(a *AssetInput) { a.Price = 0 }},
		{"amount", cash, func(a *AssetInput) { a.Amount = MaxFigure + 1 }},
		{"units", shares, func(a *AssetInput) { a.Counted = MaxFigure + 1 }},
		{"price", shares, func(a *AssetInput) { a.Price = MaxFigure + 1 }},
		{"symbol", shares, func(a *AssetInput) { a.Symbol = strings.Repeat("X", 31) }},
	} {
		in := c.in
		c.edit(&in)
		_, err := CheckAsset(in)
		var f *FieldError
		got := ""
		if errors.As(err, &f) {
			got = f.Field
		}
		if got != c.field {
			t.Errorf("%+v: the field at fault is %q, want %q", in, got, c.field)
		}
	}
}

func TestAnAssetWithASymbolKeepsNoTypedPrice(t *testing.T) {
	t.Parallel()
	got, err := CheckAsset(AssetInput{Kind: AssetShares, Name: "x", Currency: "EUR", Counted: 1, Symbol: "EXBF.AMS", Price: 5, Amount: 7})
	if err != nil || got.Price != 0 || got.Amount != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestOnlyAHoldingWithMovesMayCountNoUnits(t *testing.T) {
	t.Parallel()
	in := AssetInput{Kind: AssetShares, Name: "x", Currency: "EUR", Price: 1, HasMoves: true}
	if _, err := CheckAsset(in); err != nil {
		t.Errorf("got %v", err)
	}
	in.Counted = -1
	if _, err := CheckAsset(in); err == nil {
		t.Error("a count below 0 was accepted")
	}
}
