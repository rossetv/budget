package bank

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/rossetv/budget/internal/model"
)

const (
	maxPages     = 200
	lookBackDays = 31
)

// availableOrder is the balance types that mean money one can spend, best first. bookedOrder is those of
// what is booked or expected, best first. Balance says which list comes first.
var (
	availableOrder = []string{"ITAV", "CLAV", "OPAV", "FWAV"}
	bookedOrder    = []string{"CLBD", "ITBD", "XPCD", "OPBD", "PRCD"}
)

func (c *Client) Balance(ctx context.Context, a model.Account, v *model.Visitor) (model.Balance, error) {
	if a.UID == "" {
		return model.Balance{}, fmt.Errorf("the account has no bank id: %w", model.ErrUnavailable)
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
		return model.Balance{}, err
	}
	order := slices.Concat(availableOrder, bookedOrder)
	// What is available on a card or a loan can be the credit left. The budget counts exactly that.
	if (a.Kind == model.AccountCard || a.Kind == model.AccountLoan) && !a.Counts {
		order = slices.Concat(bookedOrder, availableOrder)
	}
	for _, want := range order {
		for _, b := range out.Balances {
			if b.Type != want || (a.Currency != "" && b.Amount.Currency != a.Currency) {
				continue
			}
			n, err := parseCents(b.Amount.Amount, decimalsOf(b.Amount.Currency), true)
			if err != nil {
				return model.Balance{}, fmt.Errorf("the balance is not a readable amount: %w", model.ErrUnavailable)
			}
			// The expected balance, though no available one, has what is pending taken off already.
			booked := want != "XPCD" && !slices.Contains(availableOrder, want)
			return model.Balance{Amount: n, Booked: booked}, nil
		}
	}
	return model.Balance{}, fmt.Errorf("the bank gave no balance the app can use: %w", model.ErrUnavailable)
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
	first := map[string]string{"strategy": "longest"}
	if since != "" {
		first = map[string]string{"date_from": string(since)}
	}
	query := first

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
		query = maps.Clone(first)
		query["continuation_key"] = *out.Continuation
	}

	entries := make([]model.Entry, 0, len(raws))
	for _, raw := range raws {
		e, err := entry(raw, a, now, loc)
		if err != nil {
			return nil, fmt.Errorf("an entry could not be used: %w: %w", err, model.ErrUnavailable)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

type party struct {
	Name string `json:"name"`
}

type partyAccount struct {
	IBAN  string `json:"iban"`
	Other *struct {
		Identification string `json:"identification"`
	} `json:"other"`
}

type extraID struct {
	Identification string `json:"identification"`
	SchemeName     string `json:"scheme_name"`
	Issuer         string `json:"issuer"`
}

type amount struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
}

type rawEntry struct {
	Reference   string `json:"entry_reference"`
	Amount      amount `json:"transaction_amount"`
	Indicator   string `json:"credit_debit_indicator"`
	Status      string `json:"status"`
	Booking     string `json:"booking_date"`
	Value       string `json:"value_date"`
	Transaction string `json:"transaction_date"`
	Merchant    string `json:"merchant_category_code"`
	Code        struct {
		Code        string `json:"code"`
		SubCode     string `json:"sub_code"`
		Description string `json:"description"`
	} `json:"bank_transaction_code"`
	Creditor        party         `json:"creditor"`
	Debtor          party         `json:"debtor"`
	CreditorAccount *partyAccount `json:"creditor_account"`
	DebtorAccount   *partyAccount `json:"debtor_account"`
	Remittance      []string      `json:"remittance_information"`
	DebtorExtra     []extraID     `json:"debtor_account_additional_identification"`
	CreditorExtra   []extraID     `json:"creditor_account_additional_identification"`
	Exchange        *struct {
		Unit     string  `json:"unit_currency"`
		Rate     string  `json:"exchange_rate"`
		Instruct *amount `json:"instructed_amount"`
	} `json:"exchange_rate"`
}

// entry never puts anything of the entry into its error.
func entry(raw json.RawMessage, a model.Account, now time.Time, loc *time.Location) (model.Entry, error) {
	var r rawEntry
	if err := json.Unmarshal(raw, &r); err != nil {
		return model.Entry{}, fmt.Errorf("an entry was not in the form expected")
	}
	e := model.Entry{
		Account:   a.Hash,
		Reference: r.Reference,
		Status:    r.Status,
		Currency:  currency(r.Amount.Currency),
		Raw:       append(json.RawMessage(nil), raw...),
	}
	// A hold is money set aside for a purchase not yet booked.
	if e.Status == "HOLD" {
		e.Status = model.StatusPending
	}
	cur := e.Currency
	if cur == "" {
		cur = a.Currency
	}
	n, err := parseCents(r.Amount.Amount, decimalsOf(cur), true)
	if err != nil {
		return e, fmt.Errorf("an entry had an amount that could not be read")
	}
	switch r.Indicator {
	case "CRDT":
		e.Credit = true
	case "DBIT":
	case "":
		e.Credit = n >= 0
	default:
		return e, fmt.Errorf("an entry did not say whether money came in or went out")
	}
	e.Amount = max(n, -n)
	booked := e.Status == model.StatusBooked
	e.ValueDate, _ = model.ParseDate(r.Value)
	e.TransactionDate, _ = model.ParseDate(r.Transaction)
	e.BookingDate, _ = model.ParseDate(r.Booking)
	if e.BookingDate == "" {
		e.BookingDate = fillDate(r.Reference, e.ValueDate, e.TransactionDate, booked, now, loc)
		if e.BookingDate == "" {
			return e, fmt.Errorf("a booked entry had no usable date")
		}
	}

	e.Creditor = side(r.Creditor, r.CreditorAccount)
	e.Debtor = side(r.Debtor, r.DebtorAccount)
	card := false
	for _, x := range append(append([]extraID(nil), r.DebtorExtra...), r.CreditorExtra...) {
		if x.SchemeName == "CPAN" {
			card = true
			e.Card = model.Card{Last4: lastFour(x.Identification), Network: strings.ToLower(strings.TrimSpace(x.Issuer))}
			break
		}
	}
	other := e.Creditor
	if e.Credit {
		other = e.Debtor
	}
	e.Kind = kindOf(r.Code.Code, r.Code.SubCode, r.Code.Description, card, r.Merchant, other.Number() != "")
	e.MerchantCode = strings.TrimSpace(r.Merchant)
	e.Text = r.Remittance
	if x := r.Exchange; x != nil {
		e.Exchange = &model.Exchange{Currency: x.Unit, Rate: x.Rate}
		if x.Instruct != nil {
			e.Exchange.InstructedCurrency, e.Exchange.InstructedAmount = x.Instruct.Currency, x.Instruct.Amount
		}
	}
	return e, nil
}

// kindWords are the words that say what an entry is: those of ISO 20022's transaction codes, which many
// banks use, and plain English ones. The first kind whose words appear wins, so that a cash withdrawal
// with a card is cash and a card's fee is a fee. A refund is a card kind: the rules count a credit of that
// kind as a refund of a payment.
var kindWords = []struct {
	kind  model.EntryKind
	words []string
}{
	{model.EntryCash, []string{"ATM", "CWDL", "CDPT", "CASH"}},
	{model.EntryExchange, []string{"EXCHANGE", "FORX"}},
	{model.EntryOther, []string{"FEE", "FEES", "CHARGE", "CHARGES", "CHRG", "COMM", "COMMISSION", "INTEREST", "INTR"}},
	{model.EntryDebit, []string{"DD", "SDD", "IDDT", "RDDT", "ESDD", "BBDD", "PMDD", "UPDD", "OODD", "DIRECTDEBIT"}},
	{model.EntryCard, []string{"CARD", "CCRD", "MCRD", "POS", "POSD", "POSC", "REFUND"}},
	{model.EntryTransfer, []string{"TRANSFER", "TRF", "ICDT", "RCDT", "ESCT", "SCT", "DMCT", "XBCT", "STDO", "AUTT"}},
}

// cashMerchants are the merchant categories of cash from a machine or a counter.
var cashMerchants = []string{"6010", "6011"}

// kindOf works the kind out of the bank's codes and description, whatever words of those it uses, and
// then of what else the entry shows: a card, a merchant category, an account on the other side.
func kindOf(code, sub, description string, card bool, merchant string, otherAccount bool) model.EntryKind {
	words := strings.FieldsFunc(strings.ToUpper(code+" "+sub+" "+description), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if i := slices.Index(words, "DIRECT"); i >= 0 && i+1 < len(words) && words[i+1] == "DEBIT" {
		words = append(words, "DIRECTDEBIT")
	}
	for _, k := range kindWords {
		for _, w := range k.words {
			if slices.Contains(words, w) {
				return k.kind
			}
		}
	}
	switch {
	case slices.Contains(cashMerchants, merchant):
		return model.EntryCash
	case card, merchant != "":
		return model.EntryCard
	case otherAccount:
		return model.EntryTransfer
	}
	return model.EntryUnknown
}

// fillDate follows the contract: the value date, the day it was made, the day in the reference, and for
// an entry not yet booked the day of the read.
func fillDate(ref string, value, made model.Date, booked bool, now time.Time, loc *time.Location) model.Date {
	if value != "" {
		return value
	}
	if made != "" {
		return made
	}
	if len(ref) >= 8 {
		if secs, err := strconv.ParseUint(ref[:8], 16, 32); err == nil {
			t := time.Unix(int64(secs), 0)
			if !t.After(now) && t.After(now.AddDate(0, 0, -lookBackDays)) {
				return model.DateOf(t.In(loc))
			}
		}
	}
	if !booked {
		return model.DateOf(now.In(loc))
	}
	return ""
}

func side(p party, a *partyAccount) model.Party {
	out := model.Party{Name: p.Name}
	if a != nil {
		out.IBAN = a.IBAN
		if a.Other != nil {
			out.OtherID = a.Other.Identification
		}
	}
	return out
}

// lastFour gives the last four digits of a card number, masked or not, and nothing when the bank gives fewer.
func lastFour(s string) string {
	s = strings.Join(strings.Fields(s), "")
	if len(s) < 4 || !digits(s[len(s)-4:]) {
		return ""
	}
	return s[len(s)-4:]
}

// decimalsOf takes two for an amount whose currency the bank does not name, as nearly all have two.
func decimalsOf(code string) int {
	if code == "" {
		return 2
	}
	return model.CurrencyOf(code).Decimals
}

// parseCents reads a decimal such as "22.35" into the currency's smallest unit without floats.
func parseCents(s string, decimals int, signed bool) (model.Cents, error) {
	neg := false
	if signed && strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(whole) > 15 || len(frac) > 12 || !digits(whole) || !digits(frac) {
		return 0, fmt.Errorf("not an amount")
	}
	if len(frac) > decimals {
		if strings.Trim(frac[decimals:], "0") != "" {
			return 0, fmt.Errorf("smaller than the currency's smallest unit")
		}
		frac = frac[:decimals]
	}
	frac += strings.Repeat("0", decimals-len(frac))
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
