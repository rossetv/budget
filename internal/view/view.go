// Package view decides what one person may see. The page and Claude both get their figures here and
// nowhere else. It works from the store alone and never asks a bank.
package view

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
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
	goals model.GoalStore // nil when the store keeps none
	now   func() time.Time
	fx    model.Rates // the daily rates amounts are translated at; nil knows none
}

var _ model.View = (*View)(nil)

// Option changes how New builds a View.
type Option func(*View)

// WithFX gives the exchange rates a person's own currency is translated at. Without them every amount stays in
// the account's currency.
func WithFX(r model.Rates) Option { return func(v *View) { v.fx = r } }

func New(store model.Store, now func() time.Time, opts ...Option) *View {
	v := &View{store: store, now: now}
	v.goals, _ = store.(model.GoalStore)
	for _, o := range opts {
		o(v)
	}
	return v
}

// keptDays are the day rates a request has read, from from to its day.
type keptDays struct {
	from model.Date
	days []model.DayRates
}

// rateDays reads the national bank's day rates that name the currency of any purchase in the ledger. A page
// still shows without them, so a failed read leaves purchases with no original. What a ledger needs is cut from
// what kept has already, where that reaches back far enough.
func (v *View) rateDays(ctx context.Context, kept *keptDays, l model.Ledger, at time.Time) []model.DayRates {
	var earliest model.Date
	for _, e := range l.Entries {
		if d := e.Day(); earliest == "" || d < earliest {
			earliest = d
		}
	}
	if earliest == "" {
		return nil
	}
	// A day rate names a payment up to a week after it, as the rules read them; the read stops 410 days back so the page's cost does not grow with history, so older payments show no original (the rates stay stored).
	from := earliest.AddDays(-7)
	if oldest := model.DateOf(at).AddDays(-410); from < oldest {
		from = oldest
	}
	if kept.days != nil && from >= kept.from {
		i, _ := slices.BinarySearchFunc(kept.days, from, func(d model.DayRates, day model.Date) int { return cmp.Compare(d.Day, day) })
		return kept.days[i:]
	}
	days, err := v.store.RatesBetween(ctx, from, model.DateOf(at))
	if err != nil {
		slog.WarnContext(ctx, "reading exchange rates", "err", err)
		return nil
	}
	kept.from, kept.days = from, days
	return days
}

func (v *View) Period(ctx context.Context, p model.Person, ago int) (model.PeriodPage, error) {
	return v.period(ctx, p, ago, false)
}

// PeriodBoth is for Claude, who gets the account's own amounts beside the translated ones.
func (v *View) PeriodBoth(ctx context.Context, p model.Person, ago int) (model.PeriodPage, error) {
	return v.period(ctx, p, ago, true)
}

func (v *View) period(ctx context.Context, p model.Person, ago int, both bool) (model.PeriodPage, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return model.PeriodPage{}, err
	}
	sum, err := s.money.period(ago)
	if err != nil {
		return model.PeriodPage{}, err
	}
	every := func(model.Account) bool { return true }
	missing := func(a model.Account) bool { return !a.InFigures() }
	unusable := func(a model.Account) bool { return s.me.Admin && a.State != model.AccountOpen }
	page := model.PeriodPage{
		State:      s.state(),
		Unticked:   s.unticked(),
		Banks:      s.banks(),
		Accounts:   s.countingNames(every, s.told),
		Missing:    s.countingNames(missing, s.told),
		Currency:   s.money.rules.Currency(),
		Me:         s.me.ID,
		People:     faces(s.people),
		Today:      s.money.rules.Today(),
		TimeZone:   s.at.Location().String(),
		Freshness:  s.freshness(),
		Due:        s.due(),
		Access:     s.access(),
		Unusable:   s.countingNames(unusable, s.told),
		TrackFrom:  s.ledger.Installation.TrackFrom,
		Categories: s.categoryList(),
	}
	if s.inFigures() {
		page.Oldest, page.Limited = s.money.oldest(), s.money.limited()
		page.Period = s.figures(sum)
		c, err := s.conversion(ctx, s.stands(ago, sum.Last))
		if err != nil {
			return model.PeriodPage{}, err
		}
		page.Rate, page.Currency = c.line, c.currency(page.Currency)
		var toCome *model.StillToCome
		if ago == 0 {
			coming, count, bills, err := v.regular(ctx, s, c)
			if err != nil {
				return model.PeriodPage{}, err
			}
			if page.Period.Now.Pace != nil {
				page.Period.Now.Pace = rules.PaceWith(page.Today, sum, *page.Period.Now, bills)
			}
			if count > 0 {
				toCome = &model.StillToCome{Amount: coming.ComingSum, By: sum.Last, Count: count}
			}
		}
		if c.active() && both {
			page.InAccount = page.Period
		}
		page.Period = c.figures(page.Period)
		page.Period.StillToCome = toCome
		if ago == 0 && !both {
			page.Coach = v.coach(ctx, goalSight{sight: s, own: s.money.rules.Currency(), conv: c}, sum)
		}
	}
	return page, nil
}

func (v *View) Purchases(ctx context.Context, p model.Person, from, to model.Date) (model.PurchaseList, error) {
	return v.list(ctx, p, func(b model.Spending) bool {
		return b.Day() >= from && (to == "" || b.Day() <= to)
	})
}

// Purchase gives a list of one, found by Purchase.ID: from the shared budget's purchases, else from every
// account the person may see. To a person with a limit, an older purchase, one of an account they may not see
// and one that does not exist give the same ErrOutOfReach, so that nobody learns which it was. Without a limit
// it is ErrNotFound.
func (v *View) Purchase(ctx context.Context, p model.Person, id string) (model.PurchaseList, error) {
	s, list, err := v.listed(ctx, p, func(b model.Spending) bool { return b.ID() == id })
	if err != nil || len(list.Purchases) > 0 {
		return list, err
	}
	every := func(seenAccount) bool { return true }
	found, currency, err := v.beyond(ctx, s, list.Currency, every, func(e model.Entry) bool { return e.ID() == id })
	switch {
	case err != nil:
		return model.PurchaseList{}, err
	case len(found) > 0:
		list.Purchases, list.Currency = found, currency
		return list, nil
	case list.Since != "" && list.Since == list.TrackFrom:
		return model.PurchaseList{}, &model.NotTrackedError{From: list.TrackFrom}
	case list.Since != "":
		return model.PurchaseList{}, &OutOfReachError{Since: list.Since}
	}
	return model.PurchaseList{}, model.ErrNotFound
}

// Private gives the purchases that keep takes among those p may see on accounts that do not count, with the
// currency their amounts are meant to be in. It reads the statements once, however many it takes.
func (v *View) Private(ctx context.Context, p model.Person, keep func(model.Entry) bool) ([]model.Purchase, model.Currency, error) {
	s, list, err := v.listed(ctx, p, func(model.Spending) bool { return false })
	if err != nil {
		return nil, model.Currency{}, err
	}
	every := func(seenAccount) bool { return true }
	found, currency, err := v.beyond(ctx, s, list.Currency, every, keep)
	return slices.DeleteFunc(found, func(p model.Purchase) bool { return !p.Private }), currency, err
}

func (v *View) list(ctx context.Context, p model.Person, wanted func(model.Spending) bool) (model.PurchaseList, error) {
	_, list, err := v.listed(ctx, p, wanted)
	return list, err
}

// listed is list, with the sight it was read through.
func (v *View) listed(ctx context.Context, p model.Person, wanted func(model.Spending) bool) (*sight, model.PurchaseList, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return nil, model.PurchaseList{}, err
	}
	list := model.PurchaseList{
		Freshness: s.freshness(), Currency: s.money.rules.Currency(), Since: s.money.from(),
		TrackFrom: s.ledger.Installation.TrackFrom, Purchases: []model.Purchase{},
	}
	for _, b := range s.money.spending() {
		if wanted(b) {
			list.Purchases = append(list.Purchases, s.purchase(b))
		}
	}
	return s, list, s.translate(ctx, &list)
}

// translate gives each purchase the rate of the period it falls in. When any of them has none, all stay in the
// account's currency and say why, so that one list never mixes two.
func (s *sight) translate(ctx context.Context, list *model.PurchaseList) error {
	if _, ok := s.wanted(); !ok {
		return nil
	}
	rates := map[int]conv{}
	each := make([]conv, len(list.Purchases))
	for i, p := range list.Purchases {
		ago := max(s.money.rules.Ago(p.Date), 0)
		c, seen := rates[ago]
		if !seen {
			var err error
			if c, err = s.conversion(ctx, s.stands(ago, s.money.rules.Period(ago).Last)); err != nil {
				return err
			}
			rates[ago] = c
		}
		if !c.active() {
			for j := range list.Purchases {
				list.Purchases[j].Rate = c.line
			}
			return nil
		}
		each[i] = c
	}
	if len(each) == 0 {
		c, err := s.conversion(ctx, s.money.rules.Today())
		if err == nil && c.active() {
			list.Currency = c.line.To
		}
		return err
	}
	for i, c := range each {
		list.Purchases[i] = c.purchase(list.Purchases[i])
		list.Purchases[i].Rate = c.line
	}
	list.Currency = each[0].line.To
	return nil
}

// Profile gives the admin every way of paying, as Settings does; a member only their own.
func (v *View) Profile(ctx context.Context, p model.Person) (model.Profile, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return model.Profile{}, err
	}
	out := model.Profile{Person: detail(s.me), People: faces([]model.Person{s.me}), AccountCurrency: s.money.rules.Currency(),
		Categories: s.categoryList()}
	if s.me.Admin {
		out.People = faces(s.people)
		out.Ways, _ = s.ways(s.money.everything())
	} else {
		if s.money.since != "" {
			// Left out, a card of theirs used only before the start would tell of that use: it is listed as unused.
			s.usedBefore = nil
		}
		out.Ways, _ = s.ways(s.money.spending())
		out.Ways = slices.DeleteFunc(out.Ways, func(w model.OwnedWay) bool { return w.Person != s.me.ID })
	}
	if _, ok := s.wanted(); ok {
		c, err := s.conversion(ctx, s.money.rules.Today())
		if err != nil {
			return model.Profile{}, err
		}
		out.Rate = c.line
	}
	return out, nil
}

// lookAtSettings is the admin's look at what the whole household has, whatever their own look-back.
func (v *View) lookAtSettings(ctx context.Context) (*sight, error) {
	s, err := v.lookAs(ctx, isAdmin)
	if err != nil {
		return nil, err
	}
	s.money.rules, s.money.since = s.goalRules, ""
	return s, nil
}

func (v *View) Settings(ctx context.Context) (model.Settings, error) {
	s, err := v.lookAtSettings(ctx)
	if err != nil {
		return model.Settings{}, err
	}
	out := s.settings()
	if _, ok := s.wanted(); ok {
		c, err := s.conversion(ctx, s.money.rules.Today())
		if err != nil {
			return model.Settings{}, err
		}
		out.Rate = c.line
		if err := s.translateEarlier(ctx, out.Budgets.Entries); err != nil {
			return model.Settings{}, err
		}
	}
	return out, nil
}

func (v *View) Setup(ctx context.Context) (model.Setup, error) {
	s, err := v.lookAtSettings(ctx)
	if errors.Is(err, ErrNobody) {
		return model.Setup{Step: model.SetupClaim}, nil
	}
	if err != nil {
		return model.Setup{}, err
	}
	settings := s.settings()
	if err := v.sayWhoKeeps(ctx, settings.People); err != nil {
		return model.Setup{}, err
	}
	return model.Setup{
		Step: s.setupStep(), Bank: s.ledger.Installation.Bank, Settings: &settings,
		Today: s.money.rules.Today(), Earliest: s.earliest,
	}, nil
}

// sayWhoKeeps marks those with a plan or a thing kept by hand, and reads nothing else of either.
func (v *View) sayWhoKeeps(ctx context.Context, people []model.PersonDetail) error {
	planners, err := v.store.PlanOwners(ctx)
	if err != nil {
		return err
	}
	for i, p := range people {
		assets, err := v.store.Assets(ctx, model.Person{ID: p.ID})
		if err != nil {
			return err
		}
		own := func(a model.Asset) bool { return a.Owner == p.ID }
		people[i].Keeps = slices.Contains(planners, p.ID) || slices.ContainsFunc(assets, own)
	}
	return nil
}

func (v *View) PreviewBudgets(ctx context.Context, e model.BudgetEdit) (model.BudgetOutlook, error) {
	l, goals, at, err := v.ledgers(ctx)
	if err != nil {
		return model.BudgetOutlook{}, err
	}
	return rules.NewWithGoals(l, at, nil, goals).Outlook(e)
}

func (v *View) PreviewTracking(ctx context.Context, c model.TrackingChange) (model.TrackingPreview, error) {
	l, at, err := v.ledger(ctx)
	if err != nil {
		return model.TrackingPreview{}, err
	}
	r := rules.New(l, at)
	if c.From > r.Today() {
		return model.TrackingPreview{}, model.ErrFuture
	}
	return model.TrackingPreview{Hidden: r.Hidden(c.From)}, nil
}
