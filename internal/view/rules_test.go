package view

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func shop(day model.Date, card, name string, amount model.Cents) model.Entry {
	e := bought(day, card, amount)
	e.Creditor.Name = name
	e.Reference += "-" + name
	return e
}

func (h *home) id(name string) string {
	h.t.Helper()
	return h.row(name).ID
}

func (h *home) category(name string) int64 {
	h.t.Helper()
	return h.row(name).CategoryID
}

func eatOut(contains string, past bool) model.RuleDraft {
	return model.RuleDraft{Contains: contains, Band: model.BandAny, Category: model.CategoryEatingOut, Past: past}
}

// cafes is five cafe purchases and a grocer: Harbour and Pier have no category of their own, Pier's merchant
// being remembered as Shopping from now on; Dock was picked by hand; the two Quay ones came from an earlier rule.
func cafes(t *testing.T) *home {
	t.Helper()
	h, _ := oneAccount(t, tuesday, 100000,
		shop("2027-05-03", "1111", "Harbour Cafe", 500),
		shop("2027-05-03", "1111", "Pier Cafe", 600),
		shop("2027-05-02", "1111", "Dock Cafe", 700),
		shop("2027-05-02", "1111", "Quay Cafe", 800),
		shop("2027-05-01", "1111", "Quay Cafe", 900),
		shop("2027-05-01", "1111", "Kestrel Market", 1000),
	)
	h.must(h.store.SetMerchantCategory(t.Context(), "Pier Cafe", ptr(model.CategoryShopping)))
	h.must(h.store.SetPurchaseCategory(t.Context(), h.id("Dock Cafe"), model.CategoryShopping))
	if _, _, err := h.CreateRule(t.Context(), h.alex, eatOut("quay", true)); err != nil {
		t.Fatal(err)
	}
	return h
}

func ptr[T any](v T) *T { return &v }

func TestAPreviewCountsWhatChangesWhatStaysAndWhatIsKept(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	pre, err := h.PreviewRule(t.Context(), h.alex, eatOut("cafe", true))
	h.must(err)
	if pre.Matches != 5 || len(pre.Changes) != 2 || pre.Same != 0 || pre.Kept != 3 {
		t.Fatalf("preview %+v", pre)
	}
	from := map[string]int64{}
	for _, c := range pre.Changes {
		from[c.Purchase.Name] = c.From
	}
	if len(from) != 2 || from["Harbour Cafe"] != 0 || from["Pier Cafe"] != 0 {
		t.Errorf("changes %v", from)
	}
	if h.category("Dock Cafe") != model.CategoryShopping {
		t.Errorf("a preview wrote something")
	}
}

func TestACreatedRuleCategorisesThePastAndNeverAHandPickOrAnEarlierRule(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	rule, pre, err := h.CreateRule(t.Context(), h.alex, eatOut("cafe", true))
	h.must(err)
	if rule.ID == 0 || rule.Key != "cafe" || len(pre.Changes) != 2 || pre.Kept != 3 {
		t.Fatalf("rule %+v preview %+v", rule, pre)
	}
	want := map[string]int64{"Harbour Cafe": model.CategoryEatingOut, "Pier Cafe": model.CategoryEatingOut,
		"Dock Cafe": model.CategoryShopping, "Kestrel Market": 0}
	for name, c := range want {
		if got := h.category(name); got != c {
			t.Errorf("%s is in category %d, want %d", name, got, c)
		}
	}
	// Fewer letters take the same shops without being the rule just made.
	again, err := h.PreviewRule(t.Context(), h.alex, eatOut("afe", true))
	h.must(err)
	if len(again.Changes) != 0 || again.Same != 0 || again.Kept != 5 {
		t.Errorf("a second preview, where the rule just made comes first, %+v", again)
	}
}

func TestARuleWithoutPastLeavesThePastAlone(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	_, pre, err := h.CreateRule(t.Context(), h.alex, eatOut("cafe", false))
	h.must(err)
	if len(pre.Changes) != 2 || h.category("Harbour Cafe") != 0 {
		t.Errorf("preview %+v, Harbour in %d", pre, h.category("Harbour Cafe"))
	}
}

func TestANewPurchaseTakesTheFirstRuleOverItsRememberedMerchant(t *testing.T) {
	t.Parallel()
	h, conn := oneAccount(t, tuesday, 100000, shop("2027-05-01", "1111", "Kestrel Market", 1000))
	h.must(h.store.SetMerchantCategory(t.Context(), "Station Cafe", ptr(model.CategoryShopping)))
	_, _, err := h.CreateRule(t.Context(), h.alex, model.RuleDraft{Contains: "cafe", Band: model.BandOver, Amount: ptr(model.Cents(300)), Category: model.CategoryEatingOut})
	h.must(err)

	read := model.Read{Connection: conn, At: h.now, Accounts: []model.AccountRead{counted("main", 100000,
		shop("2027-05-01", "1111", "Kestrel Market", 1000), shop("2027-05-03", "1111", "Station Cafe", 450),
		shop("2027-05-03", "1111", "Station Cafe", 200), shop("2027-05-03", "1111", "Plain Shop", 450))}}
	l, err := h.store.Ledger(t.Context())
	h.must(err)
	read.Accounts[0].Ticks = l.Accounts[0].Ticks
	fresh, err := h.store.SaveRead(t.Context(), read)
	h.must(err)
	if len(fresh) != 3 {
		t.Fatalf("new entries %v", fresh)
	}
	h.must(h.CategoriseNew(t.Context(), fresh))
	got := map[model.Cents]int64{}
	for _, p := range h.purchases(h.alex).Purchases {
		got[p.Amount+model.Cents(len(p.Name))*100000] = p.CategoryID
	}
	if got[450+12*100000] != model.CategoryEatingOut || got[200+12*100000] != model.CategoryShopping || got[450+10*100000] != 0 {
		t.Errorf("categories %v", got)
	}
}

func TestAHandPickIsKeptWhenANewPurchaseIsNamed(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	_, _, err := h.CreateRule(t.Context(), h.alex, eatOut("market", false))
	h.must(err)
	h.must(h.store.SetPurchaseCategory(t.Context(), h.id("Kestrel Market"), model.CategoryGroceries))
	ledger, err := h.store.Ledger(t.Context())
	h.must(err)
	var keys []model.EntryKey
	for _, e := range ledger.Entries {
		keys = append(keys, model.EntryKey{Account: e.Account, Key: e.Key})
	}
	h.must(h.CategoriseNew(t.Context(), keys))
	if h.category("Kestrel Market") != model.CategoryGroceries {
		t.Errorf("a hand pick changed to %d", h.category("Kestrel Market"))
	}
}

func TestAMemberSeesOnlyWhatTheirLookBackReaches(t *testing.T) {
	t.Parallel()
	h := searched(t)
	draft := model.RuleDraft{Contains: "ltd", Band: model.BandAny, Category: model.CategoryShopping}
	all, err := h.PreviewRule(t.Context(), h.alex, draft)
	h.must(err)
	mine, err := h.PreviewRule(t.Context(), h.sam, draft)
	h.must(err)
	if all.Matches != 2 || mine.Matches != 1 {
		t.Errorf("alex %d, sam %d", all.Matches, mine.Matches)
	}
	if _, _, err := h.CreateRule(t.Context(), h.sam, model.RuleDraft{Contains: "ltd", Band: model.BandAny, Category: model.CategoryShopping, Past: true}); err != nil {
		t.Fatal(err)
	}
	for _, p := range h.purchases(h.alex).Purchases {
		if p.Merchant == "Ancient Ltd" && p.CategoryID != 0 {
			t.Errorf("a purchase beyond the look-back was categorised")
		}
	}
}

func TestMovesMoneyInAndLeftOutPurchasesAreNeverMatched(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, paidIn("2027-05-01", "Cafe Employer", 5000), shop("2027-05-02", "1111", "Left Cafe", 400), shop("2027-05-02", "1111", "Own Cafe", 300))
	h.must(h.store.SetExcluded(t.Context(), h.id("Left Cafe"), true))
	pre, err := h.PreviewRule(t.Context(), h.alex, eatOut("cafe", true))
	h.must(err)
	if pre.Matches != 1 || pre.Changes[0].Purchase.Name != "Own Cafe" {
		t.Errorf("preview %+v", pre)
	}

	b := withBankRows(t)
	var move model.Purchase
	for _, p := range b.purchases(b.alex).Purchases {
		if p.Kind == model.KindMove {
			move = p
		}
	}
	pre, err = b.PreviewRule(t.Context(), b.alex, model.RuleDraft{Contains: move.Name, Band: model.BandAny, Category: model.CategoryShopping})
	b.must(err)
	for _, c := range pre.Changes {
		if c.Purchase.ID == move.ID {
			t.Errorf("a move was matched")
		}
	}
}

func TestBadDraftsAreRefusedWithTheFieldAtFault(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	income := h.incomeCategory("Salary")
	for field, d := range map[string]model.RuleDraft{
		"contains": {Contains: "   ", Band: model.BandAny, Category: model.CategoryShopping},
		"band":     {Contains: "x", Band: "near", Category: model.CategoryShopping},
		"amount":   {Contains: "x", Band: model.BandUnder, Category: model.CategoryShopping},
		"category": {Contains: "x", Band: model.BandAny, Category: income},
	} {
		for name, call := range map[string]func() error{
			"preview": func() error { _, err := h.PreviewRule(t.Context(), h.alex, d); return err },
			"create":  func() error { _, _, err := h.CreateRule(t.Context(), h.alex, d); return err },
		} {
			var f *model.FieldError
			if err := call(); !errors.As(err, &f) || f.Field != field {
				t.Errorf("%s of a bad %s gives %v", name, field, err)
			}
		}
	}
	for name, d := range map[string]model.RuleDraft{
		"any with amount": {Contains: "x", Band: model.BandAny, Amount: ptr(model.Cents(5)), Category: model.CategoryShopping},
		"zero amount":     {Contains: "x", Band: model.BandOver, Amount: ptr(model.Cents(0)), Category: model.CategoryShopping},
		"no category":     {Contains: "x", Band: model.BandAny, Category: 9999},
	} {
		var f *model.FieldError
		if _, err := h.PreviewRule(t.Context(), h.alex, d); !errors.As(err, &f) {
			t.Errorf("%s gives %v", name, err)
		}
	}
	page, err := h.Rules(t.Context(), h.sam)
	h.must(err)
	if len(page.Rules) != 1 || page.Rules[0].Contains != "quay" || page.Currency.Code != "EUR" {
		t.Errorf("rules %+v", page)
	}
}

func TestAPreviewListsWhatItLeavesAsItIsAndWhy(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	pre, err := h.PreviewRule(t.Context(), h.alex, eatOut("cafe", true))
	h.must(err)
	why := map[string]string{}
	for _, s := range pre.Stays {
		why[s.Purchase.Name+string(s.Purchase.Date)] = s.Why
	}
	if len(pre.Stays) != pre.Same+pre.Kept || len(pre.Stays) != 3 {
		t.Fatalf("stays %+v", pre.Stays)
	}
	if why["Dock Cafe2027-05-02"] != model.StayHand || why["Quay Cafe2027-05-02"] != model.StayRule || why["Quay Cafe2027-05-01"] != model.StayRule {
		t.Errorf("why %v", why)
	}
	rule := model.CategoryRule{Position: 1, Key: "cafe", Band: model.BandAny, Category: model.CategoryEatingOut}
	cands := []candidate{{name: "Pin Cafe", current: model.CategoryEatingOut, source: model.SourcePin}}
	if same, _ := classify(rule, nil, cands); same.Same != 1 || len(same.Stays) != 1 || same.Stays[0].Why != model.StaySame || same.Stays[0].From != model.CategoryEatingOut {
		t.Errorf("same-category stays %+v", same)
	}
}

func TestAPreviewPurchaseIsPaidInTheAccountsCurrencyForSomeoneWhoChoseAnother(t *testing.T) {
	t.Parallel()
	h := translated(t, fakeRates{"2027-04-01": 500})
	over := model.RuleDraft{Contains: "grocer", Band: model.BandOver, Amount: ptr(model.Cents(30000)), Category: model.CategoryEatingOut}
	pre, err := h.PreviewRule(t.Context(), h.sam, over)
	h.must(err)
	if len(pre.Changes) != 1 {
		t.Fatalf("changes %+v", pre.Changes)
	}
	// the rule's amount is the account's, and so is Paid; Amount is the tenge shown
	if p := pre.Changes[0].Purchase; p.Paid == nil || *p.Paid != 30840 || p.Amount != 30840*5 {
		t.Errorf("amount %d paid %v", p.Amount, p.Paid)
	}
}

func TestAPreviewCarriesOnlyTheNewestPurchasesButCountsThemAll(t *testing.T) {
	t.Parallel()
	var entries []model.Entry
	for i := range previewRows + 10 {
		entries = append(entries, shop(model.Date(fmt.Sprintf("2027-04-%02d", i%28+1)), "1111", fmt.Sprintf("Cafe %02d", i), 500))
	}
	h, _ := oneAccount(t, tuesday, 100000, entries...)
	pre, err := h.PreviewRule(t.Context(), h.alex, eatOut("cafe", true))
	h.must(err)
	if pre.Matches != previewRows+10 || pre.Change != previewRows+10 || len(pre.Changes) != previewRows || len(pre.Stays) != 0 {
		t.Fatalf("matches %d change %d listed %d", pre.Matches, pre.Change, len(pre.Changes))
	}
	for i := 1; i < len(pre.Changes); i++ {
		if pre.Changes[i].Purchase.Date > pre.Changes[i-1].Purchase.Date {
			t.Fatalf("not newest first at %d", i)
		}
	}
}

func TestCategoriseNewTwiceOnTheSameKeysLeavesAHandPickAlone(t *testing.T) {
	t.Parallel()
	h, conn := oneAccount(t, tuesday, 100000, shop("2027-05-03", "1111", "Kestrel Market", 1000))
	_, _, err := h.CreateRule(t.Context(), h.alex, eatOut("cafe", false))
	h.must(err)
	l, err := h.store.Ledger(t.Context())
	h.must(err)
	read := model.Read{Connection: conn, At: h.now, Accounts: []model.AccountRead{counted("main", 100000,
		shop("2027-05-03", "1111", "Kestrel Market", 1000), shop("2027-05-05", "1111", "Pier Cafe", 600),
		shop("2027-05-05", "1111", "Dock Cafe", 700))}}
	read.Accounts[0].Ticks = l.Accounts[0].Ticks
	fresh, err := h.store.SaveRead(t.Context(), read)
	h.must(err)
	h.must(h.CategoriseNew(t.Context(), fresh))
	h.must(h.store.SetPurchaseCategory(t.Context(), h.id("Dock Cafe"), model.CategoryShopping))
	h.must(h.CategoriseNew(t.Context(), fresh))
	got := []int64{h.category("Kestrel Market"), h.category("Pier Cafe"), h.category("Dock Cafe")}
	if want := []int64{0, model.CategoryEatingOut, model.CategoryShopping}; !slices.Equal(got, want) {
		t.Errorf("categories %v, want %v", got, want)
	}
}

// failingRates is a rate service that is down, which is not the same as having no rate for a day.
type failingRates struct{}

func (failingRates) Wake() {}

func (failingRates) Rate(context.Context, string, string, model.Date) (model.Rate, error) {
	return model.Rate{}, errors.New("rates are down")
}

// laterBuy reads one more purchase into the account, with no category row of its own.
func laterBuy(h *home, conn int64, existing ...model.Entry) []model.EntryKey {
	h.t.Helper()
	l, err := h.store.Ledger(h.t.Context())
	h.must(err)
	read := model.Read{Connection: conn, At: h.now, Accounts: []model.AccountRead{counted("main", 100000, existing...)}}
	read.Accounts[0].Ticks = l.Accounts[0].Ticks
	fresh, err := h.store.SaveRead(h.t.Context(), read)
	h.must(err)
	return fresh
}

func TestAPurchaseRememberedInTheRulesCategoryIsAlreadyThereNotAChange(t *testing.T) {
	t.Parallel()
	first := shop("2027-05-03", "1111", "Kestrel Market", 1000)
	h, conn := oneAccount(t, tuesday, 100000, first)
	h.must(h.store.SetMerchantCategory(t.Context(), "Pier Cafe", ptr(model.CategoryEatingOut)))
	laterBuy(h, conn, first, shop("2027-05-05", "1111", "Pier Cafe", 600))

	pre, err := h.PreviewRule(t.Context(), h.alex, eatOut("cafe", true))
	h.must(err)
	if pre.Matches != 1 || pre.Change != 0 || len(pre.Changes) != 0 || pre.Same != 1 {
		t.Errorf("preview %+v", pre)
	}
	if len(pre.Stays) != 1 || pre.Stays[0].Why != model.StaySame || pre.Stays[0].From != model.CategoryEatingOut {
		t.Errorf("stays %+v", pre.Stays)
	}
}

func TestCategorisingNewPurchasesNeedsNoExchangeRates(t *testing.T) {
	t.Parallel()
	first := shop("2027-05-03", "1111", "Kestrel Market", 1000)
	h, conn := oneAccount(t, tuesday, 100000, first)
	_, _, err := h.CreateRule(t.Context(), h.alex, eatOut("cafe", false))
	h.must(err)
	h.currency(h.alex, "KZT")
	h.with(failingRates{})
	fresh := laterBuy(h, conn, first, shop("2027-05-05", "1111", "Pier Cafe", 600))
	h.must(h.CategoriseNew(t.Context(), fresh))
	h.currency(h.alex, "")
	if got := h.category("Pier Cafe"); got != model.CategoryEatingOut {
		t.Errorf("category %d, want eating out", got)
	}
}

func TestOnlyAMemberWithALookBackIsToldTheirRulesSeeLess(t *testing.T) {
	t.Parallel()
	h := searched(t)
	alex, err := h.Rules(t.Context(), h.alex)
	h.must(err)
	sam, err := h.Rules(t.Context(), h.sam)
	h.must(err)
	if alex.Limited || !sam.Limited {
		t.Errorf("limited: alex %v, sam %v", alex.Limited, sam.Limited)
	}
}

func TestTrimPreviewKeepsTheNewestAcrossBothLists(t *testing.T) {
	t.Parallel()
	var p model.RulePreview
	day := func(i int) model.Date { return model.Date(fmt.Sprintf("2027-04-%02d", 30-i)) }
	for i := range 40 {
		p.Stays = append(p.Stays, model.RuleStay{Purchase: model.Purchase{Date: day(i)}})
		if i < 20 {
			p.Changes = append(p.Changes, model.RuleChange{Purchase: model.Purchase{Date: day(i + 10)}})
		}
	}
	p.Matches, p.Change, p.Same = 60, 20, 40
	got := trimPreview(p)
	if len(got.Changes)+len(got.Stays) != previewRows || got.Matches != 60 || got.Change != 20 || got.Same != 40 {
		t.Fatalf("kept %d and %d, counts %d %d %d", len(got.Changes), len(got.Stays), got.Matches, got.Change, got.Same)
	}
	// The kept ones are a head of each list, and none left out is newer than one kept.
	oldest := min(got.Changes[len(got.Changes)-1].Purchase.Date, got.Stays[len(got.Stays)-1].Purchase.Date)
	for _, c := range p.Changes[len(got.Changes):] {
		if c.Purchase.Date > oldest {
			t.Errorf("change of %s left out for older ones", c.Purchase.Date)
		}
	}
	for _, c := range p.Stays[len(got.Stays):] {
		if c.Purchase.Date > oldest {
			t.Errorf("stay of %s left out for older ones", c.Purchase.Date)
		}
	}
}

func TestARuleCreatedWithPastStillHoldsAPurchaseRememberedInItsCategoryWhenTheMerchantMovesOn(t *testing.T) {
	t.Parallel()
	first := shop("2027-05-03", "1111", "Kestrel Market", 1000)
	h, conn := oneAccount(t, tuesday, 100000, first)
	h.must(h.store.SetMerchantCategory(t.Context(), "Pier Cafe", ptr(model.CategoryEatingOut)))
	laterBuy(h, conn, first, shop("2027-05-05", "1111", "Pier Cafe", 600))

	_, pre, err := h.CreateRule(t.Context(), h.alex, eatOut("cafe", true))
	h.must(err)
	if pre.Same != 1 || pre.Change != 0 {
		t.Errorf("preview %+v", pre)
	}
	h.must(h.store.SetMerchantCategory(t.Context(), "Pier Cafe", ptr(model.CategoryShopping)))
	if got := h.category("Pier Cafe"); got != model.CategoryEatingOut {
		t.Errorf("category %d after the merchant moved, want eating out", got)
	}
}

func TestAPreviewAndASaveRefuseTheSameDraft(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	draft := func(contains string, band model.RuleBand, amount *model.Cents, category int64) model.RuleDraft {
		return model.RuleDraft{Contains: contains, Band: band, Amount: amount, Category: category}
	}
	first, _, err := h.CreateRule(t.Context(), h.alex, draft("cafe", model.BandOver, ptr(model.Cents(1000)), model.CategoryEatingOut))
	h.must(err)
	for name, c := range map[string]struct {
		d       model.RuleDraft
		refused bool
	}{
		"identical":               {draft(" CAFE", model.BandOver, ptr(model.Cents(1000)), model.CategoryEatingOut), true},
		"the same for another":    {draft("cafe", model.BandOver, ptr(model.Cents(1000)), model.CategoryGroceries), true},
		"longer words and higher": {draft("tidewater cafe", model.BandOver, ptr(model.Cents(2000)), model.CategoryGroceries), true},
		"reaching lower":          {draft("cafe", model.BandOver, ptr(model.Cents(500)), model.CategoryGroceries), false},
		"under the amount":        {draft("cafe", model.BandUnder, ptr(model.Cents(1000)), model.CategoryGroceries), false},
		"shorter words":           {draft("caf", model.BandOver, ptr(model.Cents(1000)), model.CategoryGroceries), false},
	} {
		_, preview := h.PreviewRule(t.Context(), h.alex, c.d)
		_, _, save := h.CreateRule(t.Context(), h.alex, c.d)
		var twin *model.RuleExistsError
		if errors.As(preview, &twin) != c.refused || errors.As(save, &twin) != c.refused {
			t.Errorf("%s: preview %v, save %v", name, preview, save)
		}
		if c.refused && (twin.Rule != first.ID || twin.Error() != `Rule 2, "cafe", already takes these.`) {
			t.Errorf("%s: %v", name, twin)
		}
		if !c.refused {
			rules, err := h.Rules(t.Context(), h.alex)
			h.must(err)
			h.must(h.store.DeleteRule(t.Context(), rules.Rules[len(rules.Rules)-1].ID))
		}
	}
}

func TestARuleIsChangedInItsPlaceAndNotRefusedAgainstItself(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	first, _, err := h.CreateRule(t.Context(), h.alex, eatOut("cafe", true))
	h.must(err)
	_, _, err = h.CreateRule(t.Context(), h.alex, eatOut("bakery", false))
	h.must(err)

	d := eatOut("cafe", true)
	d.ID, d.Category = first.ID, model.CategoryGroceries
	preview, err := h.PreviewRule(t.Context(), h.alex, d)
	h.must(err)
	got, changed, err := h.UpdateRule(t.Context(), h.alex, d)
	h.must(err)
	if got.ID != first.ID || got.Position != 2 || got.Category != model.CategoryGroceries {
		t.Errorf("%+v", got)
	}
	if preview.Change == 0 || changed.Change != preview.Change {
		t.Errorf("previewed %d changes, made %d", preview.Change, changed.Change)
	}
	// Saved again as it stands.
	_, _, err = h.UpdateRule(t.Context(), h.alex, d)
	h.must(err)

	d.Contains = "bakery"
	var twin *model.RuleExistsError
	if _, err := h.PreviewRule(t.Context(), h.alex, d); !errors.As(err, &twin) {
		t.Errorf("previewing it as another's twin: %v", err)
	}
	d.ID = 9999
	if _, err := h.PreviewRule(t.Context(), h.alex, d); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("an unknown id: %v", err)
	}
}

func TestRulesAreInThePersonsCurrency(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	h.with(dayRates{day: "2027-05-04"})
	h.currency(h.sam, "KZT")
	d := eatOut("cafe", false)
	d.Band, d.Amount, d.Currency = model.BandOver, ptr(model.Cents(5000)), "KZT"
	made, _, err := h.CreateRule(t.Context(), h.sam, d)
	h.must(err)
	if *made.Amount != 1000 {
		t.Errorf("stored %d, want 10.00 euros", *made.Amount)
	}
	page, err := h.Rules(t.Context(), h.sam)
	h.must(err)
	if r := page.Rules[len(page.Rules)-1]; page.Currency.Code != "KZT" || page.Rate == nil || *r.Amount != 5000 || r.Own == nil || *r.Own != 1000 {
		t.Errorf("%s: %+v", page.Currency.Code, r)
	}
}

func TestARulesAmountLeftAsShownStaysAsStored(t *testing.T) {
	t.Parallel()
	h := cafes(t)
	h.with(dayRates{day: "2027-05-04"})
	d := eatOut("cafe", false)
	d.Band, d.Amount = model.BandOver, ptr(model.Cents(9))
	made, _, err := h.CreateRule(t.Context(), h.alex, d)
	h.must(err)

	h.currency(h.sam, "GBP")
	page, err := h.Rules(t.Context(), h.sam)
	h.must(err)
	// As shown, it comes to another figure on the way back.
	d.ID, d.Amount, d.Currency = made.ID, page.Rules[len(page.Rules)-1].Amount, "GBP"
	got, _, err := h.UpdateRule(t.Context(), h.sam, d)
	h.must(err)
	if *got.Amount != 9 {
		t.Errorf("shown as %d, stored %d, want 9", *d.Amount, *got.Amount)
	}
}

func TestATrimmedPreviewWithNothingInOneListGivesItAsEmpty(t *testing.T) {
	t.Parallel()
	many := previewRows + 1
	for name, p := range map[string]model.RulePreview{
		"none change": {Stays: make([]model.RuleStay, many)},
		"none stay":   {Changes: make([]model.RuleChange, many)},
	} {
		if got := trimPreview(p); got.Changes == nil || got.Stays == nil {
			t.Errorf("%s: a list is sent as null", name)
		}
	}
}
