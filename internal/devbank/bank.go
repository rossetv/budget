// Package devbank plays Enable Banking and a bank behind it, with made-up accounts. Only the
// development program and tests use it.
package devbank

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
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

	// Name and Country are the bank the made-up household uses.
	Name    = "Example Bank"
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

// Bank answers everything internal/bank asks, over HTTP. It starts with First.
type Bank struct {
	set  Settings
	mux  *http.ServeMux
	mu   sync.Mutex
	book Ledger

	approvals map[string]approval // waiting for the person, by the id in the page's address
	codes     map[string]approval // given, and not yet traded for a session
	accounts  map[string]*account // by uid
	sessions  int

	down    bool
	refuses bool
	retryAt time.Time // zero when the refusal does not say
	delay   time.Duration
}

type approval struct {
	state string
	bank  map[string]any
	until time.Time
}

// account is one account under one approval.
type account struct {
	savings bool
	until   time.Time
	ended   bool
}

func New(set Settings) *Bank {
	b := &Bank{
		set: set, mux: http.NewServeMux(), book: First(),
		approvals: map[string]approval{}, codes: map[string]approval{}, accounts: map[string]*account{},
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

func (b *Bank) change(do func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	do()
}

// Serve replaces what the bank knows.
func (b *Bank) Serve(l Ledger) { b.change(func() { b.book = l }) }

// Refuse turns down every read of an account for having asked too often. With a time it says
// when to come back and relents then; with 0 it says nothing and lasts until Recover.
func (b *Bank) Refuse(after time.Duration) {
	b.change(func() {
		b.refuses, b.retryAt = true, time.Time{}
		if after > 0 {
			b.retryAt = b.set.Now().Add(after)
		}
	})
}

// GoDown fails every call.
func (b *Bank) GoDown() { b.change(func() { b.down = true }) }

// SlowDown makes each read of an account take this long.
func (b *Bank) SlowDown(by time.Duration) { b.change(func() { b.delay = by }) }

// Recover ends Refuse, GoDown and SlowDown.
func (b *Bank) Recover() {
	b.change(func() { b.down, b.refuses, b.delay = false, false, 0 })
}

// EndAccess ends every approval given so far. Only a new one gives access again.
func (b *Bank) EndAccess() {
	b.change(func() {
		for _, a := range b.accounts {
			a.ended = true
		}
	})
}

func (b *Bank) signed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := b.checkSignature(r); err != nil {
			fail(w, http.StatusUnauthorized, "INVALID_TOKEN", err.Error())
			return
		}
		b.mu.Lock()
		down := b.down
		b.mu.Unlock()
		if down {
			fail(w, http.StatusServiceUnavailable, "ASPSP_ERROR", "the pretend bank is down")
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
	answer(w, http.StatusOK, unpack[map[string]any]("aspsps.json"))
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
	b.change(func() {
		b.approvals[id] = approval{
			state: ask.State, until: ask.Access.Until,
			bank: map[string]any{"name": ask.Bank.Name, "country": ask.Bank.Country},
		}
	})
	answer(w, http.StatusOK, map[string]any{
		"url":              ApprovalSite + approvalPath + "?sessionid=" + id,
		"authorization_id": id,
		"psu_id_hash":      "2a96a23db8f6cb78f66a46ba1331489afacd1b4690a24e49da5d8a4904f233e1",
	})
}

func longestAccess(bank model.BankID) (time.Duration, bool) {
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
	_ = page.Execute(w, a.bank["name"])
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
	b.sessions++
	s := unpack[map[string]any]("session.json")
	s["session_id"] = b.renewed(s["session_id"])
	s["aspsp"] = a.bank
	s["access"].(map[string]any)["valid_until"] = a.until.UTC().Format(time.RFC3339)
	for i, one := range s["accounts"].([]any) {
		one := one.(map[string]any)
		uid := b.renewed(one["uid"])
		one["uid"] = uid
		b.accounts[uid] = &account{savings: i > 0, until: a.until}
	}
	answer(w, http.StatusOK, s)
}

// renewed gives an id that is new with each approval, as the bank's are.
func (b *Bank) renewed(id any) string { return fmt.Sprintf("%s%04x", id.(string)[:32], b.sessions) }

type reading struct {
	uid     string
	entries []entry
	balance model.Cents
}

func (b *Bank) ofAccount(next func(http.ResponseWriter, *http.Request, reading)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		delay := b.delay
		b.mu.Unlock()
		if !pause(r.Context(), delay) {
			return
		}
		uid := r.PathValue("uid")
		b.mu.Lock()
		defer b.mu.Unlock()
		now := b.set.Now()
		a := b.accounts[uid]
		switch {
		case a == nil:
			fail(w, http.StatusNotFound, "ACCOUNT_DOES_NOT_EXIST", "there is no such account")
			return
		case a.ended || !now.Before(a.until):
			fail(w, http.StatusUnauthorized, "EXPIRED_SESSION", "the approval has ended")
			return
		case b.refuses && (b.retryAt.IsZero() || now.Before(b.retryAt)):
			if !b.retryAt.IsZero() {
				left := (b.retryAt.Sub(now) + time.Second - 1) / time.Second
				w.Header().Set("Retry-After", strconv.Itoa(int(left)))
			}
			fail(w, http.StatusTooManyRequests, "ASPSP_RATE_LIMIT_EXCEEDED", "asked too often")
			return
		}
		read := reading{uid, b.book.main, b.book.balance}
		if a.savings {
			read.entries, read.balance = b.book.savings, b.book.saved
		}
		next(w, r, read)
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

func (b *Bank) balances(w http.ResponseWriter, _ *http.Request, read reading) {
	answer(w, http.StatusOK, map[string]any{"balances": []any{map[string]any{
		"name": "Interim available", "balance_amount": money(read.balance), "balance_type": "ITAV",
		"last_change_date_time": nil, "reference_date": nil, "last_committed_transaction": nil,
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
	}

	found := []entry{}
	for _, e := range read.entries {
		if model.Date(e["booking_date"].(string)) >= at.From {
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
