package reader

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

const (
	approvalLasts = 10 * time.Minute
	// clockMargin keeps a fast clock here from asking for longer than the bank gives.
	clockMargin = time.Hour
	currency    = "EUR"
)

// approval is the one just started by the admin. It lives in memory only, and a new one takes its place.
type approval struct {
	state   string
	bank    model.BankInfo
	expires time.Time
	started bool // Start has used the state; Finish removes the approval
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

func (r *Reader) Prepare(ctx context.Context, bank model.BankID) (string, error) {
	all, err := r.bank.Banks(ctx)
	if err != nil {
		r.log.Warn("cannot list the banks", "err", err)
		return "", err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	i, err := r.store.Installation(ctx)
	if err != nil {
		return "", err
	}
	if bank == (model.BankID{}) {
		bank = i.Bank
	}
	if bank != i.Bank {
		if connected, err := r.connected(ctx, i); err != nil {
			return "", err
		} else if connected {
			return "", model.ErrBankFixed
		}
	}
	at := slices.IndexFunc(all, func(b model.BankInfo) bool { return b.BankID == bank })
	if at < 0 {
		return "", model.ErrNotFound
	}
	if bank != i.Bank {
		if err := r.store.UpdateInstallation(ctx, func(i *model.Installation) { i.Bank = bank }); err != nil {
			return "", err
		}
	}
	r.approval = &approval{state: rand.Text(), bank: all[at], expires: time.Now().Add(approvalLasts)}
	return r.approval.state, nil
}

// connected also holds for a database put back from a copy, which comes without the session.
func (r *Reader) connected(ctx context.Context, i model.Installation) (bool, error) {
	if i.Main != "" {
		return true, nil
	}
	_, err := r.store.Session(ctx)
	if errors.Is(err, model.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (r *Reader) Start(ctx context.Context, state string) (string, error) {
	now := time.Now()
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

// Finish goes on when the person closes the page, as the bank's code works only once.
func (r *Reader) Finish(_ context.Context, state, code string, v model.Visitor) error {
	if _, err := r.use(state, true, time.Now()); err != nil {
		return err
	}
	if code == "" {
		r.log.Info("the bank's approval was cancelled")
		return model.ErrNotApproved
	}
	session, err := r.bank.OpenSession(r.ctx, code)
	if err != nil {
		r.log.Warn("cannot finish the bank's approval; the one from before stays in use", "err", err)
		return err
	}
	if err := r.adopt(r.ctx, session, v); err != nil {
		r.log.Warn("did not take the new approval; the one from before stays in use", "err", err)
		return err
	}
	r.log.Info("the bank approved access", "until", session.ValidUntil, "accounts", len(session.Accounts))
	return nil
}

func (r *Reader) adopt(ctx context.Context, session model.Session, v model.Visitor) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	i, err := r.store.Installation(ctx)
	if err != nil {
		return err
	}
	var choices []string
	for _, a := range session.Accounts {
		if a.Currency == currency {
			choices = append(choices, a.Hash)
		}
	}
	if len(choices) == 0 || i.Main != "" && !slices.Contains(choices, i.Main) {
		return model.ErrNoAccount
	}

	y, err := r.store.Sync(ctx)
	if err != nil {
		return err
	}
	// This comes before the session: if the app stops between the two, the next read finds out
	// again that access has ended, where the other order would leave a good approval marked as ended.
	if y.Ended {
		y.Ended = false
		if err := r.store.SaveSync(ctx, i.Main, y); err != nil {
			return err
		}
	}
	if err := r.store.SaveSession(ctx, session); err != nil {
		return err
	}
	if i.Main == "" {
		if len(choices) > 1 {
			return nil
		}
		if err := r.store.SetMain(ctx, choices[0]); err != nil {
			return err
		}
	}
	r.start(&v)
	return nil
}

func (r *Reader) ChooseAccount(ctx context.Context, hash string, v model.Visitor) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	session, err := r.store.Session(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(session.Accounts, func(a model.Account) bool { return a.Hash == hash && a.Currency == currency }) {
		return model.ErrNotFound
	}
	i, err := r.store.Installation(ctx)
	if err != nil {
		return err
	}
	if i.Main == hash && r.current != nil {
		return nil
	}
	if err := r.store.SetMain(ctx, hash); err != nil {
		return err
	}
	r.log.Info("the admin chose the account to show")
	r.start(&v)
	return nil
}
