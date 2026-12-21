package reader

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	approvalLasts = 10 * time.Minute
	// clockMargin keeps a fast clock here from asking for longer than the bank gives.
	clockMargin = time.Hour
)

// approval is the one just started by the admin. It lives in memory only, and a new one takes its place.
type approval struct {
	state      string
	bank       model.BankInfo
	connection int64 // the one renewed, or 0 for another bank
	expires    time.Time
	started    bool // Start has used the state; Finish removes the approval
}

func (r *Reader) Banks(ctx context.Context, country string) (model.BankList, error) {
	all, err := r.bank.Banks(ctx)
	if err != nil {
		r.log.Warn("cannot list the banks", "err", err)
		return model.BankList{}, err
	}
	list := model.BankList{Countries: []string{}, Banks: []model.BankChoice{}}
	for _, b := range all {
		list.Countries = append(list.Countries, b.Country)
		if country != "" && b.Country == country {
			list.Banks = append(list.Banks, model.BankChoice{Name: b.Name, Days: int(b.MaxAccess / (24 * time.Hour))})
		}
	}
	slices.Sort(list.Countries)
	list.Countries = slices.Compact(list.Countries)
	slices.SortFunc(list.Banks, func(a, b model.BankChoice) int { return cmp.Compare(a.Name, b.Name) })
	return list, nil
}

// Prepare asks nothing of the accounts, so a refusal does not hold it back.
func (r *Reader) Prepare(ctx context.Context, c model.ConnectRequest) (string, error) {
	all, err := r.bank.Banks(ctx)
	if err != nil {
		r.log.Warn("cannot list the banks", "err", err)
		return "", err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	bank := c.BankID
	if c.Connection != 0 {
		l, err := r.store.Ledger(ctx)
		if err != nil {
			return "", err
		}
		renewed, ok := find(l, c.Connection)
		if !ok {
			return "", model.ErrNotFound
		}
		bank = renewed.Bank
	}
	at := slices.IndexFunc(all, func(b model.BankInfo) bool { return b.BankID == bank })
	if at < 0 {
		return "", model.ErrNotFound
	}
	if err := r.store.UpdateInstallation(ctx, func(i *model.Installation) { i.Bank = bank }); err != nil {
		return "", err
	}
	r.approval = &approval{state: rand.Text(), bank: all[at], connection: c.Connection, expires: r.now().Add(approvalLasts)}
	return r.approval.state, nil
}

func (r *Reader) Start(ctx context.Context, state string) (string, error) {
	now := r.now()
	a, err := r.use(state, false, now)
	if err != nil {
		return "", err
	}
	address, err := r.bank.Authorise(ctx, a.bank.BankID, state, now.Add(a.bank.MaxAccess-clockMargin))
	if err != nil {
		r.log.Warn("cannot start the bank's approval", "err", err)
		return "", err
	}
	r.log.Info("sent the admin to the bank's approval page")
	return address, nil
}

// use takes one of the state's two uses, first Start's and then Finish's. A wrong state takes
// nothing, so that a made-up link cannot spoil an approval under way.
func (r *Reader) use(state string, finish bool, now time.Time) (approval, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a := r.approval
	if a == nil || !now.Before(a.expires) || a.started != finish ||
		subtle.ConstantTimeCompare([]byte(a.state), []byte(state)) != 1 {
		r.log.Warn("refused a page of the bank's approval: it does not belong to one just started")
		return approval{}, model.ErrUnknownReturn
	}
	a.started = true
	if finish {
		r.approval = nil
	}
	return *a, nil
}

// Finish goes on when the person closes the page, as the bank's code works only once. An account that
// counts and that the approval leaves out, as when it was closed or replaced, keeps its tick, so that
// the admin can choose again.
func (r *Reader) Finish(_ context.Context, state, code string, v model.Visitor) (bool, error) {
	a, err := r.use(state, true, r.now())
	if err != nil {
		return false, err
	}
	if code == "" {
		r.log.Info("the bank's approval was cancelled")
		return false, model.ErrNotApproved
	}
	session, err := r.bank.OpenSession(r.ctx, code)
	if err != nil {
		r.log.Warn("cannot finish the bank's approval; the one from before stays in use", "err", err)
		return false, err
	}
	if len(session.Accounts) == 0 {
		r.log.Warn("the bank approved no account; the approval from before stays in use")
		return false, model.ErrNoAccount
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	id, err := r.store.SaveApproval(r.ctx, a.connection, a.bank.BankID, session)
	if err != nil {
		r.log.Warn("did not take the new approval", "err", err)
		return false, err
	}
	r.start(id, &v, true)
	r.log.Info("the bank approved access", "connection", id, "renewal", a.connection != 0,
		"until", session.ValidUntil, "accounts", len(session.Accounts))
	return a.connection == 0, nil
}

// Count reads anew only the banks of the accounts whose tick changed. A read of one already running is
// left to end, and saves what still holds.
func (r *Reader) Count(ctx context.Context, accounts []string, v model.Visitor) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	before, err := r.saveCount(ctx, accounts)
	if err != nil {
		return err
	}
	var changed []int64
	for _, a := range before.Accounts {
		if a.Counts != slices.Contains(accounts, a.Hash) && !slices.Contains(changed, a.Connection) {
			changed = append(changed, a.Connection)
		}
	}
	r.log.Info("the admin chose the accounts that count", "banks to read", len(changed))
	for _, id := range changed {
		if c, ok := find(before, id); ok && mayAsk(c, r.now()) == nil {
			r.start(id, &v, false)
		}
	}
	return nil
}

// CountQuietly saves the same choice as Count, with the same refusals, but asks no bank. An account
// whose tick changed is read in full at the next read of its bank, from the schedule or the page.
func (r *Reader) CountQuietly(ctx context.Context, accounts []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.saveCount(ctx, accounts); err != nil {
		return err
	}
	r.log.Info("accounts that count were chosen without reading a bank")
	return nil
}

// saveCount gives the ledger as it was before the choice. The caller holds the lock.
func (r *Reader) saveCount(ctx context.Context, accounts []string) (model.Ledger, error) {
	keep, err := r.keep(ctx)
	if err != nil {
		return model.Ledger{}, err
	}
	var before model.Ledger
	err = r.store.Count(ctx, accounts, func(l model.Ledger) model.Kept {
		before = l
		return keep(l)
	})
	return before, err
}

func (r *Reader) Disconnect(ctx context.Context, connection int64, v model.Visitor) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	keep, err := r.keep(ctx)
	if err != nil {
		return err
	}
	if err := r.store.Disconnect(ctx, connection, keep); err != nil {
		return err
	}
	r.drop(connection)
	r.log.Info("the admin disconnected a bank", "connection", connection)
	// The store may now count the only account left, as new, and the page has nothing to show until it is read.
	l, err := r.store.Ledger(ctx)
	if err != nil {
		// The bank is already disconnected, so the admin is not told it failed.
		r.log.Error("the ledger could not be read after a disconnect", "error", err)
		return nil
	}
	var started []int64
	for _, a := range l.Accounts {
		if a.Counts && a.LastRead.IsZero() && !slices.Contains(started, a.Connection) {
			started = append(started, a.Connection)
			if c, ok := find(l, a.Connection); ok && mayAsk(c, r.now()) == nil {
				r.start(a.Connection, &v, false)
			}
		}
	}
	return nil
}

// SetTracking only hides purchases before the day: nothing is asked of the bank or deleted because of it.
func (r *Reader) SetTracking(ctx context.Context, from model.Date) error {
	at, err := r.clock(ctx)
	if err != nil {
		return err
	}
	if from != "" && from > model.Date(at.Format(time.DateOnly)) {
		return model.ErrFuture
	}
	return r.store.UpdateInstallation(ctx, func(i *model.Installation) {
		i.TrackFrom = from
		i.TrackingAsked = true
	})
}

// ChangeBudgets holds the lock so that a read being saved cannot undo what the plan was worked out from.
func (r *Reader) ChangeBudgets(ctx context.Context, e model.BudgetEdit) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	at, err := r.clock(ctx)
	if err != nil {
		return err
	}
	return r.store.ChangeBudgets(ctx, func(l model.Ledger) (model.BudgetPlan, error) {
		return r.rules(l, at).Plan(e)
	})
}

// keep gives what a change of the accounts must save first.
func (r *Reader) keep(ctx context.Context) (func(model.Ledger) model.Kept, error) {
	at, err := r.clock(ctx)
	if err != nil {
		return nil, err
	}
	return func(l model.Ledger) model.Kept { return r.rules(l, at).Keep() }, nil
}

// clock gives the time now in the zone the request works in, as the rules need it.
func (r *Reader) clock(ctx context.Context) (time.Time, error) {
	return r.now().In(model.TimeZone(ctx)), nil
}
