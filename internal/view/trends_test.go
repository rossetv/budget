package view

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func (h *home) trends(p model.Person, by model.TrendBy, category int64) model.Trends {
	h.t.Helper()
	got, err := h.Trends(h.t.Context(), p, by, category)
	h.must(err)
	return got
}

func TestTrendBarsOverTheBudgetAreMarkedAndTheCurrentOneIsSoFar(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.weekly(1000)
	got := h.trends(h.alex, model.TrendWeek, 0)
	if len(got.Bars) != 8 || got.Line != model.LineBudget {
		t.Fatalf("got %d bars, line %q", len(got.Bars), got.Line)
	}
	for _, b := range got.Bars {
		if b.Line == nil || *b.Line != 1000 {
			t.Fatalf("%s line %v", b.First, b.Line)
		}
		if want := b.Total > 1000; b.Over != want {
			t.Errorf("%s total %d over %v", b.First, b.Total, b.Over)
		}
		if b.SoFar != (b.First == "2027-05-03") {
			t.Errorf("%s so far %v", b.First, b.SoFar)
		}
	}
	if !got.Bars[6].Over || got.Bars[6].Total != 1900 {
		t.Errorf("the week of 26 April: %+v", got.Bars[6])
	}
}

func TestTrendMonthsHaveNoLineWhereTheBudgetIsUnknown(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.weekly(40000)
	got := h.trends(h.alex, model.TrendMonth, 0)
	if len(got.Bars) != 5 || got.Bars[0].First != "2027-01-01" || got.Bars[0].Line != nil || got.Bars[0].Compare.Against != nil {
		t.Fatalf("january: %+v", got.Bars[0])
	}
	if l := got.Bars[1].Line; l == nil || *l != 160000 {
		t.Errorf("february line %v, want 4 weeks of 400", l)
	}
}

func TestTrendOneCategoryIsHeldAgainstTheAverageOfTheOtherFinishedPeriods(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.weekly(40000)
	got := h.trends(h.alex, model.TrendWeek, model.CategoryEatingOut)
	if got.Line != model.LineAverage {
		t.Fatalf("line %q", got.Line)
	}
	for _, b := range got.Bars {
		// 1900 over the 7 finished weeks: the line.
		if b.Over || b.Line == nil || *b.Line != 271 {
			t.Errorf("%s over %v line %v", b.First, b.Over, b.Line)
		}
	}
	spent, rest := got.Bars[6].Compare, got.Bars[0].Compare
	if spent.Against == nil || *spent.Against != 0 || spent.Diff != 1900 || len(spent.Top) != 0 {
		t.Errorf("the week it was spent: %+v", spent)
	}
	if rest.Against == nil || *rest.Against != 317 {
		t.Errorf("a week without it is held against %v, want 1900 over 6 other finished weeks", rest.Against)
	}
	if len(got.Categories) != 3 {
		t.Errorf("chips %+v", got.Categories)
	}
}

func TestTrendDifferenceUnderOneWholeUnitIsAboutTheSame(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.weekly(40000)
	jan := h.trends(h.alex, model.TrendMonth, 0).Bars[0].Compare.Top
	if len(jan) != 2 || jan[1].Name != "Uncategorised" || jan[1].Diff != 17 || !jan[1].Same {
		t.Errorf("17 cents from its average: %+v", jan)
	}
	apr := h.trends(h.alex, model.TrendMonth, 0).Bars[3].Compare.Top
	if len(apr) != 3 || apr[0].Diff != 1200 || apr[0].Same || apr[2].Diff != 217 || apr[2].Same {
		t.Errorf("april: %+v", apr)
	}
}

func TestTrendMemberSeesOnlyPeriodsWhollyInsideTheLookBack(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	h.weekly(40000)
	h.limit(h.sam, model.LookBackMonth)
	weeks := h.trends(h.sam, model.TrendWeek, model.CategoryEatingOut)
	if len(weeks.Bars) != 6 || weeks.Bars[0].First != "2027-03-29" {
		t.Fatalf("weeks %+v", weeks.Bars)
	}
	// 1900 over the 5 finished weeks shown, not the 6 the household has.
	if l := weeks.Bars[0].Line; l == nil || *l != 380 {
		t.Errorf("average %v", l)
	}
	months := h.trends(h.sam, model.TrendMonth, 0)
	if len(months.Bars) != 2 || months.Bars[0].First != "2027-04-01" {
		t.Errorf("months %+v", months.Bars)
	}
}

func TestTrendBuildsOnlyTheBudgetPeriodsTheBarsTouch(t *testing.T) {
	t.Parallel()
	h := shopped(t)
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	if s.money.rules.Oldest()+1 <= trendWeeks {
		t.Fatalf("history has only %d periods, too short to show the cut", s.money.rules.Oldest()+1)
	}
	if _, periods := s.trendSpans(model.TrendWeek); len(periods) != trendWeeks {
		t.Errorf("weeks built %d periods, want %d", len(periods), trendWeeks)
	}
	spans, periods := s.trendSpans(model.TrendMonth)
	if want := min(s.money.rules.Ago(spans[0].first), s.money.rules.Oldest()) + 1; len(periods) != want {
		t.Errorf("months built %d periods, want %d", len(periods), want)
	}
}
