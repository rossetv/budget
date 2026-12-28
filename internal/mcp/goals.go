package mcp

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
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
	goalAmounts = "Amounts are decimal strings in this person's currency (the account's where there is no rate), such as \"12.50\"."
	goalWas     = " was is needed: give in it what list_goals showed when the person chose, leaving out what it did not show, so that a change someone made meanwhile is not lost."
	goalToken   = " token is a fresh random string of at least 16 characters for each new request; send the same one only when retrying a call whose answer never came, so that nothing is counted twice. A refused call spends its token: the next one needs a new one."
)

func (t *tools) goalRegister(s *sdk.Server) {
	read(s, "list_goals", "The household's goals, things it saves up for, and their figures: price, saved, saving each period, room (the most it can save each period), finish, state (and off, in periods; no-room is one set to save that the next budget has nothing left for), owners, history, and for a goal with no saving a suggested way. history is each goal's 40 latest entries, a negative amount being money out of the goal; moreHistory says there are older ones, which only the app shows, and visibleFrom is how far back this person can see at all. A dormant goal is in another currency than the budget and counts in no figure. Also extra, saved in all, saving in all, next (the first day saving can start), the next period's budget and what can be spent of it, the leftover of the last period when one waits, and the people who can own a goal.", t.listGoals)
	read(s, "suggest_goal_plan", "Ways to save for a thing before adding it: its name and price, and optionally a target date, not one that has passed, or an amount each period. The answer gives the guessed category, room, extra, buyNow (extra covers the price) and the options: amount each period, number of periods and finish. A date too soon gives the earliest finish. "+goalAmounts, t.suggestGoal)
	write(s, "add_goal", "Add a goal. Name and price are enough: the person owns it unless owners (ids from list_goals) say otherwise, and the category is guessed from the name. saving saves that much each period out of the budget, from next in list_goals on; put_in puts that much in at once from extra. target is only the day it is wanted by, not one that has passed, and starts no saving. "+goalAmounts+goalToken, false, t.addGoal)
	write(s, "change_goal", "Change a goal's name, price, target date, category, note or owners, by its id from list_goals. Give only what changes, and in was what list_goals showed for each of those, so that a change someone made meanwhile is not overwritten. An empty target or note, or category 0, takes it away. Moving the target changes no saving and resumes none; a new target cannot be a day that has passed. A price at or under what is saved ends the saving, and what the goal holds above it goes back to extra: back in the answer. For a price under what is saved, give in was also the saved that list_goals showed, so that the money that goes back is what the person agreed to. "+goalAmounts, false, t.changeGoal)
	write(s, "set_goal_saving", "Start, change, pause or resume what a goal saves each period out of the budget, from next in list_goals on. amount is per period and \"0\" turns saving off; target, a date (empty clears it), given without an amount works out the amount that reaches it, and a date too soon for that takes all of room. A date that has passed is refused. An amount or a target also resumes a paused goal unless paused is true: to move only the date, use change_goal. paused true stops it and false resumes it. An amount above room becomes the most possible, and reaching the price pauses a goal. The answer says what is saved each period, the finish (the earliest there is, when the target cannot be met) and nextBudget, what can be spent of the next period's budget: tell the person."+goalWas+" "+goalAmounts, false, t.setSaving)
	write(s, "move_goal_money", "Put money into a goal from extra (put-in), return saved money to extra (take-out), or put the last period's leftover into it (leftover, offered by list_goals once). Nothing moves at the bank. Reaching the price ends the goal's saving. "+goalAmounts+goalToken, false, t.moveGoalMoney)
	write(s, "mark_goal_bought", "Mark a goal bought: its saved money is no longer marked, its saving ends, and the purchase it was bought as is left out of the budget. Ask the person first. Called with only id, it changes nothing and lists the purchases that can be picked. Then give purchase, or no_purchase true to mark it bought without one; a purchase can be picked later, by calling again with it on the bought goal, and the one it had then counts again if marking the goal had left it out. The marking itself cannot be undone. was is needed: give in it the state and purchase that list_goals showed when the person chose, leaving out a purchase it did not show, so that one someone picked meanwhile is not replaced. Amounts are not compared.", true, t.markBought)
	write(s, "remove_goal", "Remove a goal by its id from list_goals: its saving ends, what it holds goes back to extra (a dormant goal's counts in no figure, so none goes back), and a purchase it was bought as stays left out of the budget. It cannot be undone. Ask the person first, naming the amount."+goalWas, true, t.removeGoal)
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
	Day    model.Date         `json:"day"`
	Kind   model.GoalMoveKind `json:"kind"`
	Amount money              `json:"amount"`
	By     string             `json:"by,omitempty"` // empty for the app itself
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

// goalRate is rateOf for goals, whose amounts have none of the account's own beside them.
func goalRate(line *model.RateLine) *rate {
	out := rateOf(line)
	if out != nil && out.fact != "" {
		out.Said = out.fact + " Goal amounts carry no inAccount."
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
	Budget     *money       `json:"budget"`         // the whole of the period from Next, of which saving may take all; null without one
	NextBudget *money       `json:"nextBudget"`     // what can be spent of the very next period's once goals have taken from it
	Extra      money        `json:"extra"`          // below 0 while the balance is short of what is saved
	Saved      money        `json:"saved"`          // marked for goals
	Saving     money        `json:"saving"`         // each period from Next on
	Room       money        `json:"room"`           // the most a new goal can save each period
	Leftover   *goalLeft    `json:"leftover"`       // the last period's, while it waits to be put into a goal
	Rate       *rate        `json:"rate,omitempty"` // how the amounts were translated
	// VisibleFrom is how far back this person can see; empty without a limit.
	VisibleFrom model.Date   `json:"visibleFrom,omitempty"`
	People      []planPerson `json:"people"` // who can own a goal
	Goals       []goalAnswer `json:"goals"`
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
		Rate: goalRate(page.Rate), People: []planPerson{}, Goals: []goalAnswer{}}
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
		if out.VisibleFrom, err = t.view.GoalsVisibleFrom(ctx, t.me); err != nil {
			return nil, "", err
		}
		if out.VisibleFrom != "" {
			said = append(said, fmt.Sprintf("This person can see back to %s only, so older history is not listed.", out.VisibleFrom))
		}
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
	Rate     *rate        `json:"rate,omitempty"` // how the amounts were translated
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
	out := suggestion{Rate: goalRate(page.Rate), Category: got.Category, Every: got.Every, First: got.First, Budget: moneyOf(got.Budget, cur), Room: amount(got.Room, cur),
		Extra: amount(got.Extra, cur), BuyNow: got.BuyNow, Options: []goalOption{}}
	for _, o := range got.Options {
		out.Options = append(out.Options, optionOf(o, cur))
	}
	said := plural(len(out.Options), "way") + " to save for it."
	if len(out.Options) == 0 {
		said = "There is no room to save each period; money can still be put in from extra."
	}
	// The option without a kind is the one worked out from the date.
	if in.Target != "" && in.Amount == "" && len(out.Options) > 0 && out.Options[0].Kind == "" && string(out.Options[0].Finish) > in.Target {
		said += fmt.Sprintf(" It cannot be reached by %s by saving alone: the earliest finish is %s, saving %s each period.", in.Target, out.Options[0].Finish, out.Options[0].Amount)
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
	Next   model.Date  `json:"next"`   // the first day a saving holds from
	// Budget is the next period's whole and NextBudget what of it can be spent; both null without one.
	Budget     *money `json:"budget"`
	NextBudget *money `json:"nextBudget"`
	Rate       *rate  `json:"rate,omitempty"` // how the amounts were translated
	Back       *money `json:"back,omitempty"` // returned to extra, being more than the goal now costs
}

// changed gives a goal before and after, as the page stands now.
func (t *tools) changed(ctx context.Context, c model.GoalChange) (goalChanged, error) {
	page, err := t.view.Goals(ctx, t.me)
	if err != nil {
		return goalChanged{}, err
	}
	cur := page.Currency
	out := goalChanged{Rate: goalRate(page.Rate), Extra: amount(page.Extra, cur), Next: page.First, Budget: moneyOf(page.NextWhole, cur), NextBudget: moneyOf(page.NextBudget, cur)}
	if c.Before != nil {
		g := goalOf(*c.Before, page)
		out.Before = &g
	}
	if c.After != nil {
		g := goalOf(*c.After, page)
		out.After = &g
	}
	if c.Back != 0 {
		m := amount(c.Back, cur)
		out.Back = &m
	}
	return out, nil
}

// nextSaid says what goals leave of the next period's budget.
func nextSaid(out goalChanged) string {
	if out.NextBudget == nil {
		return " There is no budget for the next period."
	}
	return fmt.Sprintf(" Next period, %s of the budget of %s can be spent.", out.NextBudget, out.Budget)
}

// savingSaid says what a goal saves as it now stands, when it finishes and what is left of the next budget.
// asked is the amount each period that was asked for, 0 for none.
func (t *tools) savingSaid(ctx context.Context, c model.GoalChange, out goalChanged, asked model.Cents) (string, error) {
	now := c.After
	var said string
	switch {
	case now.State == model.GoalDone:
		said = allSaved
		if now.Saved > now.Price {
			said += fmt.Sprintf(" It holds %s, more than its price of %s, and all of it stays saved until taken out.", out.After.Saved, out.After.Price)
		}
	case now.Resume > 0:
		said = fmt.Sprintf(" Saving is paused from %s, so it has no finish date; resumed, it is %s each period.", out.Next, out.After.Resume)
	case now.Saving == 0:
		said = fmt.Sprintf(" It saves nothing each period, from %s.", out.Next)
	case now.Finish == "":
		said = fmt.Sprintf(" Saving is now %s each period, from %s, but the next period takes nothing for it, so it has no finish date.", out.After.Saving, out.Next)
	case now.Finish < now.From:
		said = fmt.Sprintf(" Saving is now %s each period, from %s, but the one from %s still saves what was set before once its transfer comes, finishing %s.", out.After.Saving, now.From, now.Finish, now.Finish)
	default:
		said = fmt.Sprintf(" Saving is now %s each period, from %s, finishing %s.", out.After.Saving, now.From, now.Finish)
	}
	if set := cmp.Or(now.Resume, now.Saving); now.State != model.GoalDone && set < asked && set >= now.Room {
		said += fmt.Sprintf(" %s was asked, cut to the most possible.", amount(asked, now.Currency))
	}
	if now.Target != "" && now.State != model.GoalDone {
		earliest, err := t.view.GoalEarliest(ctx, t.me, now.ID)
		if err != nil {
			return "", err
		}
		if earliest > now.Target {
			said += fmt.Sprintf(" It cannot be reached by %s by saving alone: the earliest finish is %s.", now.Target, earliest)
		}
	}
	return said + nextSaid(out), nil
}

// goalRefused puts a refusal in plain words, with the figure that is possible. page and row are from before the call,
// and kind is empty for one that moves no money.
func goalRefused(err error, page model.GoalsPage, row model.GoalRow, kind model.GoalMoneyKind) error {
	cur := page.Currency
	say := func(code model.ProblemCode, message string) error { return plainRefusal{code, message} }
	switch {
	case errors.Is(err, model.ErrNotEnough):
		extra := max(0, page.Extra)
		need := max(0, row.Price-row.Saved)
		if kind == model.AskTakeOut {
			return say("not-enough", fmt.Sprintf("That is more than the goal holds: at most %s can be taken out.", amount(row.Saved, cur)))
		}
		if page.Extra < 0 {
			return say("not-enough", fmt.Sprintf("Extra is %s: the balance is short of what is saved, so nothing can be put in until it no longer is.", amount(page.Extra, cur)))
		}
		if kind == model.AskLeftover {
			var left model.Cents
			if page.Leftover != nil {
				left = page.Leftover.Amount
			}
			return say("not-enough", fmt.Sprintf("That is more than can be put in: at most %s of the leftover.", amount(min(left, need), cur)))
		}
		return say("not-enough", fmt.Sprintf("That is more than can be put in: at most %s (extra holds %s, the goal still needs %s).",
			amount(min(extra, need), cur), amount(extra, cur), amount(need, cur)))
	case errors.Is(err, model.ErrPriceSaved):
		if kind == "" {
			return say("reached", "All of its price is saved, so it saves nothing and there is no saving to start or resume.")
		}
		return say("reached", "All of its price is saved, so nothing more can be put in.")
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
	case errors.Is(err, model.ErrTokenVoid):
		return say(model.ProblemVoid, "That token is spent: the call it was first sent with was refused, and nothing was done now either. Give a new token.")
	case errors.Is(err, model.ErrChanged):
		return say(model.ProblemChanged, "It has changed meanwhile, so nothing was done: list_goals again, and say what is there now.")
	}
	return err
}

// spent says what a token that is held did when it was first sent.
func spent(o *model.GoalStored) string {
	switch o.Kind {
	case string(model.AskTakeOut):
		return "has already taken " + amount(o.Amount, o.Currency).String() + " out of a goal"
	case string(model.AskPutIn), string(model.AskLeftover):
		return "has already put " + amount(o.Amount, o.Currency).String() + " in a goal"
	}
	return "has already added a goal"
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
	err = named(err, "first", "put_in", true)
	retried := errors.Is(err, model.ErrTokenUsed) || err == nil && c.Replay
	if err != nil && !retried {
		return nil, "", goalRefused(err, page, model.GoalRow{GoalDetails: model.GoalDetails{Price: g.Price}}, model.AskPutIn)
	}
	out, err := t.changed(ctx, c)
	if err != nil {
		return nil, "", err
	}
	if c.After == nil {
		return out, "Nothing was added: that token " + spent(c.Stored) + ", which is no longer there. Give a new token for another one.", nil
	}
	said := "The goal is added."
	if retried {
		said = fmt.Sprintf("This token %s, so nothing was added now: after shows that goal, priced %s with %s saved. Give a new token for another one.", spent(c.Stored), out.After.Price, out.After.Saved)
	}
	if retried || g.Saving > 0 {
		asked := g.Saving
		if retried {
			asked = 0
		}
		saving, err := t.savingSaid(ctx, c, out, asked)
		if err != nil {
			return nil, "", err
		}
		said += saving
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

// unlisted refuses a change that does not say what the person was shown of what it changes.
func unlisted(what string) error {
	return badInput{"was", "Call list_goals first and give in was what it showed for " + what + ", so that a change to that made meanwhile is not lost."}
}

// notAsListed refuses a change whose was differs from the goal, which it also does when it leaves something out.
func notAsListed(what string) error {
	return plainRefusal{model.ProblemChanged, "The goal is not as was says, so nothing was done: list_goals again, and give in was its " + what + ", each one that it shows. If it shows something other than what the person chose by, someone has changed it: say what is there now and ask before calling again."}
}

type changeGoalIn struct {
	ID int64 `json:"id"`
	goalFields
	Was changeWas `json:"was" jsonschema:"what list_goals showed for each field that changes; an absent target, note or category there is \"\" or 0"`
}

type changeWas struct {
	goalFields
	Saved *string `json:"saved,omitempty" jsonschema:"what list_goals showed as saved, for a price under it"`
}

func (t *tools) changeGoal(ctx context.Context, in changeGoalIn) (any, string, error) {
	page, row, err := t.goalPage(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	if field := in.unsaid(in.Was.goalFields); field != "" {
		return nil, "", unlisted(field)
	}
	cur := row.Currency
	var edit model.GoalEdit
	if edit.GoalDetails, err = in.over(row.GoalDetails, cur); err != nil {
		return nil, "", err
	}
	if edit.Was, err = in.Was.over(row.GoalDetails, cur); err != nil {
		return nil, "", err
	}
	if in.Was.Saved != nil {
		saved, err := listedAs("was", *in.Was.Saved, row.Saved, ownSums(row).Saved, row.Currency)
		if err != nil {
			return nil, "", err
		}
		edit.WasSaved = &saved
	}
	c, err := t.view.ChangeGoal(ctx, t.me, in.ID, edit)
	if err != nil {
		return nil, "", goalRefused(err, page, row, "")
	}
	out, err := t.changed(ctx, c)
	if err != nil || out.Before == nil || out.After == nil {
		return out, "The goal is changed: see before and after.", err
	}
	if reflect.DeepEqual(c.Before.GoalDetails, c.After.GoalDetails) {
		return out, "Nothing changed: the goal already is as given.", nil
	}
	said := "The goal is changed: see before and after."
	if out.Back != nil {
		said += fmt.Sprintf(" %s went back to extra.", out.Back)
	}
	if c.Before.Price != c.After.Price || c.Before.Target != c.After.Target {
		saving, err := t.savingSaid(ctx, c, out, 0)
		if err != nil {
			return nil, "", err
		}
		said += saving
	}
	return out, said, nil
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
		return nil, unlisted("saving, resume and target")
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
	Was    *savingWas `json:"was,omitempty" jsonschema:"always needed; a goal that saves nothing shows a saving of 0, and a resume or target it does not show is left out"`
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
	if errors.Is(err, model.ErrChanged) {
		return nil, "", notAsListed("saving, resume and target")
	}
	if err != nil {
		return nil, "", goalRefused(err, page, row, "")
	}
	out, err := t.changed(ctx, c)
	if err != nil || out.After == nil {
		return out, "Saving is set.", err
	}
	var asked model.Cents
	if set.Amount != nil {
		asked = *set.Amount
	}
	said, err := t.savingSaid(ctx, c, out, asked)
	if err != nil {
		return nil, "", err
	}
	if c.After.State == model.GoalDone {
		return out, "The goal is set." + said, nil
	}
	said = strings.TrimSpace(said)
	if c.Before.Resume > 0 && c.After.Saving > 0 {
		said += " It was paused, and this resumed it."
		if in.Target != nil && *in.Target != "" {
			said += " To move a date without resuming, use change_goal."
		}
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
	retried := errors.Is(err, model.ErrTokenUsed) || err == nil && c.Replay
	if err != nil && !retried {
		return nil, "", goalRefused(err, page, row, move.Kind)
	}
	out, err := t.changed(ctx, c)
	if err != nil || out.Before == nil || out.After == nil {
		return out, "Nothing was moved.", err
	}
	if retried {
		return out, fmt.Sprintf("Nothing was moved now: that token %s, which holds %s. Give a new token for another move.", spent(c.Stored), out.After.Saved), nil
	}
	said := fmt.Sprintf("The goal held %s and holds %s; extra is %s.", out.Before.Saved, out.After.Saved, out.Extra)
	if c.Before.Saving > 0 {
		saving, err := t.savingSaid(ctx, c, out, 0)
		if err != nil {
			return nil, "", err
		}
		said += saving
	}
	return out, said, nil
}

type boughtWas struct {
	State    string `json:"state"`
	Purchase string `json:"purchase,omitempty"`
}

type boughtIn struct {
	ID         int64      `json:"id"`
	Purchase   string     `json:"purchase,omitempty" jsonschema:"the id of the purchase it was bought as, from the list this tool gives when called with only id"`
	NoPurchase bool       `json:"no_purchase,omitempty" jsonschema:"true marks it bought without a purchase, for good or to pick one later"`
	Was        *boughtWas `json:"was,omitempty" jsonschema:"needed with purchase or no_purchase; a goal with no purchase yet shows only its state"`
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
	if in.Was == nil {
		return nil, "", unlisted("state and purchase")
	}
	was := &model.GoalBoughtWas{State: model.GoalState(in.Was.State), Purchase: in.Was.Purchase}
	c, err := t.view.MarkGoalBought(ctx, t.me, in.ID, model.GoalBoughtInput{Purchase: in.Purchase, Was: was})
	if errors.Is(err, model.ErrNotFound) && in.Purchase != "" {
		return nil, "", plainRefusal{model.ProblemNotFound, "That purchase cannot be picked. Call with only id to list those that can."}
	}
	if errors.Is(err, model.ErrChanged) {
		return nil, "", notAsListed("state and purchase")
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
	if c.Before.Saving > 0 {
		said += fmt.Sprintf(" It saves nothing more from %s.", out.Next) + nextSaid(out)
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
	said := "Nothing was changed. Ask the person which purchase it was, then call again with its id as purchase, or with no_purchase true to mark it bought without one, and give in was the state and purchase that list_goals shows for the goal, leaving out a purchase it does not show. Purchases that can be picked: " +
		plural(len(out.Purchases), "purchase") + "."
	return out, said, nil
}

type removedWas struct {
	Saved string `json:"saved"`
}

type removeGoalIn struct {
	ID  int64       `json:"id"`
	Was *removedWas `json:"was,omitempty" jsonschema:"always needed; a goal that holds nothing yet shows a saved of 0"`
}

func (t *tools) removeGoal(ctx context.Context, in removeGoalIn) (any, string, error) {
	page, row, err := t.goalPage(ctx, in.ID)
	if err != nil {
		return nil, "", err
	}
	if in.Was == nil {
		return nil, "", unlisted("saved")
	}
	saved, err := listedAs("was", in.Was.Saved, row.Saved, ownSums(row).Saved, row.Currency)
	if err != nil {
		return nil, "", err
	}
	c, err := t.view.RemoveGoal(ctx, t.me, in.ID, model.GoalRemoval{Was: &model.GoalRemovedWas{Saved: saved}})
	if err != nil {
		return nil, "", goalRefused(err, page, row, "")
	}
	out, err := t.changed(ctx, c)
	if err != nil {
		return nil, "", err
	}
	said := "The goal is removed."
	if c.Before == nil {
		return out, said, nil
	}
	switch {
	case c.Before.Saved <= 0:
	case c.Before.Dormant:
		said += fmt.Sprintf(" It was in another currency than the budget, where its %s counted in no figure, so nothing went back to extra.", out.Before.Saved)
	default:
		said += fmt.Sprintf(" %s went back to extra.", out.Before.Saved)
	}
	if c.Before.Saving > 0 {
		said += fmt.Sprintf(" It saves nothing more from %s.", out.Next) + nextSaid(out)
	}
	return out, said, nil
}
