package mcp

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/view"
)

// maxRows keeps a list of merchants or groups within what a model reads well; the totals stay whole.
const maxRows = 200

// maxSearch is far longer than any shop's name.
const maxSearch = 100

func (t *tools) explore(s *sdk.Server) {
	read(s, "list_categories", "The categories, each with its id, name, icon, how many purchases it holds between two days and what they add up to, and the same for the purchases with no category. Use it to find a category's id, or to see where the money went by category.", t.categories)
	read(s, "find_purchases", "Purchases that match all of the filters given, newest first, 100 at a time with the number of all that match. Each has its id, day, amount, the name shown, the bank's own name for the shop, the household's custom name if any, its category and where that came from (own: chosen for this purchase; merchant: the shop's default; bank: the bank's own code; none). Use uncategorised to find what still needs a category: it leaves out purchases that get one from their shop. When next is given, more match: call again with the same filters and that next.", t.find)
	read(s, "list_merchants", "The shops purchases were made at between two days, by the bank's own name for them: the household's custom name if any, the default category if any, how many purchases and what they add up to. Biggest first.", t.merchants)
	read(s, "spending_totals", "What was spent between two days, added up by group_by: category, merchant, week, month or the budget's own period. With compare_from and compare_to, each group also has the same figures for that second span and the difference (from minus compare), to answer 'more or less than last month'.", t.totals)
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

type slot struct {
	Count int   `json:"count"`
	Total money `json:"total"`
}

func slotOf(s view.Slot, cur model.Currency) slot {
	return slot{Count: s.Count, Total: amount(s.Total, cur)}
}

type categoryRow struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
	slot
}

type categories struct {
	Currency      string        `json:"currency"`
	From          model.Date    `json:"from"`
	To            model.Date    `json:"to"`
	VisibleFrom   model.Date    `json:"visibleFrom,omitempty"`
	Categories    []categoryRow `json:"categories"`
	Uncategorised slot          `json:"uncategorised"`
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
	cur := sum.Currency
	out := categories{Currency: cur.Code, From: r.From, To: r.To, VisibleFrom: since, Categories: []categoryRow{},
		Uncategorised: slotOf(sum.Uncategorised.Slot, cur)}
	for _, c := range sum.Categories {
		out.Categories = append(out.Categories, categoryRow{ID: c.ID, Name: c.Name, Icon: c.Icon, slot: slotOf(c.Slot, cur)})
	}
	said := fmt.Sprintf("%s; %s uncategorised for %s.", plural(len(out.Categories), "category"),
		plural(out.Uncategorised.Count, "purchase"), out.Uncategorised.Total)
	return out, said + note + basisSaid(sum.Basis), nil
}

type findIn struct {
	exploreRange
	CategoryID    int64   `json:"category_id,omitempty" jsonschema:"only purchases showing this category, by its id from list_categories"`
	Uncategorised bool    `json:"uncategorised,omitempty" jsonschema:"only purchases with no category: none of their own, none from their shop, none from the bank"`
	Merchant      string  `json:"merchant,omitempty" jsonschema:"only purchases from this shop, by the bank's own name for it (as in list_merchants); case and spacing do not matter"`
	Text          string  `json:"text,omitempty" jsonschema:"only purchases with this text in the name, the shop or the bank's text; case does not matter"`
	Min           *string `json:"min,omitempty" jsonschema:"only purchases of at least this amount, as a decimal string in major units of the currency the amounts are shown in, such as \"12.50\"; money back is negative"`
	Max           *string `json:"max,omitempty" jsonschema:"only purchases of at most this amount, as a decimal string in major units of the currency the amounts are shown in, such as \"12.50\"; money back is negative"`
	Next          string  `json:"next,omitempty" jsonschema:"the next from the last answer, to get the following 100 of the same filters"`
}

// found is one purchase of a search: what is needed to tell it apart and to put a category on it.
type found struct {
	ID             string     `json:"id"`
	Date           model.Date `json:"date"`
	Amount         money      `json:"amount"`
	Category       string     `json:"category"`
	CategoryID     int64      `json:"categoryId"`
	CategorySource string     `json:"categorySource"` // own, merchant, bank or none
	Untrusted      foundNames `json:"untrusted"`
}

// foundNames are names that shops, the bank or the household wrote.
type foundNames struct {
	Name       string `json:"name"`       // the one shown: the custom name when there is one
	Merchant   string `json:"merchant"`   // the bank's own name for the shop
	CustomName string `json:"customName"` // empty when there is none
}

type foundList struct {
	From        model.Date `json:"from"`
	To          model.Date `json:"to"`
	VisibleFrom model.Date `json:"visibleFrom,omitempty"`
	Total       int        `json:"total"` // all that match, not only this page
	Next        string     `json:"next,omitempty"`
	Purchases   []found    `json:"purchases"`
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
	if len(in.Text) > maxSearch {
		return nil, "", badInput{"text", "text is at most 100 characters."}
	}
	if len(in.Merchant) > maxSearch {
		return nil, "", badInput{"merchant", "merchant is at most 100 characters."}
	}
	if in.CategoryID < 0 {
		return nil, "", badInput{"category_id", "category_id is a category's id from list_categories."}
	}
	if in.CategoryID != 0 && in.Uncategorised {
		return nil, "", badInput{"uncategorised", "uncategorised and category_id cannot both be asked for."}
	}
	f := view.Filter{From: r.From, To: r.To, CategoryID: in.CategoryID, Uncategorised: in.Uncategorised,
		Merchant: in.Merchant, Text: in.Text}
	if in.Min != nil || in.Max != nil {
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
			if lo != nil && hi != nil && *lo > *hi {
				return nil, nil, badInput{"max", "max is below min."}
			}
			return lo, hi, nil
		}
	}
	page, err := t.view.Find(ctx, t.me, f, offset)
	if err != nil {
		return nil, "", err
	}
	note, since, err := reached(page.Basis, r)
	if err != nil {
		return nil, "", err
	}
	out := foundList{From: r.From, To: r.To, VisibleFrom: since, Total: page.Total, Purchases: []found{}}
	for _, b := range page.Purchases {
		m := amount(b.Amount, page.Currency)
		if b.Paid != nil && b.Rate != nil {
			m = both(b.Amount, page.Currency, b.Paid, b.Rate.From)
		}
		out.Purchases = append(out.Purchases, found{
			ID: b.ID, Date: b.Date, Amount: m, Category: shortened(b.Category), CategoryID: b.CategoryID, CategorySource: string(b.Source),
			Untrusted: foundNames{Name: shortened(b.Name), Merchant: shortened(b.Merchant), CustomName: shortened(customName(b.Purchase))},
		})
	}
	said := fmt.Sprintf("%d of %s match.", len(out.Purchases), plural(page.Total, "purchase"))
	if offset > 0 {
		said = fmt.Sprintf("%d from number %d, of %s that match.", len(out.Purchases), offset+1, plural(page.Total, "purchase"))
	}
	if page.More {
		out.Next = strconv.Itoa(offset + len(out.Purchases))
		said += " More match: call again with the same filters and next " + out.Next + "."
	}
	return out, said + note + basisSaid(page.Basis), nil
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
	CategoryID int64         `json:"categoryId"` // the shop's default category, 0 for none
	Category   string        `json:"category"`
	slot
}

type merchantNames struct {
	Merchant   string `json:"merchant"`   // the bank's own name for the shop
	CustomName string `json:"customName"` // empty when there is none
}

type merchants struct {
	Currency    string        `json:"currency"`
	VisibleFrom model.Date    `json:"visibleFrom,omitempty"`
	Total       int           `json:"total"` // how many shops, not only those listed
	Merchants   []merchantRow `json:"merchants"`
}

func (t *tools) merchants(ctx context.Context, in exploreRange) (any, string, error) {
	r, err := in.days()
	if err != nil {
		return nil, "", err
	}
	sum, err := t.view.MerchantSummary(ctx, t.me, r.From, r.To)
	if err != nil {
		return nil, "", err
	}
	note, since, err := reached(sum.Basis, r)
	if err != nil {
		return nil, "", err
	}
	out := merchants{Currency: sum.Currency.Code, VisibleFrom: since, Total: len(sum.Merchants), Merchants: []merchantRow{}}
	for i, m := range sum.Merchants {
		if i == maxRows {
			break
		}
		out.Merchants = append(out.Merchants, merchantRow{
			Untrusted:  merchantNames{Merchant: shortened(m.Merchant), CustomName: shortened(m.Custom)},
			CategoryID: m.CategoryID, Category: m.Category, slot: slotOf(m.Slot, sum.Currency),
		})
	}
	said := plural(out.Total, "shop") + "."
	if out.Total > len(out.Merchants) {
		said = fmt.Sprintf("The biggest %d of %s.", len(out.Merchants), plural(out.Total, "shop"))
	}
	return out, said + note + basisSaid(sum.Basis), nil
}

type totalsIn struct {
	exploreRange
	GroupBy     string `json:"group_by" jsonschema:"how to group: category, merchant, week, month or period (the budget's own period)"`
	CompareFrom string `json:"compare_from,omitempty" jsonschema:"the first day of a second span to compare with, YYYY-MM-DD"`
	CompareTo   string `json:"compare_to,omitempty" jsonschema:"the last day of the second span, YYYY-MM-DD"`
}

type group struct {
	Key   string `json:"key"`
	Label string `json:"label"` // for a merchant, the bank's own name: text from the bank
	Count int    `json:"count"`
	Total money  `json:"total"`
	Other *slot  `json:"compare,omitempty"`
	Diff  *money `json:"difference,omitempty"` // total less the second span's
}

type totals struct {
	Currency    string     `json:"currency"`
	GroupBy     string     `json:"groupBy"`
	VisibleFrom model.Date `json:"visibleFrom,omitempty"`
	Groups      []group    `json:"groups"`
	Truncated   bool       `json:"truncated,omitempty"`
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
	if other != nil {
		onote, osince, err := reached(sum.Basis, *other)
		if err != nil {
			return nil, "", err
		}
		if note == "" {
			note, since = onote, osince
		}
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
	for i, g := range sum.Groups {
		if i == maxRows {
			out.Truncated = true
			break
		}
		out.Groups = append(out.Groups, group{Key: g.Key, Label: shortened(g.Label), Count: g.Count,
			Total: amount(g.Total, cur), Other: second(g.Other), Diff: diff(g.Diff)})
	}
	said := fmt.Sprintf("%s, %s in all, in %s.", plural(out.Count, "purchase"), out.Total, plural(len(sum.Groups), "group"))
	if out.Other != nil {
		said += fmt.Sprintf(" The second span has %s, %s in all; the difference is %s.", plural(out.Other.Count, "purchase"), out.Other.Total, out.Diff)
	}
	if out.Truncated {
		said += fmt.Sprintf(" The biggest %d groups are listed; the totals are of all of them.", maxRows)
	}
	return out, said + note + basisSaid(sum.Basis), nil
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
