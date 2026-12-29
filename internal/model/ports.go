package model

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

// CardTakenError refuses a card that another member holds. Its text names neither, as errors may be logged.
type CardTakenError struct{ Holder, Last4 string }

func (e *CardTakenError) Error() string { return "another member holds this card" }

var (
	ErrNotFound      = errors.New("not found")
	ErrTickerFixed   = errors.New("the ticker and the currency stay while there are purchases or sales")
	ErrUnitsFixed    = errors.New("the units cannot be typed while there are purchases or sales")
	ErrClaimed       = errors.New("the site already has an admin")
	ErrAdminFixed    = errors.New("the admin cannot be removed or given another address here")
	ErrNotShown      = errors.New("what counts has changed since the read began")
	ErrEmailTaken    = errors.New("another person has this address")
	ErrOutOfReach    = errors.New("older than this person may see")
	ErrRefused       = errors.New("the bank refused: too many reads")
	ErrAccessEnded   = errors.New("the bank's access has ended")
	ErrUnavailable   = errors.New("the bank cannot be reached")
	ErrBankFailed    = errors.New("the bank itself failed") // always wrapped together with ErrUnavailable
	ErrUnreadable    = errors.New("the bank does not let this account be read")
	ErrNotApproved   = errors.New("the approval was cancelled")
	ErrUnknownReturn = errors.New("this is not the answer to an approval just started")
	ErrNoAccount     = errors.New("no account was approved")
	ErrNoneCounts    = errors.New("at least one account must count")
	ErrCurrencies    = errors.New("the accounts that count must share one currency")
	ErrUnusable      = errors.New("an account that is not open, or holds several currencies, cannot be made to count")
	ErrFuture        = errors.New("the tracking start is after today")
	ErrSameDay       = errors.New("another budget begins on that day")
	ErrOnlyBudget    = errors.New("the only budget cannot be removed")
	ErrNoRate        = errors.New("no rate is known for these currencies")
	ErrNameTaken     = errors.New("another category has that name")
	ErrNoCategory    = errors.New("no such category")
	ErrNotBuilt      = errors.New("not built yet")
	ErrWrongList     = errors.New("a category of the other list: spending and refunds take a spending category, money in an income one")
)

// NotTrackedError is an ErrOutOfReach for a day before the tracking start, which From is.
type NotTrackedError struct{ From Date }

func (e *NotTrackedError) Error() string { return "before tracking started on " + string(e.From) }
func (e *NotTrackedError) Unwrap() error { return ErrOutOfReach }

// RefusedError is an ErrRefused that can carry the time the bank gave for the next try.
// RetryAt is zero when it gave none.
type RefusedError struct{ RetryAt time.Time }

func (e *RefusedError) Error() string { return ErrRefused.Error() }
func (e *RefusedError) Unwrap() error { return ErrRefused }

// MoveStore keeps the purchases and sales of shares, and the typed count beside them.
type MoveStore interface {
	// EditLedger lets edit change the ledger of the person's own shares and saves the difference, all of it or
	// none, and nothing when dry. A move without an ID is new and is given one, in a dry run too. An ID that is not
	// of this holding, and a holding that is not the person's own shares, are ErrNotFound.
	EditLedger(ctx context.Context, person Person, asset string, dry bool, edit func(*ShareLedger) error) error
	// Ledgers gives, by asset id, the ledger of every holding of shares the person may see. That of somebody
	// else's holding is only for working out the units held.
	Ledgers(ctx context.Context, person Person) (map[string]ShareLedger, error)
}

// CloseStore reads the closing prices kept for a holding, for its owner and those it is shared with; ErrNotFound
// for anybody else.
type CloseStore interface {
	// Closes gives them oldest first.
	Closes(ctx context.Context, person Person, asset string) ([]Close, error)
	// HasHistory says whether the weekly and the monthly closes were both saved.
	HasHistory(ctx context.Context, person Person, asset string) (bool, error)
}

// Store is the app's own copy of everything. Each method is one transaction. A function given to it runs
// inside that transaction, so it must not call the store.
type Store interface {
	SightStore
	AssetStore
	MoveStore
	CloseStore
	PriceStore
	PlanStore

	Installation(ctx context.Context) (Installation, error)
	UpdateInstallation(ctx context.Context, change func(*Installation)) error

	// People gives the admin first, then the others in the order they were added.
	People(ctx context.Context) ([]Person, error)
	PersonByEmail(ctx context.Context, email string) (Person, error)
	// Claim makes the admin, who may look back at everything. ErrClaimed when there is one.
	Claim(ctx context.Context, email string) (Person, error)
	AddPerson(ctx context.Context, p NewPerson) (Person, error)
	// ChangePerson applies all of the change or none of it. ErrAdminFixed for a different address for the
	// admin: the admin command changes that through a method of the store itself, not of this interface.
	ChangePerson(ctx context.Context, id int64, c PersonChange) error
	// RemovePerson leaves what they paid with to the admin. Their assets and plan go, and so does what they
	// put on their accounts that do not count; the accounts become the admin's. ErrAdminFixed for the admin.
	RemovePerson(ctx context.Context, id int64) error
	Picture(ctx context.Context, id int64) ([]byte, error)
	// SavePicture stores a JPEG; nil removes the picture.
	SavePicture(ctx context.Context, id int64, jpeg []byte) error
	// Owners holds only what belongs to a member. Everything missing from it is the admin's.
	Owners(ctx context.Context) (map[Way]int64, error)
	// NameCard gives the card ending in these four digits a name of its own; "" removes it.
	NameCard(ctx context.Context, last4, name string) error
	// CardNames holds the cards that have a name, by their last four digits.
	CardNames(ctx context.Context) (map[string]string, error)

	Ledger(ctx context.Context) (Ledger, error)
	// SaveApproval takes in a new bank when connection is 0, and renews that connection otherwise, which
	// keeps what is ticked and leaves NextTry alone. It gives the connection's id, or ErrNotFound when it
	// was disconnected meanwhile. No account starts to count by it.
	SaveApproval(ctx context.Context, connection int64, bank BankID, s Session) (int64, error)
	// SaveTry gives ErrNotFound for a connection that is no longer there.
	SaveTry(ctx context.Context, connection int64, t Try) error
	// SaveRead saves nothing and gives ErrNotShown when an account of the read has been ticked or unticked
	// since it began, as AccountRead.Ticks shows, or is no longer reached through this connection. Otherwise it removes every entry of those accounts
	// that is not booked, then adds those of the read, updating by Entry.Key.
	// A booked entry is never removed, and only a booked one updates it. Of an account read with NoEntries it
	// saves the state and the shown balance alone. Of a left-out account it keeps traces too. It sets LastTry
	// and clears the rest of Try. It gives the entries new in the read that have no category row of their
	// own once the read is saved, which leaves out a hold's entry that took the hold's row as it booked.
	SaveRead(ctx context.Context, r Read) ([]EntryKey, error)

	// Count makes these accounts count and no others, and sets who is ticked on each that changes.
	// ErrNoneCounts, ErrCurrencies, ErrUnusable or ErrNotShared for one ticked anew, or ErrNotFound. It first
	// saves what keep gives: Rules.Keep of the Ledger as it was.
	Count(ctx context.Context, choice CountChoice, keep func(Ledger) Kept) error
	// Disconnect deletes the connection, its session and the accounts no other connection reaches, with
	// all their entries and traces. It first saves what keep gives, as Count does.
	Disconnect(ctx context.Context, connection int64, keep func(Ledger) Kept) error
	// Leaving gives, by Account.Hash, the accounts that Disconnect would delete.
	Leaving(ctx context.Context, connection int64) ([]string, error)
	// ChangeBudgets saves the plan that change gives from the Ledger as it is inside the transaction: the new
	// list in place of the old, and the frozen periods the plan holds in place of the old. ErrNotFound, ErrSameDay and
	// ErrOnlyBudget are what Rules.Plan gives, passed on.
	ChangeBudgets(ctx context.Context, change func(Ledger) (BudgetPlan, error)) error

	// SaveRates keeps what the source gave for one day: each currency's worth of one unit in tenge. A day
	// the source answered for without rates is kept with none, so that it is not asked again. A day already
	// kept is left as it is unless overwrite, which fx sets only for today and later days.
	SaveRates(ctx context.Context, r DayRates, overwrite bool) error
	// RatesOn gives the latest day kept on or before day that has rates, or ErrNotFound when there is none.
	RatesOn(ctx context.Context, day Date) (DayRates, error)
	// RateDays gives the days from from to to, both included, that are kept, those without rates too.
	RateDays(ctx context.Context, from, to Date) ([]Date, error)
	// RatesBetween gives every kept day that has rates, from from to to, both included, oldest first. Empty when there is none.
	RatesBetween(ctx context.Context, from, to Date) ([]DayRates, error)

	// Categories gives every category, in the order they were made.
	Categories(ctx context.Context) ([]Category, error)
	// AddCategory adds one, ErrNameTaken when another has that name.
	AddCategory(ctx context.Context, name, icon string) error
	// AddIncomeCategory adds one to the list for money in, ErrNameTaken when another has that name.
	AddIncomeCategory(ctx context.Context, name, icon string) error
	// RenameCategory puts another name and icon on one; ErrNotFound, or ErrNameTaken for a name another has.
	RenameCategory(ctx context.Context, id int64, name, icon string) error
	// RemoveCategory deletes one. Purchases and merchants that had it become uncategorised.
	RemoveCategory(ctx context.Context, id int64) error
	// RenameMerchant gives a merchant the name shown in place of the bank's, or leaves custom empty for the
	// bank's own. The store makes the key with MerchantKey.
	RenameMerchant(ctx context.Context, merchant, custom string, was ...string) error
	// SetMerchantCategory makes a category the default for the merchant's purchases from now on, or removes it
	// with nil; the ones already there keep what they show. ErrNoCategory for one that does not exist, ErrWrongList for an income one.
	SetMerchantCategory(ctx context.Context, merchant string, category *int64) error
	// SetPayerCategory is SetMerchantCategory for the money in from a payer, with an income category;
	// ErrWrongList for a spending one.
	SetPayerCategory(ctx context.Context, merchant string, category *int64) error
	// HouseholdCategories gives, for each entry and in its order, the default of its shop or payer, else what the
	// first matching rule would put on it. Its own pick is not looked at and nothing is written. The shop is named
	// as seen, the accounts the person asking may see, lets it be.
	HouseholdCategories(ctx context.Context, entries []Entry, seen []Account) ([]HouseholdCategory, error)
	// SetPurchaseCategory sets a purchase's category by Purchase.ID, 0 for none, and makes it the category of
	// the merchant's purchases from now on; the ones already there keep what they show. ErrNotFound for an
	// unknown id, ErrNoCategory for a missing category, ErrWrongList for one from the other list than the
	// purchase's: money in takes an income category, the rest a spending one. A purchase of an account that does
	// not count is unknown to it.
	SetPurchaseCategory(ctx context.Context, id string, category int64) error
	// SetPurchaseCategoryOnly sets one purchase's category, 0 for none, as the pick of source (SourceHand for a
	// person, SourceClaude for Claude), and leaves the merchant's category and every other purchase as they are.
	// It takes a purchase of any account, with the errors of SetPurchaseCategory.
	SetPurchaseCategoryOnly(ctx context.Context, id string, category int64, source string) error
	// ClearPurchaseCategory removes a purchase's own category, so that it follows its merchant's again.
	// ErrNotFound for an unknown id; a purchase with none of its own is not an error.
	ClearPurchaseCategory(ctx context.Context, id string) error
	// SetExcluded leaves a purchase out of the figures, or counts it, by Purchase.ID. ErrNotFound for an unknown id,
	// or one of an account that does not count.
	SetExcluded(ctx context.Context, id string, excluded bool) error
	// SetNote sets a purchase's note by Purchase.ID; empty text removes it. ErrNotFound for an unknown id. With
	// was, the note the writer was looking at, a *StaleError when the stored one is neither that nor text.
	SetNote(ctx context.Context, id, text string, was ...string) error
	// Followed gives the id a purchase has now for one it had while pending, and otherwise id itself.
	Followed(id string) string
	// Attachments gives every note and receipt, by account and entry key, without the images.
	Attachments(ctx context.Context) (map[[2]string]Attachment, error)

	// The receipts of a purchase, by Purchase.ID; ErrNotFound for an unknown id or a receipt that is not on it.
	ListReceipts(ctx context.Context, id string) ([]StoredReceipt, error)
	GetReceipt(ctx context.Context, id string, receipt int64) (StoredReceipt, []byte, error)
	// AddReceipt does not add a file the purchase holds already: it gives that one, with already true.
	// ErrReceiptsFull when the purchase holds MaxReceipts.
	AddReceipt(ctx context.Context, id string, r NewReceipt) (added StoredReceipt, already bool, err error)
	DeleteReceipt(ctx context.Context, id string, receipt int64) error
	// HasReceiptSent says whether the purchase holds a receipt that was sent as the file of this SentHash.
	HasReceiptSent(ctx context.Context, id, hash string) (bool, error)

	// Limits gives every category limit.
	Limits(ctx context.Context) ([]CategoryLimit, error)
	// SetLimit adds or replaces the limit of its category. ErrNoCategory, ErrWrongList for an income one.
	SetLimit(ctx context.Context, l CategoryLimit) error
	// RemoveLimit removes a category's limit; no error when it has none.
	RemoveLimit(ctx context.Context, category int64) error

	// LeftOut gives the stream ids of the regular payments left out of the list.
	LeftOut(ctx context.Context) ([]string, error)
	SetLeftOut(ctx context.Context, stream string, out bool) error
	// StreamSecret gives the install's key for naming regular payments, made on first use and kept with the data.
	StreamSecret(ctx context.Context) ([]byte, error)

	PushDevices(ctx context.Context, person int64) ([]PushDevice, error)
	// SavePushDevice adds the device or, for a known endpoint of the same person, updates it.
	SavePushDevice(ctx context.Context, d PushDevice) error
	// RemovePushDevice removes the person's own device only; no error when there is none.
	RemovePushDevice(ctx context.Context, person int64, endpoint string) error
	// PushDeviceByEndpoint gives the device whoever holds it, or ErrNotFound.
	PushDeviceByEndpoint(ctx context.Context, endpoint string) (PushDevice, error)
	// DevicesWithKind gives every device, of anyone, that has the kind switched on.
	DevicesWithKind(ctx context.Context, kind AlertKind) ([]PushDevice, error)

	// HasSentAlert says whether the alert went out; day is empty for the kinds sent once per subject.
	HasSentAlert(ctx context.Context, person int64, kind AlertKind, subject, day string) (bool, error)
	MarkAlertSent(ctx context.Context, person int64, kind AlertKind, subject, day string) error
	// PruneSentAlerts forgets the alerts of days before the given one.
	PruneSentAlerts(ctx context.Context, before Date) error
	// SetLastZone keeps the person's last time zone, writing only when it changes.
	SetLastZone(ctx context.Context, person int64, zone string) error

	// Rules gives the category rules, lowest position first.
	Rules(ctx context.Context) ([]CategoryRule, error)
	// CreateRule puts the rule last and gives it with its id. ErrNoCategory, ErrWrongList for an income category,
	// *RuleExistsError for one that Shadowing refuses.
	CreateRule(ctx context.Context, r CategoryRule) (CategoryRule, error)
	// UpdateRule changes the rule with r's id in place, keeping its position. ErrNotFound, and the errors of
	// CreateRule.
	UpdateRule(ctx context.Context, r CategoryRule) (CategoryRule, error)
	// ReorderRules sets the order to ids, which must be every rule once.
	ReorderRules(ctx context.Context, ids []int64) error
	// DeleteRule removes a rule; the purchases it categorised keep their category.
	DeleteRule(ctx context.Context, id int64) error
	// ApplyRule writes the rule's category on those entries that may take it (none, remembered, or set by a
	// lower rule) and gives the ids of those it changed. Entries of an account that does not count are left alone.
	ApplyRule(ctx context.Context, rule int64, entries []string) (changed []string, err error)
}

// Attachment is a purchase's note and receipts; each is empty when there is none.
type Attachment struct {
	Note     string
	Receipts []StoredReceipt // oldest first
}

// MaxReceipts is how many receipts a purchase can be given. One that two have become may hold more.
const MaxReceipts = 10

var ErrReceiptsFull = errors.New("the purchase holds as many receipts as it can")

// StoredReceipt is what is kept of a receipt, without its image.
type StoredReceipt struct {
	ID   int64
	Kind string // "photo", "pdf", or "" when its bytes are not known
	Name string
	Size int       // of the file as it was sent
	At   time.Time // zero when not known
	By   int64     // Person.ID, 0 when not known or no longer in the household
	Via  string    // ReceiptViaPerson, ReceiptViaClaude, or "" when not known
}

const (
	ReceiptViaPerson = "person"
	ReceiptViaClaude = "claude"
)

// NewReceipt is a receipt to add.
type NewReceipt struct {
	Image []byte // as it is to be kept
	Sent  []byte // the file as it was sent; nil when not known
	Name  string // empty for one by its kind
	By    int64
	Via   string
	At    time.Time // zero for now
}

// SentHash names a file as it was sent.
func SentHash(sent []byte) string {
	sum := sha256.Sum256(sent)
	return hex.EncodeToString(sum[:])
}

// HouseholdCategory is what the household's shop defaults and category rules show on an entry that has no pick
// of its own: the category, 0 for none, and the rule that gave it, 0 when none did.
type HouseholdCategory struct {
	Category int64
	Rule     int64
}

// DayRates holds the rates of one day.
type DayRates struct {
	Day     Date
	PerUnit map[string]float64 // tenge for one unit of each currency, by code; KZT itself is not in it
}

// Rate is what one unit of one currency is worth in another. Day is the day it is from, which is the day
// asked for or the last one before it that has one.
type Rate struct {
	Value float64
	Day   Date
}

// Rates is internal/fx, which fetches rates from the public source and gives them from the Store.
type Rates interface {
	// Rate never asks the source: it reads what the Store holds, going through the tenge for any pair.
	// ErrNoRate when it holds none that is on or before day, for either currency.
	Rate(ctx context.Context, from, to string, day Date) (Rate, error)
	// Wake starts fetching now. It does not wait.
	// Fetching goes on daily by itself, whatever currency anyone has chosen.
	Wake()
}

// Bank is Enable Banking, read only. Its errors wrap ErrRefused, ErrAccessEnded, ErrUnavailable or, where
// the bank answers but not for this account, ErrUnreadable.
// A refusal for which the bank gave a time is a *RefusedError.
// A nil Visitor means nobody is waiting.
type Bank interface {
	Banks(ctx context.Context) ([]BankInfo, error)
	// Authorise gives the address of the bank's approval page.
	Authorise(ctx context.Context, bank BankID, state string, until time.Time) (string, error)
	// OpenSession trades the code of a finished approval. An account that cannot be read is in the
	// Session too, with its State.
	OpenSession(ctx context.Context, code string) (Session, error)
	Balance(ctx context.Context, a Account, v *Visitor) (Balance, error)
	// Entries gives everything booked from a day on and everything not yet booked, or the longest history
	// the bank has when since is empty. Where the bank sends no booking date, docs/contract.md says which
	// day takes its place, in loc (UTC for reads). Entry.Key is left empty.
	Entries(ctx context.Context, a Account, since Date, loc *time.Location, v *Visitor) ([]Entry, error)
}

// Reader decides when each bank is asked, runs approvals, and carries out what the admin changes about the
// banks, the accounts and the budget.
type Reader interface {
	// Refresh asks every bank that may be asked now, and returns when all have answered or failed, joining
	// a read already running. How each bank answered is in the Store, so an error is the app's own.
	Refresh(ctx context.Context, v Visitor) error
	// Banks lists every country, and the banks of one when country is not empty.
	Banks(ctx context.Context, country string) (BankList, error)
	// Prepare gives the one-time state for Start. ErrNotFound for a bank or a connection that is not there.
	Prepare(ctx context.Context, c ConnectRequest) (state string, err error)
	// Start gives the address of the bank's approval page.
	Start(ctx context.Context, state string) (string, error)
	// Finish checks the state before anything else. It stores the approval and starts a read of that bank
	// without waiting for it. That read never joins one begun under the earlier approval, and an
	// ErrAccessEnded from such an earlier read is not saved, because it would end the new approval.
	// An empty code means the person said no. After any error the approval from before stays in use.
	// The Visitor is the admin, so that the bank does not count the read as a background one.
	// added says that the approval was for another bank and not a renewal.
	Finish(ctx context.Context, state, code string, v Visitor) (added bool, err error)
	// Count is Store.Count, and then starts a read for the admin without waiting for it, as Finish does.
	Count(ctx context.Context, choice CountChoice, v Visitor) error
	// Disconnect is Store.Disconnect. A read of that bank under way is dropped.
	Disconnect(ctx context.Context, connection int64, v Visitor) error
	// SetTracking sets the tracking start, or clears it for an empty day, and marks that setup asked. ErrFuture
	// for a day after today, in the person's time zone. Nothing stored is changed or deleted.
	SetTracking(ctx context.Context, from Date) error
	// ChangeBudgets is Store.ChangeBudgets with Rules.Plan.
	ChangeBudgets(ctx context.Context, e BudgetEdit) error
}

// PlannedPeriod is a period to come. Share says that its budget is a part of a budget's amount, or one carried
// into another rhythm, and so is not exact even in whole cents.
type PlannedPeriod struct {
	PeriodSum
	Share bool
}

// Rules is what internal/rules works out of a Ledger as of one moment: rules.New(l, now) gives one, with
// days and times in the time zone of now. It knows nothing of who is looking.
type Rules interface {
	Today() Date
	Currency() Currency
	// Period gives the current period for 0 and earlier ones for more. Past Oldest it is empty.
	Period(ago int) PeriodSum
	// Frame is Period without its spending: the period and its budget.
	Frame(ago int) PeriodSum
	// Length is how many days the whole of a period lasts by its rhythm, even when it was cut short.
	Length(ago int) int
	// Ahead gives the periods after the current one, oldest first, up to the one that holds until, from the
	// planned budgets. Each budget is for the days its period holds; one that is not known is the current
	// one's, at the same amount a day where the rhythm differs. What goals will save from it is taken off.
	Ahead(until Date) []PlannedPeriod
	// Ago counts how many periods back a day lies.
	Ago(d Date) int
	// PeriodOn gives the period that holds a day, without its figures, which take adding up; empty for a day in none.
	PeriodOn(d Date) Period
	// Oldest is how many periods back the stored entries reach.
	Oldest() int
	// Spending gives all of it, newest first, and within a day those without a time last.
	Spending() []Spending
	Now() Now
	Budget() BudgetStatus
	// Keep gives every move recognised so far, and the periods before the current one. During setup, and
	// until a budget has been known, it gives no periods, so that the first one reaches back over everything.
	Keep() Kept
	// Budgets lists the budgets as BudgetEntry: those of Ledger.Budgets, and the runs of like frozen periods
	// that win over them.
	Budgets() BudgetList
	// Plan works out an edit: ErrNotFound for a Was that is no entry or a Pick that is not among the regular
	// transfers, ErrSameDay when the new first day is another entry's, ErrOnlyBudget for removing the last
	// one. A Was that names a listed run of frozen periods, though it is not in Ledger.Budgets, is as good as
	// any other entry; ErrNotFound is only for a Was that names neither. The edit makes every period worked out again from the new list.
	Plan(e BudgetEdit) (BudgetPlan, error)
	// Outlook is what the edit would do, with the errors of Plan.
	Outlook(e BudgetEdit) (BudgetOutlook, error)
	// Hidden counts the purchases and refunds dated before from that are not left out of the figures, whatever
	// the tracking start is. Spending gives only the rows from the start on.
	Hidden(from Date) int
}

// Spending is a listed transaction: a purchase, a refund of one, or money in, of any kind.
type Spending struct {
	Entry
	Cost       Cents // money out positive, money in negative, whether refund or income; 0 for a foreign one
	Way        Way
	Other      Party     // the other side, as Account.OtherSide
	Moved      string    // Account.Hash of a move's other side, when known; never sent out
	At         time.Time // zero when the bank gives no time on Entry.Day
	Original   *Original // as Purchase.Original; a foreign row's own amount
	Kind       Kind      // what sort of line it is, empty for a plain one
	As         Flow      // what it counts as when it counts
	Excluded   bool
	ExcludedBy ExcludedBy
	Locked     Locked
	TopUp      bool // the period's matched top-up
}

// Kind is what sort of line a listed transaction is; empty for a plain one.
type Kind string

const (
	KindPlain     Kind = ""
	KindMove      Kind = "move" // between the household's own accounts
	KindExchange  Kind = "exchange"
	KindCheck     Kind = "check" // an amount of nothing
	KindCancelled Kind = "cancelled"
	KindDeclined  Kind = "declined"
	KindScheduled Kind = "scheduled"
	KindOther     Kind = "other"
	KindForeign   Kind = "foreign" // in a currency other than its account's
)

// Flow is what a transaction counts as: spending, a refund of spending, or income.
type Flow string

const (
	FlowSpending Flow = "spending"
	FlowRefund   Flow = "refund"
	FlowIncome   Flow = "income"
)

// ExcludedBy says who left a transaction out of the figures.
type ExcludedBy string

const (
	ExcludedNone   ExcludedBy = ""
	ExcludedPerson ExcludedBy = "person"
	ExcludedApp    ExcludedBy = "app"
)

// Locked says why the switch to exclude a transaction cannot be moved.
type Locked string

const (
	LockedNone     Locked = ""
	LockedTopUp    Locked = "top-up"   // the matched top-up: always counted
	LockedCurrency Locked = "currency" // another currency: never counted
)

// Flow decides from the entry alone what it counts as: money out is spending; money in on a card, or a
// direct debit paid back, is a refund of spending; any other money in is income.
func (e Entry) Flow() Flow {
	switch {
	case !e.Credit:
		return FlowSpending
	case e.Card.Last4 != "" || e.Kind == EntryCard || e.Kind == EntryDebit:
		return FlowRefund
	default:
		return FlowIncome
	}
}

// Spent is the cost when it counts as spending or a refund, else 0.
func (s Spending) Spent() Cents {
	if s.Excluded || s.As == FlowIncome {
		return 0
	}
	return s.Cost
}

// Income is the money in when it counts as income, else 0.
func (s Spending) Income() Cents {
	if s.Excluded || s.As != FlowIncome {
		return 0
	}
	return -s.Cost
}

// View gives what one person may see, for the page and for Claude alike.
type View interface {
	AccountsView
	AssetsView
	HoldingView
	PlanView
	RepeatsView

	// Period gives ErrOutOfReach past the person's look-back, a *NotTrackedError (also an ErrOutOfReach) past
	// the tracking start, and ErrNotFound past the oldest one stored, or for a person with a look-back the one that
	// holds the oldest entry they may see.
	Period(ctx context.Context, p Person, ago int) (PeriodPage, error)
	// Purchases leaves out the days the person may not see; PurchaseList.Since says where those end.
	Purchases(ctx context.Context, p Person, from, to Date) (PurchaseList, error)
	// Purchase gives a list of one found by Purchase.ID, with the same limits as Period.
	Purchase(ctx context.Context, p Person, id string) (PurchaseList, error)
	// SeesMerchant says whether a row the person may see, on the budget's list or an account's statement, is
	// of this shop or payer.
	SeesMerchant(ctx context.Context, p Person, merchant string) (bool, error)
	Profile(ctx context.Context, p Person) (Profile, error)
	// The rest is the admin's; the caller checks that.
	Settings(ctx context.Context) (Settings, error)
	Setup(ctx context.Context) (Setup, error)
	// LosesTransfer says whether the budget, or a later one, could no longer follow its transfer if these
	// accounts, by Account.Hash, were those that count.
	LosesTransfer(ctx context.Context, counting []string) (bool, error)
	// LosesTransferWithout asks the same of the accounts that would be left counting once this connection
	// is disconnected.
	LosesTransferWithout(ctx context.Context, connection int64) (bool, error)
	// PreviewBudgets changes nothing. Its errors are those of Rules.Outlook.
	PreviewBudgets(ctx context.Context, e BudgetEdit) (BudgetOutlook, error)
	// PreviewTracking changes nothing. ErrFuture for a day after today.
	PreviewTracking(ctx context.Context, c TrackingChange) (TrackingPreview, error)
	// PeriodBoth is Period with PeriodPage.InAccount set when the amounts are translated.
	PeriodBoth(ctx context.Context, p Person, ago int) (PeriodPage, error)
	// The Insights methods give ErrInsightsRange for a range that is not InsightsWeek or InsightsMonth, and
	// ErrNotFound for a category or place that has no purchases in it.
	Insights(ctx context.Context, p Person, r InsightsRange) (Insights, error)
	InsightsCategories(ctx context.Context, p Person, r InsightsRange) (InsightsCategories, error)
	InsightsPlaces(ctx context.Context, p Person, r InsightsRange) (InsightsPlaces, error)
	InsightsCategoryPurchases(ctx context.Context, p Person, r InsightsRange, id int64) (InsightsPurchases, error)
	InsightsCategoryBetween(ctx context.Context, p Person, days InsightsSpan, id int64) (InsightsPurchases, error)
	InsightsPlacePurchases(ctx context.Context, p Person, r InsightsRange, key string) (InsightsPurchases, error)
	InsightsDay(ctx context.Context, p Person, day Date) (InsightsDay, error)

	// The rest, up to Rules, is as the person: their look-back is kept, amounts are in their currency.
	Regular(ctx context.Context, p Person) (RegularPage, error)
	Limits(ctx context.Context, p Person) (Limits, error)
	// SetLimit keeps a limit typed in the person's currency. ErrChanged, a *FieldError, and the errors of
	// Store.SetLimit.
	SetLimit(ctx context.Context, p Person, category int64, in LimitInput) error
	// Trends with a category of 0 is for all of them.
	Trends(ctx context.Context, p Person, by TrendBy, category int64) (Trends, error)
	Search(ctx context.Context, p Person, q SearchQuery) (SearchResult, error)
	Rules(ctx context.Context, p Person) (RulesPage, error)
	// CategoryUses counts only the purchases the person may see. ErrNotFound for an unknown category.
	CategoryUses(ctx context.Context, p Person, category int64) (CategoryUses, error)
	// PreviewRule changes nothing.
	PreviewRule(ctx context.Context, p Person, d RuleDraft) (RulePreview, error)
	// CreateRule stores the rule and, when it says Past, applies it to the purchases the person may see.
	CreateRule(ctx context.Context, p Person, d RuleDraft) (CategoryRule, RulePreview, error)
	// UpdateRule changes the rule d names, in its place, and applies it as CreateRule does.
	UpdateRule(ctx context.Context, p Person, d RuleDraft) (CategoryRule, RulePreview, error)
	// CategoriseNew gives each new purchase without a category the one the first matching rule names.
	CategoriseNew(ctx context.Context, keys []EntryKey) error
}

// GoalStore keeps the goals. It is apart from Store, as GoalRules and GoalView are from Rules and View.
type GoalStore interface {
	// ReadGoals reads the figures' ledger and the goals' of one moment.
	ReadGoals(ctx context.Context) (Ledger, GoalLedger, error)
	// ChangeGoals runs in one immediate transaction: it saves what is due, reads both ledgers, and saves
	// what change gives from them, all as of GoalLedger.At. added is the id of GoalWrites.Add, else 0. An error of change saves
	// none of its writes. A purchase that is not listed is ErrNotFound, one of another goal ErrPurchaseTaken.
	// An owner who is not a person is ErrNotFound. A nil change only saves what is due.
	ChangeGoals(ctx context.Context, change func(Ledger, GoalLedger) (GoalWrites, error)) (added int64, err error)
	// SaveGoalOnce is ChangeGoals for a save sent with a token, which adds a goal or changes one. A token that is held
	// saves nothing more, and gives ErrTokenUsed where something else is asked with it. One that is void gives
	// ErrTokenVoid. A refusal makes it void, and then only that is written. The try is given beside an error of
	// change too, and is nil only where nothing was written.
	SaveGoalOnce(ctx context.Context, ask GoalAsk, change func(Ledger, GoalLedger) (GoalWrites, error)) (*GoalTry, error)
	// SettleGoalToken says what a token of this person's came to, and makes one not known yet void, so that no copy
	// still on its way can save anything.
	SettleGoalToken(ctx context.Context, person int64, token string) (GoalTry, error)
	// SettleGoalsWith sets how what is due is worked out, which the store does before and after whatever
	// changes a budget, reads a bank or moves the zone goals go by, in the same transaction. After a change a
	// person makes to what budgets are, the periods it makes due are closed with no moves, unless they begin that
	// day: the others have ended or are already running. It is then asked first with GoalLedger.Was. A period whose
	// budget is not known stays open for its transfer to come late only until a later one is settled; then it saves
	// nothing, so no day saves twice.
	SettleGoalsWith(due func(time.Time, Ledger, GoalLedger) GoalWrites)
}

// GoalRules is Rules that know the goals: Period and Now report Budget less what was saved from it, with
// Saving beside it. It counts what is due as saved, though nothing is stored yet. Amounts are in Currency,
// and goals in another one are left out. What is saved and when goes by the admin's time zone, UTC without
// one, whoever is looking, while Today stays the viewer's.
type GoalRules interface {
	Rules
	// Due gives the saving of the periods that have begun on that day, after the last settled one, worked
	// out on every period, those before the tracking start too.
	Due() GoalWrites
	// Next gives the first day of the period after the one that holds that day, and its whole budget, nil when none is known.
	Next() (first Date, budget *Cents)
	// NextSaving gives the first period after that one that goals can still save from: its first day, its length and its
	// whole budget, nil where none to come is known.
	NextSaving() (first Date, every Length, budget *Cents)
	// SavesFrom gives the first day of the period that a rate holding from a day first counts in, NextSaving's while it is
	// to come. A period that a changed budget closed with nothing saved is passed over, as is one that other goals took
	// all of while this one was set to save.
	SavesFrom(day Date, goal int64) Date
	// Split shares a period's budget among the goals in the order they were added, after what an awaited one before it saves.
	Split(first Date, budget Cents) []GoalMove
	// Goal gives a goal's figures, without History and in no one's currency but its own.
	Goal(id int64) (GoalRow, error)
	// GoalsDay is these rules as of that day, for the figures that are the same whoever looks.
	GoalsDay() GoalRules
	// Room is the most a goal can save each period from the next one: what the others leave of the whole
	// budget, or what is left of its price. An id of 0 is a new goal of any price.
	Room(id int64) Cents
	// Convert gives an amount each period of one length as one of another.
	Convert(amount Cents, from, to Length) Cents
	// Presets are the amounts to start from for a goal's price still to save, an id of 0 being a new goal; none
	// without a budget or room. They are round amounts of the currency in, which show translates into. What
	// is usually left goes by the periods from since on, the first day the person may see; empty for any.
	Presets(id int64, remaining Cents, since Date, in Currency, show func(Cents) Cents) []GoalPreset
	// Finish says how many periods an amount takes, and the first day of the last one. amount is above 0.
	Finish(remaining, amount Cents) (periods int, last Date)
	// Earliest is the first day of the period that can complete a goal at the soonest: at the most it can save from the
	// next period on, after what it takes from the current one while its transfer can still come. It is empty when it can
	// save nothing.
	Earliest(id int64) Date
	// AmountBy is the amount each period that saves remaining by a day, or the most a goal can take.
	AmountBy(id int64, remaining Cents, by Date) Cents
	// CheckPutIn gives ErrNotEnough past what Extra holds on that day or the goal still needs, ErrPriceSaved for a
	// goal that needs nothing more, and ErrNotFound, ErrBought or ErrOtherCurrency for one that takes no money.
	CheckPutIn(id int64, amount Cents) error
	// CheckTakeOut gives ErrNotEnough past what is saved, and ErrNotFound, ErrBought or ErrOtherCurrency as CheckPutIn does.
	CheckTakeOut(id int64, amount Cents) error
	// Leftover is the last period's offer, nil when there is none.
	Leftover() *GoalLeftover
}

// GoalView is what one person may see and do with goals, for the page and for Claude alike. Amounts given
// and taken are in the person's currency. A goal that is not there is ErrNotFound, a bad field a *FieldError.
type GoalView interface {
	Goals(ctx context.Context, p Person) (GoalsPage, error)
	SuggestGoalPlan(ctx context.Context, p Person, ask GoalPlanAsk) (GoalSuggestion, error)
	// A save sent with a token counts once, as GoalStore.SaveGoalOnce does. AddGoal and MoveGoalMoney need one, and
	// the others may leave it empty. GoalChange has the goal the token holds beside ErrTokenUsed, and only the try
	// beside any other error.
	AddGoal(ctx context.Context, p Person, g NewGoal) (GoalChange, error)
	// ChangeGoal gives ErrChanged when the details are no longer as e.Was.
	ChangeGoal(ctx context.Context, p Person, id int64, e GoalEdit) (GoalChange, error)
	SetGoalSaving(ctx context.Context, p Person, id int64, in GoalSavingInput) (GoalChange, error)
	MoveGoalMoney(ctx context.Context, p Person, id int64, in GoalMoneyInput) (GoalChange, error)
	// SettleGoalToken is GoalStore's, its amounts in the person's currency.
	SettleGoalToken(ctx context.Context, p Person, token string) (GoalTry, error)
	GoalMoves(ctx context.Context, p Person, id int64) (GoalHistory, error)
	// GoalPurchases gives the purchases the goal can be marked bought as, ErrPurchaseHidden as MarkGoalBought does.
	GoalPurchases(ctx context.Context, p Person, id int64) (PurchaseList, error)
	// MarkGoalBought gives ErrPurchaseHidden for a goal that has a purchase the person may not see.
	MarkGoalBought(ctx context.Context, p Person, id int64, in GoalBoughtInput) (GoalChange, error)
	RemoveGoal(ctx context.Context, p Person, id int64, in GoalRemoval) (GoalChange, error)
}
