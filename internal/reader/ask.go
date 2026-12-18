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
	// overlapDays is how far each read goes back over what is stored, for entries booked late.
	overlapDays = 14
	// historyDays is about what banks keep. Asking from an older day may be an error, so the
	// longest history is asked for instead.
	historyDays = 80
)

// plan is all a read needs to know before it asks the bank.
type plan struct {
	at      time.Time
	loc     *time.Location
	visitor *model.Visitor
	account model.Account
	since   model.Date
	others  []other
	// settled holds the references of booked entries already stored, of any account.
	settled map[string]bool
}

// other is an approved account that is not the shown one.
type other struct {
	model.Account
	since model.Date
}

func (r *Reader) plan(ctx context.Context, i model.Installation, session model.Session, now time.Time) (plan, error) {
	loc, err := time.LoadLocation(i.TimeZone)
	if err != nil {
		return plan{}, err
	}
	stored, err := r.store.Entries(ctx, i.Main)
	if err != nil {
		return plan{}, err
	}
	traces, err := r.store.Traces(ctx, i.Main)
	if err != nil {
		return plan{}, err
	}

	p := plan{at: now, loc: loc, settled: make(map[string]bool)}
	today := model.DateOf(now.In(loc))
	var newest, unbooked model.Date
	for _, e := range stored {
		if e.Status == model.StatusBooked {
			newest = max(newest, e.BookingDate)
			p.settled[e.Reference] = true
		} else if unbooked == "" || e.BookingDate < unbooked {
			unbooked = e.BookingDate
		}
	}
	p.since = since(newest, unbooked, today)

	newestOf := make(map[string]model.Date)
	for _, t := range traces {
		newestOf[t.Account] = max(newestOf[t.Account], t.BookingDate)
		p.settled[t.Reference] = true
	}
	for _, a := range session.Accounts {
		if a.Hash == i.Main {
			p.account = a
		} else {
			p.others = append(p.others, other{a, since(newestOf[a.Hash], "", today)})
		}
	}
	if p.account.Hash == "" {
		return plan{}, fmt.Errorf("the shown account is not among the approved ones: %w", model.ErrNotFound)
	}
	return p, nil
}

// since gives the day to read from, and no day for all the history there is. newest is the last
// booked day stored, and unbooked the day of the oldest entry still waiting, if any.
func since(newest, unbooked, today model.Date) model.Date {
	if newest == "" {
		return ""
	}
	from := min(newest, today)
	if unbooked != "" {
		from = min(from, unbooked)
	}
	from = from.AddDays(-overlapDays)
	if from.DaysTo(today) > historyDays {
		return ""
	}
	return from
}

// ask gives a read only when it is fit to save, and then an error as well if the bank refused or
// ended access after the shown account was read.
func (r *Reader) ask(ctx context.Context, p plan) (*model.Read, error) {
	entries, err := r.bank.Entries(ctx, p.account, p.since, p.loc, p.visitor)
	if err != nil {
		return nil, unreadable(err)
	}
	balance, err := r.bank.Balance(ctx, p.account, p.visitor)
	if err != nil {
		return nil, unreadable(err)
	}
	got := &model.Read{At: p.at, Balance: balance, Entries: entries}

	// The others come after, so that the other side of every move in entries is there by now.
	var unread []other
	var failure error
	for n, o := range p.others {
		theirs, err := r.bank.Entries(ctx, o.Account, o.since, p.loc, p.visitor)
		if err == nil {
			got.Traces = append(got.Traces, traces(o.Hash, theirs)...)
			continue
		}
		failure = unreadable(err)
		if !errors.Is(failure, model.ErrUnavailable) {
			unread = append(unread, p.others[n:]...)
			break
		}
		unread = append(unread, o)
	}
	if failure == nil {
		return got, nil
	}
	if mayHideMove(got, p.settled, unread) {
		return nil, fmt.Errorf("another approved account could not be read, and a new entry may be a move to or from it: %w", failure)
	}
	if errors.Is(failure, model.ErrUnavailable) {
		r.log.Warn("another approved account could not be read; the shown one was", "err", failure)
		return got, nil
	}
	return got, failure
}

// unreadable makes sure an error is one of the three that say what to do next.
func unreadable(err error) error {
	for _, known := range []error{model.ErrRefused, model.ErrAccessEnded, model.ErrUnavailable} {
		if errors.Is(err, known) {
			return err
		}
	}
	return fmt.Errorf("%w: %w", model.ErrUnavailable, err)
}

// traces keeps of another account's entries only what recognises a move between the two.
func traces(account string, entries []model.Entry) []model.Trace {
	var kept []model.Trace
	for _, e := range entries {
		if e.Status != model.StatusBooked {
			continue
		}
		kept = append(kept, model.Trace{
			Account:     account,
			Reference:   e.Reference,
			Credit:      e.Credit,
			Amount:      e.Amount,
			Currency:    e.Currency,
			BookingDate: e.BookingDate,
		})
	}
	return kept
}

// mayHideMove says whether a new entry could be one side of a move whose other side is in an
// unread account. Saved now, it would count as spending, or as money that is not the top-up.
func mayHideMove(got *model.Read, settled map[string]bool, unread []other) bool {
	found := make(map[string]bool)
	for _, t := range got.Traces {
		found[t.Reference] = true
	}
	for _, e := range got.Entries {
		if e.Amount == 0 || e.Card != (model.Card{}) {
			continue
		}
		if e.Reference != "" && (settled[e.Reference] || found[e.Reference]) {
			continue
		}
		side := e.Creditor
		if e.Credit {
			side = e.Debtor
		}
		if side.IBAN == "" || slices.ContainsFunc(unread, func(o other) bool { return o.IBAN == side.IBAN }) {
			return true
		}
	}
	return false
}
