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
	bills := s.bills()
	lines, err := v.coachLines(ctx, s, sum, week, bills)
	if err != nil {
		return nil, err
	}
	before, err := coachBefore(ctx, s)
	if err != nil {
		return nil, err
	}
	out := &model.Coach{Week: week, Lines: lines, Before: before}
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

// knownFrom is the first day of which this person knows what was spent: that of the oldest purchase they can see,
// or empty with none. The start of a look-back is no such day: whether anything is stored there is not theirs to know.
func (s *sight) knownFrom() model.Date {
	seen := s.money.spending()
	if len(seen) == 0 {
		return ""
	}
	return seen[len(seen)-1].Day()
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
	together    bool // over only by its purchases and bills together
}

// graded fills the share and, when over, the step: just over up to 1.25 times the line, well over up to 1.6. What
// is over only together is just over, else a refund that leaves it so could raise the step, and a purchase lower it.
func (l coachLine) graded(over bool) coachLine {
	l.Share = math.Round(float64(max(l.spent, 0))/float64(l.line)*100) / 100
	switch {
	case !over:
	case l.together || l.spent*4 <= l.line*5:
		l.Step = 1
	case l.spent*5 <= l.line*8:
		l.Step = 2
	default:
		l.Step = 3
	}
	return l
}

// taken gives what a category's purchases came to, and its bills up to the last purchase that is no bill. Money
// back counts even later, but where a shop had a bill it is that bill's first.
func (s *sight) taken(bills map[string]bool, category int64, first, last model.Date) (bought, billed model.Cents) {
	var rows []model.Spending // oldest first
	for _, b := range slices.Backward(s.money.spending()) {
		if b.Day() >= first && b.Day() <= last && inSpending(b) && s.categoryID(b) == category {
			rows = append(rows, b)
		}
	}
	// A bill with no time may have come after that day's purchases, so in doubt it does not count with them.
	untimed := func(b model.Spending) int {
		if bills[b.ID()] && b.At.IsZero() {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(rows, func(a, b model.Spending) int {
		return cmp.Or(cmp.Compare(a.Day(), b.Day()), cmp.Compare(untimed(a), untimed(b)))
	})
	counted, waiting := map[string]model.Cents{}, map[string]model.Cents{} // the bills by shop
	for _, b := range rows {
		shop := s.shopKey(b)
		switch {
		case bills[b.ID()]:
			waiting[shop] += b.Cost
		case paidFor(b):
			for k, cost := range waiting {
				counted[k] += cost
			}
			clear(waiting)
			bought += b.Cost
		default:
			back := -b.Cost
			for _, of := range []map[string]model.Cents{waiting, counted} {
				part := min(back, of[shop])
				of[shop] -= part
				back -= part
			}
			bought -= back
		}
	}
	for _, cost := range counted {
		billed += cost
	}
	return bought, billed
}

// judged gives the sum that a category is judged by: its purchases, and its bills with them only where the two
// together reach a level that neither reaches alone.
func judged(bought, billed model.Cents, level func(model.Cents) int) (sum model.Cents, together bool) {
	if both := bought + billed; level(both) > max(level(bought), level(billed)) {
		return both, true
	}
	return bought, false
}

// toldPart is part of an own sum, in the currency and at the rates that the whole was told in.
func toldPart(part, own, told model.Cents) model.Cents {
	if part == own || own <= 0 {
		return told
	}
	return model.Cents(math.Round(float64(part) * float64(told) / float64(own)))
}

// limitLine judges a limit's row by its purchases, or by everything where all are bills, and says whether its state can be told.
func (s goalSight) limitLine(r model.LimitRow, bills map[string]bool) (coachLine, bool) {
	l := coachLine{CoachLine: model.CoachLine{Category: r.Category, Set: true, First: r.First, State: r.State}, spent: 2 * r.Spent, line: 2 * r.Limit}
	if r.Category == model.CategoryBills {
		return l.graded(r.State == model.LimitOver), r.State != ""
	}
	own, limit := r.Spent, r.Limit
	if r.Own != nil {
		own, limit = r.Own.Spent, r.Own.Limit
	}
	state := func(part model.Cents) (model.Cents, model.LimitState) {
		told := toldPart(part, own, r.Spent)
		// As in limitsOf: the two are rounded apart, so a limit that holds the spending can be told as passed by it.
		if part <= limit && told > r.Limit && told-r.Limit <= s.conv.cents(1)+1 {
			told = r.Limit
		}
		return told, rules.LimitFigures(r.Limit, told, r.First, r.Last, s.money.rules.Today()).State
	}
	bought, billed := s.taken(bills, r.Category, max(r.First, s.money.from()), r.Last)
	sum, together := judged(bought, billed, func(part model.Cents) int {
		_, reached := state(part)
		return slices.Index([]model.LimitState{model.LimitOK, model.LimitCaution, model.LimitOver}, reached)
	})
	told, stood := state(sum)
	l.spent, l.State, l.together = 2*told, stood, together
	// Without the amount left, a look-back cuts the window, and only over can be told.
	return l.graded(stood == model.LimitOver), r.Left != nil || stood == model.LimitOver
}

// coachLines gives a line for each category with a limit whose state can be told, and for each without one
// whose usual month is in sight.
func (v *View) coachLines(ctx context.Context, s goalSight, sum model.PeriodSum, week model.Date, bills map[string]bool) ([]model.CoachLine, error) {
	limits, err := v.limitsOf(ctx, s)
	if err != nil {
		return nil, err
	}
	spentSince := map[int64]bool{}
	for _, b := range s.money.spending() {
		if paidFor(b) && b.Day() >= week {
			if id := s.categoryID(b); !bills[b.ID()] || id == model.CategoryBills {
				spentSince[id] = true
			}
		}
	}

	var lines []coachLine
	for _, r := range limits.Rows {
		if r.Limit <= 0 {
			continue
		}
		if l, ok := s.limitLine(r, bills); ok {
			lines = append(lines, l)
		}
	}

	// Without a limit a category is over only when it is past the line by a day's share of the budget too.
	var day model.Cents
	if sum.Budget != nil {
		day = s.conv.cents(*sum.Budget) / model.Cents(max(sum.First.DaysTo(sum.Last)+1, 1))
	}
	month, end := rules.LimitWindow(model.LimitMonth, s.money.rules.Today(), sum.Period)
	for _, u := range limits.Unset {
		switch u.ID {
		case model.CategoryHealth, model.CategoryBills, model.CategoryCash, model.CategoryFees:
			continue
		}
		if u.Usual.Month == nil {
			continue
		}
		own := u.Spent
		if u.Own != nil {
			own = u.Own.Spent
		}
		line := 3 * *u.Usual.Month
		past := func(part model.Cents) (model.Cents, bool) {
			spent := 2 * toldPart(part, own, u.Spent)
			return spent, spent > line && spent-line >= 2*day
		}
		bought, billed := s.taken(bills, u.ID, max(month, s.money.from()), end)
		judgedBy, together := judged(bought, billed, func(part model.Cents) int {
			if _, over := past(part); over {
				return 1
			}
			return 0
		})
		spent, over := past(judgedBy)
		l := coachLine{CoachLine: model.CoachLine{Category: u.ID, First: month}, spent: spent, line: line, together: together}
		lines = append(lines, l.graded(over))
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
