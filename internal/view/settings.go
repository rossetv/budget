package view

import (
	"cmp"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const numberEnding = 4

// ways lists the cards used, newest first, then those given to a member and not used, then direct debits,
// bank transfers, and everything else where it was used or given.
func (s *sight) ways(spending []model.Spending) []model.OwnedWay {
	var cards, unused []model.OwnedWay
	debit := model.OwnedWay{Way: model.Way{Kind: model.WayDebit}}
	transfer := model.OwnedWay{Way: model.Way{Kind: model.WayTransfer}}
	other := model.OwnedWay{Way: model.Way{Kind: model.WayOther}}
	seen := map[model.Way]bool{}
	for _, b := range spending {
		if seen[b.Way] {
			continue
		}
		seen[b.Way] = true
		switch b.Way.Kind {
		case model.WayCard:
			cards = append(cards, model.OwnedWay{Way: b.Way, Network: b.Card.Network, LastUsed: b.Day()})
		case model.WayDebit:
			debit.LastUsed = b.Day()
		case model.WayTransfer:
			transfer.LastUsed = b.Day()
		case model.WayOther:
			other.LastUsed = b.Day()
		}
	}
	for w := range s.owners {
		if w.Kind == model.WayCard && !seen[w] {
			unused = append(unused, model.OwnedWay{Way: w})
		}
	}
	slices.SortFunc(unused, func(a, b model.OwnedWay) int { return cmp.Compare(a.Last4, b.Last4) })
	all := slices.Concat(cards, unused, []model.OwnedWay{debit, transfer})
	if _, given := s.owners[other.Way]; given || seen[other.Way] {
		all = append(all, other)
	}
	for i := range all {
		all[i].Person = s.owner(all[i].Way)
	}
	return all
}

func (s *sight) settings() model.Settings {
	out := model.Settings{
		Budget:   s.money.rules.Budget(),
		Banks:    []model.BankStatus{},
		TimeZone: s.ledger.Installation.TimeZone,
		People:   []model.PersonDetail{},
		Ways:     s.ways(s.money.everything()),
	}
	if out.Budget.Transfers == nil {
		out.Budget.Transfers = []model.RegularTransfer{}
	}
	for _, c := range s.ledger.Connections {
		out.Banks = append(out.Banks, s.bank(c))
	}
	for _, p := range s.people {
		out.People = append(out.People, detail(p))
	}
	return out
}

// bank lists the accounts read through a connection, but not one that a renewal left out and that does not count.
func (s *sight) bank(c model.Connection) model.BankStatus {
	out := model.BankStatus{
		ID: c.ID, BankID: c.Bank, Connected: c.Connected(s.at), AccessEnds: s.accessEnds(c), Accounts: []model.AccountChoice{},
	}
	var reads, counted []time.Time
	for _, a := range s.ledger.Accounts {
		if a.Connection != c.ID || a.State == model.AccountNotApproved && !a.Counts {
			continue
		}
		number := a.Number()
		out.Accounts = append(out.Accounts, model.AccountChoice{
			ID: a.Hash, Name: a.Name, Kind: a.Kind, Ending: number[max(0, len(number)-numberEnding):],
			Currency: a.Currency, State: a.State, Counts: a.Counts,
		})
		reads = append(reads, a.BalanceRead)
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
	}
	return model.SetupBudget
}
