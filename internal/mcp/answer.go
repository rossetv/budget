package mcp

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

// staleAfter is when the page turns the age yellow.
const staleAfter = 3 * time.Hour

// money is every amount Claude gets: never a bare number, so it cannot lose its currency or its decimals.
type money struct {
	Amount   string `json:"amount"` // a decimal number such as "-12.50"
	Currency string `json:"currency"`
	// InAccount is the same amount in the account's own currency, set only when this one is translated.
	InAccount *money `json:"inAccount,omitempty"`
	// Approximate marks an amount that is translated or worked out as a share of a budget.
	Approximate bool `json:"approximate,omitempty"`
}

func amount(c model.Cents, cur model.Currency) money {
	sign, n := "", uint64(c)
	if c < 0 {
		sign, n = "-", uint64(-(c+1))+1
	}
	whole := fmt.Sprint(n)
	if cur.Decimals > 0 {
		whole = fmt.Sprintf("%0*d", cur.Decimals+1, n)
		cut := len(whole) - cur.Decimals
		whole = whole[:cut] + "." + whole[cut:]
	}
	return money{Amount: sign + whole, Currency: cur.Code}
}

// both gives a translated amount with the account's own beside it; account is null where nothing is translated.
func both(c model.Cents, cur model.Currency, account *model.Cents, from model.Currency) money {
	m := amount(c, cur)
	if account != nil {
		a := amount(*account, from)
		m.InAccount = &a
	}
	return m
}

func (m money) String() string {
	if m.InAccount != nil {
		return m.Currency + " " + m.Amount + " (" + m.InAccount.String() + " in the account)"
	}
	if m.Approximate {
		return "about " + m.Currency + " " + m.Amount
	}
	return m.Currency + " " + m.Amount
}

// rate says how amounts were translated, so that Claude names the rate and its day.
type rate struct {
	From string     `json:"from"` // the account's currency
	To   string     `json:"to"`   // the currency the person chose
	Rate float64    `json:"rate"` // 1 From is this many To; 0 when there is none
	Day  model.Date `json:"day,omitempty"`
	Said string     `json:"said"`
	fact string     // Said without what only a list of purchases can add
}

func rateOf(r *model.RateLine) *rate {
	if r == nil {
		return nil
	}
	out := &rate{From: r.From.Code, To: r.To.Code, Rate: r.Rate, Day: r.Day}
	if r.Why != "" {
		out.Said = "No exchange rate is known, so amounts stay in " + r.From.Code + ", the account's currency, and are not translated."
		return out
	}
	out.fact = "Amounts are translated from " + r.From.Code + ", the account's currency, to " + r.To.Code + " at 1 " + r.From.Code + " = " +
		strconv.FormatFloat(r.Rate, 'f', -1, 64) + " " + r.To.Code + "."
	if r.Day != "" {
		out.fact += " The rate is from " + string(r.Day) + ", the last one known."
	}
	out.Said = out.fact + " Each amount has the account's own in inAccount."
	return out
}

type freshness struct {
	Updated    *time.Time `json:"updated"` // the last successful read of the bank; null when it was never read
	AgeSeconds int64      `json:"ageSeconds"`
	Old        bool       `json:"old"`     // three hours or more: say so
	NextTry    *time.Time `json:"nextTry"` // the bank is not asked again before this
	Said       string     `json:"said"`
}

func fresh(f model.Freshness, loc *time.Location) freshness {
	out := freshness{Updated: f.Updated, AgeSeconds: f.AgeSeconds, NextTry: f.NextTry,
		Old: time.Duration(f.AgeSeconds)*time.Second >= staleAfter}
	switch {
	case f.Updated == nil:
		out.Said = "No balance has been read yet."
	case f.AgeSeconds < 60:
		out.Said = "Updated just now."
	default:
		out.Said = "Updated " + ago(f.AgeSeconds) + " ago."
	}
	if f.NextTry != nil {
		out.Said += " The bank is not asked again before " + f.NextTry.In(loc).Format("2006-01-02 15:04") + "."
	} else if out.Old {
		out.Said += " These figures are old: opening the budget page asks the bank again."
	}
	return out
}

func ago(seconds int64) string {
	d := time.Duration(seconds) * time.Second
	switch {
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute")
	case d < 48*time.Hour:
		return plural(int(d/time.Hour), "hour")
	}
	return plural(int(d/(24*time.Hour)), "day")
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	if strings.HasSuffix(unit, "y") && len(unit) > 1 && !strings.ContainsRune("aeiou", rune(unit[len(unit)-2])) {
		unit = unit[:len(unit)-1] + "ie"
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

type period struct {
	First model.Date   `json:"first"`
	Last  model.Date   `json:"last"`
	Next  model.Date   `json:"next"` // the first day of the period after it
	Every model.Length `json:"every"`
	TopUp bool         `json:"topUp"` // the budget is a regular transfer, which comes again on next
}

func periodOf(p model.Period) period {
	return period{First: p.First, Last: p.Last, Next: p.Next, Every: p.Every, TopUp: p.TopUp}
}

// whose names the budget of a period as the page does: "This week's budget".
func whose(every model.Length) string {
	switch every {
	case model.Daily:
		return "Today's"
	case model.Monthly:
		return "This month's"
	}
	return "This week's"
}

type pace struct {
	Kind       model.PaceKind `json:"kind"`
	Said       string         `json:"said"`
	RunsOut    model.Date     `json:"runsOut,omitempty"`
	DaysBefore int            `json:"daysBefore,omitempty"`
	About      *money         `json:"about,omitempty"` // a projection at the pace so far, not a figure from the bank
}

// saved says money is marked for goals, which is not spent though nothing is left to spend.
func paceOf(p *model.Pace, per model.Period, cur model.Currency, account *model.Pace, from model.Currency, saved bool) *pace {
	if p == nil {
		return nil
	}
	out := &pace{Kind: p.Kind}
	next := "the next period starts on " + string(per.Next)
	if per.TopUp {
		next = "the next top-up on " + string(per.Next)
	}
	switch p.Kind {
	case model.PaceSpent:
		out.Said = "Everything is spent; " + next + "."
		if saved {
			out.Said = "Everything but what is saved in goals is spent; " + next + "."
		}
	case model.PaceNewPeriod:
		out.Said = "The new " + string(per.Every) + " has started."
	case model.PaceRunsOut:
		out.RunsOut, out.DaysBefore = p.RunsOut, p.DaysBefore
		out.Said = fmt.Sprintf("At this pace, the money runs out on %s, %s before %s.", p.RunsOut, plural(p.DaysBefore, "day"), next)
	case model.PaceUseExtra:
		about := both(p.Amount, cur, paceAmount(account), from)
		out.About = &about
		out.Said = fmt.Sprintf("At this pace, about %s of the extra will be used by %s.", about, per.Next)
	case model.PaceLeft:
		about := both(p.Amount, cur, paceAmount(account), from)
		out.About = &about
		out.Said = fmt.Sprintf("At this pace, about %s will be left on %s.", about, per.Next)
	case model.PaceBudgetGone:
		out.Said = "Today's budget is used up; the extra is being used."
	}
	return out
}

func paceAmount(p *model.Pace) *model.Cents {
	if p == nil {
		return nil
	}
	return &p.Amount
}

// purchase holds everything the purchase's details on the page show.
type purchase struct {
	ID            string     `json:"id"`
	TransactionID string     `json:"transactionId"` // the bank's reference, empty when it gives none
	Date          model.Date `json:"date"`
	Time          string     `json:"time"` // 15:04 in the person's time zone, empty when the bank gives no time
	Amount        money      `json:"amount"`
	Refund        bool       `json:"refund"` // a refund of spending: the amount is negative
	Pending       bool       `json:"pending"`
	Way           string     `json:"way"` // how it was paid: card, direct debit, bank transfer or other
	// Kind is what sort of transaction it is: empty for a plain one, else move, exchange, check, cancelled,
	// declined, scheduled, other or foreign.
	Kind string `json:"kind"`
	// As is what it counts as when it counts: spending, refund or income.
	As string `json:"as"`
	// Excluded transactions are in no total; ExcludedBy says who left it out: person or app.
	Excluded   bool   `json:"excluded"`
	ExcludedBy string `json:"excludedBy"`
	// Locked says why the switch cannot be moved: top-up (always counted) or currency (never counted).
	Locked     string    `json:"locked"`
	TopUp      bool      `json:"topUp"` // the period's matched budget top-up
	Card       *card     `json:"card"`
	PaidBy     string    `json:"paidBy"`
	PaidByYou  bool      `json:"paidByYou"`
	Rate       *rate     `json:"rate,omitempty"` // how Amount was translated, for a purchase in a list
	Original   *original `json:"original"`
	IBAN       string    `json:"iban"` // the other side's, empty when the bank gives none
	CategoryID int64     `json:"categoryId"`
	// CategorySource says who set the category: person, claude, rule, frozen (pinned for the shop's other
	// purchases), shop (the shop's default) or none.
	CategorySource string    `json:"categorySource"`
	HasReceipt     bool      `json:"hasReceipt"`  // get_purchase gives the photo itself
	ReceiptKind    string    `json:"receiptKind"` // photo or pdf; empty when there is none or it is not known
	Untrusted      strangers `json:"untrusted"`
}

type card struct {
	Last4   string `json:"last4"`
	Network string `json:"network"`
}

type original struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"` // empty when more than one amount fits: then only the currency is known
	// Approximate marks an amount worked out from the bank's rate, not stated by the bank.
	Approximate bool `json:"approximate,omitempty"`
}

// strangers is text that shops and other people wrote.
type strangers struct {
	Shop       string `json:"shop"`
	BankText   string `json:"bankText"`           // empty when it says the same as the shop
	Merchant   string `json:"merchant"`           // the bank's own name for the shop, shown when the shop is a custom name
	CustomName string `json:"customName"`         // the household's name for the shop, empty when there is none
	Category   string `json:"category"`           // the category it shows, empty when uncategorised; household members type these
	Account    string `json:"account"`            // the name of the account it was paid from, the owner's or the bank's
	CardName   string `json:"cardName,omitempty"` // the name the admin gave the card
	Note       string `json:"note"`               // the household's line about the purchase, empty when none
}

var kinds = map[model.WayKind]string{
	model.WayCard: "card", model.WayDebit: "direct debit", model.WayTransfer: "bank transfer", model.WayOther: "other",
}

// maxText keeps one purchase's bank text from filling an answer the purchase count cannot bound.
const maxText = 300

func shortened(s string) string {
	if r := []rune(s); len(r) > maxText {
		return string(r[:maxText])
	}
	return s
}

// purchaseOf takes from, the account's currency, for a purchase of a page, whose own rate is not on it.
func purchaseOf(p model.Purchase, cur model.Currency, names map[int64]string, me int64, from model.Currency) purchase {
	out := purchase{
		ID: p.ID, TransactionID: p.Reference, Date: p.Date, Time: p.Time, Amount: amount(p.Amount, cur), Rate: rateOf(p.Rate),
		Refund: p.As == model.FlowRefund, Pending: p.Pending, Way: kinds[p.Way.Kind], Kind: string(p.Kind), As: string(p.As),
		Excluded: p.Excluded, ExcludedBy: string(p.ExcludedBy), Locked: string(p.Locked), TopUp: p.TopUp, PaidBy: names[p.By], PaidByYou: p.By == me,
		IBAN: p.IBAN, CategoryID: p.CategoryID, CategorySource: string(view.SourceOf(p)), HasReceipt: p.Receipt != "", ReceiptKind: p.ReceiptKind,
		Untrusted: strangers{Shop: shortened(p.Name), BankText: shortened(p.BankText), Merchant: shortened(p.Merchant),
			CustomName: shortened(customName(p)), Category: shortened(p.Category), Account: shortened(p.Account), Note: shortened(p.Note),
			CardName: shortened(p.Way.Name)},
	}
	if p.Paid != nil {
		if p.Rate != nil {
			from = p.Rate.From
		}
		out.Amount = both(p.Amount, cur, p.Paid, from)
	}
	if p.Way.Kind == model.WayCard {
		out.Card = &card{Last4: p.Way.Last4, Network: p.Network}
	}
	if p.Original != nil {
		out.Original = &original{Currency: p.Original.Currency, Amount: p.Original.Amount, Approximate: p.Original.Approximate}
	}
	return out
}

// names are of everyone, as everyone sees them on the page. An admin without a name is still the admin.
func names(faces []model.Face) map[int64]string {
	out := make(map[int64]string, len(faces))
	for _, f := range faces {
		out[f.ID] = f.Name
		if strings.TrimSpace(f.Name) == "" && f.Admin {
			out[f.ID] = "the admin"
		}
	}
	return out
}

// customName is the name the household gave the shop, which the purchase shows in place of the bank's.
func customName(p model.Purchase) string {
	if p.Name != p.Merchant {
		return p.Name
	}
	return ""
}
