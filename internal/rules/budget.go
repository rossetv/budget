// Package rules turns stored bank entries into weeks, spending, the weekly budget, Extra and the pace.
// It is given the moment to work from, and knows nothing of who is looking.
package rules

import (
	"cmp"
	"slices"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// Stored is what the figures are worked out from.
type Stored struct {
	Entries  []model.Entry   // of the shown account
	Traces   []model.Trace   // of every other account
	Accounts []model.Account // the approved ones, whose holder and IBANs tell the owner's own accounts
}

// Budget holds every stored week, cut at the top-up's weekday, as seen from one day.
type Budget struct {
	today     model.Date
	weekday   time.Weekday
	topUps    map[model.Date]model.Cents // by the first day of the week they came in
	oldest    model.Date
	purchases []Purchase
}

// Purchase is spending, or money back for it.
type Purchase struct {
	model.Entry
	Cost model.Cents // negative for money back
	Way  model.Way
	At   time.Time // in the household's time zone; zero when the bank gives no time on the booking date
}

// Week is seven days from the top-up's weekday, which is Monday while no top-up is known.
type Week struct {
	Ago       int
	Start     model.Date
	End       model.Date // the last day
	NextTopUp model.Date // the day after End
	TopUp     *model.Cents
	Spent     model.Cents  // money back taken off, so it can be negative
	LeftOver  *model.Cents // earlier weeks with a top-up only; negative when more was spent
	Days      []Day        // newest first, only days with purchases
}

type Day struct {
	Date      model.Date
	Total     model.Cents
	Purchases []Purchase // newest first, then those without a time
}

// New works everything out as of now, with days and times in loc.
func New(s Stored, loc *time.Location, now time.Time) *Budget {
	b := &Budget{today: model.DateOf(now.In(loc)), weekday: time.Monday}
	own := newOwner(s)
	var arrivals []arrival
	for _, e := range s.Entries {
		if e.Status != model.StatusBooked && e.Status != model.StatusPending {
			continue
		}
		if b.oldest == "" || e.BookingDate < b.oldest {
			b.oldest = e.BookingDate
		}
		at := timeOf(e, loc)
		switch own.kindOf(e) {
		case kindSpending:
			b.purchases = append(b.purchases, Purchase{Entry: e, Cost: e.Amount, Way: wayOf(e), At: at})
		case kindRefund:
			b.purchases = append(b.purchases, Purchase{Entry: e, Cost: -e.Amount, Way: wayOf(e), At: at})
		case kindOwnMove:
			if !e.Credit {
				continue
			}
			minute := noMinute
			if !at.IsZero() {
				minute = at.Hour()*60 + at.Minute()
			}
			arrivals = append(arrivals, arrival{stream{own.references[e.Reference], e.BookingDate.Weekday()}, e.BookingDate, minute, e.Amount})
		}
	}
	slices.SortStableFunc(b.purchases, newestFirst)
	if weekday, topUps, ok := learnTopUp(arrivals, b.today); ok {
		b.weekday, b.topUps = weekday, map[model.Date]model.Cents{}
		// Where the weekday changed, one week can hold the last old one and the first new one: the later one counts.
		for _, t := range topUps {
			b.topUps[b.weekStart(t.day)] = t.amount
		}
	}
	return b
}

// A purchase without a time has the zero time, which puts it last in its day.
func newestFirst(a, b Purchase) int {
	return cmp.Or(cmp.Compare(b.BookingDate, a.BookingDate), b.At.Compare(a.At), cmp.Compare(a.Reference, b.Reference))
}

// Today is the household's day at the moment given to New.
func (b *Budget) Today() model.Date { return b.today }

// WeekOf counts how many weeks back a day lies: 0 is this week.
func (b *Budget) WeekOf(d model.Date) int {
	return b.weekStart(d).DaysTo(b.weekStart(b.today)) / 7
}

// Oldest is how many weeks back the stored entries reach.
func (b *Budget) Oldest() int {
	if b.oldest == "" {
		return 0
	}
	return max(0, b.WeekOf(b.oldest))
}

// Purchases gives all spending and money back, newest first, and within a day those without a time last.
func (b *Budget) Purchases() []Purchase { return b.purchases }

// Week gives this week for 0 and earlier ones for more. Past Oldest it is empty.
func (b *Budget) Week(ago int) Week {
	start := b.weekStart(b.today).AddDays(-7 * ago)
	w := Week{Ago: ago, Start: start, End: start.AddDays(6), NextTopUp: start.AddDays(7), Days: []Day{}}
	for _, p := range b.purchases {
		if p.BookingDate < w.Start || p.BookingDate > w.End {
			continue
		}
		if n := len(w.Days); n == 0 || w.Days[n-1].Date != p.BookingDate {
			w.Days = append(w.Days, Day{Date: p.BookingDate})
		}
		day := &w.Days[len(w.Days)-1]
		day.Purchases = append(day.Purchases, p)
		day.Total += p.Cost
		w.Spent += p.Cost
	}
	if amount, ok := b.topUps[start]; ok {
		w.TopUp = &amount
		if ago > 0 {
			over := amount - w.Spent
			w.LeftOver = &over
		}
	}
	return w
}

// Now splits the balance into this week's budget and Extra, and says how the spending is going.
func (b *Budget) Now(balance model.Cents) model.Now {
	w := b.Week(0)
	left := budgetLeft(w, balance)
	pace := b.pace(w, balance, left)
	return model.Now{Balance: balance, BudgetLeft: left, Extra: balance - left, Pace: &pace}
}

func (b *Budget) weekStart(d model.Date) model.Date {
	return d.AddDays(-(int(d.Weekday()-b.weekday+7) % 7))
}

// budgetLeft is never more than the balance, since money moved out can leave less than was unspent.
func budgetLeft(w Week, balance model.Cents) model.Cents {
	if w.TopUp == nil {
		return 0
	}
	return max(0, min(*w.TopUp-w.Spent, balance))
}
