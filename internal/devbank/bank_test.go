package devbank_test

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
)

const (
	application = "00000000-0000-4000-8000-000000000001"
	site        = "http://127.0.0.1:8080"
)

var (
	noon = time.Date(2027, time.May, 4, 12, 30, 0, 0, devbank.Zone)
	keys = sync.OnceValue(func() [2]*rsa.PrivateKey { return [2]*rsa.PrivateKey{newKey(), newKey()} })
	// The longest approval each bank gives, as its entry in the list says.
	longest = map[string]time.Duration{devbank.Example: 180 * 24 * time.Hour, devbank.Sample: 90 * 24 * time.Hour, "Pocketful": 90 * 24 * time.Hour}
)

func newKey() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
}

// visit calls the pretend bank as Enable Banking's clients do.
type visit struct {
	bank   *devbank.Bank
	server *httptest.Server
	ahead  atomic.Int64 // how far the clock has moved on from noon
	pages  atomic.Int64 // the pages of entries asked for
}

func start(t *testing.T) *visit {
	t.Helper()
	v := &visit{}
	v.bank = devbank.New(devbank.Settings{Application: application, Key: &keys()[0].PublicKey, Site: site, Now: v.now})
	v.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/transactions") {
			v.pages.Add(1)
		}
		v.bank.ServeHTTP(w, r)
	}))
	t.Cleanup(v.server.Close)
	return v
}

func (v *visit) now() time.Time { return noon.Add(time.Duration(v.ahead.Load())) }

func token(key *rsa.PrivateKey, app string, at time.Time) string {
	t := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer: "enablebanking.com", Audience: jwt.ClaimStrings{"api.enablebanking.com"},
		IssuedAt: jwt.NewNumericDate(at), ExpiresAt: jwt.NewNumericDate(at.Add(5 * time.Minute)),
	})
	t.Header["kid"] = app
	s, err := t.SignedString(key)
	if err != nil {
		panic(err)
	}
	return s
}

// reply is what the bank answered: its status, its Retry-After and its error code, if any.
type reply struct {
	status     int
	retryAfter string
	code       string
}

// call makes one request signed as the app signs it, and decodes a good answer into out.
func (v *visit) call(t *testing.T, method, path string, body, out any) reply {
	t.Helper()
	return v.callAs(t, token(keys()[0], application, v.now()), method, path, body, out)
}

func (v *visit) callAs(t *testing.T, tok, method, path string, body, out any) reply {
	t.Helper()
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequestWithContext(t.Context(), method, v.server.URL+path, &payload)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	got := reply{status: resp.StatusCode, retryAfter: resp.Header.Get("Retry-After")}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		got.code = e.Error
		return got
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	return got
}

func (v *visit) authorise(t *testing.T, bank string, until time.Time) (string, reply) {
	t.Helper()
	var out struct {
		URL string `json:"url"`
	}
	r := v.call(t, http.MethodPost, "/auth", map[string]any{
		"access": map[string]any{"valid_until": until.UTC().Format(time.RFC3339)},
		"aspsp":  map[string]any{"name": bank, "country": devbank.Country},
		"state":  "a-state", "redirect_url": site + "/connect/callback", "psu_type": "personal",
	}, &out)
	return out.URL, r
}

// answer opens the bank's page as a browser does, presses a button and gives the address it leads to.
func (v *visit) answer(t *testing.T, bank, button string) url.Values {
	t.Helper()
	address, r := v.authorise(t, bank, v.now().Add(longest[bank]))
	if r.status != http.StatusOK {
		t.Fatalf("the approval was refused: %+v", r)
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

type session struct {
	Accounts []struct {
		UID      *string `json:"uid"`
		Hash     string  `json:"identification_hash"`
		Currency string  `json:"currency"`
	} `json:"accounts"`
	Access struct {
		ValidUntil time.Time `json:"valid_until"`
	} `json:"access"`
}

func (v *visit) open(t *testing.T, code string) (session, reply) {
	t.Helper()
	var s session
	r := v.call(t, http.MethodPost, "/sessions", map[string]string{"code": code}, &s)
	return s, r
}

// connect approves the bank and gives the uid of each account, by its lasting name.
func (v *visit) connect(t *testing.T, bank string) map[string]string {
	t.Helper()
	s, r := v.open(t, v.answer(t, bank, "yes").Get("code"))
	if r.status != http.StatusOK {
		t.Fatalf("no session: %+v", r)
	}
	uids := map[string]string{}
	for _, a := range s.Accounts {
		if a.UID != nil {
			uids[a.Hash] = *a.UID
		}
	}
	return uids
}

type entry = map[string]any

// read gives every entry of an account from a day on, following the continuation keys.
func (v *visit) read(t *testing.T, uid, from string) ([]entry, reply) {
	t.Helper()
	var all []entry
	q := url.Values{}
	if from != "" {
		q.Set("date_from", from)
	}
	for {
		var page struct {
			Transactions []entry `json:"transactions"`
			More         *string `json:"continuation_key"`
		}
		if r := v.call(t, http.MethodGet, "/accounts/"+uid+"/transactions?"+q.Encode(), nil, &page); r.status != http.StatusOK {
			return nil, r
		}
		all = append(all, page.Transactions...)
		if page.More == nil {
			return all, reply{status: http.StatusOK}
		}
		q = url.Values{"continuation_key": {*page.More}}
	}
}

func (v *visit) entries(t *testing.T, uid string) []entry {
	t.Helper()
	all, r := v.read(t, uid, "")
	if r.status != http.StatusOK {
		t.Fatalf("the entries were refused: %+v", r)
	}
	return all
}

type balance struct {
	Kind   string `json:"balance_type"`
	Amount struct {
		Currency string `json:"currency"`
		Amount   string `json:"amount"`
	} `json:"balance_amount"`
}

func (v *visit) balances(t *testing.T, uid string) []balance {
	t.Helper()
	var out struct {
		Balances []balance `json:"balances"`
	}
	if r := v.call(t, http.MethodGet, "/accounts/"+uid+"/balances", nil, &out); r.status != http.StatusOK {
		t.Fatalf("the balance was refused: %+v", r)
	}
	return out.Balances
}

func str(e entry, key string) string { s, _ := e[key].(string); return s }

func amount(e entry) string { return e["transaction_amount"].(map[string]any)["amount"].(string) }

func name(e entry, side string) string { s, _ := e[side].(map[string]any)["name"].(string); return s }

func TestEachBankApprovesItsOwnAccountsForItsOwnTime(t *testing.T) {
	t.Parallel()
	v := start(t)
	for _, tc := range []struct {
		bank       string
		accounts   []string
		currencies string
	}{
		{devbank.Example, []string{devbank.Main, devbank.Pocket}, "EUR EUR"},
		{devbank.Sample, []string{devbank.Everyday}, "USD"},
		{"Pocketful", nil, ""},
	} {
		q := v.answer(t, tc.bank, "yes")
		if q.Get("state") != "a-state" {
			t.Errorf("%s: the state came back as %q", tc.bank, q.Get("state"))
		}
		s, r := v.open(t, q.Get("code"))
		if r.status != http.StatusOK {
			t.Fatalf("%s: no session: %+v", tc.bank, r)
		}
		var hashes, currencies []string
		for _, a := range s.Accounts {
			hashes, currencies = append(hashes, a.Hash), append(currencies, a.Currency)
			if a.UID == nil {
				t.Errorf("%s: an account has no uid", tc.bank)
			}
		}
		if strings.Join(hashes, " ") != strings.Join(tc.accounts, " ") || strings.Join(currencies, " ") != tc.currencies {
			t.Errorf("%s approved %v in %v", tc.bank, hashes, currencies)
		}
		if !s.Access.ValidUntil.Equal(noon.Add(longest[tc.bank])) {
			t.Errorf("%s gives access until %s", tc.bank, s.Access.ValidUntil)
		}
		if _, r := v.open(t, q.Get("code")); r.status == http.StatusOK {
			t.Errorf("%s: the code worked twice", tc.bank)
		}
	}
	if _, r := v.authorise(t, devbank.Sample, noon.Add(longest[devbank.Example])); r.status == http.StatusOK {
		t.Error("Sample Savings gave access for longer than it can")
	}
}

func TestTheAppReadsEveryPageOfEachAccount(t *testing.T) {
	t.Parallel()
	v := start(t)
	uids := v.connect(t, devbank.Example)
	for _, want := range []struct {
		account        string
		balance        string
		entries, pages int
	}{{devbank.Main, "563.13", 201, 5}, {devbank.Pocket, "5212.49", 57, 2}} {
		v.pages.Store(0)
		got := v.balances(t, uids[want.account])
		if len(got) != 1 || got[0].Kind != "ITAV" || got[0].Amount.Amount != want.balance || got[0].Amount.Currency != "EUR" {
			t.Errorf("%s has the balances %+v", want.account, got)
		}
		references := map[string]bool{}
		for _, e := range v.entries(t, uids[want.account]) {
			references[str(e, "entry_reference")] = true
		}
		if len(references) != want.entries || int(v.pages.Load()) != want.pages {
			t.Errorf("%s gave %d different entries on %d pages, not %d on %d",
				want.account, len(references), v.pages.Load(), want.entries, want.pages)
		}
	}
}

func TestSampleSavingsSaysLessThanExampleBank(t *testing.T) {
	t.Parallel()
	v := start(t)
	uid := v.connect(t, devbank.Sample)[devbank.Everyday]
	if got := v.balances(t, uid); len(got) != 1 || got[0].Kind != "CLBD" || got[0].Amount.Currency != "USD" {
		t.Errorf("the balances are %+v", got)
	}
	all := v.entries(t, uid)
	shared := map[string]int{}
	alike := map[string]int{}
	var pending, valueOnly int
	for _, e := range all {
		if ref := str(e, "entry_reference"); ref != "" {
			shared[ref]++
		}
		code := e["bank_transaction_code"].(map[string]any)["code"].(string)
		if _, err := strconv.Atoi(code); err != nil {
			t.Errorf("the code %q is not a number", code)
		}
		if e["transaction_amount"].(map[string]any)["currency"] != "USD" {
			t.Errorf("an entry is in %v", e["transaction_amount"])
		}
		if e["debtor_account_additional_identification"] != nil || e["creditor_account_additional_identification"] != nil {
			t.Error("an entry names a card")
		}
		if str(e, "transaction_date") == "" {
			t.Error("an entry does not say when it was made")
		}
		switch {
		case e["status"] == model.StatusPending:
			pending++
			if e["booking_date"] != nil {
				t.Error("a pending entry is booked")
			}
		case e["booking_date"] == nil && str(e, "value_date") != "":
			valueOnly++
		}
		raw, _ := json.Marshal(e)
		alike[string(raw)]++
	}
	if len(shared) != 1 || shared["0000004471"] != 2 {
		t.Errorf("the references given are %v", shared)
	}
	var twins int
	for _, n := range alike {
		if n > 1 {
			twins++
		}
	}
	if pending == 0 || valueOnly != 1 || twins == 0 || len(all) < 100 {
		t.Errorf("of %d entries, %d are pending, %d booked with only a value date, and %d come twice", len(all), pending, valueOnly, twins)
	}
}

func TestAnAccountInYenHasNoDecimals(t *testing.T) {
	t.Parallel()
	v := start(t)
	v.bank.Serve(devbank.Plain("JPY"))
	uid := v.connect(t, devbank.Sample)[devbank.Everyday]
	if got := v.balances(t, uid); got[0].Amount.Amount != "141277" || got[0].Amount.Currency != "JPY" {
		t.Errorf("the balance is %+v", got[0].Amount)
	}
	for _, e := range v.entries(t, uid) {
		if strings.Contains(amount(e), ".") {
			t.Fatalf("an entry is of %s", amount(e))
		}
	}
}

func TestAReadFromADayLeavesOutWhatIsOlder(t *testing.T) {
	t.Parallel()
	v := start(t)
	main := v.connect(t, devbank.Example)[devbank.Main]
	got, r := v.read(t, main, "2027-03-01")
	if r.status != http.StatusOK {
		t.Fatal(r)
	}
	for _, e := range got {
		if str(e, "booking_date") < "2027-03-01" {
			t.Fatalf("an entry of %s came too", str(e, "booking_date"))
		}
	}
	// More than one page, so that the day must hold on the later ones as well.
	if len(got) <= 100 || len(got) >= 198 {
		t.Errorf("%d entries came", len(got))
	}
}

func TestSayingNoGivesNoCode(t *testing.T) {
	t.Parallel()
	q := start(t).answer(t, devbank.Sample, "no")
	if q.Has("code") || q.Get("error") == "" || q.Get("state") != "a-state" {
		t.Errorf("the bank led back with %v", q)
	}
}

func TestTheBankMovesOnADay(t *testing.T) {
	t.Parallel()
	v := start(t)
	main := v.connect(t, devbank.Example)[devbank.Main]
	before := map[string]string{}
	for _, e := range v.entries(t, main) {
		before[str(e, "entry_reference")] = str(e, "status")
	}
	v.bank.Serve(devbank.Later())
	var added, booked int
	for _, e := range v.entries(t, main) {
		was, known := before[str(e, "entry_reference")]
		delete(before, str(e, "entry_reference"))
		switch {
		case !known:
			added++
		case was != str(e, "status"):
			booked++
		}
	}
	if added != 2 || booked != 1 || len(before) != 1 {
		t.Errorf("%d entries were added, %d booked and %d left", added, booked, len(before))
	}
}

func TestTroubleAtOneBankLeavesTheOtherAlone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		trouble func(*visit)
		want    reply
	}{
		{"refused without a time", func(v *visit) { v.bank.Refuse(devbank.Example, 0) }, reply{http.StatusTooManyRequests, "", "ASPSP_RATE_LIMIT_EXCEEDED"}},
		{"refused with a time", func(v *visit) { v.bank.Refuse(devbank.Example, 2*time.Hour) }, reply{http.StatusTooManyRequests, "7200", "ASPSP_RATE_LIMIT_EXCEEDED"}},
		{"access ended", func(v *visit) { v.bank.EndAccess(devbank.Example) }, reply{http.StatusUnauthorized, "", "EXPIRED_SESSION"}},
		{"down", func(v *visit) { v.bank.GoDown(devbank.Example) }, reply{http.StatusServiceUnavailable, "", "ASPSP_ERROR"}},
		{"closed", func(v *visit) { v.bank.Close(devbank.Main) }, reply{http.StatusUnprocessableEntity, "", "ASPSP_ACCOUNT_NOT_ACCESSIBLE"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			v := start(t)
			main := v.connect(t, devbank.Example)[devbank.Main]
			other := v.connect(t, devbank.Sample)[devbank.Everyday]
			tc.trouble(v)
			if _, got := v.read(t, main, ""); got != tc.want {
				t.Errorf("Example Bank answered %+v, not %+v", got, tc.want)
			}
			v.entries(t, other)
		})
	}
}

func TestABankThatRefusesItsHistoryGivesItFromADayAndItsBalance(t *testing.T) {
	t.Parallel()
	v := start(t)
	main := v.connect(t, devbank.Example)[devbank.Main]
	v.bank.RefuseHistory(devbank.Example)
	if _, got := v.read(t, main, ""); got != (reply{http.StatusBadRequest, "", "ASPSP_ERROR"}) {
		t.Errorf("asked for everything, it answered %+v", got)
	}
	if got, r := v.read(t, main, "2027-03-01"); r.status != http.StatusOK || len(got) == 0 {
		t.Errorf("asked from a day, it gave %d entries and %+v", len(got), r)
	}
	v.balances(t, main)
}

func TestARefusalWithATimeRelentsThen(t *testing.T) {
	t.Parallel()
	v := start(t)
	main := v.connect(t, devbank.Example)[devbank.Main]
	v.bank.Refuse(devbank.Example, 2*time.Hour)
	v.ahead.Store(int64(2 * time.Hour))
	v.entries(t, main)
}

func TestASlowBankHoldsBackOnlyItsOwnReads(t *testing.T) {
	t.Parallel()
	v := start(t)
	main := v.connect(t, devbank.Example)[devbank.Main]
	other := v.connect(t, devbank.Sample)[devbank.Everyday]
	v.bank.SlowDown(devbank.Example, time.Hour)
	v.balances(t, other)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, v.server.URL+"/accounts/"+main+"/balances", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token(keys()[0], application, v.now()))
	if resp, err := (&http.Client{Timeout: 100 * time.Millisecond}).Do(req); err == nil {
		_ = resp.Body.Close()
		t.Errorf("the slow bank answered %d at once", resp.StatusCode)
	}
}

func TestTroubleIsOverOnceTheBankRecovers(t *testing.T) {
	t.Parallel()
	v := start(t)
	main := v.connect(t, devbank.Example)[devbank.Main]
	v.bank.Refuse(devbank.Example, 0)
	v.bank.GoDown(devbank.Example)
	v.bank.SlowDown(devbank.Example, time.Hour)
	v.bank.Recover(devbank.Example)
	v.entries(t, main)
}

func TestEachApprovalEndsAtItsOwnTime(t *testing.T) {
	t.Parallel()
	v := start(t)
	main := v.connect(t, devbank.Example)[devbank.Main]
	other := v.connect(t, devbank.Sample)[devbank.Everyday]
	v.ahead.Store(int64(longest[devbank.Sample]))
	if _, got := v.read(t, other, ""); got.code != "EXPIRED_SESSION" {
		t.Errorf("after its 90 days Sample Savings answered %+v", got)
	}
	v.entries(t, main)
}

func TestOnlyANewApprovalGivesAccessBack(t *testing.T) {
	t.Parallel()
	v := start(t)
	old := v.connect(t, devbank.Example)[devbank.Main]
	v.bank.EndAccess(devbank.Example)
	renewed := v.connect(t, devbank.Example)[devbank.Main]
	if renewed == "" || renewed == old {
		t.Fatalf("the new approval gave the uid %q", renewed)
	}
	v.entries(t, renewed)
	if _, got := v.read(t, old, ""); got.code != "EXPIRED_SESSION" {
		t.Errorf("under the old approval the bank answered %+v", got)
	}
}

func TestAClosedAccountIsApprovedWithoutAUid(t *testing.T) {
	t.Parallel()
	v := start(t)
	v.connect(t, devbank.Example)
	v.bank.Close(devbank.Pocket)
	s, _ := v.open(t, v.answer(t, devbank.Example, "yes").Get("code"))
	if len(s.Accounts) != 2 || s.Accounts[0].UID == nil || s.Accounts[1].Hash != devbank.Pocket || s.Accounts[1].UID != nil {
		t.Fatalf("the approval lists %+v", s.Accounts)
	}
	v.entries(t, *s.Accounts[0].UID)
}

func TestABadlySignedRequestIsTurnedDown(t *testing.T) {
	t.Parallel()
	v := start(t)
	for name, tok := range map[string]string{
		"another key":         token(keys()[1], application, noon),
		"another application": token(keys()[0], "00000000-0000-4000-8000-000000000002", noon),
		"signed an hour ago":  token(keys()[0], application, noon.Add(-time.Hour)),
	} {
		if r := v.callAs(t, tok, http.MethodGet, "/aspsps", nil, nil); r.status != http.StatusUnauthorized {
			t.Errorf("%s: the bank answered %d", name, r.status)
		}
	}
	if r := v.call(t, http.MethodGet, "/aspsps", nil, nil); r.status != http.StatusOK {
		t.Errorf("the right one got %d", r.status)
	}
}

func TestTheBankLeadsBackOnlyToTheRegisteredSite(t *testing.T) {
	t.Parallel()
	v := start(t)
	r := v.call(t, http.MethodPost, "/auth", map[string]any{
		"access": map[string]any{"valid_until": noon.AddDate(0, 0, 90).UTC().Format(time.RFC3339)},
		"aspsp":  map[string]any{"name": devbank.Example, "country": devbank.Country},
		"state":  "a-state", "redirect_url": "https://elsewhere.example/connect/callback", "psu_type": "personal",
	}, nil)
	if r.status == http.StatusOK {
		t.Error("the bank would lead back to a site that is not registered")
	}
}

// served gives the balance of the current account and the entries of both accounts of Example Bank.
func served(t *testing.T, l devbank.Ledger) (string, []entry, []entry) {
	t.Helper()
	v := start(t)
	uids := v.connect(t, devbank.Example)
	v.bank.Serve(l)
	return v.balances(t, uids[devbank.Main])[0].Amount.Amount, v.entries(t, uids[devbank.Main]), v.entries(t, uids[devbank.Pocket])
}

func at(e entry) time.Time {
	seconds, err := strconv.ParseInt(str(e, "entry_reference")[:8], 16, 64)
	if err != nil {
		panic(err)
	}
	return time.Unix(seconds, 0).In(devbank.Zone)
}

func isPay(e entry) bool { return name(e, "debtor") == "Lakeside Studio Ltd" }

func without(all []entry, drop func(entry) bool) (kept, dropped []entry) {
	for _, e := range all {
		if drop(e) {
			dropped = append(dropped, e)
		} else {
			kept = append(kept, e)
		}
	}
	return kept, dropped
}

var moments = []time.Time{
	time.Date(2026, time.January, 14, 6, 0, 0, 0, devbank.Zone),
	time.Date(2027, time.March, 24, 23, 0, 0, 0, devbank.Zone),
	time.Date(2027, time.July, 6, 0, 20, 0, 0, devbank.Zone),
}

func TestAMovedLedgerEndsAtItsMoment(t *testing.T) {
	t.Parallel()
	_, first, _ := served(t, devbank.First())
	before, _ := without(first, isPay)
	for _, moment := range moments {
		t.Run(string(model.DateOf(moment)), func(t *testing.T) {
			t.Parallel()
			balance, all, savings := served(t, devbank.First().At(moment))
			main, _ := without(all, isPay)
			if balance != "563.13" || len(main) != len(before) {
				t.Fatalf("the balance is %s, with %d entries", balance, len(main))
			}
			days := model.Date("2027-05-04").DaysTo(model.DateOf(moment))
			own := map[string]bool{}
			for i, e := range main {
				was, is := at(before[i]), at(e)
				if is.After(moment) || model.DateOf(is) != model.DateOf(was).AddDays(days) {
					t.Errorf("the entry of %s is now of %s", was, is)
				}
				if amount(e) != amount(before[i]) {
					t.Errorf("the entry of %s has another amount", was)
				}
				own[str(e, "entry_reference")] = true
			}
			if str(main[0], "booking_date") != string(model.DateOf(moment)) {
				t.Errorf("the last purchase is booked on %s", str(main[0], "booking_date"))
			}
			shared := 0
			for _, e := range savings {
				if own[str(e, "entry_reference")] {
					shared++
				}
			}
			if shared < 12 {
				t.Errorf("only %d moves between the accounts are still on both sides", shared)
			}
		})
	}
}

func TestPayComesOnThe25thOfEachOfTheLastThreeMonthsWherever(t *testing.T) {
	t.Parallel()
	for _, moment := range moments {
		_, all, _ := served(t, devbank.First().At(moment))
		pay, _ := without(all, func(e entry) bool { return !isPay(e) })
		var months []time.Month
		for _, e := range pay {
			day := at(e)
			if day.Day() != 25 || !day.Before(moment) || moment.Sub(day) > 91*24*time.Hour || amount(e) != "1750.00" {
				t.Errorf("at %s pay came on %s", moment, day)
			}
			months = append(months, day.Month())
		}
		if len(months) != 3 || months[0] == months[1] || months[1] == months[2] {
			t.Errorf("at %s pay came in %v", moment, months)
		}
	}
}

func TestDailyTopUpsComeEachMorningInPlaceOfTheOthers(t *testing.T) {
	t.Parallel()
	moment := moments[1]
	_, main, savings := served(t, devbank.First().Daily(40_00).At(moment))
	out := map[string]bool{}
	for _, e := range savings {
		if e["credit_debit_indicator"] == "DBIT" {
			out[str(e, "entry_reference")] = true
		}
	}
	days := map[string]int{}
	for _, e := range main {
		if e["credit_debit_indicator"] == "CRDT" && out[str(e, "entry_reference")] {
			if amount(e) != "40.00" {
				t.Errorf("a top-up of %s came on %s", amount(e), str(e, "booking_date"))
			}
			days[str(e, "booking_date")]++
		}
	}
	if len(days) != 91 {
		t.Errorf("top-ups came on %d days", len(days))
	}
	for day, n := range days {
		if n != 1 {
			t.Errorf("%d top-ups came on %s", n, day)
		}
	}
}

func TestGoingBackGivesTheBalanceOfThen(t *testing.T) {
	t.Parallel()
	for end, want := range map[model.Date]string{"2027-04-29": "403.80", "2027-03-11": "685.26"} {
		last, _ := time.ParseInLocation("2006-01-02 15:04", string(end)+" 23:59", devbank.Zone)
		balance, all, _ := served(t, devbank.First().Until(last))
		main, _ := without(all, isPay)
		if balance != want || at(main[0]).After(last) {
			t.Errorf("at the end of %s the balance is %s, not %s, and the last entry is of %s", end, balance, want, at(main[0]))
		}
	}
}

func TestTwentyFiveCardsAreUsedLatelyOrLongAgoOrNever(t *testing.T) {
	t.Parallel()
	_, all, _ := served(t, devbank.First().WithCards())
	first, last := map[string]time.Time{}, map[string]time.Time{}
	shops := map[string]bool{}
	for _, e := range all {
		ids, _ := e["debtor_account_additional_identification"].([]any)
		if len(ids) == 0 {
			continue
		}
		card := str(ids[0].(map[string]any), "identification")
		day := at(e)
		if day.After(noon) {
			t.Errorf("card %s paid on %s, after the moment", card, day)
		}
		if l, ok := last[card]; !ok || day.After(l) {
			last[card] = day
		}
		if f, ok := first[card]; !ok || day.Before(f) {
			first[card] = day
		}
		shops[str(e["creditor"].(map[string]any), "name")] = true
	}
	if len(devbank.Cards) != 25 {
		t.Fatalf("there are %d cards", len(devbank.Cards))
	}
	lately, long, used := 0, 0, 0
	for _, card := range devbank.Cards {
		if _, ok := last[card]; ok {
			used++
		}
		switch l, ok := last[card]; {
		case !ok:
		case noon.Sub(l) < 42*24*time.Hour:
			lately++
		case noon.Sub(first[card]) > 60*24*time.Hour:
			long++
		default:
			t.Errorf("card %s was last used on %s and first on %s", card, l, first[card])
		}
	}
	if lately != 14 || long != 6 || used != 20 {
		t.Errorf("%d cards lately, %d only long ago, %d used at all", lately, long, used)
	}
	if len(shops) < 10 {
		t.Errorf("only %d shops", len(shops))
	}
}

func TestThePretendRateSourceAnswersAnyDay(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(devbank.Rates())
	t.Cleanup(server.Close)
	resp, err := http.Get(server.URL + devbank.RatesPath + "?fdate=04.05.2027")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body bytes.Buffer
	_, _ = body.ReadFrom(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body.String(), "<title>EUR</title>") {
		t.Errorf("got %d %q", resp.StatusCode, body.String())
	}
	bad, err := http.Get(server.URL + devbank.RatesPath + "?fdate=yesterday")
	if err != nil {
		t.Fatal(err)
	}
	_ = bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Errorf("a bad day gave %d", bad.StatusCode)
	}
}
