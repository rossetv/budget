package model

import (
	"context"
	"errors"
	"strings"
)

var ErrNotShared = errors.New("an account that not everyone sees can count only when the admin shares their own")

// ErrChanged says that who sees something or whether it counts is no longer what the change was made from.
var ErrChanged = errors.New("it has changed since")

// StaleError is ErrChanged for a text written over one its writer had not seen.
type StaleError struct{ Now string }

func (e *StaleError) Error() string { return ErrChanged.Error() }
func (e *StaleError) Unwrap() error { return ErrChanged }

// CheckStale refuses to write over now unless the writer saw it, or it is what is being written, as when a change
// is sent again after its answer was lost.
func CheckStale(now, was, writing string) error {
	if now == strings.TrimSpace(was) || now == writing {
		return nil
	}
	return &StaleError{Now: now}
}

const (
	ProblemNotShared ProblemCode = "not-shared" // 409, an account made to count that not everyone sees
	ProblemCounts    ProblemCode = "counts"     // 409, a member unticking someone on an account that counts
	ProblemConflict  ProblemCode = "conflict"   // 409, a goal's refusal of a save sent with a token, with a sentence
	ProblemUsed      ProblemCode = "used"       // 409, a token that holds another save
	ProblemVoid      ProblemCode = "void"       // 409, a token that can save nothing any more
	ProblemChanged   ProblemCode = "changed"    // 409, who sees it or whether it counts is not what the page showed
)

// SeenAccount is an account as one person may see it: its Viewers are given only when Mine. Its stable id
// is Account.Hash. A zero BalanceRead says the balance is unknown.
type SeenAccount struct {
	Account
	Approval Connection // the one Account.Connection names: the bank and where asking it stands
	Mine     bool       // the person is the Owner
}

// AccountSpan asks for one account's entries from a day on, or all of them when Since is empty.
type AccountSpan struct {
	Account string // Account.Hash
	Since   Date
}

// SeenEntry is an entry with what people put on it. Entry.Category is its own pick.
type SeenEntry struct {
	Entry
	Attachment
	Excluded *bool // a person's choice to leave it out or count it, as Ledger.Exclusions; nil follows the app
}

// Standing is who sees an account, its owner aside, and whether it counts.
type Standing struct {
	People []int64
	Counts bool
}

// CountChoice is which accounts count from now on, and what goes with choosing them.
type CountChoice struct {
	Accounts []string // the hashes of those that count, and no others
	// Confirmed are those of Accounts that the admin, their owner, was asked about and said yes to sharing.
	Confirmed []string
	// Viewers are the people each account that stops counting keeps; one not in it keeps none.
	Viewers map[string][]int64
	// Was is how an account stood when the choice was made; ErrChanged when it stands otherwise by now.
	Was map[string]Standing
	// KeepEveryone leaves an account that stops counting seen by everyone but its owner, whatever Viewers says.
	KeepEveryone bool
}

// SightStore is the only way to what is in accounts that do not count. It takes who is asking and gives
// only their own accounts, those that count, those they are ticked on and, for the admin, those nobody
// was given.
type SightStore interface {
	SeenAccounts(ctx context.Context, person Person) ([]SeenAccount, error)
	// SeenEntries gives the entries oldest first. A span of an account the person may not see gives nothing,
	// as one of an unknown account does.
	SeenEntries(ctx context.Context, person Person, spans []AccountSpan) ([]SeenEntry, error)
	// SetViewers ticks these people and no others. Only the owner may, and only on an account that does not
	// count; anything else is ErrNotFound, as for an unknown account or person. When was is given and others
	// are ticked or it counts by now, nothing changes and it is ErrChanged.
	SetViewers(ctx context.Context, person Person, account string, people []int64, was ...[]int64) error
	// NameAccount sets Account.Given, "" for none. Only the owner may; anything else is ErrNotFound, as for an
	// unknown account. The caller checks the name.
	NameAccount(ctx context.Context, person Person, account, name string) error
	// SetAccountIcon sets Account.Icon, "" for the card, as NameAccount does the name. The caller checks the icon.
	SetAccountIcon(ctx context.Context, person Person, account, icon string) error
	// GiveAccount makes another person the owner and unticks everyone. Only the owner may: the admin to a
	// member, a member to the admin. Anything else is ErrNotFound.
	GiveAccount(ctx context.Context, person Person, account string, to int64) error
}
