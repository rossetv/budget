package rules

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	// Both sides of an own transfer are booked this many days apart at most.
	pairDays = 3
	// The first characters of a reference that some banks fill with a Unix time.
	clockInRefSize = 8
)

type kind int

const (
	kindIgnored  kind = iota // not counted, in another currency, of nothing, or an exchange
	kindOwnMove              // between the owner's own accounts
	kindMoneyIn              // only raises Extra
	kindRefund               // refund for spending
	kindSpending             // purchases, cash, bills, fees and money sent to others
)

// sorted is what each entry of the accounts in the figures turned out to be.
type sorted struct {
	model.Entry
	kind  kind
	row   model.Kind // what sort of line it is listed as
	other string     // Account.Hash of the other side of an own move, when known
	at    time.Time
}

// sorter tells the owner's own transfers from everything else.
type sorter struct {
	currency   string
	accounts   map[string]model.Account
	counted    map[string]bool // in the figures
	holders    []string
	currencies map[string]bool // of approved accounts, which pockets are named by
	debits     map[int64]bool  // banks that mark direct debits themselves
	numbers    map[int64]bool  // banks that give the other side's account for transfers
	// private is the matching of rows only their viewer sees, with no figures to keep: an entry that names only a
	// holder can be one side of a pair, as a trace of it would be, and as many rows as can be find one.
	private bool
}

func newSorter(l model.Ledger, currency string) *sorter {
	s := &sorter{
		currency: currency, accounts: map[string]model.Account{}, counted: map[string]bool{},
		currencies: map[string]bool{}, debits: map[int64]bool{}, numbers: map[int64]bool{},
	}
	for _, a := range l.Accounts {
		s.accounts[a.Hash] = a
		s.counted[a.Hash] = a.InFigures()
		s.holders = append(s.holders, a.Holder)
		if a.Currency != "" {
			s.currencies[a.Currency] = true
		}
	}
	return s
}

// holder says whether a name is that of an approved account's holder: the owner, at another bank too.
func (s *sorter) holder(name string) bool {
	return slices.ContainsFunc(s.holders, func(h string) bool { return model.SameName(h, name) })
}

// accountNumbered finds an approved account by the number the bank names. Of an account connected twice, it
// gives the same one each time.
func (s *sorter) accountNumbered(number string) (string, bool) {
	found := ""
	for _, a := range s.accounts {
		if model.SameNumber(number, a.Number()) && (found == "" || a.Hash < found) {
			found = a.Hash
		}
	}
	return found, found != ""
}

func (s *sorter) otherSide(e model.Entry) model.Party { return s.accounts[e.Account].OtherSide(e) }

// someoneElse says that an entry's other side is known not to be the owner.
func (s *sorter) someoneElse(e model.Entry) bool {
	p := s.otherSide(e)
	if n := p.Number(); n != "" {
		_, own := s.accountNumbered(n)
		return !own
	}
	return p.Name != ""
}

// canPair keeps out what can only be something else: purchases, cash, direct debits and exchanges.
func canPair(e model.Entry) bool {
	return e.Amount != 0 && e.Card == (model.Card{}) && (e.Kind == model.EntryTransfer || e.Kind == model.EntryUnknown)
}

func counted(e model.Entry) bool {
	return e.Status == model.StatusBooked || e.Status == model.StatusPending
}

// side is one half of a possible own transfer: an entry of an account in the figures, or a trace of another.
type side struct {
	account, key, reference string
	credit                  bool
	amount                  model.Cents
	currency                string
	day                     model.Date
	entry                   int    // index into the entries, or -1 for a trace
	number                  string // the other side's account, where an entry names it
}

type pair struct{ a, b int }

// pairs matches entries and traces into own transfers: one out and one in, alike in amount and currency, a few
// days apart, each used once. The nearest in days go first, then those that share a reference, though for private
// rows the number of pairs comes before both.
func (s *sorter) pairs(entries []model.Entry, traces []model.Trace) map[int]side {
	var sides []side
	for i, e := range entries {
		// Whose it is costs far more to work out than whether it can pair, which few rows can.
		if !counted(e) || !canPair(e) {
			continue
		}
		if !s.someoneElse(e) || s.private && s.otherSide(e).Number() == "" && s.holder(s.otherSide(e).Name) {
			sides = append(sides, side{e.Account, e.Key, e.Reference, e.Credit, e.Amount, e.Currency, e.Day(), i, s.otherSide(e).Number()})
		}
	}
	for _, t := range traces {
		if t.Amount != 0 && t.Named != model.NamedSomeone && (t.Other == "" || s.marksOwn(t)) {
			sides = append(sides, side{t.Account, t.Key, t.Reference, t.Credit, t.Amount, t.Currency, t.Day, -1, ""})
		}
	}
	type money struct {
		amount   model.Cents
		currency string
	}
	alike := map[money][]int{}
	for i, x := range sides {
		m := money{x.amount, x.currency}
		alike[m] = append(alike[m], i)
	}
	var found []pair
	for _, group := range alike {
		if s.private {
			found = append(found, s.mostPairs(sides, group)...)
			continue
		}
		slices.SortFunc(group, func(i, j int) int { return cmp.Compare(sides[i].day, sides[j].day) })
		for n, i := range group {
			for _, j := range group[n+1:] {
				if sides[i].day.DaysTo(sides[j].day) > pairDays {
					break
				}
				a, b := sides[i], sides[j]
				if a.credit == b.credit || a.account == b.account || a.entry < 0 && b.entry < 0 {
					continue
				}
				if a.credit {
					found = append(found, pair{j, i})
				} else {
					found = append(found, pair{i, j})
				}
			}
		}
	}
	order := func(p pair) []string {
		a, b := sides[p.a], sides[p.b]
		shared := "1"
		if a.reference != "" && a.reference == b.reference {
			shared = "0"
		}
		return []string{fmt.Sprintf("%04d", abs(a.day.DaysTo(b.day))), shared, string(a.day), a.account, a.key, b.account, b.key}
	}
	// Private pairs share no side, so their order changes nothing.
	if !s.private {
		slices.SortFunc(found, func(x, y pair) int { return slices.Compare(order(x), order(y)) })
	}
	used := map[int]bool{}
	other := map[int]side{}
	for _, p := range found {
		if used[p.a] || used[p.b] {
			continue
		}
		used[p.a], used[p.b] = true, true
		a, b := sides[p.a], sides[p.b]
		if a.entry >= 0 {
			other[a.entry] = b
		}
		if b.entry >= 0 {
			other[b.entry] = a
		}
	}
	return other
}

// marksOwn says whether a trace's other side is an approved account, though which one cannot be read from it.
func (s *sorter) marksOwn(t model.Trace) bool {
	for _, a := range s.accounts {
		if model.MarkNumber(t.Account, a.Number()) == t.Other {
			return true
		}
	}
	return false
}

// toPocket recognises the bank's words for a pocket it does not name otherwise, as in "To EUR Savings".
func (s *sorter) toPocket(e model.Entry) bool {
	return s.pocketWording(e, func(code string) bool { return s.currencies[code] })
}

// pocketWording is the text test of toPocket, with the currencies it takes as a pocket's given.
func (s *sorter) pocketWording(e model.Entry, isCurrency func(string) bool) bool {
	if s.otherSide(e) != (model.Party{}) || !canPair(e) {
		return false
	}
	return slices.ContainsFunc(e.Text, func(line string) bool {
		words := strings.Fields(line)
		return len(words) >= 2 && words[0] == "To" && isCurrency(words[1])
	})
}

// codeLike says whether a word is shaped like a currency code, for when the account it names may be gone.
func codeLike(word string) bool {
	return len(word) == 3 && strings.ToUpper(word) == word && strings.ToLower(word) != word
}

// rowKind says what an entry is listed as before anyone asks whether it is an own move: a plain one is for the
// matching to place. The currency comes first, whatever the status.
func (s *sorter) rowKind(e model.Entry) model.Kind {
	switch own := s.accounts[e.Account].Currency; {
	case e.Currency != s.currency || own != "" && e.Currency != own:
		return model.KindForeign
	case e.Status == model.StatusCancelled:
		return model.KindCancelled
	case e.Status == model.StatusRejected:
		return model.KindDeclined
	case e.Status == model.StatusScheduled:
		return model.KindScheduled
	case !counted(e):
		return model.KindOther
	case e.Amount == 0:
		return model.KindCheck
	case e.Kind == model.EntryExchange:
		return model.KindExchange
	}
	return model.KindPlain
}

// sort decides what each entry is, and gives the own moves it recognised, traces' sides included.
func (s *sorter) sort(l model.Ledger, loc *time.Location) ([]sorted, []model.Move) {
	kept := map[[2]string]string{}
	for _, m := range l.Kept.Moves {
		kept[[2]string{m.Account, m.Key}] = m.Other
	}
	paired := s.pairs(l.Entries, l.Traces)
	var out []sorted
	var moves []model.Move
	for i, e := range l.Entries {
		x := sorted{Entry: e, at: timeOf(e, loc)}
		if row := s.rowKind(e); row != model.KindPlain {
			x.row = row
			out = append(out, x)
			continue
		}
		other, own := kept[[2]string{e.Account, e.Key}]
		// A move kept with no other side is one by wording, or by a rule that is gone: only the wording still holds.
		if own && other == "" && !s.pocketWording(e, codeLike) {
			own = false
		}
		if p, ok := paired[i]; ok {
			own = true
			other = cmp.Or(other, p.account)
			if p.entry < 0 {
				moves = append(moves, model.Move{Account: p.account, Key: p.key, Other: e.Account})
			}
		}
		party := s.otherSide(e)
		if hash, ok := s.accountNumbered(party.Number()); ok {
			own, other = true, cmp.Or(other, hash)
		}
		if !own && s.toPocket(e) {
			own = true
		}
		switch {
		case own:
			x.kind, x.row, x.other = kindOwnMove, model.KindMove, other
			moves = append(moves, model.Move{Account: e.Account, Key: e.Key, Other: other})
		case !e.Credit:
			x.kind = kindSpending
		// A refund is known only where the bank ties it to a payment: on a card, or a direct debit paid back.
		// Cash paid in, interest and other credits are no spending at all.
		case e.Card.Last4 != "" || e.Kind == model.EntryCard || e.Kind == model.EntryDebit:
			x.kind = kindRefund
		default:
			x.kind = kindMoneyIn
		}
		out = append(out, x)
	}
	s.learnBank(out)
	return out, moves
}

// Moves finds the ledger's rows that only move money between its accounts, by account and entry key, and gives
// the Account.Hash of the other side, or "" where the rows do not tell which it is.
func Moves(l model.Ledger) map[[2]string]string {
	out := map[[2]string]string{}
	done := map[string]bool{}
	for _, e := range l.Entries {
		if done[e.Currency] {
			continue
		}
		done[e.Currency] = true
		s := newSorter(l, e.Currency)
		s.private = true
		_, moves := s.sort(l, time.UTC)
		for _, m := range moves {
			out[[2]string{m.Account, m.Key}] = m.Other
		}
	}
	return out
}

// learnBank finds out what each bank tells: whether it marks direct debits, and whether it names accounts.
func (s *sorter) learnBank(all []sorted) {
	for _, x := range all {
		bank := s.accounts[x.Account].Connection
		if x.Kind == model.EntryDebit {
			s.debits[bank] = true
		}
		// A repayment to the owner's own name says nothing of how the bank names the accounts of others.
		party := s.otherSide(x.Entry)
		if x.kind == kindSpending && party.Number() != "" && (!canPair(x.Entry) || !s.holder(party.Name)) {
			s.numbers[bank] = true
		}
	}
}

func (s *sorter) wayOf(e model.Entry) model.Way {
	party := s.otherSide(e)
	bank := s.accounts[e.Account].Connection
	switch {
	case e.Card.Last4 != "":
		return model.Way{Kind: model.WayCard, Last4: e.Card.Last4}
	case e.Kind == model.EntryDebit:
		return model.Way{Kind: model.WayDebit}
	case e.Kind != model.EntryTransfer && e.Kind != model.EntryUnknown:
		return model.Way{Kind: model.WayOther}
	// A bank that marks transfers and direct debits alike, yet names accounts for the rest.
	case !s.debits[bank] && s.numbers[bank] && party.Name != "" && party.Number() == "":
		return model.Way{Kind: model.WayDebit}
	case e.Kind == model.EntryTransfer || party.Number() != "":
		return model.Way{Kind: model.WayTransfer}
	}
	return model.Way{Kind: model.WayOther}
}

// timeOf reads the time some banks hide in a reference, and gives the zero time when there is none on the entry's day.
func timeOf(e model.Entry, loc *time.Location) time.Time {
	if len(e.Reference) < clockInRefSize {
		return time.Time{}
	}
	seconds, err := strconv.ParseInt(e.Reference[:clockInRefSize], 16, 64)
	if err != nil {
		return time.Time{}
	}
	at := time.Unix(seconds, 0).In(loc)
	if model.DateOf(at) != e.Day() {
		return time.Time{}
	}
	return at
}

// paidIn says what a purchase was paid in, or nil when nothing certain can be said: what the bank says it was,
// else, for an account in euro alone, what the rate tells. With a fee in the account's amount the price is
// worked out from the amount the bank was told to pay instead.
func paidIn(e model.Entry, base model.Currency, days []model.DayRates) *model.Original {
	x := e.Exchange
	if x == nil {
		return nil
	}
	if x.InstructedCurrency != "" && x.InstructedCurrency != base.Code {
		return stated(x.InstructedCurrency, x.InstructedAmount)
	}
	if base.Code != "EUR" || x.Currency != base.Code {
		return nil
	}
	code := nameCurrency(days, e.Day(), x.Rate)
	if code == "" {
		return nil
	}
	out := &model.Original{Currency: code}
	euro := decimal(e.Amount, base.Decimals)
	if hasFee(e, base) {
		euro = x.InstructedAmount
	}
	out.Amount, out.Approximate = roundestAmount(euro, x.Rate, base.Decimals, model.CurrencyOf(code).Decimals, e.Credit)
	return out
}

// stated is the original the bank gives, with no amount where it sends none that fits the currency.
func stated(currency, amount string) *model.Original {
	if len(currency) != 3 || strings.ContainsFunc(currency, func(r rune) bool { return r < 'A' || r > 'Z' }) {
		return nil
	}
	out := &model.Original{Currency: currency}
	n, ok := new(big.Rat).SetString(amount)
	decimals := model.CurrencyOf(currency).Decimals
	if ok && new(big.Rat).Mul(n, new(big.Rat).SetInt(pow10(decimals))).IsInt() {
		out.Amount = n.Abs(n).FloatString(decimals)
	}
	return out
}

func hasFee(e model.Entry, base model.Currency) bool {
	if e.Exchange.InstructedAmount == "" {
		return false
	}
	sent, ok := new(big.Rat).SetString(e.Exchange.InstructedAmount)
	return !ok || sent.Cmp(new(big.Rat).SetFrac(big.NewInt(int64(e.Amount)), pow10(base.Decimals))) != 0
}

func decimal(c model.Cents, decimals int) string {
	return new(big.Rat).SetFrac(big.NewInt(int64(c)), pow10(decimals)).FloatString(decimals)
}

func abs(n int) int { return max(n, -n) }
