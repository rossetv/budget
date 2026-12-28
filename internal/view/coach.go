package view

import (
	"cmp"
	"context"
	"log/slog"
	"math"
	"slices"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

const (
	// A shop's fourth visit in visitDays is remarked on when that is visitsAbove its weekly average over the
	// averagedWeeks before.
	visitDays     = 7
	visitNumber   = 4
	visitsAbove   = 2
	averagedWeeks = 4
)

// coach gives what the piggy goes by in the current period sum, or nil when it cannot be worked out: the home
// screen is shown without it rather than not at all.
func (v *View) coach(ctx context.Context, s goalSight, sum model.PeriodSum) *model.Coach {
	out, err := v.coachOf(ctx, s, sum)
	if err != nil {
		slog.WarnContext(ctx, "working out the coach", "err", err)
		return nil
	}
	return out
}

func (v *View) coachOf(ctx context.Context, s goalSight, sum model.PeriodSum) (*model.Coach, error) {
	week, _ := rules.LimitWindow(model.LimitWeek, s.money.rules.Today(), sum.Period)
	lines, err := v.coachLines(ctx, s, sum, week)
	if err != nil {
		return nil, err
	}
	before, err := coachBefore(ctx, s)
	if err != nil {
		return nil, err
	}
	out := &model.Coach{Week: week, Lines: lines, Before: before}
	bills := s.bills()
	out.Marks = s.coachMarks(sum, bills)
	out.Quiet, out.Since = s.quiet(bills)
	return out, nil
}

// shopKey is the merchant key of a purchase, and empty for one with no shop.
func (s *sight) shopKey(b model.Spending) string {
	return model.MerchantKey(model.MerchantOf(b.Entry, s.ledger.Accounts))
}

func (s *sight) categoryID(b model.Spending) int64 {
	_, id := s.categoryOf(b, s.merchants[s.shopKey(b)])
	return id
}

// paidFor says that the row is a purchase that counts, not money back or moved.
func paidFor(b model.Spending) bool { return !b.Excluded && b.As == model.FlowSpending && b.Cost > 0 }

// knownFrom is the first day of which this person knows what was spent: where their look-back or the tracking
// start cuts, else where the purchases begin. A look-back counts even with nothing older stored, so that the
// answer does not tell which it is.
func (s *sight) knownFrom() model.Date {
	m := s.money
	from := m.from()
	switch {
	case m.since == "":
		if all := m.rules.Spending(); len(all) > 0 {
			from = max(from, all[len(all)-1].Day())
		}
	case m.reach() > 0:
		// since is the start of the look-back's period only where that period exists. With no purchase they can
		// see in it, its existence would tell of an older one, so the look-back's own first day counts.
		last := m.rules.Frame(m.reach()).Last
		if !slices.ContainsFunc(m.spending(), func(b model.Spending) bool { return b.Day() <= last }) {
			from = max(firstDay(s.me.LookBack, m.rules.Today()), m.track)
		}
	}
	return from
}

// bills gives the purchases that are bills. Regular payments are found in what this person may see alone.
func (s *sight) bills() map[string]bool {
	seen := slices.DeleteFunc(s.counted(), func(p rules.Purchase) bool { return p.Day < s.money.since })
	today := s.money.rules.Today()
	out := map[string]bool{}
	for _, g := range rules.FindRegularUntil(seen, today, today, nil) {
		for _, t := range g.Taken {
			out[t.ID] = true
		}
	}
	for _, b := range s.money.spending() {
		if paidFor(b) && (b.Entry.Kind == model.EntryDebit || s.categoryID(b) == model.CategoryBills) {
			out[b.ID()] = true
		}
	}
	return out
}

func (s *sight) coachMarks(sum model.PeriodSum, bills map[string]bool) []model.CoachMark {
	marks := []model.CoachMark{}
	known := s.knownFrom()
	visits := map[string][]model.Date{} // oldest first
	all := s.money.spending()
	// A fourth visit looks no further back than this from the purchase it marks.
	counts := sum.First.AddDays(1 - visitDays - averagedWeeks*visitDays)
	for _, b := range slices.Backward(all) {
		if b.Day() < counts || !paidFor(b) {
			continue
		}
		day, key := b.Day(), s.shopKey(b)
		fourth := false
		if key != "" {
			visits[key] = append(visits[key], day)
			recent, earlier := 0, 0
			week := day.AddDays(1 - visitDays)
			first := week.AddDays(-averagedWeeks * visitDays)
			for _, d := range visits[key] {
				switch {
				case d >= week:
					recent++
				case d >= first:
					earlier++
				}
			}
			fourth = first >= known && recent == visitNumber && earlier <= (visitNumber-visitsAbove)*averagedWeeks
		}
		if day < sum.First || day > sum.Last {
			continue
		}
		var kind model.CoachMarkKind
		switch {
		case s.categoryID(b) == model.CategoryHealth:
			kind = model.MarkSpared
		case bills[b.ID()]:
			kind = model.MarkBill
		case fourth:
			kind = model.MarkFourth
		default:
			continue
		}
		marks = append(marks, model.CoachMark{ID: b.ID(), Kind: kind})
	}
	return marks
}

// quiet counts the whole days up to yesterday on which only bills were paid, and gives the first of them.
func (s *sight) quiet(bills map[string]bool) (int, model.Date) {
	today := s.money.rules.Today()
	updated := s.freshness().Updated
	// A day is quiet only once the bank has had its say today: purchases turn up late.
	if updated == nil || model.DateOf(updated.In(s.at.Location())) != today {
		return 0, ""
	}
	known := s.knownFrom()
	if known == "" {
		return 0, ""
	}
	first := known
	for _, b := range s.money.spending() {
		if paidFor(b) && !bills[b.ID()] && b.Day() <= today {
			first = max(first, b.Day().AddDays(1))
			break // they are newest first
		}
	}
	days := first.DaysTo(today)
	if days <= 0 {
		return 0, ""
	}
	return int(days), first
}

// coachLine is a line with what was spent and the line itself, both doubled so that 1.5 times a figure stays
// whole.
type coachLine struct {
	model.CoachLine
	spent, line model.Cents
}

// graded fills the share and, when over, the step: just over up to 1.25 times the line, well over up to 1.6.
func (l coachLine) graded(over bool) coachLine {
	l.Share = math.Round(float64(max(l.spent, 0))/float64(l.line)*100) / 100
	switch {
	case !over:
	case l.spent*4 <= l.line*5:
		l.Step = 1
	case l.spent*5 <= l.line*8:
		l.Step = 2
	default:
		l.Step = 3
	}
	return l
}

// coachLines gives a line for each category with a limit whose state can be told, and for each without one
// whose usual month is in sight.
func (v *View) coachLines(ctx context.Context, s goalSight, sum model.PeriodSum, week model.Date) ([]model.CoachLine, error) {
	limits, err := v.limitsOf(ctx, s)
	if err != nil {
		return nil, err
	}
	spentSince := map[int64]bool{}
	for _, b := range s.money.spending() {
		if paidFor(b) && b.Day() >= week {
			spentSince[s.categoryID(b)] = true
		}
	}

	var lines []coachLine
	for _, r := range limits.Rows {
		if r.State == "" || r.Limit <= 0 {
			continue
		}
		l := coachLine{CoachLine: model.CoachLine{Category: r.Category, Set: true, First: r.First, State: r.State}, spent: 2 * r.Spent, line: 2 * r.Limit}
		lines = append(lines, l.graded(r.State == model.LimitOver))
	}

	// Without a limit a category is over only when it is past the line by a day's share of the budget too.
	var day model.Cents
	if sum.Budget != nil {
		day = s.conv.cents(*sum.Budget) / model.Cents(max(sum.First.DaysTo(sum.Last)+1, 1))
	}
	month, _ := rules.LimitWindow(model.LimitMonth, s.money.rules.Today(), sum.Period)
	for _, u := range limits.Unset {
		switch u.ID {
		case model.CategoryHealth, model.CategoryBills, model.CategoryCash, model.CategoryFees:
			continue
		}
		if u.Usual.Month == nil {
			continue
		}
		l := coachLine{CoachLine: model.CoachLine{Category: u.ID, First: month}, spent: 2 * u.Spent, line: 3 * *u.Usual.Month}
		lines = append(lines, l.graded(l.spent > l.line && l.spent-l.line >= 2*day))
	}

	slices.SortStableFunc(lines, func(a, b coachLine) int { return cmp.Compare(b.spent-b.line, a.spent-a.line) })
	out := []model.CoachLine{}
	for _, l := range lines {
		l.Spent = spentSince[l.Category]
		out = append(out, l.CoachLine)
	}
	return out, nil
}

// coachBefore is the period before, in the page's currency at that period's own rate. It is nil where there
// is none, it had no budget, the person may not see all of it, or it has no rate to go with the page's. Under a
// look-back it also takes a purchase they can see in or before it, else its being there would tell of an older one.
func coachBefore(ctx context.Context, s goalSight) (*model.CoachBefore, error) {
	r := s.money.rules
	if r.Oldest() < 1 {
		return nil, nil
	}
	sum := r.Period(1)
	// A period that begins on the tracking start and is shorter than its rhythm was cut by it.
	cut := sum.First == s.money.track && int(sum.First.DaysTo(sum.Last))+1 < r.Length(1)
	unseen := s.money.since != "" && !slices.ContainsFunc(s.money.spending(), func(b model.Spending) bool { return b.Day() <= sum.Last })
	if s.money.since > sum.First || unseen || cut || sum.LeftOver == nil {
		return nil, nil
	}
	left := *sum.LeftOver
	if s.conv.active() {
		c, err := s.conversion(ctx, s.stands(1, sum.Last))
		if err != nil || !c.active() {
			return nil, err
		}
		left = c.cents(left)
	}
	return &model.CoachBefore{First: sum.First, Every: sum.Every, LeftOver: left}, nil
}
