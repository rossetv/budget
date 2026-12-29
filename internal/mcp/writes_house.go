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
		"(the word beginning, or its first day, as get_budget's budgets list it), and a change keeps that first day unless new_first gives another (YYYY-MM-DD, or beginning). "+
		"amount is in major units, a decimal string such as \"300.00\", in the account's currency; leave it out when matched. "+
		"every is daily, weekly or monthly; day is the weekday 1 (Monday) to 7, or the day of the month 1 to 31, and is read only when first is left out (0 for daily): "+
		"with a first day, the budget follows that day's weekday or day of the month and day is ignored. "+
		"On change, anything left out (amount, every, day, matched, pick) keeps the budget's current value; a change that alters nothing is not made. "+
		"matched follows a regular transfer instead of an amount; pick names the transfer, or leave it out to let the app choose. "+
		"The figures of periods already made change with it, so call preview_budget_change first and tell the person what it gives. The answer lists the budgets before and after, and how many past periods the change touches.", true, t.changeBudget)
	write(s, "set_tracking_start", "Admin only. Choose the day tracking starts: purchases before it are hidden from everyone's figures, nothing is deleted, "+
		"and they come back if the start moves earlier. from is a day, YYYY-MM-DD, never after today, or an empty string to track everything. "+
		"Call preview_budget_change first and tell the person what it gives. The answer says the start before and after, and how many purchases are hidden before and after; the same start changes nothing.", true, t.setTracking)
	write(s, "set_counted_accounts", "Admin only. Choose which accounts count in everyone's figures: accounts is every account that counts from now on, by the ids that "+
		"what_is_not_counted lists, with every account's id. At least one, all in one currency, all open. An account can be newly counted only if everyone "+
		"already sees it (otherwise its owner shares it first, in the app: Accounts, open it, \"Who sees\"), and one no longer counted stays seen by everyone, which its owner changes in the same place. This asks no bank anything: "+
		"an account newly counted shows figures only once the app next reads its bank on its own. The answer lists the counted accounts before and after, and says when the budget can no longer follow the regular transfer it followed.", true, t.setCounted)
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

// refused says what a missing thing was; the store's and the rules' other refusals are told by problemOf, with the app's own codes.
func refused(err error, notFound badInput) error {
	if errors.Is(err, model.ErrNotFound) {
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
	entries, cur, err := t.budgetEntries(ctx)
	if err != nil {
		return nil, model.Currency{}, err
	}
	rows := []budgetRow{}
	for _, e := range entries {
		rows = append(rows, budgetRowOf(e))
	}
	return rows, cur, nil
}

func (t *tools) budgetEntries(ctx context.Context) ([]model.BudgetEntry, model.Currency, error) {
	s, err := t.view.Settings(ctx)
	if err != nil {
		return nil, model.Currency{}, err
	}
	return s.Budgets.Entries, s.Budget.Currency, nil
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
	Op       string  `json:"op" jsonschema:"add, change or remove"`
	First    string  `json:"first,omitempty" jsonschema:"the budget's first day YYYY-MM-DD; for change and remove the word beginning or the day of the budget meant"`
	NewFirst string  `json:"new_first,omitempty" jsonschema:"change only: the day the budget begins from now on, YYYY-MM-DD or the word beginning; leave out to keep its first day"`
	Amount   *string `json:"amount,omitempty" jsonschema:"major units as a decimal string such as 300.00; leave out when matched"`
	Every    string  `json:"every,omitempty" jsonschema:"daily, weekly or monthly"`
	Day      int     `json:"day,omitempty" jsonschema:"weekday 1 to 7, or day of the month 1 to 31; read only without a first day, save that a later day of the month is kept where the first day is the last of a shorter month"`
	Matched  bool    `json:"matched,omitempty" jsonschema:"follow a regular transfer instead of an amount"`
	Pick     string  `json:"pick,omitempty" jsonschema:"the regular transfer's id; leave out to let the app choose"`
}

type budgetChanged struct {
	Changed bool        `json:"changed"`
	Before  []budgetRow `json:"before"`
	After   []budgetRow `json:"after"`
	// Changes is how many periods already made the change touches, Hidden how many of those are before the tracking start.
	Changes int `json:"changes"`
	Hidden  int `json:"hidden"`
}

var noBudgetThatDay = badInput{"first", "No budget begins on that day."}

// budgetWould is a change to the budgets, checked and not made: what making it and previewing it share.
type budgetWould struct {
	edit    model.BudgetEdit
	before  []budgetRow
	same    bool // the budget already has those values, so there is no outlook
	outlook model.BudgetOutlook
	// currency is that of the budgets' amounts.
	currency model.Currency
}

func (t *tools) budgetWould(ctx context.Context, in budgetIn) (budgetWould, error) {
	var w budgetWould
	if err := t.adminOnly(); err != nil {
		return w, err
	}
	entries, cur, err := t.budgetEntries(ctx)
	if err != nil {
		return w, err
	}
	w.before, w.currency = []budgetRow{}, cur
	for _, e := range entries {
		w.before = append(w.before, budgetRowOf(e))
	}
	decimals := cur.Decimals
	if cur.Code == "" {
		decimals = 2
	}
	var was *model.BudgetEntry
	if in.Op == "change" {
		for i := range entries {
			if f := model.Date(in.First); entries[i].First == f || (f == model.BudgetBeginning && entries[i].First == "") {
				was = &entries[i]
			}
		}
		if was == nil && in.First != "" {
			return w, noBudgetThatDay
		}
	}
	if w.edit, err = budgetEditOf(in, decimals, was); err != nil {
		return w, err
	}
	if w.same = was != nil && sameBudget(*was, w.edit.Input); w.same {
		return w, nil
	}
	w.outlook, err = t.view.PreviewBudgets(ctx, w.edit)
	return w, refused(err, noBudgetThatDay)
}

func (t *tools) changeBudget(ctx context.Context, in budgetIn) (any, string, error) {
	w, err := t.budgetWould(ctx, in)
	if err != nil {
		return nil, "", err
	}
	before, outlook := w.before, w.outlook
	if w.same {
		return budgetChanged{Before: before, After: before}, "Nothing changed: that budget already has those values.", nil
	}
	if err := t.reader.ChangeBudgets(ctx, w.edit); err != nil {
		return nil, "", refused(err, noBudgetThatDay)
	}
	after, _, err := t.budgetRows(ctx)
	if err != nil {
		return nil, "", err
	}
	there := "There are now"
	if len(after) == 1 {
		there = "There is now"
	}
	said := fmt.Sprintf("Budget %s. %s %s. Periods already made that change: %d", map[string]string{"add": "added", "change": "changed", "remove": "removed"}[in.Op],
		there, plural(len(after), "budget"), outlook.Changes)
	if outlook.Hidden > 0 {
		said += fmt.Sprintf(", %d of them before the tracking start", outlook.Hidden)
	}
	said += "."
	kept := func(r budgetRow) bool { return r.First == w.edit.Input.First && r.Day == in.Day }
	if in.Day != 0 && w.edit.Input.First != "" && in.Op != "remove" && !slices.ContainsFunc(after, kept) {
		said += " The day follows the first day, not day."
	}
	return budgetChanged{Changed: true, Before: before, After: after, Changes: outlook.Changes, Hidden: outlook.Hidden}, said, nil
}

// sameBudget says whether an entry already has what a change would give it. The day is only part of a budget that has no first day.
func sameBudget(was model.BudgetEntry, in model.BudgetInput) bool {
	if was.First != in.First || was.Matched != in.Matched || (in.Matched && was.Pick != in.Pick) {
		return false
	}
	if in.Matched {
		return true
	}
	return was.Amount != nil && *was.Amount == in.Amount && was.Every == in.Every && (in.First != "" || was.Day == in.Day)
}

// budgetEditOf reads the input; for a change, was is the budget meant and what is left out keeps its values.
func budgetEditOf(in budgetIn, decimals int, was *model.BudgetEntry) (model.BudgetEdit, error) {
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
	var every model.Length
	for length, name := range everyNames {
		if name == in.Every {
			every = length
		}
	}
	if in.Every != "" && everyNames[every] != in.Every {
		return e, badInput{"every", "every is daily, weekly or monthly."}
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
	if e.Op == model.BudgetOpChange && in.NewFirst != "" {
		first = model.Date(in.NewFirst)
		if first == model.BudgetBeginning {
			first = ""
		}
	}
	in2 := model.BudgetInput{First: first, Matched: in.Matched, Pick: in.Pick, Rhythm: model.Rhythm{Every: every, Day: in.Day}}
	if was != nil {
		keepBudget(&in2, in, *was)
	}
	if !in2.Matched {
		if in.Amount == nil && in2.Amount == 0 {
			return e, badInput{"amount", "amount is required unless the budget is matched."}
		}
		if in.Amount != nil {
			c, err := cents("amount", in.Amount, decimals)
			if err != nil {
				return e, err
			}
			in2.Amount = *c
		}
		if in2.Every == "" {
			return e, badInput{"every", "every is daily, weekly or monthly."}
		}
	}
	if err := model.CheckBudget(in2); err != nil {
		return e, named(err, "first", "new_first", in.NewFirst != "")
	}
	e.Input = in2
	return e, nil
}

// keepBudget fills what a change leaves out from the budget it changes. Giving an amount, or matched, picks the kind;
// with neither the budget stays as it is.
func keepBudget(in2 *model.BudgetInput, in budgetIn, was model.BudgetEntry) {
	switch {
	case in.Matched:
	case in.Amount != nil:
	default:
		in2.Matched = was.Matched
		if !was.Matched && was.Amount != nil {
			in2.Amount = *was.Amount
		}
	}
	if in2.Matched && in.Pick == "" && was.Matched {
		in2.Pick = was.Pick
	}
	if in2.Every == "" {
		in2.Every = was.Every
	}
	if in.Day == 0 && in2.Every == was.Every {
		in2.Day = was.Day
	}
}

// named gives a refusal's field the name the input has, where the model checked it under another.
func named(err error, from, to string, when bool) error {
	var f *model.FieldError
	if when && errors.As(err, &f) && f.Field == from {
		return badInput{to, f.Message}
	}
	return err
}

type trackingIn struct {
	From *string `json:"from" jsonschema:"the first day tracked, YYYY-MM-DD and not after today; an empty string tracks everything"`
}

type trackingState struct {
	From   model.Date `json:"from"`   // empty when everything is tracked
	Hidden int        `json:"hidden"` // counted purchases and refunds dated before it
}

type trackingChanged struct {
	Changed bool          `json:"changed"`
	Before  trackingState `json:"before"`
	After   trackingState `json:"after"`
}

// trackingWould is a change to the tracking start, checked and not made.
func (t *tools) trackingWould(ctx context.Context, start *string) (trackingChanged, error) {
	var out trackingChanged
	if err := t.adminOnly(); err != nil {
		return out, err
	}
	var from *model.Date
	if start != nil {
		d := model.Date(*start)
		from = &d
	}
	c, err := model.CheckTracking(from)
	if err != nil {
		return out, err
	}
	s, err := t.view.Settings(ctx)
	if err != nil {
		return out, err
	}
	was, err := t.view.PreviewTracking(ctx, model.TrackingChange{From: s.TrackFrom})
	if err != nil {
		return out, refused(err, badInput{})
	}
	now, err := t.view.PreviewTracking(ctx, c)
	if err != nil {
		return out, refused(err, badInput{})
	}
	return trackingChanged{Changed: c.From != s.TrackFrom, Before: trackingState{s.TrackFrom, was.Hidden}, After: trackingState{c.From, now.Hidden}}, nil
}

func (t *tools) setTracking(ctx context.Context, in trackingIn) (any, string, error) {
	out, err := t.trackingWould(ctx, in.From)
	if err != nil {
		return nil, "", err
	}
	if !out.Changed {
		return out, "Nothing changed: tracking already starts that way.", nil
	}
	if err := t.reader.SetTracking(ctx, out.After.From); err != nil {
		return nil, "", refused(err, badInput{})
	}
	said := "Tracking now covers everything; nothing is hidden."
	if out.After.From != "" {
		said = fmt.Sprintf("Tracking now starts on %s: %s hidden (was %d). Nothing is deleted; moving the start earlier brings them back.",
			out.After.From, plural(out.After.Hidden, "purchase"), out.Before.Hidden)
	}
	return out, said, nil
}

type countedIn struct {
	Accounts []string `json:"accounts" jsonschema:"the ids of every account that counts from now on"`
}

type countedAccount struct {
	ID        string      `json:"id"`
	Ending    string      `json:"ending,omitempty"`
	Currency  string      `json:"currency"`
	Untrusted accountText `json:"untrusted"`
}

type countedChanged struct {
	Changed bool             `json:"changed"`
	Before  []countedAccount `json:"before"`
	After   []countedAccount `json:"after"`
}

func (t *tools) counted(ctx context.Context) ([]countedAccount, error) {
	s, err := t.view.Settings(ctx)
	if err != nil {
		return nil, err
	}
	// Settings gives no currency for another's account.
	seen, err := t.store.SeenAccounts(ctx, t.me)
	if err != nil {
		return nil, err
	}
	out := []countedAccount{}
	for _, b := range s.Banks {
		for _, a := range b.Accounts {
			if a.Counts {
				currency := a.Currency
				if one, ok := seenAs(seen, a.ID); ok {
					currency = one.Currency
				}
				out = append(out, countedAccount{a.ID, a.Ending, currency, accountText{shortened(a.Name)}})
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
	if sameIDs(before, in.Accounts) {
		return countedChanged{Before: before, After: before}, "Nothing changed: those accounts already count.", nil
	}
	loses, err := t.view.LosesTransfer(ctx, in.Accounts)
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
	said := fmt.Sprintf("Now counting %s.", plural(len(after), "account"))
	if loses {
		said += " The budget followed a regular transfer and no longer can with these accounts: it follows another one now, or none. Tell the person, and check the budget with them."
	}
	fresh := 0
	for _, a := range after {
		if !slices.ContainsFunc(before, func(b countedAccount) bool { return b.ID == a.ID }) {
			fresh++
		}
	}
	if fresh > 0 {
		said += " A newly counted account shows figures only once the app next reads its bank on its own; no bank was asked now."
	}
	if slices.ContainsFunc(before, func(b countedAccount) bool {
		return !slices.ContainsFunc(after, func(a countedAccount) bool { return a.ID == b.ID })
	}) {
		said += " The people who saw an account that no longer counts still see it: its owner changes that in the app, under Accounts, by opening it and choosing \"Who sees\"."
	}
	return countedChanged{Changed: true, Before: before, After: after}, said, nil
}

// sameIDs says whether the ids asked for are exactly the accounts that count already.
func sameIDs(counted []countedAccount, ids []string) bool {
	want := slices.Clone(ids)
	slices.Sort(want)
	want = slices.Compact(want)
	have := []string{}
	for _, a := range counted {
		have = append(have, a.ID)
	}
	slices.Sort(have)
	return slices.Equal(have, want)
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
	Changed bool         `json:"changed"`
	Before  profileState `json:"before"`
	After   profileState `json:"after"`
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
			return nil, "", named(err, "timeZone", "time_zone", true)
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
	if after == before {
		return profileChanged{Before: before, After: after}, "Nothing changed: your profile already has those values.", nil
	}
	return profileChanged{Changed: true, Before: before, After: after}, "Your profile is changed: see before and after.", nil
}
