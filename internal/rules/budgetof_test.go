package rules

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestFrameIsPeriodWithoutItsSpending(t *testing.T) {
	frozen := func() *history {
		h := usual(t)
		amount := model.Cents(30000)
		h.Kept.Periods = append(h.Kept.Periods, model.KeptPeriod{First: "2026-03-02", Last: "2026-03-08", Rhythm: model.DefaultRhythm, Budget: &amount, Currency: "EUR"})
		return h
	}
	changed := func() *history {
		h := newHistory(t)
		h.weekly(firstWednesday, "07:10", 45000, 45000)
		h.weekly("2026-03-18", "07:10", 20000, 20000)
		return h
	}
	saving := newSaver(t)
	saving.goal(52000, "2026-03-09", 2000)
	cases := map[string]*saver{"weekly": {history: usual(t)}, "frozen": {history: frozen()}, "changed mid-period": {history: changed()},
		"nothing stored": {history: newHistory(t)}, "saving for a goal": saving}
	for name, h := range cases {
		h.buy("2026-03-24 12:00", 48100)
		r := h.on("2026-03-26 12:00")
		for ago := -1; ago <= r.Oldest()+1; ago++ {
			want := r.Period(ago)
			want.Spent, want.LeftOver = 0, nil
			got := r.Frame(ago)
			if got.Period != want.Period || got.Saving != want.Saving || (got.Budget == nil) != (want.Budget == nil) || got.Budget != nil && *got.Budget != *want.Budget || got.Spent != 0 || got.LeftOver != nil {
				t.Errorf("%s, ago %d: got %+v, want %+v", name, ago, got, want)
			}
		}
	}
}

func TestLengthIsTheWholePeriodWhateverCutItShort(t *testing.T) {
	r := usual(t).asOf("2026-03-26 12:00")
	for ago := 0; ago <= r.Oldest(); ago++ {
		if got := r.Length(ago); got != 7 {
			t.Errorf("ago %d: %d days", ago, got)
		}
	}
	if got := r.Length(-1) + r.Length(r.Oldest()+1); got != 0 {
		t.Errorf("outside the periods: %d", got)
	}
}
