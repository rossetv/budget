// Package reader decides when each bank is asked, takes in what it sends, runs its approvals, and carries
// out what the admin changes about the banks, the accounts and the budget.
package reader

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	// BackgroundGap keeps reads of one bank with nobody waiting to four in any 24 hours, which is all many
	// banks allow. The minutes over six hours keep a fifth out when the calls take unequal time to arrive.
	BackgroundGap = 6*time.Hour + 5*time.Minute
	checkEvery    = 5 * time.Minute
	// refusalWait is what Enable Banking advises. It is for a refusal that gives no time.
	refusalWait = 6 * time.Hour
	// A time the bank gives is held between these, so that a bad one neither hammers it nor stops the app for days.
	minRefusalWait = 15 * time.Minute
	maxRefusalWait = 24 * time.Hour
	// readLimit frees those waiting when the bank never answers.
	readLimit = 5 * time.Minute
	// privateLimit is how long the accounts that do not count, beside one that does, may take together while a
	// person waits: a read is saved only as it ends, and the page waits for the figures they are not in.
	privateLimit = 45 * time.Second
	// pullGap keeps people who pull again and again from using up the reads the bank allows everyone.
	pullGap = time.Minute
)

// failureWaits is how long to leave a bank that cannot be reached; the last one repeats.
var failureWaits = []time.Duration{time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour}

// errNotYet is for a bank that refused or failed and whose next try has not come.
var errNotYet = errors.New("the bank may not be asked yet")

// Rules gives model.Rules of a Ledger as of now, as rules.New does.
type Rules func(l model.Ledger, now time.Time) model.Rules

// Reader implements model.Reader. It must be the only writer of each connection's Try.
type Reader struct {
	store model.Store
	bank  model.Bank
	rules Rules
	log   *slog.Logger
	now   func() time.Time
	// categorise gives the purchases new in a read their rule's category; afterRead runs once each read is saved.
	categorise func(ctx context.Context, keys []model.EntryKey) error
	afterRead  func()

	// pending holds the new purchases of reads whose categorising failed, for the next read to try again.
	// They are in memory only: a crash between saving a read and categorising it loses them, which is accepted.
	pendingMu sync.Mutex
	pending   []model.EntryKey

	// ctx carries the reads, so that they outlive the request that began them.
	ctx    context.Context
	cancel context.CancelFunc
	reads  sync.WaitGroup

	mu       sync.Mutex // never held while a bank is asked
	current  map[int64]*read
	approval *approval
	// waits holds back, by connection, the accounts that do not count beside one that does. It is in memory
	// only, so that the connection shows and stores nothing of their trouble.
	waits map[int64]privateWait
	// tried is when each of those accounts, by hash, was last asked.
	tried map[string]time.Time
	// due is when the timer must look at the banks again. Before it, no bank can be due for a read with
	// nobody waiting, so it need not load everything stored.
	due time.Time
}

var _ model.Reader = (*Reader)(nil)

// read is one read of one bank, shared by everyone who waits for it.
type read struct {
	cancel context.CancelFunc
	done   chan struct{}
	// dropped says nothing of it is saved but a refusal, as an approval or a disconnection came meanwhile.
	dropped bool
	// Both are settled before done is closed.
	err  error
	next *read // the read that came after this one, for those who waited for it
}

// privateWait is how long accounts are not asked after a refusal, or an end of access, which a new
// approval cuts short.
type privateWait struct {
	until time.Time
	ended bool
}

type Option func(*Reader)

// WithClock gives the time the reader goes by, in place of the machine's.
func WithClock(now func() time.Time) Option { return func(r *Reader) { r.now = now } }

// WithCategoriser gives each read's new purchases to f to categorise, before afterRead is called.
func WithCategoriser(f func(ctx context.Context, keys []model.EntryKey) error) Option {
	return func(r *Reader) { r.categorise = f }
}

// WithAfterRead has f called each time a read has been saved.
func WithAfterRead(f func()) Option { return func(r *Reader) { r.afterRead = f } }

func New(store model.Store, bank model.Bank, rules Rules, log *slog.Logger, opts ...Option) *Reader {
	ctx, cancel := context.WithCancel(context.Background())
	r := &Reader{store: store, bank: bank, rules: rules, log: log, now: time.Now, ctx: ctx, cancel: cancel, current: map[int64]*read{}, waits: map[int64]privateWait{}, tried: map[string]time.Time{}}
	for _, o := range opts {
		o(r)
	}
	return r
}

// Run reads the banks through the day until ctx is done. It then ends any read and returns once
// nothing uses the store any more. The Reader cannot be used after that.
func (r *Reader) Run(ctx context.Context) {
	defer r.stop()
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	for {
		r.readWhenDue(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Wait returns once no read is running, those a Refresh does not wait for included. It is for a caller
// after which nothing else starts one meanwhile.
func (r *Reader) Wait() { r.reads.Wait() }

func (r *Reader) stop() {
	r.mu.Lock()
	r.cancel()
	r.mu.Unlock()
	r.reads.Wait()
}

// readWhenDue goes by the stored time of each bank's last try, whoever it was for, so that a restart
// does not use up the day's reads again.
func (r *Reader) readWhenDue(ctx context.Context) {
	now := r.now()
	r.mu.Lock()
	// A due time further off than one gap means the clock was put back.
	early := now.Before(r.due) && r.due.Sub(now) <= BackgroundGap
	r.mu.Unlock()
	if early {
		return
	}
	l, err := r.store.Ledger(ctx)
	if err != nil {
		if ctx.Err() == nil {
			r.log.Error("cannot tell when the banks were last read", "err", err)
		}
		return
	}
	// A bank read now is next due one gap on, as is one connected meanwhile, whose approval read it.
	next := now.Add(BackgroundGap)
	var due []int64
	for _, c := range connectable(l) {
		at := c.LastTry.Add(BackgroundGap)
		if c.NextTry.After(at) {
			at = c.NextTry
		}
		switch {
		case !c.Connected(now):
		case now.Before(at):
			if at.Before(next) {
				next = at
			}
		default:
			due = append(due, c.ID)
		}
	}
	r.mu.Lock()
	r.due = next
	r.mu.Unlock()
	_ = r.waitAll(ctx, due, nil, nil, nil) // already logged
}

func (r *Reader) Refresh(ctx context.Context, v model.Visitor) error {
	l, err := r.store.Ledger(ctx)
	if err != nil {
		return err
	}
	now := r.now()
	var ids, recent, private []int64
	for _, c := range connectable(l) {
		if !slices.ContainsFunc(readable(l, c.ID), func(a model.Account) bool { return a.Counts }) {
			private = append(private, c.ID)
		}
		if mayAsk(c, now) == nil {
			ids = append(ids, c.ID)
		}
		if now.Before(c.LastTry.Add(pullGap)) {
			recent = append(recent, c.ID)
		}
	}
	return r.waitAll(ctx, ids, recent, private, &v)
}

// connectable gives the connections that have an account the bank can be asked about.
func connectable(l model.Ledger) []model.Connection {
	var found []model.Connection
	for _, c := range l.Connections {
		if len(readable(l, c.ID)) > 0 {
			found = append(found, c)
		}
	}
	return found
}

func mayAsk(c model.Connection, now time.Time) error {
	if !c.Connected(now) {
		return model.ErrAccessEnded
	}
	if now.Before(c.NextTry) {
		return errNotYet
	}
	return nil
}

// readable gives the accounts read through a connection that the bank can be asked about.
func readable(l model.Ledger, connection int64) []model.Account {
	var found []model.Account
	for _, a := range l.Accounts {
		if a.Connection == connection && a.UID != "" {
			found = append(found, a)
		}
	}
	return found
}

// waitAll joins or starts a read of each connection and waits for all of them but those in unawaited; of
// those in joinOnly it only joins one already running. How each bank answered is in the store, so it gives only
// the app's own errors.
func (r *Reader) waitAll(ctx context.Context, ids, joinOnly, unawaited []int64, v *model.Visitor) error {
	r.mu.Lock()
	var reads []*read
	for _, id := range ids {
		rd := r.current[id]
		if rd == nil && !slices.Contains(joinOnly, id) {
			rd = r.start(id, v, false)
		}
		if rd != nil && !slices.Contains(unawaited, id) {
			reads = append(reads, rd)
		}
	}
	r.mu.Unlock()
	var errs []error
	for _, rd := range reads {
		if err := wait(ctx, rd); err != nil && !banksOwn(err) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func banksOwn(err error) bool {
	for _, known := range []error{model.ErrRefused, model.ErrAccessEnded, model.ErrUnavailable, model.ErrUnreadable,
		model.ErrNotShown, model.ErrNotFound, errNotYet} {
		if errors.Is(err, known) {
			return true
		}
	}
	return false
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

// start needs r.mu. A read of that bank already running is cut short when drop is set, and nothing of it
// is kept but a refusal; otherwise it is left to end. Either way the new one waits for it, and those
// waiting for it wait for the new one too.
func (r *Reader) start(connection int64, v *model.Visitor, drop bool) *read {
	ctx, cancel := context.WithCancel(r.ctx)
	rd := &read{cancel: cancel, done: make(chan struct{})}
	if err := r.ctx.Err(); err != nil {
		cancel()
		rd.err = err
		close(rd.done)
		return rd
	}
	old := r.current[connection]
	if old != nil {
		old.next = rd
		if drop {
			old.dropped = true
			old.cancel()
		}
	}
	r.current[connection] = rd
	// Only an approval drops a read, and it gives access again.
	if drop && r.waits[connection].ended {
		delete(r.waits, connection)
	}
	r.reads.Go(func() {
		defer cancel()
		if old != nil {
			// It may yet bring a refusal, which holds for this read too.
			<-old.done
		}
		limited, stop := context.WithTimeout(ctx, readLimit)
		defer stop()
		err := r.perform(limited, rd, connection, v)
		r.mu.Lock()
		rd.err = err
		if r.current[connection] == rd {
			delete(r.current, connection)
		}
		r.mu.Unlock()
		close(rd.done)
	})
	return rd
}

// drop needs r.mu. It cuts short the read of a connection that is gone.
func (r *Reader) drop(connection int64) {
	if rd := r.current[connection]; rd != nil {
		rd.dropped = true
		rd.cancel()
		delete(r.current, connection)
	}
}

func (r *Reader) perform(ctx context.Context, rd *read, connection int64, v *model.Visitor) error {
	p, err := r.prepare(ctx, rd, connection, v)
	if err != nil {
		if !banksOwn(err) && ctx.Err() == nil {
			r.log.Error("cannot prepare to read a bank", "connection", connection, "err", err)
		}
		return err
	}
	got, held, err := r.ask(ctx, p)
	return r.settle(context.WithoutCancel(ctx), rd, p, got, held, err)
}

// prepare gives an error when the bank may not be asked. Otherwise it notes the try before
// anything is asked, so that it counts even if the app stops half-way.
func (r *Reader) prepare(ctx context.Context, rd *read, connection int64, v *model.Visitor) (plan, error) {
	now := r.now()
	l, err := r.store.Ledger(ctx)
	if err != nil {
		return plan{}, err
	}
	c, ok := find(l, connection)
	if !ok {
		return plan{}, model.ErrNotFound
	}
	if err := mayAsk(c, now); err != nil {
		return plan{}, err
	}
	p := planFor(l, connection, now)
	if len(p.accounts) == 0 {
		return plan{}, model.ErrNotFound
	}
	p.visitor = v
	p.try = c.Try
	p.try.LastTry = now
	r.mu.Lock()
	defer r.mu.Unlock()
	// An approval or a disconnection since the load has its own read.
	if rd.dropped {
		return plan{}, model.ErrNotShown
	}
	// Those that count come first, and are asked whatever the others met.
	if p.accounts[0].Counts && now.Before(r.waits[connection].until) {
		p.accounts = slices.DeleteFunc(p.accounts, func(a planned) bool { return !a.Counts })
	}
	// Those asked longest ago go first, so that slow ones cannot keep the rest from ever being asked.
	slices.SortStableFunc(p.accounts, func(a, b planned) int {
		return cmp.Or(worse(!a.Counts, !b.Counts), r.tried[a.Hash].Compare(r.tried[b.Hash]))
	})
	return p, r.store.SaveTry(ctx, connection, p.try)
}

func find(l model.Ledger, connection int64) (model.Connection, bool) {
	for _, c := range l.Connections {
		if c.ID == connection {
			return c, true
		}
	}
	return model.Connection{}, false
}

// settle saves what a read gave, and then why it ended early, if it did.
func (r *Reader) settle(ctx context.Context, rd *read, p plan, got model.Read, held, cause error) error {
	fresh, saved, err := r.settleLocked(ctx, rd, p, got, held, cause)
	// Categorising loads the whole ledger, so it waits until nobody else is held up by r.mu.
	if saved {
		r.afterSave(ctx, fresh)
	}
	return err
}

// settleLocked is settle under r.mu. It says whether the read was saved, and the purchases new in it.
func (r *Reader) settleLocked(ctx context.Context, rd *read, p plan, got model.Read, held, cause error) ([]model.EntryKey, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	var fresh []model.EntryKey
	var saved error
	switch {
	case rd.dropped:
		saved = model.ErrNotShown
	case len(got.Accounts) > 0:
		fresh, saved = r.saveRead(ctx, got)
	}
	didSave := len(got.Accounts) > 0 && !rd.dropped && saved == nil
	// A read cut short says nothing about the bank, but a refusal holds whoever was asking.
	cut := rd.dropped || r.ctx.Err() != nil
	switch {
	case errors.Is(held, model.ErrRefused):
		r.waits[p.connection] = privateWait{until: afterRefusal(held, now)}
	case held != nil && !cut:
		r.waits[p.connection] = privateWait{until: now.Add(refusalWait), ended: true}
	}
	if cause != nil && (!cut || errors.Is(cause, model.ErrRefused)) {
		if err := r.note(ctx, p, cause, now); err != nil {
			r.log.Error("cannot save how the read of a bank ended", "connection", p.connection, "err", err)
			return fresh, didSave, err
		}
	}
	switch {
	case errors.Is(saved, model.ErrNotShown):
		r.log.Info("dropped a read of a bank: its approval or accounts changed meanwhile", "connection", p.connection)
		return nil, false, saved
	case saved != nil:
		r.log.Error("cannot save what a bank sent", "connection", p.connection, "err", saved)
		return nil, false, saved
	case len(got.Accounts) == 0 && r.ctx.Err() != nil:
		return nil, false, r.ctx.Err()
	case len(got.Accounts) == 0:
		return nil, false, cause
	}
	r.log.Info("read a bank", "connection", p.connection, "accounts", len(got.Accounts), "person waiting", p.visitor != nil)
	return fresh, true, nil
}

// afterSave gives the new purchases of a saved read their rules, along with those of earlier reads whose
// categorising failed, and then tells the notifier. Purchases whose categorising fails are kept for the next read.
func (r *Reader) afterSave(ctx context.Context, keys []model.EntryKey) {
	if r.categorise != nil {
		batch := r.takePending(keys)
		if err := r.categorise(ctx, batch); err != nil {
			if ctx.Err() == nil {
				r.log.Error("cannot categorise the new purchases", "err", err)
			}
			r.keepPending(batch)
		}
	}
	if r.afterRead != nil {
		r.afterRead()
	}
}

// takePending gives the purchases waiting for a retry and then keys, and empties the list. Reads of
// different banks may be here together, so each takes only what nobody else has.
func (r *Reader) takePending(keys []model.EntryKey) []model.EntryKey {
	r.pendingMu.Lock()
	defer r.pendingMu.Unlock()
	batch := slices.Concat(r.pending, keys)
	r.pending = nil
	return batch
}

// keepPending puts purchases back to wait for the next read.
func (r *Reader) keepPending(keys []model.EntryKey) {
	r.pendingMu.Lock()
	defer r.pendingMu.Unlock()
	r.pending = slices.Concat(r.pending, keys)
}

func (r *Reader) saveRead(ctx context.Context, got model.Read) ([]model.EntryKey, error) {
	keys, err := r.store.SaveRead(ctx, got)
	if !errors.Is(err, model.ErrNotShown) {
		return keys, err
	}
	l, err := r.store.Ledger(ctx)
	if err != nil {
		return nil, err
	}
	var still []model.AccountRead
	for _, ar := range got.Accounts {
		for _, a := range l.Accounts {
			if a.Hash == ar.Account && a.Connection == got.Connection && a.Ticks == ar.Ticks {
				still = append(still, ar)
			}
		}
	}
	if len(still) == 0 || len(still) == len(got.Accounts) {
		return nil, model.ErrNotShown
	}
	r.log.Info("left out of a read the accounts whose tick changed meanwhile", "connection", got.Connection,
		"left out", len(got.Accounts)-len(still))
	got.Accounts = still
	return r.store.SaveRead(ctx, got)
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

// note saves why the bank did not answer, and until when it is left alone. A connection that is gone
// needs nothing.
func (r *Reader) note(ctx context.Context, p plan, cause error, now time.Time) error {
	connection, t := p.connection, p.try
	var outcome string
	switch {
	case errors.Is(cause, model.ErrRefused):
		t.NextTry, t.Failures = afterRefusal(cause, now), 0
		outcome = "a bank refused because it was asked too often; it is left alone until the next try"
	case errors.Is(cause, model.ErrAccessEnded):
		t.Ended, t.NextTry, t.Failures = true, time.Time{}, 0
		outcome = "a bank's access has ended; the admin must reconnect it"
	default:
		t.Failures++
		t.NextTry = now.Add(failureWaits[min(t.Failures, len(failureWaits))-1])
		outcome = "a bank could not be read; it is left alone until the next try"
	}
	err := r.store.SaveTry(ctx, connection, t)
	if errors.Is(err, model.ErrNotFound) {
		return nil
	}
	if err == nil {
		details := []any{"connection", connection, "err", cause}
		if !t.Ended {
			details = append(details, "next try", t.NextTry)
		}
		r.log.Warn(outcome, details...)
	}
	return err
}
