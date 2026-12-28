package view

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/planner"
)

// recentBeforeOneOff is how far before the oldest unpaid one-off's month recent gives times: a payment in the
// one-off's window, or picked for it, may tick off one that fell due earlier.
const recentBeforeOneOff = 59

// oneOffBefore is how far before that month payments and ticks are read: recent's times compete for a payment with
// those of two months before them, whose windows open days earlier.
const oneOffBefore = 151

// planMonthsBack is how far back payments are read: the planner looks two months before the month it is asked
// about, which the late times reach one month further back than, and a window opens days before its due time.
const planMonthsBack = 4

// beyondSight is a day before which nothing of an account can be seen, for one the person may know nothing of.
const beyondSight = model.Date("9999-12-31")

// planFeed is a plan with what the person looking may know of the accounts it names.
type planFeed struct {
	s      *sight
	stored model.PersonPlan
	plan   planner.Plan // Lines as stored.Lines; an account is keyed by its id and a line's currency
	// accounts are the ones the person may be told the name of, by id.
	accounts map[string]seenAccount
	hidden   map[string]bool   // the lines of someone else's plan whose account the person may not know of
	withheld map[planDue]bool  // the times whose tick the person may not know of
	names    map[string]string // who each payment was with, by account key and payment id
	pending  map[string]bool   // the payments not booked yet, as names
	ids      map[string]string // each payment's Purchase.ID, as names
	// oldTicks are the times whose hand-typed amount was brought into the line's currency at an old rate.
	oldTicks map[planDue]model.Date
	// known are the accounts the maker may see: only their numbers may change what a payment is called.
	known []model.Account
	own   map[string]string // by Purchase.ID, the moves between two accounts of one person, as movesOfOnesOwn gives them
	// moveTo names the accounts of known that the person looking sees, by Account.Hash, and moved is, as names, the one
	// a move goes to or comes from.
	moveTo, moved map[string]string
}

type planDue struct {
	line string
	due  model.Date
}

// planAccount keeps the payments of an account that holds several currencies apart.
func planAccount(account, currency string) string {
	if account == "" {
		return ""
	}
	return account + "\x00" + currency
}

// feed gathers what the planner needs. Payments come through the gate alone: those of the person looking, and
// for someone else's plan those of the accounts its maker owns, from the day the person can see back to.
func (v *View) feed(ctx context.Context, p model.Person, of int64) (planFeed, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return planFeed{}, err
	}
	return v.feedOf(ctx, s, of)
}

// feedOf is feed for a request that has looked already.
func (v *View) feedOf(ctx context.Context, s *sight, of int64) (planFeed, error) {
	// No look at the plan matches a time before this.
	today := s.money.rules.Today()
	month, err := time.Parse(time.DateOnly, string(today[:8])+"01")
	if err != nil {
		return planFeed{}, err
	}
	stored, err := v.store.Plan(ctx, s.me, of)
	if err != nil {
		return planFeed{}, err
	}
	seen, err := v.seen(ctx, s)
	if err != nil {
		return planFeed{}, err
	}
	f := planFeed{s: s, stored: stored, accounts: map[string]seenAccount{}, hidden: map[string]bool{}, withheld: map[planDue]bool{}, names: map[string]string{}, moved: map[string]string{}, pending: map[string]bool{}, ids: map[string]string{}, oldTicks: map[planDue]model.Date{},
		plan: planner.Plan{Accounts: map[string]planner.Account{}, Today: s.money.rules.Today()}}
	owner := map[string]int64{} // of each of the known accounts, by id
	for _, a := range seen {
		f.accounts[a.Hash] = a
		if of == s.me.ID {
			f.known = append(f.known, a.Account)
			owner[a.Hash] = a.Owner
		}
	}

	// The maker's own accounts that the person looking does not see are used, and never named.
	maker := s.me
	makers := map[string]seenAccount{}
	if i := slices.IndexFunc(s.people, func(one model.Person) bool { return one.ID == of }); of != s.me.ID && i >= 0 {
		maker = s.people[i]
		theirs, err := v.store.SeenAccounts(ctx, maker)
		if err != nil {
			return planFeed{}, err
		}
		for _, a := range theirs {
			f.known = append(f.known, a.Account)
			owner[a.Hash] = a.Owner
			if _, ok := f.accounts[a.Hash]; a.Mine && !ok {
				makers[a.Hash] = seenAccount{SeenAccount: a, Since: s.money.since}
			}
		}
	}

	// A move is told by its two sides, whichever accounts the lines are in, and is one for whoever looks.
	var all []model.AccountSpan
	for _, a := range f.known {
		all = append(all, model.AccountSpan{Account: a.Hash})
	}
	entries, err := v.entries(ctx, s, maker, all)
	if err != nil {
		return planFeed{}, err
	}
	f.own = movesOfOnesOwn(entries, f.known, owner)
	f.moveTo = s.toldApart(slices.DeleteFunc(slices.Clone(f.known), func(a model.Account) bool { return !s.visible[a.Hash] }), s.short)

	var mine, others []model.AccountSpan
	for _, l := range stored.Lines {
		key := planAccount(l.Account, l.Currency)
		line := planner.Line{ID: l.ID, Incoming: l.Incoming, Name: l.Name, Amount: l.Amount, Currency: l.Currency, Varies: l.Varies,
			Every: l.Every, Weekday: l.Weekday, Monthday: l.Monthday, Start: l.Start, Account: key, ByHand: l.ByHand, Words: l.Words,
			Created: model.DateOf(l.Created.In(s.at.Location()))}
		if !l.Changed.IsZero() {
			line.Changed = model.DateOf(l.Changed.In(s.at.Location()))
		}
		a, ok := f.accounts[l.Account]
		spans := &mine
		if !ok {
			a, ok = makers[l.Account]
			spans = &others
		}
		switch {
		case ok:
			if _, done := f.plan.Accounts[key]; !done {
				account := planner.Account{From: a.Since}
				if !a.LastRead.IsZero() {
					account.Read = model.DateOf(a.LastRead.In(s.at.Location()))
				}
				f.plan.Accounts[key] = account
				*spans = append(*spans, model.AccountSpan{Account: a.Hash, Since: a.Since})
			}
		case l.Account != "" && of != s.me.ID:
			// Neither what the maker said of it nor whether the account is still there is passed on.
			f.hidden[l.ID], line.ByHand = true, false
			f.plan.Accounts[key] = planner.Account{From: beyondSight}
		}
		f.plan.Lines = append(f.plan.Lines, line)
	}
	lines := map[string]string{} // each line's currency, by its id
	for _, l := range stored.Lines {
		lines[l.ID] = l.Currency
	}
	for _, t := range stored.Ticks {
		a, seen := f.accounts[t.Account]
		if !seen {
			a, seen = makers[t.Account]
		}
		switch {
		case f.hidden[t.Line]:
		// A picked amount is of its payment's account and day, whatever the line names now.
		case of != s.me.ID && t.Account != "" && (!seen || t.Day < a.Since):
			f.withheld[planDue{t.Line, t.Due}] = true
			f.plan.Untold = append(f.plan.Untold, planner.Untold{Line: t.Line, Due: t.Due})
		default:
			tick := planner.Tick{Line: t.Line, Due: t.Due, Paid: t.Paid, Amount: t.Amount, Day: t.Day}
			if t.Amount != nil && t.Currency != lines[t.Line] {
				tick.Made = t.Currency
			}
			f.plan.Ticks = append(f.plan.Ticks, tick)
		}
	}

	// Every account is read, and every line's ticks are kept, back to one same day: with less of either, a time
	// that competes with an old one-off would take another payment than it did, and the one-off change with it.
	floor := model.DateOf(s.at.AddDate(0, -planMonthsBack, 0))
	since := model.DateOf(month.AddDate(0, -planMonthsBack-1, 0))
	if oldest := f.plan.OldestPastOneOff(); oldest != "" {
		back := oldest.AddDays(-oneOffBefore)
		floor, since = min(floor, back), min(since, back)
	}
	for _, spans := range [][]model.AccountSpan{mine, others} {
		for i := range spans {
			spans[i].Since = max(spans[i].Since, floor)
		}
	}
	// A one-off's own tick says it is done however old it is.
	f.plan.Ticks = slices.DeleteFunc(f.plan.Ticks, func(t planner.Tick) bool {
		return t.Due < since && !slices.ContainsFunc(f.plan.Lines, func(l planner.Line) bool {
			if l.ID != t.Line {
				return false
			}
			_, oneOff := l.PastOneOff(today)
			return oneOff
		})
	})
	for i := range f.plan.Ticks {
		tick := &f.plan.Ticks[i]
		if tick.Made == "" {
			continue
		}
		to := lines[tick.Line]
		worth, old, err := s.worthIn(ctx, *tick.Amount, model.CurrencyOf(tick.Made), model.CurrencyOf(to), f.plan.Today)
		f.oldTicks[planDue{tick.Line, tick.Due}] = old
		switch {
		case err == nil:
			tick.InLine = &worth
		case !errors.Is(err, model.ErrNoRate) && !errors.Is(err, errTooLarge):
			return planFeed{}, err
		}
	}

	if err := v.feedPayments(ctx, &f, s.me, mine, of != s.me.ID); err != nil {
		return planFeed{}, err
	}
	return f, v.feedPayments(ctx, &f, maker, others, true)
}

// feedPayments reads the accounts' payments as reader; unasked says that the person looking is asked about none.
func (v *View) feedPayments(ctx context.Context, f *planFeed, reader model.Person, spans []model.AccountSpan, unasked bool) error {
	if len(spans) == 0 {
		return nil
	}
	entries, err := v.entries(ctx, f.s, reader, spans)
	if err != nil {
		return err
	}
	for _, e := range entries {
		key := planAccount(e.Account, e.Currency)
		account, wanted := f.plan.Accounts[key]
		// A pending one counts: nothing is kept, so a hold that goes away or changes puts itself right.
		if !wanted || e.Status != model.StatusBooked && e.Status != model.StatusPending {
			continue
		}
		amount := e.Amount
		if !e.Credit {
			amount = -amount
		}
		merchant := model.MerchantOf(e.Entry, f.known)
		words := model.MerchantKey(merchant)
		other, own := f.own[e.ID()]
		// One still pending cannot be picked yet.
		account.Payments = append(account.Payments, planner.Payment{ID: e.Key, Day: e.Day(), Amount: amount, Words: words,
			NotOffered: unasked || e.Status == model.StatusPending, Own: own})
		f.plan.Accounts[key] = account
		// A move is named as on the account's page, never by the bank's words for it.
		name := merchant
		if custom := f.s.merchants[words].Custom; custom != "" {
			name = custom
		} else if to := f.moveTo[other]; own && to != "" {
			f.moved[key+"\x00"+e.Key] = to
			name = transferWords + to
			if e.Credit {
				name = "From " + to
			}
		}
		f.names[key+"\x00"+e.Key], f.pending[key+"\x00"+e.Key] = name, e.Status == model.StatusPending
		f.ids[key+"\x00"+e.Key] = e.ID()
	}
	return nil
}

func (v *View) Plan(ctx context.Context, p model.Person, of int64) (model.PlanMonth, error) {
	f, err := v.feed(ctx, p, of)
	if err != nil {
		return model.PlanMonth{}, err
	}
	in, convert, old, failed := f.s.planConverter(ctx, f.stored.Lines, f.plan.Today)
	month := f.plan.Month(convert)
	out := model.PlanMonth{
		Month: string(f.plan.Today[:7]), Today: f.plan.Today, Currency: in, Mine: of == f.s.me.ID, Owner: f.stored.Owner,
		Left: month.Left, In: month.In, Out: month.Out, Paid: month.Paid, ToPay: month.ToPay, ToArrive: month.ToArrive,
		LeftOut: append([]string{}, month.LeftOut...), Lines: []model.PlanMonthLine{},
	}
	if out.Mine {
		out.Viewers = append([]int64{}, f.stored.Viewers...)
		shared, err := v.store.SharedPlans(ctx, f.s.me)
		if err != nil {
			return model.PlanMonth{}, err
		}
		out.Shared = append([]int64{}, shared...)
	}
	for i, l := range f.stored.Lines {
		// A viewer is not told that a past one-off was paid.
		if !out.Mine {
			month.Lines[i].TickedBefore, month.Lines[i].DoneBefore = nil, nil
		}
		line := f.line(l, month.Lines[i], convert)
		line.RateDay = f.rateDay(line, month.Lines[i], old)
		out.RateDay = oldest(out.RateDay, line.RateDay)
		// A viewer is told of a past one-off's alone, without which it would look paid to them.
		_, oneOff := f.plan.Lines[i].PastOneOff(f.plan.Today)
		switch {
		case !oneOff && !out.Mine:
			line.LateBefore = nil
		case oneOff:
			line.LateBefore = slices.DeleteFunc(line.LateBefore, func(t model.PlanTime) bool { return f.settled(i, t, out.Mine) })
		}
		out.Lines = append(out.Lines, line)
	}
	return out, failed()
}

// planConverter turns amounts into the looking person's currency, which it gives too: that of the plan with these
// lines. old takes the currencies converted at an old rate, with its day; failed says what went wrong other than
// there being no rate.
func (s *sight) planConverter(ctx context.Context, lines []model.PlanLine, today model.Date) (in model.Currency, convert planner.Convert, old map[string]model.Date, failed func() error) {
	currencies := make([]model.Asset, len(lines))
	for i, l := range lines {
		currencies[i].Currency = l.Currency
	}
	in = s.assetCurrency(currencies)
	var rateErr error
	old = map[string]model.Date{}
	convert = func(amount model.Cents, currency string) (model.Cents, bool) {
		if in.Code == "" {
			return 0, false
		}
		worth, day, err := s.worthIn(ctx, amount, model.CurrencyOf(currency), in, today)
		if day != "" {
			old[currency] = day
		}
		if err != nil && !errors.Is(err, model.ErrNoRate) && !errors.Is(err, errTooLarge) {
			rateErr = err
		}
		return worth, err == nil
	}
	return in, convert, old, func() error { return rateErr }
}

// worthNow is the amount converted, or nil without a rate.
func worthNow(convert planner.Convert, amount model.Cents, currency string) *model.Cents {
	if worth, ok := convert(amount, currency); ok {
		return &worth
	}
	return nil
}

// rateDay is the day of the oldest old rate a figure of the line stands on, or empty.
func (f planFeed) rateDay(l model.PlanMonthLine, m planner.LineMonth, old map[string]model.Date) (day model.Date) {
	if l.AmountNow != nil {
		day = old[l.Currency]
	}
	times := append(slices.Clip(m.Times), m.DoneBefore...)
	if m.TickedBefore != nil {
		times = append(slices.Clip(times), *m.TickedBefore)
	}
	for _, t := range times {
		if t.Made != nil {
			day = oldest(day, oldest(old[t.Made.Made], f.oldTicks[planDue{l.ID, t.Due}]))
		}
	}
	return day
}

// oldest is the earlier of two days, of which either may be empty.
func oldest(a, b model.Date) model.Date {
	if a == "" || b != "" && b < a {
		return b
	}
	return a
}

// line is one line as the person looking may be told of it.
func (f planFeed) line(l model.PlanLine, m planner.LineMonth, convert planner.Convert) model.PlanMonthLine {
	out := model.PlanMonthLine{
		ID: l.ID, Incoming: l.Incoming, Name: l.Name, Section: l.Section, Group: l.Group, Amount: l.Amount, Currency: l.Currency,
		Varies: l.Varies, Every: l.Every, Weekday: l.Weekday, Monthday: l.Monthday, Start: l.Start, ByHand: l.ByHand,
		AccountGone: m.AccountGone, AmountNow: worthNow(convert, l.Amount, l.Currency), CountsNow: m.CountsNow, Status: string(m.State), Times: []model.PlanTime{},
	}
	if a, ok := f.accounts[l.Account]; ok {
		name, _ := f.s.called(a.Account, f.s.short(a.Account))
		out.Account = &model.PlanAccount{ID: a.Hash, Name: name}
	}
	if m.NotReadSince != "" {
		out.NotReadSince = &m.NotReadSince
	}
	var unsure, late bool
	for _, t := range m.Times {
		if f.untold(l.ID, t) {
			t.State, t.Maybe, unsure = planner.StateUnknown, nil, true
		}
		late = late || t.State == planner.StateLate
		out.Times = append(out.Times, f.time(out, t, convert, planAccount(l.Account, l.Currency)))
	}
	for _, t := range m.LateBefore {
		if f.untold(l.ID, t) {
			t.State, t.Maybe = planner.StateUnknown, nil
		}
		out.LateBefore = append(out.LateBefore, f.time(out, t, convert, planAccount(l.Account, l.Currency)))
	}
	for _, t := range m.DoneBefore {
		out.DoneBefore = append(out.DoneBefore, f.time(out, t, convert, planAccount(l.Account, l.Currency)))
	}
	if m.TickedBefore != nil {
		t := f.time(out, *m.TickedBefore, convert, planAccount(l.Account, l.Currency))
		out.TickedBefore = &t
	}
	if unsure && !late {
		out.Status = string(planner.StateUnknown)
	}
	return out
}

// viewerMonths is how many months after its own a viewer is still told of a one-off that cannot be told.
const viewerMonths = 3

// settled says that a past one-off's time, of which nothing can be told, is not to stay on the plan for good: for
// the maker where its day lies before what they can see, for a viewer some months after its month.
func (f planFeed) settled(line int, t model.PlanTime, mine bool) bool {
	if t.State != string(planner.StateUnknown) {
		return false
	}
	l := f.plan.Lines[line]
	if !mine {
		return t.Due < model.DateOf(f.s.at.AddDate(0, 0, 1-f.s.at.Day()).AddDate(0, -viewerMonths, 0))
	}
	// Not read since its day, a later read may still tell.
	return f.plan.Accounts[l.Account].Read > t.Due && t.Due < f.plan.Accounts[l.Account].From
}

// untold says that the maker said the time was paid, which the person looking may not know: without that it is
// not to be called late, nor still to pay once past.
func (f planFeed) untold(line string, t planner.Time) bool {
	return (t.State == planner.StateLate || t.State == planner.StateDue && t.Due < f.plan.Today) && f.withheld[planDue{line, t.Due}]
}

func (f planFeed) time(line model.PlanMonthLine, t planner.Time, convert planner.Convert, account string) model.PlanTime {
	one := model.PlanTime{Due: t.Due, State: string(t.State), Amount: t.Amount, Over: t.Over}
	mine := f.stored.Owner == f.s.me.ID
	if mine {
		one.Payment = t.Payment
	}
	if len(t.Parts) > 0 {
		one.Part = &model.PlanPart{Amount: t.Part(), AmountNow: worthNow(convert, t.Part(), line.Currency)}
		for _, pay := range t.Parts {
			part := model.PlanPartPayment{Day: pay.Day}
			if mine {
				part.ID = pay.ID
			}
			one.Part.Payments = append(one.Part.Payments, part)
		}
	}
	if t.Maybe != nil {
		amount := max(t.Maybe.Amount, -t.Maybe.Amount)
		one.Maybe = &model.PlanMaybe{ID: t.Maybe.ID, Day: t.Maybe.Day,
			// The page asks "Paid to …", so a move is the account alone here.
			Name:   cmp.Or(f.moved[account+"\x00"+t.Maybe.ID], f.names[account+"\x00"+t.Maybe.ID]),
			Amount: amount, AmountNow: worthNow(convert, amount, line.Currency)}
	}
	switch {
	case t.Made != nil:
		one.AmountNow = worthNow(convert, *t.Made.Amount, t.Made.Made)
	case t.Amount != nil:
		one.AmountNow = worthNow(convert, *t.Amount, line.Currency)
	}
	// The difference of the two figures shown, so that they add up.
	if t.Over != nil && one.AmountNow != nil && line.AmountNow != nil {
		// Too little to show in the person's currency is no difference there.
		if over := *one.AmountNow - *line.AmountNow; over != 0 {
			one.OverNow = &over
		}
	}
	if t.Day != "" {
		one.Day = &t.Day
	}
	by := string(t.By)
	// Said "not paid" by hand: the page offers to take that back.
	if t.State != planner.StatePaid && t.Maybe == nil && slices.ContainsFunc(f.plan.Ticks, func(k planner.Tick) bool { return k.Line == line.ID && k.Due == t.Due && !k.Paid }) {
		by = string(planner.ByHand)
	}
	if by != "" {
		one.By = &by
	}
	return one
}

// recent gives what became of every time that the payments read can speak of, those of next month with them,
// as they may have been paid early.
func (f planFeed) recent() [][]planner.Time {
	from := model.DateOf(f.s.at.AddDate(0, 1-planMonthsBack, 0))
	if oldest := f.plan.OldestPastOneOff(); oldest != "" {
		from = min(from, oldest.AddDays(-recentBeforeOneOff))
	}
	return f.plan.Match(from, f.plan.Today.AddDays(31))
}

func (v *View) PlanFound(ctx context.Context, p model.Person, to model.PlanLine) (words string, ticks []model.PlanTick, err error) {
	f, err := v.feed(ctx, p, p.ID)
	if err != nil {
		return "", nil, err
	}
	i := slices.IndexFunc(f.plan.Lines, func(l planner.Line) bool { return l.ID == to.ID })
	if i < 0 {
		return "", nil, nil
	}
	l, stored := f.plan.Lines[i], f.stored.Lines[i]
	payments := map[string]planner.Payment{}
	for _, pay := range f.plan.Accounts[l.Account].Payments {
		payments[pay.ID] = pay
	}
	teaches := l.Words == "" && (strings.TrimSpace(to.Name) != l.Name || to.Amount != l.Amount)
	lastMonth := model.DateOf(f.s.at.AddDate(0, 0, -f.s.at.Day()))[:8] + "01"
	var last model.Date
	for _, t := range f.recent()[i] {
		ids := t.Payments()
		// A pending one may be dropped, or booked as another amount and in other words.
		if len(ids) == 0 || slices.ContainsFunc(ids, func(id string) bool { return f.pending[l.Account+"\x00"+id] }) {
			continue
		}
		var amount model.Cents
		for _, id := range ids {
			pay := payments[id]
			amount += max(pay.Amount, -pay.Amount)
			// One found by its amount alone may be a stranger's.
			if teaches && pay.Day > last && l.Named(pay.Words) {
				words, last = pay.Words, pay.Day
			}
		}
		// A past one-off is looked for however old, so what paid it is kept too.
		_, oneOff := l.PastOneOff(f.plan.Today)
		if t.By == planner.ByBank && (t.Due >= lastMonth || oneOff) {
			ticks = append(ticks, model.PlanTick{Line: l.ID, Due: t.Due, Paid: true, Amount: &amount, Currency: stored.Currency, Account: stored.Account, Day: t.Day})
		}
	}
	return words, ticks, nil
}

func (v *View) PlanFoundByWords(ctx context.Context, p model.Person, line string, due model.Date) (bool, error) {
	f, err := v.feed(ctx, p, p.ID)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(f.plan.Lines, func(l planner.Line) bool { return l.ID == line })
	if i < 0 {
		return false, nil
	}
	l := f.plan.Lines[i]
	for _, t := range f.plan.Match(due, due)[i] {
		for _, pay := range f.plan.Accounts[l.Account].Payments {
			if t.By == planner.ByBank && slices.Contains(t.Payments(), pay.ID) {
				return l.Learned(pay.Words), nil
			}
		}
	}
	return false, nil
}

// dueDays is how far from today a due day may be asked about: past the ten years either way that a line may start in.
const dueDays = 11 * 366

func (v *View) PlanPayments(ctx context.Context, p model.Person, line string, due model.Date) ([]model.PlanPayment, error) {
	f, err := v.feed(ctx, p, p.ID)
	if err != nil {
		return nil, err
	}
	if due < f.plan.Today.AddDays(-dueDays) || due > f.plan.Today.AddDays(dueDays) {
		return nil, &model.FieldError{Field: "due", Message: "is too far from today"}
	}
	i := slices.IndexFunc(f.plan.Lines, func(l planner.Line) bool { return l.ID == line })
	if i < 0 {
		return nil, model.ErrNotFound
	}
	l := f.plan.Lines[i]
	from, to, ok := l.Window(due)
	if !ok {
		return nil, &model.FieldError{Field: "due", Message: "is not a day this line falls due"}
	}
	account := f.stored.Lines[i].Account
	// What each payment ticks off now, so that none is taken from another line without knowing.
	taken := map[string]string{}
	holders := map[string]*model.PlanTick{}
	for j, times := range f.recent() {
		for _, t := range times {
			if j != i && f.plan.Lines[j].Account == l.Account {
				for _, id := range t.Payments() {
					taken[id] = f.plan.Lines[j].Name
				}
			}
			if f.plan.Lines[j].Account == l.Account && t.Payment != "" && (j != i || t.Due != due) && slices.ContainsFunc(f.plan.Ticks, func(k planner.Tick) bool {
				return k.Line == f.plan.Lines[j].ID && k.Due == t.Due && k.Day == t.Day
			}) {
				holders[t.Payment] = &model.PlanTick{Line: f.plan.Lines[j].ID, Due: t.Due}
			}
		}
	}
	out := []model.PlanPayment{}
	_, convert, old, failed := f.s.planConverter(ctx, f.stored.Lines, f.plan.Today)
	for _, pay := range f.plan.Accounts[l.Account].Payments {
		if pay.Day < from || pay.Day > to || pay.Amount == 0 || (pay.Amount > 0) != l.Incoming ||
			// One picked now would be booked as another, perhaps of another amount.
			f.pending[l.Account+"\x00"+pay.ID] {
			continue
		}
		amount := max(pay.Amount, -pay.Amount)
		now := worthNow(convert, amount, l.Currency)
		var rateDay model.Date
		if now != nil {
			rateDay = old[l.Currency]
		}
		out = append(out, model.PlanPayment{ID: pay.ID, Day: pay.Day, Name: f.names[l.Account+"\x00"+pay.ID],
			Amount: amount, AmountNow: now, RateDay: rateDay, Words: pay.Words, Account: account, TicksOff: taken[pay.ID], Holder: holders[pay.ID]})
	}
	// The free ones first.
	slices.SortStableFunc(out, func(a, b model.PlanPayment) int { return min(len(a.TicksOff), 1) - min(len(b.TicksOff), 1) })
	return out, failed()
}

func (v *View) LatePlanLines(ctx context.Context, p model.Person) ([]model.LatePlanLine, error) {
	f, err := v.feed(ctx, p, p.ID)
	if err != nil {
		return nil, err
	}
	var out []model.LatePlanLine
	for _, o := range f.plan.Late() {
		out = append(out, model.LatePlanLine{Line: o.Line, Name: o.Name, Due: o.Due, InMonth: o.InMonth})
	}
	return out, nil
}
