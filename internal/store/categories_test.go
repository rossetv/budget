package store

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestCategoriesStartWithTheBuiltInsAndCanBeChanged(t *testing.T) {
	t.Parallel()
	s := open(t, t.TempDir())
	ctx := t.Context()
	all := get[[]model.Category](t)(s.Categories(ctx))
	equal(t, all[:len(model.DefaultCategories)], model.DefaultCategories)
	var income []string
	for _, c := range all[len(model.DefaultCategories):] {
		if !c.Income || c.Allowance != (c.Name == "Budget allowance") {
			t.Fatalf("%+v is not a plain income category", c)
		}
		income = append(income, c.Name)
	}
	equal(t, income, []string{"Budget allowance", "Salary", "Interest", "Gifts", "Other income"})

	must(t, s.AddCategory(ctx, "Pets", "paw"))
	cats := get[[]model.Category](t)(s.Categories(ctx))
	if len(cats) != len(all)+1 || cats[len(cats)-1].Name != "Pets" || cats[len(cats)-1].Icon != "paw" {
		t.Fatalf("Pets was not added: %+v", cats[len(cats)-1])
	}
	pets := cats[len(cats)-1].ID
	wantErr(t, s.AddCategory(ctx, "groceries", "cart"), model.ErrNameTaken)

	// A renamed built-in keeps its id.
	must(t, s.RenameCategory(ctx, model.CategoryGroceries, "Food", "cup"))
	if c := categoryNamed(t, s, "Food"); c.ID != model.CategoryGroceries || c.Icon != "cup" {
		t.Errorf("renamed to %+v", c)
	}
	must(t, s.RenameCategory(ctx, model.CategoryGroceries, "Food", "tag")) // its own name is fine
	wantErr(t, s.RenameCategory(ctx, pets, "food", "paw"), model.ErrNameTaken)
	wantErr(t, s.RenameCategory(ctx, 999, "Nothing", "tag"), model.ErrNotFound)

	must(t, s.RemoveCategory(ctx, model.CategoryEatingOut))
	wantErr(t, s.RemoveCategory(ctx, model.CategoryEatingOut), model.ErrNotFound)
	if slices.ContainsFunc(get[[]model.Category](t)(s.Categories(ctx)), func(c model.Category) bool { return c.ID == model.CategoryEatingOut }) {
		t.Error("a removed category is still listed")
	}
}

func categoryNamed(t *testing.T, s *Store, name string) model.Category {
	t.Helper()
	for _, c := range get[[]model.Category](t)(s.Categories(t.Context())) {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no category %q", name)
	return model.Category{}
}

func TestAMerchantsNameAndCategoryGoByItsPlainName(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	ctx := t.Context()
	cat := model.CategoryShopping

	must(t, s.RenameMerchant(ctx, "Kestrel Market", "Corner shop"))
	must(t, s.SetMerchantCategory(ctx, "  KESTREL MARKET ", &cat))
	list := ledger(t, s).Merchants
	if len(list) != 1 || list[0] != (model.Merchant{Merchant: "kestrel market", Custom: "Corner shop", CategoryID: cat}) {
		t.Fatalf("merchants are %+v", list)
	}
	must(t, s.RenameMerchant(ctx, "Kestrel Market", ""))
	if got := ledger(t, s).Merchants; len(got) != 1 || got[0].Custom != "" || got[0].CategoryID != cat {
		t.Fatalf("merchants are %+v", got)
	}

	// Removing the category leaves the merchant without a default, and its name stays.
	must(t, s.RemoveCategory(ctx, cat))
	if got := ledger(t, s).Merchants; len(got) != 1 || got[0].CategoryID != 0 {
		t.Fatalf("merchants are %+v", got)
	}
	must(t, s.SetMerchantCategory(ctx, "Kestrel Market", nil))
	if got := ledger(t, s).Merchants; len(got) != 0 {
		t.Fatalf("an empty merchant rule was kept: %+v", got)
	}
	wantErr(t, s.SetMerchantCategory(ctx, "Kestrel Market", &cat), model.ErrNoCategory)
	wantErr(t, s.RenameMerchant(ctx, "   ", "x"), model.ErrNotFound)
}

func TestAStoredNameSpelledAsTheShopCanStillBeChanged(t *testing.T) {
	t.Parallel()
	s, _ := connected(t)
	ctx := t.Context()

	must(t, s.RenameMerchant(ctx, "KESTREL MARKET", "Kestrel Market"))
	// A writer to whom that name reads as the shop's own says it was looking at no custom name.
	must(t, s.RenameMerchant(ctx, "Kestrel Market", "Corner shop", ""))
	if got := ledger(t, s).Merchants; len(got) != 1 || got[0].Custom != "Corner shop" {
		t.Fatalf("merchants are %+v", got)
	}
}

func TestAPurchaseHasACategoryOfItsOwn(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", "BOOK", 100))
	ctx := t.Context()
	e := onlyEntry(t, s)
	cat := model.CategoryGroceries

	must(t, s.SetPurchaseCategory(ctx, e.ID(), cat))
	if got := onlyEntry(t, s).Category; got == nil || *got != cat {
		t.Fatalf("category is %v", got)
	}
	must(t, s.SetPurchaseCategory(ctx, e.ID(), 0))
	if got := onlyEntry(t, s).Category; got == nil || *got != 0 {
		t.Fatalf("uncategorised is %v, want a pointer to 0", got)
	}
	wantErr(t, s.SetPurchaseCategory(ctx, "no such purchase", cat), model.ErrNotFound)
	wantErr(t, s.SetPurchaseCategory(ctx, e.ID(), 999), model.ErrNoCategory)

	// Removing the category leaves the purchase explicitly uncategorised.
	must(t, s.SetPurchaseCategory(ctx, e.ID(), cat))
	must(t, s.RemoveCategory(ctx, cat))
	if got := onlyEntry(t, s).Category; got == nil || *got != 0 {
		t.Fatalf("after removing its category it is %v", got)
	}
}

// shownBy says the category a purchase shows: its own, else the one remembered for its merchant.
func shownBy(l model.Ledger, reference string) int64 {
	for _, e := range l.Entries {
		if e.Reference != reference {
			continue
		}
		if e.Category != nil {
			return *e.Category
		}
		for _, m := range l.Merchants {
			if m.Merchant == model.MerchantKey(model.MerchantOf(e, l.Accounts)) {
				return m.CategoryID
			}
		}
	}
	return 0
}

func TestAPickNeverChangesWhatAPurchaseAlreadyThereShows(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	pick := func(reference string, category int64) {
		t.Helper()
		for _, e := range ledger(t, s).Entries {
			if e.Reference == reference {
				must(t, s.SetPurchaseCategory(ctx, e.ID(), category))
				return
			}
		}
		t.Fatalf("no purchase %q", reference)
	}
	refund := entry("R", "BOOK", 100)
	refund.Credit, refund.Creditor, refund.Debtor = true, model.Party{}, model.Party{Name: "CORNER  bakery"}

	// B has a choice of its own; the merchant's remembered category moves on without it.
	read(t, s, id, entry("B", "BOOK", 100), entry("X", "BOOK", 100))
	pick("B", model.CategoryEatingOut)
	pick("X", model.CategoryShopping)
	// A and the refund R follow what is remembered.
	read(t, s, id, entry("A", "BOOK", 100), refund, entry("C", "BOOK", 100))
	before := map[string]int64{}
	for _, r := range []string{"A", "B", "R", "X"} {
		before[r] = shownBy(ledger(t, s), r)
	}
	if before["A"] != model.CategoryShopping || before["R"] != model.CategoryShopping || before["B"] != model.CategoryEatingOut {
		t.Fatalf("set up wrongly: %v", before)
	}

	pick("C", model.CategoryHealth)

	l := ledger(t, s)
	for r, want := range before {
		if got := shownBy(l, r); got != want {
			t.Errorf("%s shows %d after a pick on C, showed %d", r, got, want)
		}
	}
	if got := shownBy(l, "C"); got != model.CategoryHealth {
		t.Errorf("C shows %d, want the pick", got)
	}
	read(t, s, id, entry("D", "BOOK", 100))
	if got := shownBy(ledger(t, s), "D"); got != model.CategoryHealth {
		t.Errorf("a purchase added afterwards shows %d, want the pick", got)
	}

	// Picking none makes the next new purchase uncategorised, and the earlier ones still show theirs.
	pick("D", 0)
	read(t, s, id, entry("E", "BOOK", 100))
	l = ledger(t, s)
	if got := shownBy(l, "E"); got != 0 {
		t.Errorf("after picking none a new purchase shows %d", got)
	}
	if got := shownBy(l, "C"); got != model.CategoryHealth {
		t.Errorf("C shows %d after a pick of none on D", got)
	}
}

func TestAPickOnAPurchaseWithNoMerchantLeavesMerchantsAlone(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	nameless := entry("N", "BOOK", 100)
	nameless.Creditor = model.Party{}
	read(t, s, id, nameless, entry("B", "BOOK", 100))
	must(t, s.SetPurchaseCategory(ctx, onlyNamed(t, s, "N").ID(), model.CategoryHealth))
	if got := onlyNamed(t, s, "N").Category; got == nil || *got != model.CategoryHealth {
		t.Fatalf("category is %v", got)
	}
	if l := ledger(t, s); len(l.Merchants) != 0 || onlyNamed(t, s, "B").Category != nil {
		t.Errorf("a nameless pick touched merchants %v or another purchase", l.Merchants)
	}
}

func onlyNamed(t *testing.T, s *Store, reference string) model.Entry {
	t.Helper()
	for _, e := range ledger(t, s).Entries {
		if e.Reference == reference {
			return e
		}
	}
	t.Fatalf("no purchase %q", reference)
	return model.Entry{}
}

func TestAPendingPurchasesCategoryLastsWhileItIsReadAgainAndWhenItBooks(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	pending := entry("", "PDNG", 100)
	read(t, s, id, pending)
	e := onlyEntry(t, s)
	cat := model.CategoryGroceries
	must(t, s.SetPurchaseCategory(ctx, e.ID(), cat))

	// Still pending, under the same temporary key.
	read(t, s, id, pending)
	if got := onlyEntry(t, s); got.Key == "" || got.Category == nil || *got.Category != cat {
		t.Fatalf("pending after another read: %+v", got)
	}

	// Booked with a real reference and the next day, as the bank sends it.
	booked := pending
	booked.Reference, booked.Status, booked.BookingDate = "final", model.StatusBooked, "2026-03-02"
	read(t, s, id, booked)
	if got := onlyEntry(t, s); got.Key != "final" || got.Status != model.StatusBooked || got.Category == nil || *got.Category != cat {
		t.Fatalf("booked: %+v", got)
	}
}

func onlyEntry(t *testing.T, s *Store) model.Entry {
	t.Helper()
	var list []model.Entry
	for _, e := range ledger(t, s).Entries {
		if e.Account == main {
			list = append(list, e)
		}
	}
	if len(list) != 1 {
		t.Fatalf("%d entries, want 1", len(list))
	}
	return list[0]
}

// merchantRow reads what a shop remembers: its spending and income categories, 0 for none.
func merchantRow(t *testing.T, s *Store, key string) (spending, income int64) {
	t.Helper()
	var a, b *int64
	err := s.db.QueryRowContext(t.Context(), `SELECT category, income_category FROM merchants WHERE merchant = ?`, key).Scan(&a, &b)
	if err != nil {
		return 0, 0
	}
	if a != nil {
		spending = *a
	}
	if b != nil {
		income = *b
	}
	return spending, income
}

func TestAClaudePickLeavesTheShopAndItsOtherPurchasesAlone(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	groceries := model.CategoryGroceries
	read(t, s, id, entry("a", "BOOK", 100), entry("b", "BOOK", 200), salaryIn("p1", "BOOK", 90000), salaryIn("p2", "BOOK", 80000))
	salary := incomeCategory(t, s, "Salary")
	must(t, s.SetMerchantCategory(ctx, "Corner Bakery", &groceries))
	spendA, spendB := entryKeyed(t, s, "a"), entryKeyed(t, s, "b")
	payA, payB := entryKeyed(t, s, "p1"), entryKeyed(t, s, "p2")
	shopBefore, _ := merchantRow(t, s, "corner bakery")
	_, payerBefore := merchantRow(t, s, "example employer")

	must(t, s.SetPurchaseCategoryOnly(ctx, spendA.ID(), model.CategoryShopping, model.SourceClaude))
	must(t, s.SetPurchaseCategoryOnly(ctx, payA.ID(), salary, model.SourceClaude))
	if c, src, rule := sourceOf(t, s, spendA); c != model.CategoryShopping || src != "claude" || rule != 0 {
		t.Fatalf("spending row is %d, %q, %d", c, src, rule)
	}
	if c, src, _ := sourceOf(t, s, payA); c != salary || src != "claude" {
		t.Fatalf("income row is %d, %q", c, src)
	}
	shopAfter, _ := merchantRow(t, s, "corner bakery")
	_, payerAfter := merchantRow(t, s, "example employer")
	equal(t, []int64{shopAfter, payerAfter}, []int64{shopBefore, payerBefore})
	for _, e := range []model.Entry{spendB, payB} {
		// spendB was pinned by the shop's own change above; payB has no row at all.
		if _, src, _ := sourceOf(t, s, e); src == "claude" || (e.Key == payB.Key && src != "") {
			t.Fatalf("another purchase of the shop took a row with source %q", src)
		}
	}

	// Two purchases of one shop in a row, and none: no row for the third, shop unchanged.
	read(t, s, id, entry("a", "BOOK", 100), entry("b", "BOOK", 200), entry("c", "BOOK", 300))
	spendC := entryKeyed(t, s, "c")
	must(t, s.SetPurchaseCategoryOnly(ctx, spendB.ID(), model.CategoryTransport, model.SourceClaude))
	if _, src, _ := sourceOf(t, s, spendC); src != "" {
		t.Fatalf("a third purchase got a row with source %q", src)
	}
	must(t, s.SetPurchaseCategoryOnly(ctx, spendA.ID(), 0, model.SourceClaude))
	if c, src, _ := sourceOf(t, s, spendA); c != 0 || src != "claude" {
		t.Fatalf("none is %d, %q; want a claude row with no category", c, src)
	}
	shopAfter, _ = merchantRow(t, s, "corner bakery")
	equal(t, shopAfter, shopBefore)

	ledger := ledger(t, s)
	for _, e := range ledger.Entries {
		if e.Key == spendB.Key {
			equal(t, e.CategorySource, "claude")
		}
	}
}

func TestAClaudePickWithNoShopRowMakesNoShopRow(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("a", "BOOK", 100), entry("b", "BOOK", 200))
	must(t, s.SetPurchaseCategoryOnly(t.Context(), entryKeyed(t, s, "a").ID(), model.CategoryShopping, model.SourceClaude))
	if c, i := merchantRow(t, s, "corner bakery"); c != 0 || i != 0 {
		t.Fatalf("the shop remembers %d, %d", c, i)
	}
	if _, src, _ := sourceOf(t, s, entryKeyed(t, s, "b")); src != "" {
		t.Fatalf("the other purchase got a row with source %q", src)
	}
}

func TestAClaudePickIsCheckedAgainstTheList(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	read(t, s, id, entry("shop", "BOOK", 100), salaryIn("pay", "BOOK", 90000))
	wantErr(t, s.SetPurchaseCategoryOnly(ctx, entryKeyed(t, s, "shop").ID(), incomeCategory(t, s, "Salary"), model.SourceClaude), model.ErrWrongList)
	wantErr(t, s.SetPurchaseCategoryOnly(ctx, entryKeyed(t, s, "pay").ID(), model.CategoryGroceries, model.SourceClaude), model.ErrWrongList)
	wantErr(t, s.SetPurchaseCategoryOnly(ctx, entryKeyed(t, s, "shop").ID(), 999, model.SourceClaude), model.ErrNoCategory)
	wantErr(t, s.SetPurchaseCategoryOnly(ctx, "no such purchase", model.CategoryGroceries, model.SourceClaude), model.ErrNotFound)
	wantErr(t, s.ClearPurchaseCategory(ctx, "no such purchase"), model.ErrNotFound)
	if _, src, _ := sourceOf(t, s, entryKeyed(t, s, "shop")); src != "" {
		t.Fatalf("a refused pick left a row with source %q", src)
	}
}

func TestClearingAPurchaseCategoryLetsItFollowItsShopAgain(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	read(t, s, id, entry("a", "BOOK", 100))
	e := entryKeyed(t, s, "a")
	must(t, s.ClearPurchaseCategory(ctx, e.ID())) // no row: not an error
	must(t, s.SetPurchaseCategoryOnly(ctx, e.ID(), model.CategoryShopping, model.SourceClaude))
	must(t, s.ClearPurchaseCategory(ctx, e.ID()))
	if _, src, _ := sourceOf(t, s, e); src != "" {
		t.Fatalf("row still there with source %q", src)
	}
}

func TestAShopCategoryChangeDoesNotOverwriteAClaudePick(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	read(t, s, id, entry("a", "BOOK", 100), entry("b", "BOOK", 200))
	must(t, s.SetPurchaseCategoryOnly(ctx, entryKeyed(t, s, "a").ID(), model.CategoryShopping, model.SourceClaude))
	groceries := model.CategoryGroceries
	must(t, s.SetMerchantCategory(ctx, "Corner Bakery", &groceries))
	if c, src, _ := sourceOf(t, s, entryKeyed(t, s, "a")); c != model.CategoryShopping || src != "claude" {
		t.Fatalf("the pick became %d, %q", c, src)
	}
}

func TestAClaudePickSurvivesItsPendingPurchaseBooking(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	must(t, s.SetPurchaseCategoryOnly(t.Context(), byAmount(t, s, 2000).ID(), model.CategoryShopping, model.SourceClaude))
	read(t, s, id)
	read(t, s, id, meal("final", "BOOK", 2300, "2026-03-02", "Dinner incl. service"))
	c, source, rule := sourceOf(t, s, byAmount(t, s, 2300))
	if c != model.CategoryShopping || source != "claude" || rule != 0 {
		t.Fatalf("booked entry has %d, %q, %d; want shopping, claude, none", c, source, rule)
	}
}

// shopOnBoth has one shop bought from on Main, which counts, and on Holidays, which has stopped counting.
func shopOnBoth(t *testing.T) (s *Store, counted, private model.Entry) {
	t.Helper()
	s, id := connected(t)
	ctx := t.Context()
	must(t, s.Count(ctx, model.CountChoice{Accounts: []string{main, savings}}, nothingKept))
	other := entry("own", model.StatusBooked, 200)
	other.Account = savings
	read(t, s, id, entry("shared", model.StatusBooked, 100), other)
	_, err := s.db.ExecContext(ctx, `UPDATE accounts SET counts = 0 WHERE hash = ?`, savings)
	must(t, err)
	rows := get[map[string]model.Entry](t)(entriesIn(ctx, s))
	return s, rows["shared"], rows["own"]
}

func entriesIn(ctx context.Context, s *Store) (map[string]model.Entry, error) {
	out := map[string]model.Entry{}
	err := s.write(ctx, func(tx *sql.Tx) error {
		all, err := list(ctx, tx, scanEntry, `SELECT `+entryColumns+` FROM entries`)
		for _, e := range all {
			out[e.Reference] = e
		}
		return err
	})
	return out, err
}

func TestAShopsDefaultNeverReachesAnAccountThatDoesNotCount(t *testing.T) {
	t.Parallel()
	s, counted, private := shopOnBoth(t)
	ctx := t.Context()
	groceries := model.CategoryGroceries

	must(t, s.SetMerchantCategory(ctx, "Corner Bakery", &groceries))
	must(t, s.SetPurchaseCategory(ctx, counted.ID(), model.CategoryShopping))
	if _, src, _ := sourceOf(t, s, private); src != "" {
		t.Fatalf("the private row was written with source %q", src)
	}
	wantErr(t, s.SetPurchaseCategory(ctx, private.ID(), model.CategoryHome), model.ErrNotFound)
	shop, _ := merchantRow(t, s, "corner bakery")
	equal(t, shop, model.CategoryShopping)
}

func TestACategoryPickedOnAPrivateRowChangesNothingElse(t *testing.T) {
	t.Parallel()
	s, counted, private := shopOnBoth(t)
	ctx := t.Context()

	must(t, s.SetPurchaseCategoryOnly(ctx, private.ID(), model.CategoryHome, model.SourceHand))
	cat, by, _ := sourceOf(t, s, private)
	equal(t, cat, model.CategoryHome)
	equal(t, by, model.SourceHand)
	_, src, _ := sourceOf(t, s, counted)
	equal(t, src, "")
	equal(t, len(ledger(t, s).Merchants), 0)
	equal(t, len(get[[]model.CategoryRule](t)(s.Rules(ctx))), 0)

	must(t, s.ClearPurchaseCategory(ctx, private.ID()))
	_, src, _ = sourceOf(t, s, private)
	equal(t, src, "")
}

func TestHouseholdCategoriesShowTheShopsDefaultElseARuleAndWriteNothing(t *testing.T) {
	t.Parallel()
	s, _, private := shopOnBoth(t)
	ctx := t.Context()
	show := func(e model.Entry) model.HouseholdCategory {
		t.Helper()
		return get[[]model.HouseholdCategory](t)(s.HouseholdCategories(ctx, []model.Entry{e}, nil))[0]
	}
	equal(t, show(private), model.HouseholdCategory{})

	must(t, s.RenameMerchant(ctx, "Corner Bakery", "Sweet shop"))
	over := ruleFor("sweet", model.CategoryHealth)
	amount := model.Cents(150)
	over.Band, over.Amount = model.BandOver, &amount
	rule := get[model.CategoryRule](t)(s.CreateRule(ctx, over))
	equal(t, show(private), model.HouseholdCategory{Category: model.CategoryHealth, Rule: rule.ID})

	// An amount in another currency cannot be held against the rule's.
	foreign := private
	foreign.Currency = "USD"
	equal(t, show(foreign), model.HouseholdCategory{})

	salary := categoryNamed(t, s, "Salary").ID
	must(t, s.SetPayerCategory(ctx, "Corner Bakery", &salary))
	paid := private
	paid.Credit, paid.Kind, paid.Card = true, model.EntryTransfer, model.Card{}
	paid.Creditor, paid.Debtor = model.Party{}, model.Party{Name: "Corner Bakery"}
	equal(t, show(paid), model.HouseholdCategory{Category: salary})

	groceries := model.CategoryGroceries
	must(t, s.SetMerchantCategory(ctx, "Corner Bakery", &groceries))
	equal(t, show(private), model.HouseholdCategory{Category: groceries})
	_, src, _ := sourceOf(t, s, private)
	equal(t, src, "")
}
