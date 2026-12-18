package model

import "testing"

func TestTengeIsShownWithoutDecimalsAndOthersAsTheyAre(t *testing.T) {
	if got := Shown("KZT"); got.Decimals != 0 {
		t.Errorf("tenge has %d decimals as shown", got.Decimals)
	}
	for _, code := range []string{"EUR", "USD", "GBP", "JPY"} {
		if Shown(code) != CurrencyOf(code) {
			t.Errorf("%s is shown differently from how the bank has it", code)
		}
	}
	if CurrencyOf("KZT").Decimals != 2 {
		t.Error("the bank's tenge has two decimals")
	}
}
