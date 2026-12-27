package model

import "testing"

func TestOnlyAnAccountNumberHasAnEnding(t *testing.T) {
	t.Parallel()
	for id, want := range map[string]string{"20-00-00 12345678": "5678", "****1234": "1234", "3ad9b48e-d377": ""} {
		if got := (Account{OtherID: id}).Ending(); got != want {
			t.Errorf("%q ends %q, want %q", id, got, want)
		}
	}
}
