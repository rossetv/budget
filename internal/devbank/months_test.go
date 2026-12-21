package devbank

import (
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

func names(l Ledger) map[string][]entry {
	out := map[string][]entry{}
	for _, e := range l.lines(0) {
		if n, ok := e["creditor"].(map[string]any)["name"].(string); ok {
			out[n] = append(out[n], e)
		}
	}
	return out
}

func TestQuietLeavesOnlyWhatComesFromThePocket(t *testing.T) {
	t.Parallel()
	moves := First().topUps()
	l := First().Quiet()
	for _, e := range l.accounts[0].entries {
		if !moves[reference(e)] {
			t.Fatalf("%s is not a top-up", reference(e))
		}
	}
	if len(l.accounts[0].entries) == 0 {
		t.Fatal("the top-ups are gone too")
	}
}

func TestMonthsHoldRegularPaymentsAndTwoBuyersAtOneShop(t *testing.T) {
	t.Parallel()
	at := time.Date(2027, time.May, 4, 12, 30, 0, 0, Zone)
	l := First().At(at).Quiet().WithMonths()
	by := names(l)
	for _, e := range l.lines(0) {
		if !timeOf(e).Before(at) {
			t.Fatalf("%s is dated after the ledger's moment", reference(e))
		}
	}
	if got := len(by["StreamBox"]); got < 6 {
		t.Errorf("StreamBox came %d times, want at least 6 months of it", got)
	}
	if last := by["StreamBox"][0]["transaction_amount"].(map[string]any)["amount"]; last != "13.99" {
		t.Errorf("the latest StreamBox payment is %v, want 13.99", last)
	}
	if got := by["Pocket Reads"][0]; model.DateOf(timeOf(got)) > "2027-03-01" {
		t.Errorf("the magazine was paid as late as %s, so it has not stopped", model.DateOf(timeOf(got)))
	}
	cards := map[string]bool{}
	for _, e := range by["Harbour Deli"] {
		cards[e["debtor_account_additional_identification"].([]map[string]any)[0]["identification"].(string)] = true
	}
	if len(cards) != 2 {
		t.Errorf("Harbour Deli was bought with %d cards, want 2", len(cards))
	}
	if dd := by["Linkup Mobile"][0]["bank_transaction_code"].(map[string]any)["code"].(string); !strings.Contains(dd, "DEBIT") {
		t.Errorf("the phone plan is %s, not a direct debit", dd)
	}
}

func TestLimitedSpendsOnTheLedgersOwnDay(t *testing.T) {
	t.Parallel()
	for _, at := range []time.Time{
		time.Date(2027, time.July, 6, 0, 20, 0, 0, Zone),
		time.Date(2027, time.July, 6, 0, 3, 0, 0, Zone),
	} {
		testLimitedOnDay(t, at)
	}
}

func testLimitedOnDay(t *testing.T, at time.Time) {
	t.Helper()
	l := First().At(at).Quiet().Limited()
	var eating model.Cents
	for _, e := range l.lines(0) {
		if e["credit_debit_indicator"] != "DBIT" || e["merchant_category_code"] == nil {
			continue
		}
		if e["transaction_date"] != "2027-07-06" {
			t.Fatalf("%s is on %v, not the ledger's day", reference(e), e["transaction_date"])
		}
		if e["merchant_category_code"] == "5812" {
			eating += signedAbs(e)
		}
	}
	if eating != 98_00 {
		t.Errorf("eating out came to %d, want 9800", eating)
	}
}

func signedAbs(e entry) model.Cents { return max(signed(e), -signed(e)) }
