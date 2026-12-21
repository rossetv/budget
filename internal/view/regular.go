package view

import (
	"context"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

// Regular lists the regular payments found in the household's counted spending, with what is still to come in
// the current period. They are found in the whole history, and a member is then shown no date or old price from
// before their look-back.
func (v *View) Regular(ctx context.Context, p model.Person) (model.RegularPage, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return model.RegularPage{}, err
	}
	c, err := s.conversion(ctx, s.money.rules.Today())
	if err != nil {
		return model.RegularPage{}, err
	}
	page, _, err := v.regular(ctx, s, c)
	return page, err
}

// NewestRead is when the balance of the account in the figures that was read most recently was read, or nil when
// none was. The page itself speaks of the oldest read, as it is the figures that may be old; an alert about
// something that changed need only hear that the banks were read lately.
func (v *View) NewestRead(ctx context.Context, p model.Person) (*time.Time, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return nil, err
	}
	var newest time.Time
	for _, a := range s.counting() {
		if a.InFigures() && a.BalanceRead.After(newest) {
			newest = a.BalanceRead
		}
	}
	return s.updated(newest), nil
}

// regular gives the page in the person's currency at rate c, and how many payments are still to come in the
// current period, each occurrence of a weekly one counted.
func (v *View) regular(ctx context.Context, s *sight, c conv) (model.RegularPage, int, error) {
	left, err := v.store.LeftOut(ctx)
	if err != nil {
		return model.RegularPage{}, 0, err
	}
	secret, err := v.store.StreamSecret(ctx)
	if err != nil {
		return model.RegularPage{}, 0, err
	}
	r := s.money.rules
	end := r.Period(0).Last
	page := model.RegularPage{
		Currency: c.currency(r.Currency()), Last: end,
		Coming: []model.RegularPayment{}, Later: []model.RegularPayment{}, Stopped: []model.RegularPayment{},
	}
	count := 0
	for _, g := range rules.FindRegular(s.counted(), r.Today(), secret) {
		pay := s.regularPayment(g, c, slices.Contains(left, g.ID))
		amount := c.cents(g.Amount) // what it is, though a member is not shown it
		switch {
		case g.Flag == model.RegularStopped:
			page.Stopped = append(page.Stopped, pay)
		case g.Next <= end:
			n := 1
			if g.Cadence == model.CadenceWeekly {
				n = len(weekDays(g.Next, end))
			}
			page.Coming = append(page.Coming, pay)
			if !pay.LeftOut {
				page.ComingSum += amount * model.Cents(n)
				count += n
			}
		default:
			page.Later = append(page.Later, pay)
			if !pay.LeftOut {
				page.LaterSum += amount
			}
		}
	}
	if r.Period(0).Budget != nil {
		left := c.cents(r.Now().BudgetLeft)
		page.Left = &left
		free := left - page.ComingSum
		page.Free = &free
	}
	return page, count, nil
}

// weekDays are the days from first to last a week apart.
func weekDays(first, last model.Date) []model.Date {
	var days []model.Date
	for d := first; d <= last; d = d.AddDays(7) {
		days = append(days, d)
	}
	return days
}

// counted is the money out that counts as spending, from the tracking start on and whatever the look-back, so
// that a payment is found regular from all of its history.
func (s *sight) counted() []rules.Purchase {
	var out []rules.Purchase
	for _, b := range s.money.rules.Spending() {
		if b.Excluded || b.As != model.FlowSpending || b.Cost <= 0 || b.Kind == model.KindMove {
			continue
		}
		merchant := model.MerchantOf(b.Entry, s.ledger.Accounts)
		key := model.MerchantKey(merchant)
		if key == "" {
			continue
		}
		name := merchant
		if custom := s.merchants[key].Custom; custom != "" {
			name = custom
		}
		out = append(out, rules.Purchase{
			Key: key, Name: name, Day: b.Day(), Amount: b.Cost, DirectDebit: b.Entry.Kind == model.EntryDebit,
		})
	}
	return out
}

// regularPayment translates what the rules found for the page.
func (s *sight) regularPayment(g rules.Regular, c conv, leftOut bool) model.RegularPayment {
	p := model.RegularPayment{
		Stream: g.ID, Name: g.Name, Cadence: g.Cadence, Day: g.Rhythm.Day, DirectDebit: g.DirectDebit,
		Amount: c.cents(g.Amount), Next: g.Next, Flag: g.Flag, LastSeen: g.LastSeen, LeftOut: leftOut,
	}
	if g.Flag != model.RegularNone {
		// While a flag is up the latest payment is the one that raised it.
		p.FlagDay = g.LastSeen
	}
	if g.Cadence == model.CadenceWeekly {
		p.Day %= 7 // the rules count from Monday as 1 to Sunday as 7
	}
	// What was paid before the look-back is not shown: not when, nor at what price. A payment still running shows
	// the charge it is expected to make; a stopped one, which has nothing to come, shows no amount.
	from := s.money.from()
	if from != "" && g.LastSeen < from {
		p.LastSeen = ""
		if g.Flag == model.RegularStopped {
			p.Amount = 0
		}
	}
	if g.Previous != nil && (from == "" || g.PreviousDay >= from) {
		prev := c.cents(*g.Previous)
		p.Previous = &prev
	}
	if p.Previous == nil && (g.Flag == model.RegularUp || g.Flag == model.RegularDown) {
		p.Flag = model.RegularNone
	}
	return p
}
