package reader

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	// overlapDays is how far each read goes back over the last one, for entries booked late.
	overlapDays = 14
	// historyDays is about what banks keep. Asking from an older day may be an error, so the
	// longest history is asked for instead.
	historyDays = 80
)

// plan is all a read of one bank needs to know before it asks.
type plan struct {
	connection int64
	try        model.Try // as noted when the read began
	at         time.Time
	loc        *time.Location
	visitor    *model.Visitor
	accounts   []planned // those that count first
}

type planned struct {
	model.Account
	since model.Date
}

func planFor(l model.Ledger, connection int64, now time.Time) (plan, error) {
	loc, err := time.LoadLocation(l.Installation.TimeZone)
	if err != nil {
		return plan{}, err
	}
	today := model.DateOf(now.In(loc))
	unbooked := map[string]model.Date{}
	for _, e := range l.Entries {
		if e.Status != model.StatusBooked {
			if d, ok := unbooked[e.Account]; !ok || e.BookingDate < d {
				unbooked[e.Account] = e.BookingDate
			}
		}
	}
	p := plan{connection: connection, at: now, loc: loc}
	for _, a := range readable(l, connection) {
		p.accounts = append(p.accounts, planned{a, since(a.LastRead, unbooked[a.Hash], today, loc)})
	}
	slices.SortStableFunc(p.accounts, func(a, b planned) int { return worse(!a.Counts, !b.Counts) })
	return p, nil
}

// worse puts false before true.
func worse(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// since gives the day to read from, and no day for all the history there is: for an account never read
// in full since it was ticked or unticked, which is also one of a bank just added. unbooked is the day of
// its oldest stored entry still waiting, if any.
func since(lastRead time.Time, unbooked, today model.Date, loc *time.Location) model.Date {
	if lastRead.IsZero() {
		return ""
	}
	from := min(model.DateOf(lastRead.In(loc)), today)
	if unbooked != "" {
		from = min(from, unbooked)
	}
	from = from.AddDays(-overlapDays)
	if from.DaysTo(today) > historyDays {
		return ""
	}
	return from
}

// ask reads every account of the plan it can. It stops at a refusal or the end of access, which it gives
// with what it read before. An account the bank cannot be reached for is left out of the read, and its
// error given only when no account answered.
func (r *Reader) ask(ctx context.Context, p plan) (model.Read, error) {
	got := model.Read{Connection: p.connection, At: p.at}
	var failure error
	for _, a := range p.accounts {
		ar, err := r.askAccount(ctx, p, a)
		switch {
		case err == nil:
			got.Accounts = append(got.Accounts, ar)
			continue
		case errors.Is(err, model.ErrRefused), errors.Is(err, model.ErrAccessEnded), ctx.Err() != nil:
			return got, err
		case errors.Is(err, model.ErrUnreadable):
			r.log.Warn("a bank answers, but not for one of its accounts", "connection", p.connection, "counts", a.Counts, "err", err)
			got.Accounts = append(got.Accounts, model.AccountRead{Account: a.Hash, Ticks: a.Ticks, State: model.AccountUnreadable})
			continue
		}
		failure = err
	}
	if failure == nil {
		return got, nil
	}
	if len(got.Accounts) == 0 {
		return got, failure
	}
	r.log.Warn("an account of a bank could not be read; the others were", "connection", p.connection, "err", failure)
	return got, nil
}

// askAccount reads the balance of an account that counts only, as the store keeps nothing else of the others
// than the traces it makes of their entries.
func (r *Reader) askAccount(ctx context.Context, p plan, a planned) (model.AccountRead, error) {
	ar := model.AccountRead{Account: a.Hash, Ticks: a.Ticks, State: model.AccountOpen}
	entries, err := r.bank.Entries(ctx, a.Account, a.since, p.loc, p.visitor)
	if err != nil {
		return ar, known(err)
	}
	ar.Entries = entries
	if !a.Counts {
		return ar, nil
	}
	balance, err := r.bank.Balance(ctx, a.Account, p.visitor)
	if err == nil {
		ar.Balance = balance
		return ar, nil
	}
	if err = known(err); !errors.Is(err, model.ErrUnavailable) || ctx.Err() != nil {
		return ar, err
	}
	// Some banks give no balance the app can use. The entries are good without one.
	r.log.Warn("a bank gave the entries of an account but no balance; the last one stays", "connection", p.connection, "err", err)
	ar.Balance = a.Balance
	return ar, nil
}

// known makes sure an error is one of those that say what to do next.
func known(err error) error {
	for _, k := range []error{model.ErrRefused, model.ErrAccessEnded, model.ErrUnavailable, model.ErrUnreadable} {
		if errors.Is(err, k) {
			return err
		}
	}
	return fmt.Errorf("%w: %w", model.ErrUnavailable, err)
}
