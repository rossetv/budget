package model

import (
	"context"
	"errors"
	"time"
)

var (
	ErrBadLine  = errors.New("that is not a line of a plan")
	ErrPlanFull = errors.New("a plan holds at most 200 lines")
)

// MaxFigure is the largest amount of a plan or of a thing kept by hand, and the largest number of units or
// price of one: the largest whole number a browser holds exactly.
const MaxFigure = 1 << 53

// PlanEvery is how often a line of a plan falls due.
type PlanEvery string

const (
	EveryWeek        PlanEvery = "week"
	EveryTwoWeeks    PlanEvery = "2weeks"
	EveryFourWeeks   PlanEvery = "4weeks"
	EveryMonth       PlanEvery = "month"
	EveryThreeMonths PlanEvery = "3months"
	EveryYear        PlanEvery = "year"
	EveryOnce        PlanEvery = "once"
)

// PlanLine is one thing a person plans to pay or to get.
type PlanLine struct {
	ID       string    `json:"id"` // empty for one being added
	Incoming bool      `json:"incoming"`
	Name     string    `json:"name"`
	Amount   Cents     `json:"amount"` // above 0 in either direction
	Currency string    `json:"currency"`
	Varies   bool      `json:"varies"`
	Every    PlanEvery `json:"every"`
	Weekday  int       `json:"weekday"`  // weekly only, 1 is Monday
	Monthday int       `json:"monthday"` // monthly only, 31 is the last day
	// Start is the first due day for 2 and 4 weeks, and the first of a month for 3 months, year and once.
	Start   Date      `json:"start"`
	Section string    `json:"section"`
	Group   string    `json:"group"`   // only within a Section
	Account string    `json:"account"` // Account.Hash, or empty; the account may be gone
	ByHand  bool      `json:"by_hand"`
	Words   string    `json:"words"` // the bank's own words for it; never shown
	Created time.Time `json:"-"`
	// Changed is when it last changed in when it falls due or where it is looked for; zero if it never did.
	Changed time.Time `json:"-"`
	// KeepAccount, in a change, leaves the line on the account it names, which the page may not know.
	KeepAccount bool `json:"keep_account"`
}

// PlanTick is what the maker said by hand of one due time.
type PlanTick struct {
	Line   string
	Due    Date
	Paid   bool
	Amount *Cents // the real amount, nil when none was given
	// Currency is the one Amount was given in, which the line may have left since; empty without an amount.
	Currency string
	// Account is the Account.Hash of the payment the amount was picked from, or empty.
	Account string
	Day     Date // that payment's, or empty
}

// PersonPlan is one person's plan.
type PersonPlan struct {
	Owner   int64 // Person.ID of its maker
	Lines   []PlanLine
	Ticks   []PlanTick
	Viewers []int64 // the people ticked on it, only for the maker
}

// PlanStore takes who is asking. Only the maker changes a plan: a line that is missing and one that is
// someone else's give the same ErrNotFound.
type PlanStore interface {
	// Plan gives the plan of the person with the id of, or ErrNotFound unless that is who is asking or
	// someone who ticked them. Its lines are in the order they were added.
	// With since, only the ticks of times due from that day on are read.
	Plan(ctx context.Context, person Person, of int64, since ...Date) (PersonPlan, error)
	// AddPlanLines adds all or none. An account the person may not see is ErrNotFound, as an unknown one;
	// a line with an account takes its currency. ErrBadLine for one that cannot be, ErrPlanFull past the limit.
	AddPlanLines(ctx context.Context, person Person, lines []PlanLine) (ids []string, err error)
	// ChangePlanLine puts l in place of the line with its ID, as AddPlanLines would take it, but empty words
	// keep the learned ones, and the account the line already names stays though it may no longer be seen.
	// found are the times the bank ticked off before the change: they stay ticked off, on the line's new days,
	// unless it now looks in another account or for money the other way.
	ChangePlanLine(ctx context.Context, person Person, l PlanLine, found ...PlanTick) error
	RemovePlanLine(ctx context.Context, person Person, id string) error
	// TickPlanLine says paid or not of one due time; a nil paid takes back what was said.
	// account and day are those of the payment the amount was picked from, or empty.
	TickPlanLine(ctx context.Context, person Person, line string, due Date, paid *bool, amount *Cents, account string, day Date) error
	// LearnWords keeps the bank's words for a line, by which later payments find it; empty words forget them.
	// due is the time whose tick teaches them: the line gets its words back when that tick is taken back or replaced.
	LearnWords(ctx context.Context, person Person, line, words string, due ...Date) error
	// SetPlanViewers ticks these people and no others; an unknown person or the maker is ErrNotFound. When was
	// is given and others are ticked by now, nothing changes and it is ErrChanged.
	SetPlanViewers(ctx context.Context, person Person, people []int64, was ...[]int64) error
	// SharedPlans gives the people whose plan the person asking is ticked on, of those that have a line.
	SharedPlans(ctx context.Context, person Person) ([]int64, error)
	// PlanOwners gives the people who have a plan.
	PlanOwners(ctx context.Context) ([]int64, error)
}
