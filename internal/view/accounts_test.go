package view

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// manyAccounts is a household whose admin has the shared account, and others of every sort that only they see.
func manyAccounts(t *testing.T) (*home, int64) {
	t.Helper()
	h, _ := oneAccount(t, "2027-04-20T12:00:00Z", 10000)
	of := func(hash string, kind model.AccountKind, currency, iban string) model.Account {
		a := account(hash, hash, iban)
		a.Kind, a.Currency = kind, currency
		return a
	}
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90),
		of("saved", model.AccountSavings, "USD", "IE29AIBK93115212340001"),
		of("card", model.AccountCard, "EUR", "IE29AIBK93115212340002"),
		of("loan", model.AccountLoan, "EUR", "IE29AIBK93115212340003"),
		of("wallet", model.AccountCurrent, "", ""),
		of("francs", model.AccountCurrent, "CHF", ""),
		of("dark", model.AccountCurrent, "EUR", ""))
	h.read(conn,
		counted("saved", 5000), counted("card", -700), counted("loan", -90000), counted("wallet", 1), counted("francs", 100),
		model.AccountRead{Account: "dark", State: model.AccountOpen, NoBalance: true})
	h.with(dayRates{day: "2027-04-20"})
	holding(h, model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "EUR", Amount: 250, SetOn: "2027-04-20"})
	return h, conn
}

func TestTheAccountsTotalLeavesOutAndNamesWhatItCannotKnow(t *testing.T) {
	t.Parallel()
	h, _ := manyAccounts(t)
	got, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	// 100.00 shared and 50.00 dollars at 450/500, then the 2.50 in the drawer.
	if got.Currency.Code != "EUR" || got.Banks != 14500 || got.Kept != 250 || *got.Have != 14750 {
		t.Errorf("have %d = %d at banks + %d kept, in %s", *got.Have, got.Banks, got.Kept, got.Currency.Code)
	}
	want := []model.LeftOut{{ID: "wallet", Name: "wallet", Why: "currencies"}, {ID: "francs", Name: "francs", Why: "no-rate"}, {ID: "dark", Name: "dark", Why: "no-balance"}}
	if !reflect.DeepEqual(got.LeftOut, want) {
		t.Errorf("left out %+v", got.LeftOut)
	}
	rows := map[string]model.AccountRow{}
	for _, a := range got.Accounts {
		rows[a.ID] = a
	}
	if dark, wallet := rows["dark"], rows["wallet"]; dark.Balance != nil || wallet.Balance != nil || dark.Kind != "pocket" || rows["saved"].Kind != "savings" || rows["main"].Kind != "current" {
		t.Errorf("unknown balances %v %v, kinds %q %q %q", dark.Balance, wallet.Balance, dark.Kind, rows["saved"].Kind, rows["main"].Kind)
	}
	if card := rows["card"]; card.Balance == nil || *card.Balance != -700 || card.Ending != "0002" || card.Bank != "Sample Bank" {
		t.Errorf("the card shows %+v", card)
	}
	if got.Oldest == nil || got.Oldest.Format(time.RFC3339) != "2027-04-20T12:00:00Z" || got.Prices != "off" {
		t.Errorf("oldest %v, prices %q", got.Oldest, got.Prices)
	}
}

func TestACardIsOwedInTheChosenCurrencyAndIsNoMoneyHad(t *testing.T) {
	t.Parallel()
	h, _ := manyAccounts(t)
	card := func(currency string) (model.AccountRow, model.AccountsPage) {
		h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Currency: &currency}))
		page, err := h.Accounts(t.Context(), h.alex)
		h.must(err)
		return page.Accounts[slices.IndexFunc(page.Accounts, func(a model.AccountRow) bool { return a.ID == "card" })], page
	}
	if own, _ := card(""); own.Converted != nil {
		t.Errorf("in its own currency the card is converted to %d", *own.Converted)
	}
	// 7.00 euros owed, at 500 tenge and at 450 tenge a dollar.
	for currency, want := range map[string]model.Cents{"KZT": -3500, "USD": -778} {
		got, page := card(currency)
		if got.Converted == nil || *got.Converted != want || got.Owes == nil || *got.Owes != -want || got.Worth != nil || got.Why != nil || *got.Balance != -700 {
			t.Errorf("in %s the card shows %+v", currency, got)
		}
		if slices.ContainsFunc(page.LeftOut, func(l model.LeftOut) bool { return l.ID == "card" }) {
			t.Errorf("in %s the card is left out", currency)
		}
	}
}

func TestAnAccountSaysWhenItsFigureCanNoLongerBeTrusted(t *testing.T) {
	t.Parallel()
	h, _ := manyAccounts(t)
	trouble := func() model.Trouble {
		a, err := h.Account(t.Context(), h.alex, "saved")
		h.must(err)
		if a.Trouble == nil {
			return ""
		}
		return *a.Trouble
	}
	for _, c := range []struct {
		later time.Duration
		want  model.Trouble
	}{{24 * time.Hour, ""}, {25 * time.Hour, model.TroubleOld}, {91 * 24 * time.Hour, model.TroubleEnded}} {
		h.now = time.Date(2027, 4, 20, 12, 0, 0, 0, time.UTC).Add(c.later)
		if got := trouble(); got != c.want {
			t.Errorf("after %s: %q, want %q", c.later, got, c.want)
		}
	}
}

func TestAnAccountIsShownOnlyToThoseWhoMaySeeIt(t *testing.T) {
	t.Parallel()
	h, _ := manyAccounts(t)
	h.must(h.store.SetViewers(t.Context(), h.alex, "saved", []int64{h.sam.ID}))
	got, err := h.Accounts(t.Context(), h.sam)
	h.must(err)
	var ids []string
	for _, a := range got.Accounts {
		ids = append(ids, a.ID)
		if a.Mine || a.Viewers != nil || a.Owner != h.alex.ID {
			t.Errorf("Sam is told of %s: mine %v, viewers %v", a.ID, a.Mine, a.Viewers)
		}
	}
	if !slices.Equal(ids, []string{"main", "saved"}) || len(got.Assets) != 0 || len(got.LeftOut) != 0 {
		t.Errorf("Sam sees %v, %d things, left out %v", ids, len(got.Assets), got.LeftOut)
	}
	one, err := h.Account(t.Context(), h.sam, "saved")
	h.must(err)
	mine, err := h.Account(t.Context(), h.alex, "saved")
	h.must(err)
	if one.People != nil || len(mine.People) != 2 || !slices.Equal(mine.Viewers, []int64{h.sam.ID}) {
		t.Errorf("people for Sam %v; for Alex %v, ticked %v", one.People, mine.People, mine.Viewers)
	}
	for _, id := range []string{"card", "no-such-account"} {
		if _, err := h.Account(t.Context(), h.sam, id); !errors.Is(err, model.ErrNotFound) {
			t.Errorf("%s: %v", id, err)
		}
		if _, err := h.AccountEntries(t.Context(), h.sam, id, ""); !errors.Is(err, model.ErrNotFound) {
			t.Errorf("entries of %s: %v", id, err)
		}
	}
}

// on is a card purchase on an account.
func on(account string, day model.Date, amount model.Cents) model.Entry {
	e := bought(day, "1111", amount)
	e.Account, e.Currency = account, "USD"
	return e
}

func TestAStatementComesInWholeDaysNewestFirst(t *testing.T) {
	t.Parallel()
	h, conn := manyAccounts(t)
	var entries []model.Entry
	for i := range 150 {
		entries = append(entries, on("saved", "2027-04-19", model.Cents(1000+i)), on("saved", "2027-04-18", model.Cents(2000+i)))
	}
	pending := on("saved", "2027-04-19", 5)
	pending.Status = model.StatusPending
	entries = append(entries, pending, on("saved", "2027-03-01", 7))
	h.read(conn, counted("saved", 5000, entries...))

	got, err := h.AccountEntries(t.Context(), h.alex, "saved", "")
	h.must(err)
	first, last := got.Entries[0], got.Entries[len(got.Entries)-1]
	if len(got.Entries) != 301 || !got.More || !first.Pending || first.Signed != -5 || last.Date != "2027-04-18" || got.Currency.Code != "USD" || !first.Private {
		t.Errorf("%d entries, more %v, first %+v, last on %s, in %s", len(got.Entries), got.More, first, last.Date, got.Currency.Code)
	}
	rest, err := h.AccountEntries(t.Context(), h.alex, "saved", last.Date)
	h.must(err)
	if len(rest.Entries) != 1 || rest.More || rest.Entries[0].Signed != -7 {
		t.Errorf("older: %+v, more %v", rest.Entries, rest.More)
	}
	// Another's account goes back as far as the look-back does.
	h.must(h.store.SetViewers(t.Context(), h.alex, "saved", []int64{h.sam.ID}))
	old, err := h.AccountEntries(t.Context(), h.sam, "saved", last.Date)
	h.must(err)
	if len(old.Entries) != 0 || old.More {
		t.Errorf("Sam sees %+v beyond the month", old.Entries)
	}
}

func TestATransferIsNamedByAnAccountAndNeverGivesItsNumber(t *testing.T) {
	t.Parallel()
	h, conn := manyAccounts(t)
	out := on("saved", "2027-04-19", 900)
	out.Kind, out.Card, out.Creditor = model.EntryTransfer, model.Card{}, model.Party{Name: holder, IBAN: "IE29AIBK93115212340002"}
	out.Text = []string{"Transfer of savings"}
	in := model.Entry{Account: "saved", Reference: "in", Status: model.StatusBooked, Credit: true, Amount: 300, Currency: "USD", Kind: model.EntryTransfer, BookingDate: "2027-04-18", Debtor: model.Party{Name: "Example Employer"}}
	h.read(conn, counted("saved", 5000, out, in))
	got, err := h.AccountEntries(t.Context(), h.alex, "saved", "")
	h.must(err)
	sent, received := got.Entries[0], got.Entries[1]
	if sent.Name != "To card" || sent.Kind != model.KindMove || !sent.Excluded || sent.IBAN != "" || sent.Signed != -900 || sent.Account != "saved" {
		t.Errorf("the transfer shows %+v", sent)
	}
	if received.Name != "Example Employer" || received.Signed != 300 {
		t.Errorf("the money in shows %+v", received)
	}
}

func TestAStatementShowsTheHouseholdsCategoryAndItsOwnPick(t *testing.T) {
	t.Parallel()
	h, conn := manyAccounts(t)
	_, _, err := h.CreateRule(t.Context(), h.alex, model.RuleDraft{Contains: "grocer", Band: model.BandAny, Category: model.CategoryEatingOut})
	h.must(err)
	first := on("saved", "2027-04-19", 100)
	second := on("saved", "2027-04-18", 200)
	h.read(conn, counted("saved", 5000, first, second))
	got, err := h.AccountEntries(t.Context(), h.alex, "saved", "")
	h.must(err)
	h.must(h.store.SetPurchaseCategoryOnly(t.Context(), got.Entries[1].ID, 0, model.SourceHand))
	got, err = h.AccountEntries(t.Context(), h.alex, "saved", "")
	h.must(err)
	if ruled, picked := got.Entries[0], got.Entries[1]; ruled.CategoryID != model.CategoryEatingOut || ruled.CategorySet != "rule" || picked.CategoryID != 0 || picked.CategorySet != "person" {
		t.Errorf("shown as %q (%s) and %q (%s)", ruled.Category, ruled.CategorySet, picked.Category, picked.CategorySet)
	}
}

func TestACountedAccountsStatementShowsWhatTheBudgetShowsAndWhatItLeavesOut(t *testing.T) {
	t.Parallel()
	h, first := oneAccount(t, "2027-04-20T12:00:00Z", 10000, bought("2027-04-19", "2222", 100), bought("2027-04-01", "2222", 200))
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackFrom = "2027-04-10" }))
	got, err := h.AccountEntries(t.Context(), h.alex, "main", "")
	h.must(err)
	if len(got.Entries) != 2 || got.Entries[0].By != h.sam.ID || got.Entries[0].Private || got.Entries[1].Date != "2027-04-01" || got.Entries[1].Signed != -200 {
		t.Errorf("the owner sees %+v", got.Entries)
	}
	mine, err := h.AccountEntries(t.Context(), h.sam, "main", "")
	h.must(err)
	if len(mine.Entries) != 1 {
		t.Errorf("a member sees %d rows from before the tracking start on", len(mine.Entries))
	}

	// Only the budget's rows know that money sent to another counted account never left the household.
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("second", "Second", "IE29AIBK93115212340001"))
	h.count("main", "second")
	move := bought("2027-04-18", "", 300)
	move.Kind, move.Card, move.Creditor = model.EntryTransfer, model.Card{}, model.Party{Name: holder, IBAN: "IE29AIBK93115212340001"}
	h.read(conn, counted("second", 1))
	h.read(first, counted("main", 10000, move))
	got, err = h.AccountEntries(t.Context(), h.alex, "main", "")
	h.must(err)
	i := slices.IndexFunc(got.Entries, func(e model.AccountEntry) bool { return e.Signed == -300 })
	if i < 0 || got.Entries[i].Kind != model.KindMove || !got.Entries[i].Excluded {
		t.Errorf("the move to the other account shows as %+v", got.Entries)
	}
}

func TestAnAccountIsNamedWithoutWhatTheAppAddedToItsLabel(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T12:00:00Z")
	of := func(hash, label, currency, iban string) model.Account {
		a := account(hash, label, iban)
		a.Currency = currency
		return a
	}
	pocket := of("pocket", "Budget, Savings, EUR", "EUR", "")
	pocket.Kind = model.AccountSavings
	second := of("second", "Budget, Savings, EUR (2)", "EUR", "")
	second.Kind = model.AccountSavings
	// The bank's own name ends in a type word, and the account is of no kind the bank named.
	house := of("house", "House, Savings, EUR", "EUR", "")
	house.Kind = ""
	tin := of("tin", "Tin, Cash, EUR", "EUR", "")
	tin.Kind = ""
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90),
		of("main", "Main account, Current, EUR, ending 5678", "EUR", "IE29AIBK93115212345678"),
		pocket,
		second, house, tin,
		of("unnamed", "Current, EUR, ending 0000", "EUR", "IE29AIBK93115212340000"),
		of("own", "Rent, Flat 2", "EUR", ""),
		of("bare", "EUR, ending 0001", "EUR", "IE29AIBK93115212340001"))
	h.count("main")
	e := on("main", "2027-04-19", 100)
	e.Currency = "EUR"
	private := on("second", "2027-04-18", 200)
	private.Currency = "EUR"
	h.read(conn, counted("main", 1, e), counted("second", 1, private))
	got, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	names := map[string]string{}
	for _, a := range got.Accounts {
		names[a.ID] = a.Name
		if a.ID == "pocket" && a.Kind != "pocket" {
			t.Errorf("the account with no number is %q", a.Kind)
		}
	}
	want := map[string]string{"main": "Main account", "pocket": "Budget", "second": "Budget (2)", "unnamed": "Current", "own": "Rent, Flat 2", "bare": "Account", "house": "House, Savings", "tin": "Tin"}
	if !maps.Equal(names, want) {
		t.Errorf("named %q", names)
	}
	one, err := h.Account(t.Context(), h.alex, "main")
	h.must(err)
	entries, err := h.AccountEntries(t.Context(), h.alex, "main", "")
	h.must(err)
	found, err := h.Search(t.Context(), h.alex, model.SearchQuery{})
	h.must(err)
	if one.Name != "Main account" || entries.Entries[0].Account != "Main account" || found.Rows[1].Account != "Budget (2)" {
		t.Errorf("one account %q, its entry %q, found %q", one.Name, entries.Entries[0].Account, found.Rows[1].Account)
	}
	if shared := found.Rows[0].Account; shared != "Main account" {
		t.Errorf("search finds the budget's row in %q", shared)
	}
	// Away from search the budget's own rows keep the whole label.
	list, err := h.Purchase(t.Context(), h.alex, found.Rows[0].ID)
	h.must(err)
	if label := list.Purchases[0].Account; label != "Main account, Current, EUR, ending 5678" {
		t.Errorf("by id the budget's row is of %q", label)
	}
}

func TestABalanceTooLargeForThePageIsLeftOutAndNamed(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-04-20T12:00:00Z", model.MaxFigure+1)
	got, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	if want := []model.LeftOut{{ID: "main", Name: "Main account", Why: "too-large"}}; *got.Have != 0 || !reflect.DeepEqual(got.LeftOut, want) {
		t.Errorf("they have %d, left out %+v", *got.Have, got.LeftOut)
	}
}

// sent is a bank transfer out of an account, or into it for an amount below 0.
func sent(account string, day model.Date, amount model.Cents, text string, other model.Party) model.Entry {
	e := model.Entry{Account: account, Reference: fmt.Sprintf("%s-%s-%d", account, day, amount), Status: model.StatusBooked,
		Amount: max(amount, -amount), Credit: amount < 0, Currency: "EUR", Kind: model.EntryTransfer, BookingDate: day, Text: []string{text}}
	if e.Credit {
		e.Debtor = other
	} else {
		e.Creditor = other
	}
	return e
}

// threePockets is a household whose admin moves money from a private account to the counted one and to two other
// private ones. Sam is ticked on the first private one alone.
func threePockets(t *testing.T) *home {
	t.Helper()
	h, main := oneAccount(t, "2027-04-20T12:00:00Z", 100000)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("budget", "Budget", "IE29AIBK93115212340001"),
		account("trips", "Trips", "IE29AIBK93115212340002"), account("spare", "Spare", ""))
	h.read(main, counted("main", 100000, sent("main", "2027-04-19", -63000, "Top-up", model.Party{})))
	h.read(conn, counted("budget", 5000,
		sent("budget", "2027-04-19", 63000, "To Main account", model.Party{}),
		sent("budget", "2027-04-18", 50000, "Sent on", model.Party{Name: holder, IBAN: "IE29AIBK93115212340002"}),
		sent("budget", "2027-04-17", 7000, "Own name", model.Party{Name: holder}),
		sent("budget", "2027-04-16", 1200, "Paid a friend", model.Party{Name: "Jamie Example"})),
		counted("trips", 1), counted("spare", 1, sent("spare", "2027-04-17", -7000, "From me", model.Party{Name: holder})))
	h.must(h.store.SetViewers(t.Context(), h.alex, "budget", []int64{h.sam.ID}))
	return h
}

func TestMoneyMovedBetweenAccountsSeenIsNoSpending(t *testing.T) {
	t.Parallel()
	h := threePockets(t)
	moves := func(p model.Person) map[string]bool {
		got, err := h.AccountEntries(t.Context(), p, "budget", "")
		h.must(err)
		out := map[string]bool{}
		for _, e := range got.Entries {
			if e.Kind == model.KindMove {
				if !e.Excluded || e.ExcludedBy != model.ExcludedApp || e.By != 0 {
					t.Errorf("a move shows as %+v", e)
				}
				out[e.Name] = e.Theirs
			}
		}
		return out
	}
	if got, want := moves(h.alex), map[string]bool{"To Main account": false, "To Trips": false, "To Spare": false}; !maps.Equal(got, want) {
		t.Errorf("Alex's moves %v", got)
	}
	// Sam sees the counted account and no other side of the rest.
	if got, want := moves(h.sam), map[string]bool{"To Main account": true}; !maps.Equal(got, want) {
		t.Errorf("Sam's moves, and whether neither side is Sam's: %v", got)
	}
	if got := h.search(h.alex, model.SearchQuery{}); got.Total != 1200 || got.Count != 6 {
		t.Errorf("Alex finds %d rows, %d spent", got.Count, got.Total)
	}
	if got := h.search(h.sam, model.SearchQuery{}); got.Total != 58200 {
		t.Errorf("Sam finds %d spent", got.Total)
	}
	row := h.search(h.alex, model.SearchQuery{Text: "Sent on"}).Rows[0]
	byID, err := h.Purchase(t.Context(), h.alex, row.ID)
	h.must(err)
	if got := byID.Purchases[0]; got.Kind != model.KindMove || got.Theirs {
		t.Errorf("by id %+v", got)
	}
	if spent := h.period(h.alex, 0).Period.Spent; spent != 0 {
		t.Errorf("the shared budget spent %d", spent)
	}
}

func TestAMoveIsNamedByTheOtherAccountOnlyForThoseWhoMaySeeIt(t *testing.T) {
	t.Parallel()
	h, main := oneAccount(t, "2027-04-20T12:00:00Z", 100000)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90),
		account("trips", "Trips", "IE29AIBK93115212340002"), account("spare", "Spare", "IE29AIBK93115212340003"))
	h.read(main, counted("main", 100000,
		sent("main", "2027-04-19", 500, "Put by", model.Party{Name: holder, IBAN: "IE29AIBK93115212340002"}),
		sent("main", "2027-04-18", -300, "Fetched", model.Party{Name: holder, IBAN: "IE29AIBK93115212340003"})))
	h.read(conn, counted("trips", 1), counted("spare", 1))
	h.must(h.store.SetViewers(t.Context(), h.alex, "spare", []int64{h.sam.ID}))

	// A move's name is the same wherever the row is shown, and names no account the person may not see.
	check := func(p model.Person, want map[string]string) {
		t.Helper()
		statement, err := h.AccountEntries(t.Context(), p, "main", "")
		h.must(err)
		rows := []model.Purchase{}
		for _, e := range statement.Entries {
			rows = append(rows, e.Purchase)
		}
		for _, row := range h.search(p, model.SearchQuery{}).Rows {
			byID, err := h.Purchase(t.Context(), p, row.ID)
			h.must(err)
			rows = append(rows, row, byID.Purchases[0])
		}
		for _, row := range rows {
			if name := want[row.Merchant]; row.Name != name {
				t.Errorf("%d reads %q for %q, want %q", p.ID, row.Name, row.Merchant, name)
			}
			if named := row.Name != row.Merchant; named != (row.MoveName != "") || named && row.MoveName != row.Name {
				t.Errorf("%d: %q has the move name %q", p.ID, row.Name, row.MoveName)
			}
		}
	}
	check(h.alex, map[string]string{"Put by": "To Trips", "Fetched": "From Spare"})
	check(h.sam, map[string]string{"Put by": "Put by", "Fetched": "From Spare"})

	// A name the household gave wins.
	h.must(h.store.RenameMerchant(t.Context(), "Put by", "Holiday jar"))
	statement, err := h.AccountEntries(t.Context(), h.alex, "main", "")
	h.must(err)
	if got := statement.Entries[0]; got.Name != "Holiday jar" || got.MoveName != "" {
		t.Errorf("renamed, it reads %q with the move name %q", got.Name, got.MoveName)
	}
}

func TestANameNeverTellsOfAnAccountThatMayNotBeSeen(t *testing.T) {
	t.Parallel()
	h, main := oneAccount(t, "2027-04-20T12:00:00Z", 10000)
	of := func(hash, label string) model.Account { return account(hash, label, "") }
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90),
		of("first", "Budget, EUR"), of("second", "Budget, EUR (2)"), of("joint", "Joint, EUR"), of("counts", "Joint, EUR (2)"))
	h.count("main", "counts")
	h.read(conn, counted("counts", 1, sent("counts", "2027-04-19", 100, "Rent", model.Party{Name: "Example Lettings"})),
		counted("first", 1), counted("second", 1, sent("second", "2027-04-18", 200, "Gas", model.Party{Name: "Example Gas"})))
	h.read(main, counted("main", 10000))
	h.must(h.store.SetViewers(t.Context(), h.alex, "second", []int64{h.sam.ID}))
	named := func(p model.Person) []string {
		page, err := h.Accounts(t.Context(), p)
		h.must(err)
		var out []string
		for _, a := range page.Accounts {
			if a.ID == "second" || a.ID == "counts" {
				out = append(out, a.Name)
			}
		}
		one, err := h.Account(t.Context(), p, "second")
		h.must(err)
		entries, err := h.AccountEntries(t.Context(), p, "second", "")
		h.must(err)
		out = append(out, one.Name, entries.Entries[0].Account)
		for _, row := range h.search(p, model.SearchQuery{}).Rows {
			out = append(out, row.Account)
		}
		out = append(out, h.purchases(p).Purchases[0].Account)
		return append(out, h.period(p, 0).Accounts...)
	}
	if got, want := named(h.sam), []string{"Budget", "Joint", "Budget", "Budget", "Joint", "Budget", "Joint", "Main account", "Joint"}; !slices.Equal(got, want) {
		t.Errorf("Sam reads %q", got)
	}
	if got, want := named(h.alex), []string{"Budget (2)", "Joint (2)", "Budget (2)", "Budget (2)", "Joint (2)", "Budget (2)", "Joint (2)", "Main account", "Joint (2)"}; !slices.Equal(got, want) {
		t.Errorf("Alex reads %q", got)
	}
}

func TestAPrivateRowIsItsOwnersUnlessACardSaysOtherwise(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-04-20T12:00:00Z", 10000)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("budget", "Budget", ""))
	name := "Sam"
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Name: &name, Pays: []model.WayOwner{{Way: model.Way{Kind: model.WayTransfer}, Person: h.sam.ID}}}))
	card := bought("2027-04-18", "2222", 100)
	card.Account = "budget"
	h.read(conn, counted("budget", 1, card, sent("budget", "2027-04-19", 200, "Gas", model.Party{Name: "Example Gas"})))
	got, err := h.AccountEntries(t.Context(), h.alex, "budget", "")
	h.must(err)
	if got.Entries[0].By != h.alex.ID || got.Entries[1].By != h.sam.ID {
		t.Errorf("paid by %d and %d", got.Entries[0].By, got.Entries[1].By)
	}
}

func TestAnAccountTheBankNoLongerGivesIsNamedBesideTheTotal(t *testing.T) {
	t.Parallel()
	h, conn := manyAccounts(t)
	h.must(h.store.SetViewers(t.Context(), h.alex, "card", []int64{h.sam.ID}))
	a := account("saved", "saved", "IE29AIBK93115212340001")
	a.Currency, a.Kind = "USD", model.AccountSavings
	h.approve(conn, "Sample Bank", h.now.AddDate(0, 0, 90), a)
	got, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	var gone []string
	for _, one := range got.LeftOut {
		if one.Why == model.WhyGone {
			gone = append(gone, one.ID)
		}
	}
	if !slices.Equal(gone, []string{"card", "loan", "wallet", "francs", "dark"}) || len(got.Accounts) != 2 || *got.Have != 14750 || *got.Owed != 0 {
		t.Errorf("gone %v, %d rows, have %d, owed %d", gone, len(got.Accounts), *got.Have, *got.Owed)
	}
	sams, err := h.Accounts(t.Context(), h.sam)
	h.must(err)
	if want := []model.LeftOut{{ID: "card", Name: "card", Why: model.WhyGone}}; !reflect.DeepEqual(sams.LeftOut, want) {
		t.Errorf("Sam is told of %+v", sams.LeftOut)
	}
}

func TestARowSaysWhichLineOfOnesOwnPlanItTicks(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-04-20T12:00:00Z", 10000)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("budget", "Budget", ""))
	h.read(conn, counted("budget", 1,
		sent("budget", "2027-04-05", 80000, "Rent April", model.Party{Name: "Example Lettings"}),
		sent("budget", "2027-04-04", 1200, "Lunch", model.Party{Name: "Jamie Example"})))
	h.must(h.store.SetViewers(t.Context(), h.alex, "budget", []int64{h.sam.ID}))
	h.planLines(h.alex, monthlyLine("Rent", "budget", 5, 80000))
	lines := func(p model.Person) []string {
		got, err := h.AccountEntries(t.Context(), p, "budget", "")
		h.must(err)
		var out []string
		for _, e := range got.Entries {
			out = append(out, e.PlanLine)
		}
		return out
	}
	if got := lines(h.alex); !slices.Equal(got, []string{"Rent", ""}) {
		t.Errorf("Alex's rows tick %q", got)
	}
	if got := lines(h.sam); !slices.Equal(got, []string{"", ""}) {
		t.Errorf("Sam's rows tick %q", got)
	}
}

func TestAPendingRowSaysWhichPlanLineItTicks(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-04-20T12:00:00Z", 10000)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("budget", "Budget", ""))
	rent := sent("budget", "2027-04-05", 80000, "Rent April", model.Party{Name: "Example Lettings"})
	rent.Status = model.StatusPending
	h.read(conn, counted("budget", 1, rent))
	h.planLines(h.alex, monthlyLine("Rent", "budget", 5, 80000))
	got, err := h.AccountEntries(t.Context(), h.alex, "budget", "")
	h.must(err)
	if len(got.Entries) != 1 || got.Entries[0].PlanLine != "Rent" {
		t.Errorf("got %+v", got.Entries)
	}
}

func TestAStatementSaysFromWhenALookBackLetsItBeSeen(t *testing.T) {
	t.Parallel()
	h, conn := manyAccounts(t)
	h.must(h.store.SetViewers(t.Context(), h.alex, "saved", []int64{h.sam.ID}))
	h.must(h.store.SetViewers(t.Context(), h.alex, "francs", []int64{h.sam.ID}))
	// "saved" has a row the month's look-back hides, "francs" none at all: both say the same day.
	h.read(conn, counted("saved", 5000, on("saved", "2027-01-10", 500)), counted("francs", 100))
	since := func(p model.Person, id string, before model.Date) model.Date {
		got, err := h.AccountEntries(t.Context(), p, id, before)
		h.must(err)
		return got.Since
	}
	day := since(h.sam, "saved", "")
	if day == "" || day <= "2027-01-10" || since(h.sam, "francs", "") != day || since(h.sam, "saved", "2027-01-01") != day {
		t.Errorf("Sam sees from %q, %q and %q", day, since(h.sam, "francs", ""), since(h.sam, "saved", "2027-01-01"))
	}
	if got := since(h.sam, "main", ""); got == "" {
		t.Error("the counted account says no day to Sam")
	}
	if got := since(h.alex, "saved", ""); got != "" {
		t.Errorf("the owner is told of a first day, %q", got)
	}
	// A look-back does not cut what is one's own.
	h.must(h.store.GiveAccount(t.Context(), h.alex, "saved", h.sam.ID))
	if got := since(h.sam, "saved", ""); got != "" {
		t.Errorf("Sam, its owner, is told of a first day, %q", got)
	}
	h.must(h.store.SetViewers(t.Context(), h.sam, "saved", []int64{h.alex.ID}))
	if got := since(h.alex, "saved", ""); got != "" {
		t.Errorf("with no look-back Alex is told of a first day, %q", got)
	}
}

func TestAnAccountSaysWhomItMayBeGivenTo(t *testing.T) {
	t.Parallel()
	h, _ := manyAccounts(t)
	to := func(p model.Person, id string) (ids []int64) {
		a, err := h.Account(t.Context(), p, id)
		h.must(err)
		for _, f := range a.GiveTo {
			ids = append(ids, f.ID)
		}
		return ids
	}
	if got := to(h.alex, "saved"); !slices.Equal(got, []int64{h.sam.ID}) {
		t.Errorf("the admin may give it to %v", got)
	}
	if got := to(h.sam, "main"); got != nil {
		t.Errorf("one who does not own it may give it to %v", got)
	}
	h.must(h.store.GiveAccount(t.Context(), h.alex, "saved", h.sam.ID))
	if got := to(h.sam, "saved"); !slices.Equal(got, []int64{h.alex.ID}) {
		t.Errorf("the member may give it to %v", got)
	}
}

func TestAnAccountNeverReadSaysSoAndNothingOfItsAge(t *testing.T) {
	t.Parallel()
	h, conn := manyAccounts(t)
	h.approve(conn, "Sample Bank", h.now.AddDate(0, 0, 90),
		account("new", "new", "IE29AIBK93115212341111"), account("dark", "dark", ""))
	for _, later := range []time.Duration{0, 91 * 24 * time.Hour} {
		h.now = time.Date(2027, 4, 20, 12, 0, 0, 0, time.UTC).Add(later)
		got, err := h.Account(t.Context(), h.alex, "new")
		h.must(err)
		var trouble, want model.Trouble
		if got.Trouble != nil {
			trouble = *got.Trouble
		}
		if later > 0 {
			want = model.TroubleEnded
		}
		if got.Why == nil || *got.Why != model.WhyNotRead || got.Balance != nil || trouble != want {
			t.Errorf("after %s: why %v, balance %v, trouble %q", later, got.Why, got.Balance, trouble)
		}
		// One that was read, but gave no balance, is told apart.
		dark, err := h.Account(t.Context(), h.alex, "dark")
		h.must(err)
		if dark.Why == nil || *dark.Why != model.WhyNoBalance {
			t.Errorf("after %s: the one read without a balance says %v", later, dark.Why)
		}
		page, err := h.Accounts(t.Context(), h.alex)
		h.must(err)
		if !slices.Contains(page.LeftOut, model.LeftOut{ID: "new", Name: "new", Why: model.WhyNotRead}) {
			t.Errorf("after %s: left out %+v", later, page.LeftOut)
		}
	}
}

// A change of the tick forgets what was read, which a bank whose access has ended cannot be asked for again.
func TestAnAccountTickedAfterItsBanksAccessEndedStillSaysSo(t *testing.T) {
	t.Parallel()
	h, _ := manyAccounts(t)
	h.now = h.now.AddDate(0, 0, 91)
	h.count("main", "dark")
	got, err := h.Account(t.Context(), h.alex, "dark")
	h.must(err)
	if got.Trouble == nil || *got.Trouble != model.TroubleEnded || got.Why == nil || *got.Why != model.WhyNotRead {
		t.Errorf("why %v, trouble %v", got.Why, got.Trouble)
	}
}

// dayOfMonth gives a rate that says which day it was asked for: a hundred times the day of the month.
type dayOfMonth struct{}

func (dayOfMonth) Wake() {}

func (dayOfMonth) Rate(_ context.Context, _, _ string, day model.Date) (model.Rate, error) {
	n, err := strconv.Atoi(string(day[8:]))
	return model.Rate{Value: float64(100 * n), Day: day}, err
}

func TestAnAccountsRowsAreWorthWhatTheBudgetsPagesSayInOnesOwnCurrency(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-04-20T12:00:00Z", 10000, bought("2027-04-19", "1111", 700), bought("2027-04-06", "1111", 300))
	h.setBudget(model.Rhythm{Every: model.Weekly, Day: 1})
	h.with(dayOfMonth{})
	currency := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Currency: &currency}))
	rows, err := h.AccountEntries(t.Context(), h.alex, "main", "")
	h.must(err)
	var shown []model.Cents
	for _, ago := range []int{0, 2} {
		page, err := h.Period(t.Context(), h.alex, ago)
		h.must(err)
		for _, d := range page.Period.Days {
			for _, p := range d.Purchases {
				shown = append(shown, p.Amount)
			}
		}
	}
	var worth []model.Cents
	for _, e := range rows.Entries {
		if e.Worth == nil {
			t.Fatalf("no worth for the row of %s", e.Date)
		}
		worth = append(worth, *e.Worth)
	}
	// 7.00 at today's rate of 2000, and 3.00 at the 1100 of the last day of its week, the 11th.
	if want := []model.Cents{14000, 3300}; !slices.Equal(worth, want) || !slices.Equal(shown, want) {
		t.Errorf("the statement says %v, the budget's pages %v, want %v", worth, shown, want)
	}
}

func TestAnAccountsRowsHaveNoWorthWithoutARateOrInItsOwnCurrency(t *testing.T) {
	t.Parallel()
	h, conn := manyAccounts(t)
	francs := on("francs", "2027-04-19", 100)
	francs.Currency = "CHF"
	euros := on("card", "2027-04-19", 500)
	euros.Currency = "EUR"
	abroad := on("saved", "2027-04-18", 300)
	abroad.Currency = "GBP"
	h.read(conn, counted("saved", 5000, on("saved", "2027-04-19", 500), abroad), counted("francs", 100, francs), counted("card", -500, euros))
	for id, want := range map[string]model.Cents{"saved": 450, "francs": 0, "card": 0} {
		got, err := h.AccountEntries(t.Context(), h.alex, id, "")
		h.must(err)
		var worth model.Cents
		if w := got.Entries[0].Worth; w != nil {
			worth = *w
		}
		if worth != want || (want == 0) != (got.Entries[0].Worth == nil) {
			t.Errorf("%s: worth %v, want %d", id, got.Entries[0].Worth, want)
		}
		for _, e := range got.Entries {
			if e.Kind == model.KindForeign && e.Worth != nil {
				t.Errorf("%s: a payment in another currency is worth %d", id, *e.Worth)
			}
		}
	}
}

func TestACardOrLoanNeverReadSaysSoAndNotThatTheBankGaveNoBalance(t *testing.T) {
	t.Parallel()
	h, conn := manyAccounts(t)
	for hash, kind := range map[string]model.AccountKind{"plastic": model.AccountCard, "owed": model.AccountLoan} {
		a := account(hash, hash, "")
		a.Kind = kind
		h.approve(conn, "Sample Bank", h.now.AddDate(0, 0, 90), a)
		got, err := h.Account(t.Context(), h.alex, hash)
		h.must(err)
		if got.Why == nil || *got.Why != model.WhyNotRead {
			t.Errorf("%s: why %v", hash, got.Why)
		}
	}
}

func TestAMoveTellsApartAccountsNamedAlikeOnlyAmongThoseSeen(t *testing.T) {
	t.Parallel()
	h, main := oneAccount(t, "2027-04-20T12:00:00Z", 100000)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90),
		account("one", "Trips", "IE29AIBK93115212340002"), account("two", "Trips", "IE29AIBK93115212340003"))
	h.read(main, counted("main", 100000,
		sent("main", "2027-04-19", 500, "Put by", model.Party{Name: holder, IBAN: "IE29AIBK93115212340002"})))
	h.read(conn, counted("one", 1), counted("two", 1))
	h.must(h.store.SetViewers(t.Context(), h.alex, "one", []int64{h.sam.ID}))
	for _, c := range []struct {
		person model.Person
		want   string
	}{{h.alex, "To Trips ending 0002"}, {h.sam, "To Trips"}} {
		statement, err := h.AccountEntries(t.Context(), c.person, "main", "")
		h.must(err)
		if got := statement.Entries[0].Name; got != c.want {
			t.Errorf("%d reads %q, want %q", c.person.ID, got, c.want)
		}
	}
}

// Two equal transfers on one day are matched by amount and day alone, which says nothing of which went where.
func TestAMoveIsNamedByItsOwnNumberOrNotGuessed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		numbered bool
		want     map[string]string
	}{
		{"numbered", true, map[string]string{"first": "To Trips", "second": "To Spare"}},
		{"not numbered", false, map[string]string{"first": "first", "second": "second"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h, main := oneAccount(t, "2027-04-20T12:00:00Z", 100000)
			conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90),
				account("trips", "Trips", "IE29AIBK93115212340002"), account("spare", "Spare", "IE29AIBK93115212340003"))
			out := func(text, iban string) model.Entry {
				other := model.Party{}
				if c.numbered {
					other = model.Party{Name: holder, IBAN: iban}
				}
				e := sent("main", "2027-04-19", 5000, text, other)
				e.Reference = text
				return e
			}
			h.read(main, counted("main", 100000, out("first", "IE29AIBK93115212340002"), out("second", "IE29AIBK93115212340003")))
			h.read(conn, counted("trips", 1, sent("trips", "2027-04-19", -5000, "in", model.Party{})),
				counted("spare", 1, sent("spare", "2027-04-19", -5000, "in", model.Party{})))
			statement, err := h.AccountEntries(t.Context(), h.alex, "main", "")
			h.must(err)
			rows := []model.Purchase{}
			for _, e := range statement.Entries {
				rows = append(rows, e.Purchase)
			}
			for _, day := range h.period(h.alex, 0).Period.Days {
				rows = append(rows, day.Purchases...)
			}
			if len(rows) != 4 {
				t.Fatalf("%d rows", len(rows))
			}
			for _, row := range rows {
				if row.Name != c.want[row.Merchant] {
					t.Errorf("%q reads %q, want %q", row.Merchant, row.Name, c.want[row.Merchant])
				}
			}
			// What comes in has one account it can be from.
			for _, pocket := range []string{"trips", "spare"} {
				got, err := h.AccountEntries(t.Context(), h.alex, pocket, "")
				h.must(err)
				if got.Entries[0].Name != "From Main account" {
					t.Errorf("%s reads %q", pocket, got.Entries[0].Name)
				}
			}
		})
	}
}

// A move somebody counts is spending, and one shop's moves may go to different accounts.
func TestAPlaceOfMovesIsNotNamedByOneOfTheirAccounts(t *testing.T) {
	t.Parallel()
	h, main := oneAccount(t, "2027-04-20T12:00:00Z", 100000)
	h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90),
		account("trips", "Trips", "IE29AIBK93115212340002"), account("spare", "Spare", "IE29AIBK93115212340003"))
	h.read(main, counted("main", 100000,
		sent("main", "2027-04-19", 500, "Put by", model.Party{Name: holder, IBAN: "IE29AIBK93115212340002"}),
		sent("main", "2027-04-20", 300, "Put by", model.Party{Name: holder, IBAN: "IE29AIBK93115212340003"})))
	statement, err := h.AccountEntries(t.Context(), h.alex, "main", "")
	h.must(err)
	for _, e := range statement.Entries {
		h.must(h.store.SetExcluded(t.Context(), e.ID, false))
	}
	places, err := h.InsightsPlaces(t.Context(), h.alex, model.InsightsWeek)
	h.must(err)
	if len(places.Places) != 1 || places.Places[0].Name != "Put by" {
		t.Errorf("places %+v", places.Places)
	}
}

// Groups of equal size are ordered by the names Insights gives their places.
func TestEqualGroupsOfMovesAreOrderedByTheShopAsInsightsNamesIt(t *testing.T) {
	t.Parallel()
	h, main := oneAccount(t, "2027-04-20T12:00:00Z", 100000)
	h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("spare", "Spare", "IE29AIBK93115212340003"))
	h.read(main, counted("main", 100000,
		sent("main", "2027-04-19", 500, "Put by", model.Party{Name: holder, IBAN: "IE29AIBK93115212340003"}),
		sent("main", "2027-04-18", 500, "Rent", model.Party{Name: "Quiet Lettings"})))
	statement, err := h.AccountEntries(t.Context(), h.alex, "main", "")
	h.must(err)
	h.must(h.store.SetExcluded(t.Context(), statement.Entries[0].ID, false))
	totals, err := h.Totals(t.Context(), h.alex, ByMerchant, Range{}, nil)
	h.must(err)
	if len(totals.Groups) != 2 || totals.Groups[0].Label != "Put by" {
		t.Errorf("groups %+v", totals.Groups)
	}
}

func TestAMoveWithTwoPossibleOtherSidesDaysApartKeepsTheBanksWords(t *testing.T) {
	t.Parallel()
	h, main := oneAccount(t, "2027-04-20T12:00:00Z", 100000)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90),
		account("trips", "Trips", "IE29AIBK93115212340002"), account("spare", "Spare", "IE29AIBK93115212340003"))
	out := func(text string) model.Entry {
		e := sent("main", "2027-04-17", 5000, text, model.Party{})
		e.Reference = text
		return e
	}
	h.read(main, counted("main", 100000, out("first"), out("second")))
	h.read(conn, counted("trips", 1, sent("trips", "2027-04-17", -5000, "in", model.Party{})),
		counted("spare", 1, sent("spare", "2027-04-18", -5000, "in", model.Party{})))
	statement, err := h.AccountEntries(t.Context(), h.alex, "main", "")
	h.must(err)
	for _, e := range statement.Entries {
		if e.Name != e.Merchant {
			t.Errorf("%q reads %q", e.Merchant, e.Name)
		}
	}
}

// A joint account connected by both its holders is two accounts of one number.
func TestAMoveIsNamedByThePersonsOwnCopyOfAJointAccount(t *testing.T) {
	t.Parallel()
	h, main := oneAccount(t, "2027-04-20T12:00:00Z", 100000)
	const iban = "IE29AIBK93115212340002"
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("first", "Theirs", iban), account("second", "Joint", iban))
	h.must(h.store.GiveAccount(t.Context(), h.alex, "first", h.sam.ID))
	h.read(main, counted("main", 100000,
		sent("main", "2027-04-19", 500, "Put by", model.Party{Name: holder, IBAN: iban})))
	h.read(conn, counted("second", 1, sent("second", "2027-04-19", -500, "in", model.Party{})))
	statement, err := h.AccountEntries(t.Context(), h.alex, "main", "")
	h.must(err)
	if got := statement.Entries[0].Name; got != "To Joint" {
		t.Errorf("reads %q", got)
	}
}

func shownCents(c *model.Cents) string {
	if c == nil {
		return "none"
	}
	return strconv.FormatInt(int64(*c), 10)
}

func rowOf(t *testing.T, page model.AccountsPage, id string) model.AccountRow {
	t.Helper()
	i := slices.IndexFunc(page.Accounts, func(a model.AccountRow) bool { return a.ID == id })
	if i < 0 {
		t.Fatalf("no account %s", id)
	}
	return page.Accounts[i]
}

// sums checks that what is had and owed are the sums of the rows' figures, and that no row has both.
func sums(t *testing.T, page model.AccountsPage) {
	t.Helper()
	var have, owed model.Cents
	for _, a := range page.Accounts {
		if a.Worth != nil && a.Owes != nil {
			t.Errorf("%s is had and owed", a.ID)
		}
		if a.Worth != nil {
			have += *a.Worth
		}
		if a.Owes != nil {
			owed += *a.Owes
		}
	}
	for _, a := range page.Assets {
		if a.Why == nil {
			have += *a.Worth
		}
	}
	if want := []string{shownCents(&have), shownCents(&owed), strconv.FormatInt(int64(have-owed), 10)}; !slices.Equal(want, []string{shownCents(page.Have), shownCents(page.Owed), shownCents(page.Net)}) {
		t.Errorf("have %s, owed %s, net %s: the rows give %v", shownCents(page.Have), shownCents(page.Owed), shownCents(page.Net), want)
	}
}

func TestTheNetWorthIsEveryWorthLessEveryDebt(t *testing.T) {
	t.Parallel()
	h, _ := manyAccounts(t)
	got, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	sums(t, got)
	// The card's 7.00 and the loan's 900.00, both below zero.
	if shownCents(got.Owed) != "90700" || shownCents(got.Net) != "-75950" {
		t.Errorf("owed %s, net %s", shownCents(got.Owed), shownCents(got.Net))
	}
}

func TestACardOrLoanIsOwedUnlessTheAmountCanBeTheCreditLeft(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		kind    model.AccountKind
		balance model.Balance
		owes    string // "" for not known
	}{
		"booked below zero":      {model.AccountCard, model.Balance{Amount: -41240, Booked: true}, "41240"},
		"booked above zero":      {model.AccountCard, model.Balance{Amount: 41240, Booked: true}, ""},
		"booked nothing":         {model.AccountCard, model.Balance{Booked: true}, "0"},
		"available below zero":   {model.AccountCard, model.Balance{Amount: -500}, "500"},
		"available credit":       {model.AccountCard, model.Balance{Amount: 460000}, ""},
		"available nothing":      {model.AccountCard, model.Balance{}, ""},
		"a loan booked as above": {model.AccountLoan, model.Balance{Amount: 620000, Booked: true}, "620000"},
		"a loan with credit":     {model.AccountLoan, model.Balance{Amount: 100}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, _ := oneAccount(t, "2027-04-20T12:00:00Z", 10000)
			a := account("debt", "debt", "")
			a.Kind = c.kind
			conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), a)
			h.read(conn, model.AccountRead{Account: "debt", State: model.AccountOpen, Balance: c.balance})
			got, err := h.Accounts(t.Context(), h.alex)
			h.must(err)
			sums(t, got)
			row := rowOf(t, got, "debt")
			named := slices.Contains(got.LeftOut, model.LeftOut{ID: "debt", Name: "debt", Why: string(c.kind)})
			if unknown := c.owes == ""; row.Worth != nil || *row.Balance != c.balance.Amount ||
				unknown != named || unknown != (row.Why != nil) || !unknown && shownCents(row.Owes) != c.owes || unknown && row.Owes != nil {
				t.Errorf("owes %s, row %+v, left out %+v", shownCents(row.Owes), row, got.LeftOut)
			}
		})
	}
}

// movedCard is a card whose booked balance has twice moved with what was spent, the sign given being the one that
// is owed (-1 or 1), and has then taken the balance given.
func movedCard(t *testing.T, owed model.Cents, balance model.Balance) *home {
	t.Helper()
	h, _ := oneAccount(t, "2027-04-01T12:00:00Z", 10000)
	a := account("plastic", "plastic", "")
	a.Kind = model.AccountCard
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), a)
	read := func(balance model.Balance, entries ...model.Entry) {
		h.read(conn, model.AccountRead{Account: "plastic", State: model.AccountOpen, Balance: balance, Entries: entries})
		h.now = h.now.AddDate(0, 0, 5)
	}
	spent := func(day model.Date, amount model.Cents) model.Entry {
		e := on("plastic", day, amount)
		e.Currency = "EUR"
		return e
	}
	first, second, third := spent("2027-04-01", 100), spent("2027-04-05", 50), spent("2027-04-10", 30)
	read(model.Balance{Amount: 100 * owed, Booked: true}, first)
	read(model.Balance{Amount: 150 * owed, Booked: true}, first, second)
	read(model.Balance{Amount: 180 * owed, Booked: true}, first, second, third)
	read(balance, first, second, third)
	return h
}

func TestACardInItsOwnersFavourIsNotOwedAndIsNoMoneyHad(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		owed    model.Cents
		balance model.Balance
		owes    string
	}{
		{-1, model.Balance{Amount: 2000, Booked: true}, "0"},
		{-1, model.Balance{Amount: -2000, Booked: true}, "2000"},
		{-1, model.Balance{Booked: true}, "0"},
		{1, model.Balance{Amount: 2000, Booked: true}, "2000"},
		{1, model.Balance{Amount: -2000, Booked: true}, "0"},
		// Learnt or not, an available amount above zero can be the credit left.
		{-1, model.Balance{Amount: 2000}, "none"},
	} {
		h := movedCard(t, c.owed, c.balance)
		got, err := h.Accounts(t.Context(), h.alex)
		h.must(err)
		sums(t, got)
		row := rowOf(t, got, "plastic")
		one, err := h.Account(t.Context(), h.alex, "plastic")
		h.must(err)
		if shownCents(row.Owes) != c.owes || shownCents(one.Owes) != c.owes || row.Worth != nil || *row.Balance != c.balance.Amount || shownCents(got.Have) != "10000" {
			t.Errorf("%+v: owes %s and %s on its page, have %s, row %+v", c.balance, shownCents(row.Owes), shownCents(one.Owes), shownCents(got.Have), row)
		}
	}
}

func TestWhatIsOwedMakesTheNetWorthAsOldAsItsRead(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-04-01T12:00:00Z", 10000)
	a := account("debt", "debt", "")
	a.Kind = model.AccountLoan
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), a)
	h.read(conn, counted("debt", -500))
	read := h.now
	h.now = h.now.AddDate(0, 0, 3)
	main, err := h.store.Ledger(t.Context())
	h.must(err)
	h.read(main.Accounts[0].Connection, counted("main", 10000))
	got, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	if got.Oldest == nil || !got.Oldest.Equal(read) {
		t.Errorf("oldest %v, the loan was read %v", got.Oldest, read)
	}
}

func TestAnOverdraftIsHadBelowZeroAndNotOwed(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-04-20T12:00:00Z", -3500)
	got, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	sums(t, got)
	if row := rowOf(t, got, "main"); shownCents(row.Worth) != "-3500" || row.Owes != nil || shownCents(got.Have) != "-3500" || shownCents(got.Owed) != "0" {
		t.Errorf("have %s, owed %s, row %+v", shownCents(got.Have), shownCents(got.Owed), row)
	}
}

func TestACardAloneStillHasACurrencyAndACardAbroadTakesNoneAway(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T12:00:00Z")
	a := account("plastic", "plastic", "")
	a.Kind, a.Currency = model.AccountCard, "CHF"
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), a)
	h.read(conn, counted("plastic", -700))
	got, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	if got.Currency.Code != "CHF" || shownCents(got.Net) != "-700" {
		t.Errorf("in %q, net %s", got.Currency.Code, shownCents(got.Net))
	}
	h.approve(conn, "Sample Bank", h.now.AddDate(0, 0, 90), a, account("other", "other", ""))
	h.read(conn, counted("plastic", -700), counted("other", 100))
	got, err = h.Accounts(t.Context(), h.alex)
	h.must(err)
	if row := rowOf(t, got, "plastic"); got.Currency.Code != "EUR" || shownCents(got.Net) != "100" || row.Why == nil || *row.Why != model.WhyNoRate {
		t.Errorf("in %q, net %s, the card %+v", got.Currency.Code, shownCents(got.Net), row)
	}
}

func TestWithNoOneCurrencyThereAreNoSumsAtAll(t *testing.T) {
	t.Parallel()
	h := newHome(t, "2027-04-20T12:00:00Z")
	a, b := account("one", "one", ""), account("two", "two", "")
	b.Currency = "CHF"
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), a, b)
	h.read(conn, counted("one", 1), counted("two", 1))
	got, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	if text := h.json(got); got.Currency.Code != "" || strings.Contains(text, `"have"`) || strings.Contains(text, `"owed"`) || strings.Contains(text, `"net"`) {
		t.Errorf("sums with no currency: %s", text)
	}
}

func TestTheAccountsListGivesNoGrowthAcrossASplitAsTheHoldingsPageDoes(t *testing.T) {
	t.Parallel()
	h, id := splitFund(t)
	h.addMoves(id, buy("2026-04-01", unit, 105_000_000), buy("2027-02-01", unit, 12_500_000))
	page, err := h.Accounts(t.Context(), h.alex)
	h.must(err)
	if page.Assets[0].Growth == nil || *page.Assets[0].Growth != nil || *h.page(h.alex, id).Asset.Growth != nil {
		t.Errorf("listed %s", h.json(page.Assets[0]))
	}
}

func months(t *testing.T, h *home, p model.Person, id string) []model.MonthSum {
	t.Helper()
	got, err := h.AccountEntries(t.Context(), p, id, "")
	h.must(err)
	return got.Months
}

func TestTheMonthsAddUpEveryRowSeenAndNothingThatNeverMoved(t *testing.T) {
	t.Parallel()
	h, conn := manyAccounts(t)
	var entries []model.Entry
	for i := range 250 {
		entries = append(entries, on("saved", "2027-04-10", model.Cents(1000+i)))
	}
	in := on("saved", "2027-04-02", 700)
	in.Credit = true
	declined, scheduled, zero, foreign, pending := on("saved", "2027-04-03", 1), on("saved", "2027-04-03", 2), on("saved", "2027-04-03", 0), on("saved", "2027-04-03", 4), on("saved", "2027-02-20", 8)
	declined.Status, scheduled.Status, foreign.Currency, pending.Status = model.StatusRejected, model.StatusScheduled, "CHF", model.StatusPending
	// August is the seventh month back.
	entries = append(entries, in, declined, scheduled, zero, foreign, pending, on("saved", "2026-10-01", 3), on("saved", "2026-08-01", 5), on("saved", "2027-03-25", 16))
	h.read(conn, counted("saved", 5000, entries...))
	want := []model.MonthSum{{Month: "2026-11"}, {Month: "2026-12"}, {Month: "2027-01"}, {Month: "2027-02", Out: 8}, {Month: "2027-03", Out: 16}, {Month: "2027-04", In: 700, Out: 281125}}
	if got := months(t, h, h.alex, "saved"); !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
	older, err := h.AccountEntries(t.Context(), h.alex, "saved", "2027-04-01")
	h.must(err)
	searched, err := h.AccountSearch(t.Context(), h.alex, "saved", "", "shop")
	h.must(err)
	if older.Months != nil || searched.Months != nil {
		t.Errorf("older rows come with %v, a search with %v", older.Months, searched.Months)
	}
	// Sam sees a month back, from 20 March: March began before that.
	h.must(h.store.SetViewers(t.Context(), h.alex, "saved", []int64{h.sam.ID}))
	if got := months(t, h, h.sam, "saved"); !slices.Equal(got, want[5:]) {
		t.Errorf("Sam gets %+v", got)
	}
	if got := months(t, h, h.alex, "wallet"); got != nil {
		t.Errorf("an account in several currencies has %+v", got)
	}
}

func TestTheMonthsBeginWhereAWholeOneDoesAndEndWithTodays(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		days []model.Date
		want []model.MonthSum
	}{
		"a history that begins part of the way into a month": {[]model.Date{"2027-02-02", "2027-03-05"},
			[]model.MonthSum{{Month: "2027-03", Out: 100}, {Month: "2027-04"}}},
		"a history that begins on the first": {[]model.Date{"2027-03-01"},
			[]model.MonthSum{{Month: "2027-03", Out: 100}, {Month: "2027-04"}}},
		"only the month it began in": {[]model.Date{"2027-04-02", "2027-04-10"}, nil},
		"six months with nothing moved": {[]model.Date{"2026-05-02"},
			[]model.MonthSum{{Month: "2026-11"}, {Month: "2026-12"}, {Month: "2027-01"}, {Month: "2027-02"}, {Month: "2027-03"}, {Month: "2027-04"}}},
		"a payment waiting in a month to come": {[]model.Date{"2027-03-01", "2027-05-02"},
			[]model.MonthSum{{Month: "2027-03", Out: 100}, {Month: "2027-04"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, conn := manyAccounts(t)
			var entries []model.Entry
			for _, day := range c.days {
				entries = append(entries, on("saved", day, 100))
			}
			h.read(conn, counted("saved", 5000, entries...))
			if got := months(t, h, h.alex, "saved"); !slices.Equal(got, c.want) {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func TestTheMonthsStopWithTheOneTheEntriesWereLastReadIn(t *testing.T) {
	t.Parallel()
	h, conn := manyAccounts(t)
	h.read(conn, counted("saved", 5000, on("saved", "2027-03-01", 100), on("saved", "2027-04-10", 200)))
	// Months later the bank's access has ended: nothing says that nothing moved since.
	h.now = h.now.AddDate(0, 4, 0)
	want := []model.MonthSum{{Month: "2027-03", Out: 100}, {Month: "2027-04", Out: 200}}
	if got := months(t, h, h.alex, "saved"); !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
}
