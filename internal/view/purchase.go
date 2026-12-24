package view

import (
	"context"
	"math/big"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

const (
	refundWords   = model.RefundPrefix
	transferWords = "To "
)

func (s *sight) purchase(b model.Spending) model.Purchase {
	other := model.OtherParty(b.Entry, s.ledger.Accounts)
	merchant := model.MerchantOf(b.Entry, s.ledger.Accounts)
	rule := s.merchants[model.MerchantKey(merchant)]
	name := merchant
	if rule.Custom != "" {
		name = rule.Custom
	}
	category, categoryID := s.categoryOf(b, rule)
	set := SourceNone
	switch b.CategorySource {
	case model.SourceHand:
		set = SourcePerson
	case model.SourceClaude:
		set = SourceClaude
	case model.SourceRule:
		set = SourceRule
	case model.SourcePin:
		set = SourceFrozen
	default:
		if categoryID != 0 && (!b.TopUp || b.Category != nil) {
			set = SourceShop
		}
	}
	out := model.Purchase{
		ID:          b.ID(),
		Reference:   b.Reference,
		Date:        b.Day(),
		Name:        name,
		Merchant:    merchant,
		Amount:      b.Cost,
		Pending:     b.Status != model.StatusBooked,
		Way:         b.Way,
		Network:     b.Card.Network,
		Original:    b.Original,
		BankText:    otherText(b.Text, merchant),
		IBAN:        other.IBAN,
		Category:    category,
		CategoryID:  categoryID,
		CategorySet: string(set),
		Kind:        b.Kind,
		As:          b.As,
		Excluded:    b.Excluded,
		ExcludedBy:  b.ExcludedBy,
		Locked:      b.Locked,
		TopUp:       b.TopUp,
		AccountHash: b.Account,
		Receipts:    []model.Receipt{},
	}
	out.Way.Name = s.cards[b.Way.Last4]
	if !faceless(b) {
		out.By = s.owner(b.Way)
	}
	if a, ok := s.attachments[[2]string{b.Account, b.Key}]; ok {
		out.Note = a.Note
		if a.Receipt != "" {
			out.Receipt = ReceiptAddress(out.ID, a.Receipt)
			out.ReceiptKind = a.ReceiptKind
		}
		for _, r := range a.Receipts {
			out.Receipts = append(out.Receipts, s.receipt(out.ID, r))
		}
	}
	for _, a := range s.ledger.Accounts {
		if a.Hash == b.Account {
			name, look := s.called(a, s.name(a))
			out.Account = name
			if look.Icon != model.AccountIcons[0] {
				out.AccountIcon = look.Icon
			}
		}
	}
	if !b.At.IsZero() {
		out.Time = b.At.Format("15:04")
	}
	return out
}

func (s *sight) receipt(purchase string, r model.StoredReceipt) model.Receipt {
	out := model.Receipt{ID: r.ID, Name: r.Name, Kind: r.Kind, Size: r.Size,
		Address: "/api/purchases/" + url.PathEscape(purchase) + "/receipts/" + strconv.FormatInt(r.ID, 10)}
	if !r.At.IsZero() {
		out.Day = model.DateOf(r.At.In(s.at.Location()))
	}
	switch i := slices.IndexFunc(s.people, func(p model.Person) bool { return p.ID == r.By }); {
	case r.Via == model.ReceiptViaClaude:
		out.By = "Claude"
	case r.By == s.me.ID:
		out.By = "you"
	case i >= 0:
		out.By = s.people[i].Name
	}
	return out
}

// beyond gives the purchases that keep lets through among all those of the accounts wanted that the person may
// see, whether or not the shared budget has them. Amounts are in the currency given, or with none in the one the
// person chose; a purchase with no rate to it stays in its own and says which. The second result is the currency
// the amounts are meant to be in: that one, or with neither the one they all share, if they do.
func (v *View) beyond(ctx context.Context, s *sight, in model.Currency, wanted func(seenAccount) bool,
	keep func(model.Entry) bool,
) ([]model.Purchase, model.Currency, error) {
	all, err := v.seen(ctx, s)
	if err != nil {
		return nil, in, err
	}
	var accounts []seenAccount
	narrow := *s
	// Only the accounts seen are known here, so that a row's other side reads as the statement has it.
	narrow.ledger.Accounts = nil
	for _, a := range all {
		narrow.ledger.Accounts = append(narrow.ledger.Accounts, a.Account)
		if wanted(a) {
			accounts = append(accounts, a)
		}
	}
	entries, err := v.store.SeenEntries(ctx, s.me, spans(all))
	if err != nil {
		return nil, in, err
	}
	// Money moved between accounts is matched among all the rows this person sees, and no others.
	seenRows := model.Ledger{Accounts: narrow.ledger.Accounts}
	for _, e := range entries {
		seenRows.Entries = append(seenRows.Entries, e.Entry)
	}
	moved := rules.Moves(seenRows)
	s.moved, s.own = map[string]string{}, map[string]bool{}
	for row, other := range moved {
		s.moved[model.Entry{Account: row[0], Key: row[1]}.ID()] = other
	}
	for _, a := range all {
		s.own[a.Hash] = a.Mine
	}
	entries = slices.DeleteFunc(entries, func(e model.SeenEntry) bool {
		return !slices.ContainsFunc(accounts, func(a seenAccount) bool { return a.Hash == e.Account })
	})
	raw := make([]model.Entry, len(entries))
	for i, e := range entries {
		raw[i] = e.Entry
	}
	household, err := v.store.HouseholdCategories(ctx, raw, narrow.ledger.Accounts)
	if err != nil {
		return nil, in, err
	}

	// The rules take one account in one currency at a time, so here they match no row with another account's.
	type part struct{ account, currency string }
	ledgers := map[part]*model.Ledger{}
	var parts []part
	// The rules build a period for every one up to their day, so that day is never taken from a bank's date: a
	// row dated after today goes in as today's and comes out with its own.
	today := model.DateOf(s.at)
	ahead := map[[2]string]model.Entry{}
	for i, e := range entries {
		for _, a := range accounts {
			if a.Hash != e.Account {
				continue
			}
			one := a.Account
			one.Counts, one.LastRead = true, s.at
			if one.Currency == "" {
				one.Currency = e.Currency
			}
			k := part{one.Hash, one.Currency}
			l := ledgers[k]
			if l == nil {
				l = &model.Ledger{Accounts: []model.Account{one}, Exclusions: map[[2]string]bool{}}
				ledgers[k], parts = l, append(parts, k)
			}
			entry := raw[i]
			if h := household[i]; entry.Category == nil && h.Rule != 0 {
				entry.Category, entry.CategorySource = &h.Category, model.SourceRule
			}
			if entry.Day() > today {
				ahead[[2]string{e.Account, e.Key}] = entry
				entry.BookingDate, entry.TransactionDate = today, today
			}
			l.Entries = append(l.Entries, entry)
			if e.Excluded != nil {
				l.Exclusions[[2]string{e.Account, e.Key}] = *e.Excluded
			}
		}
	}

	to := in.Code
	if to == "" {
		to = s.me.Currency
		if to == "" && len(parts) > 0 && !slices.ContainsFunc(parts, func(k part) bool { return k.currency != parts[0].currency }) {
			to = parts[0].currency
		}
		// Amounts as the bank gives them keep its decimals; only converted ones are cut to those shown.
		in = model.CurrencyOf(to)
		if to != "" && slices.ContainsFunc(parts, func(k part) bool { return k.currency != to }) {
			in = model.Shown(to)
		}
	}

	// One rate serves every row of a currency in a period.
	type rated struct {
		currency string
		ago      int
		day      model.Date
	}
	rates := map[rated]conv{}
	var out []model.Purchase
	for _, k := range parts {
		l := ledgers[k]
		r := rules.NewWith(*l, s.at, v.rateDays(ctx, *l, s.at))
		narrow.money.rules, narrow.me.Currency = r, to
		for _, b := range r.Spending() {
			if e, ok := ahead[[2]string{b.Account, b.Key}]; ok {
				b.Entry = e
			}
			if !keep(b.Entry) {
				continue
			}
			// With no budget the rules would take a credit for the one that pays it in.
			if b.TopUp {
				b.TopUp, b.Locked = false, model.LockedNone
			}
			row := [2]string{b.Account, b.Key}
			if _, isMove := moved[row]; isMove {
				b.Kind = model.KindMove
				if _, chosen := l.Exclusions[row]; !chosen {
					b.Excluded, b.ExcludedBy = true, model.ExcludedApp
				}
			}
			p := narrow.purchase(b)
			p.Theirs = s.theirs(p, b.Account)
			for _, a := range accounts {
				if a.Hash != b.Account || a.Counts {
					continue
				}
				p.Private, p.AccountID = true, a.Hash
				p.Account, _ = s.called(a.Account, shortName(a.Account))
				// Only a card says who paid; any other way of paying here is the account owner's.
				card, known := s.owners[b.Way]
				known = known && b.Way.Kind == model.WayCard &&
					slices.ContainsFunc(s.people, func(one model.Person) bool { return one.ID == card })
				if !known && !faceless(b) && a.Owner != 0 {
					p.By = a.Owner
				}
			}
			key := rated{currency: k.currency, ago: max(s.money.rules.Ago(p.Date), 0)}
			// Older than the budget's first period there is none to take a day from, and today's would move the past.
			if key.ago > s.money.rules.Oldest() {
				key.day = p.Date
			}
			c, ok := rates[key]
			if !ok {
				day := key.day
				if day == "" {
					day = s.stands(key.ago, s.money.rules.Period(key.ago).Last)
				}
				if c, err = narrow.conversion(ctx, day); err != nil {
					return nil, in, err
				}
				// A rate scales to the decimals shown, which are not those of an answer in the bank's own.
				if c.active() && c.line.To.Decimals != in.Decimals {
					c.mul.Mul(c.mul, new(big.Rat).SetFrac(pow10(in.Decimals), pow10(c.line.To.Decimals)))
					c.line.To = in
				}
				rates[key] = c
			}
			p = c.purchase(p)
			p.Rate = c.line
			switch own := r.Currency(); {
			case c.active():
			case own.Code != in.Code:
				p.Currency = &own
			case own.Decimals != in.Decimals:
				p.Amount = conv{mul: new(big.Rat).SetFrac(pow10(in.Decimals), pow10(own.Decimals))}.cents(p.Amount)
			}
			out = append(out, p)
		}
	}
	return out, in, nil
}

// faceless says that nobody's face goes on a row: money in, and lines that only move or check money.
func faceless(b model.Spending) bool {
	switch b.Kind {
	case model.KindMove, model.KindExchange, model.KindCheck, model.KindForeign:
		return true
	}
	return b.As == model.FlowIncome
}

// categoryOf settles a row's category from the list its flow uses: its own pick first, where none means
// uncategorised, else a matched top-up's allowance category, else the one remembered for its merchant or
// payer. A category the person removed does not exist, and a pick from the other list shows as none.
func (s *sight) categoryOf(b model.Spending, rule model.Merchant) (name string, id int64) {
	income := b.As == model.FlowIncome
	switch {
	case b.Category != nil:
		id = *b.Category
	case income && b.TopUp:
		for _, c := range s.categoryList() {
			if c.Allowance {
				id = c.ID
			}
		}
	case income && rule.IncomeCategoryID != nil:
		id = *rule.IncomeCategoryID
	case !income:
		id = rule.CategoryID
	}
	if c, ok := s.categories[id]; ok && id != 0 && c.Income == income {
		return c.Name, id
	}
	return "", 0
}

// otherText leaves out the lines that only say the name again, and the rest as the bank wrote it.
func otherText(text []string, name string) string {
	var other []string
	for _, line := range text {
		if plain := plainText(line); plain != "" && plain != plainText(name) &&
			plain != plainText(refundWords+name) && plain != plainText(transferWords+name) {
			other = append(other, line)
		}
	}
	return strings.Join(other, "\n")
}

// plainText ignores capitals and spacing, in which a bank's name and text often differ.
func plainText(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// ReceiptAddress carries the version of a purchase's newest receipt, which ReceiptVersion reads back.
func ReceiptAddress(id, version string) string {
	return "/api/purchases/" + url.PathEscape(id) + "/receipt?v=" + url.QueryEscape(version)
}

// ReceiptVersion is the version in a ReceiptAddress, and empty for the empty address of no receipt.
func ReceiptVersion(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Query().Get("v")
}
