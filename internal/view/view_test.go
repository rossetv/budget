package view

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rates"
)

func TestAPurchaseCarriesWhatItsDetailsShow(t *testing.T) {
	t.Parallel()
	h := withBankRows(t)
	card := func(last4 string) model.Way { return model.Way{Kind: model.WayCard, Last4: last4} }
	all := h.purchases(h.alex).Purchases
	for _, want := range []model.Purchase{
		{Reference: "6bcc6462-f83c", Date: "2027-04-24", Time: "09:59", Name: "streambox.example/bill", Merchant: "streambox.example/bill", Amount: -799, By: h.alex.ID, Way: card("1111"), Network: "mastercard"},
		{Reference: "6bd9540f-64b2", Date: "2027-05-04", Time: "05:29", Name: "TIDEWATER", Merchant: "TIDEWATER", Amount: 2335, Pending: true, By: h.alex.ID,
			Way: model.Way{Kind: model.WayDebit}, BankText: "Bill No : 100200300400"},
		{Reference: "6bd60e65-6f30", Date: "2027-05-01", Time: "17:55", Name: "Toby Marsh", Merchant: "Toby Marsh", Amount: 3600, By: h.alex.ID,
			Way: model.Way{Kind: model.WayTransfer}, IBAN: "NL91ABNA0417164300"},
		{Reference: "6bd76dc2-0997", Date: "2027-05-02", Time: "18:54", Name: "Quickdish.example", Merchant: "Quickdish.example", Amount: 1663, By: h.sam.ID,
			Way: card("2222"), Network: "mastercard"},
		{Reference: "6bcae1e1-82d3", Date: "2027-04-23", Time: "06:30", Name: "Cloudnest", Merchant: "Cloudnest", Amount: 1856, By: h.alex.ID,
			Way: card("1111"), Network: "mastercard"},
		{Reference: "6bc9d6f2-7138", Date: "2027-04-22", Time: "11:31", Name: "Longmeadow Garden Cent", Merchant: "Longmeadow Garden Cent", Amount: 3620, By: h.alex.ID,
			Way: card("1111"), Network: "mastercard", BankText: "Longmeadow Garden Centre"},
		{Reference: "6bbe28cd-2820", Date: "2027-04-13", Time: "14:53", Name: "Lantern  Books", Merchant: "Lantern  Books", Amount: 1540, By: h.sam.ID, Way: card("2222"), Network: "mastercard"},
		{Reference: "6bc3645a-9181", Date: "2027-04-17", Time: "14:08", Name: "Aruna Vale", Merchant: "Aruna Vale", Amount: 7086, By: h.alex.ID,
			Way: model.Way{Kind: model.WayTransfer}},
		{Reference: "6bb233e4-7252", Date: "2027-04-04", Time: "13:13", Name: "Cash at Atm10000003", Merchant: "Cash at Atm10000003", Amount: 4987, By: h.alex.ID,
			Way: card("1111"), Network: "mastercard"},
		{Reference: "6b77b3e7-55f3", Date: "2027-02-19", Time: "03:15", Name: "Plus plan fee", Merchant: "Plus plan fee", Amount: 349, By: h.alex.ID, Way: model.Way{Kind: model.WayOther}},
		{Reference: "6b831153-b979", Date: "2027-02-27", Time: "18:09", Name: "Toby Marsh", Merchant: "Toby Marsh", Amount: 4200, By: h.alex.ID,
			Way: model.Way{Kind: model.WayTransfer}, BankText: "Sent from Example Bank ", IBAN: "NL91ABNA0417164300"},
		// Bought at 00:20 in summer time and booked the day before: its time is shown in Sam's zone anyway.
		{Reference: "6bc150b3-ee0e", Date: "2027-04-15", Time: "00:20", Name: "Night Owl Pizza", Merchant: "Night Owl Pizza", Amount: 1380, By: h.sam.ID, Way: card("2222"), Network: "mastercard"},
	} {
		var got model.Purchase
		for _, p := range all {
			if strings.HasPrefix(p.Reference, want.Reference) {
				got = p
			}
		}
		one, err := h.Purchase(t.Context(), h.alex, got.ID)
		if err != nil || len(one.Purchases) != 1 || one.Updated == nil {
			t.Fatalf("%s asked for by its id: %+v, %v", want.Name, one, err)
		}
		// These rows are dated past the time the packed rates name a currency in: see the test below.
		want.ID, want.Reference, want.Account = got.ID, got.Reference, "Main"
		if a, b := asJSON(t, one.Purchases[0]), asJSON(t, want); a != b {
			t.Errorf("got  %s\nwant %s", a, b)
		}
	}
	if _, err := h.Purchase(t.Context(), h.alex, "no such purchase"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("an unknown id gives %v", err)
	}
}

func TestAPurchaseTimeIsInThePersonsZoneAcrossTheBanksDay(t *testing.T) {
	t.Parallel()
	ref := func(at time.Time) string { return fmt.Sprintf("%08x-0001", at.Unix()) }
	purchase := func(reference string, amount model.Cents) model.Entry {
		return model.Entry{Account: "main", Reference: reference, Status: model.StatusBooked, Amount: amount, Currency: "EUR", Kind: model.EntryCard,
			Creditor: model.Party{Name: "Corner Grocer"}, Card: model.Card{Last4: "1111"}, BookingDate: "2026-01-15"}
	}
	h, _ := oneAccount(t, "2026-01-16T12:00:00Z", 1000,
		purchase(ref(time.Date(2026, 1, 15, 19, 30, 0, 0, time.UTC)), 500),
		purchase(ref(time.Date(2026, 1, 15, 2, 30, 0, 0, time.UTC)), 700),
		purchase("abc", 800),
		purchase("notatime", 900),
		purchase("0000004471", 1000),
	)
	check := func(zone string, want map[model.Cents]string) {
		t.Helper()
		h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{TimeZone: &zone}))
		got := map[model.Cents]model.Purchase{}
		for _, p := range h.purchases(h.alex).Purchases {
			got[p.Amount] = p
		}
		for amount, time := range want {
			p, ok := got[amount]
			if !ok || p.Date != "2026-01-15" || p.Time != time {
				t.Errorf("%s: %d gives %s at %q, want date 2026-01-15 at %q", zone, amount, p.Date, p.Time, time)
			}
		}
	}
	check("Europe/Dublin", map[model.Cents]string{500: "19:30", 700: "02:30", 800: "", 900: "", 1000: ""})
	check("Asia/Almaty", map[model.Cents]string{500: "00:30", 700: "07:30", 800: "", 900: "", 1000: ""})
	check("America/New_York", map[model.Cents]string{500: "14:30", 700: "21:30", 800: "", 900: "", 1000: ""})
}

func TestAPurchaseInAnotherCurrencyNamesIt(t *testing.T) {
	t.Parallel()
	packed, err := rates.Load()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(packed.Currencies, func(c rates.Currency) bool { return c.Code == "GBP" })
	abroad := bought(model.Date(packed.Date), "1111", 1000)
	abroad.Exchange = &model.Exchange{Currency: "EUR", Rate: packed.Currencies[i].PerEuro.FloatString(6)}
	h, _ := oneAccount(t, packed.Date+"T12:00:00Z", 1000, abroad)
	if got := h.purchases(h.alex).Purchases[0].Original; got == nil || got.Currency != "GBP" {
		t.Errorf("paid in %+v, want GBP", got)
	}
}

func TestTheBankRowsPaidAbroadNameWhatTheyWerePaidIn(t *testing.T) {
	t.Parallel()
	packed, err := rates.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]*model.Original{
		"6bd76dc2-0997": {Currency: "KZT"},
		"6bcae1e1-82d3": {Currency: "USD", Amount: "20.00"},
		"6bc3645a-9181": {Currency: "KZT"},
		"6bb233e4-7252": {Currency: "KZT"},
	}
	var abroad []model.Entry
	for _, e := range bankRows(t).Entries {
		if _, ok := want[e.Reference[:13]]; ok {
			e.BookingDate, e.TransactionDate = model.Date(packed.Date), ""
			abroad = append(abroad, e)
		}
	}
	h, _ := oneAccount(t, packed.Date+"T12:00:00Z", 1000, abroad...)
	got := h.purchases(h.alex).Purchases
	if len(got) != len(want) {
		t.Fatalf("%d purchases, want %d", len(got), len(want))
	}
	for _, p := range got {
		if a, b := asJSON(t, p.Original), asJSON(t, want[p.Reference[:13]]); a != b {
			t.Errorf("%s paid in %s, want %s", p.Name, a, b)
		}
	}
}

func TestAViewGivenRatesOfItsOwnNamesWhatWasPaidIn(t *testing.T) {
	t.Parallel()
	h := withBankRows(t)
	cloudnest := func(v *View) *model.Original {
		list, err := v.Purchases(t.Context(), h.alex, "2027-04-23", "2027-04-23")
		h.must(err)
		i := slices.IndexFunc(list.Purchases, func(p model.Purchase) bool { return p.Name == "Cloudnest" })
		if i < 0 {
			t.Fatalf("no Cloudnest in %+v", list.Purchases)
		}
		return list.Purchases[i].Original
	}
	if got := cloudnest(h.View); got != nil {
		t.Errorf("the packed rates are too old for these days, yet it was paid in %+v", got)
	}
	dated, err := rates.Load()
	if err != nil {
		t.Fatal(err)
	}
	dated.Date = string(model.DateOf(h.now))
	own := New(h.store, func() time.Time { return h.now }, WithRates(dated))
	if a, b := asJSON(t, cloudnest(own)), `{"currency":"USD","amount":"20.00"}`; a != b {
		t.Errorf("paid in %s, want %s", a, b)
	}
}

func TestMoneyBackIsNamedAfterTheSideThatIsNotTheHousehold(t *testing.T) {
	t.Parallel()
	refund := func(day model.Date, creditor, debtor model.Party, text string) model.Entry {
		e := bought(day, "1111", 1500)
		e.Credit, e.Creditor, e.Debtor, e.Text = true, creditor, debtor, []string{text}
		return e
	}
	us := model.Party{Name: holder, IBAN: "IE29AIBK93115212345678"}
	books := model.Party{Name: "Seaside Books", IBAN: "FR1420041010050500013M02606"}
	cafe := model.Party{Name: "Harbour Cafe", IBAN: "NL91ABNA0417164300"}
	h, _ := oneAccount(t, "2027-05-04T11:30:00Z", 1000,
		refund("2027-05-04", us, books, "Refund from Seaside Books"),
		refund("2027-05-03", cafe, model.Party{Name: "ALEX ROBIN SAMPLE"}, "Refund from Harbour Cafe"),
		refund("2027-05-02", model.Party{}, model.Party{}, "Refund from Lantern Books"),
	)
	var got []string
	for _, p := range h.purchases(h.alex).Purchases {
		got = append(got, p.Name+" "+p.IBAN+" "+p.BankText+" "+strconv.Itoa(int(p.Amount)))
	}
	want := []string{"Seaside Books FR1420041010050500013M02606  -1500", "Harbour Cafe NL91ABNA0417164300  -1500", "Lantern Books   -1500"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestARangeOfPurchasesHoldsItsFirstAndLastDay(t *testing.T) {
	t.Parallel()
	h := withBankRows(t)
	list, err := h.Purchases(t.Context(), h.alex, "2027-04-17", "2027-04-19")
	h.must(err)
	if n := len(list.Purchases); n != 7 || list.Purchases[0].Date != "2027-04-19" || list.Purchases[n-1].Date != "2027-04-17" {
		t.Errorf("got %d purchases: %s", n, asJSON(t, list.Purchases))
	}
}

func TestAWayOfPayingThatChangesHandsTakesItsEarlierPurchasesAlong(t *testing.T) {
	t.Parallel()
	h := withBankRows(t)
	buyers := func(way model.Way) map[int64]int {
		out := map[int64]int{}
		for _, p := range h.purchases(h.alex).Purchases {
			if p.Way == way {
				out[p.By]++
			}
		}
		return out
	}
	for _, way := range []model.Way{{Kind: model.WayCard, Last4: "3333"}, {Kind: model.WayOther}} {
		if got := buyers(way); len(got) != 1 || got[h.alex.ID] < 2 {
			t.Fatalf("%v, which nobody was given, is bought with by %v", way, got)
		}
		h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Pays: []model.WayOwner{{Way: way, Person: h.sam.ID}}}))
		if got := buyers(way); len(got) != 1 || got[h.sam.ID] < 2 {
			t.Errorf("after %v was given to Sam: %v", way, got)
		}
	}
	h.must(h.store.RemovePerson(t.Context(), h.sam.ID))
	if got := buyers(model.Way{Kind: model.WayCard, Last4: "3333"}); len(got) != 1 || got[h.alex.ID] < 2 {
		t.Errorf("after Sam was removed: %v", got)
	}
}

func TestTheAgeIsThatOfTheBalanceWhenOnlyTheEntriesWereReadSince(t *testing.T) {
	t.Parallel()
	h, conn := oneAccount(t, "2027-05-04T11:30:00Z", 1000, bought("2027-05-04", "1111", 100))
	h.now = h.now.Add(5 * time.Hour)
	h.read(conn, model.AccountRead{Account: "main", State: model.AccountOpen, NoBalance: true, Entries: []model.Entry{bought("2027-05-04", "1111", 200)}})
	page := h.period(h.sam, 0)
	// Asking again could not bring a balance the bank has just not given.
	if want := `{"updated":"2027-05-04T11:30:00Z","ageSeconds":18000,"nextTry":null}`; asJSON(t, page.Freshness) != want || page.Due {
		t.Errorf("the page says %s, due %v; want %s and not due", asJSON(t, page.Freshness), page.Due, want)
	}
	h.now = h.now.Add(staleAfter + time.Second)
	if !h.period(h.sam, 0).Due {
		t.Errorf("not due once the entries are old too")
	}
	h.now = h.now.Add(-staleAfter - time.Second)
	if page.Period.Spent != 300 || page.Period.Now.Balance != 1000 {
		t.Errorf("spent %d of a balance of %d, want 300 of 1000", page.Period.Spent, page.Period.Now.Balance)
	}
	s, err := h.Settings(t.Context())
	h.must(err)
	if got := s.Banks[0].Updated.Format(time.RFC3339); got != "2027-05-04T11:30:00Z" {
		t.Errorf("Settings says the bank was read at %s", got)
	}
}

func TestTheAgeCountsFromTheLastSuccessfulRead(t *testing.T) {
	t.Parallel()
	h, conn := oneAccount(t, "2027-05-04T11:30:00.400Z", 1000, bought("2027-05-04", "1111", 100))
	h.now = h.now.Add(5*time.Hour + 500*time.Millisecond)
	h.must(h.store.SaveTry(t.Context(), conn, model.Try{LastTry: h.now, Failures: 1}))
	for name, got := range map[string]model.Freshness{"the page": h.period(h.sam, 0).Freshness, "a list": h.purchases(h.sam).Freshness} {
		if want := `{"updated":"2027-05-04T11:30:00Z","ageSeconds":18000,"nextTry":null}`; asJSON(t, got) != want {
			t.Errorf("%s says %s, want %s", name, asJSON(t, got), want)
		}
	}
}

// banks is a household with Main at Example Bank, and a joint account and a pocket at Sample Savings.
type banks struct {
	*home
	example, sample int64
}

func twoBanks(t *testing.T) banks {
	t.Helper()
	h := newHome(t, "2027-05-04T11:30:00Z")
	b := banks{home: h}
	until := h.now.AddDate(0, 0, 90)
	b.example = h.approve(0, "Example Bank", until, account("main", "Main account", "IE29AIBK93115212345678"))
	pocket := account("pocket", "Pocket", "")
	pocket.Kind = model.AccountSavings
	b.sample = h.approve(0, "Sample Savings", until, account("joint", "Joint account", "NL91ABNA0417164300"), pocket)
	h.count("main", "joint")
	h.now = h.now.Add(-2 * time.Hour)
	joint := bought("2027-05-04", "2222", 500)
	joint.Account = "joint"
	h.read(b.sample, counted("joint", 3000, joint), leftOut("pocket"))
	h.now = h.now.Add(2 * time.Hour)
	h.read(b.example, counted("main", 1000, bought("2027-05-04", "1111", 300)))
	h.setUp()
	return b
}

func TestWhileNothingCountsThePageNamesOnlyTheBanksConnected(t *testing.T) {
	t.Parallel()
	b := twoBanks(t)
	for _, id := range []int64{b.example, b.sample} {
		b.must(b.store.Disconnect(t.Context(), id, func(model.Ledger) model.Kept { return model.Kept{} }))
	}
	// As when the admin starts connecting a bank and cancels at the bank.
	b.must(b.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.Bank = model.BankID{Country: "IE", Name: "Sample Savings"} }))
	page := b.period(b.alex, 0)
	if page.State != model.StateNew || len(page.Banks) != 0 {
		t.Errorf("with no bank the page is %s and names %q", page.State, page.Banks)
	}

	b.approve(0, "Sample Savings", b.now.AddDate(0, 0, 90), account("joint", "Joint account", ""), account("pocket", "Pocket", ""))
	if page := b.period(b.sam, 0); page.State != model.StateNew || !slices.Equal(page.Banks, []string{"Sample Savings"}) {
		t.Errorf("with a bank connected and nothing ticked the page is %s and names %q", page.State, page.Banks)
	}
}

func TestEachStateOfTheBanksShowsAsItself(t *testing.T) {
	t.Parallel()
	hour := time.Hour
	type want struct {
		state             model.PageState
		figures           bool
		updated, nextTry  string
		due               bool
		missing, unusable string // the admin's
		alex, sam         string // access as each hears of it
	}
	for _, c := range []struct {
		name  string
		build func(t *testing.T) *home
		want
	}{
		{"no bank yet", func(t *testing.T) *home { return newHome(t, "2027-05-04T11:30:00Z") },
			want{state: model.StateNew}},
		{"approved and nothing ticked", func(t *testing.T) *home {
			h := newHome(t, "2027-05-04T11:30:00Z")
			h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main", ""), account("other", "Other", ""))
			return h
		}, want{state: model.StateNew}},
		{"ticked and not read", func(t *testing.T) *home {
			h := newHome(t, "2027-05-04T11:30:00Z")
			h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main", ""))
			return h
		}, want{state: model.StateLoading, due: true, missing: "Main"}},
		{"refused before the first read", func(t *testing.T) *home {
			h := newHome(t, "2027-05-04T11:30:00Z")
			conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main", ""))
			h.must(h.store.SaveTry(t.Context(), conn, model.Try{LastTry: h.now, NextTry: h.now.Add(hour)}))
			return h
		}, want{state: model.StateLoading, nextTry: "2027-05-04T12:30:00Z", missing: "Main"}},
		{"two banks read", func(t *testing.T) *home { return twoBanks(t).home },
			want{state: model.StateLive, figures: true, updated: "2027-05-04T09:30:00Z", due: true}},
		{"the one read longest ago refuses", func(t *testing.T) *home {
			b := twoBanks(t)
			b.must(b.store.SaveTry(t.Context(), b.sample, model.Try{LastTry: b.now, NextTry: b.now.Add(6 * hour)}))
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T09:30:00Z", nextTry: "2027-05-04T17:30:00Z"}},
		{"the other refuses", func(t *testing.T) *home {
			b := twoBanks(t)
			b.must(b.store.SaveTry(t.Context(), b.example, model.Try{LastTry: b.now, NextTry: b.now.Add(6 * hour)}))
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T09:30:00Z", due: true}},
		{"the refusal is over", func(t *testing.T) *home {
			b := twoBanks(t)
			b.must(b.store.SaveTry(t.Context(), b.sample, model.Try{LastTry: b.now.Add(-6 * hour), NextTry: b.now.Add(-time.Minute)}))
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T09:30:00Z", due: true}},
		{"a renewal leaves out an account that counts", func(t *testing.T) *home {
			b := twoBanks(t)
			b.approve(b.sample, "Sample Savings", b.now.AddDate(0, 0, 90), account("pocket", "Pocket", ""))
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T09:30:00Z", unusable: "Joint account"}},
		{"a bank that reaches no account any more has ended", func(t *testing.T) *home {
			b := twoBanks(t)
			b.approve(0, "Example Bank", b.now.AddDate(0, 0, 120), account("main", "Main account", "IE29AIBK93115212345678"))
			b.must(b.store.SaveTry(t.Context(), b.example, model.Try{LastTry: b.now, Ended: true}))
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T09:30:00Z", due: true}},
		{"a bank gives the entries of the only account and no balance", func(t *testing.T) *home {
			h := newHome(t, "2027-05-04T11:30:00Z")
			conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main", ""))
			h.read(conn, model.AccountRead{Account: "main", State: model.AccountOpen, NoBalance: true, Entries: []model.Entry{bought("2027-05-04", "1111", 200)}})
			return h
		}, want{state: model.StateLive, missing: "Main"}},
		{"a bank gives the entries of a third account and no balance", func(t *testing.T) *home {
			b := twoBanks(t)
			b.count("main", "joint", "pocket")
			b.read(b.example, counted("main", 1000))
			b.read(b.sample, counted("joint", 3000), model.AccountRead{Account: "pocket", State: model.AccountOpen, NoBalance: true})
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T11:30:00Z", missing: "Pocket"}},
		{"a bank gives no balance for one account and the other is not read yet", func(t *testing.T) *home {
			b := twoBanks(t)
			b.count("pocket")
			b.count("main", "joint")
			b.read(b.example, model.AccountRead{Account: "main", State: model.AccountOpen, NoBalance: true})
			return b.home
		}, want{state: model.StateLoading, due: true, missing: "Main account,Joint account"}},
		{"a bank gives one account and fails on the other", func(t *testing.T) *home {
			h := newHome(t, "2027-05-04T11:30:00Z")
			conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main", ""), account("joint", "Joint", ""))
			h.count("main", "joint")
			h.read(conn, counted("main", 1000))
			return h
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T11:30:00Z", missing: "Joint"}},
		{"a bank failed on an account a quarter of an hour ago", func(t *testing.T) *home {
			h := newHome(t, "2027-05-04T11:30:00Z")
			conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main", ""), account("joint", "Joint", ""))
			h.count("main", "joint")
			h.read(conn, counted("main", 1000))
			h.now = h.now.Add(staleAfter + time.Second)
			return h
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T11:30:00Z", due: true, missing: "Joint"}},
		{"the bank refuses the only account", func(t *testing.T) *home {
			h := newHome(t, "2027-05-04T11:30:00Z")
			conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main", ""))
			h.count("main")
			h.read(conn, model.AccountRead{Account: "main", State: model.AccountUnreadable})
			return h
		}, want{state: model.StateLive, missing: "Main", unusable: "Main"}},
		{"the bank refused the only account twenty minutes ago", func(t *testing.T) *home {
			h := newHome(t, "2027-05-04T11:30:00Z")
			conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main", ""))
			h.count("main")
			h.read(conn, model.AccountRead{Account: "main", State: model.AccountUnreadable})
			h.now = h.now.Add(20 * time.Minute)
			return h
		}, want{state: model.StateLive, missing: "Main", unusable: "Main"}},
		{"an account was refused twenty minutes ago and the other is old", func(t *testing.T) *home {
			b := twoBanks(t)
			b.read(b.example, model.AccountRead{Account: "main", State: model.AccountUnreadable})
			b.now = b.now.Add(20 * time.Minute)
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T09:30:00Z", due: true, unusable: "Main account"}},
		{"a third account ticked and not read yet", func(t *testing.T) *home {
			b := twoBanks(t)
			b.count("main", "joint", "pocket")
			b.read(b.example, counted("main", 1000))
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T09:30:00Z", due: true, missing: "Pocket"}},
		{"an account that counts can no longer be read", func(t *testing.T) *home {
			b := twoBanks(t)
			b.read(b.sample, model.AccountRead{Account: "joint", State: model.AccountUnreadable}, leftOut("pocket"))
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T09:30:00Z", unusable: "Joint account"}},
		{"access to a bank that counts ends in seven days", func(t *testing.T) *home {
			b := twoBanks(t)
			b.approve(b.sample, "Sample Savings", b.now.Add(7*24*hour), account("joint", "Joint account", ""), account("pocket", "Pocket", ""))
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T09:30:00Z", due: true, alex: "Sample Savings 7 days, counts"}},
		{"in eight days", func(t *testing.T) *home {
			b := twoBanks(t)
			b.approve(b.sample, "Sample Savings", b.now.Add(8*24*hour), account("joint", "Joint account", ""), account("pocket", "Pocket", ""))
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T09:30:00Z", due: true}},
		{"a bank that counts has ended", func(t *testing.T) *home {
			b := twoBanks(t)
			b.must(b.store.SaveTry(t.Context(), b.sample, model.Try{LastTry: b.now, NextTry: b.now.Add(hour), Ended: true}))
			return b.home
		}, want{state: model.StateDisconnected, figures: true, updated: "2027-05-04T09:30:00Z",
			alex: "Sample Savings ended, counts", sam: "Sample Savings ended, counts"}},
		{"the approval of a bank that counts ran out before the first read", func(t *testing.T) *home {
			h := newHome(t, "2027-05-04T11:30:00Z")
			h.approve(0, "Example Bank", h.now, account("main", "Main", ""))
			return h
		}, want{state: model.StateDisconnected, missing: "Main", alex: "Example Bank ended, counts", sam: "Example Bank ended, counts"}},
		{"a bank with only a left-out account has ended", func(t *testing.T) *home {
			b := twoBanks(t)
			b.count("main")
			b.read(b.example, counted("main", 1000))
			b.must(b.store.SaveTry(t.Context(), b.sample, model.Try{LastTry: b.now, Ended: true}))
			return b.home
		}, want{state: model.StateLive, figures: true, updated: "2027-05-04T11:30:00Z", alex: "Sample Savings ended"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := c.build(t)
			for _, p := range []model.Person{h.alex, h.sam} {
				page := h.period(p, 0)
				got := want{state: page.State, figures: page.Period != nil, due: page.Due,
					missing: strings.Join(page.Missing, ","), unusable: strings.Join(page.Unusable, ",")}
				if page.Updated != nil {
					got.updated = page.Updated.Format(time.RFC3339)
				}
				if page.NextTry != nil {
					got.nextTry = page.NextTry.Format(time.RFC3339)
				}
				var told []string
				for _, a := range page.Access {
					say := a.Bank + " " + strconv.Itoa(a.DaysLeft) + " days"
					if a.Ended {
						say = a.Bank + " ended"
					}
					if a.Counts {
						say += ", counts"
					}
					told = append(told, say)
				}
				expect := c.want
				got.alex, got.sam = strings.Join(told, ";"), expect.sam
				if p.Admin {
					got.sam = expect.sam
				} else {
					got.alex, got.sam = expect.alex, strings.Join(told, ";")
					expect.unusable = ""
				}
				if got != expect {
					t.Errorf("%s gets %+v\nwant %+v", p.Name, got, expect)
				}
				if page.Updated == nil && page.AgeSeconds != 0 {
					t.Errorf("%s: figures never read are %d seconds old", p.Name, page.AgeSeconds)
				}
				if page.Period != nil && (page.Period.Now.Pace == nil) != (page.State == model.StateDisconnected) {
					t.Errorf("%s: %s with the pace %v", p.Name, page.State, page.Period.Now.Pace)
				}
			}
		})
	}
}

func TestSeveralAccountsCountTogether(t *testing.T) {
	t.Parallel()
	b := twoBanks(t)
	page := b.period(b.sam, 0)
	now := page.Period.Now
	var accounts []string
	for _, d := range page.Period.Days {
		for _, p := range d.Purchases {
			accounts = append(accounts, p.Account)
		}
	}
	if now.Balance != 4000 || now.Booked || page.Period.Spent != 800 || strings.Join(accounts, ",") != "Joint account,Main account" ||
		strings.Join(page.Banks, ",") != "Example Bank,Sample Savings" || strings.Join(page.Accounts, ",") != "Main account,Joint account" {
		t.Errorf("got %s", asJSON(t, page))
	}

	// A second login at the same bank.
	second := b.approve(0, "Example Bank", b.now.AddDate(0, 0, 90), account("second", "Second account", ""))
	b.count("main", "joint", "second")
	b.read(second, counted("second", 0))
	if page := b.period(b.sam, 0); strings.Join(page.Banks, ",") != "Example Bank,Sample Savings" {
		t.Errorf("the banks are %v", page.Banks)
	}

	booked := counted("main", 1000)
	booked.Booked = true
	b.read(b.example, booked)
	if now := b.period(b.sam, 0).Period.Now; now.Balance != 4000 || !now.Booked {
		t.Errorf("with one booked balance: %+v", now)
	}
}

func TestNothingOfAnAccountLeftOutAppears(t *testing.T) {
	t.Parallel()
	b := twoBanks(t)
	b.count("joint")
	check := func(state model.PageState, purchases int) {
		t.Helper()
		page, list := b.period(b.alex, 0), b.purchases(b.alex)
		if page.State != state || len(list.Purchases) != purchases || strings.Join(page.Accounts, ",") != "Joint account" {
			t.Errorf("got %s with %d purchases of %v; want %s and %d", page.State, len(list.Purchases), page.Accounts, state, purchases)
		}
		for _, p := range list.Purchases {
			if p.Account != "Joint account" {
				t.Errorf("a purchase of %s is listed", p.Account)
			}
		}
	}
	check(model.StateLive, 1)
	joint := bought("2027-05-04", "2222", 700)
	joint.Account = "joint"
	b.read(b.sample, counted("joint", 3000, joint), leftOut("pocket"))
	check(model.StateLive, 2)
}

func TestEachPersonSeesTheWaysOfPayingThatAreTheirs(t *testing.T) {
	t.Parallel()
	h := withBankRows(t)
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Pays: []model.WayOwner{
		{Way: model.Way{Kind: model.WayCard, Last4: "7777"}, Person: h.sam.ID}, {Way: model.Way{Kind: model.WayDebit}, Person: h.sam.ID},
	}}))
	h.must(h.store.SavePicture(t.Context(), h.sam.ID, []byte("a picture")))
	list := func(ways []model.OwnedWay) string {
		var out []string
		for _, w := range ways {
			out = append(out, strings.Join([]string{string(w.Kind), w.Last4, w.Network, string(w.LastUsed), strconv.Itoa(int(w.Person))}, " "))
		}
		return strings.Join(out, "\n")
	}
	const all = `card 2222 mastercard 2027-05-04 2
card 1111 mastercard 2027-05-01 1
card 3333 visa 2027-04-06 1
card 7777   2
debit   2027-05-04 2
transfer   2027-05-01 1
other   2027-04-08 1`
	// The admin's own look-back cuts the figures, not the list of what the household pays with.
	h.limit(h.alex, model.LookBackPeriod)
	alex, err := h.Profile(t.Context(), h.alex)
	h.must(err)
	settings, err := h.Settings(t.Context())
	h.must(err)
	if list(alex.Ways) != all || list(settings.Ways) != all || len(alex.People) != 2 {
		t.Errorf("Alex gets %d people and\n%s\nSettings\n%s\nwant\n%s", len(alex.People), list(alex.Ways), list(settings.Ways), all)
	}
	sam, err := h.Profile(t.Context(), h.sam)
	h.must(err)
	if want := "card 2222 mastercard 2027-05-04 2\ncard 7777   2\ndebit   2027-05-04 2"; list(sam.Ways) != want {
		t.Errorf("Sam gets\n%s\nwant\n%s", list(sam.Ways), want)
	}
	if len(sam.People) != 1 || sam.People[0].ID != h.sam.ID || sam.Person.Email != "sam@example.com" || sam.Person.LookBack != model.LookBackMonth {
		t.Errorf("Sam is shown %+v", sam)
	}
	if !strings.HasPrefix(sam.Person.Picture, "/api/people/2/picture?v=") {
		t.Errorf("the picture is at %q", sam.Person.Picture)
	}
}

func TestSettingsListEachBankWithItsAccounts(t *testing.T) {
	t.Parallel()
	b := twoBanks(t)
	b.approve(b.sample, "Sample Savings", moment(t, "2027-06-15T23:30:00Z"), account("joint", "Joint account", "NL91ABNA0417164300"), account("pocket", "Pocket", ""))
	// The pocket, left out, was last read with the joint account two hours ago; only the age of what counts shows.
	b.read(b.sample, counted("joint", 3000))
	s, err := b.Settings(t.Context())
	b.must(err)
	const want = `[{"id":1,"country":"IE","name":"Example Bank","connected":true,"accessEnds":"2027-08-02","updated":"2027-05-04T11:30:00Z",` +
		`"accounts":[{"id":"main","name":"Main account","kind":"current","ending":"5678","currency":"EUR","state":"open","counts":true}]},` +
		`{"id":2,"country":"IE","name":"Sample Savings","connected":true,"accessEnds":"2027-06-16","updated":"2027-05-04T11:30:00Z",` +
		`"accounts":[{"id":"joint","name":"Joint account","kind":"current","ending":"4300","currency":"EUR","state":"open","counts":true},` +
		`{"id":"pocket","name":"Pocket","kind":"current","ending":"","currency":"EUR","state":"open","counts":false}]}]`
	if got := asJSON(t, s.Banks); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if s.People[0].TimeZone != "Europe/Dublin" || len(s.People) != 2 || s.Budget.Currency.Code != "EUR" || s.Budget.Transfers == nil {
		t.Errorf("got %s", asJSON(t, s))
	}
}

func TestAnAccountARenewalLeavesOutIsListedOnlyWhileItCounts(t *testing.T) {
	t.Parallel()
	b := twoBanks(t)
	b.approve(b.sample, "Sample Savings", b.now.AddDate(0, 0, 90), account("joint", "Joint account", "NL91ABNA0417164300"))
	s, err := b.Settings(t.Context())
	b.must(err)
	var listed []string
	for _, a := range s.Banks[1].Accounts {
		listed = append(listed, a.ID+" "+string(a.State))
	}
	if strings.Join(listed, ",") != "joint open" {
		t.Errorf("listed %v", listed)
	}
	b.approve(b.example, "Example Bank", b.now.AddDate(0, 0, 90), account("other", "Other", ""))
	s, err = b.Settings(t.Context())
	b.must(err)
	if a := s.Banks[0].Accounts; len(a) != 2 || a[0].ID != "main" || a[0].State != model.AccountNotApproved {
		t.Errorf("listed %+v", a)
	}
}

func TestSetupIsPickedUpWhereItWasLeft(t *testing.T) {
	t.Parallel()
	h := unclaimed(t, "2027-05-04T11:30:00Z")
	step := func(want model.SetupStep) {
		t.Helper()
		got, err := h.Setup(t.Context())
		h.must(err)
		if got.Step != want || (got.Settings == nil) != (want == model.SetupClaim) {
			t.Errorf("at the step %q with settings %v, want %q", got.Step, got.Settings != nil, want)
		}
		// The page reads every list without asking whether it is there.
		for _, list := range []string{"banks", "people", "ways", "transfers"} {
			if got.Settings != nil && !strings.Contains(asJSON(t, got), `"`+list+`":[`) {
				t.Errorf("at the step %q the list of %s is not a list", want, list)
			}
		}
	}
	step(model.SetupClaim)
	alex, err := h.store.Claim(t.Context(), "alex@example.com")
	h.must(err)
	step(model.SetupAdmin)
	name, zone := "Alex", "Europe/Dublin"
	h.must(h.store.ChangePerson(t.Context(), alex.ID, model.PersonChange{Name: &name, TimeZone: &zone}))
	step(model.SetupPeople)
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.Bank = model.BankID{Country: "IE", Name: "Example Bank"} }))
	step(model.SetupBank)
	conn := h.approve(0, "Example Bank", h.now, account("main", "Main", ""), account("other", "Other", ""))
	step(model.SetupBank) // it ran out before an account was ticked
	h.approve(conn, "Example Bank", h.now.AddDate(0, 0, 90), account("main", "Main", ""), account("other", "Other", ""))
	step(model.SetupAccounts)
	h.count("main")
	step(model.SetupTracking)
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackingAsked = true }))
	step(model.SetupBudget)
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.SetUp = true }))
	step(model.SetupDone)
	if got, _ := h.Setup(t.Context()); got.Bank.Name != "Example Bank" {
		t.Errorf("the bank chosen is %+v", got.Bank)
	}
}

func TestABudgetPreviewRefusesAnUnknownPickAndChangesNothing(t *testing.T) {
	t.Parallel()
	h := withBankRows(t)
	before, _ := h.Settings(t.Context())
	_, err := h.PreviewBudgets(t.Context(), model.BudgetEdit{Op: model.BudgetOpAdd, Input: model.BudgetInput{First: "2027-05-10", Matched: true, Pick: "no such transfer"}})
	if !errors.Is(err, model.ErrNotFound) {
		t.Errorf("an unknown pick gives %v", err)
	}
	if _, err := h.PreviewBudgets(t.Context(), model.BudgetEdit{Op: model.BudgetOpAdd, Input: model.BudgetInput{First: "2027-05-10", Amount: 3000, Rhythm: model.Rhythm{Every: model.Daily}}}); err != nil {
		t.Fatal(err)
	}
	if after, _ := h.Settings(t.Context()); !reflect.DeepEqual(after.Budgets, before.Budgets) {
		t.Errorf("a preview changed the budgets to %+v", after.Budgets)
	}
}

func TestAnEmptyListIsSentAsAList(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T11:30:00Z", 1000)
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{
		Pays: []model.WayOwner{{Way: model.Way{Kind: model.WayCard, Last4: "2222"}, Person: h.alex.ID}},
	}))
	profile, err := h.Profile(t.Context(), h.sam)
	h.must(err)
	page := h.period(h.sam, 0)
	for name, got := range map[string]any{"days": page.Period, "purchases": h.purchases(h.sam), "ways": profile,
		"access": page, "unusable": page, "missing": page} {
		if !strings.Contains(asJSON(t, got), `"`+name+`":[]`) {
			t.Errorf("%s is not an empty list in %s", name, asJSON(t, got))
		}
	}
}
