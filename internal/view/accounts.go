package view

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	// entryPage is how many entries an account page gets at once, give or take the rest of the last day.
	entryPage = 200
	// oldBalance is how long after its read a balance is marked as old.
	oldBalance = 24 * time.Hour
)

func (v *View) Accounts(ctx context.Context, p model.Person) (model.AccountsPage, error) {
	s, seen, stored, in, err := v.accountSight(ctx, p)
	if err != nil {
		return model.AccountsPage{}, err
	}
	ledgers, err := v.store.Ledgers(ctx, s.me)
	if err != nil {
		return model.AccountsPage{}, err
	}
	assets, err := s.assetList(ctx, stored, ledgers, in)
	if err != nil {
		return model.AccountsPage{}, err
	}
	key, err := v.store.PriceKey(ctx)
	if err != nil {
		return model.AccountsPage{}, err
	}
	page := model.AccountsPage{
		Currency: in, Kept: assets.Total, Prices: "off",
		LeftOut: []model.LeftOut{}, Accounts: []model.AccountRow{}, Assets: assets.Assets,
	}
	if pricesOn(key) {
		page.Prices = "on"
	}
	if err := v.breakGrowth(ctx, s, stored, ledgers, assets.Assets); err != nil {
		return model.AccountsPage{}, err
	}
	var owed model.Cents
	for _, a := range seen {
		if leftByRenewal(a) {
			name, _ := s.called(a.Account, s.short(a.Account))
			page.LeftOut = append(page.LeftOut, model.LeftOut{ID: a.Hash, Name: name, Why: model.WhyGone})
			continue
		}
		row, err := s.accountRow(ctx, a, in)
		if err != nil {
			return model.AccountsPage{}, err
		}
		switch {
		case row.Worth != nil:
			page.Banks += *row.Worth
		case row.Owes != nil:
			owed += *row.Owes
		default:
			page.LeftOut = append(page.LeftOut, model.LeftOut{ID: row.ID, Name: row.Name, Why: *row.Why})
		}
		if read := s.updated(a.ShownRead); row.Why == nil && (page.Oldest == nil || read.Before(*page.Oldest)) {
			page.Oldest = read
		}
		page.Accounts = append(page.Accounts, row)
	}
	page.LeftOut = append(page.LeftOut, assets.LeftOut...)
	if in.Code != "" {
		have := page.Banks + page.Kept
		net := have - owed
		page.Have, page.Owed, page.Net = &have, &owed, &net
	}
	return page, nil
}

// pricesOn says that there is a key to ask for share prices with.
func pricesOn(key model.PriceKey) bool { return key.Key != "" && key.State != model.KeyRefused }

func (v *View) Account(ctx context.Context, p model.Person, id string) (model.AccountPage, error) {
	s, seen, _, in, err := v.accountSight(ctx, p)
	if err != nil {
		return model.AccountPage{}, err
	}
	i := slices.IndexFunc(seen, func(a seenAccount) bool { return a.Hash == id })
	if i < 0 {
		return model.AccountPage{}, model.ErrNotFound
	}
	row, err := s.accountRow(ctx, seen[i], in)
	if err != nil {
		return model.AccountPage{}, err
	}
	page := model.AccountPage{AccountRow: row, WorthIn: in}
	if row.Mine {
		page.People = faces(s.people)
		// An account passes between the admin and a member only.
		for _, other := range s.people {
			if other.Admin != s.me.Admin {
				page.GiveTo = append(page.GiveTo, face(other))
			}
		}
	}
	return page, nil
}

// accountSight is what the page of all accounts and of one share: the accounts and things the person may see,
// and the currency their totals are in.
func (v *View) accountSight(ctx context.Context, p model.Person) (*sight, []seenAccount, []model.Asset, model.Currency, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return nil, nil, nil, model.Currency{}, err
	}
	seen, err := v.seen(ctx, s)
	if err != nil {
		return nil, nil, nil, model.Currency{}, err
	}
	stored, err := v.store.Assets(ctx, s.me)
	if err != nil {
		return nil, nil, nil, model.Currency{}, err
	}
	return s, seen, stored, s.totalsCurrency(seen, stored), nil
}

// totalsCurrency is the currency of the totals and of every worth, "" when there is none to add in.
func (s *sight) totalsCurrency(seen []seenAccount, stored []model.Asset) model.Currency {
	// With no currency chosen and no shared budget, the accounts that could be in the total have a say too.
	all, debts := slices.Clone(stored), []model.Asset{}
	for _, a := range seen {
		if leftByRenewal(a) || a.Currency == "" {
			continue
		}
		one := model.Asset{AssetInput: model.AssetInput{Currency: a.Currency}}
		if owable(a.Kind) {
			debts = append(debts, one)
		} else {
			all = append(all, one)
		}
	}
	// Cards and loans choose only where there is nothing else, so that one owed abroad takes no total away.
	if len(all) == 0 {
		all = debts
	}
	return s.assetCurrency(all)
}

// owable says that what an account of this kind holds is money owed, not money had.
func owable(kind model.AccountKind) bool {
	return kind == model.AccountCard || kind == model.AccountLoan
}

// leftByRenewal says that a bank's renewal left the account out, so that it is read no more. As in Settings,
// it is not listed, and the page only names it.
func leftByRenewal(a seenAccount) bool { return a.State == model.AccountNotApproved && !a.Counts }

func accountKind(a model.Account) string {
	switch {
	case owable(a.Kind):
	case a.Number() == "":
		return "pocket"
	case a.Kind != model.AccountSavings:
		return string(model.AccountCurrent)
	}
	return string(a.Kind)
}

var (
	// repeated is what tells apart two accounts a bank labels alike.
	repeated = regexp.MustCompile(` \(\d+\)$`)
	// typeWords are the words a bank's kind of account adds to its label. Cash is of no kind of its own.
	typeWords = map[model.AccountKind][]string{
		model.AccountCurrent: {"Current", "Transacting"}, model.AccountSavings: {"Savings"},
		model.AccountCard: {"Card"}, model.AccountLoan: {"Loan"}, "": {"Cash"},
	}
)

// shortName is an account's own name: its label without the type, currency and ending that the pages show apart.
// One the bank gave no name is called by its type.
func shortName(a model.Account) string {
	again := repeated.FindString(a.Name)
	parts := strings.Split(strings.TrimSuffix(a.Name, again), ", ")
	cut := func(added func(string) bool) {
		if n := len(parts); n > 0 && added(parts[n-1]) {
			parts = parts[:n-1]
		}
	}
	tail := a.Tail()
	cut(func(part string) bool { return len(tail) == 4 && part == "ending "+tail })
	cut(func(part string) bool { return part == a.Currency })
	// A type word on its own is the name.
	cut(func(part string) bool { return len(parts) > 1 && slices.Contains(typeWords[a.Kind], part) })
	return cmp.Or(strings.Join(parts, ", "), "Account") + again
}

func (s *sight) accountRow(ctx context.Context, a seenAccount, in model.Currency) (model.AccountRow, error) {
	name, look := s.called(a.Account, s.short(a.Account))
	read := cmp.Or(a.ShownRead, a.LastRead)
	// The balance may have been read without the entries. Their time is shown until the balance is itself old.
	without := a.ShownRead.After(a.LastRead) && s.at.Sub(a.ShownRead) <= oldBalance
	if without {
		read = a.LastRead
	}
	row := model.AccountRow{
		ID: a.Hash, Name: name, AccountLook: look, Bank: a.Approval.Bank.Name, Ending: a.Ending(),
		Kind: accountKind(a.Account), Currency: a.Currency, Counts: a.Counts, Mine: a.Mine, Owner: a.Owner,
		Read: s.updated(read),
	}
	if a.Mine {
		row.Viewers = append([]int64{}, a.Viewers...)
	}
	switch {
	case !a.Approval.Connected(s.at):
		trouble := model.TroubleEnded
		row.Trouble = &trouble
	case without:
		trouble := model.TroubleEntries
		row.Trouble = &trouble
	case row.Read != nil && s.at.Sub(*row.Read) > oldBalance:
		trouble := model.TroubleOld
		row.Trouble = &trouble
	}
	known := !a.ShownRead.IsZero() && a.Currency != ""
	if known {
		balance := a.Shown.Amount
		row.Balance = &balance
	}
	never := a.ShownRead.IsZero() && a.LastRead.IsZero()
	left := func(why string) (model.AccountRow, error) {
		row.Why = &why
		return row, nil
	}
	switch {
	case a.Currency == "" || in.Code == "":
		return left(model.WhyCurrencies)
	case never:
		return left(model.WhyNotRead)
	case !known:
		return left(model.WhyNoBalance)
	}
	if owable(a.Kind) {
		return s.debtRow(ctx, a, row, in)
	}
	worth, rateDay, err := s.worthIn(ctx, a.Shown.Amount, model.CurrencyOf(a.Currency), in, s.money.rules.Today())
	if why := whyNot(err); why != "" {
		return left(why)
	}
	if err != nil {
		return model.AccountRow{}, err
	}
	row.Worth, row.RateDay = &worth, rateDay
	return row, nil
}

// whyNot is why an amount could not be turned into the list's currency, or "" for no such reason.
func whyNot(err error) string {
	switch {
	case errors.Is(err, model.ErrNoRate):
		return model.WhyNoRate
	case errors.Is(err, errTooLarge):
		return model.WhyTooLarge
	}
	return ""
}

// debtRow says what is owed on a card or a loan with a known balance. Banks differ in the sign they give it, so a
// booked balance of a loan, and one of a card below zero, is owed. A card's above zero can be a debt, money in the
// person's favour or the credit left, which a bank may label booked: it says nothing until the card's movement has
// shown which sign is owed. In the person's favour, nothing is owed, and it is still no money they have. An
// available amount of zero or more can be the credit left too.
func (s *sight) debtRow(ctx context.Context, a seenAccount, row model.AccountRow, in model.Currency) (model.AccountRow, error) {
	amount := a.Shown.Amount
	card := a.Kind == model.AccountCard
	unknown := !a.Shown.Booked && amount >= 0 || card && amount > 0 && a.OwedSign == 0
	// Converted as a size, so that one too large is caught on either side of zero.
	size, rateDay, err := s.worthIn(ctx, max(amount, -amount), model.CurrencyOf(a.Currency), in, s.money.rules.Today())
	why := whyNot(err)
	if err != nil && why == "" {
		return model.AccountRow{}, err
	}
	if why == "" {
		row.RateDay = rateDay
		if a.Currency != in.Code {
			converted := size
			if amount < 0 {
				converted = -size
			}
			row.Converted = &converted
		}
	}
	if unknown {
		why = model.WhyLoan
		if card {
			why = model.WhyCard
		}
	}
	if why != "" {
		row.Why = &why
		return row, nil
	}
	if card && a.Shown.Booked && a.OwedSign != 0 && cmp.Compare(amount, 0) != a.OwedSign {
		size = 0
	}
	row.Owes = &size
	return row, nil
}

func (v *View) AccountEntries(ctx context.Context, p model.Person, id string, before model.Date) (model.AccountEntries, error) {
	return v.AccountSearch(ctx, p, id, before, "")
}

// AccountSearch is AccountEntries with only the rows that hold text, gathered from as many of its pages as it
// takes to have entryPage of them. The statement is read once, however many pages that is.
func (v *View) AccountSearch(ctx context.Context, p model.Person, id string, before model.Date, text string) (model.AccountEntries, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return model.AccountEntries{}, err
	}
	seen, err := v.seen(ctx, s)
	if err != nil {
		return model.AccountEntries{}, err
	}
	i := slices.IndexFunc(seen, func(a seenAccount) bool { return a.Hash == id })
	if i < 0 {
		return model.AccountEntries{}, model.ErrNotFound
	}
	account := seen[i]
	older := func(day model.Date) bool { return before == "" || day < before }
	// A row the budget's own list holds is given as it is there, matched with the other accounts that count.
	var rows []model.Purchase
	listed := map[string]bool{}
	if account.Counts {
		for _, b := range s.money.everything() {
			if b.Account == id && b.Day() >= account.Since && older(b.Day()) {
				rows = append(rows, s.purchase(b))
				listed[b.ID()] = true
			}
		}
	}
	var in model.Currency
	if account.Currency != "" {
		in = model.CurrencyOf(account.Currency)
	}
	rest, in, err := v.beyond(ctx, s, in, func(a seenAccount) bool { return a.Hash == id },
		func(e model.Entry) bool { return !listed[e.ID()] && older(e.Day()) })
	if err != nil {
		return model.AccountEntries{}, err
	}
	rows = append(rows, rest...)
	slices.SortStableFunc(rows, func(a, b model.Purchase) int {
		return cmp.Or(cmp.Compare(b.Date, a.Date), cmp.Compare(booked(a), booked(b)), cmp.Compare(b.Time, a.Time))
	})
	n, kept, lower := 0, []model.Purchase{}, strings.ToLower(text)
	for n < len(rows) && len(kept) < entryPage {
		end := min(n+entryPage, len(rows))
		for end < len(rows) && rows[end].Date == rows[end-1].Date {
			end++
		}
		for _, row := range rows[n:end] {
			if holds(row, lower) {
				kept = append(kept, row)
			}
		}
		n = end
	}
	out := model.AccountEntries{Currency: in, Entries: []model.AccountEntry{}, More: n < len(rows)}
	if before == "" && text == "" && account.Currency != "" {
		// Nothing is known past the last read of the entries, so no month after it is given, not even as zero.
		until := s.money.rules.Today()
		if read := account.LastRead; !read.IsZero() {
			until = min(until, model.DateOf(read.In(model.TimeZone(ctx))))
		} else if len(rows) > 0 {
			until = min(until, rows[0].Date)
		}
		out.Months = monthSums(rows, until)
	}
	// Said whether or not anything is older, so that it tells nothing of what is hidden.
	if !account.Mine && s.money.since != "" {
		out.Since = account.Since
	}
	stored, err := v.store.Assets(ctx, s.me)
	if err != nil {
		return model.AccountEntries{}, err
	}
	worthIn := s.totalsCurrency(seen, stored)
	lines, err := v.ticked(ctx, s, account, kept)
	if err != nil {
		return model.AccountEntries{}, err
	}
	for _, row := range kept {
		row.Account, _ = s.called(account.Account, s.short(account.Account))
		row.Theirs = s.theirs(row, id)
		entry := model.AccountEntry{Purchase: row, Signed: -row.Amount, PlanLine: lines[row.ID]}
		from := out.Currency
		if row.Currency != nil {
			from = *row.Currency
		}
		// A payment in a currency other than the account's moves nothing the bank names, so there is nothing to convert.
		if row.Kind != model.KindForeign && from.Code != "" && worthIn.Code != "" && from.Code != worthIn.Code {
			worth, _, err := s.worthIn(ctx, row.Amount, from, worthIn, s.rateDay(row.Date))
			switch {
			case err == nil:
				entry.Worth = &worth
			case !errors.Is(err, model.ErrNoRate) && !errors.Is(err, errTooLarge):
				return model.AccountEntries{}, err
			}
		}
		out.Entries = append(out.Entries, entry)
	}
	return out, nil
}

// monthCount is how many months an account's page draws.
const monthCount = 6

// monthSums adds up what moved on an account in each of the latest months up to that of until, from all its rows,
// newest first, that the person may see. The month the oldest row is in may lack its first days, which the bank or
// a look-back did not give, so the months begin after it unless that row is on the first.
func monthSums(rows []model.Purchase, until model.Date) []model.MonthSum {
	if len(rows) == 0 {
		return nil
	}
	monthOf := func(day model.Date) time.Time {
		first, _ := time.Parse(time.DateOnly, string(day)[:7]+"-01")
		return first
	}
	oldest := rows[len(rows)-1].Date
	from, last := monthOf(oldest), monthOf(until)
	if string(oldest)[8:] != "01" {
		from = from.AddDate(0, 1, 0)
	}
	if earliest := last.AddDate(0, 1-monthCount, 0); from.Before(earliest) {
		from = earliest
	}
	var out []model.MonthSum
	at := map[string]int{}
	for month := from; !month.After(last); month = month.AddDate(0, 1, 0) {
		at[month.Format("2006-01")] = len(out)
		out = append(out, model.MonthSum{Month: month.Format("2006-01")})
	}
	for _, row := range rows {
		switch row.Kind {
		case model.KindCancelled, model.KindDeclined, model.KindScheduled, model.KindCheck, model.KindOther, model.KindForeign:
			continue
		}
		i, ok := at[string(row.Date)[:7]]
		if !ok {
			continue
		}
		if row.Amount > 0 {
			out[i].Out += row.Amount
		} else {
			out[i].In -= row.Amount
		}
	}
	return out
}

// ticked gives, by Purchase.ID, the name of the line of the person's own plan that each of these rows of an
// account, newest first, ticks. A plan someone shares with them says nothing here.
func (v *View) ticked(ctx context.Context, s *sight, account seenAccount, rows []model.Purchase) (map[string]string, error) {
	stored, err := v.store.Plan(ctx, s.me, s.me.ID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || !slices.ContainsFunc(stored.Lines, func(l model.PlanLine) bool { return l.Account == account.Hash }) {
		return nil, nil
	}
	f, err := v.feedOf(ctx, s, s.me.ID)
	if err != nil {
		return nil, err
	}
	// The month reads a few months back, and these rows may be older: this account's payments are read again,
	// from far enough before them for the times they compete for.
	for key, a := range f.plan.Accounts {
		if strings.HasPrefix(key, planAccount(account.Hash, "")) {
			a.Payments = nil
			f.plan.Accounts[key] = a
		}
	}
	oldest, newest := rows[len(rows)-1].Date, rows[0].Date
	span := model.AccountSpan{Account: account.Hash, Since: max(account.Since, oldest.AddDays(-62))}
	if err := v.feedPayments(ctx, &f, s.me, []model.AccountSpan{span}, false); err != nil {
		return nil, err
	}
	names := map[string]string{}
	times := f.plan.Match(oldest.AddDays(-31), newest.AddDays(31))
	for i, line := range f.stored.Lines {
		if line.Account != account.Hash {
			continue
		}
		for _, t := range times[i] {
			for _, id := range t.Payments() {
				names[f.ids[f.plan.Lines[i].Account+"\x00"+id]] = line.Name
			}
		}
	}
	return names, nil
}

// holds looks for text, in lower case, where the app's search does.
func holds(p model.Purchase, text string) bool {
	return slices.ContainsFunc([]string{p.Name, p.Merchant, p.BankText, p.Note, p.Category}, func(field string) bool {
		return strings.Contains(strings.ToLower(field), text)
	})
}

func booked(p model.Purchase) int {
	if p.Pending {
		return 0
	}
	return 1
}
