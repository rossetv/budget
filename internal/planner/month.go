package planner

import (
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// Convert turns an amount into the person's own currency, or says there is no rate.
type Convert func(amount model.Cents, currency string) (model.Cents, bool)

// Month is a plan's month. Its sums are in the person's own currency.
type Month struct {
	Left, In, Out model.Cents // Left is below 0 when the month comes up short
	Paid          model.Cents // of Out
	ToPay         model.Cents // of Out: still to pay or set aside
	ToArrive      model.Cents // of In
	LeftOut       []string    // the names of the lines that have no rate and are in no sum
	Lines         []LineMonth // as Plan.Lines
}

// LineMonth is what one line comes to in the month.
type LineMonth struct {
	State        State
	Times        []Time       // those that fall due in the month
	LateBefore   []Time       // earlier ones: late and still worth an alert, or a past one-off's while unpaid
	TickedBefore *Time        // a past one-off's, ticked by hand this month, so that it can be unticked
	DoneBefore   []Time       // a repeating line's of last month, ticked by hand, for as long as a late one would stay
	NotReadSince model.Date   // the account's last read, when that is why a time is unknown
	AccountGone  bool         // the line names an account the person cannot see, so it is ticked by hand
	Counts       model.Cents  // in the line's currency
	CountsNow    *model.Cents // Counts in the person's own currency; nil without a rate
}

// PastOneOff says that the line was due just once, in a month before today's, and from which day a payment
// counts for it.
func (l Line) PastOneOff(today model.Date) (from model.Date, ok bool) {
	if l.Every != model.EveryOnce || l.Start == "" || l.Start >= firstOfMonth(today) {
		return "", false
	}
	from, _, ok = l.Window(lastOfMonth(l.Start))
	return from, ok
}

// OldestPastOneOff is the start of the oldest of those still on the plan, not said to be paid or said so this
// month, or empty. Times are matched from its month on, however long ago; another needs no payment to stay paid.
func (p Plan) OldestPastOneOff() (oldest model.Date) {
	for _, l := range p.Lines {
		paid := slices.ContainsFunc(p.Ticks, func(t Tick) bool { return t.Line == l.ID && t.Paid && t.Due == lastOfMonth(l.Start) })
		if _, ok := l.PastOneOff(p.Today); ok && (!paid || l.Changed >= firstOfMonth(p.Today)) && (oldest == "" || l.Start < oldest) {
			oldest = l.Start
		}
	}
	return oldest
}

// Month gives the month holding today.
func (p Plan) Month(convert Convert) Month {
	first := firstOfMonth(p.Today)
	from := min(first, p.Today.AddDays(-alertUntil))
	if oldest := p.OldestPastOneOff(); oldest != "" {
		from = min(from, oldest)
	}
	times := p.Match(from, lastOfMonth(p.Today))
	m := Month{Lines: make([]LineMonth, len(p.Lines))}
	for i, l := range p.Lines {
		line := &m.Lines[i]
		_, pastOneOff := l.PastOneOff(p.Today)
		for _, t := range times[i] {
			switch {
			case t.Due >= first:
				line.Times = append(line.Times, t)
			case pastOneOff:
				// It stays until it is paid, also where it was added after its month.
				if t.State == StateDue && (t.Maybe == nil || t.Doubt) {
					t.State = StateLate
				}
				switch {
				case t.State != StatePaid:
					line.LateBefore = append(line.LateBefore, t)
				case t.By == ByHand && l.Changed >= first:
					line.TickedBefore = &t
				}
			case (t.State == StateLate || t.Maybe != nil) && t.Due >= p.Today.AddDays(-alertUntil) && t.Due >= l.Created:
				line.LateBefore = append(line.LateBefore, t)
			case t.State == StatePaid && t.By == ByHand && t.Due >= p.Today.AddDays(-alertUntil):
				line.DoneBefore = append(line.DoneBefore, t)
			}
		}
		account, seen := p.Accounts[l.Account]
		line.AccountGone = l.Account != "" && !seen
		line.State = lineState(l, line.Times)
		for _, t := range line.Times {
			if t.State == StateUnknown && seen && t.Due < p.Today && account.Read <= t.Due {
				line.NotReadSince = account.Read
			}
		}

		paid, rest, made := counted(l, line.Times)
		ok := true
		// Each is converted by itself, so that they add up to what is shown of each.
		each := func(amounts []model.Cents) (sum model.Cents) {
			for _, a := range amounts {
				line.Counts += a
				worth, known := convert(a, l.Currency)
				sum, ok = sum+worth, ok && known
			}
			return sum
		}
		paidNow, restNow := each(paid), each(rest)
		// The rest of a time paid in part is what its part leaves of it, so that the two add up to the amount shown.
		for _, t := range line.Times {
			if t.State != StatePaid && len(t.Parts) > 0 {
				part, known := convert(t.Part(), l.Currency)
				paidNow, restNow, ok = paidNow+part, restNow-part, ok && known
			}
		}
		// What was paid in another currency is converted from that one, not by way of the line's.
		for _, t := range made {
			worth, known := convert(*t.Made.Amount, t.Made.Made)
			paidNow, ok = paidNow+worth, ok && known
			if t.Amount != nil {
				line.Counts += *t.Amount
			}
		}
		// Each may fit a figure where their sum does not.
		if !ok || paidNow+restNow > model.MaxFigure {
			m.LeftOut = append(m.LeftOut, l.Name)
			continue
		}
		now := paidNow + restNow
		line.CountsNow = &now
		if l.Incoming {
			m.In += now
			m.ToArrive += restNow
		} else {
			m.Out += now
			m.Paid += paidNow
			m.ToPay += restNow
		}
	}
	m.Left = m.In - m.Out
	return m
}

// share is how many months a line's amount is spread over, 0 when it counts in the months it falls due.
func (l Line) share() model.Cents {
	switch l.Every {
	case model.EveryThreeMonths:
		return 3
	case model.EveryYear:
		return 12
	}
	return 0
}

// counted splits what the line comes to this month into what is paid or has arrived and what is not, an amount
// for each time, one paid in part being in the latter. made are the times paid in another currency than the line's, which are in neither.
func counted(l Line, times []Time) (paid, rest []model.Cents, made []Time) {
	if n := l.share(); n != 0 {
		part := []model.Cents{(l.Amount + n/2) / n}
		if len(times) > 0 && times[0].State == StatePaid {
			return part, nil, nil
		}
		return nil, part, nil
	}
	for _, t := range times {
		switch {
		case t.State != StatePaid:
			rest = append(rest, l.Amount)
		case t.Made != nil:
			made = append(made, t)
		default:
			paid = append(paid, *t.Amount)
		}
	}
	return paid, rest, made
}

func lineState(l Line, times []Time) State {
	if len(times) == 0 {
		if l.share() != 0 {
			return StateAside
		}
		return StateOtherMonth
	}
	for _, worst := range []State{StateLate, StateUnknown, StateDue} {
		for _, t := range times {
			if t.State == worst {
				return worst
			}
		}
	}
	return StatePaid
}
