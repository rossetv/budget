// Package view decides what one person may see. The page and Claude both get their figures here and
// nowhere else. It works from the store alone and never asks a bank.
package view

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rates"
	"github.com/rossetv/budget/internal/rules"
)

// ErrNobody is for someone who is not, or no longer, one of the people.
var ErrNobody = errors.New("not one of the people")

// OutOfReachError is an ErrOutOfReach that says how far back the person can see.
type OutOfReachError struct{ Since model.Date }

func (e *OutOfReachError) Error() string {
	return "not among what this person may see, which goes back to " + string(e.Since)
}
func (e *OutOfReachError) Unwrap() error { return model.ErrOutOfReach }

// View implements model.View. Of the Person it is given it uses only the ID: the rest is read from the
// store each time, so that a change or a removal counts at once. A removed person gets ErrNobody.
type View struct {
	store model.Store
	now   func() time.Time
	rates *rates.Table // nil for the packed table
}

var _ model.View = (*View)(nil)

// Option changes how New builds a View.
type Option func(*View)

// WithRates names the currency a purchase was paid in from the given table of exchange rates instead of the packed one.
func WithRates(t rates.Table) Option { return func(v *View) { v.rates = &t } }

func New(store model.Store, now func() time.Time, opts ...Option) *View {
	v := &View{store: store, now: now}
	for _, o := range opts {
		o(v)
	}
	return v
}

func (v *View) rulesOn(l model.Ledger, at time.Time) *rules.Rules {
	if v.rates == nil {
		return rules.New(l, at)
	}
	return rules.NewWith(l, at, *v.rates)
}

func (v *View) Period(ctx context.Context, p model.Person, ago int) (model.PeriodPage, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return model.PeriodPage{}, err
	}
	sum, err := s.money.period(ago)
	if err != nil {
		return model.PeriodPage{}, err
	}
	page := model.PeriodPage{
		State:     s.state(),
		Banks:     s.banks(),
		Accounts:  s.accountNames(func(a model.Account) bool { return a.Counts }),
		Missing:   s.accountNames(func(a model.Account) bool { return a.Counts && !a.InFigures() }),
		Currency:  s.money.rules.Currency(),
		Me:        s.me.ID,
		People:    faces(s.people),
		Today:     s.money.rules.Today(),
		Freshness: s.freshness(),
		Due:       s.due(),
		Access:    s.access(),
		Unusable:  []string{},
	}
	if s.me.Admin {
		page.Unusable = s.accountNames(func(a model.Account) bool { return a.Counts && a.State != model.AccountOpen })
	}
	if s.inFigures() {
		page.Oldest, page.Limited = s.money.oldest(), s.money.limited()
		page.Period = s.figures(sum)
	}
	return page, nil
}

func (v *View) Purchases(ctx context.Context, p model.Person, from, to model.Date) (model.PurchaseList, error) {
	return v.list(ctx, p, func(b model.Spending) bool {
		return b.Day() >= from && (to == "" || b.Day() <= to)
	})
}

// Purchase gives a list of one, found by Purchase.ID. To a person with a limit, an older purchase and one
// that does not exist give the same ErrOutOfReach, so that nobody learns which it was. Without a limit it
// is ErrNotFound.
func (v *View) Purchase(ctx context.Context, p model.Person, id string) (model.PurchaseList, error) {
	list, err := v.list(ctx, p, func(b model.Spending) bool { return b.ID() == id })
	switch {
	case err != nil || len(list.Purchases) > 0:
		return list, err
	case list.Since != "":
		return model.PurchaseList{}, &OutOfReachError{Since: list.Since}
	}
	return model.PurchaseList{}, model.ErrNotFound
}

func (v *View) list(ctx context.Context, p model.Person, wanted func(model.Spending) bool) (model.PurchaseList, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return model.PurchaseList{}, err
	}
	list := model.PurchaseList{
		Freshness: s.freshness(), Currency: s.money.rules.Currency(), Since: s.money.since, Purchases: []model.Purchase{},
	}
	for _, b := range s.money.spending() {
		if wanted(b) {
			list.Purchases = append(list.Purchases, s.purchase(b))
		}
	}
	return list, nil
}

// Profile gives the admin every way of paying, as Settings does; a member only their own.
func (v *View) Profile(ctx context.Context, p model.Person) (model.Profile, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return model.Profile{}, err
	}
	if s.me.Admin {
		return model.Profile{Person: detail(s.me), People: faces(s.people), Ways: s.ways(s.money.everything())}, nil
	}
	ways := slices.DeleteFunc(s.ways(s.money.spending()), func(w model.OwnedWay) bool { return w.Person != s.me.ID })
	return model.Profile{Person: detail(s.me), People: faces([]model.Person{s.me}), Ways: ways}, nil
}

func (v *View) Settings(ctx context.Context) (model.Settings, error) {
	s, err := v.lookAs(ctx, isAdmin)
	if err != nil {
		return model.Settings{}, err
	}
	return s.settings(), nil
}

func (v *View) Setup(ctx context.Context) (model.Setup, error) {
	s, err := v.lookAs(ctx, isAdmin)
	if errors.Is(err, ErrNobody) {
		return model.Setup{Step: model.SetupClaim}, nil
	}
	if err != nil {
		return model.Setup{}, err
	}
	settings := s.settings()
	return model.Setup{Step: s.setupStep(), Bank: s.ledger.Installation.Bank, Settings: &settings}, nil
}

func (v *View) PreviewBudget(ctx context.Context, c model.BudgetChange) (model.BudgetPreview, error) {
	l, at, err := v.ledger(ctx)
	if err != nil {
		return model.BudgetPreview{}, err
	}
	_, kept, err := v.rulesOn(l, at).Change(c)
	if err != nil || len(kept.Periods) == 0 {
		return model.BudgetPreview{}, err
	}
	return model.BudgetPreview{From: kept.Periods[len(kept.Periods)-1].Last.AddDays(1)}, nil
}
