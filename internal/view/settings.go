package view

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

const (
	// maxShops is how many names a way is searched by.
	maxShops = 50
)

// plainSpending is a purchase or a refund of one on a way of paying, as against money in or a line that
// only moves money: only those say who holds a card.
func plainSpending(b model.Spending) bool {
	return b.Kind == model.KindPlain && b.As != model.FlowIncome
}

// ways lists the cards used since the tracking start, newest first, then those given to a member and not used,
// then direct debits, bank transfers, and everything else where it was used or given. A card used only before
// the start is left out, and older lists them.
func (s *sight) ways(spending []model.Spending) (list []model.OwnedWay, older []model.OlderWay) {
	var cards, unused []model.OwnedWay
	rows := map[model.Way]*model.OwnedWay{}
	var seenCards []model.Way
	blank := func(w model.Way) model.OwnedWay { return model.OwnedWay{Way: w, Shops: []string{}} }
	debit, transfer, other := blank(model.Way{Kind: model.WayDebit}), blank(model.Way{Kind: model.WayTransfer}), blank(model.Way{Kind: model.WayOther})
	rows[debit.Way], rows[transfer.Way], rows[other.Way] = &debit, &transfer, &other
	for _, b := range spending {
		if !plainSpending(b) {
			continue
		}
		row := rows[b.Way]
		if row == nil {
			row = &model.OwnedWay{Way: b.Way, Shops: []string{}}
			rows[b.Way] = row
			if b.Way.Kind == model.WayCard {
				seenCards = append(seenCards, b.Way)
			}
		}
		name := s.purchase(b).Name
		if row.LastUsed == "" {
			row.LastUsed, row.LastShop = b.Day(), name
			if b.Way.Kind == model.WayCard {
				row.Network = b.Card.Network
			}
		}
		if name != "" && len(row.Shops) < maxShops && !slices.Contains(row.Shops, name) {
			row.Shops = append(row.Shops, name)
		}
	}
	// Those used since the start, whatever the look-back leaves out of the given purchases.
	since := map[model.Way]bool{}
	if len(s.usedBefore) > 0 {
		for _, b := range s.money.rules.Spending() {
			if plainSpending(b) {
				since[b.Way] = true
			}
		}
	}
	older = []model.OlderWay{}
	for w, network := range s.usedBefore {
		if w.Kind == model.WayCard && !since[w] {
			older = append(older, model.OlderWay{Last4: w.Last4, Name: s.cards[w.Last4], Network: network, Person: s.owner(w)})
		}
	}
	slices.SortFunc(older, func(a, b model.OlderWay) int { return cmp.Compare(a.Last4, b.Last4) })
	for _, w := range seenCards {
		cards = append(cards, *rows[w])
	}
	for w := range s.owners {
		if _, seen := rows[w]; w.Kind == model.WayCard && !seen && (!hasKey(s.usedBefore, w) || since[w]) {
			unused = append(unused, blank(w))
		}
	}
	slices.SortFunc(unused, func(a, b model.OwnedWay) int { return cmp.Compare(a.Last4, b.Last4) })
	all := slices.Concat(cards, unused, []model.OwnedWay{debit, transfer})
	if _, given := s.owners[other.Way]; given || other.LastUsed != "" {
		all = append(all, other)
	}
	for i := range all {
		all[i].Person = s.owner(all[i].Way)
		all[i].Name = s.cards[all[i].Last4]
	}
	return all, older
}

func (s *sight) settings() model.Settings {
	ways, older := s.ways(s.money.everything())
	out := model.Settings{
		Budget:     s.money.rules.Budget(),
		Banks:      []model.BankStatus{},
		People:     []model.PersonDetail{},
		Ways:       ways,
		OlderWays:  older,
		TrackFrom:  s.ledger.Installation.TrackFrom,
		Budgets:    s.money.rules.Budgets(),
		Categories: s.categoryList(),
	}
	if out.Budgets.Entries == nil {
		out.Budgets.Entries = []model.BudgetEntry{}
	}
	if out.Budget.Transfers == nil {
		out.Budget.Transfers = []model.RegularTransfer{}
	}
	s.nameSources(&out)
	for _, c := range s.ledger.Connections {
		out.Banks = append(out.Banks, s.bank(c))
	}
	for _, p := range s.people {
		out.People = append(out.People, detail(p))
	}
	return out
}

// LosesTransfer says nothing of a choice that the save refuses for an account not everyone sees, so that nobody
// learns from it what goes on in one.
func (v *View) LosesTransfer(ctx context.Context, counting []string) (bool, error) {
	people, err := v.store.People(ctx)
	if err != nil {
		return false, err
	}
	l, at, err := v.ledger(ctx)
	if err != nil {
		return false, err
	}
	for _, a := range l.Accounts {
		hidden := func(p model.Person) bool { return !maySee(a, p.ID) }
		if slices.Contains(counting, a.Hash) && a.Owner != people[0].ID && slices.ContainsFunc(people, hidden) {
			return false, nil
		}
	}
	return len(counting) > 0 && rules.LosesTransfer(l, at, counting), nil
}

func (v *View) LosesTransferWithout(ctx context.Context, connection int64) (bool, error) {
	gone, err := v.store.Leaving(ctx, connection)
	if err != nil {
		return false, err
	}
	l, err := v.store.Ledger(ctx)
	if err != nil {
		return false, err
	}
	var left []string
	for _, a := range l.Accounts {
		if a.Counts && !slices.Contains(gone, a.Hash) {
			left = append(left, a.Hash)
		}
	}
	return v.LosesTransfer(ctx, left)
}

// translateEarlier gives each earlier budget its amount at the rate of the first period it was used in.
func (s *sight) translateEarlier(ctx context.Context, entries []model.BudgetEntry) error {
	rules := s.money.rules
	for i := range entries {
		e := &entries[i]
		if e.Phase != model.BudgetEarlier || e.Amount == nil || e.Currency.Code != rules.Currency().Code {
			continue
		}
		// The first day it was used: what is before the tracking start or the first period is not.
		day := e.First
		for _, start := range []model.Date{s.ledger.Installation.TrackFrom, rules.Frame(rules.Oldest()).First} {
			if start > day && start <= e.Last {
				day = start
			}
		}
		if day == "" {
			day = e.Last
		}
		c, err := s.conversion(ctx, s.rateDay(day))
		if err != nil {
			return err
		}
		if c.active() {
			e.Translated, e.Rate = c.maybe(e.Amount), c.line
		}
	}
	return nil
}

// nameSources says the owner's name for an account money came from, to who may see it, and else its own name
// without what the pages show apart. The rules compare the bank's words alone, so it is put in here.
func (s *sight) nameSources(out *model.Settings) {
	name := func(hash string, from *string) {
		if i := slices.IndexFunc(s.ledger.Accounts, func(a model.Account) bool { return a.Hash == hash }); i >= 0 {
			a := s.ledger.Accounts[i]
			short := *from
			switch {
			case short == "":
			case s.visible[hash]:
				short = s.short(a)
			default:
				// The statement's words, as the account's own name is not for this person.
				a.Name = short
				short = shortName(a)
			}
			*from, _ = s.called(a, short)
		}
	}
	for i := range out.Budget.Transfers {
		name(out.Budget.Transfers[i].Account, &out.Budget.Transfers[i].From)
	}
	for i := range out.Budgets.Entries {
		name(out.Budgets.Entries[i].Account, &out.Budgets.Entries[i].Source)
	}
	for _, e := range []*model.BudgetEntry{out.Budgets.Current, out.Budgets.Next} {
		if e != nil {
			name(e.Account, &e.Source)
		}
	}
}

// bank lists the accounts read through a connection, but not one that a renewal left out and that does not count.
// Of those it gives another's as Gone.
func (s *sight) bank(c model.Connection) model.BankStatus {
	out := model.BankStatus{
		ID: c.ID, BankID: c.Bank, Connected: c.Connected(s.at), AccessEnds: s.accessEnds(c), Accounts: []model.AccountChoice{},
		Gone: []model.GoneAccount{},
	}
	var reads, counted []time.Time
	for _, a := range s.ledger.Accounts {
		if a.Connection != c.ID {
			continue
		}
		if a.State == model.AccountNotApproved && !a.Counts {
			if a.Owner != s.people[0].ID {
				name, _ := s.called(a, a.Name)
				out.Gone = append(out.Gone, model.GoneAccount{Name: name, Owner: a.Owner})
			}
			continue
		}
		// Of another's account the admin, who alone sees Settings, gets the name as it is kept here and whose it is.
		if a.Owner != s.people[0].ID {
			name, look := s.called(a, a.Name)
			out.Accounts = append(out.Accounts, model.AccountChoice{ID: a.Hash, Name: name, AccountLook: look, Counts: a.Counts, Owner: a.Owner})
			if a.Counts {
				counted = append(counted, a.BalanceRead)
			}
			continue
		}
		name, look := s.called(a, s.short(a))
		out.Accounts = append(out.Accounts, model.AccountChoice{
			ID: a.Hash, Name: name, AccountLook: look, Kind: model.AccountKind(accountKind(a)), Ending: a.Ending(),
			Currency: a.Currency, State: a.State, Counts: a.Counts,
		})
		// No balance was kept for an account that did not count, so it says when its entries were read.
		reads = append(reads, a.LastRead)
		if a.Counts {
			counted = append(counted, a.BalanceRead)
		}
	}
	if len(counted) > 0 {
		reads = counted
	}
	if len(reads) > 0 {
		out.Updated = s.updated(slices.MinFunc(reads, time.Time.Compare))
	}
	return out
}

func (s *sight) setupStep() model.SetupStep {
	l := s.ledger
	switch {
	case s.people[0].Name == "":
		return model.SetupAdmin
	case l.Installation.SetUp:
		return model.SetupDone
	case l.Installation.Bank == model.BankID{} && len(l.Connections) == 0:
		return model.SetupPeople
	case !slices.ContainsFunc(l.Connections, func(c model.Connection) bool { return c.Connected(s.at) }):
		return model.SetupBank
	case len(s.counting()) == 0:
		return model.SetupAccounts
	case !l.Installation.TrackingAsked:
		return model.SetupTracking
	}
	return model.SetupBudget
}

func hasKey[K comparable, V any](m map[K]V, k K) bool {
	_, ok := m[k]
	return ok
}
