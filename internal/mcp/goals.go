package mcp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

// maxPicks keeps the purchases offered for a bought goal within what a model reads well.
const maxPicks = 100

func goalTools() toolFamily {
	return toolFamily{
		reads:    []string{"list_goals", "suggest_goal_plan"},
		writes:   []string{"add_goal", "change_goal", "set_goal_saving", "move_goal_money", "mark_goal_bought", "remove_goal"},
		register: (*tools).goalRegister,
	}
}

const (
	goalAmounts = "Amounts are decimal strings in this person's currency, such as \"12.50\"."
	goalWas     = " Give in was what list_goals showed when the person chose, leaving out what it did not show, so that a change someone made meanwhile is not lost."
	goalToken   = " token is a fresh random string for each new request; send the same one when retrying a call whose answer never came, so that nothing is counted twice."
)

func (t *tools) goalRegister(s *sdk.Server) {
	read(s, "list_goals", "The household's goals, things it saves up for, and their figures: price, saved, saving each period, room (the most it can save each period), finish, state (and off, in periods; no-room is one set to save that the next budget has nothing left for), owners, history, and for a goal with no saving a suggested way. Also extra, saved in all, saving in all, next (the first day saving can start), the next period's budget and what can be spent of it, the leftover of the last period when one waits, and the people who can own a goal.", t.listGoals)
	read(s, "suggest_goal_plan", "Ways to save for a thing before adding it: its name and price, and optionally a target date or an amount each period. The answer gives the guessed category, room, extra, buyNow (extra covers the price) and the options: amount each period, number of periods and finish. "+goalAmounts, t.suggestGoal)
	write(s, "add_goal", "Add a goal. Name and price are enough: the person owns it unless owners (ids from list_goals) say otherwise, and the category is guessed from the name. saving saves that much each period, from next in list_goals on; put_in puts that much in at once from extra. "+goalAmounts+goalToken, false, t.addGoal)
	write(s, "change_goal", "Change a goal's name, price, target date, category, note or owners, by its id from list_goals. Give only what changes, and in was what list_goals showed for each of those, so that a change someone made meanwhile is not overwritten. An empty target or note, or category 0, takes it away. "+goalAmounts, false, t.changeGoal)
	write(s, "set_goal_saving", "Start, change, pause or resume what a goal saves each period, from next in list_goals on. amount is per period and \"0\" turns saving off; target, a date, works out the amount that reaches it (empty clears the date); paused true stops it and false resumes it. An amount above room becomes the most possible. Giving an amount resumes a paused goal, and reaching the price pauses one."+goalWas+" "+goalAmounts, false, t.setSaving)
	write(s, "move_goal_money", "Put money into a goal from extra (put-in), return saved money to extra (take-out), or put the last period's leftover into it (leftover, offered by list_goals once). Nothing moves at the bank. "+goalAmounts+goalToken, false, t.moveGoalMoney)
	write(s, "mark_goal_bought", "Mark a goal bought: its saved money is no longer marked, and the purchase it was bought as is left out of the budget. Ask the person first. Called with only id, it changes nothing and lists the purchases that can be picked. Then give purchase, or no_purchase true to mark it bought without one; a purchase can be picked later, by calling again with it on the bought goal, and the one it had then counts again if marking the goal had left it out."+goalWas, true, t.markBought)
	write(s, "remove_goal", "Remove a goal by its id from list_goals: what it holds goes back to extra, and a purchase it was bought as stays left out of the budget. It cannot be undone. Ask the person first, naming the amount."+goalWas, true, t.removeGoal)
}

type goalAnswer struct {
	ID      int64           `json:"id"`
	Price   money           `json:"price"`
	Saved   money           `json:"saved"`
	Saving  money           `json:"saving"` // each period from the day saving can start
	Resume  *money          `json:"resume,omitempty"`
	Room    money           `json:"room"`
	State   model.GoalState `json:"state"`
	Off     int             `json:"off,omitempty"`
	Ready   bool            `json:"ready"` // extra could pay for the rest
	Finish  model.Date      `json:"finish,omitempty"`
	Periods int             `json:"periods,omitempty"`
	Target  model.Date      `json:"target,omitempty"`
	Bought  model.Date      `json:"bought,omitempty"`
	// Purchase is empty for none and for one this person may not see.
	Purchase       string       `json:"purchase,omitempty"`
	PurchaseHidden bool         `json:"purchaseHidden,omitempty"` // it has one this person may not see, so cannot change
	Dormant        bool         `json:"dormant,omitempty"`        // in another currency than the budget: only to be removed
	Category       int64        `json:"categoryId,omitempty"`
	Owners         []planPerson `json:"owners"`
	Suggested      *goalOption  `json:"suggested,omitempty"`
	Nearer         *money       `json:"nearer,omitempty"` // the amount each period that brings a finish over five years off within them
	History        []goalEntry  `json:"history,omitempty"`
	// MoreHistory says older entries are left out.
	MoreHistory bool     `json:"moreHistory,omitempty"`
	Untrusted   goalText `json:"untrusted"`
}

type goalText struct {
	Name     string `json:"name"`
	Note     string `json:"note"`
	Category string `json:"category"`
}

type goalEntry struct {
	Day    model.Date     `json:"day"`
	Kind   model.MoveKind `json:"kind"`
	Amount money          `json:"amount"`
	By     string         `json:"by,omitempty"` // empty for the app itself
}

type goalOption struct {
	Kind    model.GoalPresetKind `json:"kind,omitempty"`
	Amount  money                `json:"amount"`
	Periods int                  `json:"periods"`
	Finish  model.Date           `json:"finish"`
}

func optionOf(o model.GoalOption, cur model.Currency) goalOption {
	return goalOption{Kind: o.Kind, Amount: amount(o.Amount, cur), Periods: o.Periods, Finish: o.Finish}
}

func goalOf(row model.GoalRow, page model.GoalsPage) goalAnswer {
	cur := row.Currency
	out := goalAnswer{ID: row.ID, Price: amount(row.Price, cur), Saved: amount(row.Saved, cur), Saving: amount(row.Saving, cur), Room: amount(row.Room, cur),
		State: row.State, Off: row.Off, Ready: row.Ready, Finish: row.Finish, Periods: row.Periods, Target: row.Target, Bought: row.Bought,
		Purchase: row.Purchase, PurchaseHidden: row.PurchaseHidden, Dormant: row.Dormant, Category: row.Category, Owners: []planPerson{}, Untrusted: goalText{Name: shortened(row.Name), Note: shortened(row.Note)}}
	if row.Resume != 0 {
		m := amount(row.Resume, cur)
		out.Resume = &m
	}
	if row.Nearer != 0 {
		m := amount(row.Nearer, cur)
		out.Nearer = &m
	}
	if row.Suggested != nil {
		o := optionOf(*row.Suggested, cur)
		out.Suggested = &o
	}
	who := names(page.People)
	for _, id := range row.Owners {
		out.Owners = append(out.Owners, planPerson{id, who[id]})
	}
	if i := slices.IndexFunc(page.Categories, func(c model.Category) bool { return c.ID == row.Category }); i >= 0 {
		out.Untrusted.Category = shortened(page.Categories[i].Name)
	}
	return out
}

// goalPage is the page as this person has it, with the goal of this id, which is model.ErrNotFound if there is none.
func (t *tools) goalPage(ctx context.Context, id int64) (model.GoalsPage, model.GoalRow, error) {
	page, err := t.view.Goals(ctx, t.me)
	if err != nil {
		return page, model.GoalRow{}, err
	}
	i := slices.IndexFunc(page.Goals, func(g model.GoalRow) bool { return g.ID == id })
	if i < 0 {
		return page, model.GoalRow{}, model.ErrNotFound
	}
	return page, page.Goals[i], nil
}

type goalsAnswer struct {
	Today      model.Date   `json:"today"`
	Every      model.Length `json:"every"`
	Next       model.Date   `json:"next"`           // the first day saving can start
	Budget     *money       `json:"budget"`         // the next period's whole, of which saving may take all; null without one
	NextBudget *money       `json:"nextBudget"`     // what of it can be spent once goals have taken from it
	Extra      money        `json:"extra"`          // below 0 while the balance is short of what is saved
	Saved      money        `json:"saved"`          // marked for goals
	Saving     money        `json:"saving"`         // each period from Next on
	Room       money        `json:"room"`           // the most a new goal can save each period
	Leftover   *goalLeft    `json:"leftover"`       // the last period's, while it waits to be put into a goal
	Rate       *rate        `json:"rate,omitempty"` // how the amounts were translated
	People     []planPerson `json:"people"`         // who can own a goal
	Goals      []goalAnswer `json:"goals"`
}

type goalLeft struct {
	Amount money      `json:"amount"`
	First  model.Date `json:"first"`
	Last   model.Date `json:"last"`
}

func (t *tools) listGoals(ctx context.Context, _ struct{}) (any, string, error) {
	page, err := t.view.Goals(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	cur := page.Currency
	out := goalsAnswer{Today: page.Today, Every: page.Every, Next: page.First, Budget: moneyOf(page.Budget, cur), NextBudget: moneyOf(page.NextBudget, cur),
		Extra: amount(page.Extra, cur), Saved: amount(page.Saved, cur), Saving: amount(page.Saving, cur), Room: amount(page.Room, cur),
		Rate: rateOf(page.Rate), People: []planPerson{}, Goals: []goalAnswer{}}
	who := names(page.People)
	for _, f := range page.People {
		out.People = append(out.People, planPerson{f.ID, who[f.ID]})
	}
	for _, row := range page.Goals {
		g := goalOf(row, page)
		g.MoreHistory = row.MoreHistory
		for _, e := range row.History {
			g.History = append(g.History, goalEntry{Day: e.Day, Kind: e.Kind, Amount: amount(e.Amount, row.Currency), By: e.Name})
		}
		out.Goals = append(out.Goals, g)
	}
	said := []string{plural(len(out.Goals), "goal") + "."}
	if len(out.Goals) > 0 {
		said = append(said, fmt.Sprintf("Saved %s in all, saving %s each period; extra %s.", out.Saved, out.Saving, out.Extra))
	}
	if page.Extra < 0 {
		said = append(said, "The balance is short of what is saved, so nothing can be put in.")
	}
	if l := page.Leftover; l != nil {
		out.Leftover = &goalLeft{Amount: amount(l.Amount, cur), First: l.First, Last: l.Last}
		said = append(said, fmt.Sprintf("%s was left over from %s to %s and can be put into a goal.", out.Leftover.Amount, l.First, l.Last))
	}
	if out.Rate != nil {
		said = append(said, out.Rate.Said)
	}
	return out, strings.Join(said, " "), nil
}

// personCurrency is the currency amounts are typed in.
func personCurrency(page model.GoalsPage) model.Currency {
	if page.Currency.Code == "" {
		// The view says why nothing can be priced yet; the digits are read as usual until then.
		return model.CurrencyOf("EUR")
	}
	return page.Currency
}

// amountIn reads an amount that may be left out.
func amountIn(field, s string, cur model.Currency) (model.Cents, error) {
	if s == "" {
		return 0, nil
	}
	c, err := cents(field, &s, cur.Decimals)
	if err != nil {
		return 0, err
	}
	return *c, nil
}

type suggestIn struct {
	Name   string `json:"name"`
	Price  string `json:"price"`
	Target string `json:"target,omitempty" jsonschema:"YYYY-MM-DD"`
	Amount string `json:"amount,omitempty" jsonschema:"each period"`
}

type suggestion struct {
	Category int64        `json:"categoryId"` // 0 for no clear guess
	Every    model.Length `json:"every"`
	First    model.Date   `json:"first"`
	Budget   *money       `json:"budget"`
	Room     money        `json:"room"`
	Extra    money        `json:"extra"`
	BuyNow   bool         `json:"buyNow"`
	Options  []goalOption `json:"options"`
}

func (t *tools) suggestGoal(ctx context.Context, in suggestIn) (any, string, error) {
	page, err := t.view.Goals(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	cur := personCurrency(page)
	ask := model.GoalPlanAsk{Name: in.Name, Target: model.Date(in.Target)}
	if ask.Price, err = amountIn("price", in.Price, cur); err != nil {
		return nil, "", err
	}
	if ask.Amount, err = amountIn("amount", in.Amount, cur); err != nil {
		return nil, "", err
	}
	got, err := t.view.SuggestGoalPlan(ctx, t.me, ask)
	if err != nil {
		return nil, "", err
	}
	cur = got.Currency
	out := suggestion{Category: got.Category, Every: got.Every, First: got.First, Budget: moneyOf(got.Budget, cur), Room: amount(got.Room, cur),
		Extra: amount(got.Extra, cur), BuyNow: got.BuyNow, Options: []goalOption{}}
	for _, o := range got.Options {
		out.Options = append(out.Options, optionOf(o, cur))
	}
	said := plural(len(out.Options), "way") + " to save for it."
	if len(out.Options) == 0 {
		said = "There is no room to save each period; money can still be put in from extra."
	}
	if out.BuyNow {
		said += fmt.Sprintf(" Extra (%s) covers the price now.", out.Extra)
	}
	return out, said, nil
}

type goalChanged struct {
	Before *goalAnswer `json:"before"` // null for one added
	After  *goalAnswer `json:"after"`  // null once removed
	Extra  money       `json:"extra"`  // now
}

// changed gives a goal before and after, as the page stands now.
func (t *tools) changed(ctx context.Context, c model.GoalChange) (goalChanged, error) {
	page, err := t.view.Goals(ctx, t.me)
	if err != nil {
		return goalChanged{}, err
	}
	out := goalChanged{Extra: amount(page.Extra, page.Currency)}
	if c.Before != nil {
		g := goalOf(*c.Before, page)
		out.Before = &g
	}
	if c.After != nil {
		g := goalOf(*c.After, page)
		out.After = &g
	}
	return out, nil
}

// goalRefused puts a refusal in plain words, with the figure that is possible. page and row are from before the call.
func goalRefused(err error, page model.GoalsPage, row model.GoalRow, kind model.GoalMoneyKind) error {
	cur := page.Currency
	say := func(code model.ProblemCode, message string) error { return plainRefusal{code, message} }
	switch {
	case errors.Is(err, model.ErrNotEnough):
		extra := max(0, page.Extra)
		need := max(0, row.Price-row.Saved)
		switch kind {
		case model.AskTakeOut:
			return say("not-enough", fmt.Sprintf("That is more than the goal holds: at most %s can be taken out.", amount(row.Saved, cur)))
		case model.AskLeftover:
			var left model.Cents
			if page.Leftover != nil {
				left = page.Leftover.Amount
			}
			return say("not-enough", fmt.Sprintf("That is more than can be put in: at most %s of the leftover.", amount(min(left, need), cur)))
		}
		return say("not-enough", fmt.Sprintf("That is more than can be put in: at most %s (extra holds %s, the goal still needs %s).",
			amount(min(extra, need), cur), amount(extra, cur), amount(need, cur)))
	case errors.Is(err, model.ErrNoRoom):
		return say("no-room", fmt.Sprintf("There is no room to save each period: the other goals take all of the budget, or there is none, so %s each period is possible. Money can still be put in from extra.", amount(0, cur)))
	case errors.Is(err, model.ErrNoLeftover):
		return say("no-leftover", "No leftover waits to be put in.")
	case errors.Is(err, model.ErrBought):
		return say("bought", "That goal is already bought.")
	case errors.Is(err, model.ErrPurchaseTaken):
		return say("purchase-taken", "That purchase belongs to another goal.")
	case errors.Is(err, model.ErrPurchaseHidden):
		return say("purchase-hidden", "That goal has a purchase this person may not see, so they can neither replace it nor take it off.")
	case errors.Is(err, model.ErrOtherCurrency):
		return say("other-currency", "That goal is in another currency than the budget: it can only be removed.")
	case errors.Is(err, model.ErrChanged):
		return say(model.ProblemChanged, "It has changed meanwhile, so nothing was done: list_goals again, and say what is there now.")
	}
	return err
}

// allSaved is added for a goal that saves nothing as it needs nothing more.
const allSaved = " All of its price is saved, so it saves nothing."

type addGoalIn struct {
	Name     string  `json:"name" jsonschema:"1 to 40 characters"`
	Price    string  `json:"price"`
	Target   string  `json:"target,omitempty" jsonschema:"the day it is wanted by, YYYY-MM-DD"`
	Category int64   `json:"category,omitempty" jsonschema:"a spending category's id; leave out to have it guessed"`
	Note     string  `json:"note,omitempty" jsonschema:"at most 200 characters"`
	Owners   []int64 `json:"owners,omitempty" jsonschema:"ids from list_goals; leave out for the person themselves"`
	Saving   string  `json:"saving,omitempty" jsonschema:"each period, from next in list_goals on"`
	PutIn    string  `json:"put_in,omitempty" jsonschema:"put in at once from extra"`
	Token    string  `json:"token"`
}

func (t *tools) addGoal(ctx context.Context, in addGoalIn) (any, string, error) {
	if in.Token == "" {
		return nil, "", badInput{"token", "Give a token."}
	}
	page, err := t.view.Goals(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	cur := personCurrency(page)
	g := model.NewGoal{GoalDetails: model.GoalDetails{Name: in.Name, Target: model.Date(in.Target), Category: in.Category, Note: in.Note, Owners: in.Owners}, Token: in.Token}
	if g.Price, err = amountIn("price", in.Price, cur); err != nil {
		return nil, "", err
	}
	if g.Saving, err = amountIn("saving", in.Saving, cur); err != nil {
		return nil, "", err
	}
	if g.First, err = amountIn("put_in", in.PutIn, cur); err != nil {
		return nil, "", err
	}
	c, err := t.view.AddGoal(ctx, t.me, g)
	if err != nil {
		return nil, "", goalRefused(err, page, model.GoalRow{GoalDetails: model.GoalDetails{Price: g.Price}}, model.AskPutIn)
	}
	out, err := t.changed(ctx, c)
	if err != nil {
		return nil, "", err
	}
	// A token used before finds the goal it made then.
	if c.After == nil || c.After.Name != strings.TrimSpace(in.Name) {
		return out, "Nothing was added: that token has already made a goal. Give a new token for another one.", nil
	}
	said := "The goal is added."
	switch {
	case g.Saving > 0 && c.After.State == model.GoalDone:
		said += allSaved
	case g.Saving > 0 && c.After.Saving < g.Saving && c.After.Saving >= c.After.Room:
		said += fmt.Sprintf(" It saves %s each period, the most possible.", out.After.Saving)
	}
	return out, said, nil
}

// goalFields are the details of a goal that may be left out.
type goalFields struct {
	Name     *string `json:"name,omitempty"`
	Price    *string `json:"price,omitempty"`
	Target   *string `json:"target,omitempty" jsonschema:"YYYY-MM-DD, empty for none"`
	Category *int64  `json:"category,omitempty" jsonschema:"a spending category's id, 0 for none"`
	Note     *string `json:"note,omitempty"`
	Owners   []int64 `json:"owners,omitempty" jsonschema:"ids from list_goals, at least one"`
}

// over puts what is given over d.
func (f goalFields) over(d model.GoalDetails, cur model.Currency) (model.GoalDetails, error) {
	set(&d.Name, f.Name)
	set((*string)(&d.Target), f.Target)
	set(&d.Category, f.Category)
	set(&d.Note, f.Note)
	if f.Owners != nil {
		d.Owners = f.Owners
	}
	if f.Price != nil {
		c, err := cents("price", f.Price, cur.Decimals)
		if err != nil {
			return d, err
		}
		d.Price = *c
	}
	return d, nil
}

// unsaid names a field that f changes and was does not give.
func (f goalFields) unsaid(was goalFields) string {
	for _, one := range []struct {
		name          string
		changes, said bool
	}{
		{"name", f.Name != nil, was.Name != nil},
		{"price", f.Price != nil, was.Price != nil},
		{"target", f.Target != nil, was.Target != nil},
		{"category", f.Category != nil, was.Category != nil},
		{"note", f.Note != nil, was.Note != nil},
		{"owners", f.Owners != nil, was.Owners != nil},
	} {
		if one.changes && !one.said {
			return one.name
		}
	}
	return ""
}

type changeGoalIn struct {
	ID int64 `json:"id"`
	goalFields
	Was goalFields `json:"was" jsonschema:"what list_goals showed for each field that changes; an absent target, note or category there is \"\" or 0"`
}

func (t *tools) changeGoal(ctx context.Context, in changeGoalIn) (any, string, error) {
	page, row, err := t.goalPage(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	if field := in.unsaid(in.Was); field != "" {
		return nil, "", badInput{"was", "Give in was what list_goals showed for " + field + ", so that a change made meanwhile is not lost."}
	}
	cur := row.Currency
	var edit model.GoalEdit
	if edit.GoalDetails, err = in.over(row.GoalDetails, cur); err != nil {
		return nil, "", err
	}
	if edit.Was, err = in.Was.over(row.GoalDetails, cur); err != nil {
		return nil, "", err
	}
	c, err := t.view.ChangeGoal(ctx, t.me, in.ID, edit)
	if err != nil {
		return nil, "", goalRefused(err, page, row, "")
	}
	out, err := t.changed(ctx, c)
	return out, "The goal is changed: see before and after.", err
}

// listedAs gives an amount list_goals showed in the budget's currency, and -1, which nothing is, when it shows
// another now.
func listedAs(field, said string, now, own model.Cents, cur model.Currency) (model.Cents, error) {
	c, err := amountIn(field, said, cur)
	if err != nil {
		return 0, err
	}
	if c != now {
		return -1, nil
	}
	return own, nil
}

// ownSums are a goal's figures in the budget's currency.
func ownSums(row model.GoalRow) model.GoalSums {
	if row.Own != nil {
		return *row.Own
	}
	return model.GoalSums{Saved: row.Saved, Saving: row.Saving, Resume: row.Resume}
}

type savingWas struct {
	Saving string `json:"saving"`
	Resume string `json:"resume,omitempty"`
	Target string `json:"target,omitempty"`
}

func (w *savingWas) of(row model.GoalRow) (*model.GoalSavingWas, error) {
	if w == nil {
		return nil, nil
	}
	own := ownSums(row)
	saving, err := listedAs("was", w.Saving, row.Saving, own.Saving, row.Currency)
	if err != nil {
		return nil, err
	}
	resume, err := listedAs("was", w.Resume, row.Resume, own.Resume, row.Currency)
	return &model.GoalSavingWas{Target: model.Date(w.Target), Saving: saving, Resume: resume}, err
}

type savingIn struct {
	ID     int64      `json:"id"`
	Amount *string    `json:"amount,omitempty" jsonschema:"each period; 0 turns saving off"`
	Target *string    `json:"target,omitempty" jsonschema:"YYYY-MM-DD, empty to clear it"`
	Paused *bool      `json:"paused,omitempty"`
	Was    *savingWas `json:"was,omitempty"`
}

func (t *tools) setSaving(ctx context.Context, in savingIn) (any, string, error) {
	if in.Amount == nil && in.Target == nil && in.Paused == nil {
		return nil, "", badInput{"amount", "Give an amount, a target or paused."}
	}
	page, row, err := t.goalPage(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	set := model.GoalSavingInput{Target: (*model.Date)(in.Target), Paused: in.Paused}
	if set.Amount, err = cents("amount", in.Amount, row.Currency.Decimals); err != nil {
		return nil, "", err
	}
	if set.Was, err = in.Was.of(row); err != nil {
		return nil, "", err
	}
	c, err := t.view.SetGoalSaving(ctx, t.me, in.ID, set)
	if err != nil {
		return nil, "", goalRefused(err, page, row, "")
	}
	out, err := t.changed(ctx, c)
	if err != nil || out.After == nil {
		return out, "Saving is set.", err
	}
	said := fmt.Sprintf("Saving is now %s each period, from %s.", out.After.Saving, page.First)
	switch {
	case c.After.State == model.GoalDone:
		return out, "The goal is set." + allSaved, nil
	case c.After.Resume > 0:
		said = fmt.Sprintf("Saving is paused from %s; resumed, it is %s each period.", page.First, out.After.Resume)
	}
	if now := cmp.Or(c.After.Resume, c.After.Saving); set.Amount != nil && now < *set.Amount && now >= c.After.Room {
		said += " That is the most possible."
	}
	return out, said, nil
}

type moveIn struct {
	ID     int64  `json:"id"`
	Kind   string `json:"kind" jsonschema:"put-in, take-out or leftover"`
	Amount string `json:"amount" jsonschema:"above 0, whichever way it goes"`
	Token  string `json:"token"`
}

func (t *tools) moveGoalMoney(ctx context.Context, in moveIn) (any, string, error) {
	if in.Token == "" {
		return nil, "", badInput{"token", "Give a token."}
	}
	page, row, err := t.goalPage(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	move := model.GoalMoneyInput{Kind: model.GoalMoneyKind(in.Kind), Token: in.Token}
	if move.Amount, err = amountIn("amount", in.Amount, row.Currency); err != nil {
		return nil, "", err
	}
	c, err := t.view.MoveGoalMoney(ctx, t.me, in.ID, move)
	if err != nil {
		return nil, "", goalRefused(err, page, row, move.Kind)
	}
	out, err := t.changed(ctx, c)
	if err != nil || out.Before == nil || out.After == nil {
		return out, "Nothing was moved.", err
	}
	if c.Before.Saved == c.After.Saved {
		return out, fmt.Sprintf("Nothing was moved now: that token was already used. The goal holds %s. Give a new token for another move.", out.After.Saved), nil
	}
	return out, fmt.Sprintf("The goal held %s and holds %s; extra is %s.", out.Before.Saved, out.After.Saved, out.Extra), nil
}

type boughtWas struct {
	State    string `json:"state"`
	Purchase string `json:"purchase,omitempty"`
}

type boughtIn struct {
	ID         int64      `json:"id"`
	Purchase   string     `json:"purchase,omitempty" jsonschema:"the id of the purchase it was bought as, from the list this tool gives when called with only id"`
	NoPurchase bool       `json:"no_purchase,omitempty" jsonschema:"true marks it bought without a purchase, for good or to pick one later"`
	Was        *boughtWas `json:"was,omitempty"`
}

type goalPicks struct {
	Purchases []purchase `json:"purchases"`
	Truncated bool       `json:"truncated,omitempty"` // find_purchases finds older ones, whose ids also do
}

func (t *tools) markBought(ctx context.Context, in boughtIn) (any, string, error) {
	if in.Purchase != "" && in.NoPurchase {
		return nil, "", badInput{"no_purchase", "Give purchase or no_purchase, not both."}
	}
	page, row, err := t.goalPage(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	if in.Purchase == "" && !in.NoPurchase {
		return t.goalPurchases(ctx, page, row)
	}
	mark := model.GoalBoughtInput{Purchase: in.Purchase}
	if in.Was != nil {
		mark.Was = &model.GoalBoughtWas{State: model.GoalState(in.Was.State), Purchase: in.Was.Purchase}
	}
	c, err := t.view.MarkGoalBought(ctx, t.me, in.ID, mark)
	if errors.Is(err, model.ErrNotFound) && in.Purchase != "" {
		return nil, "", plainRefusal{model.ProblemNotFound, "That purchase cannot be picked. Call with only id to list those that can."}
	}
	if err != nil {
		return nil, "", goalRefused(err, page, row, "")
	}
	out, err := t.changed(ctx, c)
	if err != nil || out.Before == nil || out.After == nil {
		return out, "The goal is marked bought.", err
	}
	said := "The goal is marked bought."
	switch {
	case row.State == model.GoalBought:
		said = "The goal was already bought."
	case c.Before.Saved > 0:
		said += fmt.Sprintf(" Its %s is no longer marked as saved.", out.Before.Saved)
	}
	switch {
	case out.After.Purchase == "":
		said += " No purchase is picked."
	case out.After.Purchase != out.Before.Purchase:
		said += " The purchase is left out of the budget."
	}
	return out, said, nil
}

// goalPurchases lists what the goal can be marked bought as, newest first.
func (t *tools) goalPurchases(ctx context.Context, page model.GoalsPage, row model.GoalRow) (any, string, error) {
	list, err := t.view.GoalPurchases(ctx, t.me, row.ID)
	if err != nil {
		return nil, "", goalRefused(err, page, row, "")
	}
	slices.SortStableFunc(list.Purchases, func(a, b model.Purchase) int {
		return cmp.Or(cmp.Compare(b.Date, a.Date), cmp.Compare(b.Time, a.Time))
	})
	out := goalPicks{Purchases: []purchase{}}
	who := names(page.People)
	for i, p := range list.Purchases {
		if i == maxPicks {
			out.Truncated = true
			break
		}
		out.Purchases = append(out.Purchases, purchaseOf(p, list.Currency, who, t.me.ID, model.Currency{}))
	}
	said := "Nothing was changed. Ask the person which purchase it was, then call again with its id as purchase, or with no_purchase true to mark it bought without one. Purchases that can be picked: " +
		plural(len(out.Purchases), "purchase") + "."
	return out, said, nil
}

type removedWas struct {
	Saved string `json:"saved"`
}

type removeGoalIn struct {
	ID  int64       `json:"id"`
	Was *removedWas `json:"was,omitempty"`
}

func (t *tools) removeGoal(ctx context.Context, in removeGoalIn) (any, string, error) {
	page, row, err := t.goalPage(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	var was *model.GoalRemovedWas
	if in.Was != nil {
		saved, err := listedAs("was", in.Was.Saved, row.Saved, ownSums(row).Saved, row.Currency)
		if err != nil {
			return nil, "", err
		}
		was = &model.GoalRemovedWas{Saved: saved}
	}
	c, err := t.view.RemoveGoal(ctx, t.me, in.ID, was)
	if err != nil {
		return nil, "", goalRefused(err, page, row, "")
	}
	out, err := t.changed(ctx, c)
	if err != nil {
		return nil, "", err
	}
	said := "The goal is removed."
	if c.Before != nil && c.Before.Saved > 0 {
		said += fmt.Sprintf(" %s went back to extra.", out.Before.Saved)
	}
	return out, said, nil
}
