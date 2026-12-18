package rules

import (
	"fmt"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// upgraded is an installation from before there was a list of budgets: €450 matched every Monday, then €1,800 a
// month set by hand from 25 October, and from 30 November matched again, which is the one budget in the list.
func upgraded(t *testing.T) *history {
	h := mondays(t, 15)
	week, month := model.Rhythm{Every: model.Weekly, Day: 1}, model.Rhythm{Every: model.Monthly, Day: 25}
	weekly, monthly := model.Cents(45000), model.Cents(180000)
	for i := range 7 {
		first := model.Date("2026-09-07").AddDays(7 * i)
		h.Kept.Periods = append(h.Kept.Periods, model.KeptPeriod{First: first, Last: first.AddDays(6), Rhythm: week, Budget: &weekly, Currency: "EUR", Matched: true})
	}
	h.Kept.Periods[4].Budget = nil
	h.Kept.Periods[6].Last = "2026-10-24"
	h.Kept.Periods = append(h.Kept.Periods,
		model.KeptPeriod{First: "2026-10-25", Last: "2026-11-24", Rhythm: month, Budget: &monthly, Currency: "EUR"},
		model.KeptPeriod{First: "2026-11-25", Last: "2026-11-29", Rhythm: month, Budget: &monthly, Currency: "EUR"},
	)
	h.Budgets[0].First = "2026-11-30"
	for _, p := range []struct {
		at     string
		amount model.Cents
	}{
		{"2026-08-26 12:00", 1100}, {"2026-09-13 23:30", 2200}, {"2026-10-24 12:00", 3300}, {"2026-10-25 00:30", 4400},
		{"2026-11-24 12:00", 190000}, {"2026-11-29 12:00", 6600}, {"2026-11-30 12:00", 7700}, {"2026-12-15 12:00", 8800},
	} {
		h.buy(p.at, p.amount)
	}
	h.balance(50000)
	return h
}

// The figures were worked out by the version that had one budget and the kept periods, from the same data.
func TestAnInstallationShowsTheSameAfterTheUpdateAsBefore(t *testing.T) {
	h := upgraded(t)
	want := []string{
		"2026-08-24 2026-08-30 week false - 1100 -",
		"2026-08-31 2026-09-06 week false - 0 -",
		"2026-09-07 2026-09-13 week true 45000 2200 42800",
		"2026-09-14 2026-09-20 week true 45000 0 45000",
		"2026-09-21 2026-09-27 week true 45000 0 45000",
		"2026-09-28 2026-10-04 week true 45000 0 45000",
		"2026-10-05 2026-10-11 week true - 0 -",
		"2026-10-12 2026-10-18 week true 45000 0 45000",
		"2026-10-19 2026-10-24 week true 45000 7700 37300",
		"2026-10-25 2026-11-24 month false 180000 190000 -10000",
		"2026-11-25 2026-11-29 month false 180000 6600 173400",
		"2026-11-30 2026-12-06 week true 45000 7700 37300",
		"2026-12-07 2026-12-13 week true 45000 0 45000",
		"2026-12-14 2026-12-20 week true 45000 8800 -",
	}
	r := h.asOf("2026-12-16 12:00")
	if got := figures(r); !slices.Equal(got, want) {
		t.Errorf("the periods are\n%q, want\n%q", got, want)
	}
	if now := r.Now(); now.Balance != 50000 || now.BudgetLeft != 36200 || now.Extra != 13800 || *now.Pace != (model.Pace{Kind: model.PaceLeft, Amount: 38267}) {
		t.Errorf("now %+v, pace %+v", now, now.Pace)
	}
	if s := r.Budget(); !s.Matched || *s.Amount != 45000 || s.Rhythm != model.DefaultRhythm || len(s.Transfers) != 1 || !s.Transfers[0].InUse || !s.Transfers[0].Choice {
		t.Errorf("status %+v", s)
	}
}

// The kept weeks begin on Fridays and the transfer comes on Mondays, so that neither days nor budgets line up.
func TestAnInstallationWhoseTransferChangedDaysShowsTheSameAfterTheUpdate(t *testing.T) {
	h := mondays(t, 8)
	h.buy("2026-08-26 12:00", 1100)
	for _, first := range []model.Date{"2026-10-02", "2026-10-09"} {
		h.Kept.Periods = append(h.Kept.Periods, model.KeptPeriod{First: first, Last: first.AddDays(6), Rhythm: model.Rhythm{Every: model.Weekly, Day: 5}, Currency: "EUR"})
	}
	h.Budgets[0].First = "2026-10-16"
	same(t, "the periods", figures(h.asOf("2026-10-28 12:00")), []string{
		"2026-08-21 2026-08-27 week false - 1100 -",
		"2026-08-28 2026-09-03 week false - 0 -",
		"2026-09-04 2026-09-10 week false - 0 -",
		"2026-09-11 2026-09-17 week false - 0 -",
		"2026-09-18 2026-09-24 week false - 0 -",
		"2026-09-25 2026-10-01 week false - 0 -",
		"2026-10-02 2026-10-08 week false - 0 -",
		"2026-10-09 2026-10-15 week false - 0 -",
		"2026-10-16 2026-10-18 week true - 0 -",
		"2026-10-19 2026-10-25 week true 45000 0 45000",
		"2026-10-26 2026-11-01 week true 45000 0 -",
	})
}

// figures writes every period out, the oldest first: its days, length, whether it is matched, budget, spending and rest.
func figures(r *Rules) []string {
	number := func(c *model.Cents) string {
		if c == nil {
			return "-"
		}
		return fmt.Sprint(*c)
	}
	var out []string
	for ago := r.Oldest(); ago >= 0; ago-- {
		p := r.Period(ago)
		out = append(out, fmt.Sprintf("%s %s %s %v %s %d %s", p.First, p.Last, p.Every, p.TopUp, number(p.Budget), p.Spent, number(p.LeftOver)))
	}
	return out
}
