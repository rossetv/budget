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
	// recentDays is what a bank that refuses all its history is asked for in its place.
	recentDays = 90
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

func planFor(l model.Ledger, connection int64, now time.Time) plan {
	// Reads are shared and the stored copy is kept in UTC, so their days are counted in UTC.
	loc := time.UTC
	today := model.DateOf(now.In(loc))
	p := plan{connection: connection, at: now, loc: loc}
	for _, a := range readable(l, connection) {
		from := since(a.LastRead, a.Waiting, today, loc)
		if a.CatchUp {
			from = ""
		}
		p.accounts = append(p.accounts, planned{a, from})
	}
	slices.SortStableFunc(p.accounts, func(a, b planned) int { return worse(!a.Counts, !b.Counts) })
	return p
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
// with what it read before. An account the bank cannot be reached for is left as it was, or marked NoEntries
// when it still gives the balance; one it gives no balance for is marked NoBalance. Its error is given only
// when no account that counts came back whole, so that the bank is left alone for a while then, and only
// then. Where a connection has accounts that count, trouble with one that does not is that account's alone,
// as it is not the connection's to show; a refusal or the end of access still ends the read, and is given as
// held. Those also share a time limit while a person waits.
func (r *Reader) ask(ctx context.Context, p plan) (got model.Read, held, err error) {
	got = model.Read{Connection: p.connection, At: p.at}
	var failure error
	whole := false
	shared, limited := p.accounts[0].Counts, false
	for _, a := range p.accounts {
		private := shared && !a.Counts
		if private {
			// They come last, so the limit is theirs alone. With nobody waiting there is none, as one that takes
			// longer would lose what it fetched at every read.
			if !limited && p.visitor != nil {
				var stop context.CancelFunc
				ctx, stop = context.WithTimeout(ctx, privateLimit)
				defer stop()
				limited = true
			}
			r.mu.Lock()
			r.tried[a.Hash] = p.at
			r.mu.Unlock()
		}
		ar, err := r.askAccount(ctx, p, a)
		shut := errors.Is(err, model.ErrRefused) || errors.Is(err, model.ErrAccessEnded)
		ended := shut || ctx.Err() != nil
		// Entries without their balance would raise what looks to be left over. Those that learnt that the bank refuses
		// full history are kept all the same, or the refused request would be made again.
		if shut && ar.FullRefused {
			got.Accounts = append(got.Accounts, ar)
		}
		switch {
		case err == nil:
			got.Accounts = append(got.Accounts, ar)
			whole = whole || a.Counts
			continue
		case !ended && errors.Is(err, model.ErrUnreadable):
			r.log.Warn("a bank answers, but not for one of its accounts", "connection", p.connection, "err", err)
			got.Accounts = append(got.Accounts, model.AccountRead{Account: a.Hash, Ticks: a.Ticks, State: model.AccountUnreadable})
			continue
		case !ended && ar.NoEntries:
			got.Accounts = append(got.Accounts, ar)
			if private {
				r.log.Warn("an account of a bank could not be read", "connection", p.connection, "err", err)
			} else {
				failure = err
			}
			continue
		case !ended && ar.NoBalance:
			got.Accounts = append(got.Accounts, ar)
			if a.Counts {
				failure = err
			}
			continue
		}
		if private {
			// Worded as for any account: the log does not say which of them count.
			r.log.Warn("an account of a bank could not be read", "connection", p.connection, "err", err)
			if shut {
				held = err
			}
			if ended {
				break
			}
			continue
		}
		if ended {
			return got, nil, err
		}
		failure = err
	}
	if failure != nil && len(got.Accounts) > 0 {
		r.log.Warn("an account of a bank could not be read", "connection", p.connection, "err", failure)
	}
	if whole {
		return got, held, nil
	}
	return got, held, failure
}

// askAccount reads the entries and the balance of an account. A balance the bank cannot give leaves a read
// marked NoBalance, as does one refused after the entries, and entries it cannot give beside a balance one
// marked NoEntries; all come with the error. ask says which of them are kept.
func (r *Reader) askAccount(ctx context.Context, p plan, a planned) (model.AccountRead, error) {
	ar := model.AccountRead{Account: a.Hash, Ticks: a.Ticks, State: model.AccountOpen}
	entries, failed := r.entries(ctx, p, a, &ar)
	if failed != nil && (!errors.Is(failed, model.ErrUnavailable) || ctx.Err() != nil) {
		return ar, failed
	}
	ar.Entries = entries
	// An account of several currencies has no one balance.
	if !a.Counts && a.Currency == "" {
		ar.NoBalance = failed == nil
		return ar, failed
	}
	balance, err := r.bank.Balance(ctx, a.Account, p.visitor)
	if err == nil {
		ar.Balance, ar.NoEntries = balance, failed != nil
		return ar, failed
	}
	err = known(err)
	switch {
	case errors.Is(err, model.ErrRefused) || errors.Is(err, model.ErrAccessEnded):
		ar.NoBalance = failed == nil
		return ar, err
	case failed != nil:
		return ar, failed
	case !errors.Is(err, model.ErrUnavailable) || ctx.Err() != nil:
		return ar, err
	}
	// Some banks give no balance the app can use. The entries are good without one.
	ar.NoBalance = true
	return ar, err
}

// entries asks for an account's entries, and for the recent ones alone where its bank refuses all of them. It
// notes in ar a refusal it has just met.
func (r *Reader) entries(ctx context.Context, p plan, a planned, ar *model.AccountRead) ([]model.Entry, error) {
	recent := model.DateOf(p.at.In(p.loc)).AddDays(-recentDays)
	since := a.since
	if since == "" && a.FullRefused {
		since = recent
	}
	entries, err := r.bank.Entries(ctx, a.Account, since, p.loc, p.visitor)
	if since == "" && errors.Is(err, model.ErrBankFailed) && ctx.Err() == nil {
		entries, err = r.bank.Entries(ctx, a.Account, recent, p.loc, p.visitor)
		if err == nil {
			ar.FullRefused = true
			r.log.Info("a bank refuses an account's full history, so only the recent entries are read", "connection", p.connection)
		}
	}
	if err != nil {
		return nil, known(err)
	}
	return entries, nil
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
