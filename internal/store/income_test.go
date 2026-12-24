package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// salaryIn is money in from a payer, as a transfer: income by its flow.
func salaryIn(reference, status string, amount model.Cents) model.Entry {
	return model.Entry{
		Account: main, Reference: reference, Status: status, Credit: true, Amount: amount, Currency: "EUR", Kind: model.EntryTransfer,
		BookingDate: "2026-03-01", Debtor: model.Party{Name: "Example Employer"}, Text: []string{"Pay"},
	}
}

func incomeCategory(t *testing.T, s *Store, name string) int64 {
	t.Helper()
	c := categoryNamed(t, s, name)
	if !c.Income {
		t.Fatalf("%q is not an income category", name)
	}
	return c.ID
}

func TestAnEntrysFlowFollowsItsDirectionAndCard(t *testing.T) {
	t.Parallel()
	paid := model.Entry{Card: model.Card{Last4: "1111"}}
	back := model.Entry{Credit: true, Card: paid.Card}
	debitBack := model.Entry{Credit: true, Kind: model.EntryDebit}
	transferIn := model.Entry{Credit: true, Kind: model.EntryTransfer}
	equal(t, []model.Flow{paid.Flow(), back.Flow(), debitBack.Flow(), transferIn.Flow()},
		[]model.Flow{model.FlowSpending, model.FlowRefund, model.FlowRefund, model.FlowIncome})
}

func TestMigratingKeepsEveryChoiceAndRenamesATakenIncomeName(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, databaseFile)
	must(t, private(path))
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	must(t, err)
	before := &Store{dir: dir, db: old}
	must(t, before.migrate(t.Context(), versions[:6]))
	for _, q := range []string{
		`INSERT INTO connections (id, bank_country, bank_name, access_ends) VALUES (1, 'IE', 'Example Bank', 0)`,
		`INSERT INTO accounts (hash, holder, name, kind, iban, other_id, currency, counts, last_read, balance_read) VALUES ('hash-main', 'Alex Example', 'Main', 'current', 'IE00', '', 'EUR', 1, 1, 1)`,
		`INSERT INTO reached (connection, account, state) VALUES (1, 'hash-main', 'open')`,
		`INSERT INTO categories (id, name, icon) VALUES (13, 'salary', 'cash')`,
		`INSERT INTO entries (account, key, reference, status, credit, amount, currency, kind, booking_date, transaction_date, value_date,
			creditor_name, creditor_iban, creditor_other, debtor_name, debtor_iban, debtor_other, card_last4, card_network, text, exchange)
			VALUES ('hash-main', 'k1', 'k1', 'BOOK', 0, 500, 'EUR', 'card', '2026-03-01', '', '', 'Corner Bakery', '', '', '', '', '', '1111', '', '[]', 'null')`,
		`INSERT INTO entry_categories (account, key, category) VALUES ('hash-main', 'k1', 13)`,
		`INSERT INTO notes (account, key, text) VALUES ('hash-main', 'k1', 'birthday')`,
		`INSERT INTO receipts (account, key, image, version) VALUES ('hash-main', 'k1', x'0102', 'v1')`,
		`INSERT INTO merchants (merchant, custom, category) VALUES ('corner bakery', 'The bakery', 2)`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	must(t, old.Close())

	s := open(t, dir)
	l := ledger(t, s)
	if len(l.Entries) != 1 || l.Entries[0].Category == nil || *l.Entries[0].Category != 13 {
		t.Fatalf("the pick on the entry is %+v", l.Entries)
	}
	if len(l.Merchants) != 1 || l.Merchants[0].Custom != "The bakery" || l.Merchants[0].CategoryID != 2 || l.Merchants[0].IncomeCategoryID != nil {
		t.Fatalf("the merchant is %+v", l.Merchants)
	}
	att := get[map[[2]string]model.Attachment](t)(s.Attachments(t.Context()))[[2]string{"hash-main", "k1"}]
	if len(att.Receipts) == 1 {
		att.Receipts[0].ID = 0 // drawn by chance
	}
	equal(t, att, model.Attachment{Note: "birthday", Receipts: []model.StoredReceipt{{Name: "Receipt", Size: 2}}})
	if c := categoryNamed(t, s, "salary"); c.ID != 13 || c.Income {
		t.Fatalf("the spending category changed: %+v", c)
	}
	if c := categoryNamed(t, s, "Salary (income)"); !c.Income {
		t.Fatalf("the new one is not an income category: %+v", c)
	}
	incomeCategory(t, s, "Interest")
}

func TestAPersonsExclusionIsKeptAndChangedByID(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shop", "BOOK", 100))
	e := onlyEntry(t, s)
	key := [2]string{e.Account, e.Key}
	if _, ok := ledger(t, s).Exclusions[key]; ok {
		t.Fatal("an entry nobody touched has a choice")
	}
	must(t, s.SetExcluded(t.Context(), e.ID(), true))
	equal(t, ledger(t, s).Exclusions, map[[2]string]bool{key: true})
	must(t, s.SetExcluded(t.Context(), e.ID(), false))
	equal(t, ledger(t, s).Exclusions, map[[2]string]bool{key: false})
	wantErr(t, s.SetExcluded(t.Context(), "no such purchase", true), model.ErrNotFound)
}

func TestAnExclusionFollowsAKeyThatTheBankSharedLater(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, entry("shared", "BOOK", 1000))
	must(t, s.SetExcluded(t.Context(), onlyEntry(t, s).ID(), true))
	read(t, s, id, entry("shared", "BOOK", 1000), entry("shared", "BOOK", 150))
	for _, e := range ledger(t, s).Entries {
		if e.Amount == 1000 && !ledger(t, s).Exclusions[[2]string{e.Account, e.Key}] {
			t.Fatalf("the exclusion stayed on the old key %q", e.Key)
		}
	}
	if n := len(ledger(t, s).Exclusions); n != 1 {
		t.Fatalf("%d choices, want 1", n)
	}
}

func excludedNow(t *testing.T, s *Store, e model.Entry) (excluded, set bool) {
	t.Helper()
	excluded, set = ledger(t, s).Exclusions[[2]string{e.Account, e.Key}]
	return excluded, set
}

func TestAnExclusionOnAHoldGoesToItsBookedTwinAndAcrossAParkedGap(t *testing.T) {
	t.Parallel()
	// The hold books under a new key at once.
	s, id := connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	must(t, s.SetExcluded(t.Context(), byAmount(t, s, 2000).ID(), true))
	read(t, s, id, meal("final", "BOOK", 2300, "2026-03-02", "Dinner incl. service"))
	if ex, set := excludedNow(t, s, entryKeyed(t, s, "final")); !ex || !set {
		t.Fatal("the booked purchase lost the exclusion")
	}

	// The hold leaves the list for a read, with nothing else of its own, and books later.
	s, id = connected(t)
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	must(t, s.SetExcluded(t.Context(), byAmount(t, s, 2000).ID(), true))
	read(t, s, id)
	if n := len(ledger(t, s).Exclusions); n != 0 {
		t.Fatalf("%d choices left on a key nobody has", n)
	}
	read(t, s, id, meal("final", "BOOK", 2000, "2026-03-03", "Dinner"))
	if ex, set := excludedNow(t, s, entryKeyed(t, s, "final")); !ex || !set {
		t.Fatal("the booked purchase lost the exclusion across the gap")
	}
}

func TestAPersonsIncludeChoiceAlsoCrossesTheGap(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	read(t, s, id, salaryIn("", "PDNG", 90000))
	must(t, s.SetExcluded(t.Context(), byAmount(t, s, 90000).ID(), false))
	read(t, s, id)
	read(t, s, id, salaryIn("pay", "BOOK", 90000))
	if ex, set := excludedNow(t, s, entryKeyed(t, s, "pay")); ex || !set {
		t.Fatalf("excluded %v, set %v; want a kept choice to include", ex, set)
	}
}

func TestPicksGoToTheListOfTheEntrysFlow(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	read(t, s, id, entry("shop", "BOOK", 100), salaryIn("pay", "BOOK", 90000))
	spend, pay := entryKeyed(t, s, "shop"), entryKeyed(t, s, "pay")
	salary := incomeCategory(t, s, "Salary")
	groceries := model.CategoryGroceries

	wantErr(t, s.SetPurchaseCategory(ctx, spend.ID(), salary), model.ErrWrongList)
	wantErr(t, s.SetPurchaseCategory(ctx, pay.ID(), groceries), model.ErrWrongList)
	wantErr(t, s.SetMerchantCategory(ctx, "Corner Bakery", &salary), model.ErrWrongList)
	wantErr(t, s.SetPayerCategory(ctx, "Example Employer", &groceries), model.ErrWrongList)
	missing := int64(999)
	wantErr(t, s.SetPayerCategory(ctx, "Example Employer", &missing), model.ErrNoCategory)

	// A pick on the money in sets the payer's default and leaves the shop column alone.
	must(t, s.SetPurchaseCategory(ctx, pay.ID(), salary))
	for _, m := range ledger(t, s).Merchants {
		if m.Merchant == "example employer" && (m.IncomeCategoryID == nil || *m.IncomeCategoryID != salary || m.CategoryID != 0) {
			t.Fatalf("payer is %+v", m)
		}
	}
	// Removing the income category leaves it uncategorised on both: the entry and the payer.
	must(t, s.RemoveCategory(ctx, salary))
	l := ledger(t, s)
	if got := entryKeyed(t, s, "pay").Category; got == nil || *got != 0 {
		t.Fatalf("entry category is %v", got)
	}
	for _, m := range l.Merchants {
		if m.IncomeCategoryID != nil {
			t.Fatalf("payer still has %d", *m.IncomeCategoryID)
		}
	}
}

func TestAShopDefaultPinsOnlySpendingAndRefundsAndAPayerDefaultOnlyIncome(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	ctx := t.Context()
	// One name on a purchase, a refund and money in.
	buy := entry("buy", "BOOK", 100)
	back := entry("back", "BOOK", 100)
	back.Credit = true
	back.Debtor, back.Creditor = model.Party{Name: "Corner Bakery"}, model.Party{}
	in := salaryIn("in", "BOOK", 100)
	in.Debtor, in.Creditor = model.Party{Name: "Corner Bakery"}, model.Party{}
	read(t, s, id, buy, back, in)

	groceries, salary := model.CategoryGroceries, incomeCategory(t, s, "Salary")
	must(t, s.SetMerchantCategory(ctx, "Corner Bakery", &groceries))
	if got := entryKeyed(t, s, "in").Category; got != nil {
		t.Fatalf("money in was pinned to %d by a shop default", *got)
	}
	for _, k := range []string{"buy", "back"} {
		if entryKeyed(t, s, k).Category == nil {
			t.Fatalf("%s was not pinned by the shop default", k)
		}
	}
	read(t, s, id, buy, back, in, entry("later", "BOOK", 200))

	must(t, s.SetPayerCategory(ctx, "Corner Bakery", &salary))
	if entryKeyed(t, s, "in").Category == nil {
		t.Fatal("money in was not pinned by the payer default")
	}
	if got := entryKeyed(t, s, "later").Category; got != nil {
		t.Fatalf("a purchase was pinned to %d by the payer default", *got)
	}
}

func TestAnExclusionOnAHoldSurvivesTheCleanupOfClaimsThatOnlyShowedACategory(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	groceries := model.CategoryGroceries
	must(t, s.SetMerchantCategory(t.Context(), "Harbour Grill", &groceries))
	read(t, s, id, meal("", "PDNG", 2000, "2026-03-01", "Dinner"))
	must(t, s.SetExcluded(t.Context(), byAmount(t, s, 2000).ID(), true))
	read(t, s, id)
	read(t, s, id, meal("final", "BOOK", 2000, "2026-03-03", "Dinner"))
	if ex, set := excludedNow(t, s, entryKeyed(t, s, "final")); !ex || !set {
		t.Fatal("the booked purchase lost the exclusion")
	}
}

func TestAnExclusionOnAHoldListedBesideItsBookedTwinGoesToTheTwin(t *testing.T) {
	t.Parallel()
	s, id := connected(t)
	hold, twin := meal("", "PDNG", 2000, "2026-03-01", "Dinner"), meal("final", "BOOK", 2000, "2026-03-01", "Dinner")
	read(t, s, id, hold)
	must(t, s.SetExcluded(t.Context(), byAmount(t, s, 2000).ID(), true))
	read(t, s, id, hold, twin)
	read(t, s, id, twin)
	if ex, set := excludedNow(t, s, entryKeyed(t, s, "final")); !ex || !set {
		t.Fatal("the twin lost the exclusion")
	}
}

func TestMigratingNeverFailsWhenTheSuffixedIncomeNameIsTakenToo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, databaseFile)
	must(t, private(path))
	old, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	must(t, err)
	must(t, (&Store{dir: dir, db: old}).migrate(t.Context(), versions[:6]))
	for _, name := range []string{"Salary", "Salary (income)", "salary (income 2)", "BUDGET ALLOWANCE"} {
		_, err := old.Exec(`INSERT INTO categories (name, icon) VALUES (?, 'tag')`, name)
		must(t, err)
	}
	must(t, old.Close())

	s := open(t, dir)
	for name, allowance := range map[string]bool{
		"Salary (income 3)": false, "Budget allowance (income)": true,
		"Interest": false, "Gifts": false, "Other income": false,
	} {
		c := incomeCategory(t, s, name)
		var flag bool
		must(t, s.db.QueryRow(`SELECT allowance FROM categories WHERE id = ?`, c).Scan(&flag))
		if flag != allowance {
			t.Fatalf("%q allowance is %v", name, flag)
		}
	}
	var n int
	must(t, s.db.QueryRow(`SELECT count(*) FROM categories WHERE income = 1`).Scan(&n))
	if n != 5 {
		t.Fatalf("%d income categories, want 5", n)
	}
}
