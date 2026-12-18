// Package fx keeps the exchange rates: it fills the store from the public source and gives rates from it.
package fx

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	rangeDays = 400
	pace      = time.Second
	daily     = 24 * time.Hour
	retryMin  = time.Minute
	retryMax  = time.Hour
	// the wish for rates is looked at again after this many days asked for
	recheck = 50
	// Rate looks back over at most this many kept days for a currency a day lacks.
	lookBack = 7
	// a sweep stops after this many failures in a row: the source is down or refuses.
	giveUp = 3
	// a recent day answered without rates is asked again, as the bank may publish it later.
	recent = 7
)

// Service is a model.Rates.
type Service struct {
	store model.Store
	src   *source
	today func() model.Date
	wake  chan struct{}
	log   *slog.Logger

	// pace and retry are fields so that tests need not wait.
	pace, retryMin time.Duration
}

var _ model.Rates = (*Service)(nil)

// New makes the service. base is the source's address, DefaultBase for the real one; today gives the
// household's today. Nothing is fetched until Run.
func New(store model.Store, base string, today func() model.Date, log *slog.Logger) *Service {
	return &Service{
		store: store, src: newSource(base), today: today, log: log,
		wake: make(chan struct{}, 1), pace: pace, retryMin: retryMin,
	}
}

// Wake asks for fetching now. It never waits.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Rate gives what one unit of from is worth in to, from the latest days kept on or before day.
// Its Day is the older of the two days it was worked out from.
func (s *Service) Rate(ctx context.Context, from, to string, day model.Date) (model.Rate, error) {
	if from == to {
		return model.Rate{Value: 1, Day: day}, nil
	}
	r := model.Rate{Day: day}
	a, da, err := s.perUnit(ctx, from, day)
	if err != nil {
		return model.Rate{}, err
	}
	b, db, err := s.perUnit(ctx, to, day)
	if err != nil {
		return model.Rate{}, err
	}
	r.Value = a / b
	if math.IsInf(r.Value, 0) || math.IsNaN(r.Value) || r.Value <= 0 {
		return model.Rate{}, model.ErrNoRate
	}
	r.Day = min(da, db)
	return r, nil
}

// perUnit looks back from day for the latest day that has the currency, over at most lookBack days kept.
func (s *Service) perUnit(ctx context.Context, code string, day model.Date) (float64, model.Date, error) {
	if code == "KZT" {
		return 1, day, nil
	}
	for range lookBack {
		d, err := s.store.RatesOn(ctx, day)
		if errors.Is(err, model.ErrNotFound) {
			break
		}
		if err != nil {
			return 0, "", err
		}
		if v := d.PerUnit[code]; v > 0 {
			return v, d.Day, nil
		}
		day = d.Day.AddDays(-1)
	}
	return 0, "", model.ErrNoRate
}

// Run fetches until ctx ends: every day of the last 400 days, then daily, and only while somebody
// has chosen a currency other than the account's.
func (s *Service) Run(ctx context.Context) {
	back := s.retryMin
	for {
		wait := daily
		if s.wanted(ctx) {
			if s.sweep(ctx) {
				back = s.retryMin
			} else {
				wait = back
				back = min(back*2, retryMax)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-time.After(wait):
		}
	}
}

// sweep asks for every day of the range, newest first, that is not kept; today is asked for always.
// It stops after giveUp failures in a row, and tells whether no day failed: a day that did is asked
// again by the next sweep, and a day the source has no rates for is no failure. Failures are logged once.
func (s *Service) sweep(ctx context.Context) bool {
	today := s.today()
	have, err := s.store.RateDays(ctx, today.AddDays(1-rangeDays), today)
	if err != nil {
		s.log.Error("the exchange rates could not be looked up", "err", err)
		return false
	}
	kept := map[model.Date]bool{}
	for _, d := range have {
		kept[d] = true
	}
	asked, failed, row := 0, 0, 0
	var last error
	for i := 0; i < rangeDays && row < giveUp; i++ {
		day := today.AddDays(-i)
		if kept[day] && day != today {
			continue
		}
		if asked > 0 {
			if !sleep(ctx, s.pace) {
				return false
			}
		}
		if asked++; asked%recheck == 0 && !s.wanted(ctx) {
			return true
		}
		rates, err := s.src.day(ctx, day)
		if err == nil && len(rates) == 0 && day > today.AddDays(-recent) {
			continue
		}
		if err == nil {
			err = s.store.SaveRates(ctx, model.DayRates{Day: day, PerUnit: rates}, day >= today)
		}
		if err != nil {
			if ctx.Err() != nil {
				return false
			}
			failed, row, last = failed+1, row+1, err
			continue
		}
		row = 0
	}
	if failed > 0 {
		s.log.Error("exchange rates were not fetched", "days", failed, "err", last)
	}
	return failed == 0
}

// wanted tells whether somebody has chosen a currency other than the account's.
func (s *Service) wanted(ctx context.Context) bool {
	people, err := s.store.People(ctx)
	if err != nil {
		return false
	}
	chosen := false
	for _, p := range people {
		chosen = chosen || p.Currency != ""
	}
	if !chosen {
		return false
	}
	l, err := s.store.Ledger(ctx)
	if err != nil {
		return false
	}
	account := ""
	for _, a := range l.Accounts {
		if a.Counts {
			account = a.Currency
		}
	}
	for _, p := range people {
		if p.Currency != "" && p.Currency != account {
			return true
		}
	}
	return false
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
