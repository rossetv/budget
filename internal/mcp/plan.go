package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func planTools() toolFamily {
	return toolFamily{
		reads:    []string{"get_plan", "list_repeating_payments_for_plan", "list_plan_line_payments"},
		writes:   []string{"add_plan_lines", "change_plan_line", "remove_plan_line", "tick_plan_line"},
		register: (*tools).planRegister,
	}
}

const lineFields = "incoming is money in (else money out); amount is in major units, a decimal string such as \"12.50\", above 0 in either direction. " +
	"every is week (with weekday 1 Monday to 7), 2weeks or 4weeks (with start, the first due day), month (with monthday 1 to 31, 31 being the last day), " +
	"3months, year or once (with start, the 1st of a month it falls due in). " +
	"account is an id from list_accounts or list_repeating_payments_for_plan, so that the bank's payments tick the line off; its currency is then the line's. " +
	"by_hand says it is only ever ticked by hand. section and group (only within a section) head a line of money out."

func (t *tools) planRegister(s *sdk.Server) {
	read(s, "get_plan", "This month of this person's own plan of what comes in and what goes out: left over (below 0 the month comes up short), "+
		"in, out, paid, still to pay and still to arrive, and every line with its status (paid, due, late, aside, unknown when it cannot be told, "+
		"or other-month) and its due days. lateBefore holds a due time before this month that is not shown as paid, such as a one-off "+
		"still unpaid: it can be ticked by its due day. part on a due time is what smaller payments have paid of it so far: the rest is still to pay, and it is paid once they add up. maybe on a due time is a payment that may have paid it: ask, then answer with tick_plan_line and that payment, paid for yes and not_paid for no. One of about the amount leaves it due; one further off leaves it late. tickedBefore is a past one-off ticked by hand this month, and doneBefore a repeating line’s times of last month ticked by hand: clear takes one back. amountNow and overNow are amounts in the currency of the sums. rateDay, on the answer or a line, says a figure is converted at an old exchange rate, of that day: say so. of is the id of someone in shared, to look at their plan instead; theirs cannot be changed.", t.getPlan)
	read(s, "list_repeating_payments_for_plan", "The payments that repeat in the accounts this person may see and that no line of their plan covers yet "+
		"(one line covers one of them, or several of one payee that make its amount), "+
		"each ready to add with add_plan_lines: give its account and keep its words. One with own moves money between "+
		"accounts of one person: add it only if they ask. One with like may already be in the plan as the line of that name: "+
		"add it only if they say it is another payment.", t.planRepeating)
	read(s, "list_plan_line_payments", "The bank payments that can be picked as one due time of a line of this person's plan, "+
		"by the line's id and the due day as get_plan gives it, to tick it with tick_plan_line. "+
		"ticksOff names another line the payment ticks off now: picking it takes it from that line, so say so first.", t.linePayments)
	write(s, "add_plan_lines", "Add lines to this person's own plan, all or none. Each needs name, amount and every. "+lineFields+
		" currency is only for a line whose account does not give one, and defaults to this person's.", false, t.addLines)
	write(s, "change_plan_line", "Change one line of this person's own plan by its id from get_plan; what is left out stays, "+
		"also an account this person can no longer see (accountGone). "+lineFields+
		" An empty account takes the account off.", false, t.changeLine)
	write(s, "remove_plan_line", "Remove one line of this person's own plan, with what was ticked on it, by its id from get_plan.", true, t.removeLine)
	write(s, "tick_plan_line", "Say by hand what became of one due time of a line of this person's own plan: due is a due day as get_plan gives it, "+
		"mark is paid, not_paid, or clear to take back what was said. With paid, give either the amount really paid, or payment, "+
		"an id from list_plan_line_payments, which also teaches the line to find that payment from then on. "+
		"not_paid with payment says that payment was not this time's, as answering no to maybe: the time stays unpaid and is not asked about that payment again.", false, t.tickLine)
}

type planAnswer struct {
	Month string     `json:"month"`
	Today model.Date `json:"today"`
	Mine  bool       `json:"mine"`
	Owner int64      `json:"owner"`
	// The sums are null when no one currency can be told for them.
	Left     *money       `json:"left"`
	In       *money       `json:"in"`
	Out      *money       `json:"out"`
	Paid     *money       `json:"paid"`
	ToPay    *money       `json:"toPay"`
	ToArrive *money       `json:"toArrive"`
	Shared   []planPerson `json:"shared,omitzero"` // whose plans this person may look at
	// RateDay is set only when a figure here stands on an old exchange rate: that rate's day.
	RateDay model.Date `json:"rateDay,omitempty"`
	Lines   []planLine `json:"lines"`
	// Untrusted holds the names of the lines that have no exchange rate and so are in no sum.
	Untrusted struct {
		LeftOut []string `json:"leftOut"`
	} `json:"untrusted"`
}

type planPerson struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type planLine struct {
	ID           string      `json:"id"`
	Incoming     bool        `json:"incoming"`
	Amount       money       `json:"amount"`
	Varies       bool        `json:"varies"`
	Every        string      `json:"every"`
	Weekday      int         `json:"weekday,omitempty"`
	Monthday     int         `json:"monthday,omitempty"`
	Start        model.Date  `json:"start,omitempty"`
	Account      *string     `json:"account"` // null for none, and for one this person may not see
	ByHand       bool        `json:"byHand"`
	AccountGone  bool        `json:"accountGone"`
	Status       string      `json:"status"`
	AmountNow    *money      `json:"amountNow"` // amount in the currency of the sums
	CountsNow    *money      `json:"countsNow"` // this month's share, in the currency of the sums
	RateDay      model.Date  `json:"rateDay,omitempty"`
	NotReadSince *model.Date `json:"notReadSince,omitempty"`
	Times        []planTime  `json:"times"`
	LateBefore   []planTime  `json:"lateBefore,omitempty"` // due before this month and not shown as paid
	// TickedBefore is the time of a "just once" line of a past month that its maker ticked by hand this month.
	TickedBefore *planTime `json:"tickedBefore,omitempty"`
	// DoneBefore are a repeating line's times of last month that its maker ticked by hand.
	DoneBefore []planTime `json:"doneBefore,omitempty"`
	Untrusted  lineText   `json:"untrusted"`
}

type lineText struct {
	Name    string `json:"name"`
	Section string `json:"section"`
	Group   string `json:"group"`
	Account string `json:"account"` // the account's name
}

type planTime struct {
	Due    model.Date  `json:"due"`
	State  string      `json:"state"`
	Day    *model.Date `json:"day,omitempty"`
	Amount *money      `json:"amount,omitempty"`
	By     *string     `json:"by,omitempty"` // bank or hand
	Over   *money      `json:"over,omitempty"`
	// AmountNow and OverNow are in the currency of the sums.
	AmountNow *money `json:"amountNow,omitempty"`
	OverNow   *money `json:"overNow,omitempty"`
	// Part is what smaller payments have paid of it, all of it where the state is paid.
	Part *planPart `json:"part,omitempty"`
	// Maybe is a payment that may be the one, until the person says: tick_plan_line takes it as payment.
	Maybe *planMaybe `json:"maybe,omitempty"`
}

type planPart struct {
	Amount    money                   `json:"amount"`
	AmountNow *money                  `json:"amountNow,omitempty"`
	Payments  []model.PlanPartPayment `json:"payments"`
}

type planMaybe struct {
	Payment   string     `json:"payment"`
	Day       model.Date `json:"day"`
	Amount    money      `json:"amount"`
	AmountNow *money     `json:"amountNow,omitempty"`
	Untrusted struct {
		Name string `json:"name"`
	} `json:"untrusted"`
}

func moneyOf(c *model.Cents, cur model.Currency) *money {
	if c == nil || cur.Code == "" {
		return nil
	}
	m := amount(*c, cur)
	return &m
}

// monthOf is the month of the plan of the person with the id of, as this person may be told of it.
func (t *tools) monthOf(ctx context.Context, of int64) (planAnswer, error) {
	m, err := t.view.Plan(ctx, t.me, of)
	if err != nil {
		return planAnswer{}, err
	}
	cur := m.Currency
	out := planAnswer{Month: m.Month, Today: m.Today, Mine: m.Mine, Owner: m.Owner, RateDay: m.RateDay, Left: moneyOf(&m.Left, cur), In: moneyOf(&m.In, cur),
		Out: moneyOf(&m.Out, cur), Paid: moneyOf(&m.Paid, cur), ToPay: moneyOf(&m.ToPay, cur), ToArrive: moneyOf(&m.ToArrive, cur), Lines: []planLine{}}
	out.Untrusted.LeftOut = shortenedAll(m.LeftOut)
	for _, l := range m.Lines {
		own := model.CurrencyOf(l.Currency)
		one := planLine{ID: l.ID, Incoming: l.Incoming, Amount: amount(l.Amount, own), Varies: l.Varies, Every: string(l.Every),
			Weekday: l.Weekday, Monthday: l.Monthday, Start: l.Start, ByHand: l.ByHand, AccountGone: l.AccountGone, Status: l.Status,
			AmountNow: moneyOf(l.AmountNow, cur), CountsNow: moneyOf(l.CountsNow, cur), RateDay: l.RateDay, NotReadSince: l.NotReadSince, Times: []planTime{},
			Untrusted: lineText{Name: shortened(l.Name), Section: shortened(l.Section), Group: shortened(l.Group)}}
		if l.Account != nil {
			one.Account, one.Untrusted.Account = &l.Account.ID, shortened(l.Account.Name)
		}
		told := func(at model.PlanTime) planTime {
			one := planTime{Due: at.Due, State: at.State, Day: at.Day, Amount: moneyOf(at.Amount, own), By: at.By, Over: moneyOf(at.Over, own),
				AmountNow: moneyOf(at.AmountNow, cur), OverNow: moneyOf(at.OverNow, cur)}
			if p := at.Part; p != nil {
				one.Part = &planPart{amount(p.Amount, own), moneyOf(p.AmountNow, cur), p.Payments}
			}
			if m := at.Maybe; m != nil {
				one.Maybe = &planMaybe{Payment: m.ID, Day: m.Day, Amount: amount(m.Amount, own), AmountNow: moneyOf(m.AmountNow, cur)}
				one.Maybe.Untrusted.Name = shortened(m.Name)
			}
			return one
		}
		for _, at := range l.Times {
			one.Times = append(one.Times, told(at))
		}
		for _, at := range l.LateBefore {
			one.LateBefore = append(one.LateBefore, told(at))
		}
		for _, at := range l.DoneBefore {
			one.DoneBefore = append(one.DoneBefore, told(at))
		}
		if l.TickedBefore != nil {
			at := told(*l.TickedBefore)
			one.TickedBefore = &at
		}
		out.Lines = append(out.Lines, one)
	}
	if len(m.Shared) > 0 {
		people, err := t.names(ctx, len(m.Shared))
		if err != nil {
			return planAnswer{}, err
		}
		for _, id := range m.Shared {
			out.Shared = append(out.Shared, planPerson{id, people[id]})
		}
	}
	return out, nil
}

// ownLine is one line of this person's own plan, as get_plan gives it.
func (t *tools) ownLine(ctx context.Context, id string) (*planLine, error) {
	m, err := t.monthOf(ctx, t.me.ID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(m.Lines, func(l planLine) bool { return l.ID == id })
	if i < 0 {
		return nil, t.noLine(ctx, id)
	}
	return &m.Lines[i], nil
}

// storedLine is one line of this person's own plan as it is kept.
func (t *tools) storedLine(ctx context.Context, id string) (model.PlanLine, error) {
	plan, err := t.store.Plan(ctx, t.me, t.me.ID)
	if err != nil {
		return model.PlanLine{}, err
	}
	i := slices.IndexFunc(plan.Lines, func(l model.PlanLine) bool { return l.ID == id })
	if i < 0 {
		return model.PlanLine{}, t.noLine(ctx, id)
	}
	return plan.Lines[i], nil
}

// noLine says why id is no line of this person's own plan: one of a plan they may look at is its owner's to change.
func (t *tools) noLine(ctx context.Context, id string) error {
	own, err := t.view.Plan(ctx, t.me, t.me.ID)
	if err != nil {
		return err
	}
	for _, of := range own.Shared {
		theirs, err := t.view.Plan(ctx, t.me, of)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(theirs.Lines, func(l model.PlanMonthLine) bool { return l.ID == id }) {
			return errNotOwner
		}
	}
	return model.ErrNotFound
}

type planIn struct {
	Of int64 `json:"of,omitempty" jsonschema:"the id of someone in shared; leave out for your own plan"`
}

func (t *tools) getPlan(ctx context.Context, in planIn) (any, string, error) {
	of := in.Of
	if of == 0 {
		of = t.me.ID
	}
	m, err := t.monthOf(ctx, of)
	if err != nil {
		return nil, "", err
	}
	return m, planSaid(m), nil
}

// planSaid holds no name of a line: those are what people typed.
func planSaid(m planAnswer) string {
	if len(m.Lines) == 0 {
		return "The plan is empty."
	}
	var said []string
	switch {
	case m.Left == nil:
		said = append(said, "There are no sums: the lines are in more than one currency and none is chosen.")
	case strings.HasPrefix(m.Left.Amount, "-"):
		short := *m.Left
		short.Amount = short.Amount[1:]
		said = append(said, fmt.Sprintf("%s: short %s.", m.Month, short))
	default:
		said = append(said, fmt.Sprintf("%s: %s left over.", m.Month, m.Left))
	}
	if m.Left != nil {
		said = append(said, fmt.Sprintf("In %s, out %s; %s paid, %s still to pay, %s still to arrive.", m.In, m.Out, m.Paid, m.ToPay, m.ToArrive))
	}
	count := func(status, one, more string) {
		n := 0
		for _, l := range m.Lines {
			if l.Status == status {
				n++
			}
		}
		switch {
		case n == 1:
			said = append(said, "1 line "+one+".")
		case n > 1:
			said = append(said, fmt.Sprintf("%d lines %s.", n, more))
		}
	}
	count("late", "is late", "are late")
	count("unknown", "cannot be told", "cannot be told")
	asked := 0
	for _, l := range m.Lines {
		for _, at := range append(slices.Clip(l.LateBefore), l.Times...) {
			if at.Maybe != nil {
				asked++
			}
		}
	}
	if asked > 0 {
		said = append(said, plural(asked, "time")+" may be paid: ask whether maybe is the payment.")
	}
	earlier := 0
	for _, l := range m.Lines {
		if len(l.LateBefore) > 0 {
			earlier++
		}
	}
	switch {
	case earlier == 1:
		said = append(said, "1 line has an earlier time not shown as paid.")
	case earlier > 1:
		said = append(said, fmt.Sprintf("%d lines have an earlier time not shown as paid.", earlier))
	}
	if n := len(m.Untrusted.LeftOut); n > 0 {
		said = append(said, "Left out of the sums for want of an exchange rate: "+plural(n, "line")+".")
	}
	return strings.Join(said, " ")
}

type planRepeats struct {
	Payments []planRepeat `json:"payments"`
}

type planRepeat struct {
	Incoming  bool       `json:"incoming"`
	Amount    money      `json:"amount"`
	Every     string     `json:"every"`
	Weekday   int        `json:"weekday,omitempty"`
	Monthday  int        `json:"monthday,omitempty"`
	Account   string     `json:"account"`
	Own       bool       `json:"own,omitempty"`
	Untrusted repeatText `json:"untrusted"`
}

type repeatText struct {
	// Like is the name of the plan's line that may already be this payment.
	Like    string `json:"like,omitempty"`
	Name    string `json:"name"`
	Account string `json:"account"`
	Words   string `json:"words"`
}

func (t *tools) planRepeating(ctx context.Context, _ struct{}) (any, string, error) {
	found, err := t.view.Repeats(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	out := planRepeats{Payments: []planRepeat{}}
	missing := 0
	for _, r := range found {
		if !r.Own && r.Like == "" {
			missing++
		}
		out.Payments = append(out.Payments, planRepeat{Incoming: r.Incoming, Amount: amount(r.Amount, model.CurrencyOf(r.Currency)),
			Every: string(r.Every), Weekday: r.Weekday, Monthday: r.Monthday, Account: r.Account.ID, Own: r.Own,
			Untrusted: repeatText{Like: shortened(r.Like), Name: shortened(r.Name), Account: shortened(r.Account.Name), Words: r.Words}})
	}
	return out, "Repeating payments not in the plan yet: " + plural(missing, "payment") + ".", nil
}

type lineIn struct {
	Incoming *bool   `json:"incoming,omitempty"`
	Name     *string `json:"name,omitempty" jsonschema:"1 to 60 characters"`
	Amount   *string `json:"amount,omitempty" jsonschema:"major units as a decimal string such as 12.50"`
	Currency *string `json:"currency,omitempty" jsonschema:"a three letter code; only where the account gives none"`
	Varies   *bool   `json:"varies,omitempty" jsonschema:"the amount differs from time to time"`
	Every    *string `json:"every,omitempty" jsonschema:"week, 2weeks, 4weeks, month, 3months, year or once"`
	Weekday  *int    `json:"weekday,omitempty"`
	Monthday *int    `json:"monthday,omitempty"`
	Start    *string `json:"start,omitempty" jsonschema:"YYYY-MM-DD"`
	Section  *string `json:"section,omitempty"`
	Group    *string `json:"group,omitempty"`
	Account  *string `json:"account,omitempty"`
	ByHand   *bool   `json:"by_hand,omitempty"`
	Words    *string `json:"words,omitempty" jsonschema:"from list_repeating_payments_for_plan"`
}

func set[T any](to *T, from *T) {
	if from != nil {
		*to = *from
	}
}

// lineOf puts what was given over l. accounts and own are where the currency of the amount comes from.
func lineOf(l model.PlanLine, in lineIn, accounts []model.SeenAccount, own string) (model.PlanLine, error) {
	was := l
	// The days of one rhythm mean nothing to another.
	if in.Every != nil && model.PlanEvery(*in.Every) != l.Every {
		l.Every, l.Weekday, l.Monthday, l.Start = model.PlanEvery(*in.Every), 0, 0, ""
	}
	set(&l.Incoming, in.Incoming)
	set(&l.Name, in.Name)
	set(&l.Currency, in.Currency)
	set(&l.Varies, in.Varies)
	set(&l.Weekday, in.Weekday)
	set(&l.Monthday, in.Monthday)
	set((*string)(&l.Start), in.Start)
	set(&l.Section, in.Section)
	set(&l.Group, in.Group)
	set(&l.Account, in.Account)
	set(&l.ByHand, in.ByHand)
	l.Words = ""
	set(&l.Words, in.Words)
	// An account that holds several currencies has none to give.
	if i := slices.IndexFunc(accounts, func(a model.SeenAccount) bool { return a.Hash == l.Account }); i >= 0 {
		if c := accounts[i].Currency; c != "" && c != "XXX" {
			l.Currency = c
		}
	} else if l.Account != "" && l.Account == was.Account {
		// The store keeps the currency of an account that can no longer be seen.
		l.Currency = was.Currency
	}
	if l.Currency == "" {
		l.Currency = own
	}
	if in.Amount != nil {
		if l.Currency == "" {
			return l, badInput{"currency", "Give the currency of the amount."}
		}
		c, err := cents("amount", in.Amount, model.CurrencyOf(l.Currency).Decimals)
		if err != nil {
			return l, err
		}
		l.Amount = *c
	} else if was.Currency != "" && l.Currency != was.Currency {
		// The same figure in another currency is another amount.
		return l, badInput{"amount", "Give the amount in the new currency."}
	}
	return l, nil
}

// lineSources gives what lineOf takes the currency of an amount from.
func (t *tools) lineSources(ctx context.Context) ([]model.SeenAccount, string, error) {
	accounts, err := t.store.SeenAccounts(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	m, err := t.view.Plan(ctx, t.me, t.me.ID)
	return accounts, m.Currency.Code, err
}

// planRefused gives a line that cannot be kept as the sentence the page shows.
func planRefused(err error) error {
	switch {
	case errors.Is(err, model.ErrPlanFull):
		return badInput{"lines", "A plan holds at most 200 lines. Remove one to add another."}
	case errors.Is(err, model.ErrBadLine):
		why := strings.TrimPrefix(err.Error(), model.ErrBadLine.Error()+": ")
		return badInput{"", strings.ToUpper(why[:1]) + why[1:] + "."}
	}
	return err
}

type addLinesIn struct {
	Lines []lineIn `json:"lines"`
}

type planAdded struct {
	Lines []planLine `json:"lines"`
}

func (t *tools) addLines(ctx context.Context, in addLinesIn) (any, string, error) {
	if len(in.Lines) == 0 {
		return nil, "", badInput{"lines", "Give at least one line."}
	}
	accounts, own, err := t.lineSources(ctx)
	if err != nil {
		return nil, "", err
	}
	var lines []model.PlanLine
	for _, one := range in.Lines {
		if one.Amount == nil {
			return nil, "", badInput{"amount", "Every line needs an amount."}
		}
		l, err := lineOf(model.PlanLine{}, one, accounts, own)
		if err != nil {
			return nil, "", err
		}
		lines = append(lines, l)
	}
	ids, err := t.store.AddPlanLines(ctx, t.me, lines)
	if err != nil {
		return nil, "", planRefused(err)
	}
	m, err := t.monthOf(ctx, t.me.ID)
	if err != nil {
		return nil, "", err
	}
	out := planAdded{Lines: slices.DeleteFunc(m.Lines, func(l planLine) bool { return !slices.Contains(ids, l.ID) })}
	return out, "Added to your plan: " + plural(len(ids), "line") + ".", nil
}

type changeLineIn struct {
	ID string `json:"id"`
	lineIn
}

type planChanged struct {
	Before *planLine `json:"before"`
	After  *planLine `json:"after"` // null once removed
}

func (t *tools) changeLine(ctx context.Context, in changeLineIn) (any, string, error) {
	was, err := t.storedLine(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	before, err := t.ownLine(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	accounts, own, err := t.lineSources(ctx)
	if err != nil {
		return nil, "", err
	}
	l, err := lineOf(was, in.lineIn, accounts, own)
	if err != nil {
		return nil, "", err
	}
	// Asked before the change, while the payments still fit the line.
	words, found, err := t.view.PlanFound(ctx, t.me, l)
	if err != nil {
		return nil, "", err
	}
	if l.Words == "" {
		l.Words = words
	}
	if err := t.store.ChangePlanLine(ctx, t.me, l, found...); err != nil {
		return nil, "", planRefused(err)
	}
	after, err := t.ownLine(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	return planChanged{before, after}, "The line is changed: see before and after.", nil
}

type lineIDIn struct {
	ID string `json:"id"`
}

func (t *tools) removeLine(ctx context.Context, in lineIDIn) (any, string, error) {
	before, err := t.ownLine(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	if err := t.store.RemovePlanLine(ctx, t.me, in.ID); err != nil {
		return nil, "", err
	}
	return planChanged{Before: before}, "The line is removed from your plan; before holds what it was.", nil
}

type planPayments struct {
	Payments []planPayment `json:"payments"`
}

type planPayment struct {
	ID        string     `json:"id"`
	Day       model.Date `json:"day"`
	Amount    money      `json:"amount"`
	Untrusted struct {
		Name     string `json:"name"`
		TicksOff string `json:"ticksOff,omitempty"` // the other line it ticks off now
	} `json:"untrusted"`
}

type dueIn struct {
	ID  string `json:"id"`
	Due string `json:"due" jsonschema:"a due day of the line, YYYY-MM-DD"`
}

// picks gives the payments that can be picked for one due time of this person's own line.
func (t *tools) picks(ctx context.Context, id, due string) ([]model.PlanPayment, error) {
	bad := badInput{"due", "The line does not fall due on that day: get_plan gives its due days."}
	if _, err := model.ParseDate(due); err != nil {
		return nil, bad
	}
	payments, err := t.view.PlanPayments(ctx, t.me, id, model.Date(due))
	var field *model.FieldError
	if errors.As(err, &field) {
		return nil, bad
	}
	return payments, err
}

func (t *tools) linePayments(ctx context.Context, in dueIn) (any, string, error) {
	l, err := t.storedLine(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	payments, err := t.picks(ctx, in.ID, in.Due)
	if err != nil {
		return nil, "", err
	}
	out := planPayments{Payments: []planPayment{}}
	for _, p := range payments {
		one := planPayment{ID: p.ID, Day: p.Day, Amount: amount(p.Amount, model.CurrencyOf(l.Currency))}
		one.Untrusted.Name, one.Untrusted.TicksOff = shortened(p.Name), shortened(p.TicksOff)
		out.Payments = append(out.Payments, one)
	}
	return out, "Payments that can be picked: " + plural(len(out.Payments), "payment") + ".", nil
}

type tickIn struct {
	dueIn
	Mark    string  `json:"mark" jsonschema:"paid, not_paid or clear"`
	Amount  *string `json:"amount,omitempty" jsonschema:"what was really paid, a decimal string; only with paid"`
	Payment string  `json:"payment,omitempty" jsonschema:"an id from list_plan_line_payments or a maybe; with paid instead of amount, or with not_paid for one that did not pay it"`
}

func (t *tools) tickLine(ctx context.Context, in tickIn) (any, string, error) {
	var paid *bool
	switch in.Mark {
	case "paid", "not_paid":
		yes := in.Mark == "paid"
		paid = &yes
	case "clear":
	default:
		return nil, "", badInput{"mark", "mark is paid, not_paid or clear."}
	}
	switch {
	case in.Payment != "" && paid == nil:
		return nil, "", badInput{"mark", "A payment is given only with paid or not_paid."}
	case in.Payment != "" && in.Amount != nil:
		return nil, "", badInput{"amount", "Give the payment or the amount, not both."}
	}
	l, err := t.storedLine(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	paidAmount, err := cents("amount", in.Amount, model.CurrencyOf(l.Currency).Decimals)
	if err != nil {
		return nil, "", err
	}
	var words, from string
	var day model.Date
	var holder *model.PlanTick
	// What was said of a day the line no longer falls due on can still be taken back.
	if paid != nil {
		payments, err := t.picks(ctx, in.ID, in.Due)
		if err != nil {
			return nil, "", err
		}
		if in.Payment != "" {
			i := slices.IndexFunc(payments, func(p model.PlanPayment) bool { return p.ID == in.Payment })
			if i < 0 {
				return nil, "", model.ErrNotFound
			}
			// With not_paid, the payment is only the one said not to have paid it.
			day = payments[i].Day
			if *paid {
				paidAmount, words, from, holder = &payments[i].Amount, payments[i].Words, payments[i].Account, payments[i].Holder
			}
		}
	}
	before, err := t.ownLine(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	// Said not to be the one the line's words found: the words are wrong. Asked before the tick hides the payment.
	var wrong bool
	if paid != nil && !*paid {
		if wrong, err = t.view.PlanFoundByWords(ctx, t.me, in.ID, model.Date(in.Due)); err != nil {
			return nil, "", err
		}
	}
	// A payment ticks off one time only.
	if holder != nil {
		if err := t.store.TickPlanLine(ctx, t.me, holder.Line, holder.Due, nil, nil, "", ""); err != nil {
			return nil, "", err
		}
	}
	if err := t.store.TickPlanLine(ctx, t.me, in.ID, model.Date(in.Due), paid, paidAmount, from, day); err != nil {
		return nil, "", planRefused(err)
	}
	// A payment with no words would only make the line forget the ones it has.
	if words != "" || wrong {
		if err := t.store.LearnWords(ctx, t.me, in.ID, words, model.Date(in.Due)); err != nil {
			return nil, "", err
		}
	}
	after, err := t.ownLine(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	return planChanged{before, after}, "Noted: see the line before and after.", nil
}
