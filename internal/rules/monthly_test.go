package rules

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func monthWeek(first, last model.Date, budget *model.Cents) model.PeriodSum {
	return model.PeriodSum{Period: model.Period{First: first, Last: last}, Budget: budget}
}

func budgetOf(c model.Cents) *model.Cents { return &c }

func sevenDays(int) int { return 7 }

func TestMonthlyBudgetSharesAPeriodAcrossTwoMonthsAndTakesTheRestAtTodaysBudget(t *testing.T) {
	t.Parallel()
	periods := []model.PeriodSum{ // newest first
		monthWeek("2027-04-12", "2027-04-18", budgetOf(700)),
		monthWeek("2027-04-05", "2027-04-11", budgetOf(700)),
		monthWeek("2027-03-29", "2027-04-04", budgetOf(700)),
	}
	got := MonthlyBudget(periods, sevenDays, "2027-04-01", "2027-04-30")
	// 4 days of the first period, two whole ones, and 12 days after the current one at 100 a day.
	if got == nil || *got != 400+700+700+1200 {
		t.Errorf("got %v, want 3000", got)
	}
}

func TestMonthlyBudgetIsUnknownWhenAnyPartHasNoBudget(t *testing.T) {
	t.Parallel()
	periods := []model.PeriodSum{
		monthWeek("2027-04-12", "2027-04-18", budgetOf(700)),
		monthWeek("2027-04-05", "2027-04-11", nil),
		monthWeek("2027-03-29", "2027-04-04", budgetOf(700)),
	}
	if got := MonthlyBudget(periods, sevenDays, "2027-04-01", "2027-04-30"); got != nil {
		t.Errorf("a period without a budget gives %d", *got)
	}
	if got := MonthlyBudget(periods, sevenDays, "2027-03-01", "2027-03-31"); got != nil {
		t.Errorf("a month that starts before the oldest period gives %d", *got)
	}
	current := []model.PeriodSum{monthWeek("2027-04-12", "2027-04-18", nil)}
	if got := MonthlyBudget(current, sevenDays, "2027-04-12", "2027-04-30"); got != nil {
		t.Errorf("the rest of the month without a current budget gives %d", *got)
	}
}
