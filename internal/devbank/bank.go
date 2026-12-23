// Package devbank plays Enable Banking and two made-up banks behind it, which differ in nearly everything
// a bank can differ in. Only the development program and tests use it.
package devbank

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/rossetv/budget/internal/model"
)

const (
	// ApprovalSite is where the bank says its approval page is, as the app takes only an https
	// address. The page itself is at the same path of the Bank, and whoever opens it goes there.
	ApprovalSite = "https://auth.bank.example"
	approvalPath = "/ais/start"

	// The banks with made-up accounts, both in Country. The other banks on the list approve no account.
	Example = "Example Bank"
	Sample  = "Sample Savings"
	Country = "IE"

	pageSize = 50
)

// Settings is what the app's owner registered with the bank service.
type Settings struct {
	Application string
	Key         *rsa.PublicKey
	Site        string // the app's own address
	Now         func() time.Time
}

// Bank answers everything internal/bank asks, over HTTP. It starts with First and Plain("USD").
type Bank struct {
	set Settings
	mux *http.ServeMux

	mu        sync.Mutex
	tellers   map[string]*teller   // by the bank's name
	approvals map[string]approval  // waiting for the person, by the id in the page's address
	codes     map[string]approval  // given, and not yet traded for a session
	accounts  map[string]*approved // by uid
	closed    map[string]bool      // by Account.Hash
}

// teller is one bank, and the trouble it is in.
type teller struct {
	book    Ledger
	refuses bool
	retryAt time.Time // zero when the refusal does not say
	down    bool
	// noHistory fails a read that names no first day.
	noHistory bool
	delay     time.Duration
}

type approval struct {
	state string
	bank  model.BankID
	until time.Time
}

// approved is one account under one approval.
type approved struct {
	bank  string
	hash  string
	until time.Time
	ended bool
}

func New(set Settings) *Bank {
	b := &Bank{
		set: set, mux: http.NewServeMux(),
		tellers:   map[string]*teller{Example: {book: First()}, Sample: {book: Plain("USD")}},
		approvals: map[string]approval{}, codes: map[string]approval{}, accounts: map[string]*approved{},
		closed: map[string]bool{},
	}
	b.mux.HandleFunc("GET /aspsps", b.signed(b.banks))
	b.mux.HandleFunc("POST /auth", b.signed(b.startApproval))
	b.mux.HandleFunc("POST /sessions", b.signed(b.openSession))
	b.mux.HandleFunc("GET /accounts/{uid}/balances", b.signed(b.ofAccount(b.balances)))
	b.mux.HandleFunc("GET /accounts/{uid}/transactions", b.signed(b.ofAccount(b.transactions)))
	b.mux.HandleFunc("GET "+approvalPath, b.approvalPage)
	b.mux.HandleFunc("POST "+approvalPath, b.approvalAnswer)
	return b
}

func (b *Bank) ServeHTTP(w http.ResponseWriter, r *http.Request) { b.mux.ServeHTTP(w, r) }

// at changes one bank. A bank without made-up accounts cannot be changed.
func (b *Bank) at(bank string, do func(*teller)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := b.tellers[bank]
	if t == nil {
		panic("there is no made-up bank " + bank)
	}
	do(t)
}

// Serve replaces what the ledger's bank knows.
func (b *Bank) Serve(l Ledger) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.tellers[l.bank] == nil {
		b.tellers[l.bank] = &teller{}
	}
	b.tellers[l.bank].book = l
}

// Refuse turns down every read of the bank's accounts for having asked too often. With a time it says
// when to come back and relents then; with 0 it says nothing and lasts until Recover.
func (b *Bank) Refuse(bank string, after time.Duration) {
	b.at(bank, func(t *teller) {
		t.refuses, t.retryAt = true, time.Time{}
		if after > 0 {
			t.retryAt = b.set.Now().Add(after)
		}
	})
}

// GoDown fails every read of the bank's accounts.
func (b *Bank) GoDown(bank string) { b.at(bank, func(t *teller) { t.down = true }) }

// RefuseHistory fails from now on every read of the entries of the bank's accounts that asks for all of them,
// and gives those from a day, and the balances, as before.
func (b *Bank) RefuseHistory(bank string) { b.at(bank, func(t *teller) { t.noHistory = true }) }

// SlowDown makes each read of one of the bank's accounts take this long.
func (b *Bank) SlowDown(bank string, by time.Duration) { b.at(bank, func(t *teller) { t.delay = by }) }

// Recover ends Refuse, GoDown and SlowDown.
func (b *Bank) Recover(bank string) {
	b.at(bank, func(t *teller) { t.down, t.refuses, t.delay = false, false, 0 })
}

// EndAccess ends every approval the bank gave so far. Only a new one gives access again.
func (b *Bank) EndAccess(bank string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, a := range b.accounts {
		if a.bank == bank {
			a.ended = true
		}
	}
}

// Close closes an account for good: it can no longer be read, and a new approval lists it without a
// uid, as Enable Banking does for an account that is closed or blocked.
func (b *Bank) Close(account string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed[account] = true
}

func (b *Bank) signed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := b.checkSignature(r); err != nil {
			fail(w, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
			return
		}
		next(w, r)
	}
}

func (b *Bank) checkSignature(r *http.Request) error {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return errors.New("the request is not signed")
	}
	_, err := jwt.Parse(token, func(t *jwt.Token) (any, error) {
		if t.Header["kid"] != b.set.Application {
			return nil, errors.New("another application signed it")
		}
		return b.set.Key, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer("enablebanking.com"), jwt.WithAudience("api.enablebanking.com"),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(b.set.Now))
	return err
}

func (b *Bank) banks(w http.ResponseWriter, _ *http.Request) {
	list := unpack[map[string]any]("aspsps.json")
	b.mu.Lock()
	served := b.tellers[SampleBank] != nil
	b.mu.Unlock()
	if served {
		all := list["aspsps"].([]any)
		one := maps.Clone(all[0].(map[string]any))
		one["name"] = SampleBank
		list["aspsps"] = append(all, one)
	}
	answer(w, http.StatusOK, list)
}

func (b *Bank) startApproval(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		Access struct {
			Until time.Time `json:"valid_until"`
		} `json:"access"`
		Bank     model.BankID `json:"aspsp"`
		State    string       `json:"state"`
		Redirect string       `json:"redirect_url"`
		Type     string       `json:"psu_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&ask); err != nil || ask.State == "" || ask.Type != "personal" {
		fail(w, http.StatusUnprocessableEntity, "WRONG_REQUEST_PARAMETERS", "the approval asked for is not complete")
		return
	}
	if ask.Redirect != b.set.Site+"/connect/callback" {
		fail(w, http.StatusBadRequest, "REDIRECT_URI_NOT_ALLOWED", "this return address is not registered")
		return
	}
	longest, ok := longestAccess(ask.Bank)
	if !ok {
		fail(w, http.StatusBadRequest, "WRONG_ASPSP_PROVIDED", "there is no such bank")
		return
	}
	now := b.set.Now()
	if !ask.Access.Until.After(now) || ask.Access.Until.After(now.Add(longest)) {
		fail(w, http.StatusUnprocessableEntity, "WRONG_REQUEST_PARAMETERS", "the bank does not give access until then")
		return
	}
	id := rand.Text()
	b.mu.Lock()
	b.approvals[id] = approval{state: ask.State, until: ask.Access.Until, bank: ask.Bank}
	b.mu.Unlock()
	answer(w, http.StatusOK, map[string]any{
		"url":              ApprovalSite + approvalPath + "?sessionid=" + id,
		"authorization_id": id,
		"psu_id_hash":      "2a96a23db8f6cb78f66a46ba1331489afacd1b4690a24e49da5d8a4904f233e1",
	})
}

func longestAccess(bank model.BankID) (time.Duration, bool) {
	// Sample Bank gives access for as long as the first of the list.
	if bank.Name == SampleBank {
		bank.Name = Sample
	}
	list := unpack[struct {
		Banks []struct {
			model.BankID
			Longest int64 `json:"maximum_consent_validity"`
		} `json:"aspsps"`
	}]("aspsps.json")
	for _, b := range list.Banks {
		if b.BankID == bank {
			return time.Duration(b.Longest) * time.Second, true
		}
	}
	return 0, false
}

var page = template.Must(template.ParseFS(packed, "data/approval.html"))

func (b *Bank) approvalPage(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	a, ok := b.approvals[r.URL.Query().Get("sessionid")]
	b.mu.Unlock()
	if !ok {
		http.Error(w, "this approval is over", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = page.Execute(w, a.bank.Name)
}

func (b *Bank) approvalAnswer(w http.ResponseWriter, r *http.Request) {
	back, ok := b.settle(r.URL.Query().Get("sessionid"), r.PostFormValue("answer") == "yes")
	if !ok {
		http.Error(w, "this approval is over", http.StatusNotFound)
		return
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}

// Approve says yes on the approval page at this address, and gives the address that the bank
// then sends the person to.
func (b *Bank) Approve(address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	back, ok := b.settle(u.Query().Get("sessionid"), true)
	if !ok {
		return "", errors.New("no such approval is waiting")
	}
	return back, nil
}

func (b *Bank) settle(id string, yes bool) (back string, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	a, ok := b.approvals[id]
	if !ok {
		return "", false
	}
	delete(b.approvals, id)
	q := url.Values{"state": {a.state}}
	if yes {
		code := rand.Text()
		b.codes[code] = a
		q.Set("code", code)
	} else {
		q.Set("error", "access_denied")
		q.Set("error_description", "Denied data sharing consent")
	}
	return b.set.Site + "/connect/callback?" + q.Encode(), true
}

func (b *Bank) openSession(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(r.Body).Decode(&ask)
	b.mu.Lock()
	defer b.mu.Unlock()
	a, ok := b.codes[ask.Code]
	if !ok {
		fail(w, http.StatusUnprocessableEntity, "WRONG_AUTHORIZATION_CODE", "this code is not one just given")
		return
	}
	delete(b.codes, ask.Code)
	accounts := []any{}
	if t := b.tellers[a.bank.Name]; t != nil && a.bank.Country == Country {
		for _, book := range t.book.accounts {
			one := maps.Clone(book.about)
			one["uid"] = nil
			hash := one["identification_hash"].(string)
			if !b.closed[hash] {
				uid := rand.Text()
				one["uid"] = uid
				b.accounts[uid] = &approved{bank: a.bank.Name, hash: hash, until: a.until}
			}
			accounts = append(accounts, one)
		}
	}
	answer(w, http.StatusOK, map[string]any{
		"session_id": rand.Text(),
		"accounts":   accounts,
		"aspsp":      map[string]any{"name": a.bank.Name, "country": a.bank.Country},
		"psu_type":   "personal",
		"access": map[string]any{
			"accounts": nil, "balances": true, "transactions": true, "transactions_extended_history": true,
			"valid_until": a.until.UTC().Format(time.RFC3339),
		},
	})
}

type reading struct {
	uid     string
	book    Ledger
	place   int
	balance string // the bank's code for the kind of balance it gives

	noHistory bool
}

func (b *Bank) ofAccount(next func(http.ResponseWriter, *http.Request, reading)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uid := r.PathValue("uid")
		b.mu.Lock()
		var delay time.Duration
		if a := b.accounts[uid]; a != nil {
			delay = b.tellers[a.bank].delay
		}
		b.mu.Unlock()
		if !pause(r.Context(), delay) {
			return
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		now := b.set.Now()
		a := b.accounts[uid]
		if a == nil {
			fail(w, http.StatusNotFound, "ACCOUNT_DOES_NOT_EXIST", "there is no such account")
			return
		}
		t := b.tellers[a.bank]
		place := t.book.place(a.hash)
		switch {
		case a.ended || !now.Before(a.until):
			fail(w, http.StatusUnauthorized, "EXPIRED_SESSION", "the approval has ended")
			return
		case t.refuses && (t.retryAt.IsZero() || now.Before(t.retryAt)):
			if !t.retryAt.IsZero() {
				left := (t.retryAt.Sub(now) + time.Second - 1) / time.Second
				w.Header().Set("Retry-After", strconv.Itoa(int(left)))
			}
			fail(w, http.StatusTooManyRequests, "ASPSP_RATE_LIMIT_EXCEEDED", "asked too often")
			return
		case t.down:
			fail(w, http.StatusServiceUnavailable, "ASPSP_ERROR", "the pretend bank is down")
			return
		case b.closed[a.hash] || place < 0:
			fail(w, http.StatusUnprocessableEntity, "ASPSP_ACCOUNT_NOT_ACCESSIBLE", "the account cannot be read")
			return
		}
		kind := "ITAV"
		if t.book.booked {
			kind = "CLBD"
		}
		next(w, r, reading{uid: uid, book: t.book, place: place, balance: kind, noHistory: t.noHistory})
	}
}

// pause gives false when the caller has gone.
func pause(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

var balanceNames = map[string]string{"ITAV": "Interim available", "CLBD": "Closing booked"}

func (b *Bank) balances(w http.ResponseWriter, _ *http.Request, read reading) {
	answer(w, http.StatusOK, map[string]any{"balances": []any{map[string]any{
		"name":           balanceNames[read.balance],
		"balance_amount": money(read.book.accounts[read.place].balance, read.book.accounts[read.place].about["currency"].(string)),
		"balance_type":   read.balance, "last_change_date_time": nil, "reference_date": nil,
		"last_committed_transaction": nil,
	}}})
}

// position is what a continuation key says.
type position struct {
	UID  string
	From model.Date
	Next int
}

func (b *Bank) transactions(w http.ResponseWriter, r *http.Request, read reading) {
	q := r.URL.Query()
	at := position{UID: read.uid}
	if key := q.Get("continuation_key"); key != "" {
		raw, err := base64.StdEncoding.DecodeString(key)
		if err != nil || json.Unmarshal(raw, &at) != nil || at.UID != read.uid || at.Next < 0 {
			fail(w, http.StatusUnprocessableEntity, "WRONG_CONTINUATION_KEY", "this key is not one the bank gave")
			return
		}
	} else if from := q.Get("date_from"); from != "" {
		day, err := model.ParseDate(from)
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, "WRONG_REQUEST_PARAMETERS", "date_from is not a date")
			return
		}
		at.From = day
	} else if read.noHistory {
		fail(w, http.StatusBadRequest, "ASPSP_ERROR", "the pretend bank does not give all its history")
		return
	}

	found := []entry{}
	for _, e := range read.book.lines(read.place) {
		if day := filed(e); day == "" || model.Date(day) >= at.From {
			found = append(found, e)
		}
	}
	start := min(at.Next, len(found))
	end := min(start+pageSize, len(found))
	var more any
	if end < len(found) {
		at.Next = end
		more = base64.StdEncoding.EncodeToString(must(json.Marshal(at)))
	}
	answer(w, http.StatusOK, map[string]any{"transactions": found[start:end], "continuation_key": more})
}

func fail(w http.ResponseWriter, status int, code, message string) {
	answer(w, status, map[string]any{"code": status, "error": code, "message": message})
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
