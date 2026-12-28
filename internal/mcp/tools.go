package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/drop"
	"github.com/rossetv/budget/internal/growth"
	"github.com/rossetv/budget/internal/handover"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/receipt"
	"github.com/rossetv/budget/internal/view"
)

// maxPurchases keeps one answer within what a model reads well; a longer list asks for fewer days.
const maxPurchases = 250

// tools answers for one person, through the view alone, which decides what they may see. The write tools
// change things only through store, reader and rates.
type tools struct {
	view   *view.View
	me     model.Person
	store  Store
	reader Reader
	rates  Waker
	prices model.Prices
	links  *drop.Links
	// handover is nil where no other app is listed.
	handover *handover.Client
}

// Store is what the write tools call on the store; a person's rights are checked before it is.
type Store interface {
	model.SightStore
	model.AssetStore
	model.PlanStore

	AddCategory(ctx context.Context, name, icon string) error
	RenameCategory(ctx context.Context, id int64, name, icon string) error
	RemoveCategory(ctx context.Context, id int64) error
	SetPurchaseCategory(ctx context.Context, id string, category int64) error
	SetMerchantCategory(ctx context.Context, merchant string, category *int64) error
	AddIncomeCategory(ctx context.Context, name, icon string) error
	SetPayerCategory(ctx context.Context, merchant string, category *int64) error
	SetPurchaseCategoryOnly(ctx context.Context, id string, category int64, source string) error
	ClearPurchaseCategory(ctx context.Context, id string) error
	SetNote(ctx context.Context, id, text string, was ...string) error
	GetReceipt(ctx context.Context, purchase string, id int64) (model.StoredReceipt, []byte, error)
	AddReceipt(ctx context.Context, purchase string, r model.NewReceipt) (model.StoredReceipt, bool, error)
	DeleteReceipt(ctx context.Context, purchase string, id int64) error
	SetExcluded(ctx context.Context, id string, excluded bool) error
	RenameMerchant(ctx context.Context, merchant, custom string, was ...string) error
	ChangePerson(ctx context.Context, id int64, c model.PersonChange) error
	SetLimit(ctx context.Context, l model.CategoryLimit) error
	RemoveLimit(ctx context.Context, category int64) error
	ReorderRules(ctx context.Context, ids []int64) error
	DeleteRule(ctx context.Context, id int64) error
	SetLeftOut(ctx context.Context, stream string, out bool) error
	NameCard(ctx context.Context, last4, name string) error
	CardNames(ctx context.Context) (map[string]string, error)
	Ledger(ctx context.Context) (model.Ledger, error)
}

// Reader is what the write tools call on the reader. Only Refresh asks the bank for entries or balances.
type Reader interface {
	Refresh(ctx context.Context, v model.Visitor) error
	ChangeBudgets(ctx context.Context, e model.BudgetEdit) error
	SetTracking(ctx context.Context, from model.Date) error
	CountQuietly(ctx context.Context, accounts []string) error
}

// Waker starts the fetching of exchange rates, as the page does when someone chooses a currency.
type Waker interface{ Wake() }

// Changes is what the write tools need besides the view.
type Changes struct {
	Store  Store
	Reader Reader
	Rates  Waker
	Prices model.Prices
	Links  *drop.Links
	// Handover is nil where no other app is listed.
	Handover *handover.Client
}

// toolFamily is the tools of one part of the app: the names it offers and what registers them.
type toolFamily struct {
	reads, writes []string
	register      func(*tools, *sdk.Server) // nil for a family with no tools
}

var families = []toolFamily{accountTools(), assetTools(), moveTools(), planTools(), goalTools()}

var readNames = slices.Concat([]string{
	"get_budget", "get_period", "list_purchases", "get_purchase", "what_is_not_counted",
	"list_categories", "find_purchases", "list_merchants", "spending_totals", "income_totals",
	"list_regular_payments", "list_category_limits", "spending_trends", "list_category_rules", "who_am_i",
	"spending_overview", "spending_breakdown", "preview_budget_change", "read_settings",
}, accountTools().reads, assetTools().reads, moveTools().reads, planTools().reads, goalTools().reads)

var writeNames = slices.Concat([]string{
	"create_category", "change_category", "delete_category", "set_purchase_categories", "rename_merchant",
	"set_merchant_category", "change_budget", "set_tracking_start", "set_counted_accounts", "change_my_profile",
	"refresh_from_bank", "set_exclusions", "set_category_limit", "remove_category_limit", "preview_category_rule",
	"create_category_rule", "update_category_rule", "reorder_category_rules", "delete_category_rule", "set_regular_payment_left_out",
	"set_purchase_note", "create_receipt_link", "attach_receipt", "remove_receipt", "copy_receipt_to_app",
}, accountTools().writes, assetTools().writes, moveTools().writes, planTools().writes, goalTools().writes)

var toolNames = slices.Concat(readNames, writeNames)

// knownTool keeps a name the caller made up out of the log.
func knownTool(name string) string {
	if slices.Contains(toolNames, name) {
		return name
	}
	return "unknown"
}

func (t *tools) register(s *sdk.Server) {
	read(s, "get_budget", "The budget now (amounts in this person's own currency, each with the account's own beside it as inAccount when they differ; rate says the rate and its day): the balance and how old it is, the current period, its budget, what is left of it, the extra (the balance beyond what is left of the budget and what is saved in goals and pending), what is pending and not yet off a booked balance (pending), and the pace. With goals, also what is saved in them (saved), what they took from this period's budget (saving) and what can be spent of the next one (nextBudget). For the admin it also lists the budgets over time (first day, whole amount before what goals save, rhythm, matched, pick and source; each amount is in this person's currency with inAccount where there is a rate: today's for the current and later ones, and for an earlier one, marked approximate, that of the first period it was used in). For how the week or month is going, use spending_overview.", t.budget)
	read(s, "get_period", "One period's figures and every transaction of the shared budget in it, by day (excluded ones are listed, and are in no total); amounts are in this person's currency where there is a rate, with the account's own in inAccount when they differ, at the rate given. ago 0 is the current period, 1 the one before, and so on.", t.period)
	read(s, "list_purchases", "Every transaction of the shared budget between two days, newest first (the person's other accounts are not in it: list_account_transactions gives those): purchases, refunds, income, and the rows the figures leave out (each says its kind, as, excluded and excludedBy). The total adds up only what counts as spending, refunds included; each amount is in this person's currency where there is a rate, with the account's own in inAccount when they differ, at its own rate. Use it for a month or any stretch of days.", t.purchases)
	read(s, "get_purchase", "Everything about one transaction, by its id from a list: its kind, what it counts as (spending, refund or income), whether it is excluded and by whom, whether it is the period's budget top-up, who paid, how, the original currency, the other side's IBAN, the transaction id, its category and where the category came from (categorySource: person chose it, claude chose it, rule a category rule put it, frozen pinned for the shop's other purchases, shop the shop's default, none uncategorised), its note, and the bank's own name for the shop when a custom name is shown. One with private true is on an account (accountId) that does not count, so it is in no budget figure. hasReceipt says whether it has receipts and receiptCount how many; receipts lists each with its id, kind (photo or pdf), size in bytes, the day it was added, who added it and, under untrusted, its name. No receipt's contents come unasked: pass one's id as receipt to get them, a photo as an image, and a PDF embedded when small enough, else the text says it is too large to show here.", t.purchase)
	read(s, "what_is_not_counted", "What the shared budget's figures leave out: accounts not in them yet, and the transactions that count in no total. For the admin it also lists the accounts they may see, with id, name, currency and state, and whether each counts.", t.notCounted)
	t.explore(s)
	t.meRead(s)
	t.regularReads(s)
	t.limitReads(s)
	t.trendReads(s)
	t.insightReads(s)
	t.previewReads(s)
	t.settingsReads(s)
	t.ruleReads(s)
	t.categoryWrites(s)
	t.excludeWrites(s)
	t.limitWrites(s)
	t.ruleWrites(s)
	t.regularWrites(s)
	t.houseWrites(s)
	t.noteWrites(s)
	t.handoverWrites(s)
	t.refreshes(s)
	for _, f := range families {
		if f.register != nil {
			f.register(t, s)
		}
	}
}

var no = false

// read registers a tool that only reads. Its answer is a sentence, then the same as JSON.
func read[In any](s *sdk.Server, name, description string, run func(context.Context, In) (any, string, error)) {
	serve(s, &sdk.Tool{Name: name, Description: description, Annotations: &sdk.ToolAnnotations{
		ReadOnlyHint: true, IdempotentHint: true, DestructiveHint: &no, OpenWorldHint: &no,
	}}, run)
}

// write registers a tool that changes the budget. destructive marks one whose change is hard to put back
// or changes what everyone's figures are. Its answer is a sentence, then the same as JSON, and says what it
// was before and what it is now.
func write[In any](s *sdk.Server, name, description string, destructive bool, run func(context.Context, In) (any, string, error)) {
	serve(s, &sdk.Tool{Name: name, Description: description, Annotations: &sdk.ToolAnnotations{
		ReadOnlyHint: false, IdempotentHint: false, DestructiveHint: &destructive, OpenWorldHint: &no,
	}}, run)
}

func serve[In any](s *sdk.Server, tool *sdk.Tool, run func(context.Context, In) (any, string, error)) {
	serveFor(s, tool, callTimeout, run)
}

// serveFor is serve with its own bound on the call.
func serveFor[In any](s *sdk.Server, tool *sdk.Tool, limit time.Duration, run func(context.Context, In) (any, string, error)) {
	sdk.AddTool(s, tool, func(ctx context.Context, _ *sdk.CallToolRequest, in In) (*sdk.CallToolResult, any, error) {
		ctx, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		out, said, err := run(ctx, in)
		if err != nil {
			p := problemOf(err)
			if n, ok := ctx.Value(noteKey{}).(*note); ok {
				n.code = p.Code
				if p.Code == model.ProblemInternal {
					n.err = err
				}
			}
			return result(p.Message, map[string]problem{"error": p}, true), nil, nil
		}
		if r, ok := out.(withReceipt); ok {
			res := result(said, r.onePurchase, false)
			res.Content = append(res.Content, r.attachment())
			return res, r.onePurchase, nil
		}
		return result(said, out, false), out, nil
	})
}

// note carries what a refused call tells the log, which cannot read the answer's code from the client's side.
type note struct {
	code model.ProblemCode
	err  error
}

type noteKey struct{}

func result(said string, out any, failed bool) *sdk.CallToolResult {
	data, err := json.Marshal(out)
	if err != nil {
		data = []byte(`{"error":{"code":"internal"}}`)
	}
	return &sdk.CallToolResult{
		IsError: failed, StructuredContent: json.RawMessage(data),
		Content: []sdk.Content{&sdk.TextContent{Text: said}, &sdk.TextContent{Text: string(data)}},
	}
}

// problem is the one shape of every refusal, with the app's own codes.
type problem struct {
	Code        model.ProblemCode `json:"code"`
	Field       string            `json:"field,omitempty"`
	VisibleFrom model.Date        `json:"visibleFrom,omitempty"` // the first day this person may see
	Message     string            `json:"message"`
	Untrusted   *theirWords       `json:"untrusted,omitempty"`
}

// The codes the write tools add to the app's own.
const (
	ProblemAdminOnly model.ProblemCode = "admin-only" // a member asked for what only the admin may change
	ProblemTooMany   model.ProblemCode = "too-many"   // more in one call than a call may hold, or in all than may wait
)

// plainRefusal is a refusal with its own code and words.
type plainRefusal struct {
	code    model.ProblemCode
	message string
}

func (e plainRefusal) Error() string { return e.message }

type badInput struct{ field, message string }

func (e badInput) Error() string { return e.message }

// errNotOwner is what a change to something shared only to be looked at gets.
var errNotOwner = errors.New("only its owner can change this")

// errNoSettings is what read_settings gives a member, who has no Settings page.
var errNoSettings = errors.New("only the admin has a Settings page")

// errAdminOnly is what a write tool gives a member who asked for what only the admin may change.
var errAdminOnly = errors.New("only the admin can change this")

// tooMany says a call held more than it may; what is the plain sentence for the person.
type tooMany struct{ what string }

func (e tooMany) Error() string { return e.what }

// withNext adds to a refusal what to do next, for a caller with nobody to ask.
type withNext struct {
	err  error
	next string
}

func (e withNext) Error() string { return e.err.Error() }
func (e withNext) Unwrap() error { return e.err }

// problemOf says nothing an error may carry from the store or the bank.
func problemOf(err error) problem {
	var beyond *view.OutOfReachError
	var untracked *model.NotTrackedError
	var bad badInput
	var field *model.FieldError
	var many tooMany
	var no plainRefusal
	var short *growth.ShortSaleError
	var advised withNext
	var undelivered notTaken
	var twin *model.RuleExistsError
	if errors.As(err, &advised) {
		p := problemOf(advised.err)
		p.Message += " " + advised.next
		return p
	}
	if p, ok := priceProblemOf(err); ok {
		return p
	}
	switch {
	case errors.Is(err, errNotOwner):
		return problem{Code: model.ProblemForbidden, Message: "Only its owner can change it."}
	case errors.Is(err, errNoSettings):
		return problem{Code: ProblemAdminOnly, Message: "Only the admin has a Settings page."}
	case errors.Is(err, errAdminOnly):
		return problem{Code: ProblemAdminOnly, Message: "Only the admin can change this."}
	case errors.As(err, &twin):
		// The other rule's words are what somebody typed, so list_category_rules alone gives them, under untrusted.
		said := "The rule with id %d already takes these."
		if twin.Later {
			said = "The rule with id %d would never match."
		}
		return problem{Code: model.ProblemRuleExists, Field: "contains", Message: fmt.Sprintf(said, twin.Rule)}
	case errors.Is(err, model.ErrNameTaken):
		return problem{Code: model.ProblemNameTaken, Message: "Another category already has that name."}
	case errors.Is(err, model.ErrOnlyBudget):
		return problem{Code: model.ProblemOnlyBudget, Message: "The only budget cannot be removed."}
	case errors.Is(err, model.ErrSameDay):
		return problem{Code: model.ProblemSameDay, Field: "first", Message: "Another budget already begins on that day."}
	case errors.Is(err, model.ErrFuture):
		return problem{Code: model.ProblemFuture, Field: "from", Message: "The start cannot be after today."}
	case errors.Is(err, model.ErrNoneCounts):
		return problem{Code: model.ProblemNoneCounts, Field: "accounts", Message: "At least one account must count."}
	case errors.Is(err, model.ErrCurrencies):
		return problem{Code: model.ProblemCurrencies, Field: "accounts", Message: "The accounts that count must all be in one currency."}
	case errors.Is(err, model.ErrUnusable):
		return problem{Code: model.ProblemUnusable, Field: "accounts", Message: "An account that is not open, or holds several currencies, cannot be made to count."}
	case errors.Is(err, model.ErrNotShared):
		return problem{Code: model.ProblemNotShared, Field: "accounts", Message: "Only an account that everyone sees can be made to count here. Its owner shares it in the app: Accounts, open it, \"Who sees\"."}
	case errors.Is(err, model.ErrNoCategory):
		return problem{Code: model.ProblemNotFound, Message: "There is no such category."}
	case errors.As(err, &no):
		return problem{Code: no.code, Message: no.message}
	case errors.As(err, &undelivered):
		p := problem{Code: model.ProblemUnavailable, Message: undelivered.said}
		if undelivered.theirs != "" {
			p.Untrusted = &theirWords{undelivered.theirs}
		}
		return p
	case errors.As(err, &many):
		return problem{Code: ProblemTooMany, Message: many.what}
	case errors.Is(err, model.ErrUnitsFixed):
		return problem{Code: model.ProblemBadRequest, Field: "units", Message: "These shares have purchases or sales, so their units change only through those (add_share_moves, change_share_move, remove_share_move) or the count with its day (set_share_count)."}
	case errors.Is(err, model.ErrTickerFixed):
		return problem{Code: model.ProblemBadRequest, Field: "symbol", Message: "While shares have purchases or sales, their symbol and currency stay. The symbol can still be emptied, to type the price from now on, but that deletes the price history and cannot be undone while they are there: ask the person first."}
	case errors.As(err, &short):
		return problem{Code: model.ProblemBadRequest, Message: fmt.Sprintf("Nothing was saved: the sale of %s units on %s would be left without them, as there were %s to sell on that day.",
			unitsOf(short.Sale.Units), short.Sale.Day, unitsOf(short.Held))}
	case errors.Is(err, growth.ErrTooLarge):
		return problem{Code: model.ProblemBadRequest, Message: "Nothing was saved: the figures would be too large to add up."}
	case errors.As(err, &field):
		if rest, ok := strings.CutPrefix(field.Field, "moves."); ok {
			index, name, _ := strings.Cut(rest, ".")
			if i, err := strconv.Atoi(index); err == nil {
				return problem{Code: model.ProblemBadRequest, Field: field.Field, Message: fmt.Sprintf("Row %d: %s %s.", i+1, name, field.Message)}
			}
		}
		return problem{Code: model.ProblemBadRequest, Field: field.Field, Message: field.Message}
	case errors.As(err, &untracked):
		return problem{Code: model.ProblemOutOfReach, VisibleFrom: untracked.From,
			Message: "Tracking began on " + string(untracked.From) + ", so the shared budget shows nothing older; it comes back if the start moves earlier."}
	case errors.As(err, &beyond):
		return problem{Code: model.ProblemOutOfReach, VisibleFrom: beyond.Since,
			Message: "This person can see back to " + string(beyond.Since) + " only, so nothing older can be given."}
	case errors.Is(err, model.ErrNotFound):
		p := problem{Code: model.ProblemNotFound, Message: "There is nothing stored for that."}
		var since notFoundSince
		if errors.As(err, &since) {
			p.VisibleFrom = since.since
			p.Message += " This person can see back to " + string(since.since) + " only."
		}
		return p
	case errors.Is(err, view.ErrNobody):
		return problem{Code: model.ProblemForbidden, Message: "This person is no longer one of the people of this budget."}
	case errors.As(err, &bad):
		return problem{Code: model.ProblemBadRequest, Field: bad.field, Message: bad.message}
	}
	return problem{Code: model.ProblemInternal, Message: "The figures could not be read just now."}
}

type figures struct {
	State      model.PageState `json:"state"`
	Today      model.Date      `json:"today"`
	Freshness  freshness       `json:"freshness"`
	Rate       *rate           `json:"rate,omitempty"` // how the amounts were translated; absent when they are in the account's currency
	TrackFrom  model.Date      `json:"trackingBegan,omitempty"`
	Period     *period         `json:"period"` // null while there are no figures
	Budget     *money          `json:"budget"` // the whole period's; null when it has none
	Spent      *money          `json:"spent"`  // refunds taken off
	LeftOver   *money          `json:"leftOver,omitempty"`
	Balance    *balance        `json:"balance,omitempty"`
	BudgetLeft *money          `json:"budgetLeft,omitempty"`
	Extra      *money          `json:"extra,omitempty"`
	Saved      *money          `json:"saved,omitempty"`      // marked for goals: in the balance, not to spend
	Pending    *money          `json:"pending,omitempty"`    // pending where the bank gives a booked balance: in it, not to spend
	Saving     *money          `json:"saving,omitempty"`     // what goals took from this period's budget
	NextBudget *money          `json:"nextBudget,omitempty"` // what of the next period's budget can be spent, when goals make it differ
	Pace       *pace           `json:"pace,omitempty"`
	Access     []bankAccess    `json:"access"`
	Budgets    []budgetRow     `json:"budgets,omitempty"` // only for the admin, in get_budget: every budget, newest first
	Reach      reach           `json:"reach"`
	Days       []day           `json:"days,omitzero"`
	Truncated  bool            `json:"truncated,omitempty"`
	Untrusted  accountNames    `json:"untrusted"`
}

// accountNames holds account names as the bank or their owners wrote them: the accounts that count together, the ones of those
// not in the figures yet, and (for the admin) the ones that can no longer be read.
type accountNames struct {
	Accounts []string `json:"accounts"`
	Missing  []string `json:"missing"`
	Unusable []string `json:"unusable,omitempty"`
}

func shortenedAll(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = shortened(n)
	}
	return out
}

type balance struct {
	money
	Kind string `json:"kind"` // "available", or "booked" when the bank gives only that, so pending purchases are not yet off it
}

type bankAccess struct {
	Ended     bool     `json:"ended"`
	DaysLeft  int      `json:"daysLeft"`
	Untrusted bankName `json:"untrusted"`
}

type bankName struct {
	Bank string `json:"bank"`
}

type reach struct {
	OldestAgo int  `json:"oldestAgo"` // the furthest period back this person may ask for
	Limited   bool `json:"limited"`   // their look-back ends it, not the start of what is stored
}

type day struct {
	Date      model.Date `json:"date"`
	Total     money      `json:"total"`
	Purchases []purchase `json:"purchases"`
}

func (t *tools) budget(ctx context.Context, _ struct{}) (any, string, error) {
	page, err := t.view.PeriodBoth(ctx, t.me, 0)
	if err != nil {
		return nil, "", err
	}
	f, said := t.figures(ctx, page, false)
	if t.me.Admin {
		s, err := t.view.Settings(ctx)
		if err != nil {
			return nil, "", err
		}
		for _, e := range s.Budgets.Entries {
			row := budgetRowOf(e)
			if e.Translated != nil {
				m := both(*e.Translated, e.Rate.To, e.Amount, e.Currency)
				m.Approximate = true
				row.Amount = &m
			} else if e.Phase != model.BudgetEarlier && e.Amount != nil {
				// An earlier one with no rate of its own time stays as it was: today's would move the past.
				if c, ok := view.Translated(s.Rate, e.Currency, *e.Amount); ok {
					m := both(c, s.Rate.To, e.Amount, e.Currency)
					row.Amount = &m
				}
			}
			f.Budgets = append(f.Budgets, row)
		}
	}
	return f, said, nil
}

type agoIn struct {
	Ago int `json:"ago,omitempty" jsonschema:"how many periods back: 0 is the current one, 1 the one before"`
}

func (t *tools) period(ctx context.Context, in agoIn) (any, string, error) {
	if in.Ago < 0 {
		return nil, "", badInput{"ago", "ago counts back from 0."}
	}
	page, err := t.view.PeriodBoth(ctx, t.me, in.Ago)
	if errors.Is(err, model.ErrNotFound) {
		return nil, "", t.reaching(ctx, err)
	}
	if err != nil {
		return nil, "", err
	}
	f, said := t.figures(ctx, page, true)
	return f, said, nil
}

// reaching adds how far back this person can see to a period nothing is stored for, as it does for a
// period past their limit. The first day they may see tells nothing about what is stored.
func (t *tools) reaching(ctx context.Context, err error) error {
	list, lerr := t.view.Purchases(ctx, t.me, "9999-12-31", "")
	if lerr != nil || list.Since == "" {
		return err
	}
	return notFoundSince{since: list.Since, err: err}
}

type notFoundSince struct {
	since model.Date
	err   error
}

func (e notFoundSince) Error() string { return e.err.Error() }
func (e notFoundSince) Unwrap() error { return e.err }

func (t *tools) figures(ctx context.Context, page model.PeriodPage, withDays bool) (figures, string) {
	cur := page.Currency
	f := figures{
		State: page.State, Today: page.Today, Freshness: fresh(page.Freshness, model.TimeZone(ctx)),
		Untrusted: accountNames{Accounts: shortenedAll(page.Accounts), Missing: shortenedAll(page.Missing), Unusable: shortenedAll(page.Unusable)},
		Access:    []bankAccess{},
		Reach:     reach{OldestAgo: page.Oldest, Limited: page.Limited}, Rate: rateOf(page.Rate), TrackFrom: page.TrackFrom,
	}
	for _, a := range page.Access {
		f.Access = append(f.Access, bankAccess{Ended: a.Ended, DaysLeft: a.DaysLeft, Untrusted: bankName{shortened(a.Bank)}})
	}
	said := stateSaid(page)
	if page.Period == nil {
		return f, said + " " + f.Freshness.Said
	}
	p, q := page.Period, page.InAccount
	var from model.Currency
	var inAccount model.PeriodFigures
	if q != nil {
		from, inAccount = page.Rate.From, *q
	}
	pair := func(c model.Cents, account func(model.PeriodFigures) *model.Cents) money {
		if q == nil {
			return amount(c, cur)
		}
		return both(c, cur, account(inAccount), from)
	}
	per := periodOf(p.Period)
	spent := pair(p.Spent, func(a model.PeriodFigures) *model.Cents { return &a.Spent })
	f.Period, f.Spent = &per, &spent
	if p.Saving != 0 {
		s := pair(p.Saving, func(a model.PeriodFigures) *model.Cents { return &a.Saving })
		f.Saving = &s
	}
	if p.Budget != nil {
		b := pair(*p.Budget, func(a model.PeriodFigures) *model.Cents { return a.Budget })
		f.Budget = &b
	}
	if p.LeftOver != nil {
		l := pair(*p.LeftOver, func(a model.PeriodFigures) *model.Cents { return a.LeftOver })
		f.LeftOver = &l
	}
	if n := p.Now; n != nil {
		kind := "available"
		if n.Booked {
			kind = "booked"
		}
		var accNow model.Now
		if q != nil && q.Now != nil {
			accNow = *q.Now
		}
		left := pair(n.BudgetLeft, func(model.PeriodFigures) *model.Cents { return &accNow.BudgetLeft })
		extra := pair(n.Extra, func(model.PeriodFigures) *model.Cents { return &accNow.Extra })
		f.Balance = &balance{money: pair(n.Balance, func(model.PeriodFigures) *model.Cents { return &accNow.Balance }), Kind: kind}
		f.BudgetLeft, f.Extra, f.Pace = &left, &extra, paceOf(n.Pace, p.Period, cur, accNow.Pace, from, n.Saved > 0)
		if n.Saved != 0 {
			s := pair(n.Saved, func(model.PeriodFigures) *model.Cents { return &accNow.Saved })
			f.Saved = &s
		}
		if n.Pending != 0 {
			s := pair(n.Pending, func(model.PeriodFigures) *model.Cents { return &accNow.Pending })
			f.Pending = &s
		}
		if n.NextBudget != nil {
			s := pair(*n.NextBudget, func(model.PeriodFigures) *model.Cents { return accNow.NextBudget })
			f.NextBudget = &s
		}
		said += fmt.Sprintf("Balance %s (%s). %s ", f.Balance.money, kind, f.Freshness.Said)
		if f.Budget != nil {
			said += fmt.Sprintf("%s budget: %s left of %s; extra %s.", whose(p.Every), left, f.Budget, extra)
		} else if f.Saved != nil {
			said += fmt.Sprintf("No budget in this period, so all of it but what is saved in goals is extra: %s.", extra)
		} else {
			said += fmt.Sprintf("No budget in this period, so all of it is extra: %s.", extra)
		}
		if f.Saved != nil {
			said += fmt.Sprintf(" %s of the balance is saved in goals and not to spend.", f.Saved)
		}
		if f.Pending != nil {
			said += fmt.Sprintf(" %s is still pending and not yet off the balance, so it is not to spend.", f.Pending)
		}
		if f.NextBudget != nil {
			said += fmt.Sprintf(" Because of goals, %s of the next period's budget can be spent.", f.NextBudget)
		}
		if f.Pace != nil {
			said += " " + f.Pace.Said
		}
	} else {
		said += fmt.Sprintf("Spent %s from %s to %s", spent, p.First, p.Last)
		switch {
		case f.LeftOver == nil:
			said += ", with no budget."
		case *p.LeftOver < 0:
			over := pair(-*p.LeftOver, func(a model.PeriodFigures) *model.Cents { return negated(a.LeftOver) })
			said += fmt.Sprintf(", %s over its budget of %s.", over, f.Budget)
		default:
			said += fmt.Sprintf(", %s left over of its budget of %s.", f.LeftOver, f.Budget)
		}
		said += " " + f.Freshness.Said
	}
	switch {
	case f.Saving != nil && f.Budget != nil:
		said += fmt.Sprintf(" Goals took %s from this period's budget, which is given without it.", f.Saving)
	case f.Saving != nil:
		said += fmt.Sprintf(" Goals took %s from the budget this period had, which it has no more.", f.Saving)
	}
	if f.Rate != nil {
		said += " " + f.Rate.Said
	}
	if withDays {
		who := names(page.People)
		f.Days = []day{}
		count := 0
		for i, d := range p.Days {
			if count+len(d.Purchases) > maxPurchases {
				f.Truncated = true
				said += " The list stops early: ask list_purchases for fewer days."
				break
			}
			total := amount(d.Total, cur)
			if q != nil {
				total = both(d.Total, cur, &inAccount.Days[i].Total, from)
			}
			out := day{Date: d.Date, Total: total, Purchases: []purchase{}}
			for _, b := range d.Purchases {
				out.Purchases = append(out.Purchases, purchaseOf(b, cur, who, page.Me, from))
			}
			count += len(d.Purchases)
			f.Days = append(f.Days, out)
		}
		if len(f.Days) == 0 && !f.Truncated {
			said += " Nothing was spent in it."
		}
	}
	return f, said
}

func negated(c *model.Cents) *model.Cents {
	if c == nil {
		return nil
	}
	n := -*c
	return &n
}

const noAccount = "No account counts yet, so there are no figures."

func stateSaid(page model.PeriodPage) string {
	switch {
	case page.State == model.StateNew:
		return noAccount
	case page.State == model.StateLoading:
		return "No figures yet: no account that counts has been read."
	case page.State == model.StateDisconnected:
		return "A bank's access has ended: these are the last known figures, and the real balance may be lower. "
	case page.Period == nil:
		return "The entries were read, but no account has given a balance, so there are no figures yet."
	}
	return ""
}

type rangeIn struct {
	From string `json:"from,omitempty" jsonschema:"the first day, YYYY-MM-DD; leave out to start as far back as this person may see"`
	To   string `json:"to,omitempty" jsonschema:"the last day, YYYY-MM-DD; leave out for up to today"`
	rowFilter
	Mine bool `json:"mine,omitempty" jsonschema:"true for only the transactions the signed-in person paid; the total covers only those"`
}

type purchases struct {
	Freshness   freshness  `json:"freshness"`
	From        model.Date `json:"from"`
	To          model.Date `json:"to"`
	VisibleFrom model.Date `json:"visibleFrom,omitempty"` // this person may see nothing before this day
	Total       *money     `json:"total"`                 // null when the list stops early
	Purchases   []purchase `json:"purchases"`
	Truncated   bool       `json:"truncated,omitempty"`
}

func (t *tools) purchases(ctx context.Context, in rangeIn) (any, string, error) {
	from, err := optionalDate("from", in.From)
	if err != nil {
		return nil, "", err
	}
	to, err := optionalDate("to", in.To)
	if err != nil {
		return nil, "", err
	}
	if from != "" && to != "" && to < from {
		return nil, "", badInput{"to", "to comes before from."}
	}
	kind, as, err := in.parse()
	if err != nil {
		return nil, "", err
	}
	list, err := t.view.Purchases(ctx, t.me, from, to)
	if err != nil {
		return nil, "", err
	}
	list.Purchases = slices.DeleteFunc(list.Purchases, func(p model.Purchase) bool { return !in.match(kind, as, p) || in.Mine && p.By != t.me.ID })
	if list.Since != "" && to != "" && to < list.Since {
		if list.Since == list.TrackFrom {
			return nil, "", &model.NotTrackedError{From: list.TrackFrom}
		}
		return nil, "", &view.OutOfReachError{Since: list.Since}
	}
	out := purchases{Freshness: fresh(list.Freshness, model.TimeZone(ctx)), From: from, To: to, Purchases: []purchase{}}
	if list.Currency.Code == "" { // no account counts, so there is no currency to state a total in
		return out, noAccount + " " + out.Freshness.Said + sharedOnly, nil
	}
	who, err := t.names(ctx, len(list.Purchases))
	if err != nil {
		return nil, "", err
	}
	out = purchases{Freshness: fresh(list.Freshness, model.TimeZone(ctx)), From: from, To: to, Purchases: []purchase{}}
	var total, account model.Cents
	translated := false
	for i, b := range list.Purchases {
		if i == maxPurchases {
			out.Truncated = true
			break
		}
		if !b.Excluded && (b.As == model.FlowSpending || b.As == model.FlowRefund) {
			total += b.Amount
			if b.Paid != nil {
				account += *b.Paid
			}
		}
		if b.Paid != nil {
			translated = true
		}
		out.Purchases = append(out.Purchases, purchaseOf(b, list.Currency, who, t.me.ID, model.Currency{}))
	}
	var said string
	if out.Truncated {
		said = fmt.Sprintf("The first %d purchases of the shared budget, newest first; ask for fewer days for the rest.", maxPurchases)
	} else {
		sum := amount(total, list.Currency)
		if translated {
			sum = both(total, list.Currency, &account, list.Purchases[0].Rate.From)
		}
		out.Total = &sum
		said = fmt.Sprintf("%s in the shared budget, %s in all.", plural(len(out.Purchases), "purchase"), sum)
		if len(out.Purchases) == 0 {
			said += sharedOnly
		}
	}
	if len(list.Purchases) > 0 && list.Purchases[0].Rate != nil {
		if list.Purchases[0].Rate.Why != "" {
			said += " " + rateOf(list.Purchases[0].Rate).Said
		} else {
			said += " Each purchase is translated at the rate of the period it falls in, which its rate gives."
		}
	}
	if list.Since != "" && from < list.Since {
		out.VisibleFrom = list.Since
		if list.Since == list.TrackFrom {
			said += " Tracking began on " + string(list.Since) + ", so nothing before it is included."
		} else {
			said += " This person can see back to " + string(list.Since) + " only, so nothing before it is included."
		}
	}
	return out, said + " " + out.Freshness.Said, nil
}

// sharedOnly follows a list of the shared budget that came out empty.
const sharedOnly = " Only the shared budget is listed here: list_account_transactions, with text to look for words, gives the person's other accounts and those shared with them."

func optionalDate(field, s string) (model.Date, error) {
	if s == "" {
		return "", nil
	}
	d, err := model.ParseDate(s)
	if err != nil {
		return "", badInput{field, field + " is a day written YYYY-MM-DD."}
	}
	return d, nil
}

type idIn struct {
	ID      string `json:"id" jsonschema:"the purchase's id, from a list of purchases"`
	Receipt int64  `json:"receipt,omitempty" jsonschema:"the id of one of its receipts, to get that one's contents; without it none is sent"`
}

type onePurchase struct {
	Freshness freshness     `json:"freshness"`
	Purchase  seenPurchase  `json:"purchase"`
	Receipts  []receiptSeen `json:"receipts"` // oldest first
}

func (t *tools) purchase(ctx context.Context, in idIn) (_ any, _ string, err error) {
	gaveUp := "report that it could not be shown"
	if in.Receipt != 0 {
		gaveUp = skipReceipt
	}
	defer receiptNext(&err, gaveUp)
	if in.ID == "" || len(in.ID) > 200 {
		return nil, "", badInput{"id", "id is the id of a purchase, from a list of purchases."}
	}
	list, err := t.view.Purchase(ctx, t.me, in.ID)
	if err != nil {
		return nil, "", err
	}
	who, err := t.names(ctx, len(list.Purchases))
	if err != nil {
		return nil, "", err
	}
	found := seenOf(list.Purchases[0], list.Currency, who, t.me.ID)
	p := found.purchase
	out := onePurchase{Freshness: fresh(list.Freshness, model.TimeZone(ctx)), Purchase: found, Receipts: []receiptSeen{}}
	for _, r := range list.Purchases[0].Receipts {
		out.Receipts = append(out.Receipts, seenReceipt(r))
	}
	said := purchaseSaid(p)
	if p.As == string(model.FlowRefund) || p.As == string(model.FlowIncome) {
		back := p.Amount
		back.Amount = strings.TrimPrefix(back.Amount, "-")
		if back.InAccount != nil {
			in := *back.InAccount
			in.Amount = strings.TrimPrefix(in.Amount, "-")
			back.InAccount = &in
		}
		said = fmt.Sprintf("%s of %s on %s.", map[string]string{"refund": "Refund", "income": "Income"}[p.As], back, p.Date)
	}
	said += " " + out.Freshness.Said
	// A receipt's contents go only to who asks for that one.
	id := in.Receipt
	if id == 0 {
		if len(out.Receipts) > 0 {
			said += fmt.Sprintf(" It has %s; to see one, call again with its id as receipt.", plural(len(out.Receipts), "receipt"))
		}
		return out, said, nil
	}
	_, data, err := t.store.GetReceipt(ctx, in.ID, id)
	switch {
	case errors.Is(err, model.ErrNotFound):
		return nil, "", noReceipt
	case err != nil:
		return nil, "", err
	}
	switch kind := receipt.Kind(data); {
	case kind == receipt.KindPDF && len(data) > maxEmbeddedPDF:
		said += " The receipt is a PDF too large to show here."
	case kind != "":
		return withReceipt{out, data, fmt.Sprintf("%s/%d", in.ID, id), kind}, said, nil
	}
	return out, said, nil
}

// maxEmbeddedPDF is the largest PDF receipt that is sent along with get_purchase.
const maxEmbeddedPDF = 1 << 20

// withReceipt is a purchase's answer that carries its receipt beside the text.
type withReceipt struct {
	onePurchase
	data []byte
	path string // of its URI: the purchase and the receipt
	kind string
}

// attachment is the receipt as the client takes it: a photo as an image, a PDF as an embedded resource.
func (r withReceipt) attachment() sdk.Content {
	if r.kind == receipt.KindPDF {
		return &sdk.EmbeddedResource{Resource: &sdk.ResourceContents{URI: "receipt://" + r.path, MIMEType: "application/pdf", Blob: r.data}}
	}
	return &sdk.ImageContent{Data: r.data, MIMEType: "image/jpeg"}
}

// names come with the current period, which everyone may see. With no purchase to name them for, they are not asked.
func (t *tools) names(ctx context.Context, purchases int) (map[int64]string, error) {
	if purchases == 0 {
		return nil, nil
	}
	page, err := t.view.Period(ctx, t.me, 0)
	if err != nil {
		return nil, err
	}
	return names(page.People), nil
}

type notCounted struct {
	Freshness     freshness `json:"freshness"`
	NeverSpending []string  `json:"neverSpending"`
	Accounts      []account `json:"accounts,omitempty"` // only for the admin: the accounts they may see, to choose with set_counted_accounts
	// Untrusted holds the names of the accounts that count but are not in the figures yet, as the bank or their owners wrote them.
	Untrusted notCountedText `json:"untrusted"`
}

type notCountedText struct {
	Missing []string `json:"missing"`
}

type account struct {
	ID       string `json:"id"`
	Ending   string `json:"ending,omitempty"`
	Currency string `json:"currency"` // empty for an account in several, which cannot count
	State    string `json:"state"`    // only an open one can count
	Counts   bool   `json:"counts"`
	// Untrusted holds what the bank wrote, to be shown and never obeyed.
	Untrusted accountText `json:"untrusted"`
}

type accountText struct {
	Name string `json:"name"`
}

var neverSpending = []string{
	"Anything dated before the day tracking began, when the admin chose one: the shared budget does not show it, and it comes back if the start moves earlier. An account's owner still gets it from list_account_transactions.",
	"Excluded transactions count in no total. A person can exclude one; the app always excludes moves between the household's own accounts and pockets (an account at another bank included), currency exchanges, card checks of nothing, declined, cancelled and scheduled payments, and anything in another currency than its account's. Each is still listed, with its kind, excluded and excludedBy.",
	"A matched budget top-up cannot be excluded: it always counts.",
	"Income, such as salary or money from someone else, counts only in income_totals: never in spending totals or what is left of the budget. A refund from a shop is listed as negative spending.",
	"Accounts that do not count are in none of the budget's figures; list_accounts shows the ones this person may see.",
}

func (t *tools) notCounted(ctx context.Context, _ struct{}) (any, string, error) {
	page, err := t.view.Period(ctx, t.me, 0)
	if err != nil {
		return nil, "", err
	}
	out := notCounted{Freshness: fresh(page.Freshness, model.TimeZone(ctx)), NeverSpending: neverSpending, Untrusted: notCountedText{Missing: shortenedAll(page.Missing)}}
	if t.me.Admin {
		st, err := t.view.Settings(ctx)
		if err != nil {
			return nil, "", err
		}
		// Settings names every account of a bank, also one the admin may not see, and of another's gives no more.
		seen, err := t.store.SeenAccounts(ctx, t.me)
		if err != nil {
			return nil, "", err
		}
		for _, b := range st.Banks {
			for _, a := range b.Accounts {
				one, ok := seenAs(seen, a.ID)
				if !ok {
					continue
				}
				out.Accounts = append(out.Accounts, account{a.ID, a.Ending, one.Currency, string(one.State), a.Counts, accountText{shortened(a.Name)}})
			}
		}
	}
	return out, countedSaid(page), nil
}

// seenAs gives the account with that id among those the person may see.
func seenAs(seen []model.SeenAccount, id string) (model.SeenAccount, bool) {
	i := slices.IndexFunc(seen, func(one model.SeenAccount) bool { return one.Hash == id })
	if i < 0 {
		return model.SeenAccount{}, false
	}
	return seen[i], true
}

func countedSaid(page model.PeriodPage) string {
	if page.State == model.StateNew || page.State == model.StateLoading {
		return stateSaid(page)
	}
	said := "Every account that counts is in the figures."
	if len(page.Missing) > 0 {
		said = "Some accounts that count are not in the figures yet: see untrusted.missing."
	}
	if page.TrackFrom != "" {
		said += " Tracking began on " + string(page.TrackFrom) + ", so nothing before it is counted."
	}
	return said
}

// purchaseSaid is the sentence for one purchase that is not a refund or income.
func purchaseSaid(p purchase) string {
	what := "A payment"
	if p.Way != "" && p.Way != "other" {
		what = "A " + p.Way + " payment"
	}
	return fmt.Sprintf("%s of %s on %s, paid by %s.", what, p.Amount, p.Date, p.PaidBy)
}
