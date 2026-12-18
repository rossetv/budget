package rules

import (
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

const sunday = "2026-12-19 12:00" // the week of Monday 14 December is not over

// frozenDays are the periods an installation from before the list of budgets kept as single days, each without a
// budget, up to the Sunday before Monday 14 December.
func frozenDays(h *history) {
	for d := model.Date("2026-08-24"); d <= "2026-12-13"; d = d.AddDays(1) {
		h.Kept.Periods = append(h.Kept.Periods, model.KeptPeriod{First: d, Last: d, Rhythm: model.Rhythm{Every: model.Daily}, Currency: "EUR", Matched: true})
	}
}

// typedAfterTheDays is a budget typed in, which begins on the Monday after the frozen days.
func typedAfterTheDays(t *testing.T) *history {
	h := mondays(t, 15)
	frozenDays(h)
	h.Budgets = []model.BudgetItem{{First: "2026-12-14", Budget: model.Budget{Amount: 30000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}}
	return h
}

// autoAfterTheDays is the automatic budget that begins on that Monday.
func autoAfterTheDays(t *testing.T) *history {
	h := mondays(t, 15)
	frozenDays(h)
	h.Budgets = []model.BudgetItem{{First: "2026-12-14", Budget: model.Budget{Matched: true}}}
	return h
}

// autoFromTheBeginning is the one automatic budget of an installation whose finished days were kept as single days.
func autoFromTheBeginning(t *testing.T) *history {
	h := mondays(t, 15)
	frozenDays(h)
	return h
}

func singleDays(r *Rules) (n int) {
	for _, f := range figures(r) {
		if f[:10] == f[11:21] {
			n++
		}
	}
	return n
}

func changesOf(t *testing.T, h *history, e model.BudgetEdit) model.BudgetOutlook {
	t.Helper()
	o, err := h.asOf(sunday).Outlook(e)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestDaysFrozenWithoutABudgetBecomeThePeriodsOfTheBudgetThatNowCoversThem(t *testing.T) {
	ten := model.Date("2026-10-05") // ten weeks before the Monday
	for _, c := range []struct {
		name    string
		h       func(*testing.T) *history
		edit    model.BudgetEdit
		changes int
		singles int // left outside the stretch
	}{
		{"typed, first day moved back", typedAfterTheDays, changing("2026-12-14", byHand(ten, 30000, model.Weekly)), 70, 42},
		{"typed, made automatic", typedAfterTheDays, changing("2026-12-14", model.BudgetInput{First: ten, Matched: true}), 71, 42},
		{"typed, another added over the stretch", typedAfterTheDays, adding(byHand(ten, 20000, model.Weekly)), 70, 42},
		{"typed, another added before it", typedAfterTheDays, adding(byHand("2026-09-07", 20000, model.Weekly)), 98, 14},
		{"automatic from the beginning, first day moved back", autoFromTheBeginning, changing("", model.BudgetInput{First: ten, Matched: true}), 112, 0},
		{"automatic from the beginning, saved as it is", autoFromTheBeginning, changing("", model.BudgetInput{Matched: true}), 112, 0},
		{"automatic, first day moved back", autoAfterTheDays, changing("2026-12-14", model.BudgetInput{First: ten, Matched: true}), 70, 42},
		{"automatic, the earlier budget saved as it is", autoAfterTheDays, changing("", model.BudgetInput{Matched: true}), 112, 0},
	} {
		h := c.h(t)
		if o := changesOf(t, h, c.edit); o.Changes != c.changes || o.Span == nil || o.Span.To != "2026-12-13" && o.Span.To != "2026-12-20" {
			t.Errorf("%s: outlook %+v", c.name, o)
		}
		r := h.edit(sunday, c.edit)
		if got := singleDays(r); got != c.singles {
			t.Errorf("%s: %d single days are left, want %d", c.name, got, c.singles)
		}
	}
}

func TestNothingChangesInTheDaysWhenOnlyTheAmountOfTheBudgetAfterThemDoes(t *testing.T) {
	h := typedAfterTheDays(t)
	before := figures(h.asOf(sunday))
	e := changing("2026-12-14", byHand("2026-12-14", 40000, model.Weekly))
	if o := changesOf(t, h, e); o.Changes != 1 || *o.Span != (model.Span{From: "2026-12-14", To: "2026-12-20"}) {
		t.Errorf("outlook %+v", o)
	}
	same(t, "the days", figures(h.edit(sunday, e))[:112], before[:112])
}

func TestTheDaysFrozenWithoutABudgetShowNoAmountInTheList(t *testing.T) {
	for name, h := range map[string]*history{"typed": typedAfterTheDays(t), "automatic": autoAfterTheDays(t)} {
		list := h.asOf(sunday).Budgets().Entries
		earlier := list[len(list)-1]
		if earlier.Phase != model.BudgetEarlier || earlier.Amount != nil || earlier.Source != "" || earlier.Every != model.Daily {
			t.Errorf("%s: the row for the days is %+v", name, earlier)
		}
	}
}

// Weeks frozen with their amounts stay as they were when only the first day of their automatic budget moves.
func TestFrozenWeeksOfAnAutomaticBudgetKeepTheirAmountsWhenItsFirstDayMovesTwice(t *testing.T) {
	h := mondays(t, 15)
	amount := model.Cents(99900)
	for i := range 14 {
		first := model.Date("2026-09-07").AddDays(7 * i)
		h.Kept.Periods = append(h.Kept.Periods, model.KeptPeriod{First: first, Last: first.AddDays(6), Rhythm: model.DefaultRhythm, Budget: &amount, Currency: "EUR", Matched: true})
	}
	week := func(r *Rules, first model.Date) string {
		for _, f := range figures(r) {
			if f[:10] == string(first) {
				return f
			}
		}
		return ""
	}
	const kept = "2026-11-16 2026-11-22 week true 99900 0 99900"
	r := h.edit(sunday, changing("", model.BudgetInput{First: "2026-10-05", Matched: true}))
	if got := week(r, "2026-11-16"); got != kept {
		t.Errorf("moved back: %q", got)
	}
	r = h.edit(sunday, changing("2026-10-05", model.BudgetInput{First: "2026-11-02", Matched: true}))
	if got := week(r, "2026-11-16"); got != kept {
		t.Errorf("moved later: %q", got)
	}
	if got := week(r, "2026-10-12"); strings.Contains(got, "99900") {
		t.Errorf("a week before the budget still has its amount: %q", got)
	}
}

func TestTheRowOfDaysKeptWithoutABudgetClaimsNoAmountAfterWeeksJoinThem(t *testing.T) {
	h := typedAfterTheDays(t)
	h.edit(sunday, adding(byHand("2026-10-05", 30000, model.Weekly)))
	h.edit(sunday, removing("2026-10-05"))
	list := h.asOf(sunday).Budgets().Entries
	earlier := list[len(list)-1]
	if earlier.Phase != model.BudgetEarlier || earlier.Amount != nil || earlier.Source != "" || earlier.Every != model.Daily {
		t.Errorf("the row for the days is %+v", earlier)
	}
}

// typedWithoutTransfer is the typed weekly budget after the frozen days where no transfer is recognised.
func typedWithoutTransfer(t *testing.T) *history {
	h := newHistory(t)
	frozenDays(h)
	h.Budgets = []model.BudgetItem{{First: "2026-12-14", Budget: model.Budget{Amount: 30000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}}
	return h
}

func TestTheWeekOfATypedBudgetStaysAWeekWhenMadeAutomaticWithoutATransfer(t *testing.T) {
	h := typedWithoutTransfer(t)
	before := figures(h.asOf(sunday))
	if last := before[len(before)-1]; !strings.HasPrefix(last, "2026-12-14 2026-12-20 week") {
		t.Fatalf("right after the update the last period is %q", last)
	}
	after := figures(h.edit(sunday, changing("2026-12-14", model.BudgetInput{First: "2026-12-14", Matched: true})))
	if last := after[len(after)-1]; !strings.HasPrefix(last, "2026-12-14 2026-12-20 week") {
		t.Errorf("this week is %q", last)
	}
}

func TestDaysStayDaysWhenATypedBudgetAfterThemIsNotInTheCountedCurrency(t *testing.T) {
	h := typedWithoutTransfer(t)
	h.Budgets[0].Currency = "USD"
	got := figures(h.asOf(sunday))
	if last := got[len(got)-1]; !strings.HasPrefix(last, "2026-12-19 2026-12-19 day") {
		t.Errorf("today is %q, the days before it were kept as single days", last)
	}
}
