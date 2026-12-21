package mcp

import (
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// transactionAnswer is what the tools say of one transaction.
type transactionAnswer struct {
	ID         string `json:"id"`
	Amount     money  `json:"amount"`
	Kind       string `json:"kind"`
	As         string `json:"as"`
	Excluded   bool   `json:"excluded"`
	ExcludedBy string `json:"excludedBy"`
	Refund     bool   `json:"refund"`
	Untrusted  struct {
		Shop string `json:"shop"`
	} `json:"untrusted"`
}

type transactionList struct {
	Total     any                 `json:"total"`
	Purchases []transactionAnswer `json:"purchases"`
}

func (l transactionList) named(name string) (transactionAnswer, bool) {
	for _, p := range l.Purchases {
		if p.Untrusted.Shop == name {
			return p, true
		}
	}
	return transactionAnswer{}, false
}

// mixed is a household with a refund, a check of nothing, a cancelled payment and a salary, beside the usual purchases.
func mixed(t *testing.T) *home {
	t.Helper()
	refund := shop(bought("2027-05-04", "1111", 500), "Corner Refund")
	refund.Credit, refund.Debtor.Name = true, "Corner Refund"
	check := shop(bought("2027-05-04", "1111", 0), "Card Check Shop")
	cancelled := shop(bought("2027-05-04", "1111", 700), "Cancelled Shop")
	cancelled.Status = model.StatusCancelled
	salary := bought("2027-05-03", "", 250000)
	salary.Kind, salary.Credit, salary.Card = model.EntryTransfer, true, model.Card{}
	salary.Creditor, salary.Debtor, salary.Reference = model.Party{}, model.Party{Name: "Example Employer"}, "in-salary"
	return newHome(t, refund, check, cancelled, salary)
}

func TestEveryKindOfTransactionIsListedWithItsKindAndWhatItCountsAs(t *testing.T) {
	t.Parallel()
	h := mixed(t)
	alex := h.claude("alex@example.com")
	var list transactionList
	call(t, alex, "list_purchases", map[string]any{"from": "2027-05-01"}, &list)

	for name, want := range map[string]transactionAnswer{
		"Harbour Bakery":   {Kind: "", As: "spending"},
		"Corner Refund":    {Kind: "", As: "refund", Refund: true},
		"Example Employer": {Kind: "", As: "income"},
		"Card Check Shop":  {Kind: "check", Excluded: true, ExcludedBy: "app"},
		"Cancelled Shop":   {Kind: "cancelled", Excluded: true, ExcludedBy: "app"},
	} {
		got, ok := list.named(name)
		if !ok {
			t.Errorf("%s is not listed", name)
			continue
		}
		if got.Kind != want.Kind || got.Excluded != want.Excluded || got.ExcludedBy != want.ExcludedBy || got.Refund != want.Refund ||
			(want.As != "" && got.As != want.As) {
			t.Errorf("%s: kind %q as %q excluded %v by %q refund %v", name, got.Kind, got.As, got.Excluded, got.ExcludedBy, got.Refund)
		}
	}
}

func TestListedTotalCountsOnlyWhatCountsAsSpending(t *testing.T) {
	t.Parallel()
	h := mixed(t)
	alex := h.claude("alex@example.com")
	var list struct {
		Total money `json:"total"`
	}
	call(t, alex, "list_purchases", map[string]any{"from": "2027-05-01", "to": "2027-05-04"}, &list)
	// 987.65 + 42.10 + 19.99 + 850.00 rent, less the 5.00 refund: not the salary, the check or the cancelled payment.
	if list.Total.Amount != "1894.74" {
		t.Errorf("total %s", list.Total.Amount)
	}
}

func TestSpendingTotalsLeaveOutAnExcludedPurchase(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")
	var before, after totals
	call(t, alex, "spending_totals", map[string]any{"group_by": "month", "from": "2027-05-01"}, &before)
	var found transactionList
	call(t, alex, "find_purchases", map[string]any{"text": "Harbour Bakery"}, &found)
	h.must(h.store.SetExcluded(t.Context(), found.Purchases[0].ID, true))
	call(t, alex, "spending_totals", map[string]any{"group_by": "month", "from": "2027-05-01"}, &after)
	if before.Count-after.Count != 1 || before.Total.Amount == after.Total.Amount {
		t.Errorf("counted %d then %d, totals %s then %s", before.Count, after.Count, before.Total.Amount, after.Total.Amount)
	}
	var excluded foundAnswerKinds
	call(t, alex, "find_purchases", map[string]any{"text": "Harbour Bakery", "excluded": true}, &excluded)
	if excluded.Total != 1 || excluded.Purchases[0].ExcludedBy != "person" {
		t.Errorf("excluded: %+v", excluded)
	}
}

type foundAnswerKinds struct {
	Total     int `json:"total"`
	Purchases []struct {
		Kind       string `json:"kind"`
		As         string `json:"as"`
		ExcludedBy string `json:"excludedBy"`
		Excluded   bool   `json:"excluded"`
		Untrusted  struct {
			Name string `json:"name"`
		} `json:"untrusted"`
	} `json:"purchases"`
}

func TestFindByKindAndByExclusion(t *testing.T) {
	t.Parallel()
	h := mixed(t)
	alex := h.claude("alex@example.com")

	var checks foundAnswerKinds
	call(t, alex, "find_purchases", map[string]any{"kind": "check"}, &checks)
	if checks.Total != 1 || checks.Purchases[0].Untrusted.Name != "Card Check Shop" {
		t.Errorf("checks: %+v", checks)
	}
	var plain foundAnswerKinds
	call(t, alex, "find_purchases", map[string]any{"kind": "plain", "excluded": false, "as": "income"}, &plain)
	if plain.Total != 1 || plain.Purchases[0].Untrusted.Name != "Example Employer" {
		t.Errorf("counted plain income: %+v", plain)
	}
	var left foundAnswerKinds
	call(t, alex, "find_purchases", map[string]any{"excluded": true}, &left)
	if left.Total != 2 {
		t.Errorf("%d left out, want the check and the cancelled payment", left.Total)
	}
	var refused refusal
	if _, failed := call(t, alex, "find_purchases", map[string]any{"kind": "bogus"}, &refused); !failed {
		t.Error("an unknown kind was not refused")
	}
	var listed transactionList
	call(t, alex, "list_purchases", map[string]any{"from": "2027-05-01", "kind": "cancelled"}, &listed)
	if len(listed.Purchases) != 1 || listed.Purchases[0].Untrusted.Shop != "Cancelled Shop" {
		t.Errorf("list by kind: %+v", listed.Purchases)
	}
}

func TestIncomeTotalsByCategoryAndByPeriod(t *testing.T) {
	t.Parallel()
	h := mixed(t)
	alex := h.claude("alex@example.com")
	var cats categories
	call(t, alex, "list_categories", map[string]any{"from": "2027-05-01"}, &cats)
	var salary int64
	for _, c := range cats.Categories {
		if c.Untrusted.Name == "Salary" {
			salary = c.ID
			if !c.Income {
				t.Error("Salary is not said to be on the income list")
			}
		}
	}
	var one transactionList
	call(t, alex, "find_purchases", map[string]any{"as": "income"}, &one)
	h.must(h.store.SetPurchaseCategory(t.Context(), one.Purchases[0].ID, salary))

	var got incomeAnswer
	said, failed := call(t, alex, "income_totals", map[string]any{"from": "2027-05-01"}, &got)
	if failed || got.Total.Amount != "2500.00" || got.Count != 1 || got.Uncategorised.Count != 0 {
		t.Fatalf("income %q: %+v", said, got)
	}
	var inSalary string
	for _, c := range got.Categories {
		if c.Untrusted.Name == "Salary" {
			inSalary = c.Total.Amount
		}
	}
	if inSalary != "2500.00" || len(got.Periods) != 1 || got.Periods[0].Total.Amount != "2500.00" {
		t.Errorf("salary %q, periods %+v", inSalary, got.Periods)
	}
}

func TestWhatIsNotCountedNamesExclusionAndSaysTopUpAlwaysCounts(t *testing.T) {
	t.Parallel()
	text := strings.Join(neverSpending, " ")
	for _, want := range []string{"Excluded transactions count in no total", "a person can exclude", "cannot be excluded", "income_totals"} {
		if !strings.Contains(strings.ToLower(text), strings.ToLower(want)) {
			t.Errorf("what_is_not_counted no longer says %q", want)
		}
	}
}
