package model

import "testing"

func TestMerchantNamesMatchIgnoringCaseAndSpacing(t *testing.T) {
	t.Parallel()
	if a, b := MerchantKey("  Kestrel Market  Store "), MerchantKey("kestrel market store"); a != b {
		t.Errorf("%q and %q are one merchant", a, b)
	}
	if MerchantKey("Kestrel Market") == MerchantKey("Kestrel Market 2") {
		t.Error("different merchants share a key")
	}
}
