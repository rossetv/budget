package mcp

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

// maxRows keeps a list of merchants or groups within what a model reads well; the totals stay whole.
const maxRows = 200

// maxSearch is far longer than any shop's name.
const maxSearch = 100

func (t *tools) explore(s *sdk.Server) {
	read(s, "income_totals", "What came in between two days, left-out transactions excluded, added up by income category (with the money in that has no income category) and by the budget's own period, oldest first, with the total. A refund from a shop is not income. Amounts are positive.", t.income)
	read(s, "list_categories", "The categories, each with its id, name, icon, which list it is on (income: the list for money in; otherwise the spending list; allowance: the one a matched budget top-up takes), how many counted purchases it holds between two days and what they add up to, and the same for the purchases with no category. Excluded transactions are not counted. Use it to find a category's id. For where the money of the current week or month went by category, use spending_breakdown.", t.categories)
	read(s, "find_purchases", "Transactions of the shared budget that match all of the filters given (the person's other accounts are not searched: list_account_transactions does that with its text), newest first (when text is a number without decimals, those of exactly that amount come before the rest), 100 at a time with the number of all that match; with no kind, as or excluded filter, every transaction matches, the excluded ones too. Each has its id, day, amount, kind, as (spending, refund or income), excluded and excludedBy, topUp, the name shown, the bank's own name for the shop, the household's custom name if any, its category and where that came from (own: it has a category; none: uncategorised), and the household's note if any. Use uncategorised to find what still needs a category. text also matches the note, the category's name and an amount; persons, categories and minimum narrow it further. Besides the page it gives spent (what counts as spending among all that match) and each person's count and share. When next is given, more match: call again with the same filters and that next.", t.find)
	read(s, "list_merchants", "The shops purchases were made at between two days, by the bank's own name for them: the household's custom name if any, the category its later purchases start with, if any, how many purchases and what they add up to. Biggest first, 200 at a time with the number of all shops. When next is given, more shops follow: call again with the same days and that next.", t.merchants)
	read(s, "spending_totals", "What was spent between two days (excluded transactions and income are left out), added up by group_by: category, merchant, week, month or the budget's own period (past 200 groups of time the oldest are left out, and the answer says so). With compare_from and compare_to, each group also has the same figures for that second span and the difference (from minus compare), to answer 'more or less than last month'. When the amounts are translated, the account's own total is of the first span only.", t.totals)
}

type exploreRange struct {
	From string `json:"from,omitempty" jsonschema:"the first day, YYYY-MM-DD; leave out to start as far back as this person may see"`
	To   string `json:"to,omitempty" jsonschema:"the last day, YYYY-MM-DD; leave out for up to today"`
}

func (r exploreRange) days() (view.Range, error) {
	from, err := optionalDate("from", r.From)
	if err != nil {
		return view.Range{}, err
	}
	to, err := optionalDate("to", r.To)
	if err != nil {
		return view.Range{}, err
	}
	if from != "" && to != "" && to < from {
		return view.Range{}, badInput{"to", "to comes before from."}
	}
	return view.Range{From: from, To: to}, nil
}

// reached refuses a span that ends before what this person may see, and otherwise says how far back they
// can see when the span starts earlier.
func reached(b view.Basis, r view.Range) (said string, since model.Date, err error) {
	if b.Since == "" {
		return "", "", nil
	}
	if r.To != "" && r.To < b.Since {
		if b.Since == b.TrackFrom {
			return "", "", &model.NotTrackedError{From: b.TrackFrom}
		}
		return "", "", &view.OutOfReachError{Since: b.Since}
	}
	if r.From >= b.Since {
		return "", "", nil
	}
	if b.Since == b.TrackFrom {
		return " Tracking began on " + string(b.Since) + ", so nothing before it is included.", b.Since, nil
	}
	return " This person can see back to " + string(b.Since) + " only, so nothing before it is included.", b.Since, nil
}

// basisSaid says what the amounts are in when no rate could translate them.
func basisSaid(b view.Basis) string {
	if b.NoRate == nil {
		return ""
	}
	return " " + rateOf(b.NoRate).Said
}

// noFigures answers when no account counts: the one sentence list_purchases gives, and none of the usual figures.
func noFigures(key string) (any, string, error) {
	return map[string]any{key: []any{}}, noAccount, nil
}

// translated is how the figures of a span were translated for a person who chose another currency than the
// account's: the rate, and what the span adds up to in each currency.
type translated struct {
	rate           *rate
	shown, account model.Cents
}

// translation is nil when nothing was translated.
// field is the key of the answer that holds the total with the account's own beside it.
func translation(b view.Basis, field string) *translated {
	if b.Rate == nil {
		return nil
	}
	r := rateOf(b.Rate)
	// Only the one total of the answer has the account's own beside it, not each group or row.
	r.Said = r.fact + " The account's own total is in inAccount of " + field + "."
	return &translated{rate: r, shown: b.Shown, account: b.Account}
}

// both gives an amount in the shown currency with the account's own beside it.
func (tr *translated) both(c, account model.Cents, cur model.Currency) money {
	return both(c, cur, &account, model.CurrencyOf(tr.rate.From))
}

// translatedSaid is the sentence for a list whose amounts are translated; each purchase is at the rate of its own period.
func translatedSaid(r *rate) string {
	if r == nil {
		return ""
	}
	return " " + r.fact + " Each purchase is translated at the rate of the period it falls in."
}

type slot struct {
	Count int   `json:"count"`
	Total money `json:"total"`
}

func slotOf(s view.Slot, cur model.Currency) slot {
	return slot{Count: s.Count, Total: amount(s.Total, cur)}
}

type categoryRow struct {
	ID        int64        `json:"id"`
	Icon      string       `json:"icon"`
	Income    bool         `json:"income"`    // on the list for money in, not the spending list
	Allowance bool         `json:"allowance"` // the category a matched budget top-up takes
	Untrusted categoryName `json:"untrusted"`
	slot
}

// categoryName is typed by household members.
type categoryName struct {
	Name string `json:"name"`
}

type categories struct {
	Currency      string        `json:"currency"`
	From          model.Date    `json:"from"`
	To            model.Date    `json:"to"`
	VisibleFrom   model.Date    `json:"visibleFrom,omitempty"`
	Categories    []categoryRow `json:"categories"`
	Uncategorised slot          `json:"uncategorised"`
	// All is everything of the span, with the account's own amount beside it; only when the figures are translated.
	All  *money `json:"all,omitempty"`
	Rate *rate  `json:"rate,omitempty"`
}

func (t *tools) categories(ctx context.Context, in exploreRange) (any, string, error) {
	r, err := in.days()
	if err != nil {
		return nil, "", err
	}
	sum, err := t.view.CategorySummary(ctx, t.me, r.From, r.To)
	if err != nil {
		return nil, "", err
	}
	note, since, err := reached(sum.Basis, r)
	if err != nil {
		return nil, "", err
	}
	if sum.Currency.Code == "" {
		return noFigures("categories")
	}
	cur := sum.Currency
	out := categories{Currency: cur.Code, From: r.From, To: r.To, VisibleFrom: since, Categories: []categoryRow{},
		Uncategorised: slotOf(sum.Uncategorised.Slot, cur)}
	for _, c := range sum.Categories {
		out.Categories = append(out.Categories, categoryRow{ID: c.ID, Icon: c.Icon, Income: c.Income, Allowance: c.Allowance, Untrusted: categoryName{shortened(c.Name)}, slot: slotOf(c.Slot, cur)})
	}
	if tr := translation(sum.Basis, "all"); tr != nil {
		all := tr.both(tr.shown, tr.account, cur)
		out.Rate, out.All = tr.rate, &all
	}
	said := fmt.Sprintf("%s; %s uncategorised for %s.", plural(len(out.Categories), "category"),
		plural(out.Uncategorised.Count, "purchase"), out.Uncategorised.Total)
	return out, said + translatedSaid(out.Rate) + note + basisSaid(sum.Basis), nil
}

type findIn struct {
	exploreRange
	CategoryID    int64  `json:"category_id,omitempty" jsonschema:"only transactions showing this category, by its id from list_categories"`
	Uncategorised bool   `json:"uncategorised,omitempty" jsonschema:"only transactions with no category"`
	Merchant      string `json:"merchant,omitempty" jsonschema:"only transactions from this shop, by the bank's own name for it (as in list_merchants); case and spacing do not matter"`
	NoMerchant    bool   `json:"no_merchant,omitempty" jsonschema:"only transactions that name no shop: the place without a name in spending_breakdown"`
	Text          string `json:"text,omitempty" jsonschema:"only transactions with this text in the name, the shop, the bank's text, the note or the category name, or this amount; a number is not looked for in the shop or the bank's text, and one without decimals also finds amounts within 1 or 1% of it; case does not matter"`
	rowFilter
	Min        *string  `json:"min,omitempty" jsonschema:"only transactions of at least this amount, as a decimal string in major units of the currency the amounts are shown in, such as \"12.50\"; refunds and income are negative"`
	Max        *string  `json:"max,omitempty" jsonschema:"only transactions of at most this amount, as a decimal string in major units of the currency the amounts are shown in, such as \"12.50\"; refunds and income are negative"`
	Persons    []string `json:"persons,omitempty" jsonschema:"only transactions paid by any of these people, by the names the answers give"`
	Categories []int64  `json:"categories,omitempty" jsonschema:"only transactions in any of these categories, by their ids from list_categories"`
	Mine       bool     `json:"mine,omitempty" jsonschema:"true for only the transactions the signed-in person paid; with persons, only if that person is in it"`
	Minimum    bool     `json:"minimum,omitempty" jsonschema:"only transactions of 20 or more in the currency shown (10000 for tenge)"`
	Next       string   `json:"next,omitempty" jsonschema:"the next from the last answer, to get the following 100 of the same filters"`
}

// rowFilter narrows transactions by what sort they are and whether the figures leave them out.
type rowFilter struct {
	Kind     string `json:"kind,omitempty" jsonschema:"only transactions of this kind: plain, move, exchange, check, cancelled, declined, scheduled, other or foreign"`
	As       string `json:"as,omitempty" jsonschema:"only transactions that count as spending, refund or income"`
	Excluded *bool  `json:"excluded,omitempty" jsonschema:"true for only the transactions left out of every total, false for only those counted"`
}

func (r rowFilter) parse() (*model.Kind, model.Flow, error) {
	var kind *model.Kind
	switch k := model.Kind(r.Kind); k {
	case "":
	case "plain":
		kind = new(model.Kind)
	case model.KindMove, model.KindExchange, model.KindCheck, model.KindCancelled, model.KindDeclined, model.KindScheduled, model.KindOther, model.KindForeign:
		kind = &k
	default:
		return nil, "", badInput{"kind", "kind is plain, move, exchange, check, cancelled, declined, scheduled, other or foreign."}
	}
	switch as := model.Flow(r.As); as {
	case "", model.FlowSpending, model.FlowRefund, model.FlowIncome:
		return kind, as, nil
	}
	return nil, "", badInput{"as", "as is spending, refund or income."}
}

// match is the filter applied to a list that is already in hand.
func (r rowFilter) match(kind *model.Kind, as model.Flow, p model.Purchase) bool {
	return (kind == nil || p.Kind == *kind) && (as == "" || p.As == as) && (r.Excluded == nil || p.Excluded == *r.Excluded)
}

// found is one purchase of a search: what is needed to tell it apart and to put a category on it.
type found struct {
	ID             string     `json:"id"`
	Date           model.Date `json:"date"`
	Amount         money      `json:"amount"`
	Kind           string     `json:"kind"` // empty for a plain one
	As             string     `json:"as"`
	Excluded       bool       `json:"excluded"`
	ExcludedBy     string     `json:"excludedBy"`
	TopUp          bool       `json:"topUp"`
	CategoryID     int64      `json:"categoryId"`
	HasReceipt     bool       `json:"hasReceipt"`
	ReceiptCount   int        `json:"receiptCount"`
	CategorySource string     `json:"categorySource"` // person, claude, rule, frozen, shop or none
	Untrusted      foundNames `json:"untrusted"`
}

// foundNames are names that shops, the bank or the household wrote.
type foundNames struct {
	Name       string `json:"name"`       // the one shown: the custom name when there is one
	Merchant   string `json:"merchant"`   // the bank's own name for the shop
	CustomName string `json:"customName"` // empty when there is none
	Category   string `json:"category"`   // household members type these
	Note       string `json:"note"`       // household members type these; empty when none
}

type foundList struct {
	From        model.Date `json:"from"`
	To          model.Date `json:"to"`
	VisibleFrom model.Date `json:"visibleFrom,omitempty"`
	Total       int        `json:"total"` // all that match, not only this page
	Next        string     `json:"next,omitempty"`
	Rate        *rate      `json:"rate,omitempty"` // how the amounts were translated, when they were
	Purchases   []found    `json:"purchases"`
	// Spent is what counts as spending among every match, refunds taken off; People says how much of it each person paid.
	Spent  money        `json:"spent"`
	People []foundShare `json:"people"`
}

// foundShare is one person's part of every match; a row with no payer is in no share.
type foundShare struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Spent money  `json:"spent"`
}

func (t *tools) find(ctx context.Context, in findIn) (any, string, error) {
	r, err := in.days()
	if err != nil {
		return nil, "", err
	}
	offset, err := cursor(in.Next)
	if err != nil {
		return nil, "", err
	}
	if utf8.RuneCountInString(in.Text) > maxSearch {
		return nil, "", badInput{"text", "text is at most 100 characters."}
	}
	// A place's merchant is as long as a row gives it.
	if utf8.RuneCountInString(in.Merchant) > maxText {
		return nil, "", badInput{"merchant", "merchant is at most 300 characters."}
	}
	if in.CategoryID < 0 {
		return nil, "", badInput{"category_id", "category_id is a category's id from list_categories."}
	}
	if in.CategoryID != 0 && in.Uncategorised {
		return nil, "", badInput{"uncategorised", "uncategorised and category_id cannot both be asked for."}
	}
	if in.NoMerchant && in.Merchant != "" {
		return nil, "", badInput{"no_merchant", "no_merchant and merchant cannot both be asked for."}
	}
	f := view.Filter{From: r.From, To: r.To, CategoryID: in.CategoryID, Uncategorised: in.Uncategorised,
		Merchant: in.Merchant, Text: in.Text, Excluded: in.Excluded, Categories: in.Categories}
	var who map[int64]string
	if len(in.Persons) > 0 {
		if who, err = t.names(ctx, 1); err != nil {
			return nil, "", err
		}
	}
	for _, name := range in.Persons {
		id, ok, ambiguous := personNamed(who, name)
		if ambiguous {
			return nil, "", badInput{"persons", "persons holds a name that two people of this household share, so it cannot say which."}
		}
		if !ok {
			return nil, "", badInput{"persons", "persons holds a name that is nobody's of this household."}
		}
		f.Persons = append(f.Persons, id)
	}
	nobody := false
	if in.Mine {
		if len(f.Persons) == 0 || slices.Contains(f.Persons, t.me.ID) {
			f.Persons = []int64{t.me.ID}
		} else {
			nobody = true // persons and mine together match nothing; id 0 would match what nobody paid
		}
	}
	if f.Kind, f.As, err = in.parse(); err != nil {
		return nil, "", err
	}
	if in.Min != nil || in.Max != nil || in.Minimum {
		f.Bounds = func(shown model.Currency) (lo, hi *model.Cents, err error) {
			decimals := shown.Decimals
			if shown.Code == "" {
				decimals = 2
			}
			if lo, err = cents("min", in.Min, decimals); err != nil {
				return nil, nil, err
			}
			if hi, err = cents("max", in.Max, decimals); err != nil {
				return nil, nil, err
			}
			if in.Minimum {
				if round := view.MinShown(shown); lo == nil || *lo < round {
					lo = &round
				}
			}
			if lo != nil && hi != nil && *lo > *hi {
				return nil, nil, badInput{"max", "max is below min."}
			}
			return lo, hi, nil
		}
	}
	page, err := t.view.FindAll(ctx, t.me, f)
	if err != nil {
		return nil, "", err
	}
	if nobody {
		page.Purchases = nil
	}
	if in.NoMerchant {
		page.Purchases = slices.DeleteFunc(page.Purchases, func(p view.Found) bool { return model.MerchantKey(p.Merchant) != "" })
	}
	all := page.Purchases
	from := min(offset, len(all))
	to := min(from+model.PageSize, len(all))
	page.Purchases, page.Total, page.More = all[from:to], len(all), to < len(all)
	note, since, err := reached(page.Basis, r)
	if err != nil {
		return nil, "", err
	}
	if page.Currency.Code == "" {
		out, said, err := noFigures("purchases")
		return out, said + sharedOnly, err
	}
	out := foundList{From: r.From, To: r.To, VisibleFrom: since, Total: page.Total, Purchases: []found{}}
	if who == nil {
		if who, err = t.names(ctx, 1); err != nil {
			return nil, "", err
		}
	}
	out.Spent, out.People = foundTotals(all, page.Currency, who)
	for _, b := range page.Purchases {
		m := amount(b.Amount, page.Currency)
		if b.Paid != nil && b.Rate != nil {
			m = both(b.Amount, page.Currency, b.Paid, b.Rate.From)
		}
		if out.Rate == nil && b.Paid != nil && b.Rate != nil {
			out.Rate = rateOf(b.Rate)
		}
		out.Purchases = append(out.Purchases, found{
			ID: b.ID, Date: b.Date, Amount: m, Kind: string(b.Kind), As: string(b.As), Excluded: b.Excluded,
			ExcludedBy: string(b.ExcludedBy), TopUp: b.TopUp, CategoryID: b.CategoryID, CategorySource: string(b.Source), HasReceipt: len(b.Receipts) > 0, ReceiptCount: len(b.Receipts),
			Untrusted: foundNames{Name: shortened(b.Name), Merchant: shortened(b.Merchant), CustomName: shortened(customName(b.Purchase)),
				Category: shortened(b.Category), Note: shortened(b.Note)},
		})
	}
	said := fmt.Sprintf("%d of %s in the shared budget %s.", len(out.Purchases), plural(page.Total, "purchase"), matches(page.Total))
	if page.Total == 0 {
		said += sharedOnly
	}
	if offset > 0 {
		said = fmt.Sprintf("%d from number %d, of %s that match.", len(out.Purchases), offset+1, plural(page.Total, "purchase"))
	}
	if page.More {
		out.Next = strconv.Itoa(offset + len(out.Purchases))
		said += " More match: call again with the same filters and next " + out.Next + "."
	}
	return out, said + translatedSaid(out.Rate) + note + basisSaid(page.Basis), nil
}

// personNamed finds a person by the name the answers give, whatever the case; two people of one name are ambiguous.
func personNamed(who map[int64]string, name string) (id int64, ok, ambiguous bool) {
	for one, n := range who {
		if strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(name)) {
			if ok {
				return 0, false, true
			}
			id, ok = one, true
		}
	}
	return id, ok, false
}

// foundTotals adds up what counts as spending among every match, and each person's part of it. Everyone is
// listed, those with nothing too.
func foundTotals(all []view.Found, cur model.Currency, who map[int64]string) (money, []foundShare) {
	ids := make([]int64, 0, len(who))
	for id := range who {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	type share struct {
		count int
		spent model.Cents
	}
	shares := map[int64]*share{}
	for _, id := range ids {
		shares[id] = &share{}
	}
	var total model.Cents
	for _, f := range all {
		counted := !f.Excluded && (f.As == model.FlowSpending || f.As == model.FlowRefund)
		if counted {
			total += f.Amount
		}
		if s, ok := shares[f.By]; ok {
			s.count++
			if counted {
				s.spent += f.Amount
			}
		}
	}
	people := make([]foundShare, 0, len(ids))
	for _, id := range ids {
		people = append(people, foundShare{Name: who[id], Count: shares[id].count, Spent: amount(shares[id].spent, cur)})
	}
	return amount(total, cur), people
}

// cursor reads the next of a last answer: the number of matches already given.
func cursor(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 1_000_000 {
		return 0, badInput{"next", "next is the one from the last answer, unchanged."}
	}
	return n, nil
}

// cents reads a decimal string such as "-12.50" in major units.
func cents(field string, s *string, decimals int) (*model.Cents, error) {
	if s == nil {
		return nil, nil
	}
	bad := badInput{field, field + " is a decimal number in major units, such as \"12.50\", with at most " + plural(decimals, "decimal") + "."}
	text := strings.TrimSpace(*s)
	neg := strings.HasPrefix(text, "-")
	whole, frac, _ := strings.Cut(strings.TrimPrefix(text, "-"), ".")
	if whole == "" || len(whole) > 12 || len(frac) > decimals || strings.ContainsFunc(whole+frac, func(r rune) bool { return r < '0' || r > '9' }) {
		return nil, bad
	}
	n, err := strconv.ParseInt(whole+frac+strings.Repeat("0", decimals-len(frac)), 10, 64)
	if err != nil {
		return nil, bad
	}
	if neg {
		n = -n
	}
	c := model.Cents(n)
	return &c, nil
}

type merchantRow struct {
	Untrusted  merchantNames `json:"untrusted"`
	CategoryID int64         `json:"categoryId"` // the category its later purchases start with, 0 for none
	slot
}

type merchantNames struct {
	Merchant   string `json:"merchant"`   // the bank's own name for the shop
	CustomName string `json:"customName"` // empty when there is none
	Category   string `json:"category"`   // the name of the category its later purchases start with, which household members type
}

type merchants struct {
	Currency    string     `json:"currency"`
	VisibleFrom model.Date `json:"visibleFrom,omitempty"`
	Total       int        `json:"total"` // how many shops, not only those listed
	Next        string     `json:"next,omitempty"`
	// All is everything of the span, with the account's own amount beside it; only when the figures are translated.
	All       *money        `json:"all,omitempty"`
	Rate      *rate         `json:"rate,omitempty"`
	Merchants []merchantRow `json:"merchants"`
}

type merchantsIn struct {
	exploreRange
	Next string `json:"next,omitempty" jsonschema:"the next from the last answer, to get the following 200 shops of the same days"`
}

func (t *tools) merchants(ctx context.Context, in merchantsIn) (any, string, error) {
	r, err := in.days()
	if err != nil {
		return nil, "", err
	}
	offset, err := cursor(in.Next)
	if err != nil {
		return nil, "", err
	}
	sum, err := t.view.MerchantSummaryFrom(ctx, t.me, r.From, r.To, offset)
	if err != nil {
		return nil, "", err
	}
	note, since, err := reached(sum.Basis, r)
	if err != nil {
		return nil, "", err
	}
	if sum.Currency.Code == "" {
		return noFigures("merchants")
	}
	out := merchants{Currency: sum.Currency.Code, VisibleFrom: since, Total: sum.Total, Merchants: []merchantRow{}}
	for i, m := range sum.Merchants {
		if i == maxRows {
			out.Next = strconv.Itoa(offset + maxRows)
			break
		}
		out.Merchants = append(out.Merchants, merchantRow{
			Untrusted:  merchantNames{Merchant: shortened(m.Merchant), CustomName: shortened(m.Custom), Category: shortened(m.Category)},
			CategoryID: m.CategoryID, slot: slotOf(m.Slot, sum.Currency),
		})
	}
	if tr := translation(sum.Basis, "all"); tr != nil {
		all := tr.both(tr.shown, tr.account, sum.Currency)
		out.Rate, out.All = tr.rate, &all
	}
	said := plural(out.Total, "shop") + "."
	if out.Next != "" || offset > 0 {
		said = fmt.Sprintf("%d from number %d, of %s, biggest first.", len(out.Merchants), offset+1, plural(out.Total, "shop"))
	}
	if out.Next != "" {
		said += " More follow: call again with the same days and next " + out.Next + "."
	}
	return out, said + translatedSaid(out.Rate) + note + basisSaid(sum.Basis), nil
}

type totalsIn struct {
	exploreRange
	GroupBy     string `json:"group_by" jsonschema:"how to group: category, merchant, week, month or period (the budget's own period)"`
	CompareFrom string `json:"compare_from,omitempty" jsonschema:"the first day of a second span to compare with, YYYY-MM-DD"`
	CompareTo   string `json:"compare_to,omitempty" jsonschema:"the last day of the second span, YYYY-MM-DD"`
}

type group struct {
	Key       string     `json:"key,omitempty"` // empty for a merchant, whose key is the bank's text
	Untrusted groupLabel `json:"untrusted"`
	Count     int        `json:"count"`
	Total     money      `json:"total"`
	Other     *slot      `json:"compare,omitempty"`
	Diff      *money     `json:"difference,omitempty"` // total less the second span's
}

// groupLabel is a merchant's name from the bank or a category's from a household member; for a week or a month
// it is made by the app.
type groupLabel struct {
	Label string `json:"label"`
}

type totals struct {
	Currency    string     `json:"currency"`
	GroupBy     string     `json:"groupBy"`
	VisibleFrom model.Date `json:"visibleFrom,omitempty"`
	Groups      []group    `json:"groups"`
	Truncated   bool       `json:"truncated,omitempty"` // category or merchant groups past the biggest 200 are left out
	AllGroups   int        `json:"allGroups"`
	Cut         string     `json:"cut,omitempty"` // "older" when the oldest groups of time were left out
	Rate        *rate      `json:"rate,omitempty"`
	slot
	Other *slot  `json:"compare,omitempty"`
	Diff  *money `json:"difference,omitempty"`
}

func (t *tools) totals(ctx context.Context, in totalsIn) (any, string, error) {
	by := view.Grouping(in.GroupBy)
	switch by {
	case view.ByCategory, view.ByMerchant, view.ByWeek, view.ByMonth, view.ByPeriod:
	default:
		return nil, "", badInput{"group_by", "group_by is category, merchant, week, month or period."}
	}
	r, err := in.days()
	if err != nil {
		return nil, "", err
	}
	var other *view.Range
	if in.CompareFrom != "" || in.CompareTo != "" {
		o, err := compareRange(in.CompareFrom, in.CompareTo)
		if err != nil {
			return nil, "", err
		}
		other = &o
	}
	sum, err := t.view.Totals(ctx, t.me, by, r, other)
	if err != nil {
		return nil, "", err
	}
	note, since, err := reached(sum.Basis, r)
	if err != nil {
		return nil, "", err
	}
	if other != nil {
		onote, osince, err := reached(sum.Basis, *other)
		if err != nil {
			return nil, "", err
		}
		if note == "" {
			note, since = onote, osince
		}
	}
	if sum.Currency.Code == "" {
		return noFigures("groups")
	}
	cur := sum.Currency
	diff := func(c model.Cents) *money {
		if other == nil {
			return nil
		}
		m := amount(c, cur)
		return &m
	}
	second := func(s *view.Slot) *slot {
		if s == nil {
			return nil
		}
		o := slotOf(*s, cur)
		return &o
	}
	out := totals{Currency: cur.Code, GroupBy: in.GroupBy, VisibleFrom: since, Groups: []group{},
		slot: slotOf(sum.Slot, cur), Other: second(sum.Other), Diff: diff(sum.Diff)}
	out.AllGroups, out.Cut = sum.AllGroups, sum.Cut
	for i, g := range sum.Groups {
		if i == maxRows && sum.Cut == "" {
			out.Truncated = true
			break
		}
		key := g.Key
		if by == view.ByMerchant {
			key = ""
		}
		out.Groups = append(out.Groups, group{Key: key, Untrusted: groupLabel{shortened(g.Label)}, Count: g.Count,
			Total: amount(g.Total, cur), Other: second(g.Other), Diff: diff(g.Diff)})
	}
	if tr := translation(sum.Basis, "total"); tr != nil {
		out.Rate = tr.rate
		out.Total = tr.both(sum.Total, tr.account, cur)
	}
	said := fmt.Sprintf("%s, %s in all, in %s.", plural(out.Count, "purchase"), out.Total, plural(sum.AllGroups, "group"))
	if out.Other != nil {
		said += fmt.Sprintf(" The second span has %s, %s in all; the difference is %s.", plural(out.Other.Count, "purchase"), out.Other.Total, out.Diff)
	}
	if out.Other != nil && out.Rate != nil {
		said += " The account's own total in inAccount covers the first span only."
	}
	if out.Truncated {
		said += fmt.Sprintf(" The biggest %d groups are listed; the totals are of all of them.", maxRows)
	}
	if out.Cut != "" {
		said += fmt.Sprintf(" Left out, the oldest: %s. Listed, the newest: %s. The totals are of all of them.", plural(sum.AllGroups-len(out.Groups), "group"), plural(len(out.Groups), "group"))
	}
	return out, said + translatedSaid(out.Rate) + note + basisSaid(sum.Basis), nil
}

func compareRange(from, to string) (view.Range, error) {
	f, err := optionalDate("compare_from", from)
	if err != nil {
		return view.Range{}, err
	}
	t, err := optionalDate("compare_to", to)
	if err != nil {
		return view.Range{}, err
	}
	if f != "" && t != "" && t < f {
		return view.Range{}, badInput{"compare_to", "compare_to comes before compare_from."}
	}
	return view.Range{From: f, To: t}, nil
}

func matches(n int) string {
	if n == 1 {
		return "matches"
	}
	return "match"
}

type periodGroup struct {
	First model.Date `json:"first"`
	Label string     `json:"label"`
	slot
}

type incomeAnswer struct {
	Currency      string        `json:"currency"`
	From          model.Date    `json:"from"`
	To            model.Date    `json:"to"`
	VisibleFrom   model.Date    `json:"visibleFrom,omitempty"`
	Categories    []categoryRow `json:"categories"` // the income categories
	Uncategorised slot          `json:"uncategorised"`
	Periods       []periodGroup `json:"periods"` // oldest first
	slot
	// All is the total with the account's own beside it; only when the figures are translated.
	All  *money `json:"all,omitempty"`
	Rate *rate  `json:"rate,omitempty"`
}

func (t *tools) income(ctx context.Context, in exploreRange) (any, string, error) {
	r, err := in.days()
	if err != nil {
		return nil, "", err
	}
	sum, err := t.view.IncomeTotals(ctx, t.me, r.From, r.To)
	if err != nil {
		return nil, "", err
	}
	note, since, err := reached(sum.Basis, r)
	if err != nil {
		return nil, "", err
	}
	if sum.Currency.Code == "" {
		return noFigures("categories")
	}
	cur := sum.Currency
	out := incomeAnswer{Currency: cur.Code, From: r.From, To: r.To, VisibleFrom: since, Categories: []categoryRow{}, Periods: []periodGroup{},
		Uncategorised: slotOf(sum.Uncategorised.Slot, cur), slot: slotOf(sum.Slot, cur)}
	for _, c := range sum.Categories {
		out.Categories = append(out.Categories, categoryRow{ID: c.ID, Icon: c.Icon, Income: c.Income, Allowance: c.Allowance,
			Untrusted: categoryName{shortened(c.Name)}, slot: slotOf(c.Slot, cur)})
	}
	for _, g := range sum.Periods {
		out.Periods = append(out.Periods, periodGroup{First: model.Date(g.Key), Label: g.Label, slot: slotOf(g.Slot, cur)})
	}
	if tr := translation(sum.Basis, "all"); tr != nil {
		all := tr.both(tr.shown, tr.account, cur)
		out.Rate, out.All = tr.rate, &all
	}
	said := fmt.Sprintf("%s came in, %s in all, in %s and %s.", plural(out.Count, "transaction"), out.Total,
		plural(len(out.Categories), "income category"), plural(len(out.Periods), "period"))
	return out, said + translatedSaid(out.Rate) + note + basisSaid(sum.Basis), nil
}
