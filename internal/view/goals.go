package view

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
)

var _ model.GoalView = (*View)(nil)

const (
	maxGoalName = 40
	// farYears is how far off a finish is before an amount that brings it nearer is offered.
	farYears = 5
	// maxGoalHistory keeps goals that have saved for years from filling the answer that has them all.
	maxGoalHistory = 40
)

// goalWords are the words in a goal's name that say its category by themselves, for the built-in ones.
var goalWords = map[int64][]string{
	model.CategoryTravel:    {"holiday", "trip", "flight", "flights", "vacation"},
	model.CategoryHome:      {"washing machine", "dishwasher", "fridge", "sofa", "furniture", "kitchen", "garden"},
	model.CategoryTransport: {"car", "bike", "bicycle", "scooter", "tyres"},
	model.CategoryHealth:    {"glasses", "dentist"},
	model.CategoryShopping:  {"headphones", "earphones", "earbuds", "phone", "smartphone", "laptop", "computer", "tablet", "camera", "monitor", "printer"},
}

// goalSight is one person's sight with the currencies their goal amounts go between.
type goalSight struct {
	*sight
	own  model.Currency // the budget's
	conv conv           // into the person's, at today's rate
}

func (v *View) goalSight(ctx context.Context, p model.Person) (goalSight, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return goalSight{}, err
	}
	c, err := s.conversion(ctx, s.money.rules.Today())
	return goalSight{sight: s, own: s.money.rules.Currency(), conv: c}, err
}

// typed is an amount given in the person's currency, in the budget's. It is divided by the rate the page is
// given, so that the page does the same sum.
func (s goalSight) typed(field string, amount model.Cents) (model.Cents, error) {
	if amount < 0 || amount > model.MaxFigure {
		return 0, &model.FieldError{Field: field, Message: "is not an amount"}
	}
	if !s.conv.active() {
		return amount, nil
	}
	back := conv{mul: new(big.Rat).Inv(s.conv.mul)}
	if new(big.Rat).Mul(big.NewRat(int64(amount), 1), back.mul).Cmp(big.NewRat(model.MaxFigure, 1)) > 0 {
		return 0, &model.FieldError{Field: field, Message: "is too large"}
	}
	return back.cents(amount), nil
}

// meant is own, unless what was typed is one of the limits as shown: then it is that limit, whatever rounding
// made of it on the way there and back.
func (s goalSight) meant(typed, own model.Cents, limits ...model.Cents) model.Cents {
	found := false
	for _, limit := range limits {
		if typed == s.conv.cents(limit) && (!found || limit < own) {
			own, found = limit, true
		}
	}
	return own
}

// meantExtra is meant for an amount that can come out of Extra. Extra shows as what the balance's other parts
// leave, which can be a digit off its own translation: all that shows is all it holds, and less is never more.
func (s goalSight) meantExtra(typed, own model.Cents, now model.Now, limits ...model.Cents) model.Cents {
	shown := s.conv.balance(now).Extra
	if typed == shown {
		own = now.Extra
	}
	amount := s.meant(typed, own, limits...)
	if typed <= shown {
		amount = min(amount, now.Extra)
	}
	return amount
}

// readsAs refuses amounts typed in another currency than they would be read in: a rate has come or gone, or the
// person chose anew, since the page was drawn. An empty code takes them as they come.
func (s goalSight) readsAs(code string) error {
	if code != "" && code != s.conv.currency(s.own).Code {
		return model.ErrChanged
	}
	return nil
}

// offered is the leftover for goals, nil when its period is before the history. Goals go by the admin's day, which can
// be ahead of the person's, so one with a limit who may see no entry is told apart: today is no start of a history then.
func offered(r model.GoalRules, seen money) *model.GoalLeftover {
	if seen.since != "" && len(seen.spending()) == 0 {
		return nil
	}
	if offer := r.Leftover(); offer != nil && offer.Last >= seen.history() {
		return offer
	}
	return nil
}

// actorName is the name a move keeps of the person who made it.
func actorName(p model.Person) string {
	switch {
	case strings.TrimSpace(p.Name) != "":
		return p.Name
	case p.Admin:
		return "the admin"
	}
	return "Someone"
}

// liveGoal is the goal with this id, unless it is removed.
func liveGoal(g model.GoalLedger, id int64) (model.Goal, error) {
	i := slices.IndexFunc(g.Goals, func(one model.Goal) bool { return one.ID == id && one.Removed == "" })
	if i < 0 {
		return model.Goal{}, model.ErrNotFound
	}
	return g.Goals[i], nil
}

// usableGoal is a live goal in the budget's currency: one in another may only be removed.
func usableGoal(r model.GoalRules, g model.GoalLedger, id int64) (model.Goal, error) {
	goal, err := liveGoal(g, id)
	if err == nil && goal.Currency != r.Currency().Code {
		err = model.ErrOtherCurrency
	}
	return goal, err
}

func latestRate(g model.GoalLedger, id int64) (rate model.GoalRate) {
	for _, one := range g.Rates {
		if one.Goal == id {
			rate = one
		}
	}
	return rate
}

// nextRate is a rate for the next period, whichever day that begins on once the budget has changed: it holds from
// tomorrow, which leaves the running one alone.
func nextRate(r model.GoalRules, id int64, amount model.Cents, every model.Length) model.GoalRate {
	return model.GoalRate{Goal: id, From: r.Today().AddDays(1), Amount: amount, Every: every}
}

// stopped is the rate that ends a goal's saving from the next period.
func stopped(r model.GoalRules, id int64, resume model.Cents, every model.Length) model.GoalRate {
	_, next, _ := r.NextSaving()
	rate := nextRate(r, id, 0, cmp.Or(every, next))
	rate.Resume = resume
	return rate
}

// enough is shown, a step more where typed back it would come to less than own.
func (s goalSight) enough(shown, step, own model.Cents) model.Cents {
	if back, err := s.typed("amount", shown); err == nil && back < own {
		shown += step
	}
	return shown
}

// ceilShown rounds an amount up to whole units of the person's currency, without passing room.
func (s goalSight) ceilShown(own, room model.Cents) model.Cents {
	unit := model.Cents(1)
	for range s.conv.currency(s.own).Decimals {
		unit *= 10
	}
	return min(s.enough((s.conv.cents(own)+unit-1)/unit*unit, unit, own), s.conv.cents(room))
}

// option is where saving an amount shown in the person's currency leads, nil for one that is nothing.
func (s goalSight) option(kind model.GoalPresetKind, shown, remaining, room model.Cents) (*model.GoalOption, error) {
	own, err := s.typed("amount", shown)
	if err != nil {
		return nil, err
	}
	own = min(s.meant(shown, own, room), room)
	if own <= 0 || remaining <= 0 {
		return nil, nil
	}
	// Not own translated back, which need not give the round amount that was offered.
	out := &model.GoalOption{Kind: kind, Amount: min(shown, s.conv.cents(room))}
	out.Periods, out.Finish = s.goalRules.Finish(remaining, own)
	return out, nil
}

// byDay saves it all by a day, or as much each period as there is room for.
func (s goalSight) byDay(id int64, day model.Date, remaining, room model.Cents) (*model.GoalOption, error) {
	return s.option("", s.ceilShown(s.goalRules.AmountBy(id, remaining, day), room), remaining, room)
}

// balanced is the middle preset, nil when none is offered.
func (s goalSight) balanced(id int64, remaining, room model.Cents) (*model.GoalOption, error) {
	for _, p := range s.goalRules.Presets(id, remaining, s.money.history(), s.conv.currency(s.own), s.conv.cents) {
		if p.Kind == model.PresetBalanced {
			return s.option(p.Kind, p.Amount, remaining, room)
		}
	}
	return nil, nil
}

// suggest is what to offer a goal with no saving: what meets its date, else the balanced amount.
func (s goalSight) suggest(goal model.Goal, remaining, room model.Cents) (*model.GoalOption, error) {
	if goal.Target > s.goalRules.GoalsDay().Today() {
		return s.byDay(goal.ID, goal.Target, remaining, room)
	}
	return s.balanced(goal.ID, remaining, room)
}

// nearer is the amount, as shown, that brings a finish more than farYears off back within them, or 0: what meets
// the goal's date, else the balanced amount, else the least that does.
func (s goalSight) nearer(goal model.Goal, finish model.Date, remaining, room model.Cents) (model.Cents, error) {
	today, err := time.Parse(time.DateOnly, string(s.goalRules.GoalsDay().Today()))
	if err != nil {
		return 0, err
	}
	by := model.DateOf(today.AddDate(farYears, 0, 0))
	if finish <= by {
		return 0, nil
	}
	for _, offer := range []struct {
		option func() (*model.GoalOption, error)
		by     model.Date
	}{
		// Nothing finishes by a target that is gone, or by none.
		{func() (*model.GoalOption, error) { return s.byDay(goal.ID, goal.Target, remaining, room) }, min(goal.Target, by)},
		{func() (*model.GoalOption, error) { return s.balanced(goal.ID, remaining, room) }, by},
		{func() (*model.GoalOption, error) { return s.byDay(goal.ID, by, remaining, room) }, by},
	} {
		o, err := offer.option()
		if err != nil {
			return 0, err
		}
		if o != nil && o.Finish <= offer.by {
			return o.Amount, nil
		}
	}
	return 0, nil
}

// row is a goal as the person sees it, nil when there is no such goal.
func (s goalSight) row(ctx context.Context, id int64) (*model.GoalRow, error) {
	r := s.goalRules
	row, err := r.Goal(id)
	if errors.Is(err, model.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	goal, err := liveGoal(s.goalLedger, id)
	if err != nil {
		return nil, err
	}
	row.Room = rules.Most(r, id)
	row.Owners = append([]int64{}, row.Owners...)
	row.Presets = []model.GoalPreset{}
	row.History, row.MoreHistory = s.history(goal, maxGoalHistory)
	if row.PurchaseHidden = hides(s.money, goal); row.PurchaseHidden {
		row.Purchase = ""
	}
	// State still says that it is bought.
	if row.Bought < s.money.since {
		row.Bought = ""
	}
	if row.Dormant {
		return &row, nil
	}
	remaining := max(0, goal.Price-row.Saved)
	if row.State != model.GoalBought && row.State != model.GoalDone {
		row.Presets = append(row.Presets, r.Presets(id, remaining, s.money.history(), s.conv.currency(s.own), s.conv.cents)...)
		finish := row.Finish
		if row.Saving == 0 && row.Resume == 0 {
			if row.Suggested, err = s.suggest(goal, remaining, row.Room); err != nil {
				return nil, err
			}
			if row.Suggested != nil {
				finish = row.Suggested.Finish
			}
		}
		if row.Nearer, err = s.nearer(goal, finish, remaining, row.Room); err != nil {
			return nil, err
		}
	}
	c := s.conv
	if c.active() {
		row.Own = &model.GoalSums{Price: row.Price, Saved: row.Saved, Saving: row.Saving, Resume: row.Resume, Room: row.Room}
	}
	row.Currency = c.currency(row.Currency)
	row.Price, row.Saved, row.Saving, row.Resume, row.Room = c.cents(row.Price), c.cents(row.Saved), c.cents(row.Saving), c.cents(row.Resume), c.cents(row.Room)
	return &row, nil
}

// history is the latest moves of a goal that the person may see, newest first and at most this many, and whether
// there are older ones.
func (s goalSight) history(goal model.Goal, most int) (out []model.GoalEntry, more bool) {
	out = []model.GoalEntry{}
	shown := s.conv.cents
	if goal.Currency != s.own.Code {
		shown = func(own model.Cents) model.Cents { return own }
	}
	// What is due counts as saved, so it is told as it will be once it is recorded.
	moves := slices.DeleteFunc(slices.Concat(s.goalLedger.Moves, s.goalRules.Due().Moves), func(m model.GoalMove) bool { return m.Goal != goal.ID })
	slices.SortStableFunc(moves, func(a, b model.GoalMove) int { return cmp.Compare(a.Day, b.Day) })
	for _, m := range slices.Backward(moves) {
		// A leftover's amount is what its own period had left, so it goes by that period too.
		if m.Day < s.money.since || m.Last != "" && m.Last < s.money.since {
			continue
		}
		if len(out) == most {
			return out, true
		}
		entry := model.GoalEntry{Day: m.Day, Kind: m.Kind, Amount: shown(m.Amount), Person: m.Person, Name: m.Name}
		if m.Kind == model.MoveSaved {
			entry.Every = s.savedFrom(m)
		}
		out = append(out, entry)
	}
	return out, false
}

// savedFrom is how long the period was that a saving came from, whatever the budget's length is now.
func (s goalSight) savedFrom(m model.GoalMove) model.Length {
	if p := s.money.rules.PeriodOn(m.First); p.First == m.First && p.Last == m.Last {
		return p.Every // which knows one cut short for what it was
	}
	// The budget has been changed from before it since, so only its own days tell.
	switch days := m.First.DaysTo(m.Last) + 1; {
	case days > 7:
		return model.Monthly
	case days > 1:
		return model.Weekly
	}
	return model.Daily
}

func (v *View) GoalMoves(ctx context.Context, p model.Person, id int64) (model.GoalHistory, error) {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.GoalHistory{}, err
	}
	goal, err := liveGoal(s.goalLedger, id)
	if err != nil {
		return model.GoalHistory{}, err
	}
	out := model.GoalHistory{Currency: s.conv.currency(s.own)}
	if goal.Currency != s.own.Code {
		out.Currency = model.CurrencyOf(goal.Currency)
	}
	out.History, _ = s.history(goal, math.MaxInt)
	return out, nil
}

func (v *View) Goals(ctx context.Context, p model.Person) (model.GoalsPage, error) {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.GoalsPage{}, err
	}
	r, c := s.goalRules.GoalsDay(), s.conv
	now := r.Now()
	first, whole := r.Next()
	var spendable *model.Cents
	if whole != nil {
		rest := *whole
		for _, m := range r.Split(first, *whole) {
			rest -= m.Amount
		}
		spendable = &rest
	}
	start, then := coming(r)
	from, every, budget := r.NextSaving()
	page := model.GoalsPage{
		Currency: c.currency(s.own), Rate: c.line, Me: s.me.ID, People: faces(s.people), Categories: s.categoryList(),
		Today: s.goalRules.Today(), Every: every, First: start, Then: then, Budget: c.maybe(budget), NextBudget: c.maybe(spendable), NextWhole: c.maybe(whole),
		Extra: c.balance(now).Extra, Saved: c.cents(now.Saved), Room: c.cents(r.Room(0)),
		Presets: []model.GoalPreset{}, Goals: []model.GoalRow{},
	}
	page.Presets = append(page.Presets, r.Presets(0, model.MaxBudget, s.money.history(), page.Currency, c.cents)...)
	for _, goal := range s.goalLedger.Goals {
		row, err := s.row(ctx, goal.ID)
		if err != nil {
			return model.GoalsPage{}, err
		}
		if row == nil {
			continue
		}
		page.Goals = append(page.Goals, *row)
	}
	if budget != nil {
		var saving model.Cents
		for _, m := range r.Split(from, *budget) {
			saving += m.Amount
		}
		page.Saving = c.cents(saving)
	}
	if c.active() {
		page.Own = &model.GoalPageSums{Room: r.Room(0), Extra: now.Extra}
		if budget != nil {
			page.Own.Budget = *budget
		}
	}
	if left := s.leftover(); left != nil {
		if page.Own != nil {
			page.Own.Leftover = left.Amount
		}
		left.Amount = c.cents(left.Amount)
		page.Leftover = left
	}
	page.Waiting = s.goalsWaiting()
	return page, nil
}

// GoalEarliest is the soonest a goal can be finished, empty when it can save nothing.
func (v *View) GoalEarliest(ctx context.Context, p model.Person, id int64) (model.Date, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return "", err
	}
	return s.goalRules.Earliest(id), nil
}

// GoalsVisibleFrom is the first day of goals' history this person may see, empty without a limit.
func (v *View) GoalsVisibleFrom(ctx context.Context, p model.Person) (model.Date, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return "", err
	}
	return s.money.since, nil
}

// coming is where saving can start and where the two periods after that begin, as Finish dates them.
func coming(r model.GoalRules) (first model.Date, then [2]model.Date) {
	_, first = r.Finish(1, 1)
	_, then[0] = r.Finish(2, 1)
	_, then[1] = r.Finish(3, 1)
	return first, then
}

// category is the one a goal's name clearly says, else 0.
func (s goalSight) category(rules []model.CategoryRule, name string, price model.Cents) int64 {
	spending := func(id int64) bool {
		c, ok := s.categories[id]
		return ok && !c.Income
	}
	// The household's own rules come first, the first that matches winning as it does for a purchase.
	for _, rule := range rules {
		if spending(rule.Category) && rule.Matches(name, price) {
			return rule.Category
		}
	}
	words := func(text string) string {
		return " " + strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ") + " "
	}
	said := words(name)
	says := func(text string) bool {
		w := words(text)
		return w != "  " && strings.Contains(said, w)
	}
	seen := map[string]bool{}
	for _, b := range s.money.spending() {
		seen[model.MerchantKey(model.MerchantOf(b.Entry, s.ledger.Accounts))] = true
	}
	found := map[int64]bool{}
	for _, m := range s.ledger.Merchants {
		if seen[m.Merchant] && spending(m.CategoryID) && says(m.Merchant) {
			found[m.CategoryID] = true
		}
	}
	for _, c := range s.categories {
		if spending(c.ID) && c.ID != model.CategoryOther && (says(c.Name) || slices.ContainsFunc(goalWords[c.ID], says)) {
			found[c.ID] = true
		}
	}
	if len(found) == 1 {
		for id := range found {
			return id
		}
	}
	return 0
}

func checkGoalName(name string) (string, error) {
	name = strings.TrimSpace(model.Undirected(name))
	if n := utf8.RuneCountInString(name); !utf8.ValidString(name) || n < 1 || n > maxGoalName || strings.ContainsFunc(name, unicode.IsControl) || !strings.ContainsFunc(name, model.Seen) {
		return "", &model.FieldError{Field: "name", Message: "must be 1 to 40 characters"}
	}
	return name, nil
}

func checkTarget(day model.Date) error {
	if day != "" && !model.ValidDay(day) {
		return &model.FieldError{Field: "target", Message: "is not a day"}
	}
	return nil
}

// notPast refuses a date that can no longer be saved towards.
func (s goalSight) notPast(day model.Date) error {
	if day != "" && day < s.goalRules.Today() {
		return &model.FieldError{Field: "target", Message: "has passed: give today or a later day"}
	}
	return nil
}

// price checks a typed price and gives it in the budget's currency.
func (s goalSight) price(typed model.Cents) (model.Cents, error) {
	if s.own.Code == "" {
		return 0, &model.FieldError{Field: "price", Message: "has no currency until an account counts"}
	}
	own, err := s.typed("price", typed)
	if err == nil && (own <= 0 || own > model.MaxBudget) {
		err = &model.FieldError{Field: "price", Message: "must be above 0 and no more than the app can hold"}
	}
	return own, err
}

// details checks what a person says of a goal, all but its price.
func (s goalSight) details(d model.GoalDetails) (model.GoalDetails, error) {
	var err error
	if d.Name, err = checkGoalName(d.Name); err != nil {
		return d, err
	}
	if d.Note, err = model.CheckNote(&d.Note); err != nil {
		return d, err
	}
	if err := checkTarget(d.Target); err != nil {
		return d, err
	}
	if c, ok := s.categories[d.Category]; d.Category != 0 && (!ok || c.Income) {
		return d, &model.FieldError{Field: "category", Message: "is not a spending category"}
	}
	d.Owners = slices.Compact(slices.Sorted(slices.Values(d.Owners)))
	for _, owner := range d.Owners {
		if !slices.ContainsFunc(s.people, func(p model.Person) bool { return p.ID == owner }) {
			return d, &model.FieldError{Field: "owners", Message: "must be people of the household"}
		}
	}
	return d, nil
}

func (v *View) SuggestGoalPlan(ctx context.Context, p model.Person, ask model.GoalPlanAsk) (model.GoalSuggestion, error) {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.GoalSuggestion{}, err
	}
	name, err := checkGoalName(ask.Name)
	if err != nil {
		return model.GoalSuggestion{}, err
	}
	price, err := s.price(ask.Price)
	if err != nil {
		return model.GoalSuggestion{}, err
	}
	if err := cmp.Or(checkTarget(ask.Target), s.notPast(ask.Target)); err != nil {
		return model.GoalSuggestion{}, err
	}
	categoryRules, err := v.store.Rules(ctx)
	if err != nil {
		return model.GoalSuggestion{}, err
	}
	r, c := s.goalRules.GoalsDay(), s.conv
	start, every, budget := r.NextSaving()
	now := r.Now()
	extra, room := now.Extra, min(r.Room(0), price)
	out := model.GoalSuggestion{
		Currency: c.currency(s.own), Category: s.category(categoryRules, name, price), Every: every, First: start,
		Budget: c.maybe(budget), Room: c.cents(room), Extra: c.balance(now).Extra,
		BuyNow: s.meantExtra(ask.Price, price, now) <= extra, Options: []model.GoalOption{},
	}
	add := func(kind model.GoalPresetKind, shown model.Cents) error {
		o, err := s.option(kind, shown, price, room)
		if o != nil {
			out.Options = append(out.Options, *o)
		}
		return err
	}
	switch {
	case ask.Amount != 0:
		err = add("", ask.Amount)
	case ask.Target != "":
		need := r.AmountBy(0, price, ask.Target)
		err = add("", s.enough(c.cents(need), 1, need))
	}
	if err != nil {
		return model.GoalSuggestion{}, err
	}
	for _, preset := range r.Presets(0, price, s.money.history(), out.Currency, c.cents) {
		if err := add(preset.Kind, preset.Amount); err != nil {
			return model.GoalSuggestion{}, err
		}
	}
	return out, nil
}

// changeGoals makes what write gives of the ledgers as they stand, and gives the goal before and after. write's
// rules are of the goals' day, as the page's figures are, and seen is what the person may see on their own. id
// is 0 for a goal to be added. A save sent with a token has an ask, and counts once however often it comes.
func (v *View) changeGoals(ctx context.Context, p model.Person, s goalSight, id int64, ask *model.GoalAsk,
	write func(r model.GoalRules, seen money, g model.GoalLedger) (model.GoalWrites, error),
) (out model.GoalChange, err error) {
	adding := id == 0
	var ledger model.Ledger
	var goals model.GoalLedger
	change := func(l model.Ledger, g model.GoalLedger) (model.GoalWrites, error) {
		ledger, goals = l, g
		r := rules.NewWithGoals(adminsNames(l, s.people), g.At.In(s.at.Location()), nil, g)
		// The amounts typed were translated into the currency the budget had then.
		if r.Currency() != s.own {
			return model.GoalWrites{}, model.ErrChanged
		}
		return write(r.GoalsDay(), within(s.me, r, l), g)
	}
	old := false // whether the token was held already, so that nothing changed
	if ask == nil {
		_, err = v.goals.ChangeGoals(ctx, change)
	} else {
		out.GoalTry, err = v.goals.SaveGoalOnce(ctx, *ask, change)
		if out.GoalTry != nil && out.Stored != nil {
			id, old = out.Stored.Goal, out.Replay || err != nil
			s.show(out.Stored)
		}
	}
	if err != nil && !old {
		return out, err
	}
	used := err
	if !adding && !old {
		then := *s.sight
		then.at = goals.At.In(s.at.Location())
		r := rules.NewWithGoals(adminsNames(ledger, s.people), then.at, nil, goals)
		then.ledger, then.goalLedger, then.goalRules = ledger, goals, r
		then.money = within(s.me, r, ledger)
		if out.Before, err = (goalSight{sight: &then, own: s.own, conv: s.conv}).row(ctx, id); err != nil {
			return model.GoalChange{}, err
		}
	}
	after, err := v.goalSight(ctx, p)
	if err != nil {
		return model.GoalChange{}, err
	}
	if out.After, err = after.row(ctx, id); err != nil {
		return model.GoalChange{}, err
	}
	if !adding && old {
		out.Before = out.After
	}
	return out, used
}

// show puts what was stored in the person's currency, unless its goal is in another than the budget, and dates a saving
// by the period it starts with, while that is to come as the page does.
func (s goalSight) show(o *model.GoalStored) {
	if o.From != "" {
		o.From = s.goalRules.SavesFrom(o.From, o.Goal)
	}
	if o.Currency == s.own {
		o.Currency, o.Amount, o.Saving = s.conv.currency(s.own), s.conv.cents(o.Amount), s.conv.cents(o.Saving)
	}
}

func (v *View) SettleGoalToken(ctx context.Context, p model.Person, token string) (model.GoalTry, error) {
	if err := checkToken(token); err != nil {
		return model.GoalTry{}, err
	}
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.GoalTry{}, err
	}
	try, err := v.goals.SettleGoalToken(ctx, s.me.ID, token)
	if try.Stored != nil {
		s.show(try.Stored)
	}
	return try, err
}

// asks is a save as the store tells it from another sent with the same token.
func (s goalSight) asks(token, kind string, goal int64, in any) (*model.GoalAsk, error) {
	if err := checkToken(token); err != nil {
		return nil, err
	}
	asked, err := json.Marshal([]any{goal, in})
	return &model.GoalAsk{Person: s.me.ID, Token: token, Kind: kind, Goal: goal, Asked: fmt.Sprintf("%x", sha256.Sum256(asked))}, err
}

// mayAsk is asks for a change that can come without a token, and is then nil: it says what it was made from instead.
func (s goalSight) mayAsk(token, kind string, goal int64, in any) (*model.GoalAsk, error) {
	if token == "" {
		return nil, nil
	}
	return s.asks(token, kind, goal, in)
}

// minToken keeps a token from being one that the same person has had before.
const minToken = 16

func checkToken(token string) error {
	if len(token) < minToken || len(token) > model.MaxPick {
		return &model.FieldError{Field: "token", Message: fmt.Sprintf("must be %d to %d characters", minToken, model.MaxPick)}
	}
	return nil
}

// newGoal checks what a person says of a goal to be added, and gives its details, its saving and what is put in at
// once in the budget's currency.
func (v *View) newGoal(ctx context.Context, s goalSight, in model.NewGoal) (details model.GoalDetails, saving, putIn model.Cents, err error) {
	if len(in.Owners) == 0 {
		in.Owners = []int64{s.me.ID}
	}
	if details, err = s.details(in.GoalDetails); err != nil {
		return details, 0, 0, err
	}
	if details.Price, err = s.price(in.Price); err != nil {
		return details, 0, 0, err
	}
	if saving, err = s.typed("saving", in.Saving); err != nil {
		return details, 0, 0, err
	}
	if putIn, err = s.typed("first", in.First); err != nil {
		return details, 0, 0, err
	}
	if details.Category == 0 {
		categoryRules, err := v.store.Rules(ctx)
		if err != nil {
			return details, 0, 0, err
		}
		details.Category = s.category(categoryRules, details.Name, details.Price)
	}
	return details, saving, putIn, nil
}

func (v *View) AddGoal(ctx context.Context, p model.Person, in model.NewGoal) (model.GoalChange, error) {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.GoalChange{}, err
	}
	ask, err := s.asks(in.Token, "add", 0, in)
	if err != nil {
		return model.GoalChange{}, err
	}
	details, saving, putIn, bad := v.newGoal(ctx, s, in)
	return v.changeGoals(ctx, p, s, 0, ask, func(r model.GoalRules, _ money, g model.GoalLedger) (model.GoalWrites, error) {
		if err := cmp.Or(bad, s.readsAs(in.Currency), s.notPast(details.Target)); err != nil {
			return model.GoalWrites{}, err
		}
		w := model.GoalWrites{Add: &model.Goal{GoalDetails: details, Currency: s.own.Code, Added: g.At}}
		remaining := details.Price
		if in.First > 0 {
			now := r.Now()
			extra := now.Extra
			amount := s.meantExtra(in.First, putIn, now, details.Price)
			if amount <= 0 || amount > extra || amount > details.Price {
				return w, model.ErrNotEnough
			}
			remaining -= amount
			w.Moves = []model.GoalMove{{Day: r.Today(), Kind: model.MovePutIn, Amount: amount, Person: s.me.ID, Name: actorName(s.me)}}
		}
		switch {
		case in.Saving > 0 && remaining == 0:
			w.Rates = []model.GoalRate{stopped(r, 0, min(saving, details.Price), "")}
		case in.Saving > 0:
			room := r.Room(0)
			if room == 0 {
				return w, model.ErrNoRoom
			}
			amount := min(s.meant(in.Saving, saving, room, remaining), room, remaining)
			if amount <= 0 {
				return w, &model.FieldError{Field: "saving", Message: "is too small"}
			}
			_, every, _ := r.NextSaving()
			w.Rates = []model.GoalRate{nextRate(r, 0, amount, every)}
		}
		return w, nil
	})
}

// shownDetails are a goal's details as the person was given them.
func (s goalSight) shownDetails(goal model.Goal) model.GoalDetails {
	d := goal.GoalDetails
	d.Price = s.conv.cents(d.Price)
	return d
}

func sameDetails(a, b model.GoalDetails) bool {
	sorted := func(ids []int64) []int64 { return slices.Sorted(slices.Values(ids)) }
	return a.Name == b.Name && a.Price == b.Price && a.Target == b.Target && a.Category == b.Category && a.Note == b.Note &&
		slices.Equal(sorted(a.Owners), sorted(b.Owners))
}

func (v *View) ChangeGoal(ctx context.Context, p model.Person, id int64, e model.GoalEdit) (model.GoalChange, error) {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.GoalChange{}, err
	}
	ask, err := s.mayAsk(e.Token, "edit", id, e)
	if err != nil {
		return model.GoalChange{}, err
	}
	details, bad := s.details(e.GoalDetails)
	if bad == nil && len(details.Owners) == 0 {
		bad = &model.FieldError{Field: "owners", Message: "must name at least one person"}
	}
	price, badPrice := s.price(e.Price)
	var back model.Cents
	out, err := v.changeGoals(ctx, p, s, id, ask, func(r model.GoalRules, _ money, g model.GoalLedger) (model.GoalWrites, error) {
		if err := cmp.Or(bad, badPrice); err != nil {
			return model.GoalWrites{}, err
		}
		goal, err := usableGoal(r, g, id)
		if err != nil {
			return model.GoalWrites{}, err
		}
		if err := s.readsAs(e.Currency); err != nil {
			return model.GoalWrites{}, err
		}
		to := goal
		to.GoalDetails = details
		var over model.Cents // what the goal holds above its new price
		// A price left as shown, or given as the goal has it by now, stays as stored, so that no rate creeps into it,
		// and gives nothing back.
		switch {
		case e.Price == e.Was.Price, e.Price == s.conv.cents(goal.Price):
			to.Price = goal.Price
		case goal.Bought != "":
			to.Price = price
		default:
			row, err := r.Goal(id)
			if err != nil {
				return model.GoalWrites{}, err
			}
			// A price that shows as what is saved means it, not a few cents more or less.
			to.Price = s.meant(e.Price, price, row.Saved)
			if to.Price != goal.Price {
				over = max(0, row.Saved-to.Price)
			}
			if over > 0 && e.WasSaved != nil && *e.WasSaved != row.Saved {
				return model.GoalWrites{}, model.ErrChanged
			}
		}
		// One sent again finds its own change there already.
		if !sameDetails(s.shownDetails(goal), e.Was) && !sameDetails(goal.GoalDetails, to.GoalDetails) {
			return model.GoalWrites{}, model.ErrChanged
		}
		// A date that has passed since it was set stays, so that the rest can still be changed.
		if to.Target != goal.Target {
			if err := s.notPast(to.Target); err != nil {
				return model.GoalWrites{}, err
			}
		}
		w := model.GoalWrites{Change: []model.Goal{to}}
		if over > 0 {
			w.Moves = []model.GoalMove{{Goal: id, Day: r.Today(), Kind: model.MoveTakenOut, Amount: -over, Person: s.me.ID, Name: actorName(s.me)}}
		}
		back = s.conv.cents(over)
		return w, nil
	})
	if err == nil {
		// The stored move is what a copy sent again is answered with too.
		if out.GoalTry != nil {
			back = out.Stored.Amount
		}
		out.Back = back
	}
	return out, err
}

func (v *View) SetGoalSaving(ctx context.Context, p model.Person, id int64, in model.GoalSavingInput) (model.GoalChange, error) {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.GoalChange{}, err
	}
	kind := "saving"
	if in.Paused != nil {
		kind = map[bool]string{true: "pause", false: "resume"}[*in.Paused]
	}
	ask, err := s.mayAsk(in.Token, kind, id, in)
	if err != nil {
		return model.GoalChange{}, err
	}
	var typed model.Cents
	var bad error
	if in.Amount != nil {
		typed, bad = s.typed("amount", *in.Amount)
	}
	if bad == nil && in.Target != nil {
		bad = checkTarget(*in.Target)
	}
	return v.changeGoals(ctx, p, s, id, ask, func(r model.GoalRules, _ money, g model.GoalLedger) (w model.GoalWrites, err error) {
		if bad != nil {
			return w, bad
		}
		goal, err := usableGoal(r, g, id)
		if err != nil {
			return w, err
		}
		if goal.Bought != "" {
			return w, model.ErrBought
		}
		if err := s.readsAs(in.Currency); err != nil {
			return w, err
		}
		row, err := r.Goal(id)
		if err != nil {
			return w, err
		}
		w, err = s.savingWrites(r, g, goal, row, in, typed)
		if in.Was != nil && *in.Was != (model.GoalSavingWas{Target: goal.Target, Saving: row.Saving, Resume: row.Resume}) &&
			(err != nil || !stands(g, goal, w)) {
			return model.GoalWrites{}, model.ErrChanged
		}
		return w, err
	})
}

// stands says that a goal's target and saving are already as w would have them.
func stands(g model.GoalLedger, goal model.Goal, w model.GoalWrites) bool {
	now := latestRate(g, goal.ID)
	return !slices.ContainsFunc(w.Change, func(to model.Goal) bool { return to.Target != goal.Target }) &&
		!slices.ContainsFunc(w.Rates, func(to model.GoalRate) bool {
			return to.Amount != now.Amount || to.Resume != now.Resume || to.Every != now.Every && to.Amount+to.Resume > 0
		})
}

// savingWrites is what a change of a goal's saving comes to, typed being its amount in the budget's currency.
func (s goalSight) savingWrites(r model.GoalRules, g model.GoalLedger, goal model.Goal, row model.GoalRow, in model.GoalSavingInput,
	typed model.Cents,
) (w model.GoalWrites, err error) {
	id := goal.ID
	if in.Target != nil {
		// One left as it was may go with an amount, but no amount can be worked out from a date that has passed.
		if *in.Target != goal.Target || in.Amount == nil {
			if err := s.notPast(*in.Target); err != nil {
				return w, err
			}
		}
		goal.Target = *in.Target
		w.Change = []model.Goal{goal}
	}
	reached := row.Saved >= goal.Price
	byDate := !reached && in.Amount == nil && in.Target != nil && *in.Target != ""
	given := in.Amount != nil || byDate
	if !given && in.Paused == nil {
		return w, nil
	}

	rate := latestRate(g, id)
	paused := rate.Amount == 0 && rate.Resume > 0
	set, every := cmp.Or(rate.Amount, rate.Resume), rate.Every
	_, next, _ := r.NextSaving()
	room := rules.Most(r, id)
	// One the next period takes nothing for, and with no room, can still be lowered: it takes no more for that.
	if kept := r.Convert(rate.Amount, rate.Every, next); room == 0 && in.Amount != nil && *in.Amount < s.conv.cents(kept) {
		room = kept
	}
	switch {
	case in.Amount != nil:
		// An amount left as shown stays as stored, as a price does.
		limits := []model.Cents{room}
		if *in.Amount > 0 {
			limits = append(limits, r.Convert(set, every, next))
		}
		set, every = s.meant(*in.Amount, typed, limits...), next
		// All that is shown as remaining is all that remains.
		left := goal.Price - row.Saved
		if *in.Amount > 0 && *in.Amount == s.conv.cents(goal.Price)-s.conv.cents(row.Saved) && room == left {
			set = left
		}
		if *in.Amount > 0 && set <= 0 {
			return w, &model.FieldError{Field: "amount", Message: "is too small"}
		}
	case byDate:
		// The least that finishes by then, else the most there is. Not AmountBy, which stops at the room.
		least := sort.Search(int(room), func(i int) bool {
			_, finish := r.Finish(goal.Price-row.Saved, model.Cents(i+1))
			return finish <= *in.Target
		})
		set, every = min(model.Cents(least+1), room), next
		if set == 0 {
			return w, model.ErrNoRoom
		}
	}
	pause := paused && !given
	if in.Paused != nil {
		pause = *in.Paused
	}

	switch {
	case set == 0:
		if in.Amount != nil {
			w.Rates = []model.GoalRate{stopped(r, id, 0, every)}
		}
	case pause:
		w.Rates = []model.GoalRate{stopped(r, id, set, every)}
	case given || paused:
		if room == 0 {
			// A reached goal has no room by its nature, which is no reason to lose its new target.
			if reached && in.Target != nil {
				return w, nil
			}
			if reached {
				return w, model.ErrPriceSaved
			}
			return w, model.ErrNoRoom
		}
		if r.Convert(set, every, next) > room {
			set, every = room, next
		}
		w.Rates = []model.GoalRate{nextRate(r, id, set, every)}
	}
	return w, nil
}

// moved checks what a person asks to move, and gives its amount in the budget's currency.
func (s goalSight) moved(in model.GoalMoneyInput) (model.Cents, error) {
	switch in.Kind {
	case model.AskPutIn, model.AskLeftover, model.AskTakeOut:
	default:
		return 0, &model.FieldError{Field: "kind", Message: "must be put-in, leftover or take-out"}
	}
	if in.Amount <= 0 {
		return 0, &model.FieldError{Field: "amount", Message: "must be above 0"}
	}
	return s.typed("amount", in.Amount)
}

func (v *View) MoveGoalMoney(ctx context.Context, p model.Person, id int64, in model.GoalMoneyInput) (model.GoalChange, error) {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.GoalChange{}, err
	}
	ask, err := s.asks(in.Token, string(in.Kind), id, in)
	if err != nil {
		return model.GoalChange{}, err
	}
	typed, bad := s.moved(in)
	return v.changeGoals(ctx, p, s, id, ask, func(r model.GoalRules, seen money, g model.GoalLedger) (w model.GoalWrites, err error) {
		if err := cmp.Or(bad, s.readsAs(in.Currency)); err != nil {
			return w, err
		}
		goal, err := liveGoal(g, id)
		if err != nil {
			return w, err
		}
		row, err := r.Goal(id)
		if err != nil {
			return w, err
		}
		remaining := goal.Price - row.Saved
		// The price and what is saved, each rounded as shown, can differ from what remains by a digit.
		asNeeded := in.Amount == s.conv.cents(goal.Price)-s.conv.cents(row.Saved)
		move := model.GoalMove{Goal: id, Day: r.Today(), Person: s.me.ID, Name: actorName(s.me)}
		switch in.Kind {
		case model.AskPutIn:
			now := r.Now()
			extra := now.Extra
			limits := []model.Cents{remaining}
			// The leftover's figure means here what it means on its offer.
			if offer := offered(r, seen); offer != nil {
				limits = append(limits, offer.Amount)
			}
			move.Kind, move.Amount = model.MovePutIn, s.meantExtra(in.Amount, typed, now, limits...)
			if asNeeded {
				move.Amount = remaining
				// What remains can be a few cents more than an Extra that shows as enough for it.
				if in.Amount <= s.conv.balance(now).Extra {
					move.Amount = min(extra, remaining)
				}
			}
			err = r.CheckPutIn(id, move.Amount)
		case model.AskLeftover:
			offer := offered(r, seen)
			if offer == nil {
				return w, model.ErrNoLeftover
			}
			move.Kind, move.First, move.Last = model.MoveLeftover, offer.First, offer.Last
			// The offer is for any goal, so taking it whole gives one that needs less what it needs.
			if in.Amount == s.conv.cents(offer.Amount) {
				move.Amount = min(offer.Amount, remaining)
			} else if asNeeded && remaining <= offer.Amount {
				move.Amount = remaining
			} else if move.Amount = s.meant(in.Amount, typed, remaining); remaining > 0 && move.Amount > offer.Amount {
				return w, model.ErrNotEnough
			}
			err = r.CheckPutIn(id, move.Amount)
		case model.AskTakeOut:
			amount := s.meant(in.Amount, typed, row.Saved)
			move.Kind, move.Amount = model.MoveTakenOut, -amount
			err = r.CheckTakeOut(id, amount)
		}
		w.Moves = []model.GoalMove{move}
		return w, err
	})
}

// hides says that the person may not see the goal's purchase. Its account's owner always may, and who has no limit
// where the account is seen or gone: hidden from everybody, it would be locked for good.
func hides(m money, goal model.Goal) bool {
	if i := slices.IndexFunc(m.accounts, func(a model.Account) bool { return a.Hash == goal.PaidFrom && !a.Counts }); i >= 0 {
		a := m.accounts[i]
		return a.Owner != m.person && (!maySee(a, m.person) || goal.PaidOn < m.since)
	}
	if goal.Purchase == "" && goal.PaidFrom != "" { // it waits to be booked, and is listed nowhere
		return m.since != "" && goal.PaidOn < m.from()
	}
	return m.since != "" && goal.Purchase != "" && !slices.ContainsFunc(m.spending(), func(b model.Spending) bool { return b.ID() == goal.Purchase })
}

// pickable are the purchases the goal can be marked bought as: what counts towards the budget, that the person
// may see and no other goal has, and the one it has already.
func pickable(m money, g model.GoalLedger, goal model.Goal) (free []model.Spending, taken map[string]bool) {
	taken = map[string]bool{}
	for _, one := range g.Goals {
		if one.ID != goal.ID && one.Purchase != "" {
			taken[one.Purchase] = true
		}
	}
	for _, b := range m.spending() {
		if !taken[b.ID()] && (b.Spent() > 0 || b.ID() == goal.Purchase) {
			free = append(free, b)
		}
	}
	return free, taken
}

func (v *View) GoalPurchases(ctx context.Context, p model.Person, id int64) (model.PurchaseList, error) {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.PurchaseList{}, err
	}
	goal, err := usableGoal(s.goalRules, s.goalLedger, id)
	if err != nil {
		return model.PurchaseList{}, err
	}
	if hides(s.money, goal) {
		return model.PurchaseList{}, model.ErrPurchaseHidden
	}
	list := model.PurchaseList{
		Freshness: s.freshness(), Currency: s.own, Since: s.money.from(),
		TrackFrom: s.ledger.Installation.TrackFrom, Purchases: []model.Purchase{},
	}
	found, _ := pickable(s.money, s.goalLedger, goal)
	for _, b := range found {
		list.Purchases = append(list.Purchases, s.purchase(b))
	}
	return list, s.translate(ctx, &list)
}

func (v *View) MarkGoalBought(ctx context.Context, p model.Person, id int64, in model.GoalBoughtInput) (model.GoalChange, error) {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.GoalChange{}, err
	}
	ask, err := s.mayAsk(in.Token, "bought", id, in)
	if err != nil {
		return model.GoalChange{}, err
	}
	return v.changeGoals(ctx, p, s, id, ask, func(r model.GoalRules, seen money, g model.GoalLedger) (w model.GoalWrites, err error) {
		goal, err := usableGoal(r, g, id)
		if err != nil {
			return w, err
		}
		// Whatever is picked, so that no pick tells which purchase it is.
		if hides(seen, goal) {
			return w, model.ErrPurchaseHidden
		}
		purchase, already := in.Purchase, goal.Bought != ""
		asIs := already && goal.Purchase == purchase
		if was := in.Was; was != nil && !asIs &&
			(already != (was.State == model.GoalBought) || goal.Purchase != was.Purchase) {
			return w, model.ErrChanged
		}
		if purchase != "" {
			free, taken := pickable(seen, g, goal)
			is := func(b model.Spending) bool { return b.ID() == purchase }
			switch {
			case slices.ContainsFunc(free, is):
				w.Link = &model.GoalLink{Goal: id, Purchase: purchase}
			case asIs:
			// Only one the person may see is said to be taken.
			case taken[purchase] && slices.ContainsFunc(seen.spending(), is):
				return w, model.ErrPurchaseTaken
			default:
				return w, model.ErrNotFound
			}
		} else if goal.PaidFrom != "" { // Purchase is empty while the bank has dropped a pending one
			w.Link = &model.GoalLink{Goal: id}
		}
		if already {
			return w, nil
		}
		row, err := r.Goal(id)
		if err != nil {
			return w, err
		}
		goal.Bought = r.Today()
		w.Change = []model.Goal{goal}
		w.Rates = []model.GoalRate{stopped(r, id, 0, "")}
		if row.Saved > 0 {
			w.Moves = []model.GoalMove{{Goal: id, Day: r.Today(), Kind: model.MoveReleased, Amount: -row.Saved, Person: s.me.ID, Name: actorName(s.me)}}
		}
		return w, nil
	})
}

func (v *View) RemoveGoal(ctx context.Context, p model.Person, id int64, in model.GoalRemoval) (model.GoalChange, error) {
	s, err := v.goalSight(ctx, p)
	if err != nil {
		return model.GoalChange{}, err
	}
	ask, err := s.mayAsk(in.Token, "remove", id, in)
	if err != nil {
		return model.GoalChange{}, err
	}
	return v.changeGoals(ctx, p, s, id, ask, func(r model.GoalRules, _ money, g model.GoalLedger) (w model.GoalWrites, err error) {
		goal, err := liveGoal(g, id)
		if err != nil {
			return w, err
		}
		row, err := r.Goal(id)
		if err != nil {
			return w, err
		}
		if in.Was != nil && in.Was.Saved != row.Saved {
			return w, model.ErrChanged
		}
		goal.Removed = r.Today()
		w.Change = []model.Goal{goal}
		w.Rates = []model.GoalRate{stopped(r, id, 0, "")}
		if row.Saved > 0 {
			w.Moves = []model.GoalMove{{Goal: id, Day: r.Today(), Kind: model.MoveReturned, Amount: -row.Saved, Person: s.me.ID, Name: actorName(s.me)}}
		}
		return w, nil
	})
}
