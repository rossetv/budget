// Package reader decides when the bank is asked, takes in what it sends, and runs its approvals.
package reader

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	// backgroundGap keeps reads with nobody waiting to four in any 24 hours, which is all many banks
	// allow. The minutes over six hours keep a fifth out when the calls take unequal time to arrive.
	backgroundGap = 6*time.Hour + 5*time.Minute
	checkEvery    = 5 * time.Minute
	// refusalWait is what Enable Banking advises. It is for a refusal that gives no time.
	refusalWait = 6 * time.Hour
	// A time the bank gives is held between these, so that a bad one neither hammers it nor stops the app for days.
	minRefusalWait = 15 * time.Minute
	maxRefusalWait = 24 * time.Hour
	// readLimit frees those waiting when the bank never answers.
	readLimit = 5 * time.Minute
)

// failureWaits is how long to leave a bank that cannot be reached; the last one repeats.
var failureWaits = []time.Duration{time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour}

// Reader implements model.Reader. It must be the only writer of Sync and of the shown account.
type Reader struct {
	store model.Store
	bank  model.Bank
	log   *slog.Logger

	// ctx carries the reads, so that they outlive the request that began them.
	ctx    context.Context
	cancel context.CancelFunc
	reads  sync.WaitGroup

	mu       sync.Mutex // never held while the bank is asked
	current  *read
	approval *approval
}

var _ model.Reader = (*Reader)(nil)

// read is one read of the bank, shared by everyone who waits for it.
type read struct {
	cancel context.CancelFunc
	done   chan struct{}
	// Both are settled before done is closed.
	err  error
	next *read // the read that took this one's place
}

func New(store model.Store, bank model.Bank, log *slog.Logger) *Reader {
	ctx, cancel := context.WithCancel(context.Background())
	return &Reader{store: store, bank: bank, log: log, ctx: ctx, cancel: cancel}
}

// Run reads the bank through the day until ctx is done. It then ends any read and returns once
// nothing uses the store any more. The Reader cannot be used after that.
func (r *Reader) Run(ctx context.Context) {
	defer r.stop()
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	for {
		r.readWhenDue(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (r *Reader) stop() {
	r.mu.Lock()
	r.cancel()
	r.mu.Unlock()
	r.reads.Wait()
}

// readWhenDue goes by the stored time of the last try, whoever it was for, so that a restart
// does not use up the day's reads again.
func (r *Reader) readWhenDue(ctx context.Context, now time.Time) {
	y, err := r.store.Sync(ctx)
	if err != nil {
		if ctx.Err() == nil {
			r.log.Error("cannot tell when the bank was last read", "err", err)
		}
		return
	}
	if now.Before(y.LastTry.Add(backgroundGap)) {
		return
	}
	_ = wait(ctx, r.begin(nil)) // already logged
}

func (r *Reader) Refresh(ctx context.Context, v model.Visitor) error {
	return wait(ctx, r.begin(&v))
}

func wait(ctx context.Context, rd *read) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-rd.done:
		}
		if rd.next == nil {
			return rd.err
		}
		rd = rd.next
	}
}

// begin joins the read that is running, or starts one.
func (r *Reader) begin(v *model.Visitor) *read {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.current != nil {
		return r.current
	}
	return r.start(v)
}

// start needs r.mu. A read already running is of an earlier approval or account: it is cut short,
// nothing of it is kept but a refusal, and those waiting for it wait for the new one.
func (r *Reader) start(v *model.Visitor) *read {
	ctx, cancel := context.WithTimeout(r.ctx, readLimit)
	rd := &read{cancel: cancel, done: make(chan struct{})}
	if err := r.ctx.Err(); err != nil {
		cancel()
		rd.err = err
		close(rd.done)
		return rd
	}
	old := r.current
	if old != nil {
		old.next = rd
		old.cancel()
	}
	r.current = rd
	r.reads.Go(func() {
		defer cancel()
		if old != nil {
			// It may yet bring a refusal, which holds for this read too.
			<-old.done
		}
		err := r.perform(ctx, rd, v)
		r.mu.Lock()
		rd.err = err
		if r.current == rd {
			r.current = nil
		}
		r.mu.Unlock()
		close(rd.done)
	})
	return rd
}

func (r *Reader) perform(ctx context.Context, rd *read, v *model.Visitor) error {
	p, err := r.prepare(ctx, v, time.Now())
	if err != nil {
		if !withoutAsking(err) && ctx.Err() == nil {
			r.log.Error("cannot prepare to read the bank", "err", err)
		}
		return err
	}
	got, err := r.ask(ctx, p)
	return r.settle(context.WithoutCancel(ctx), rd, p, got, err, time.Now())
}

func withoutAsking(err error) bool {
	return errors.Is(err, model.ErrNotFound) || errors.Is(err, model.ErrAccessEnded) || errors.Is(err, model.ErrNotYet)
}

// prepare gives an error when the bank may not be asked. Otherwise it notes the try before
// anything is asked, so that it counts even if the app stops half-way.
func (r *Reader) prepare(ctx context.Context, v *model.Visitor, now time.Time) (plan, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i, err := r.store.Installation(ctx)
	if err != nil {
		return plan{}, err
	}
	if i.Main == "" {
		return plan{}, model.ErrNotFound
	}
	session, err := r.store.Session(ctx)
	if err != nil {
		return plan{}, err
	}
	y, err := r.store.Sync(ctx)
	if err != nil {
		return plan{}, err
	}
	if y.Ended || !now.Before(session.ValidUntil) {
		return plan{}, model.ErrAccessEnded
	}
	if now.Before(y.NextTry) {
		return plan{}, model.ErrNotYet
	}
	p, err := r.plan(ctx, i, session, now)
	if err != nil {
		return plan{}, err
	}
	p.visitor = v
	y.LastTry = now
	return p, r.store.SaveSync(ctx, i.Main, y)
}

// settle saves what a read gave. got is nil when there is nothing fit to save; with both got and
// err, the read is good and err is what the bank said after it.
func (r *Reader) settle(ctx context.Context, rd *read, p plan, got *model.Read, err error, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	replaced := r.current != rd
	var saved error
	switch {
	case replaced:
		saved = model.ErrNotShown
	case got != nil:
		saved = r.store.SaveRead(ctx, p.account.Hash, *got)
	}
	// A read cut short says nothing about the bank, but a refusal holds whoever was asking.
	cut := replaced || r.ctx.Err() != nil
	if err != nil && (!cut || errors.Is(err, model.ErrRefused)) {
		if noted := r.note(ctx, p.account.Hash, err, now); noted != nil && !errors.Is(noted, model.ErrNotShown) {
			r.log.Error("cannot save how the read of the bank ended", "err", noted)
			return noted
		}
	}
	switch {
	case errors.Is(saved, model.ErrNotShown):
		r.log.Info("dropped a read of the bank: the approval or the account changed meanwhile")
		return saved
	case saved != nil:
		r.log.Error("cannot save what the bank sent", "err", saved)
		return saved
	case got == nil:
		return err
	}
	r.log.Info("read the bank", "person waiting", p.visitor != nil)
	return nil
}

// afterRefusal gives the time of the next try.
func afterRefusal(cause error, now time.Time) time.Time {
	var refused *model.RefusedError
	if !errors.As(cause, &refused) || refused.RetryAt.IsZero() {
		return now.Add(refusalWait)
	}
	earliest, latest := now.Add(minRefusalWait), now.Add(maxRefusalWait)
	switch {
	case refused.RetryAt.Before(earliest):
		return earliest
	case refused.RetryAt.After(latest):
		return latest
	}
	return refused.RetryAt
}

// note saves why the bank did not answer, and until when it is left alone.
func (r *Reader) note(ctx context.Context, account string, cause error, now time.Time) error {
	for {
		i, err := r.store.Installation(ctx)
		if err != nil {
			return err
		}
		refused := errors.Is(cause, model.ErrRefused)
		if i.Main != account && !refused {
			return model.ErrNotShown
		}
		y, err := r.store.Sync(ctx)
		if err != nil {
			return err
		}
		var outcome string
		details := []any{"err", cause}
		switch {
		case refused:
			y.NextTry, y.Failures = afterRefusal(cause, now), 0
			outcome = "the bank refused because it was asked too often; it is left alone until the next try"
		case errors.Is(cause, model.ErrAccessEnded):
			y.Ended, y.Failures = true, 0
			outcome = "the bank's access has ended; the admin must reconnect it"
		default:
			y.Failures++
			y.NextTry = now.Add(failureWaits[min(y.Failures, len(failureWaits))-1])
			outcome = "the bank could not be read; it is left alone until the next try"
		}
		if !y.Ended {
			details = append(details, "next try", y.NextTry)
		}
		// The account can change between the two, and the balance in y is then the old one's.
		err = r.store.SaveSync(ctx, i.Main, y)
		if errors.Is(err, model.ErrNotShown) {
			continue
		}
		if err == nil {
			r.log.Warn(outcome, details...)
		}
		return err
	}
}
