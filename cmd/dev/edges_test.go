package main

import (
	"slices"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
)

func showsSwipeEdges(s shown) {
	page, err := s.h.view.Accounts(s.t.Context(), s.person(alex))
	if err != nil {
		s.t.Fatal(err)
	}
	rows := map[string]model.AccountRow{}
	for _, a := range page.Accounts {
		rows[a.ID] = a
	}
	card := rows[devbank.CreditCard]
	s.is("the card is 20 over and nothing is owed on it", card.Owes != nil && *card.Owes == 0 && card.Worth == nil && *card.Balance == 20_00)
	s.is("the loan alone is owed", *page.Owed == 6200_00)
	bills := rows[devbank.Bills]
	s.is("an account is 35 overdrawn", bills.Worth != nil && *bills.Worth == -35_00 && bills.Owes == nil)
	s.is("the francs have no rate and are named", rows[devbank.Francs].Why != nil && *rows[devbank.Francs].Why == model.WhyNoRate &&
		slices.ContainsFunc(page.LeftOut, func(l model.LeftOut) bool { return l.ID == devbank.Francs }))
	old := rows[devbank.Notice]
	s.is("a bank's access ended on 4 February, its account last read then", old.Trouble != nil && *old.Trouble == model.TroubleEnded &&
		model.DateOf(*old.Read) == "2027-02-04" && old.Worth != nil && *old.Worth == 3000_00)
	s.is("the other banks were read today", model.DateOf(*rows[devbank.CreditCard].Read) == "2027-02-10" && model.DateOf(*rows[devbank.Main].Read) == "2027-02-10")
	movements, err := s.h.view.AccountEntries(s.t.Context(), s.person(alex), devbank.Notice, "")
	if err != nil {
		s.t.Fatal(err)
	}
	paid := 0
	for _, e := range movements.Entries {
		if e.Date == "2027-01-02" {
			paid++
		}
	}
	s.is("what was read twice is there once", paid == 1)
	s.is("the net worth is as old as the oldest read", model.DateOf(*page.Oldest) == "2027-02-04")
}
