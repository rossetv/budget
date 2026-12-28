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
		if row.Worth != nil {
			page.Banks += *row.Worth
			if read := s.updated(a.ShownRead); page.Oldest == nil || read.Before(*page.Oldest) {
				page.Oldest = read
			}
		} else {
			page.LeftOut = append(page.LeftOut, model.LeftOut{ID: row.ID, Name: row.Name, Why: *row.Why})
		}
		page.Accounts = append(page.Accounts, row)
	}
	page.LeftOut = append(page.LeftOut, assets.LeftOut...)
	page.Total = page.Banks + page.Kept
	page.Have, page.Owed = haveAndOwed(&page)
	page.Net = page.Have - page.Owed
	return page, nil
}

// haveAndOwed parts what can be added up in the page's currency into what there is and what is owed, both above 0,
// and says of each account what is owed on it. Banks differ in the sign they give the balance of a card or a loan,
// so whatever either holds is taken as owed.
func haveAndOwed(page *model.AccountsPage) (have, owed model.Cents) {
	for i, a := range page.Accounts {
		worth := a.Worth
		debt := a.Kind == string(model.AccountCard) || a.Kind == string(model.AccountLoan)
		if debt {
			// It is in no total, so it has a balance and no worth.
			if worth = a.Converted; worth == nil && a.Currency == page.Currency.Code {
				worth = a.Balance
			}
		}
		switch {
		case worth == nil:
		case debt || *worth < 0:
			owes := max(*worth, -*worth)
			page.Accounts[i].Owes = &owes
			owed += owes
		default:
			have += *worth
		}
	}
	for _, a := range page.Assets {
		if a.Why == nil && a.Worth != nil {
			have += *a.Worth
		}
	}
	return have, owed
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
	all := slices.Clone(stored)
	for _, a := range seen {
		if !leftByRenewal(a) && a.Currency != "" && a.Kind != model.AccountCard && a.Kind != model.AccountLoan {
			all = append(all, model.Asset{AssetInput: model.AssetInput{Currency: a.Currency}})
		}
	}
	return s.assetCurrency(all)
}

// leftByRenewal says that a bank's renewal left the account out, so that it is read no more. As in Settings,
// it is not listed, and the page only names it.
func leftByRenewal(a seenAccount) bool { return a.State == model.AccountNotApproved && !a.Counts }

func accountKind(a model.Account) string {
	switch {
	case a.Kind == model.AccountCard || a.Kind == model.AccountLoan:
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
	// A card or a loan is in no total, yet its balance is shown in the list's currency like the others.
	uncounted := func(why string) (model.AccountRow, error) {
		if known && in.Code != "" && in.Code != a.Currency {
			converted, rateDay, err := s.worthIn(ctx, a.Shown.Amount, model.CurrencyOf(a.Currency), in, s.money.rules.Today())
			switch {
			case err == nil:
				row.Converted, row.RateDay = &converted, rateDay
			case !errors.Is(err, model.ErrNoRate) && !errors.Is(err, errTooLarge):
				return model.AccountRow{}, err
			}
		}
		return left(why)
	}
	switch {
	case a.Kind == model.AccountCard && !never:
		return uncounted(model.WhyCard)
	case a.Kind == model.AccountLoan && !never:
		return uncounted(model.WhyLoan)
	case a.Currency == "" || in.Code == "":
		return left(model.WhyCurrencies)
	case never:
		return left(model.WhyNotRead)
	case !known:
		return left(model.WhyNoBalance)
	}
	worth, rateDay, err := s.worthIn(ctx, a.Shown.Amount, model.CurrencyOf(a.Currency), in, s.money.rules.Today())
	if errors.Is(err, model.ErrNoRate) {
		return left(model.WhyNoRate)
	}
	if errors.Is(err, errTooLarge) {
		return left(model.WhyTooLarge)
	}
	if err != nil {
		return model.AccountRow{}, err
	}
	row.Worth, row.RateDay = &worth, rateDay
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
