package main

import (
	"errors"
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// sharesPage is the page of the named holding as the person gets it.
func (s shown) sharesPage(email, name string) model.HoldingPage {
	s.t.Helper()
	_, list := s.owned(email)
	i := slices.IndexFunc(list.Assets, func(a model.AssetRow) bool { return a.Name == name })
	if i < 0 {
		s.t.Fatalf("%s does not see %s", email, name)
	}
	page, err := s.h.view.Holding(s.t.Context(), s.person(email), list.Assets[i].ID)
	if err != nil {
		s.t.Fatal(err)
	}
	return page
}

// aYearOfCloses says that the page's history is there and reaches a year back.
func (s shown) aYearOfCloses(page model.HoldingPage) {
	s.t.Helper()
	s.is(page.Asset.Name+"'s history is there", page.History == model.HistoryReady && len(page.Closes) > 0 && page.Closes[0].Day <= s.h.daysAgo(365))
}

func showsSharesHistory(s shown) {
	page := s.sharesPage(alex, "Example World ETF")
	s.aYearOfCloses(page)
	own := page.Own
	if own == nil || own.Count == nil {
		s.t.Fatalf("Alex gets %+v", own)
	}
	s.is("some units have no date", own.Undated == 4*unit)
	var sales, known, after, soldOut, fees, sinceCount, lately int
	for _, m := range own.Moves {
		if m.Kind == model.MoveSell {
			sales++
			if m.Made != nil {
				known++
			}
			if m.Day > own.Count.Day {
				after++
			}
			continue
		}
		if m.Left == 0 {
			soldOut++
		}
		if m.Fee > 0 {
			fees++
		}
		if m.Day > own.Count.Day {
			sinceCount++
		}
		if m.Day > s.h.daysAgo(30) {
			lately++
		}
	}
	s.is("two sales, of which one has a result", sales == 2 && known == 1 && after == 1)
	s.is("a purchase is all sold", soldOut > 0)
	s.is("a few purchases have a fee", fees > 1 && fees < 10)
	s.is("purchases since the count, one in the last month", sinceCount == 2 && lately == 1)
	s.is("three years of purchases", len(own.Moves) == 37 && own.Moves[len(own.Moves)-2].Day < s.h.daysAgo(1000))
	money := func(periods []model.SharePeriod) (n int) {
		for _, p := range periods {
			if p.Money != nil {
				n++
			}
		}
		return n
	}
	s.is("years with money", money(page.Years) >= 3)
	s.is("months with money", money(page.Months) >= 12)

	shared := s.sharesPage(sam, "Example World ETF")
	s.aYearOfCloses(shared)
	s.is("Sam has no owner's part", shared.Own == nil)
	_, err := s.h.view.Holding(s.t.Context(), s.person(jamie), page.Asset.ID)
	s.is("Jamie has no page of it", errors.Is(err, model.ErrNotFound))

	dollars := s.sharesPage(alex, "Example Bond Index Inc")
	s.aYearOfCloses(dollars)
	s.is("a share in dollars with purchases", dollars.Asset.Currency == "USD" && len(dollars.Own.Moves) == 3)
	byHand := s.sharesPage(alex, "Example Co-op Shares")
	s.is("a typed price with purchases", byHand.Asset.Symbol == "" && byHand.History == model.HistoryNone && len(byHand.Own.Moves) == 2)
	uncounted := s.sharesPage(alex, "Example Bond Fund")
	s.aYearOfCloses(uncounted)
	s.is("purchases and no count", uncounted.Own.Count == nil && uncounted.Own.Undated == 0 && uncounted.Own.Dated > 0)
}

func showsSharesFirstTime(s shown) {
	page := s.sharesPage(alex, "Example World ETF")
	s.aYearOfCloses(page)
	own := page.Own
	s.is("42 units, none with a date", own.Count != nil && own.Undated == 42*unit && own.Dated == 0 && len(own.Moves) == 0)
}

func showsSharesComing(s shown) {
	page := s.sharesPage(alex, "Example World ETF")
	s.is("the history is on its way", page.History == model.HistoryComing && len(page.Closes) == 0)
	s.is("the purchases are there", len(page.Own.Moves) == 37)
	s.is("the source is down, so that it stays so", s.h.noPrices.Load())
}
