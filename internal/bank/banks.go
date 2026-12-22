package bank

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// usualAccess is how long an approval lasts at a bank that does not say: the 90 days every bank in the
// European Economic Area gives at least.
const usualAccess = 90 * 24 * time.Hour

// Banks lists the banks that serve a person, from every country.
func (c *Client) Banks(ctx context.Context) ([]model.BankInfo, error) {
	var out struct {
		Banks []struct {
			Name     string   `json:"name"`
			Country  string   `json:"country"`
			PSUTypes []string `json:"psu_types"`
			MaxValid int64    `json:"maximum_consent_validity"`
		} `json:"aspsps"`
	}
	if err := c.do(ctx, http.MethodGet, "/aspsps", nil, nil, &out, nil); err != nil {
		return nil, err
	}
	list := make([]model.BankInfo, 0, len(out.Banks))
	for _, b := range out.Banks {
		if b.Name == "" || b.Country == "" || !slices.Contains(b.PSUTypes, "personal") {
			continue
		}
		access := usualAccess
		if b.MaxValid > 0 {
			access = time.Duration(min(b.MaxValid, int64(math.MaxInt64/time.Second))) * time.Second
		}
		list = append(list, model.BankInfo{BankID: model.BankID{Country: b.Country, Name: b.Name}, MaxAccess: access})
	}
	return list, nil
}

// Authorise gives the address of the bank's approval page.
func (c *Client) Authorise(ctx context.Context, bank model.BankID, state string, until time.Time) (string, error) {
	if !until.After(c.now()) {
		return "", errors.New("an approval cannot end before it begins")
	}
	body := map[string]any{
		"access":       map[string]any{"valid_until": until.UTC().Format(time.RFC3339)},
		"aspsp":        map[string]any{"name": bank.Name, "country": bank.Country},
		"state":        state,
		"redirect_url": c.redirect,
		"psu_type":     "personal",
	}
	var out struct {
		URL string `json:"url"`
	}
	if err := c.do(ctx, http.MethodPost, "/auth", nil, body, &out, nil); err != nil {
		return "", err
	}
	// The address is sent on to the person's browser, so only a web address will do.
	if u, err := url.Parse(out.URL); err != nil || u.Scheme != "https" || u.Host == "" {
		return "", fmt.Errorf("the bank service gave no usable approval address: %w", model.ErrUnavailable)
	}
	return out.URL, nil
}

type rawAccount struct {
	UID                string `json:"uid"`
	IdentificationHash string `json:"identification_hash"`
	Name               string `json:"name"`
	Details            string `json:"details"`
	Product            string `json:"product"`
	CashAccountType    string `json:"cash_account_type"`
	Currency           string `json:"currency"`
	AccountID          *struct {
		IBAN  string `json:"iban"`
		Other *struct {
			Identification string `json:"identification"`
		} `json:"other"`
	} `json:"account_id"`
	AllAccountIDs []struct {
		Identification string `json:"identification"`
		SchemeName     string `json:"scheme_name"`
	} `json:"all_account_ids"`
}

// OpenSession trades the code of a finished approval for a session.
func (c *Client) OpenSession(ctx context.Context, code string) (model.Session, error) {
	var out struct {
		ID       string       `json:"session_id"`
		Accounts []rawAccount `json:"accounts"`
		Access   struct {
			ValidUntil time.Time `json:"valid_until"`
		} `json:"access"`
	}
	if err := c.do(ctx, http.MethodPost, "/sessions", nil, map[string]string{"code": code}, &out, nil); err != nil {
		return model.Session{}, err
	}
	if out.ID == "" {
		return model.Session{}, fmt.Errorf("the bank service gave no session: %w", model.ErrUnavailable)
	}
	s := model.Session{ID: out.ID, ValidUntil: out.Access.ValidUntil}
	seen := map[string]bool{}
	names := map[string]int{}
	for _, r := range out.Accounts {
		// identification_hash is the bank's own stable name for an account. The list beside it
		// can hold a value that two accounts share, so it is never used to tell them apart.
		// Without it the account cannot be told from any other, so it is left out.
		if r.IdentificationHash == "" {
			continue
		}
		if seen[r.IdentificationHash] {
			return model.Session{}, fmt.Errorf("the bank service gave two accounts the same identity: %w", model.ErrUnavailable)
		}
		seen[r.IdentificationHash] = true
		a := account(r)
		names[a.Name]++
		if n := names[a.Name]; n > 1 {
			a.Name = fmt.Sprintf("%s (%d)", a.Name, n)
		}
		s.Accounts = append(s.Accounts, a)
	}
	return s, nil
}

// noCurrency is ISO 4217's code for none, which a bank gives an account that holds several.
const noCurrency = "XXX"

func currency(code string) string {
	if code == noCurrency {
		return ""
	}
	return code
}

func account(r rawAccount) model.Account {
	a := model.Account{
		UID:      r.UID,
		Hash:     r.IdentificationHash,
		Holder:   r.Name,
		Kind:     accountKinds[r.CashAccountType],
		Currency: currency(r.Currency),
		State:    model.AccountOpen,
	}
	// The bank leaves out the id of an account it will not give data for, such as a closed or
	// blocked one, without saying which.
	if r.UID == "" {
		a.State = model.AccountUnreadable
	}
	if r.AccountID != nil {
		a.IBAN = r.AccountID.IBAN
		if r.AccountID.Other != nil {
			a.OtherID = r.AccountID.Other.Identification
		}
	}
	for _, id := range r.AllAccountIDs {
		if id.SchemeName == "IBAN" && a.IBAN == "" {
			a.IBAN = id.Identification
		}
		if id.SchemeName != "IBAN" && a.OtherID == "" {
			a.OtherID = id.Identification
		}
	}
	if a.IBAN != "" {
		a.OtherID = ""
	}
	a.Name = label(r, a)
	return a
}

var accountKinds = map[string]model.AccountKind{
	"CACC": model.AccountCurrent, "TRAN": model.AccountCurrent, "SVGS": model.AccountSavings,
	"CARD": model.AccountCard, "LOAN": model.AccountLoan,
}

var accountWords = map[string]string{
	"CACC": "Current", "SVGS": "Savings", "CARD": "Card", "LOAN": "Loan", "CASH": "Cash", "TRAN": "Transacting",
}

// label is what a person picks an account by. The holder's name is left out on purpose: it is the
// same on every account.
func label(r rawAccount, a model.Account) string {
	var parts []string
	if d := strings.TrimSpace(r.Details); d != "" {
		parts = append(parts, d)
	} else if p := strings.TrimSpace(r.Product); p != "" {
		parts = append(parts, p)
	}
	if k := accountWords[r.CashAccountType]; k != "" && (len(parts) == 0 || !strings.EqualFold(parts[0], k)) {
		parts = append(parts, k)
	}
	if a.Currency != "" {
		parts = append(parts, a.Currency)
	}
	if n := strings.Join(strings.Fields(a.Number()), ""); len(n) >= 4 {
		parts = append(parts, "ending "+n[len(n)-4:])
	}
	if len(parts) == 0 {
		return "Account"
	}
	return strings.Join(parts, ", ")
}
