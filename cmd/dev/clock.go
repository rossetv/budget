package main

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// clock is the household's, which can stand on another day than the machine's and still runs.
type clock struct{ ahead atomic.Int64 }

func (c *clock) offset() time.Duration { return time.Duration(c.ahead.Load()) }
func (c *clock) now() time.Time        { return time.Now().Add(c.offset()) }
func (c *clock) set(t time.Time)       { c.ahead.Store(int64(time.Until(t))) }

// here and there lead between the household's time and the machine's. No time stays no time.
func (c *clock) here(t time.Time) time.Time  { return moveTime(t, c.offset()) }
func (c *clock) there(t time.Time) time.Time { return moveTime(t, -c.offset()) }

func moveTime(t time.Time, by time.Duration) time.Time {
	if t.IsZero() {
		return t
	}
	return t.Add(by)
}

// The reader goes by the machine's clock and has no other. Given these two in place of the store and
// the bank, all it stores and asks is in the household's time.
type storeInTime struct {
	model.Store
	clock *clock
}

func (s storeInTime) Sync(ctx context.Context) (model.Sync, error) {
	y, err := s.Store.Sync(ctx)
	return moveSync(y, s.clock.there), err
}

func (s storeInTime) SaveSync(ctx context.Context, account string, y model.Sync) error {
	return s.Store.SaveSync(ctx, account, moveSync(y, s.clock.here))
}

func moveSync(y model.Sync, to func(time.Time) time.Time) model.Sync {
	y.LastSuccess, y.LastTry, y.NextTry = to(y.LastSuccess), to(y.LastTry), to(y.NextTry)
	return y
}

func (s storeInTime) SaveRead(ctx context.Context, account string, r model.Read) error {
	r.At = s.clock.here(r.At)
	return s.Store.SaveRead(ctx, account, r)
}

func (s storeInTime) Session(ctx context.Context) (model.Session, error) {
	session, err := s.Store.Session(ctx)
	session.ValidUntil = s.clock.there(session.ValidUntil)
	return session, err
}

func (s storeInTime) SaveSession(ctx context.Context, session model.Session) error {
	session.ValidUntil = s.clock.here(session.ValidUntil)
	return s.Store.SaveSession(ctx, session)
}

type bankInTime struct {
	model.Bank
	clock *clock
}

func (b bankInTime) Authorise(ctx context.Context, id model.BankID, state string, until time.Time) (string, error) {
	return b.Bank.Authorise(ctx, id, state, b.clock.here(until))
}

func (b bankInTime) OpenSession(ctx context.Context, code string) (model.Session, error) {
	session, err := b.Bank.OpenSession(ctx, code)
	session.ValidUntil = b.clock.there(session.ValidUntil)
	return session, err
}

func (b bankInTime) Balance(ctx context.Context, a model.Account, v *model.Visitor) (model.Cents, error) {
	n, err := b.Bank.Balance(ctx, a, v)
	return n, b.refusal(err)
}

func (b bankInTime) Entries(ctx context.Context, a model.Account, since model.Date, loc *time.Location, v *model.Visitor) ([]model.Entry, error) {
	entries, err := b.Bank.Entries(ctx, a, since, loc, v)
	return entries, b.refusal(err)
}

func (b bankInTime) refusal(err error) error {
	var refused *model.RefusedError
	if errors.As(err, &refused) {
		return &model.RefusedError{RetryAt: b.clock.there(refused.RetryAt)}
	}
	return err
}
