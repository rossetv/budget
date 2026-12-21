package view

import (
	"errors"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// paidIn is money in by transfer from the named payer.
func paidIn(day model.Date, payer string, amount model.Cents) model.Entry {
	e := bought(day, "", amount)
	e.Kind, e.Credit, e.Card = model.EntryTransfer, true, model.Card{}
	e.Creditor, e.Debtor = model.Party{}, model.Party{Name: payer}
	e.Reference = "in-" + string(day) + "-" + payer
	return e
}

func (h *home) row(name string) model.Purchase {
	h.t.Helper()
	for _, p := range h.purchases(h.alex).Purchases {
		if p.Name == name {
			return p
		}
	}
	h.t.Fatalf("no row named %q", name)
	return model.Purchase{}
}

func (h *home) incomeCategory(name string) int64 {
	h.t.Helper()
	cats, err := h.store.Categories(h.t.Context())
	h.must(err)
	for _, c := range cats {
		if c.Name == name && c.Income {
			return c.ID
		}
	}
	h.t.Fatalf("no income category %q", name)
	return 0
}

func TestTheListHoldsEveryKindOfRowAndGivesFacesOnlyToPurchases(t *testing.T) {
	t.Parallel()
	h := withBankRows(t)
	kinds := map[model.Kind]model.Purchase{}
	var plain model.Purchase
	for _, p := range h.purchases(h.alex).Purchases {
		kinds[p.Kind] = p
		if p.Kind == model.KindPlain && p.As == model.FlowSpending {
			plain = p
		}
	}
	for _, k := range []model.Kind{model.KindCheck, model.KindMove} {
		p, ok := kinds[k]
		if !ok {
			t.Fatalf("no %q row in the list", k)
		}
		if p.By != 0 || !p.Excluded || p.ExcludedBy != model.ExcludedApp {
			t.Errorf("a %s row has by %d, excluded %v by %q", k, p.By, p.Excluded, p.ExcludedBy)
		}
		one, err := h.Purchase(t.Context(), h.alex, p.ID)
		h.must(err)
		if one.Purchases[0].Kind != k {
			t.Errorf("asked for by its id, a %s row comes as %q", k, one.Purchases[0].Kind)
		}
	}
	if plain.By == 0 || plain.Excluded {
		t.Errorf("a purchase has by %d, excluded %v", plain.By, plain.Excluded)
	}
}

func TestMoneyInHasNoFaceAndTakesItsCategoryFromTheIncomeList(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 10000, paidIn("2027-05-01", "Example Employer", 250000), paidIn("2027-05-02", "Aunt May", 5000))
	salary, groceries := h.incomeCategory("Salary"), model.CategoryGroceries
	pay := h.row("Example Employer")
	if pay.As != model.FlowIncome || pay.By != 0 || pay.Category != "" {
		t.Fatalf("money in: %+v", pay)
	}

	// Setting a payer's default pins the rows already there, so the default is read from a later row.
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	rule := model.Merchant{IncomeCategoryID: &salary}
	if name, id := s.categoryOf(model.Spending{As: model.FlowIncome}, rule); name != "Salary" || id != salary {
		t.Errorf("the payer's default: %q %d", name, id)
	}
	if _, id := s.categoryOf(model.Spending{As: model.FlowSpending}, rule); id != 0 {
		t.Errorf("a payer's default is not a shop's: %d", id)
	}

	gift := h.incomeCategory("Gifts")
	h.must(h.store.SetPurchaseCategory(t.Context(), pay.ID, gift))
	if p := h.row("Example Employer"); p.CategoryID != gift {
		t.Errorf("its own pick wins over the payer's: %+v", p)
	}

	// A pick left from the other list is not shown.
	if err := h.CategoryFits(t.Context(), h.alex, pay.ID, groceries); !errors.Is(err, model.ErrWrongList) {
		t.Errorf("a spending category for money in: %v", err)
	}
	if err := h.CategoryFits(t.Context(), h.alex, pay.ID, gift); err != nil {
		t.Errorf("an income category for money in: %v", err)
	}
	if err := h.CategoryFits(t.Context(), h.alex, pay.ID, 9999); !errors.Is(err, model.ErrNoCategory) {
		t.Errorf("a category that does not exist: %v", err)
	}
	if err := h.CategoryFits(t.Context(), h.alex, "nothing", gift); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("a row that does not exist: %v", err)
	}
}

func TestAPickFromTheOtherListShowsAsNone(t *testing.T) {
	t.Parallel()
	e := purchaseAt("2027-05-01", "Kestrel Market", "", 500)
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 10000, e)
	h.must(h.store.SetPurchaseCategory(t.Context(), h.row("Kestrel Market").ID, model.CategoryGroceries))
	// The category later moves to the other list: here, by reading the pick through a ledger whose category is income.
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	c := s.categories[model.CategoryGroceries]
	c.Income = true
	s.categories[c.ID] = c
	b := s.money.spending()[0]
	if name, id := s.categoryOf(b, model.Merchant{}); name != "" || id != 0 {
		t.Errorf("a spending row shows %q, %d for an income category", name, id)
	}
	in := b
	in.As = model.FlowIncome
	if name, _ := s.categoryOf(in, model.Merchant{}); name != "Groceries" {
		t.Errorf("an income row shows %q for an income category", name)
	}
	if _, id := s.categoryOf(model.Spending{As: model.FlowIncome}, model.Merchant{CategoryID: c.ID}); id != 0 {
		t.Errorf("a shop default is not a payer default: %d", id)
	}
}

func TestATopUpDefaultsToTheAllowanceCategory(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 10000, paidIn("2027-05-01", "Example Employer", 1000))
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	b := s.money.spending()[0]
	b.TopUp = true
	if name, _ := s.categoryOf(b, model.Merchant{}); name != "Budget allowance" {
		t.Errorf("a top-up shows %q", name)
	}
	pick := h.incomeCategory("Gifts")
	b.Category = &pick
	if name, _ := s.categoryOf(b, model.Merchant{}); name != "Gifts" {
		t.Errorf("a top-up with a pick shows %q", name)
	}
	b.Category = nil
	for _, c := range s.categoryList() {
		delete(s.categories, c.ID) // the allowance category is gone
	}
	if name, id := s.categoryOf(b, model.Merchant{}); name != "" || id != 0 {
		t.Errorf("with the allowance category removed: %q %d", name, id)
	}
}

func TestADayTotalCountsOnlySpendingThatIsNotLeftOut(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 10000,
		bought("2027-05-03", "1111", 300), bought("2027-05-03", "1111", 700), paidIn("2027-05-03", "Example Employer", 90000),
		bought("2027-05-04", "1111", 500))
	var day3, day4 []model.Purchase
	for _, p := range h.purchases(h.alex).Purchases {
		if p.Date == "2027-05-03" {
			day3 = append(day3, p)
		} else {
			day4 = append(day4, p)
		}
	}
	total := func(date model.Date) model.Cents {
		for _, d := range h.period(h.alex, 0).Period.Days {
			if d.Date == date {
				return d.Total
			}
		}
		t.Fatalf("no day %s", date)
		return 0
	}
	if got := total("2027-05-03"); got != 1000 {
		t.Errorf("the day with money in totals %d, want 1000", got)
	}
	i := slices.IndexFunc(day3, func(p model.Purchase) bool { return p.Amount == 700 })
	h.must(h.store.SetExcluded(t.Context(), day3[i].ID, true))
	if got := total("2027-05-03"); got != 300 {
		t.Errorf("with one purchase left out the day totals %d, want 300", got)
	}
	h.must(h.store.SetExcluded(t.Context(), day4[0].ID, true))
	if got := total("2027-05-04"); got != 0 {
		t.Errorf("a day of only excluded rows totals %d, want 0", got)
	}
}

func TestSpendingFiguresLeaveOutWhatIsExcludedAndMoneyIn(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 10000,
		bought("2027-05-03", "1111", 300), bought("2027-05-03", "1111", 700), paidIn("2027-05-03", "Example Employer", 90000))
	for _, p := range h.purchases(h.alex).Purchases {
		if p.Amount == 700 {
			h.must(h.store.SetExcluded(t.Context(), p.ID, true))
		}
	}
	ctx := t.Context()
	cats, err := h.CategorySummary(ctx, h.alex, "", "")
	h.must(err)
	if cats.Uncategorised.Count != 1 || cats.Uncategorised.Total != 300 {
		t.Errorf("categories count %+v", cats.Uncategorised)
	}
	merchants, err := h.MerchantSummary(ctx, h.alex, "", "")
	h.must(err)
	if len(merchants.Merchants) != 1 || merchants.Merchants[0].Total != 300 {
		t.Errorf("merchants %+v", merchants.Merchants)
	}
	totals, err := h.Totals(ctx, h.alex, ByMonth, Range{}, nil)
	h.must(err)
	if totals.Total != 300 || totals.Count != 1 {
		t.Errorf("totals %+v", totals.Slot)
	}

	// Find sees every row, and filters by kind and by exclusion.
	all, err := h.FindAll(ctx, h.alex, Filter{})
	h.must(err)
	yes, no := true, false
	left, err := h.FindAll(ctx, h.alex, Filter{Excluded: &yes})
	h.must(err)
	kept, err := h.FindAll(ctx, h.alex, Filter{Excluded: &no, As: model.FlowIncome})
	h.must(err)
	if all.Total != 3 || left.Total != 1 || left.Purchases[0].Amount != 700 || kept.Total != 1 || kept.Purchases[0].As != model.FlowIncome {
		t.Errorf("find: all %d, excluded %d, counted income %d", all.Total, left.Total, kept.Total)
	}
	plain := model.KindPlain
	if n, _ := h.FindAll(ctx, h.alex, Filter{Kind: &plain}); n.Total != 3 {
		t.Errorf("the plain kind finds %d", n.Total)
	}
	check := model.KindCheck
	if n, _ := h.FindAll(ctx, h.alex, Filter{Kind: &check}); n.Total != 0 {
		t.Errorf("the check kind finds %d", n.Total)
	}
}

func TestIncomeTotalsByCategoryAndPeriod(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 10000,
		paidIn("2027-05-03", "Example Employer", 250000), paidIn("2027-04-20", "Example Employer", 250000),
		paidIn("2027-05-02", "Aunt May", 5000), paidIn("2027-05-01", "Left Out", 7000), bought("2027-05-03", "1111", 300))
	salary := h.incomeCategory("Salary")
	h.must(h.store.SetExcluded(t.Context(), h.row("Left Out").ID, true))
	for _, p := range h.purchases(h.alex).Purchases {
		if p.Name == "Example Employer" {
			h.must(h.store.SetPurchaseCategory(t.Context(), p.ID, salary))
		}
	}

	got, err := h.IncomeTotals(t.Context(), h.alex, "", "")
	h.must(err)
	if got.Total != 505000 || got.Count != 3 {
		t.Errorf("income %+v", got.Slot)
	}
	var in model.Cents
	for _, c := range got.Categories {
		if c.ID == salary {
			in = c.Total
		}
		if !c.Income {
			t.Errorf("%q is not an income category", c.Name)
		}
	}
	if in != 500000 || got.Uncategorised.Total != 5000 {
		t.Errorf("salary %d, uncategorised %d", in, got.Uncategorised.Total)
	}
	if len(got.Periods) != 3 || got.Periods[0].Key >= got.Periods[1].Key || got.Periods[0].Total != 250000 || got.Periods[1].Total != 5000 || got.Periods[2].Total != 250000 {
		t.Errorf("periods %+v", got.Periods)
	}
}

func TestMoneyInDoesNotMakeAWayOfPayingAppear(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 10000, bought("2027-05-03", "1111", 300), paidIn("2027-05-03", "Example Employer", 1000))
	// Only the card has been used to pay: a transfer in is not a way of paying.
	profile, err := h.Profile(t.Context(), h.alex)
	h.must(err)
	for _, w := range profile.Ways {
		if w.Kind == model.WayTransfer && w.LastUsed != "" {
			t.Errorf("a transfer in made %+v", w)
		}
	}
}
