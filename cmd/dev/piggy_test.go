package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
)

// piggyScene is the figures a piggy state has to show.
type piggyScene struct {
	daysLeft int // today included
	budget   model.Cents
	spent    model.Cents
	left     model.Cents
	extra    model.Cents
	pace     model.PaceKind // "" where the scene does not turn on it
	waits    string         // "due" or "late" while the top-up has not come
	came     []string       // the purchases that arrive with the refresh, as "name amount"
	before   *piggyBefore   // what shows until then; nil where nothing is waiting at the bank
	lastLeft *model.Cents   // what the week before left over
	limits   map[int64]model.LimitState
}

type piggyBefore struct {
	left  model.Cents
	waits string
}

func amount(c model.Cents) *model.Cents { return &c }

var piggyScenes = map[string]piggyScene{
	"piggy-thin": {daysLeft: 4, budget: 140_00, spent: 95_00, left: 45_00, extra: 500_00, pace: model.PaceUseExtra},
	"piggy-fat":  {daysLeft: 4, budget: 140_00, spent: 50_00, left: 90_00, extra: 90 * 20_00, pace: model.PaceLeft},
	"piggy-last-day": {
		daysLeft: 1, budget: 140_00, spent: 140_00, left: 0, extra: 186_40,
		came: []string{"Corner Bistro 1200"}, before: &piggyBefore{left: 12_00},
	},
	"piggy-new-life": {
		daysLeft: 7, budget: 140_00, left: 140_00, extra: 186_40, lastLeft: amount(0),
		before: &piggyBefore{left: 0, waits: "due"},
	},
	"piggy-late": {
		daysLeft: 6, budget: 140_00, left: 140_00, extra: 186_40, lastLeft: amount(0),
		before: &piggyBefore{left: 0, waits: "late"},
	},
	"piggy-over": {
		daysLeft: 5, budget: 140_00, spent: 74_50, left: 65_50, extra: 100_00,
		came: []string{"Noodle House 4450"}, before: &piggyBefore{left: 110_00},
		limits: map[int64]model.LimitState{model.CategoryEatingOut: model.LimitOver},
	},
	"piggy-refund": {
		daysLeft: 5, budget: 140_00, spent: 30_00, left: 110_00, extra: 100_00,
		came: []string{"Noodle House -4450"}, before: &piggyBefore{left: 65_50},
		limits: map[int64]model.LimitState{model.CategoryEatingOut: model.LimitOK},
	},
	"piggy-huge": {
		daysLeft: 4, budget: 250_00, spent: 168_67, left: 81_33, extra: 120_00,
		came: []string{"Lantern Books 9600"}, before: &piggyBefore{left: 177_33},
	},
	"piggy-bill": {
		daysLeft: 4, budget: 250_00, spent: 168_67, left: 81_33, extra: 120_00,
		came: []string{"Linkup Broadband 9600"}, before: &piggyBefore{left: 177_33},
	},
	"piggy-health": {
		daysLeft: 4, budget: 250_00, spent: 168_67, left: 81_33, extra: 120_00,
		came: []string{"Birch Pharmacy 9600"}, before: &piggyBefore{left: 177_33},
	},
	"piggy-near": {
		daysLeft: 4, budget: 140_00, spent: 52_00, left: 88_00, extra: 100_00,
		came: []string{"Picture House 2200"}, before: &piggyBefore{left: 110_00},
		limits: map[int64]model.LimitState{model.CategoryEntertainment: model.LimitCaution},
	},
	"piggy-fourth": {
		daysLeft: 4, budget: 140_00, spent: 15_00, left: 125_00, extra: 100_00,
		came: []string{"Copper Kettle 420"}, before: &piggyBefore{left: 129_20},
	},
	"piggy-quiet": {
		daysLeft: 2, budget: 140_00, spent: 40_00, left: 100_00, extra: 100_00,
		before: &piggyBefore{left: 100_00},
	},
	"piggy-won": {
		daysLeft: 7, budget: 140_00, left: 140_00, extra: 101_00, lastLeft: amount(41_00),
		before: &piggyBefore{left: 0, waits: "due"},
		limits: map[int64]model.LimitState{model.CategoryEatingOut: model.LimitOK},
	},
}

func init() {
	for name := range piggyScenes {
		promises[name] = piggyShows(name)
	}
}

func TestPiggyStatesShowTheirScenes(t *testing.T) {
	t.Parallel()
	for _, s := range states {
		if !strings.HasPrefix(s.name, "piggy-") {
			continue
		}
		for _, start := range []time.Time{
			time.Date(2027, time.May, 7, 12, 30, 0, 0, devbank.Zone),
			// Just after midnight in summer time, when it is still the day before in UTC.
			time.Date(2027, time.July, 6, 0, 20, 0, 0, devbank.Zone),
		} {
			t.Run(start.Format("Jan/")+s.name, func(t *testing.T) {
				t.Parallel()
				if _, ok := piggyScenes[s.name]; !ok {
					t.Fatal("no scene says what this state must show")
				}
				h := open(t, start)
				if err := s.seed(t.Context(), h); err != nil {
					t.Fatal(err)
				}
				piggyShows(s.name)(look(t, h))
			})
		}
	}
}

// piggyShows checks the figures as the page opens, has the bank asked and checks them again.
func piggyShows(name string) func(shown) {
	return func(s shown) {
		t, h, want := s.t, s.h, piggyScenes[name]
		t.Helper()
		// The program sets the clock back after seeding, and the seeding of a state read yesterday leaves it there.
		h.clock.set(h.start)
		var seen []string
		for _, p := range s.rows() {
			seen = append(seen, p.ID)
		}
		if want.before != nil {
			s.is("the page asks the bank", s.page().Due)
			now := s.page().Period.Now
			if now.BudgetLeft != want.before.left || waits(now) != want.before.waits {
				t.Errorf("before the bank is asked, %d is left and the top-up is %q", now.BudgetLeft, waits(now))
			}
			if err := h.read(t.Context()); err != nil {
				t.Fatal(err)
			}
		}

		p := s.page().Period
		got := piggyScene{
			daysLeft: s.page().Today.DaysTo(p.Next), spent: p.Spent, left: p.Now.BudgetLeft, extra: p.Now.Extra,
			waits: waits(p.Now),
		}
		if p.Budget != nil {
			got.budget = *p.Budget
		}
		if got.daysLeft != want.daysLeft || got.budget != want.budget || got.spent != want.spent ||
			got.left != want.left || got.extra != want.extra || got.waits != want.waits {
			t.Errorf("it shows %d days left, %d of %d spent, %d left, %d extra, top-up %q",
				got.daysLeft, got.spent, got.budget, got.left, got.extra, got.waits)
		}
		if want.pace != "" && (p.Now.Pace == nil || p.Now.Pace.Kind != want.pace) {
			t.Errorf("the pace is %+v", p.Now.Pace)
		}
		s.is("nothing regular is still to come", p.StillToCome == nil)
		// A shop taken for a regular payment would be ticked off instead of counted or carded.
		regular, err := h.view.Regular(t.Context(), s.as(alex))
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range slices.Concat(regular.Coming, regular.Later, regular.Stopped) {
			t.Errorf("%s is taken for a regular payment", r.Name)
		}

		var came []string
		for _, row := range s.rows() {
			if !row.TopUp && want.before != nil && !slices.Contains(seen, row.ID) && row.Date == s.page().Today {
				came = append(came, row.Name+" "+cents(row.Amount))
			}
		}
		if !slices.Equal(came, want.came) {
			t.Errorf("the refresh brought %q, not %q", came, want.came)
		}

		if want.lastLeft != nil {
			last, err := h.view.Period(t.Context(), s.as(alex), 1)
			if err != nil {
				t.Fatal(err)
			}
			if left := last.Period.LeftOver; left == nil || *left != *want.lastLeft {
				t.Errorf("the week before left over %v, not %d", left, *want.lastLeft)
			}
		}

		limits, err := h.view.Limits(t.Context(), s.as(alex))
		if err != nil {
			t.Fatal(err)
		}
		states := map[int64]model.LimitState{}
		for _, row := range limits.Rows {
			states[row.Category] = row.State
		}
		if len(states) != len(want.limits) {
			t.Errorf("the limits are %v, not %v", states, want.limits)
		}
		for category, state := range want.limits {
			if states[category] != state {
				t.Errorf("the limit of category %d is %q, not %q", category, states[category], state)
			}
		}
		piggyMore(s, name)
	}
}

// piggyMore is what a scene turns on beside the figures of the week.
func piggyMore(s shown, name string) {
	s.t.Helper()
	today := s.page().Today
	// The week's top-up is a row too.
	rows := slices.DeleteFunc(s.rows(), func(p model.Purchase) bool { return p.TopUp })
	switch name {
	case "piggy-over", "piggy-near":
		s.is("no earlier row of the week is over or near by itself", len(rows) == 2)
	case "piggy-fourth":
		visits := 0
		for _, p := range rows {
			if p.Name == "Copper Kettle" {
				visits++
			}
		}
		s.is("this is the fourth visit of the week", visits == 4)
	case "piggy-quiet":
		s.is("the last purchase was four days ago", len(rows) == 2 && rows[0].Date == today.AddDays(-4))
	case "piggy-bill":
		row, _ := s.row("Linkup Broadband")
		s.is("it is a direct debit under bills", row.Way.Kind == model.WayDebit && row.CategoryID == model.CategoryBills)
	case "piggy-health":
		row, _ := s.row("Birch Pharmacy")
		s.is("it is under health", row.CategoryID == model.CategoryHealth)
	case "piggy-huge":
		row, _ := s.row("Lantern Books")
		s.is("it is under shopping", row.CategoryID == model.CategoryShopping)
	}
}

func waits(now *model.Now) string {
	switch {
	case now.Expected == nil:
		return ""
	case now.Expected.Late:
		return "late"
	}
	return "due"
}

func cents(c model.Cents) string { return strconv.Itoa(int(c)) }
