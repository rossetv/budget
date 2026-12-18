package bank

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	maxPages     = 200
	lookBackDays = 31
)

// availableOrder is the balance types that mean money one can spend, best first.
var availableOrder = []string{"ITAV", "CLAV", "OPAV", "FWAV"}

func (c *Client) Balance(ctx context.Context, a model.Account, v *model.Visitor) (model.Cents, error) {
	if a.UID == "" {
		return 0, fmt.Errorf("the account has no bank id: %w", model.ErrUnavailable)
	}
	var out struct {
		Balances []struct {
			Type   string `json:"balance_type"`
			Amount struct {
				Currency string `json:"currency"`
				Amount   string `json:"amount"`
			} `json:"balance_amount"`
		} `json:"balances"`
	}
	if err := c.do(ctx, http.MethodGet, "/accounts/"+url.PathEscape(a.UID)+"/balances", nil, nil, &out, v); err != nil {
		return 0, err
	}
	for _, want := range availableOrder {
		for _, b := range out.Balances {
			if b.Type != want || (a.Currency != "" && b.Amount.Currency != a.Currency) {
				continue
			}
			n, err := parseCents(b.Amount.Amount, true)
			if err != nil {
				return 0, fmt.Errorf("the available balance is not a readable amount: %w", model.ErrUnavailable)
			}
			return n, nil
		}
	}
	return 0, fmt.Errorf("the bank gave no available balance: %w", model.ErrUnavailable)
}

// Entries reads every page or none: a failure half way gives no entries.
func (c *Client) Entries(ctx context.Context, a model.Account, since model.Date, loc *time.Location, v *model.Visitor) ([]model.Entry, error) {
	if a.UID == "" {
		return nil, fmt.Errorf("the account has no bank id: %w", model.ErrUnavailable)
	}
	if loc == nil {
		loc = time.UTC
	}
	now := c.now()
	route := "/accounts/" + url.PathEscape(a.UID) + "/transactions"
	query := map[string]string{"strategy": "longest"}
	if since != "" {
		query = map[string]string{"date_from": string(since)}
	}

	var raws []json.RawMessage
	seen := map[string]bool{}
	for page := 0; ; page++ {
		if page == maxPages {
			return nil, fmt.Errorf("the bank gave more pages than the app will read: %w", model.ErrUnavailable)
		}
		var out struct {
			Transactions []json.RawMessage `json:"transactions"`
			Continuation *string           `json:"continuation_key"`
		}
		if err := c.do(ctx, http.MethodGet, route, query, nil, &out, v); err != nil {
			return nil, err
		}
		raws = append(raws, out.Transactions...)
		if out.Continuation == nil || *out.Continuation == "" {
			break
		}
		if seen[*out.Continuation] {
			return nil, fmt.Errorf("the bank's pages do not end: %w", model.ErrUnavailable)
		}
		seen[*out.Continuation] = true
		query = map[string]string{"continuation_key": *out.Continuation}
	}

	entries := make([]model.Entry, 0, len(raws))
	for _, raw := range raws {
		e, err := entry(raw, a.Hash, now, loc)
		if err != nil {
			return nil, fmt.Errorf("an entry could not be used: %w: %w", err, model.ErrUnavailable)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

type party struct {
	Name *string `json:"name"`
}

type partyAccount struct {
	IBAN  *string `json:"iban"`
	Other *struct {
		Identification *string `json:"identification"`
	} `json:"other"`
}

type extraID struct {
	Identification string `json:"identification"`
	SchemeName     string `json:"scheme_name"`
	Issuer         string `json:"issuer"`
}

type rawEntry struct {
	Reference string `json:"entry_reference"`
	Amount    struct {
		Currency string `json:"currency"`
		Amount   string `json:"amount"`
	} `json:"transaction_amount"`
	Indicator string `json:"credit_debit_indicator"`
	Status    string `json:"status"`
	Booking   string `json:"booking_date"`
	Value     string `json:"value_date"`
	Code      struct {
		Code *string `json:"code"`
	} `json:"bank_transaction_code"`
	Creditor        party         `json:"creditor"`
	Debtor          party         `json:"debtor"`
	CreditorAccount *partyAccount `json:"creditor_account"`
	DebtorAccount   *partyAccount `json:"debtor_account"`
	Remittance      []string      `json:"remittance_information"`
	DebtorExtra     []extraID     `json:"debtor_account_additional_identification"`
	CreditorExtra   []extraID     `json:"creditor_account_additional_identification"`
	Exchange        *struct {
		Unit     string `json:"unit_currency"`
		Rate     string `json:"exchange_rate"`
		Instruct *struct {
			Currency string `json:"currency"`
			Amount   string `json:"amount"`
		} `json:"instructed_amount"`
	} `json:"exchange_rate"`
}

// entry never puts anything of the entry into its error.
func entry(raw json.RawMessage, account string, now time.Time, loc *time.Location) (model.Entry, error) {
	var r rawEntry
	if err := json.Unmarshal(raw, &r); err != nil {
		return model.Entry{}, fmt.Errorf("an entry was not in the form expected")
	}
	e := model.Entry{
		Account:   account,
		Reference: r.Reference,
		Status:    r.Status,
		Currency:  r.Amount.Currency,
		Raw:       append(json.RawMessage(nil), raw...),
	}
	switch r.Indicator {
	case "CRDT":
		e.Credit = true
	case "DBIT":
	default:
		return e, fmt.Errorf("an entry did not say whether money came in or went out")
	}
	n, err := parseCents(r.Amount.Amount, false)
	if err != nil {
		return e, fmt.Errorf("an entry had an amount that could not be read")
	}
	e.Amount = n
	if r.Code.Code != nil {
		e.Code = *r.Code.Code
	}
	booked := r.Status == model.StatusBooked
	if booked && r.Reference == "" {
		return e, fmt.Errorf("a booked entry had no reference")
	}
	e.ValueDate, _ = model.ParseDate(r.Value)
	e.BookingDate, _ = model.ParseDate(r.Booking)
	if e.BookingDate == "" {
		e.BookingDate = fillDate(r.Reference, e.ValueDate, booked, now, loc)
		if e.BookingDate == "" {
			return e, fmt.Errorf("a booked entry had no usable date")
		}
	}

	e.Creditor = side(r.Creditor, r.CreditorAccount)
	e.Debtor = side(r.Debtor, r.DebtorAccount)
	for _, x := range append(append([]extraID(nil), r.DebtorExtra...), r.CreditorExtra...) {
		if x.SchemeName == "CPAN" && x.Identification != "" {
			e.Card = model.Card{Last4: lastFour(x.Identification), Network: strings.ToLower(x.Issuer)}
			break
		}
	}
	e.Text = r.Remittance
	if x := r.Exchange; x != nil {
		e.Exchange = &model.Exchange{Currency: x.Unit, Rate: x.Rate}
		if x.Instruct != nil {
			e.Exchange.InstructedCurrency, e.Exchange.InstructedAmount = x.Instruct.Currency, x.Instruct.Amount
		}
	}
	return e, nil
}

// fillDate follows the contract: the day in the reference, the value date, and for an entry not yet
// booked the day of the read.
func fillDate(ref string, value model.Date, booked bool, now time.Time, loc *time.Location) model.Date {
	if len(ref) >= 8 {
		if secs, err := strconv.ParseUint(ref[:8], 16, 32); err == nil {
			t := time.Unix(int64(secs), 0)
			if !t.After(now) && t.After(now.AddDate(0, 0, -lookBackDays)) {
				return model.DateOf(t.In(loc))
			}
		}
	}
	if value != "" {
		return value
	}
	if !booked {
		return model.DateOf(now.In(loc))
	}
	return ""
}

func side(p party, a *partyAccount) model.Party {
	var out model.Party
	if p.Name != nil {
		out.Name = *p.Name
	}
	if a != nil {
		if a.IBAN != nil {
			out.IBAN = *a.IBAN
		}
		if a.Other != nil && a.Other.Identification != nil {
			out.OtherID = *a.Other.Identification
		}
	}
	return out
}

func lastFour(s string) string {
	if len(s) > 4 {
		return s[len(s)-4:]
	}
	return s
}

// parseCents reads a decimal such as "22.35" into whole cents without floats.
func parseCents(s string, signed bool) (model.Cents, error) {
	neg := false
	if signed && strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(whole) > 15 || len(frac) > 12 || !digits(whole) || !digits(frac) {
		return 0, fmt.Errorf("not an amount")
	}
	if len(frac) > 2 {
		if strings.Trim(frac[2:], "0") != "" {
			return 0, fmt.Errorf("not whole cents")
		}
		frac = frac[:2]
	}
	frac += strings.Repeat("0", 2-len(frac))
	n, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, err
	}
	if neg {
		n = -n
	}
	return model.Cents(n), nil
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
