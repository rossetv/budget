package planner

import (
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// Days end at 9999-12-31, the last one that can be written.
func TestDueTimesAtTheLastDayThatCanBeWritten(t *testing.T) {
	t.Parallel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, l := range []Line{
			{Every: model.EveryWeek, Weekday: 5},
			{Every: model.EveryTwoWeeks, Start: "9999-12-03"},
			{Every: model.EveryMonth, Monthday: 31},
			{Every: model.EveryThreeMonths, Start: "9999-09-01"},
			{Every: model.EveryYear, Start: "9999-12-01"},
		} {
			l.Due("9999-12-01", "9999-12-31")
			l.Window("9999-12-31")
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("no due times in time")
	}
}
