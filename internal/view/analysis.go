package view

import (
	"cmp"
	"context"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// PageSize is how many purchases one page of Found holds.
const PageSize = 100

// Basis says in what currency a figure is and how far back the person may see. NoRate is set only when the
// person chose another currency and a rate was missing: every figure then stays in the account's, and Why says so.
type Basis struct {
	Currency  model.Currency  `json:"currency"`
	Since     model.Date      `json:"since"`
	TrackFrom model.Date      `json:"trackFrom"`
	NoRate    *model.RateLine `json:"noRate"`
	// Rate is the rate the first range's figures were translated at, with Shown and Account the sums of that
	// range's purchases in the shown currency and in the account's. All are empty when nothing was translated.
	Rate    *model.RateLine `json:"-"`
	Shown   model.Cents     `json:"-"`
	Account model.Cents     `json:"-"`
}

// Slot is a count and the sum of what they cost.
type Slot struct {
	Count int         `json:"count"`
	Total model.Cents `json:"total"`
}

func (s *Slot) add(p model.Purchase) {
	s.Count++
	s.Total += p.Amount
}

// CategoryRow is one category's slot; the uncategorised row has ID 0 and no name.
type CategoryRow struct {
	model.Category
	Slot
}

type CategorySummary struct {
	Basis
	Categories    []CategoryRow `json:"categories"`
	Uncategorised CategoryRow   `json:"uncategorised"`
}

// Source says who set a purchase's category: a person, Claude, a rule, a pin for the merchant (frozen), the
// category remembered for its shop, or nobody.
type Source string

const (
	SourcePerson Source = "person"
	SourceClaude Source = "claude"
	SourceRule   Source = "rule"
	SourceFrozen Source = "frozen"
	SourceShop   Source = "shop"
	SourceNone   Source = "none"
)

// Found is a purchase with where its category came from.
type Found struct {
	model.Purchase
	Source Source `json:"source"`
}

// Filter narrows purchases; each part that is set must hold. CategoryID 0 asks for no category in particular.
type Filter struct {
	From, To      model.Date
	CategoryID    int64
	Kind          *model.Kind  // only rows of this kind; the plain kind is the empty one
	As            model.Flow   // only rows that count as this; empty for any
	Excluded      *bool        // only rows left out of the figures (true) or counted in them (false)
	Uncategorised bool         // no category of its own, from the merchant or from the bank's code
	Merchant      string       // the bank's name for it, or the household's custom one; matched as MerchantKey does
	Text          string       // in the name, merchant, bank's text, note or category, whatever the case; or an amount, as shown or as charged
	Persons       []int64      // only rows paid by any of these; empty for anyone
	Categories    []int64      // only rows in any of these categories; empty for any
	Min, Max      *model.Cents // on the amount as shown
	// Bounds, when set, gives Min and Max once the currency the list is shown in is known, which is the
	// account's when any period of the range has no rate. Its error is Find's.
	Bounds func(shown model.Currency) (min, max *model.Cents, err error)

	// shownDecimals and ownDecimals are set by find: the digits after the point of the amounts as shown and as charged.
	shownDecimals, ownDecimals int
}

type PurchasePage struct {
	Basis
	Purchases []Found `json:"purchases"`
	Total     int     `json:"total"` // all that match, not only this page
	More      bool    `json:"more"`
}

// MerchantRow is one merchant, by the bank's name, with the person's rules for it.
type MerchantRow struct {
	Merchant   string `json:"merchant"`
	Key        string `json:"key"`
	Custom     string `json:"custom"`
	CategoryID int64  `json:"categoryId"` // the category remembered for it; 0 for none
	Category   string `json:"category"`
	Slot
}

type MerchantSummary struct {
	Basis
	Merchants []MerchantRow `json:"merchants"`
	Total     int           `json:"total"` // all merchants, not only those after the offset
}

// Grouping is how Totals sorts purchases into groups.
type Grouping string

const (
	ByCategory Grouping = "category"
	ByMerchant Grouping = "merchant"
	ByWeek     Grouping = "week"
	ByMonth    Grouping = "month"
	ByPeriod   Grouping = "period"
)

// Range is a span of days, both ends included; an empty end is open.
type Range struct{ From, To model.Date }

func (r Range) has(d model.Date) bool { return d >= r.From && (r.To == "" || d <= r.To) }

// Group is one group's slot, with the second range's beside it when one was asked for.
type Group struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Slot
	Other *Slot       `json:"other"`
	Diff  model.Cents `json:"diff"` // Slot.Total less Other.Total
}

// MaxTimeGroups is how many groups of time Totals keeps: the newest.
const MaxTimeGroups = 200

type Totals struct {
	Basis
	Groups []Group `json:"groups"`
	// AllGroups is how many groups there were; Cut is "older" when groups of time past MaxTimeGroups were left
	// off the old end, and empty when none were. The sums are of all of them.
	AllGroups int    `json:"allGroups"`
	Cut       string `json:"cut"`
	Slot
	Other *Slot       `json:"other"`
	Diff  model.Cents `json:"diff"`
}

// scan gives the rows of the days wanted, those keep lets through, as the page's list does: only what the person may see, each as
// the view shows it. The list is translated whole, so that all of it is in one currency whatever is asked of it
// afterwards.
func (v *View) scan(ctx context.Context, p model.Person, wanted func(model.Date) bool, keep func(model.Spending) bool) (*sight, model.PurchaseList, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return nil, model.PurchaseList{}, err
	}
	list := model.PurchaseList{Currency: s.money.rules.Currency(), Purchases: []model.Purchase{}}
	for _, b := range s.money.spending() {
		if wanted(b.Day()) && keep(b) {
			list.Purchases = append(list.Purchases, s.purchase(b))
		}
	}
	return s, list, s.translate(ctx, &list)
}

// basis says what the list is in. With nothing in it there is no purchase to carry the reason a rate is
// missing, so it is asked for again.
func (s *sight) basis(ctx context.Context, list model.PurchaseList, mine func(model.Date) bool) (Basis, error) {
	b := Basis{Currency: list.Currency, Since: s.money.from(), TrackFrom: s.ledger.Installation.TrackFrom}
	if len(list.Purchases) > 0 && list.Purchases[0].Rate != nil {
		if list.Purchases[0].Rate.Why != "" {
			b.NoRate = list.Purchases[0].Rate
		} else {
			var shown []model.Purchase
			for _, p := range list.Purchases {
				if !mine(p.Date) {
					continue
				}
				if b.Rate == nil {
					b.Rate = p.Rate
				}
				shown = append(shown, p)
				if p.Paid != nil {
					b.Account += *p.Paid
				}
			}
			b.Shown = s.once(shown)
			// With none in the first range, a comparison's purchases still say what the figures were translated at.
			if b.Rate == nil {
				b.Rate = list.Purchases[0].Rate
			}
		}
	}
	if _, ok := s.wanted(); ok && len(list.Purchases) == 0 && list.Currency == s.money.rules.Currency() {
		c, err := s.conversion(ctx, s.money.rules.Today())
		if err != nil {
			return Basis{}, err
		}
		if !c.active() {
			b.NoRate = c.line
		}
	}
	return b, nil
}

// inSpending keeps what the spending figures add up: spending and refunds that is not left out.
func inSpending(b model.Spending) bool {
	return !b.Excluded && (b.As == model.FlowSpending || b.As == model.FlowRefund)
}

// inIncome keeps the money in that is not left out.
func inIncome(b model.Spending) bool { return !b.Excluded && b.As == model.FlowIncome }

func every(model.Spending) bool { return true }

func inRange(from, to model.Date) func(model.Date) bool { return Range{from, to}.has }

// CategorySummary counts and adds up the purchases of the days, by the category each shows.
func (v *View) CategorySummary(ctx context.Context, p model.Person, from, to model.Date) (CategorySummary, error) {
	s, list, err := v.scan(ctx, p, inRange(from, to), inSpending)
	if err != nil {
		return CategorySummary{}, err
	}
	basis, err := s.basis(ctx, list, inRange(from, to))
	if err != nil {
		return CategorySummary{}, err
	}
	out := CategorySummary{Basis: basis, Categories: []CategoryRow{}}
	at := map[int64]int{}
	for _, c := range s.categoryList() {
		at[c.ID] = len(out.Categories)
		out.Categories = append(out.Categories, CategoryRow{Category: c})
	}
	of := map[*Slot][]model.Purchase{}
	for _, pu := range list.Purchases {
		slot := &out.Uncategorised.Slot
		if i, ok := at[pu.CategoryID]; ok && pu.CategoryID != 0 {
			slot = &out.Categories[i].Slot
		}
		slot.add(pu)
		of[slot] = append(of[slot], pu)
	}
	s.addUpSlots(s.once(list.Purchases), byName(&out.Uncategorised, out.Categories), of)
	return out, nil
}

// byName gives the slots of the categories in the order of their names, the one equal rows are settled in.
func byName(uncategorised *CategoryRow, categories []CategoryRow) []*Slot {
	rows := []*CategoryRow{uncategorised}
	for i := range categories {
		rows = append(rows, &categories[i])
	}
	name := func(r *CategoryRow) string { return cmp.Or(r.Name, "Uncategorised") }
	slices.SortFunc(rows, func(a, b *CategoryRow) int { return cmp.Or(cmp.Compare(name(a), name(b)), cmp.Compare(a.ID, b.ID)) })
	slots := make([]*Slot, len(rows))
	for i, r := range rows {
		slots[i] = &r.Slot
	}
	return slots
}

// SourceOf says who set a purchase's category, as the page does.
func SourceOf(p model.Purchase) Source { return Source(p.CategorySet) }

func (f Filter) matches(p model.Purchase) bool {
	text := strings.ToLower(f.Text)
	switch {
	case f.Kind != nil && p.Kind != *f.Kind,
		f.As != "" && p.As != f.As,
		f.Excluded != nil && p.Excluded != *f.Excluded,
		f.CategoryID != 0 && p.CategoryID != f.CategoryID,
		f.Uncategorised && p.CategoryID != 0,
		len(f.Persons) > 0 && !slices.Contains(f.Persons, p.By),
		len(f.Categories) > 0 && !slices.Contains(f.Categories, p.CategoryID),
		f.Merchant != "" && model.MerchantKey(p.Merchant) != model.MerchantKey(f.Merchant),
		f.Min != nil && p.Amount < *f.Min,
		f.Max != nil && p.Amount > *f.Max:
		return false
	}
	if text == "" {
		return true
	}
	fields := []string{p.Name, p.Merchant, p.BankText, p.Note, p.Category}
	// A number is looked for only in what a row shows: the bank's own text is full of references.
	if _, ok := typedAmount(f.Text); ok {
		fields = []string{cmp.Or(p.Name, p.Merchant), p.Note, p.Category}
	}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), text) {
			return true
		}
	}
	return f.amountIs(p)
}

// typedAmount reads what a person typed as a number, ignoring a currency sign and either decimal mark.
func typedAmount(text string) (*big.Rat, bool) {
	want, _, ok := readAmount(text, false)
	return want, ok
}

// readAmount is typedAmount, except that with decimal a single mark is always the decimal one, as in a currency
// of three decimals, where "12.345" may be twelve and a third of a unit. whole says that no decimals were typed.
func readAmount(text string, decimal bool) (want *big.Rat, whole, ok bool) {
	text = strings.Map(func(r rune) rune {
		if strings.ContainsRune("€$£₸ \u00a0", r) {
			return -1
		}
		return r
	}, text)
	text = strings.TrimPrefix(text, "-")
	if decimal && strings.Count(text, ".")+strings.Count(text, ",") == 1 {
		text = strings.Replace(text, ",", ".", 1)
	} else {
		text = withoutThousands(text)
	}
	if !amountText.MatchString(text) {
		return nil, false, false
	}
	want, ok = new(big.Rat).SetString(text)
	return want, !strings.Contains(text, "."), ok
}

// withoutThousands turns typed text into one with a dot for the decimal mark. With both marks, the last is the
// decimal one; a mark that repeats, or that has exactly three digits after it and no leading zero, groups thousands.
func withoutThousands(text string) string {
	last := strings.LastIndexAny(text, ".,")
	if last < 0 {
		return text
	}
	mark := text[last : last+1]
	other := map[string]string{".": ",", ",": "."}[mark]
	if strings.Contains(text, other) {
		return strings.ReplaceAll(strings.ReplaceAll(text, other, ""), mark, ".")
	}
	groups := strings.Count(text, mark) > 1 ||
		len(text)-last-1 == 3 && !strings.HasPrefix(text, "0")
	if groups {
		return strings.ReplaceAll(text, mark, "")
	}
	return strings.Replace(text, mark, ".", 1)
}

var amountText = regexp.MustCompile(`^\d+(\.\d+)?$`)

// amountIs says whether the typed text is the purchase's amount as shown or as the account was charged. A number
// typed with no decimals need only be near: within one unit or 1% of it, whichever is more.
func (f Filter) amountIs(p model.Purchase) bool {
	found, _ := f.amount(p)
	return found
}

// amount is amountIs, with whether a number typed with no decimals is the amount itself and not only near it: a
// search lists those first.
func (f Filter) amount(p model.Purchase) (found, exact bool) {
	is := func(a model.Cents, decimals int) {
		if a < 0 {
			a = -a
		}
		have := new(big.Rat).SetFrac(big.NewInt(int64(a)), pow10(decimals))
		var wants []*big.Rat
		near := true
		for _, decimal := range []bool{false, decimals == 3} {
			if want, whole, ok := readAmount(f.Text, decimal); ok {
				wants = append(wants, want)
				// Where one mark may be the decimal one, decimals may have been typed.
				near = near && whole
			}
		}
		for _, want := range wants {
			within := new(big.Rat)
			if near {
				within.Quo(want, big.NewRat(100, 1))
				if one := big.NewRat(1, 1); within.Cmp(one) < 0 {
					within = one
				}
			}
			off := new(big.Rat).Sub(have, want)
			if off.Abs(off).Cmp(within) <= 0 {
				found = true
				exact = exact || near && off.Sign() == 0
			}
		}
	}
	is(p.Amount, f.shownDecimals)
	if p.Paid != nil {
		is(*p.Paid, f.ownDecimals)
	}
	return found, exact
}

// Find gives the purchases that match the filter, newest first, PageSize of them from offset on. Where a whole
// number is searched for, those of exactly that amount come before the rest.
func (v *View) Find(ctx context.Context, p model.Person, f Filter, offset int) (PurchasePage, error) {
	return v.find(ctx, p, f, max(offset, 0), PageSize)
}

// FindAll gives every purchase that matches the filter, in Find's order, from one scan of the ledger.
func (v *View) FindAll(ctx context.Context, p model.Person, f Filter) (PurchasePage, error) {
	return v.find(ctx, p, f, 0, -1)
}

func (v *View) find(ctx context.Context, p model.Person, f Filter, offset, limit int) (PurchasePage, error) {
	s, list, err := v.scan(ctx, p, inRange(f.From, f.To), every)
	if err != nil {
		return PurchasePage{}, err
	}
	basis, err := s.basis(ctx, list, inRange(f.From, f.To))
	if err != nil {
		return PurchasePage{}, err
	}
	out := PurchasePage{Basis: basis, Purchases: []Found{}}
	f.shownDecimals, f.ownDecimals = list.Currency.Decimals, s.money.rules.Currency().Decimals
	if f.Merchant != "" {
		key, seen, err := s.merchantKey(f.Merchant)
		if err != nil {
			return PurchasePage{}, err
		}
		if seen {
			f.Merchant = key
		}
	}
	if f.Bounds != nil {
		if f.Min, f.Max, err = f.Bounds(list.Currency); err != nil {
			return PurchasePage{}, err
		}
	}
	var exact, rest []model.Purchase
	for _, pu := range list.Purchases {
		if !f.matches(pu) {
			continue
		}
		if _, is := f.amount(pu); is {
			exact = append(exact, pu)
		} else {
			rest = append(rest, pu)
		}
	}
	matched := append(exact, rest...)
	out.Total = len(matched)
	for _, pu := range matched[min(offset, out.Total):] {
		if limit >= 0 && len(out.Purchases) == limit {
			break
		}
		out.Purchases = append(out.Purchases, Found{Purchase: pu, Source: SourceOf(pu)})
	}
	out.More = offset+len(out.Purchases) < out.Total
	return out, nil
}

// Lookup is one id asked of PurchasesByID: Found is nil when the person cannot have it, whether it is older
// than their look-back or does not exist.
type Lookup struct {
	ID    string `json:"id"`
	Found *Found `json:"found"`
}

// PurchasesByID gives each id's purchase as the person sees it, in the order asked, from one load of the ledger.
func (v *View) PurchasesByID(ctx context.Context, p model.Person, ids []string) ([]Lookup, error) {
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	list, err := v.list(ctx, p, func(b model.Spending) bool { return want[b.ID()] })
	if err != nil {
		return nil, err
	}
	seen := map[string]model.Purchase{}
	for _, pu := range list.Purchases {
		seen[pu.ID] = pu
	}
	out := make([]Lookup, 0, len(ids))
	for _, id := range ids {
		l := Lookup{ID: id}
		if pu, ok := seen[id]; ok {
			l.Found = &Found{Purchase: pu, Source: SourceOf(pu)}
		}
		out = append(out, l)
	}
	return out, nil
}

// MerchantSummary counts and adds up the purchases of the days by the bank's name for where they were made.
func (v *View) MerchantSummary(ctx context.Context, p model.Person, from, to model.Date) (MerchantSummary, error) {
	return v.MerchantSummaryFrom(ctx, p, from, to, 0)
}

// MerchantSummaryFrom is MerchantSummary without its first offset merchants, biggest first, so that every
// merchant can be paged; Total is all of them.
func (v *View) MerchantSummaryFrom(ctx context.Context, p model.Person, from, to model.Date, offset int) (MerchantSummary, error) {
	s, list, err := v.scan(ctx, p, inRange(from, to), inSpending)
	if err != nil {
		return MerchantSummary{}, err
	}
	basis, err := s.basis(ctx, list, inRange(from, to))
	if err != nil {
		return MerchantSummary{}, err
	}
	out := MerchantSummary{Basis: basis, Merchants: []MerchantRow{}}
	at, of := map[string]int{}, map[string][]model.Purchase{}
	for _, pu := range list.Purchases {
		key := model.MerchantKey(pu.Merchant)
		i, ok := at[key]
		if !ok {
			i = len(out.Merchants)
			at[key] = i
			remembered, _ := s.categoryOf(model.Spending{As: model.FlowSpending}, s.merchants[key])
			row := MerchantRow{Merchant: pu.Merchant, Key: key, Custom: s.merchants[key].Custom, Category: remembered}
			if remembered != "" {
				row.CategoryID = s.merchants[key].CategoryID
			}
			out.Merchants = append(out.Merchants, row)
		}
		out.Merchants[i].add(pu)
		of[key] = append(of[key], pu)
	}
	// The order equal rows are settled in: by the name the lists show, then by key.
	slices.SortFunc(out.Merchants, func(a, b MerchantRow) int {
		return cmp.Or(cmp.Compare(cmp.Or(a.Custom, a.Merchant), cmp.Or(b.Custom, b.Merchant)), cmp.Compare(a.Key, b.Key))
	})
	rows, bought := make([]*Slot, len(out.Merchants)), map[*Slot][]model.Purchase{}
	for i := range out.Merchants {
		rows[i] = &out.Merchants[i].Slot
		bought[rows[i]] = of[out.Merchants[i].Key]
	}
	s.addUpSlots(s.once(list.Purchases), rows, bought)
	slices.SortStableFunc(out.Merchants, func(a, b MerchantRow) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Key, b.Key))
	})
	out.Total = len(out.Merchants)
	out.Merchants = out.Merchants[min(max(offset, 0), out.Total):]
	return out, nil
}

// ResolveMerchant gives the key of the merchant that name means among the purchases the person may see, and
// whether there is one, so that a rule for a merchant they have never seen can be refused. The name is the
// bank's or the household's custom one, whatever the case; where both could mean a merchant the bank's wins,
// and a custom name shared by several merchants is refused.
func (v *View) ResolveMerchant(ctx context.Context, p model.Person, name string) (string, bool, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return "", false, err
	}
	return s.merchantKey(name)
}

func (s *sight) merchantKey(name string) (string, bool, error) {
	want := model.MerchantKey(name)
	keys := map[string]bool{}
	for _, b := range s.money.spending() {
		keys[model.MerchantKey(s.purchase(b).Merchant)] = true
	}
	if keys[want] {
		return want, true, nil
	}
	var found []string
	for key := range keys {
		if custom := s.merchants[key].Custom; custom != "" && model.MerchantKey(custom) == want {
			found = append(found, key)
		}
	}
	switch len(found) {
	case 0:
		return "", false, nil
	case 1:
		return found[0], true, nil
	}
	return "", false, &model.FieldError{Field: "merchant", Message: "Several shops show that name: use the bank's own name for the one meant."}
}

// PayerDefaults is what is stored for a merchant the person may see: the category its purchases start with, the
// income category its money in starts with (nil for none), and whether the person sees any money in from it.
type PayerDefaults struct {
	Key     string
	Shop    int64
	Payer   *int64
	HasPaid bool
}

// MerchantDefaults gives the stored defaults of the merchant that name means among the purchases the person
// may see, and whether there is one.
func (v *View) MerchantDefaults(ctx context.Context, p model.Person, name string) (PayerDefaults, bool, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return PayerDefaults{}, false, err
	}
	key, seen, err := s.merchantKey(name)
	if err != nil || !seen {
		return PayerDefaults{}, false, err
	}
	out := PayerDefaults{Key: key, Shop: s.merchants[key].CategoryID, Payer: s.merchants[key].IncomeCategoryID}
	for _, b := range s.money.spending() {
		if b.As == model.FlowIncome && model.MerchantKey(s.purchase(b).Merchant) == key {
			out.HasPaid = true
			break
		}
	}
	return out, true, nil
}

// MerchantPurchases lists the purchases the person may see from the merchant, newest first.
func (v *View) MerchantPurchases(ctx context.Context, p model.Person, merchant string) (PurchasePage, error) {
	return v.Find(ctx, p, Filter{Merchant: merchant}, 0)
}

// Totals adds up the purchases of a range by group. With a second range, each group has both sums and their
// difference. Both ranges are in one currency: when one would stay in the account's for want of a rate, both do.
func (v *View) Totals(ctx context.Context, p model.Person, by Grouping, a Range, b *Range) (Totals, error) {
	switch by {
	case ByCategory, ByMerchant, ByWeek, ByMonth, ByPeriod:
	default:
		return Totals{}, fmt.Errorf("cannot group by %q", by)
	}
	s, list, err := v.scan(ctx, p, func(d model.Date) bool { return a.has(d) || b != nil && b.has(d) }, inSpending)
	if err != nil {
		return Totals{}, err
	}
	basis, err := s.basis(ctx, list, a.has)
	if err != nil {
		return Totals{}, err
	}
	out := Totals{Basis: basis, Groups: []Group{}}
	if b != nil {
		out.Other = &Slot{}
	}
	at, names := map[string]int{}, map[string]string{} // names are of categories and merchants, not of time
	periods := map[int]model.PeriodSum{}
	period := func(n int) model.PeriodSum {
		if _, ok := periods[n]; !ok {
			periods[n] = s.money.rules.Period(n)
		}
		return periods[n]
	}
	var mine, theirs []model.Purchase
	of := map[*Slot][]model.Purchase{}
	ofMine, ofTheirs := map[string][]model.Purchase{}, map[string][]model.Purchase{}
	for _, pu := range list.Purchases {
		key, label := s.groupOf(by, pu, period)
		i, ok := at[key]
		if !ok {
			i = len(out.Groups)
			at[key] = i
			g := Group{Key: key, Label: label}
			switch by {
			case ByCategory:
				names[key] = label
			case ByMerchant:
				_, names[key] = byPlace(pu) // the newest purchase's, as the insights have it
			}
			if b != nil {
				g.Other = &Slot{}
			}
			out.Groups = append(out.Groups, g)
		}
		if a.has(pu.Date) {
			out.Groups[i].add(pu)
			out.add(pu)
			mine, ofMine[key] = append(mine, pu), append(ofMine[key], pu)
		}
		if b != nil && b.has(pu.Date) {
			out.Groups[i].Other.add(pu)
			out.Other.add(pu)
			theirs, ofTheirs[key] = append(theirs, pu), append(ofTheirs[key], pu)
		}
	}
	// Equal rows are settled by name, as in the other lists, and those of time oldest first.
	alike := func(x, y Group) int {
		return cmp.Or(cmp.Compare(names[x.Key], names[y.Key]), cmp.Compare(x.Key, y.Key))
	}
	order := slices.Clone(out.Groups)
	slices.SortFunc(order, alike)
	var rows, others []*Slot
	for _, g := range order {
		slot := &out.Groups[at[g.Key]].Slot
		rows, of[slot] = append(rows, slot), ofMine[g.Key]
		if b != nil {
			other := out.Groups[at[g.Key]].Other
			others, of[other] = append(others, other), ofTheirs[g.Key]
		}
	}
	out.Total = s.once(mine)
	if b != nil {
		out.Other.Total = s.once(theirs)
	}
	switch by {
	case ByCategory, ByMerchant:
		s.addUpSlots(out.Total, rows, of)
		if b != nil {
			s.addUpSlots(out.Other.Total, others, of)
		}
	default:
		// The page shows a week, month or period by itself, so here the rows do not give way to the total.
		s.ownTotals(append(rows, others...), of)
	}
	for i := range out.Groups {
		if g := &out.Groups[i]; g.Other != nil {
			g.Diff = g.Total - g.Other.Total
		}
	}
	if out.Other != nil {
		out.Diff = out.Total - out.Other.Total
	}
	out.AllGroups = len(out.Groups)
	if by == ByCategory || by == ByMerchant {
		slices.SortStableFunc(out.Groups, func(x, y Group) int {
			return cmp.Or(cmp.Compare(max(y.Total, y.Other.total()), max(x.Total, x.Other.total())), alike(x, y))
		})
	} else {
		slices.SortFunc(out.Groups, func(x, y Group) int { return cmp.Compare(x.Key, y.Key) })
		if len(out.Groups) > MaxTimeGroups {
			out.Groups = out.Groups[len(out.Groups)-MaxTimeGroups:]
			out.Cut = "older"
		}
	}
	return out, nil
}

// ownTotals gives each row with purchases what they come to, translated once, and gives those figures.
func (s *sight) ownTotals(rows []*Slot, of map[*Slot][]model.Purchase) (figures []*model.Cents) {
	for _, r := range rows {
		if r.Count > 0 {
			r.Total = s.once(of[r])
			figures = append(figures, &r.Total)
		}
	}
	return figures
}

// addUpSlots is ownTotals with the rows then made to add up to total.
func (s *sight) addUpSlots(total model.Cents, rows []*Slot, of map[*Slot][]model.Purchase) {
	var lone []*model.Cents
	for _, r := range rows {
		if len(of[r]) == 1 {
			lone = append(lone, &r.Total)
		}
	}
	addUp(total, s.ownTotals(rows, of), lone...)
}

func (s *Slot) total() model.Cents {
	if s == nil {
		return 0
	}
	return s.Total
}

// groupOf gives the key a purchase is grouped under, which sorts in time order for the groups of time, and
// the words for it.
func (s *sight) groupOf(by Grouping, p model.Purchase, period func(ago int) model.PeriodSum) (key, label string) {
	switch by {
	case ByCategory:
		if p.CategoryID == 0 {
			return "0", "Uncategorised"
		}
		return strconv.FormatInt(p.CategoryID, 10), p.Category
	case ByMerchant:
		return model.MerchantKey(p.Merchant), p.Merchant
	case ByPeriod:
		per := period(max(s.money.rules.Ago(p.Date), 0))
		return string(per.First), string(per.First) + " to " + string(per.Last)
	}
	t, _ := time.Parse(time.DateOnly, string(p.Date))
	if by == ByMonth {
		return t.Format("2006-01"), t.Format("January 2006")
	}
	year, week := t.ISOWeek()
	key = fmt.Sprintf("%d-W%02d", year, week)
	return key, key
}

// IncomeSummary is the money in that counts, added up by income category and by period.
type IncomeSummary struct {
	Basis
	Categories    []CategoryRow `json:"categories"` // the income categories
	Uncategorised CategoryRow   `json:"uncategorised"`
	Periods       []Group       `json:"periods"` // oldest first
	Slot
}

// IncomeTotals counts and adds up the money in of the days that is not left out, by the income category each
// shows and by the period it falls in. Sums are of what came in, positive.
func (v *View) IncomeTotals(ctx context.Context, p model.Person, from, to model.Date) (IncomeSummary, error) {
	s, list, err := v.scan(ctx, p, inRange(from, to), inIncome)
	if err != nil {
		return IncomeSummary{}, err
	}
	basis, err := s.basis(ctx, list, inRange(from, to))
	if err != nil {
		return IncomeSummary{}, err
	}
	out := IncomeSummary{Basis: basis, Categories: []CategoryRow{}, Periods: []Group{}}
	// Basis adds up costs, which are negative for money in.
	out.Shown, out.Account = -out.Shown, -out.Account
	at := map[int64]int{}
	for _, c := range s.categoryList() {
		if c.Income {
			at[c.ID] = len(out.Categories)
			out.Categories = append(out.Categories, CategoryRow{Category: c})
		}
	}
	periods := map[string]int{}
	var all []model.Purchase
	of, ofPeriod := map[*Slot][]model.Purchase{}, map[string][]model.Purchase{}
	for _, pu := range list.Purchases {
		in := pu
		in.Amount = -pu.Amount
		if pu.Paid != nil {
			in.Paid = new(-*pu.Paid)
		}
		slot := &out.Uncategorised.Slot
		if i, ok := at[pu.CategoryID]; ok {
			slot = &out.Categories[i].Slot
		}
		slot.add(in)
		all, of[slot] = append(all, in), append(of[slot], in)
		per := s.money.rules.Period(max(s.money.rules.Ago(pu.Date), 0))
		i, ok := periods[string(per.First)]
		if !ok {
			i = len(out.Periods)
			periods[string(per.First)] = i
			out.Periods = append(out.Periods, Group{Key: string(per.First), Label: string(per.First) + " to " + string(per.Last)})
		}
		out.Periods[i].add(in)
		ofPeriod[string(per.First)] = append(ofPeriod[string(per.First)], in)
		out.add(in)
	}
	slices.SortFunc(out.Periods, func(x, y Group) int { return cmp.Compare(x.Key, y.Key) })
	categories, byPeriod := byName(&out.Uncategorised, out.Categories), []*Slot{}
	for i := range out.Periods {
		byPeriod = append(byPeriod, &out.Periods[i].Slot)
		of[&out.Periods[i].Slot] = ofPeriod[out.Periods[i].Key]
	}
	out.Total = s.once(all)
	s.addUpSlots(out.Total, categories, of)
	s.ownTotals(byPeriod, of) // as in Totals, a period reads its own amount
	return out, nil
}
