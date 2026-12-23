package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/prices"
)

func TestThePretendPriceHistoryIsOneLineThatEndsAtTheLatestPrice(t *testing.T) {
	t.Parallel()
	h := &household{clock: &clock{}}
	h.clock.hold(time.Date(2027, 2, 10, 12, 0, 0, 0, time.UTC))
	srv := httptest.NewServer(http.HandlerFunc(h.quotes))
	t.Cleanup(srv.Close)
	src := prices.NewSource(srv.URL)
	fetch := func(series func(context.Context, string, string, string, time.Time) ([]prices.Close, error)) []prices.Close {
		t.Helper()
		got, err := series(t.Context(), priceKey, "EXBF.AMS", "EUR", h.clock.now())
		if err != nil {
			t.Fatal(err)
		}
		if last := got[len(got)-1]; last.Day != "2027-02-09" || last.Price != 138_200_000 {
			t.Errorf("a series ends at %+v", last)
		}
		return got
	}
	days := fetch(src.DailySeries)
	if len(days) != 100 || days[0].Price == days[99].Price {
		t.Errorf("daily has %d closes from %+v", len(days), days[0])
	}
	daily := map[model.Date]int64{}
	for _, c := range days {
		daily[c.Day] = c.Price
	}
	for _, got := range [][]prices.Close{fetch(src.Weekly), fetch(src.Monthly)} {
		if got[0].Day > "2020-03-31" {
			t.Errorf("a long series begins only at %s", got[0].Day)
		}
		shared := 0
		for _, c := range got {
			if price, ok := daily[c.Day]; ok {
				shared++
				if price != c.Price {
					t.Errorf("%s is %d daily and %d here", c.Day, price, c.Price)
				}
			}
		}
		if shared < 4 {
			t.Errorf("only %d days shared with the daily closes", shared)
		}
	}
}
