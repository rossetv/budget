package devbank_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/bank"
	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
)

const (
	application = "00000000-0000-4000-8000-000000000001"
	site        = "http://127.0.0.1:8080"
)

var (
	theBank = model.BankID{Country: devbank.Country, Name: devbank.Name}
	noon    = time.Date(2027, time.May, 4, 12, 30, 0, 0, devbank.Zone)
	keys    = sync.OnceValue(func() [2]*rsa.PrivateKey { return [2]*rsa.PrivateKey{newKey(), newKey()} })
)

func newKey() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
}

// visit is the app's own client before a pretend bank.
type visit struct {
	*bank.Client
	bank   *devbank.Bank
	server *httptest.Server
	ahead  atomic.Int64 // how far the clock of both has moved on from noon
	pages  atomic.Int64 // the pages of entries asked for
}

func start(t *testing.T) *visit {
	t.Helper()
	v := &visit{}
	now := func() time.Time { return noon.Add(time.Duration(v.ahead.Load())) }
	v.bank = devbank.New(devbank.Settings{Application: application, Key: &keys()[0].PublicKey, Site: site, Now: now})
	v.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/transactions") {
			v.pages.Add(1)
		}
		v.bank.ServeHTTP(w, r)
	}))
	t.Cleanup(v.server.Close)
	v.Client = bank.New(application, keys()[0], site, bank.WithBaseURL(v.server.URL), bank.WithClock(now))
	return v
}

// answer opens the bank's page as a browser does, presses a button and gives the address it leads to.
func (v *visit) answer(t *testing.T, button string) url.Values {
	t.Helper()
	address, err := v.Authorise(t.Context(), theBank, "a-state", noon.AddDate(0, 0, 90))
	if err != nil {
		t.Fatal(err)
	}
	path, ok := strings.CutPrefix(address, devbank.ApprovalSite)
	if !ok {
		t.Fatalf("the approval page is at %s", address)
	}
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	page, err := browser.Get(v.server.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	_ = page.Body.Close()
	if page.StatusCode != http.StatusOK {
		t.Fatalf("the approval page answered %d", page.StatusCode)
	}
	sent, err := browser.PostForm(v.server.URL+path, url.Values{"answer": {button}})
	if err != nil {
		t.Fatal(err)
	}
	_ = sent.Body.Close()
	back, err := sent.Location()
	if err != nil {
		t.Fatal(err)
	}
	if got := back.Scheme + "://" + back.Host + back.Path; got != site+"/connect/callback" {
		t.Fatalf("the bank leads back to %s", got)
	}
	return back.Query()
}

func (v *visit) connect(t *testing.T) model.Session {
	t.Helper()
	s, err := v.OpenSession(t.Context(), v.answer(t, "yes").Get("code"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (v *visit) entries(t *testing.T, a model.Account, since model.Date) []model.Entry {
	t.Helper()
	got, err := v.Entries(t.Context(), a, since, devbank.Zone, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTheAppReadsThePretendBankFromTheApprovalToTheLastPage(t *testing.T) {
	t.Parallel()
	v := start(t)
	q := v.answer(t, "yes")
	if q.Get("state") != "a-state" {
		t.Errorf("the state came back as %q", q.Get("state"))
	}
	s, err := v.OpenSession(t.Context(), q.Get("code"))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Accounts) != 2 || !s.ValidUntil.Equal(noon.AddDate(0, 0, 90)) {
		t.Fatalf("the approval covers %d accounts until %s", len(s.Accounts), s.ValidUntil)
	}
	if _, err := v.OpenSession(t.Context(), q.Get("code")); err == nil {
		t.Error("the code worked twice")
	}

	for i, want := range []struct {
		balance        model.Cents
		entries, pages int
	}{{563_13, 198, 4}, {5212_49, 57, 2}} {
		v.pages.Store(0)
		balance, err := v.Balance(t.Context(), s.Accounts[i], nil)
		if err != nil || balance != want.balance {
			t.Errorf("account %d has the balance %d (%v), not %d", i, balance, err, want.balance)
		}
		references := map[string]bool{}
		for _, e := range v.entries(t, s.Accounts[i], "") {
			references[e.Reference] = true
		}
		if len(references) != want.entries || int(v.pages.Load()) != want.pages {
			t.Errorf("account %d gave %d different entries on %d pages, not %d on %d",
				i, len(references), v.pages.Load(), want.entries, want.pages)
		}
	}
}

func TestAReadFromADayLeavesOutWhatIsOlder(t *testing.T) {
	t.Parallel()
	v := start(t)
	main := v.connect(t).Accounts[0]
	got := v.entries(t, main, "2027-03-01")
	for _, e := range got {
		if e.BookingDate < "2027-03-01" {
			t.Fatalf("an entry of %s came too", e.BookingDate)
		}
	}
	// More than one page, so that the day must hold on the later ones as well.
	if len(got) <= 100 || len(got) >= 198 {
		t.Errorf("%d entries came", len(got))
	}
}

func TestSayingNoGivesNoCode(t *testing.T) {
	t.Parallel()
	q := start(t).answer(t, "no")
	if q.Has("code") || q.Get("error") == "" || q.Get("state") != "a-state" {
		t.Errorf("the bank led back with %v", q)
	}
}

func TestTheBankMovesOnADay(t *testing.T) {
	t.Parallel()
	v := start(t)
	main := v.connect(t).Accounts[0]
	before := map[string]string{}
	for _, e := range v.entries(t, main, "") {
		before[e.Reference] = e.Status
	}
	v.bank.Serve(devbank.Later())
	var added, booked int
	for _, e := range v.entries(t, main, "") {
		was, known := before[e.Reference]
		delete(before, e.Reference)
		switch {
		case !known:
			added++
		case was != e.Status:
			booked++
		}
	}
	if added != 2 || booked != 1 || len(before) != 1 {
		t.Errorf("%d entries were added, %d booked and %d left", added, booked, len(before))
	}
}

func TestEachTroubleGivesTheClientItsError(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		trouble func(*visit)
		want    error
		retryAt time.Time
	}{
		{"refused without a time", func(v *visit) { v.bank.Refuse(0) }, model.ErrRefused, time.Time{}},
		{"refused with a time", func(v *visit) { v.bank.Refuse(2 * time.Hour) }, model.ErrRefused, noon.Add(2 * time.Hour)},
		{"access ended", func(v *visit) { v.bank.EndAccess() }, model.ErrAccessEnded, time.Time{}},
		{"access ran out", func(v *visit) { v.ahead.Store(int64(91 * 24 * time.Hour)) }, model.ErrAccessEnded, time.Time{}},
		{"down", func(v *visit) { v.bank.GoDown() }, model.ErrUnavailable, time.Time{}},
		{"slower than anyone waits", func(v *visit) { v.bank.SlowDown(time.Hour) }, model.ErrUnavailable, time.Time{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			v := start(t)
			main := v.connect(t).Accounts[0]
			tc.trouble(v)
			ctx := t.Context()
			if errors.Is(tc.want, model.ErrUnavailable) {
				short, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
				defer cancel()
				ctx = short
			}
			_, err := v.Entries(ctx, main, "", devbank.Zone, nil)
			if !errors.Is(err, tc.want) {
				t.Fatalf("the client gave %v, not %v", err, tc.want)
			}
			var refused *model.RefusedError
			if errors.As(err, &refused) && !refused.RetryAt.Equal(tc.retryAt) {
				t.Errorf("the next try may be at %s, not %s", refused.RetryAt, tc.retryAt)
			}
		})
	}
}

func TestTroubleIsOverOnceTheBankRecovers(t *testing.T) {
	t.Parallel()
	v := start(t)
	main := v.connect(t).Accounts[0]
	v.bank.Refuse(0)
	v.bank.GoDown()
	v.bank.SlowDown(time.Hour)
	v.bank.Recover()
	v.entries(t, main, "")
}

func TestOnlyANewApprovalGivesAccessBack(t *testing.T) {
	t.Parallel()
	v := start(t)
	old := v.connect(t).Accounts[0]
	v.bank.EndAccess()
	renewed := v.connect(t).Accounts[0]
	if renewed.Hash != old.Hash {
		t.Error("the account is not the same one after a new approval")
	}
	v.entries(t, renewed, "")
	if _, err := v.Balance(t.Context(), old, nil); !errors.Is(err, model.ErrAccessEnded) {
		t.Errorf("under the old approval the client gave %v", err)
	}
}

func TestABadlySignedRequestIsTurnedDown(t *testing.T) {
	t.Parallel()
	v := start(t)
	at := func(d time.Duration) bank.Option {
		return bank.WithClock(func() time.Time { return noon.Add(d) })
	}
	for name, client := range map[string]*bank.Client{
		"another key":         bank.New(application, keys()[1], site, bank.WithBaseURL(v.server.URL), at(0)),
		"another application": bank.New("00000000-0000-4000-8000-000000000002", keys()[0], site, bank.WithBaseURL(v.server.URL), at(0)),
		"signed an hour ago":  bank.New(application, keys()[0], site, bank.WithBaseURL(v.server.URL), at(-time.Hour)),
	} {
		if _, err := client.Banks(t.Context()); err == nil {
			t.Errorf("%s: the bank answered", name)
		}
	}
	if banks, err := v.Banks(t.Context()); err != nil || len(banks) == 0 {
		t.Errorf("the right one got %d banks and %v", len(banks), err)
	}
}

func TestTheBankLeadsBackOnlyToTheRegisteredSite(t *testing.T) {
	t.Parallel()
	v := start(t)
	elsewhere := bank.New(application, keys()[0], "https://elsewhere.example", bank.WithBaseURL(v.server.URL),
		bank.WithClock(func() time.Time { return noon }))
	if _, err := elsewhere.Authorise(t.Context(), theBank, "a-state", noon.AddDate(0, 0, 90)); err == nil {
		t.Error("the bank would lead back to a site that is not registered")
	}
}

// read gives what the client makes of a ledger at its moment: the main account, then the savings.
func read(t *testing.T, l devbank.Ledger) (balance model.Cents, main, savings []model.Entry) {
	t.Helper()
	v := start(t)
	s := v.connect(t)
	v.bank.Serve(l)
	balance, err := v.Balance(t.Context(), s.Accounts[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	return balance, v.entries(t, s.Accounts[0], ""), v.entries(t, s.Accounts[1], "")
}

func at(e model.Entry) time.Time {
	seconds, err := strconv.ParseInt(e.Reference[:8], 16, 64)
	if err != nil {
		panic(err)
	}
	return time.Unix(seconds, 0).In(devbank.Zone)
}

func TestAMovedLedgerEndsAtItsMoment(t *testing.T) {
	t.Parallel()
	_, before, _ := read(t, devbank.First())
	for _, moment := range []time.Time{
		time.Date(2026, time.January, 14, 6, 0, 0, 0, devbank.Zone),
		time.Date(2027, time.July, 6, 0, 20, 0, 0, devbank.Zone),
	} {
		t.Run(string(model.DateOf(moment)), func(t *testing.T) {
			t.Parallel()
			balance, main, savings := read(t, devbank.First().At(moment))
			if balance != 563_13 || len(main) != len(before) {
				t.Fatalf("the balance is %d, with %d entries", balance, len(main))
			}
			days := model.Date("2027-05-04").DaysTo(model.DateOf(moment))
			own := map[string]bool{}
			for i, e := range main {
				was, is := at(before[i]), at(e)
				if is.After(moment) || model.DateOf(is) != model.DateOf(was).AddDays(days) {
					t.Errorf("the entry of %s is now of %s", was, is)
				}
				if e.Amount != before[i].Amount {
					t.Errorf("the entry of %s has another amount", was)
				}
				own[e.Reference] = true
			}
			if main[0].BookingDate != model.DateOf(moment) {
				t.Errorf("the last purchase is booked on %s", main[0].BookingDate)
			}
			shared := 0
			for _, e := range savings {
				if own[e.Reference] {
					shared++
				}
			}
			if shared < 12 {
				t.Errorf("only %d moves between the accounts are still on both sides", shared)
			}
		})
	}
}

func TestGoingBackGivesTheBalanceOfThen(t *testing.T) {
	t.Parallel()
	for end, want := range map[model.Date]model.Cents{"2027-04-29": 403_80, "2027-03-11": 685_26} {
		last, _ := time.ParseInLocation("2006-01-02 15:04", string(end)+" 23:59", devbank.Zone)
		balance, main, _ := read(t, devbank.First().Until(last))
		if balance != want || at(main[0]).After(last) {
			t.Errorf("at the end of %s the balance is %d, not %d, and the last entry is of %s", end, balance, want, at(main[0]))
		}
	}
}
