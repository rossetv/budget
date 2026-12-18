package rules

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// The bank's codes that decide something. It marks a direct debit as a transfer.
const (
	codeTransfer   = "TRANSFER"
	codeExchange   = "EXCHANGE"
	codeCard       = "CARD_PAYMENT"
	codeCash       = "ATM"
	codeFee        = "CHARGE"
	codeInApp      = "REV_PAYMENT"
	codeCardBack   = "CARD_REFUND"
	codeInAppBack  = "REV_PAYMENT_REFUND"
	centsPerEuro   = 100
	clockInRefSize = 8
)

type kind string

const (
	kindCardCheck kind = "card check"
	kindOwnMove   kind = "own move"
	kindExchange  kind = "exchange"
	kindMoneyIn   kind = "money in"
	kindRefund    kind = "refund"
	kindSpending  kind = "spending"
)

// owner recognises the household's own accounts.
type owner struct {
	references map[string]string // of the entries of its other accounts, to the account
	names      map[string]bool
	ibans      map[string]bool
	currencies map[string]bool
}

func newOwner(s Stored) owner {
	o := owner{
		references: map[string]string{},
		names:      map[string]bool{},
		ibans:      map[string]bool{},
		currencies: map[string]bool{"EUR": true},
	}
	for _, t := range s.Traces {
		o.references[t.Reference] = t.Account
	}
	for _, a := range s.Accounts {
		o.names[plainName(a.Holder)] = true
		o.ibans[a.IBAN] = true
	}
	for _, c := range reference().Currencies {
		o.currencies[c.Code] = true
	}
	// An entry without a reference, a name or an IBAN must not match an account without one.
	delete(o.references, "")
	delete(o.names, "")
	delete(o.ibans, "")
	return o
}

// plainName ignores case and spacing, which the bank varies from entry to entry.
func plainName(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func (o owner) kindOf(e model.Entry) kind {
	_, otherSide := o.references[e.Reference]
	switch {
	case e.Amount == 0:
		return kindCardCheck
	case e.Code == codeExchange:
		return kindExchange
	case otherSide:
		return kindOwnMove
	case e.Credit:
		// Money back for something that would have been spending the other way round.
		switch e.Code {
		case codeCardBack, codeInAppBack, codeCard, codeCash, codeFee, codeInApp:
			return kindRefund
		}
		return kindMoneyIn
	case o.sentToSelf(e):
		return kindOwnMove
	}
	return kindSpending
}

// sentToSelf finds the moves whose other side the app never reads: to a pocket that is not approved, which
// the bank names only by its currency, as in "To EUR Savings", or to the owner at another bank, whose name
// stands in the text alone when the money goes abroad.
func (o owner) sentToSelf(e model.Entry) bool {
	if e.Code != codeTransfer {
		return false
	}
	if e.Creditor != (model.Party{}) {
		return o.names[plainName(e.Creditor.Name)] || o.ibans[e.Creditor.IBAN]
	}
	return slices.ContainsFunc(e.Text, func(line string) bool {
		words := strings.Fields(line)
		return o.names[plainName(line)] || len(words) >= 2 && words[0] == "To" && o.currencies[words[1]]
	})
}

func wayOf(e model.Entry) model.Way {
	switch {
	case e.Card.Last4 != "":
		return model.Way{Kind: model.WayCard, Last4: e.Card.Last4}
	case e.Code != codeTransfer:
		return model.Way{Kind: model.WayOther}
	case e.Creditor.Name != "" && e.Creditor.IBAN == "" && e.Creditor.OtherID == "":
		return model.Way{Kind: model.WayDebit}
	}
	return model.Way{Kind: model.WayTransfer}
}

// timeOf reads the time the bank hides in a reference, and gives the zero time when there is none on the booking date.
func timeOf(e model.Entry, loc *time.Location) time.Time {
	if len(e.Reference) < clockInRefSize {
		return time.Time{}
	}
	seconds, err := strconv.ParseInt(e.Reference[:clockInRefSize], 16, 64)
	if err != nil {
		return time.Time{}
	}
	at := time.Unix(seconds, 0).In(loc)
	if model.DateOf(at) != e.BookingDate {
		return time.Time{}
	}
	return at
}

// PaidIn says what a purchase was paid in, or nil when nothing certain can be said. The amount stays empty where
// the euro amount is not simply the price rounded up: when it holds a fee, and when money comes back.
func PaidIn(e model.Entry) *model.Original {
	x := e.Exchange
	if x == nil || x.Currency != "EUR" || x.InstructedCurrency != "" && x.InstructedCurrency != "EUR" {
		return nil
	}
	found, ok := OriginalCurrency(fmt.Sprintf("%d.%02d", e.Amount/centsPerEuro, e.Amount%centsPerEuro), x.Rate)
	if !ok {
		return nil
	}
	if e.Credit || hasFee(e) {
		found.Amount = ""
	}
	return &model.Original{Currency: found.Currency, Amount: found.Amount}
}

func hasFee(e model.Entry) bool {
	if e.Exchange.InstructedAmount == "" {
		return false
	}
	sent, ok := new(big.Rat).SetString(e.Exchange.InstructedAmount)
	return !ok || sent.Cmp(big.NewRat(int64(e.Amount), centsPerEuro)) != 0
}
