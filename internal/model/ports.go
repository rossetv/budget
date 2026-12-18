package model

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrClaimed       = errors.New("the site already has an admin")
	ErrAdminFixed    = errors.New("the admin cannot be removed or given another address here")
	ErrNotShown      = errors.New("what counts has changed since the read began")
	ErrEmailTaken    = errors.New("another person has this address")
	ErrOutOfReach    = errors.New("older than this person may see")
	ErrRefused       = errors.New("the bank refused: too many reads")
	ErrAccessEnded   = errors.New("the bank's access has ended")
	ErrUnavailable   = errors.New("the bank cannot be reached")
	ErrUnreadable    = errors.New("the bank does not let this account be read")
	ErrNotApproved   = errors.New("the approval was cancelled")
	ErrUnknownReturn = errors.New("this is not the answer to an approval just started")
	ErrNoAccount     = errors.New("no account was approved")
	ErrNoneCounts    = errors.New("at least one account must count")
	ErrCurrencies    = errors.New("the accounts that count must share one currency")
	ErrUnusable      = errors.New("an account that is not open, or holds several currencies, cannot be made to count")
)

// RefusedError is an ErrRefused that can carry the time the bank gave for the next try.
// RetryAt is zero when it gave none.
type RefusedError struct{ RetryAt time.Time }

func (e *RefusedError) Error() string { return ErrRefused.Error() }
func (e *RefusedError) Unwrap() error { return ErrRefused }

// Store is the app's own copy of everything. Each method is one transaction. A function given to it runs
// inside that transaction, so it must not call the store.
type Store interface {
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
	// RemovePerson leaves what they paid with to the admin. ErrAdminFixed for the admin.
	RemovePerson(ctx context.Context, id int64) error
	Picture(ctx context.Context, id int64) ([]byte, error)
	// SavePicture stores a JPEG; nil removes the picture.
	SavePicture(ctx context.Context, id int64, jpeg []byte) error
	// Owners holds only what belongs to a member. Everything missing from it is the admin's.
	Owners(ctx context.Context) (map[Way]int64, error)

	Ledger(ctx context.Context) (Ledger, error)
	// SaveApproval takes in a new bank when connection is 0, and renews that connection otherwise, which
	// keeps what is ticked and leaves NextTry alone. It gives the connection's id, or ErrNotFound when it
	// was disconnected meanwhile. While none counts, the only account that can be ticked counts by itself.
	SaveApproval(ctx context.Context, connection int64, bank BankID, s Session) (int64, error)
	// SaveTry gives ErrNotFound for a connection that is no longer there.
	SaveTry(ctx context.Context, connection int64, t Try) error
	// SaveRead saves nothing and gives ErrNotShown when an account of the read has been ticked or unticked
	// since it began, as AccountRead.Ticks shows, or is no longer reached through this connection. Otherwise it removes every entry of those accounts
	// that is not booked, then adds those of the read, updating by Entry.Key. A booked entry is never
	// removed, and only a booked one updates it. Of a left-out account it keeps only traces. It sets LastTry
	// and clears the rest of Try.
	SaveRead(ctx context.Context, r Read) error

	// Count ticks these accounts and no others. ErrNoneCounts, ErrCurrencies, ErrUnusable for one ticked
	// anew, or ErrNotFound. It first saves what keep gives: Rules.Keep of the Ledger as it was.
	Count(ctx context.Context, accounts []string, keep func(Ledger) Kept) error
	// Disconnect deletes the connection, its session and the accounts no other connection reaches, with
	// all their entries and traces. It first saves what keep gives, as Count does.
	Disconnect(ctx context.Context, connection int64, keep func(Ledger) Kept) error
	// SetBudget saves what change gives: Rules.Change.
	SetBudget(ctx context.Context, change func(Ledger) (Budget, Kept, error)) error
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
	// day takes its place, in loc. Entry.Key is left empty.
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
	Count(ctx context.Context, accounts []string, v Visitor) error
	// Disconnect is Store.Disconnect. A read of that bank under way is dropped. An account that then starts
	// to count is read for the admin, as in Count, without waiting for it.
	Disconnect(ctx context.Context, connection int64, v Visitor) error
	// SetBudget is Store.SetBudget with Rules.Change.
	SetBudget(ctx context.Context, c BudgetChange) error
}

// Rules is what internal/rules works out of a Ledger as of one moment: rules.New(l, now) gives one, with
// days and times in the time zone of now. It knows nothing of who is looking.
type Rules interface {
	Today() Date
	Currency() Currency
	// Period gives the current period for 0 and earlier ones for more. Past Oldest it is empty.
	Period(ago int) PeriodSum
	// Ago counts how many periods back a day lies.
	Ago(d Date) int
	// Oldest is how many periods back the stored entries reach.
	Oldest() int
	// Spending gives all of it, newest first, and within a day those without a time last.
	Spending() []Spending
	Now() Now
	Budget() BudgetStatus
	// Keep gives every move recognised so far, and the periods before the current one. During setup, and
	// until a budget has been known, it gives no periods, so that the first one reaches back over everything.
	Keep() Kept
	// Change works out which period of the new budget holds today, and is the only place that does. The kept
	// periods it gives end the day before that one. ErrNotFound for a Pick that is not among the regular transfers.
	Change(c BudgetChange) (Budget, Kept, error)
}

// Spending is a purchase, or money back for one.
type Spending struct {
	Entry
	Cost     Cents // negative for money back
	Way      Way
	Other    Party     // the other side, as Account.OtherSide
	At       time.Time // zero when the bank gives no time on Entry.Day
	Original *Original // as Purchase.Original
}

// View gives what one person may see, for the page and for Claude alike.
type View interface {
	// Period gives ErrOutOfReach past the person's look-back, and ErrNotFound past the oldest one stored.
	Period(ctx context.Context, p Person, ago int) (PeriodPage, error)
	// Purchases leaves out the days the person may not see; PurchaseList.Since says where those end.
	Purchases(ctx context.Context, p Person, from, to Date) (PurchaseList, error)
	Profile(ctx context.Context, p Person) (Profile, error)
	// The rest is the admin's; the caller checks that.
	Settings(ctx context.Context) (Settings, error)
	Setup(ctx context.Context) (Setup, error)
	// PreviewBudget changes nothing. Its errors are those of Rules.Change.
	PreviewBudget(ctx context.Context, c BudgetChange) (BudgetPreview, error)
}
