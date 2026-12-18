package bank

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/rossetv/budget/internal/model"
)

var (
	testKey = func() *rsa.PrivateKey {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		return k
	}()
	dublin = func() *time.Location {
		l, err := time.LoadLocation("Europe/Dublin")
		if err != nil {
			panic(err)
		}
		return l
	}()
	// The first read of the sample answers: Tue 4 May 2027, 12:30 in Dublin.
	readAt = time.Date(2027, 5, 4, 11, 30, 0, 0, time.UTC)
)

const app = "00000000-1111-2222-3333-444444444444"

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type call struct {
	Method, Path string
	Query        map[string][]string
	Header       http.Header
	Body         string
}

// fake is a bank that records every call and answers by path.
type fake struct {
	srv   *httptest.Server
	mu    sync.Mutex
	calls []call
	// handle may answer a call itself; it returns false to leave it to the default answers.
	handle func(w http.ResponseWriter, r *http.Request, c call) bool
}

func newFake(t testing.TB) *fake {
	f := &fake{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := new(strings.Builder)
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			body.Write(buf[:n])
			if err != nil {
				break
			}
		}
		c := call{r.Method, r.URL.EscapedPath(), r.URL.Query(), r.Header.Clone(), body.String()}
		f.mu.Lock()
		f.calls = append(f.calls, c)
		f.mu.Unlock()
		if f.handle != nil && f.handle(w, r, c) {
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fake) client(opts ...Option) *Client {
	opts = append([]Option{WithBaseURL(f.srv.URL), WithClock(func() time.Time { return readAt })}, opts...)
	return New(app, testKey, "https://budget.example.test", opts...)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	switch b := body.(type) {
	case []byte:
		_, _ = w.Write(b)
	default:
		_ = json.NewEncoder(w).Encode(b)
	}
}

// pagesOf serves transactions as pages, whose keys point to the next one.
func pagesOf(pages ...[]json.RawMessage) func(http.ResponseWriter, *http.Request, call) bool {
	return func(w http.ResponseWriter, r *http.Request, c call) bool {
		if !strings.HasSuffix(c.Path, "/transactions") {
			return false
		}
		i := 0
		if k := r.URL.Query().Get("continuation_key"); k != "" {
			_, _ = fmt.Sscanf(k, "key-%d", &i)
		}
		out := map[string]any{"transactions": pages[i], "continuation_key": nil}
		if i+1 < len(pages) {
			out["continuation_key"] = fmt.Sprintf("key-%d", i+1)
		}
		writeJSON(w, 200, out)
		return true
	}
}

func samplePages(t testing.TB, account string) [][]json.RawMessage {
	var pages [][]json.RawMessage
	for i := 1; ; i++ {
		b, err := os.ReadFile(filepath.Join("testdata", "first", fmt.Sprintf("transactions-%s-%d.json", account, i)))
		if err != nil {
			return pages
		}
		var p struct {
			Transactions []json.RawMessage `json:"transactions"`
		}
		if err := json.Unmarshal(b, &p); err != nil {
			t.Fatal(err)
		}
		pages = append(pages, p.Transactions)
	}
}

var main1 = model.Account{UID: "uid-main", Hash: "hash-main", Currency: "EUR"}

func entryJSON(over map[string]any) json.RawMessage {
	e := map[string]any{
		"entry_reference":        "6bd9adf2-5c2c-a451-8ae8-42596108c298", // 2027-05-04 10:52 UTC
		"transaction_amount":     map[string]any{"currency": "EUR", "amount": "22.35"},
		"credit_debit_indicator": "DBIT",
		"status":                 "BOOK",
		"booking_date":           "2027-05-04",
	}
	for k, v := range over {
		if v == nil {
			delete(e, k)
		} else {
			e[k] = v
		}
	}
	b, _ := json.Marshal(e)
	return b
}

func readOne(t *testing.T, over map[string]any) (model.Entry, error) {
	t.Helper()
	f := newFake(t)
	f.handle = pagesOf([]json.RawMessage{entryJSON(over)})
	got, err := f.client().Entries(t.Context(), main1, "", dublin, nil)
	if err != nil {
		return model.Entry{}, err
	}
	if len(got) != 1 {
		t.Fatalf("got %d entries", len(got))
	}
	return got[0], nil
}

func TestEveryPageOfTheSampleIsRead(t *testing.T) {
	f := newFake(t)
	pages := samplePages(t, "main")
	f.handle = pagesOf(pages...)
	got, err := f.client().Entries(t.Context(), main1, "2027-02-01", dublin, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, p := range pages {
		want += len(p)
	}
	if len(got) != want || want < 150 {
		t.Fatalf("got %d entries, want %d", len(got), want)
	}
	if f.calls[0].Query["date_from"][0] != "2027-02-01" || f.calls[1].Query["continuation_key"][0] != "key-1" {
		t.Fatalf("queries wrong: %v %v", f.calls[0].Query, f.calls[1].Query)
	}
	for _, e := range got {
		if e.Account != "hash-main" || e.BookingDate == "" || e.Amount < 0 || len(e.Raw) == 0 {
			t.Fatalf("bad entry %+v", e)
		}
	}
	// The first line of the sample: a card payment made with a card ending 2222.
	e := got[0]
	if e.Reference != "6bd9adf2-5c2c-a451-8ae8-42596108c298" || e.Amount != 2235 || e.Credit || e.Code != "CARD_PAYMENT" ||
		e.Creditor.Name != "Corner Grocer" || e.Card != (model.Card{Last4: "2222", Network: "mastercard"}) ||
		e.BookingDate != "2027-05-04" || e.ValueDate != "2027-05-05" || !slices.Equal(e.Text, []string{"Corner Grocer"}) {
		t.Fatalf("first entry wrong: %+v", e)
	}
}

func TestWithoutADayTheBankIsAskedForTheLongestHistory(t *testing.T) {
	f := newFake(t)
	f.handle = pagesOf([]json.RawMessage{})
	if _, err := f.client().Entries(t.Context(), main1, "", dublin, nil); err != nil {
		t.Fatal(err)
	}
	q := f.calls[0].Query
	if q["strategy"][0] != "longest" || q["date_from"] != nil {
		t.Fatalf("query %v", q)
	}
}

func TestAPageWithNoEntriesDoesNotEndTheRead(t *testing.T) {
	f := newFake(t)
	f.handle = pagesOf(
		[]json.RawMessage{entryJSON(nil)},
		[]json.RawMessage{},
		[]json.RawMessage{entryJSON(map[string]any{"entry_reference": "6bd9540f-64b2-aede-a520-9390cffd3322"})},
	)
	got, err := f.client().Entries(t.Context(), main1, "", dublin, nil)
	if err != nil || len(got) != 2 || len(f.calls) != 3 {
		t.Fatalf("got %d entries, %d calls, %v", len(got), len(f.calls), err)
	}
}

func TestAKeyThatRepeatsIsAnErrorWithNoEntries(t *testing.T) {
	f := newFake(t)
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		writeJSON(w, 200, map[string]any{"transactions": []json.RawMessage{entryJSON(nil)}, "continuation_key": "same"})
		return true
	}
	got, err := f.client().Entries(t.Context(), main1, "", dublin, nil)
	if !errors.Is(err, model.ErrUnavailable) || got != nil || len(f.calls) > 3 {
		t.Fatalf("got %v, %v after %d calls", got, err, len(f.calls))
	}
}

func TestAnErrorHalfWayGivesNoEntries(t *testing.T) {
	f := newFake(t)
	pages := pagesOf([]json.RawMessage{entryJSON(nil)}, []json.RawMessage{entryJSON(nil)})
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		if r.URL.Query().Get("continuation_key") != "" {
			writeJSON(w, 500, map[string]any{"error": "ASPSP_ERROR"})
			return true
		}
		return pages(w, r, c)
	}
	got, err := f.client().Entries(t.Context(), main1, "", dublin, nil)
	if !errors.Is(err, model.ErrUnavailable) || got != nil {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestAnEntryThatCannotBeUsedFailsTheWholeRead(t *testing.T) {
	f := newFake(t)
	f.handle = pagesOf([]json.RawMessage{entryJSON(nil), entryJSON(map[string]any{"entry_reference": nil})})
	got, err := f.client().Entries(t.Context(), main1, "", dublin, nil)
	if !errors.Is(err, model.ErrUnavailable) || got != nil || !strings.Contains(err.Error(), "no reference") {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestSessionKeepsAccountsApartByTheirOwnHash(t *testing.T) {
	f := newFake(t)
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		writeJSON(w, 200, fixture(t, "session.json"))
		return true
	}
	s, err := f.client().OpenSession(t.Context(), "one-time-code")
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "527446d2-9a8f-47e5-a134-3a038ce2cdec" || !s.ValidUntil.Equal(time.Date(2027, 10, 31, 11, 24, 8, 0, time.UTC)) || len(s.Accounts) != 2 {
		t.Fatalf("session %+v", s)
	}
	m, p := s.Accounts[0], s.Accounts[1]
	if m.Hash == p.Hash || !strings.HasPrefix(m.Hash, "WwpbCiJsZWRnZXJz") || m.UID != "8d4f4e49-da18-4590-aeb2-b61bf591680c" {
		t.Fatalf("accounts %+v %+v", m, p)
	}
	if m.IBAN != "IE29AIBK93115212345678" || p.IBAN != "" || m.Holder != "Alex Robin Sample" || p.Currency != "EUR" {
		t.Fatalf("accounts %+v %+v", m, p)
	}
	if m.Name != "Current, EUR, ending 5678" || p.Name != "Savings, EUR" {
		t.Fatalf("labels %q %q", m.Name, p.Name)
	}
	if strings.Contains(m.Name+p.Name, "Alex") {
		t.Fatal("the label holds the holder's name")
	}
	if !strings.Contains(f.calls[0].Body, `"code":"one-time-code"`) {
		t.Fatalf("body %s", f.calls[0].Body)
	}
}

func TestSessionWithoutAnIdentityOrWithTwoAlikeIsAnError(t *testing.T) {
	for name, edit := range map[string]func(accounts []any){
		"none": func(a []any) { a[0].(map[string]any)["identification_hash"] = "" },
		"alike": func(a []any) {
			a[1].(map[string]any)["identification_hash"] = a[0].(map[string]any)["identification_hash"]
		},
	} {
		t.Run(name, func(t *testing.T) {
			var s map[string]any
			if err := json.Unmarshal(fixture(t, "session.json"), &s); err != nil {
				t.Fatal(err)
			}
			edit(s["accounts"].([]any))
			f := newFake(t)
			f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool { writeJSON(w, 200, s); return true }
			if _, err := f.client().OpenSession(t.Context(), "c"); !errors.Is(err, model.ErrUnavailable) {
				t.Fatal(err)
			}
		})
	}
}

func TestBanksListsOnlyThoseForPeople(t *testing.T) {
	f := newFake(t)
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		writeJSON(w, 200, fixture(t, "aspsps.json"))
		return true
	}
	list, err := f.client().Banks(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, b := range list {
		names = append(names, b.Name)
		if b.Name == "Example Bank" && (b.Country != "IE" || b.MaxAccess != 15552000*time.Second) {
			t.Fatalf("%+v", b)
		}
	}
	if !slices.Contains(names, "Example Bank") || slices.Contains(names, "Lantern Business Bank") {
		t.Fatalf("names %v", names)
	}
}

func TestAuthoriseAsksForApprovalAndChecksTheAddress(t *testing.T) {
	f := newFake(t)
	reply := fixture(t, "auth.json")
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool { writeJSON(w, 200, reply); return true }
	until := time.Date(2027, 8, 1, 12, 0, 0, 0, dublin)
	u, err := f.client().Authorise(t.Context(), model.BankID{Country: "IE", Name: "Example Bank"}, "state-1", until)
	if err != nil || !strings.HasPrefix(u, "https://auth.bank.example/") {
		t.Fatal(u, err)
	}
	var body struct {
		Access struct {
			ValidUntil string `json:"valid_until"`
		}
		Aspsp       model.BankID
		State       string
		RedirectURL string `json:"redirect_url"`
		PsuType     string `json:"psu_type"`
	}
	if err := json.Unmarshal([]byte(f.calls[0].Body), &body); err != nil {
		t.Fatal(err)
	}
	if body.Access.ValidUntil != "2027-08-01T11:00:00Z" || body.Aspsp.Name != "Example Bank" || body.Aspsp.Country != "IE" ||
		body.State != "state-1" || body.RedirectURL != "https://budget.example.test/connect/callback" || body.PsuType != "personal" {
		t.Fatalf("body %+v", body)
	}
	reply = []byte(`{"url":"javascript:alert(1)"}`)
	if _, err := f.client().Authorise(t.Context(), model.BankID{}, "s", until); err == nil {
		t.Fatal("an address that is not https was accepted")
	}
}

func TestRequestsAreSignedAsEnableBankingAsks(t *testing.T) {
	f := newFake(t)
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		writeJSON(w, 200, map[string]any{"aspsps": []any{}})
		return true
	}
	if _, err := f.client().Banks(t.Context()); err != nil {
		t.Fatal(err)
	}
	tok := strings.TrimPrefix(f.calls[0].Header.Get("Authorization"), "Bearer ")
	var claims jwt.RegisteredClaims
	parsed, err := jwt.ParseWithClaims(tok, &claims, func(*jwt.Token) (any, error) { return &testKey.PublicKey, nil },
		jwt.WithValidMethods([]string{"RS256"}), jwt.WithTimeFunc(func() time.Time { return readAt }))
	if err != nil {
		t.Fatal(err)
	}
	life := claims.ExpiresAt.Sub(claims.IssuedAt.Time)
	if parsed.Header["kid"] != app || parsed.Header["typ"] != "JWT" || claims.Issuer != "enablebanking.com" ||
		!slices.Equal(claims.Audience, jwt.ClaimStrings{"api.enablebanking.com"}) || life <= 0 || life > 15*time.Minute {
		t.Fatalf("header %v claims %+v", parsed.Header, claims)
	}
}

func TestVisitorDetailsGoOnlyWhenSomeoneWaits(t *testing.T) {
	f := newFake(t)
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		writeJSON(w, 200, fixture(t, "first/balances-main.json"))
		return true
	}
	cl := f.client()
	if _, err := cl.Balance(t.Context(), main1, &model.Visitor{IP: "192.0.2.7", UserAgent: "Sample/1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := cl.Balance(t.Context(), main1, nil); err != nil {
		t.Fatal(err)
	}
	h := f.calls[0].Header
	if h.Get("Psu-Ip-Address") != "192.0.2.7" || h.Get("Psu-User-Agent") != "Sample/1.0" {
		t.Fatalf("headers %v", h)
	}
	for k := range f.calls[1].Header {
		if strings.HasPrefix(strings.ToLower(k), "psu-") {
			t.Fatalf("a background read sent %s", k)
		}
	}
}

func TestOnlyReadingAddressesAreEverCalled(t *testing.T) {
	f := newFake(t)
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		switch {
		case c.Path == "/aspsps":
			writeJSON(w, 200, fixture(t, "aspsps.json"))
		case c.Path == "/auth":
			writeJSON(w, 200, fixture(t, "auth.json"))
		case c.Path == "/sessions":
			writeJSON(w, 200, fixture(t, "session.json"))
		case strings.HasSuffix(c.Path, "/balances"):
			writeJSON(w, 200, fixture(t, "first/balances-main.json"))
		default:
			pagesOf([]json.RawMessage{entryJSON(nil)})(w, r, c)
		}
		return true
	}
	cl, ctx := f.client(), t.Context()
	_, _ = cl.Banks(ctx)
	_, _ = cl.Authorise(ctx, model.BankID{}, "s", readAt)
	_, _ = cl.OpenSession(ctx, "c")
	_, _ = cl.Balance(ctx, main1, nil)
	_, _ = cl.Entries(ctx, main1, "", dublin, nil)
	_, _ = cl.Entries(ctx, model.Account{UID: "../payments", Hash: "h"}, "", dublin, nil)

	only := []string{
		"GET /aspsps",
		"POST /auth",
		"POST /sessions",
		"GET /accounts/uid-main/balances",
		"GET /accounts/uid-main/transactions",
		"GET /accounts/..%2Fpayments/transactions",
	}
	for _, c := range f.calls {
		if !slices.Contains(only, c.Method+" "+c.Path) {
			t.Errorf("called %s %s", c.Method, c.Path)
		}
	}
	for _, bad := range [][2]string{{"POST", "/payments"}, {"POST", "/accounts/x/transactions"}, {"GET", "/payments/1"},
		{"DELETE", "/sessions"}, {"GET", "/accounts/x/payments"}, {"GET", "/accounts/a/b/balances"}} {
		if err := cl.do(ctx, bad[0], bad[1], nil, nil, new(any), nil); err == nil {
			t.Errorf("%v was allowed", bad)
		}
	}
	for _, c := range f.calls[len(f.calls)-1:] {
		if strings.Contains(c.Path, "/payments") {
			t.Errorf("reached %s", c.Path)
		}
	}
}

func TestEachFailureHasItsKind(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		code    string
		retry   string
		refused bool
		ended   bool
		unavail bool
	}{
		{"asked too often", 429, "ASPSP_RATE_LIMIT_EXCEEDED", "", true, false, false},
		{"rate limit under another status", 422, "ASPSP_RATE_LIMIT_EXCEEDED", "", true, false, false},
		{"expired", 401, "EXPIRED_SESSION", "", false, true, false},
		{"closed", 403, "CLOSED_SESSION", "", false, true, false},
		{"revoked", 400, "REVOKED_SESSION", "", false, true, false},
		{"wrong status", 422, "WRONG_SESSION_STATUS", "", false, true, false},
		{"bank error", 400, "ASPSP_ERROR", "", false, false, true},
		{"bank timeout", 408, "ASPSP_TIMEOUT", "", false, false, true},
		{"server error", 500, "", "", false, false, true},
		{"bad gateway", 502, "", "", false, false, true},
		{"anything else", 422, "PSU_HEADER_NOT_PROVIDED", "", false, false, false},
		{"our own bad token is not the end of access", 401, "INVALID_TOKEN", "", false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
				writeJSON(w, tc.status, map[string]any{"code": tc.status, "message": "uid-main sent by Alex", "error": tc.code})
				return true
			}
			_, err := f.client().Balance(t.Context(), main1, nil)
			if err == nil ||
				errors.Is(err, model.ErrRefused) != tc.refused ||
				errors.Is(err, model.ErrAccessEnded) != tc.ended ||
				errors.Is(err, model.ErrUnavailable) != tc.unavail {
				t.Fatalf("got %v", err)
			}
			if strings.Contains(err.Error(), "uid-main") || strings.Contains(err.Error(), "Alex") {
				t.Fatalf("the error holds the bank's words: %v", err)
			}
		})
	}
}

func TestARefusalCarriesTheTimeTheBankGives(t *testing.T) {
	for retry, want := range map[string]time.Time{
		"3600":                          readAt.Add(time.Hour),
		"10000000000":                   readAt.Add(math.MaxInt64 / time.Second * time.Second), // as far ahead as can be said
		"Tue, 04 May 2027 18:00:00 GMT": time.Date(2027, 5, 4, 18, 0, 0, 0, time.UTC),
		"":                              {},
		"soon":                          {},
	} {
		f := newFake(t)
		f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
			w.Header().Set("Retry-After", retry)
			writeJSON(w, 429, map[string]any{})
			return true
		}
		_, err := f.client().Balance(t.Context(), main1, nil)
		var r *model.RefusedError
		if !errors.As(err, &r) || !r.RetryAt.Equal(want) || !errors.Is(err, model.ErrRefused) {
			t.Errorf("%q: got %v", retry, err)
		}
	}
}

func TestAnUnreachableOrOversizedAnswerIsUnavailableAndNamesNothing(t *testing.T) {
	f := newFake(t)
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		_, _ = w.Write([]byte(strings.Repeat("x", answerLimit+10)))
		return true
	}
	cl := f.client()
	acc := model.Account{UID: "uid-secret-1234", Hash: "h", Currency: "EUR"}
	_, err := cl.Balance(t.Context(), acc, nil)
	if !errors.Is(err, model.ErrUnavailable) {
		t.Fatal(err)
	}
	f.srv.Close()
	_, err = cl.Balance(t.Context(), acc, nil)
	if !errors.Is(err, model.ErrUnavailable) || strings.Contains(err.Error(), "uid-secret") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("got %v", err)
	}
}

func TestBalanceIsTheAvailableOne(t *testing.T) {
	balances := func(items ...[2]string) []byte {
		var l []map[string]any
		for _, i := range items {
			l = append(l, map[string]any{"balance_type": i[0], "balance_amount": map[string]any{"currency": "EUR", "amount": i[1]}})
		}
		b, _ := json.Marshal(map[string]any{"balances": l})
		return b
	}
	for name, tc := range map[string]struct {
		body []byte
		want model.Cents
		fail bool
	}{
		"the sample":        {fixture(t, "first/balances-main.json"), 56313, false},
		"interim wins":      {balances([2]string{"CLBD", "1.00"}, [2]string{"FWAV", "2.00"}, [2]string{"ITAV", "-3.50"}), -350, false},
		"closing available": {balances([2]string{"OPBD", "1.00"}, [2]string{"CLAV", "4.25"}), 425, false},
		"none is an error":  {balances([2]string{"CLBD", "1.00"}, [2]string{"XPCD", "2.00"}), 0, true},
		"empty is an error": {balances(), 0, true},
		"bad amount":        {balances([2]string{"ITAV", "1.2.3"}), 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool { writeJSON(w, 200, tc.body); return true }
			got, err := f.client().Balance(t.Context(), main1, nil)
			if tc.fail != (err != nil) || got != tc.want || (tc.fail && !errors.Is(err, model.ErrUnavailable)) {
				t.Fatalf("got %d, %v", got, err)
			}
		})
	}
}

func TestBalanceInAnotherCurrencyIsNotTaken(t *testing.T) {
	f := newFake(t)
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		writeJSON(w, 200, fixture(t, "first/balances-main.json"))
		return true
	}
	if _, err := f.client().Balance(t.Context(), model.Account{UID: "u", Currency: "GBP"}, nil); err == nil {
		t.Fatal("a euro balance was given for a pound account")
	}
}

func TestAmountsAreWholeCentsWithTheSignFromTheIndicator(t *testing.T) {
	for in, want := range map[string]model.Cents{
		"22.35": 2235, "0.00": 0, "7": 700, "7.5": 750, "1234567.89": 123456789, "2.350": 235, "0.1": 10,
	} {
		e, err := readOne(t, map[string]any{"transaction_amount": map[string]any{"currency": "EUR", "amount": in}})
		if err != nil || e.Amount != want || e.Credit {
			t.Errorf("%s: %+v %v", in, e, err)
		}
	}
	e, err := readOne(t, map[string]any{"credit_debit_indicator": "CRDT"})
	if err != nil || !e.Credit || e.Amount != 2235 {
		t.Fatalf("%+v %v", e, err)
	}
	for _, bad := range []string{"", "-1.00", "1.234", "1,50", "abc", ".5", "99999999999999999.00", "1e3"} {
		if _, err := readOne(t, map[string]any{"transaction_amount": map[string]any{"currency": "EUR", "amount": bad}}); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if _, err := readOne(t, map[string]any{"credit_debit_indicator": "SIDEWAYS"}); err == nil {
		t.Error("an unknown direction was accepted")
	}
}

func TestEveryFieldIsKeptInRawAndUnknownOnesAreHarmless(t *testing.T) {
	raw := entryJSON(map[string]any{
		"brand_new_field":       map[string]any{"deep": []any{1, 2}},
		"status":                "HOLD",
		"bank_transaction_code": map[string]any{"code": "NEW_KIND_2030", "sub_code": "x"},
	})
	f := newFake(t)
	f.handle = pagesOf([]json.RawMessage{raw})
	got, err := f.client().Entries(t.Context(), main1, "", dublin, nil)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	if string(got[0].Raw) != string(raw) || got[0].Code != "NEW_KIND_2030" || got[0].Status != "HOLD" {
		t.Fatalf("%+v", got[0])
	}
}

func TestOddShapesOfEntriesAreRead(t *testing.T) {
	e, err := readOne(t, map[string]any{
		"creditor":         map[string]any{"name": nil},
		"debtor":           nil,
		"creditor_account": map[string]any{"iban": nil, "other": map[string]any{"identification": "3ad9b48e", "scheme_name": "BANK"}},
		"debtor_account":   map[string]any{"iban": "IE29AIBK93115212345678", "other": nil},
		"exchange_rate": map[string]any{"unit_currency": "KZT", "exchange_rate": "0.0019",
			"instructed_amount": map[string]any{"currency": "KZT", "amount": "9800.00"}},
		"remittance_information": []any{"one", "two "},
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.Creditor != (model.Party{OtherID: "3ad9b48e"}) || e.Debtor != (model.Party{IBAN: "IE29AIBK93115212345678"}) ||
		e.Exchange == nil || *e.Exchange != (model.Exchange{Currency: "KZT", Rate: "0.0019", InstructedCurrency: "KZT", InstructedAmount: "9800.00"}) ||
		!slices.Equal(e.Text, []string{"one", "two "}) {
		t.Fatalf("%+v", e)
	}
}

func TestDatesFollowTheContract(t *testing.T) {
	const (
		inWindow  = "6bd9adf2-5c2c-a451-8ae8-42596108c298" // Tue 4 May 2027, 10:52 UTC
		lateNight = "6bc150b3-ee0e-0000-0000-000000000000" // Thu 15 Apr 2027, 23:20 UTC, which is Fri 16 Apr in Dublin
		tooOld    = "6b8d2032-a8c0-0000-0000-000000000000" // Sun 7 Mar 2027: outside the 31 days
	)
	cases := []struct {
		name   string
		over   map[string]any
		want   model.Date
		failed string
	}{
		{"the bank's booking date is kept", map[string]any{"booking_date": "2027-05-03"}, "2027-05-03", ""},
		{"pending takes the day in its reference", map[string]any{"status": "PDNG", "booking_date": nil, "value_date": "2027-05-01"}, "2027-05-04", ""},
		{"the reference day is in the installation's zone", map[string]any{"status": "PDNG", "booking_date": nil, "entry_reference": lateNight}, "2027-04-16", ""},
		{"an old reference gives way to the value date", map[string]any{"status": "PDNG", "booking_date": nil, "entry_reference": tooOld, "value_date": "2027-05-01"}, "2027-05-01", ""},
		{"pending with nothing takes the day of the read", map[string]any{"status": "PDNG", "booking_date": nil, "entry_reference": tooOld}, "2027-05-04", ""},
		{"pending without a reference takes the value date", map[string]any{"status": "PDNG", "booking_date": nil, "entry_reference": nil, "value_date": "2027-05-02"}, "2027-05-02", ""},
		{"an unusable booking date counts as none", map[string]any{"status": "PDNG", "booking_date": "04/05/2027", "entry_reference": nil}, "2027-05-04", ""},
		{"booked takes the reference too", map[string]any{"booking_date": nil}, "2027-05-04", ""},
		{"booked with nothing usable fails", map[string]any{"booking_date": nil, "entry_reference": tooOld}, "", "no usable date"},
		{"booked without a reference fails", map[string]any{"entry_reference": nil}, "", "no reference"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, err := readOne(t, tc.over)
			if tc.failed != "" {
				if !errors.Is(err, model.ErrUnavailable) || !strings.Contains(err.Error(), tc.failed) {
					t.Fatalf("got %v", err)
				}
				return
			}
			if err != nil || e.BookingDate != tc.want {
				t.Fatalf("got %q, %v", e.BookingDate, err)
			}
		})
	}
}

func TestAPendingEntryWithNoReferenceIsKeptWithoutOne(t *testing.T) {
	e, err := readOne(t, map[string]any{"status": "PDNG", "entry_reference": nil})
	if err != nil || e.Reference != "" {
		t.Fatal(e, err)
	}
}

func TestNoErrorHoldsAPrivateValue(t *testing.T) {
	const (
		uid     = "uid-9f3c-private"
		session = "sess-7b1d-private"
		code    = "one-time-code-private"
		name    = "Private Person"
		shop    = "Private Shop"
	)
	private := []string{uid, session, code, name, shop, "4242.42", "999.99"}
	bad := entryJSON(map[string]any{
		"entry_reference": nil, "creditor": map[string]any{"name": shop},
		"transaction_amount": map[string]any{"currency": "EUR", "amount": "4242.42"},
	})
	f := newFake(t)
	mode := "http"
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		switch mode {
		case "http":
			writeJSON(w, 422, map[string]any{"message": name + " " + session + " " + code + " " + uid, "error": "SOMETHING_ELSE",
				"detail": "999.99"})
		case "html":
			_, _ = w.Write([]byte("<html>" + strings.Join(private, " ") + "</html>"))
		case "entry":
			pagesOf([]json.RawMessage{bad})(w, r, c)
		}
		return true
	}
	cl := f.client()
	a := model.Account{UID: uid, Hash: "h", Currency: "EUR"}
	var errs []error
	for _, m := range []string{"http", "html", "entry"} {
		mode = m
		_, e1 := cl.Balance(t.Context(), a, nil)
		_, e2 := cl.Entries(t.Context(), a, "", dublin, nil)
		_, e3 := cl.OpenSession(t.Context(), code)
		_, e4 := cl.Authorise(t.Context(), model.BankID{Name: name}, session, readAt)
		_, e5 := cl.Banks(t.Context())
		errs = append(errs, e1, e2, e3, e4, e5)
	}
	f.srv.Close()
	_, e1 := cl.Entries(t.Context(), a, "", dublin, nil)
	_, e2 := cl.OpenSession(t.Context(), code)
	errs = append(errs, e1, e2)
	for i, err := range errs {
		if err == nil {
			t.Errorf("%d: no error", i)
			continue
		}
		for _, p := range private {
			if strings.Contains(err.Error(), p) {
				t.Errorf("%d: %q holds %q", i, err, p)
			}
		}
	}
}

func TestTheClientHonoursTheProxySettingAndFollowsNoRedirect(t *testing.T) {
	cl := New(app, testKey, "https://budget.example.test")
	tr, ok := cl.http.Transport.(*http.Transport)
	if !ok || tr.Proxy == nil || cl.http.Timeout <= 0 || cl.base != "https://api.enablebanking.com" {
		t.Fatalf("%+v", cl.http)
	}
	other := newFake(t)
	other.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		writeJSON(w, 200, map[string]any{"aspsps": []any{}})
		return true
	}
	f := newFake(t)
	f.handle = func(w http.ResponseWriter, r *http.Request, c call) bool {
		http.Redirect(w, r, other.srv.URL+"/aspsps", http.StatusFound)
		return true
	}
	if _, err := f.client().Banks(t.Context()); err == nil || len(other.calls) != 0 {
		t.Fatalf("a redirect was followed: %v, %d", err, len(other.calls))
	}
}
