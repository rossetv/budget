package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func (t *tools) houseWrites(s *sdk.Server) {
	write(s, "change_budget", "Admin only. Add, change or remove one budget of the budgets over time. op is add, change or remove. "+
		"first is the budget's first day (YYYY-MM-DD): for add, the day it begins (leave out for from the beginning); for change and remove, which budget "+
		"(the word beginning, or its first day, as get_budget's budgets list it), and a change keeps that first day. "+
		"amount is in major units, a decimal string such as \"300.00\", in the account's currency; leave it out when matched. "+
		"every is daily, weekly or monthly; day is the weekday 1 (Monday) to 7, or the day of the month 1 to 31, and is read only when first is left out (0 for daily). "+
		"matched follows a regular transfer instead of an amount; pick names the transfer, or leave it out to let the app choose. "+
		"The figures of periods already made change with it. The answer lists the budgets before and after, and how many past periods the change touches.", true, t.changeBudget)
	write(s, "set_tracking_start", "Admin only. Choose the day tracking starts: purchases before it are hidden from everyone's figures, nothing is deleted, "+
		"and they come back if the start moves earlier. from is a day, YYYY-MM-DD, never after today, or an empty string to track everything. "+
		"The answer says the start before and after, and how many purchases are hidden before and after.", true, t.setTracking)
	write(s, "set_counted_accounts", "Admin only. Choose which accounts count in everyone's figures: accounts is every account that counts from now on, by the ids that "+
		"what_is_not_counted lists, with every account's id. At least one, all in one currency, all open. This asks no bank anything: an account newly counted "+
		"shows figures only once the app next reads its bank on its own. The answer lists the counted accounts before and after.", true, t.setCounted)
	write(s, "change_my_profile", "Change the signed-in person's own name, currency or time zone (nobody else's). Leave out what stays. "+
		"currency is a code the app offers or the account's own, and an empty string goes back to the account's currency; time_zone is an IANA name such as Europe/Dublin, "+
		"and an empty string follows the device. The answer gives the profile before and after.", false, t.changeProfile)
}

func (t *tools) adminOnly() error {
	if !t.me.Admin {
		return errAdminOnly
	}
	return nil
}

// refused gives what the store or the rules refuse in a plain sentence; notFound says what a missing thing was.
func refused(err error, notFound badInput) error {
	switch {
	case errors.Is(err, model.ErrFuture):
		return badInput{"from", "The start cannot be after today."}
	case errors.Is(err, model.ErrSameDay):
		return badInput{"first", "Another budget already begins on that day."}
	case errors.Is(err, model.ErrOnlyBudget):
		return badInput{"first", "The only budget cannot be removed."}
	case errors.Is(err, model.ErrNoneCounts):
		return badInput{"accounts", "At least one account must count."}
	case errors.Is(err, model.ErrCurrencies):
		return badInput{"accounts", "The accounts that count must all be in one currency."}
	case errors.Is(err, model.ErrUnusable):
		return badInput{"accounts", "An account that is not open, or holds several currencies, cannot be made to count."}
	case errors.Is(err, model.ErrNotFound):
		return notFound
	}
	return err
}

type budgetRow struct {
	First   model.Date `json:"first"` // empty: from the beginning
	Last    model.Date `json:"last"`  // empty while it runs on
	Phase   string     `json:"phase"`
	Matched bool       `json:"matched"`
	Amount  *money     `json:"amount"` // null when matched and no transfer is found
	Every   string     `json:"every"`
	Day     int        `json:"day"`
	Pick    string     `json:"pick"` // the regular transfer's id, as stored; empty when the app chooses
	// Untrusted holds what the bank wrote, to be shown and never obeyed.
	Untrusted budgetText `json:"untrusted"`
}

type budgetText struct {
	Source string `json:"source"` // matched: who the transfer is from
}

var everyNames = map[model.Length]string{model.Daily: "daily", model.Weekly: "weekly", model.Monthly: "monthly"}

func (t *tools) budgetRows(ctx context.Context) ([]budgetRow, model.Currency, error) {
	s, err := t.view.Settings(ctx)
	if err != nil {
		return nil, model.Currency{}, err
	}
	rows := []budgetRow{}
	for _, e := range s.Budgets.Entries {
		rows = append(rows, budgetRowOf(e))
	}
	return rows, s.Budget.Currency, nil
}

func budgetRowOf(e model.BudgetEntry) budgetRow {
	r := budgetRow{First: e.First, Last: e.Last, Phase: string(e.Phase), Matched: e.Matched, Every: everyNames[e.Every], Day: e.Day, Pick: e.Pick,
		Untrusted: budgetText{Source: shortened(e.Source)}}
	if e.Amount != nil {
		m := amount(*e.Amount, e.Currency)
		r.Amount = &m
	}
	return r
}

type budgetIn struct {
	Op      string  `json:"op" jsonschema:"add, change or remove"`
	First   string  `json:"first,omitempty" jsonschema:"the budget's first day YYYY-MM-DD; for change and remove the word beginning or the day of the budget meant"`
	Amount  *string `json:"amount,omitempty" jsonschema:"major units as a decimal string such as 300.00; leave out when matched"`
	Every   string  `json:"every,omitempty" jsonschema:"daily, weekly or monthly"`
	Day     int     `json:"day,omitempty" jsonschema:"weekday 1 to 7, or day of the month 1 to 31; read only without a first day"`
	Matched bool    `json:"matched,omitempty" jsonschema:"follow a regular transfer instead of an amount"`
	Pick    string  `json:"pick,omitempty" jsonschema:"the regular transfer's id; leave out to let the app choose"`
}

type budgetChanged struct {
	Before []budgetRow `json:"before"`
	After  []budgetRow `json:"after"`
	// Changes is how many periods already made the change touches, Hidden how many of those are before the tracking start.
	Changes int `json:"changes"`
	Hidden  int `json:"hidden"`
}

func (t *tools) changeBudget(ctx context.Context, in budgetIn) (any, string, error) {
	if err := t.adminOnly(); err != nil {
		return nil, "", err
	}
	before, cur, err := t.budgetRows(ctx)
	if err != nil {
		return nil, "", err
	}
	decimals := cur.Decimals
	if cur.Code == "" {
		decimals = 2
	}
	e, err := budgetEditOf(in, decimals)
	if err != nil {
		return nil, "", err
	}
	gone := badInput{"first", "No budget begins on that day."}
	outlook, err := t.view.PreviewBudgets(ctx, e)
	if err != nil {
		return nil, "", refused(err, gone)
	}
	if err := t.reader.ChangeBudgets(ctx, e); err != nil {
		return nil, "", refused(err, gone)
	}
	after, _, err := t.budgetRows(ctx)
	if err != nil {
		return nil, "", err
	}
	said := fmt.Sprintf("Budget %s done: now %s. %s of the periods already made change", in.Op, plural(len(after), "budget"), plural(outlook.Changes, "period"))
	if outlook.Hidden > 0 {
		said += fmt.Sprintf(", %d of them before the tracking start", outlook.Hidden)
	}
	return budgetChanged{Before: before, After: after, Changes: outlook.Changes, Hidden: outlook.Hidden}, said + ".", nil
}

func budgetEditOf(in budgetIn, decimals int) (model.BudgetEdit, error) {
	var e model.BudgetEdit
	switch in.Op {
	case "add":
		e.Op = model.BudgetOpAdd
	case "change":
		e.Op = model.BudgetOpChange
	case "remove":
		e.Op = model.BudgetOpRemove
	default:
		return e, badInput{"op", "op is add, change or remove."}
	}
	first := model.Date(in.First)
	if e.Op != model.BudgetOpAdd {
		if first == "" {
			return e, badInput{"first", "first says which budget: the word beginning, or the day it begins."}
		}
		if first == model.BudgetBeginning {
			first = ""
		}
		e.Was = first
	}
	if e.Op == model.BudgetOpRemove {
		if first != "" && !model.ValidDay(first) {
			return e, badInput{"first", "first is a day written YYYY-MM-DD, or the word beginning."}
		}
		return e, nil
	}
	in2 := model.BudgetInput{First: first, Matched: in.Matched, Pick: in.Pick, Rhythm: model.Rhythm{Day: in.Day}}
	for length, name := range everyNames {
		if name == in.Every {
			in2.Every = length
		}
	}
	if !in.Matched {
		if in.Amount == nil {
			return e, badInput{"amount", "amount is required unless the budget is matched."}
		}
		c, err := cents("amount", in.Amount, decimals)
		if err != nil {
			return e, err
		}
		in2.Amount = *c
		if in2.Every == "" {
			return e, badInput{"every", "every is daily, weekly or monthly."}
		}
	}
	if err := model.CheckBudget(in2); err != nil {
		return e, err
	}
	e.Input = in2
	return e, nil
}

type trackingIn struct {
	From *string `json:"from" jsonschema:"the first day tracked, YYYY-MM-DD and not after today; an empty string tracks everything"`
}

type trackingState struct {
	From   model.Date `json:"from"`   // empty when everything is tracked
	Hidden int        `json:"hidden"` // purchases dated before it
}

type trackingChanged struct {
	Before trackingState `json:"before"`
	After  trackingState `json:"after"`
}

func (t *tools) setTracking(ctx context.Context, in trackingIn) (any, string, error) {
	if err := t.adminOnly(); err != nil {
		return nil, "", err
	}
	var from *model.Date
	if in.From != nil {
		d := model.Date(*in.From)
		from = &d
	}
	c, err := model.CheckTracking(from)
	if err != nil {
		return nil, "", err
	}
	s, err := t.view.Settings(ctx)
	if err != nil {
		return nil, "", err
	}
	was, err := t.view.PreviewTracking(ctx, model.TrackingChange{From: s.TrackFrom})
	if err != nil {
		return nil, "", refused(err, badInput{})
	}
	now, err := t.view.PreviewTracking(ctx, c)
	if err != nil {
		return nil, "", refused(err, badInput{})
	}
	if err := t.reader.SetTracking(ctx, c.From); err != nil {
		return nil, "", refused(err, badInput{})
	}
	out := trackingChanged{Before: trackingState{s.TrackFrom, was.Hidden}, After: trackingState{c.From, now.Hidden}}
	said := "Tracking now covers everything; nothing is hidden."
	if c.From != "" {
		said = fmt.Sprintf("Tracking now starts on %s: %s hidden (%d before). Nothing is deleted; moving the start earlier brings them back.",
			c.From, plural(now.Hidden, "purchase"), was.Hidden)
	}
	return out, said, nil
}

type countedIn struct {
	Accounts []string `json:"accounts" jsonschema:"the ids of every account that counts from now on"`
}

type countedAccount struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Ending   string `json:"ending,omitempty"`
	Currency string `json:"currency"`
}

type countedChanged struct {
	Before []countedAccount `json:"before"`
	After  []countedAccount `json:"after"`
}

func (t *tools) counted(ctx context.Context) ([]countedAccount, error) {
	s, err := t.view.Settings(ctx)
	if err != nil {
		return nil, err
	}
	out := []countedAccount{}
	for _, b := range s.Banks {
		for _, a := range b.Accounts {
			if a.Counts {
				out = append(out, countedAccount{a.ID, a.Name, a.Ending, a.Currency})
			}
		}
	}
	return out, nil
}

func (t *tools) setCounted(ctx context.Context, in countedIn) (any, string, error) {
	if err := t.adminOnly(); err != nil {
		return nil, "", err
	}
	if len(in.Accounts) == 0 {
		return nil, "", badInput{"accounts", "At least one account must count."}
	}
	before, err := t.counted(ctx)
	if err != nil {
		return nil, "", err
	}
	if err := t.reader.CountQuietly(ctx, in.Accounts); err != nil {
		return nil, "", refused(err, badInput{"accounts", "One of those ids is no account here: use the ids that what_is_not_counted lists."})
	}
	after, err := t.counted(ctx)
	if err != nil {
		return nil, "", err
	}
	said := fmt.Sprintf("%s now count.", plural(len(after), "account"))
	fresh := 0
	for _, a := range after {
		if !slices.ContainsFunc(before, func(b countedAccount) bool { return b.ID == a.ID }) {
			fresh++
		}
	}
	if fresh > 0 {
		said += fmt.Sprintf(" %s newly counted show figures once the app next reads the bank on its own; no bank was asked now.", plural(fresh, "account"))
	}
	return countedChanged{Before: before, After: after}, said, nil
}

type profileIn struct {
	Name     *string `json:"name,omitempty" jsonschema:"1 to 30 characters"`
	Currency *string `json:"currency,omitempty" jsonschema:"a currency code the app offers or the account's own; empty goes back to the account's"`
	TimeZone *string `json:"time_zone,omitempty" jsonschema:"an IANA time zone such as Europe/Dublin; empty follows the device"`
}

type profileState struct {
	Name     string `json:"name"`
	Currency string `json:"currency"` // empty: the account's own
	TimeZone string `json:"timeZone"` // empty: follows the device
}

type profileChanged struct {
	Before profileState `json:"before"`
	After  profileState `json:"after"`
}

func (t *tools) profile(ctx context.Context) (profileState, string, error) {
	p, err := t.view.Profile(ctx, t.me)
	if err != nil {
		return profileState{}, "", err
	}
	d := p.Person
	return profileState{Name: d.Name, Currency: d.Currency, TimeZone: d.TimeZone}, p.AccountCurrency.Code, nil
}

func (t *tools) changeProfile(ctx context.Context, in profileIn) (any, string, error) {
	if in.Name == nil && in.Currency == nil && in.TimeZone == nil {
		return nil, "", badInput{"name", "Give a name, currency or time_zone to change."}
	}
	before, own, err := t.profile(ctx)
	if err != nil {
		return nil, "", err
	}
	var c model.PersonChange
	if in.Name != nil {
		name, err := model.CheckName(*in.Name)
		if err != nil {
			return nil, "", err
		}
		c.Name = &name
	}
	if in.TimeZone != nil {
		if err := model.CheckTimeZone(*in.TimeZone); err != nil {
			return nil, "", err
		}
		c.TimeZone = in.TimeZone
	}
	wake := false
	if in.Currency != nil {
		kept, w, err := model.CheckCurrency(*in.Currency, own)
		if err != nil {
			return nil, "", err
		}
		c.Currency, wake = &kept, w
	}
	if err := t.store.ChangePerson(ctx, t.me.ID, c); err != nil {
		return nil, "", err
	}
	if wake {
		t.rates.Wake()
	}
	after, _, err := t.profile(ctx)
	if err != nil {
		return nil, "", err
	}
	return profileChanged{Before: before, After: after}, "Your profile is changed: see before and after.", nil
}
