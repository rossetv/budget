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
	ErrNotShown      = errors.New("this account is no longer the shown one")
	ErrEmailTaken    = errors.New("another person has this address")
	ErrOutOfReach    = errors.New("older than this person may see")
	ErrRefused       = errors.New("the bank refused: too many reads")
	ErrAccessEnded   = errors.New("the bank's access has ended")
	ErrUnavailable   = errors.New("the bank cannot be reached")
	ErrNotYet        = errors.New("the bank may not be asked again yet")
	ErrBankFixed     = errors.New("the bank cannot be changed once connected")
	ErrNotApproved   = errors.New("the approval was cancelled")
	ErrUnknownReturn = errors.New("this is not the answer to an approval just started")
	ErrNoAccount     = errors.New("no euro account was approved, or not the one shown")
)

// RefusedError is an ErrRefused that can carry the time the bank gave for the next try.
// RetryAt is zero when it gave none.
type RefusedError struct{ RetryAt time.Time }

func (e *RefusedError) Error() string { return ErrRefused.Error() }
func (e *RefusedError) Unwrap() error { return ErrRefused }

// Store is the app's own copy of everything. Each method is one transaction.
type Store interface {
	Installation(ctx context.Context) (Installation, error)
	// UpdateInstallation ignores a change to Main.
	UpdateInstallation(ctx context.Context, change func(*Installation)) error
	// SetMain also clears Sync.LastSuccess and Sync.Balance when the account differs from the one before.
	// The rest of Sync stays, so that a refusal still holds. Only a euro account may be given; the
	// caller checks that.
	SetMain(ctx context.Context, hash string) error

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

	Entries(ctx context.Context, account string) ([]Entry, error)
	// Traces covers every account except main. For one that was shown earlier that includes its booked entries.
	Traces(ctx context.Context, main string) ([]Trace, error)
	// SaveRead saves nothing and gives ErrNotShown when account is no longer the shown one.
	// Otherwise it removes every entry of the account that is not booked, then adds those of the read,
	// updating by reference. An empty reference matches nothing, so each such entry is added. A booked
	// entry is never removed, and only a booked one updates it. Traces, which the caller makes from booked
	// entries only, are added or updated by account and reference, and never removed. It sets
	// LastSuccess, LastTry and Balance and clears NextTry, Failures and Ended.
	SaveRead(ctx context.Context, account string, r Read) error

	Sync(ctx context.Context) (Sync, error)
	// SaveSync saves nothing and gives ErrNotShown when account is no longer the shown one. A refusal holds
	// for every account, so the Reader then gets Sync again and saves it with the refusal added.
	SaveSync(ctx context.Context, account string, s Sync) error
	// Session gives ErrNotFound before the first approval. It is kept out of the backups.
	Session(ctx context.Context) (Session, error)
	SaveSession(ctx context.Context, s Session) error
}

// Bank is Enable Banking, read only. Its errors wrap ErrRefused, ErrAccessEnded or ErrUnavailable.
// A refusal for which the bank gave a time is a *RefusedError.
// A nil Visitor means nobody is waiting.
type Bank interface {
	Banks(ctx context.Context) ([]BankInfo, error)
	// Authorise gives the address of the bank's approval page.
	Authorise(ctx context.Context, bank BankID, state string, until time.Time) (string, error)
	// OpenSession trades the code of a finished approval.
	OpenSession(ctx context.Context, code string) (Session, error)
	Balance(ctx context.Context, a Account, v *Visitor) (Cents, error)
	// Entries gives everything from a day on, or the longest history the bank has when since is empty.
	// Where the bank sends no booking date, docs/contract.md says which day takes its place, in loc.
	// A booked entry without a reference could not be told from its double, and one without any date
	// has no week, so either gives an error that wraps ErrUnavailable and names the cause.
	Entries(ctx context.Context, a Account, since Date, loc *time.Location, v *Visitor) ([]Entry, error)
}

// Reader decides when the bank is asked, and runs approvals.
type Reader interface {
	// Refresh returns when the read is done, joining one already running.
	// Without asking the bank, it gives ErrNotYet before Sync.NextTry, ErrAccessEnded once access has ended,
	// and ErrNotFound when no account is shown or no approval is stored.
	Refresh(ctx context.Context, v Visitor) error
	// Banks lists every country, and the banks of one when country is not empty.
	Banks(ctx context.Context, country string) (BankList, error)
	// Prepare remembers the bank and gives the one-time state for Start. An empty bank means the stored one.
	Prepare(ctx context.Context, bank BankID) (state string, err error)
	// Start gives the address of the bank's approval page.
	Start(ctx context.Context, state string) (string, error)
	// Finish checks the state before anything else. It stores the approval, clears Sync.Ended, picks the
	// account when none is shown yet and only one is in euro, and starts a read without waiting for it.
	// That read never joins one begun under the earlier approval, and an ErrAccessEnded from such an
	// earlier read is not saved, because it would end the new approval.
	// An empty code means the person said no. After any error the approval from before stays in use.
	// The Visitor is the admin, so that the bank does not count the read as a background one.
	Finish(ctx context.Context, state, code string, v Visitor) error
	// ChooseAccount starts a read for the admin without waiting for it, as Finish does. It gives
	// ErrNotFound for an account that is not approved or not in euro.
	ChooseAccount(ctx context.Context, hash string, v Visitor) error
}

// View gives what one person may see, for the page and for Claude alike.
type View interface {
	// Week gives ErrOutOfReach past the person's look-back, and ErrNotFound past the oldest week stored.
	Week(ctx context.Context, p Person, ago int) (WeekPage, error)
	// Purchases leaves out the days the person may not see; PurchaseList.Since says where those end.
	Purchases(ctx context.Context, p Person, from, to Date) (PurchaseList, error)
	Profile(ctx context.Context, p Person) (Profile, error)
	// Settings and Setup are the admin's; the caller checks that.
	Settings(ctx context.Context) (Settings, error)
	Setup(ctx context.Context) (Setup, error)
}
