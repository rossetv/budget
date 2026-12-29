package main

import (
	"slices"

	"github.com/rossetv/budget/internal/model"
)

func showsSwipeCharts(s shown) {
	showsSwipe(s)
	ctx, admin := s.t.Context(), s.person(alex)
	page, err := s.h.view.Accounts(ctx, admin)
	if err != nil {
		s.t.Fatal(err)
	}
	holding := func(name string) model.HoldingPage {
		for _, a := range page.Assets {
			if a.Name == name {
				h, err := s.h.view.Holding(ctx, admin, a.ID)
				if err != nil {
					s.t.Fatal(err)
				}
				return h
			}
		}
		s.t.Fatalf("there is no %s", name)
		return model.HoldingPage{}
	}

	split := holding(splitFund.Name)
	s.is("the split is one day of the price", split.History == model.HistoryReady && slices.Equal(split.Jumps, []model.Date{splitOn}))
	before := func(m model.OwnMove) bool { return m.Kind == model.MoveBuy && m.Day < splitOn }
	after := func(m model.OwnMove) bool { return m.Kind == model.MoveBuy && m.Day > splitOn }
	s.is("with purchases on both sides", slices.ContainsFunc(split.Own.Moves, before) && slices.ContainsFunc(split.Own.Moves, after))
	s.is("and no gain across it", split.Own.Grown == nil && split.Own.Made == nil)

	holed := holding(holedIndex.Name).Closes
	widest := 0
	for i := 1; i < len(holed); i++ {
		widest = max(widest, holed[i-1].Day.DaysTo(holed[i].Day))
	}
	s.is("five weeks have no close", widest > 5*7 && widest < 6*7)
	s.is("one close alone", len(holding(newShare.Name).Closes) == 1)

	late := holding(lateTrust.Name)
	s.is("a purchase after the last close", late.Own.Moves[0].Day > late.Closes[len(late.Closes)-1].Day)

	typo := holding(typoFund.Name)
	highest := model.Micros(0)
	for _, c := range typo.Closes {
		highest = max(highest, c.Price)
	}
	s.is("a price typed ten times too high", slices.ContainsFunc(typo.Own.Moves, func(m model.OwnMove) bool { return m.Price > 5*highest }))
}
