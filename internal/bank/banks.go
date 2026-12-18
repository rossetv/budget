package bank

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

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
		list = append(list, model.BankInfo{
			BankID:    model.BankID{Country: b.Country, Name: b.Name},
			MaxAccess: time.Duration(b.MaxValid) * time.Second,
		})
	}
	return list, nil
}

// Authorise gives the address of the bank's approval page.
func (c *Client) Authorise(ctx context.Context, bank model.BankID, state string, until time.Time) (string, error) {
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
	for _, r := range out.Accounts {
		// identification_hash is the bank's own stable name for an account. The list beside it
		// can hold a value that two accounts share, so it is never used to tell them apart.
		if r.UID == "" || r.IdentificationHash == "" {
			return model.Session{}, fmt.Errorf("the bank service described an account without an identity: %w", model.ErrUnavailable)
		}
		if seen[r.IdentificationHash] {
			return model.Session{}, fmt.Errorf("the bank service gave two accounts the same identity: %w", model.ErrUnavailable)
		}
		seen[r.IdentificationHash] = true
		s.Accounts = append(s.Accounts, account(r))
	}
	return s, nil
}

func account(r rawAccount) model.Account {
	iban := ""
	if r.AccountID != nil {
		iban = r.AccountID.IBAN
	}
	if iban == "" {
		for _, id := range r.AllAccountIDs {
			if id.SchemeName == "IBAN" && id.Identification != "" {
				iban = id.Identification
				break
			}
		}
	}
	return model.Account{
		UID:      r.UID,
		Hash:     r.IdentificationHash,
		Holder:   r.Name,
		Name:     label(r, iban),
		IBAN:     iban,
		Currency: r.Currency,
	}
}

var kinds = map[string]string{
	"CACC": "Current", "SVGS": "Savings", "CARD": "Card", "LOAN": "Loan", "CASH": "Cash", "TRAN": "Transacting",
}

// label is what a person picks an account by. The holder's name is left out on purpose: it is the
// same on every account.
func label(r rawAccount, iban string) string {
	var parts []string
	if d := strings.TrimSpace(r.Details); d != "" {
		parts = append(parts, d)
	}
	if k := kinds[r.CashAccountType]; k != "" && (len(parts) == 0 || !strings.EqualFold(parts[0], k)) {
		parts = append(parts, k)
	}
	if r.Currency != "" {
		parts = append(parts, r.Currency)
	}
	if len(iban) >= 4 {
		parts = append(parts, "ending "+iban[len(iban)-4:])
	}
	if len(parts) == 0 {
		return "Account"
	}
	return strings.Join(parts, ", ")
}
