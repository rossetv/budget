package view

import (
	"context"
	"slices"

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
	page, _, _, err := v.regular(ctx, s, c)
	return page, err
}

// regular gives the page in the person's currency at rate c, and how many payments are still to come in the
// current period, each occurrence of a weekly one counted. The bills are what the pace needs of them, in the
// account's currency: a payment left out is not added as due, though what it paid is still no daily spending.
func (v *View) regular(ctx context.Context, s *sight, c conv) (model.RegularPage, int, rules.Bills, error) {
	left, err := v.store.LeftOut(ctx)
	if err != nil {
		return model.RegularPage{}, 0, rules.Bills{}, err
	}
	secret, err := v.store.StreamSecret(ctx)
	if err != nil {
		return model.RegularPage{}, 0, rules.Bills{}, err
	}
	r := s.money.rules
	period := r.Period(0)
	end := period.Last
	page := model.RegularPage{
		Currency: c.currency(r.Currency()), Last: end,
		Coming: []model.RegularPayment{}, Later: []model.RegularPayment{}, Stopped: []model.RegularPayment{},
	}
	count := 0
	var bills rules.Bills
	inPaid := map[string]bool{} // two rhythms at one shop may both take a purchase
	for _, g := range rules.FindRegularUntil(s.counted(), r.Today(), end, secret) {
		pay := s.regularPayment(g, c, slices.Contains(left, g.ID))
		amount := c.cents(g.Amount) // what it is, though a member is not shown it
		for _, t := range g.Taken {
			if t.Day >= period.First && t.Day <= end && !inPaid[t.ID] {
				inPaid[t.ID] = true
				bills.Paid += t.Amount
			}
		}
		switch {
		case g.Flag == model.RegularStopped:
			page.Stopped = append(page.Stopped, pay)
		case g.Next <= end:
			days := []model.Date{g.Next}
			if g.Cadence == model.CadenceWeekly {
				days = weekDays(g.Next, end)
			}
			page.Coming = append(page.Coming, pay)
			if !pay.LeftOut {
				page.ComingSum += amount * model.Cents(len(days))
				count += len(days)
				for _, d := range days {
					bills.Due = append(bills.Due, rules.Bill{On: d, Amount: g.Amount})
				}
			}
		default:
			page.Later = append(page.Later, pay)
			if !pay.LeftOut {
				page.LaterSum += amount
			}
		}
	}
	if r.Period(0).Budget != nil {
		now := r.Now()
		left := c.cents(now.BudgetLeft)
		page.Left = &left
		// Each part is translated on its own, as the period's are, so that the page's sum of them is this one.
		free := left + c.cents(now.Extra) - page.ComingSum
		page.Free = &free
	}
	return page, count, bills, nil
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
// that a payment is found regular from all of its history. What the person excluded is there too, marked, as
// money that was paid all the same.
func (s *sight) counted() []rules.Purchase {
	var out []rules.Purchase
	for _, b := range s.money.rules.Spending() {
		if b.Excluded && b.ExcludedBy != model.ExcludedPerson || b.As != model.FlowSpending || b.Cost <= 0 || b.Kind == model.KindMove {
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
			ID: b.ID(), Key: key, Name: name, Day: b.Day(), Amount: b.Cost, DirectDebit: b.Entry.Kind == model.EntryDebit,
			Excluded: b.Excluded,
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
