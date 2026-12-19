package model

import "testing"

func TestABankCodeNamesABuiltInCategory(t *testing.T) {
	t.Parallel()
	for code, want := range map[string]int64{
		"5411": CategoryGroceries,
		"5462": CategoryGroceries,
		"5812": CategoryEatingOut,
		"5541": CategoryTransport,
		"4900": CategoryBills,
		"5912": CategoryHealth,
		"7991": CategoryHealth,
		"7832": CategoryEntertainment,
		"5942": CategoryShopping,
		"5712": CategoryHome,
		"6011": CategoryCash,
		"":     0,
		"12":   0,
		"9999": 0,
	} {
		if got := DefaultCategoryFor(code); got != want {
			t.Errorf("%q gives %d, want %d", code, got, want)
		}
	}
}

func TestMerchantNamesMatchIgnoringCaseAndSpacing(t *testing.T) {
	t.Parallel()
	if a, b := MerchantKey("  Kestrel Market  Store "), MerchantKey("kestrel market store"); a != b {
		t.Errorf("%q and %q are one merchant", a, b)
	}
	if MerchantKey("Kestrel Market") == MerchantKey("Kestrel Market 2") {
		t.Error("different merchants share a key")
	}
}
