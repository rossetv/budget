package rules

import (
	"slices"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// LosesTransfer says whether the budget, now or one that begins later, would no longer follow the transfer it
// follows if the accounts in counting were those that count: it would have none then, or another one.
func LosesTransfer(l model.Ledger, now time.Time, counting []string) bool {
	if !l.Installation.SetUp {
		return false
	}
	r := New(l, now)
	items := slices.DeleteFunc(slices.Clone(r.items[max(r.itemOn(r.today), 0):]), func(b model.BudgetItem) bool { return !b.Matched })
	if len(items) == 0 {
		return false
	}
	// The moves known now are saved with the change, and stay moves after it.
	l.Kept.Moves = slices.Concat(l.Kept.Moves, r.moves)
	var counted []string
	for _, a := range l.Accounts {
		if a.Counts {
			counted = append(counted, a.Hash)
		}
	}
	// Both are taken as once every account in them has been read, as one that counts since a moment ago was not.
	before, after := r.counting(l, now, counted), r.counting(l, now, counting)
	return slices.ContainsFunc(items, func(b model.BudgetItem) bool {
		chain, topUps, ok := before.followed(b)
		if !ok || len(topUps) == 0 {
			return false
		}
		then, topUpsThen, ok := after.followed(b)
		if !ok {
			return true
		}
		was, is := chain[len(chain)-1], then[len(then)-1]
		last := topUps[len(topUps)-1]
		// It may go on by name while what it brings goes to an account that does not count.
		return was.source != is.source || was.Every != is.Every ||
			!slices.ContainsFunc(topUpsThen, func(t topUp) bool { return t.day == last.day && t.amount == last.amount })
	})
}

// counting is these rules with the payments that come into other accounts than those that count now.
func (r *Rules) counting(l model.Ledger, now time.Time, counting []string) *Rules {
	l.Accounts = slices.Clone(l.Accounts)
	accounts, unread := map[string]model.Account{}, map[string]bool{}
	for i := range l.Accounts {
		a := &l.Accounts[i]
		// One that does not count has been read too, but only its traces are here.
		hadEntries := a.InFigures()
		a.Counts = slices.Contains(counting, a.Hash)
		if a.Counts && !hadEntries {
			unread[a.Hash] = true
			a.LastRead, a.BalanceRead = now, now
		}
		accounts[a.Hash] = *a
	}
	// Every number a trace could name on its other side.
	numbers := map[string]bool{}
	for _, a := range l.Accounts {
		numbers[a.Number()] = true
	}
	for _, e := range l.Entries {
		numbers[r.sorter.otherSide(e).Number()] = true
	}
	marks := map[string]string{}
	for hash := range unread {
		for number := range numbers {
			if number != "" {
				marks[model.MarkNumber(hash, number)] = number
			}
		}
	}
	l.Entries = slices.DeleteFunc(slices.Clone(l.Entries), func(e model.Entry) bool { return !accounts[e.Account].Counts })
	var traces []model.Trace
	for _, t := range l.Traces {
		if unread[t.Account] {
			l.Entries = append(l.Entries, entryOf(t, accounts[t.Account].Holder, marks[t.Other]))
		} else {
			traces = append(traces, t)
		}
	}
	l.Traces = traces
	then := *r
	then.sorter = newSorter(l, r.currency.Code)
	all, _ := then.sorter.sort(l, now.Location())
	then.payments = newPayments(then.sorter.arrivals(all, r.today), r.today)
	return &then
}

// entryOf is a trace as the entry its account's next read gives, as far as a trace tells.
func entryOf(t model.Trace, holder, number string) model.Entry {
	e := model.Entry{Account: t.Account, Key: t.Key, Reference: t.Reference, Status: model.StatusBooked, Credit: t.Credit,
		Amount: t.Amount, Currency: t.Currency, Kind: model.EntryTransfer, BookingDate: t.BookingDate, TransactionDate: t.Day}
	party := model.Party{IBAN: number}
	switch {
	case number == "" && (t.Named == model.NamedSomeone || t.Other != ""):
		// Whom it does not tell is still another than the owner's accounts and the payers known.
		party.Name = strings.TrimSpace("unknown " + t.Other)
	case t.Named == model.NamedOwner:
		party.Name = holder
	}
	if t.Credit {
		e.Debtor = party
	} else {
		e.Creditor = party
	}
	return e
}
