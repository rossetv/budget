package model

// GoalState is how a goal is going, in a word.
type GoalState string

const (
	GoalOnTrack  GoalState = "on-track"
	GoalEarly    GoalState = "early"     // Off periods before its target
	GoalLate     GoalState = "late"      // Off periods after its target
	GoalOverDate GoalState = "over-date" // Off periods past a target already gone
	GoalSaving   GoalState = "saving"    // with no target
	GoalPaused   GoalState = "paused"
	GoalNoRoom   GoalState = "no-room" // set to save, but the next period takes nothing for it, so there is no finish
	GoalNoPlan   GoalState = "no-plan"
	GoalDone     GoalState = "done" // the price is saved
	GoalBought   GoalState = "bought"
)

// GoalSums are a goal's figures in the budget's currency. With the page's rate the page does the server's own
// sums from them, which amounts already translated and rounded would not give.
type GoalSums struct {
	Price  Cents `json:"price"`
	Saved  Cents `json:"saved"`
	Saving Cents `json:"saving"`
	Resume Cents `json:"resume"`
	Room   Cents `json:"room"`
}

// GoalPageSums are the page's own figures in the budget's currency, Leftover being the offer's, 0 for none.
type GoalPageSums struct {
	Budget   Cents `json:"budget"` // 0 without one
	Room     Cents `json:"room"`
	Extra    Cents `json:"extra"`
	Leftover Cents `json:"leftover"`
}

// GoalRow is a goal and its figures. Its amounts are in the person's currency, except those of a Dormant
// goal, which are in its own.
type GoalRow struct {
	ID int64 `json:"id"`
	GoalDetails
	Currency Currency  `json:"currency"` // of this row's amounts
	Dormant  bool      `json:"dormant"`  // in another currency than the budget: in no figure, and only to be removed
	Saved    Cents     `json:"saved"`    // the whole, whatever History shows
	Saving   Cents     `json:"saving"`   // each period from the next one, 0 for none
	From     Date      `json:"-"`        // the first day of the first period to save Saving, which may still wait for its transfer
	Resume   Cents     `json:"resume"`   // while paused, what it would save again
	Room     Cents     `json:"room"`     // the most it can be set to save each period
	Finish   Date      `json:"finish"`   // the first day of the period that completes it; empty without Saving
	Periods  int       `json:"periods"`  // until Finish
	State    GoalState `json:"state"`
	Off      int       `json:"off"`
	Ready    bool      `json:"ready"` // Extra could pay for the rest
	// Bought is empty also when the day is before what the person may see: State says whether it is bought.
	Bought   Date   `json:"bought"`
	Purchase string `json:"purchase"` // Purchase.ID, empty for none and for one the person may not see
	// PurchaseHidden says that it has one the person may not see, who can then neither replace it nor take it off.
	PurchaseHidden bool `json:"purchaseHidden"`
	// Presets are the amounts to start from for this goal, by its room and what remains of its price; empty where
	// none can be offered.
	Presets []GoalPreset `json:"presets"`
	// Suggested is a way to save for a goal with no saving yet, nil when there is none.
	Suggested *GoalOption `json:"suggested"`
	// Nearer is an amount each period that brings a finish more than five years off, Finish or Suggested's,
	// within five years: what meets the target, else the balanced preset, else the least that does; 0 when it is
	// not so far off or no amount within Room does.
	Nearer Cents `json:"nearer"`
	// History is the latest entries, newest first, and only as far back as the person may see. MoreHistory says
	// that they may see older ones, which GoalHistory has too.
	History     []GoalEntry `json:"history"`
	MoreHistory bool        `json:"moreHistory"`
	// Own is there while this row's amounts are translated.
	Own *GoalSums `json:"own,omitempty"`
}

// GoalEntry is a GoalMove as shown.
type GoalEntry struct {
	Day    Date         `json:"day"`
	Kind   GoalMoveKind `json:"kind"`
	Amount Cents        `json:"amount"`
	Person int64        `json:"person"` // 0 for the app itself or someone since removed
	Name   string       `json:"name"`
	Every  Length       `json:"every,omitempty"` // of the period it was saved from, for MoveSaved only
}

// GoalHistory is the whole of a goal's history, newest first, as far back as the person may see.
type GoalHistory struct {
	Currency Currency    `json:"currency"` // of the amounts, as GoalRow.Currency
	History  []GoalEntry `json:"history"`
}

// GoalPresetKind names one of the amounts offered to start from.
type GoalPresetKind string

const (
	PresetEasy     GoalPresetKind = "easy"
	PresetBalanced GoalPresetKind = "balanced"
	PresetFast     GoalPresetKind = "fast"
)

// GoalPreset is an amount each period to start from.
type GoalPreset struct {
	Kind   GoalPresetKind `json:"kind"`
	Amount Cents          `json:"amount"`
}

// GoalLeftover is what the last period left, offered once to a goal.
type GoalLeftover struct {
	Amount Cents `json:"amount"`
	First  Date  `json:"first"`
	Last   Date  `json:"last"`
}

// GoalsPage answers GET /api/goals.
type GoalsPage struct {
	Currency   Currency   `json:"currency"`
	Rate       *RateLine  `json:"rate"`
	Me         int64      `json:"me"`
	People     []Face     `json:"people"`
	Categories []Category `json:"categories"`
	Today      Date       `json:"today"`
	Every      Length     `json:"every"` // of the period that begins on First
	First      Date       `json:"first"` // the first day saving can start
	// Then is where each of the two periods after First begins, from which the page dates a finish.
	Then   [2]Date `json:"then"`
	Budget *Cents  `json:"budget"` // the whole of that period's, of which saving may take all; null without one
	// NextBudget is what can be spent of the very next period's budget once goals have taken from it; null without one.
	NextBudget *Cents        `json:"nextBudget,omitempty"`
	NextWhole  *Cents        `json:"-"`     // the budget that NextBudget is what is left of
	Extra      Cents         `json:"extra"` // negative while the balance is below what is saved
	Saved      Cents         `json:"saved"`
	Saving     Cents         `json:"saving"` // what all goals save each period from the next one
	Room       Cents         `json:"room"`   // the most a new goal can save each period
	Presets    []GoalPreset  `json:"presets"`
	Leftover   *GoalLeftover `json:"leftover"`
	Waiting    bool          `json:"waiting"` // a leftover waits, or Extra could pay for a goal
	Goals      []GoalRow     `json:"goals"`
	// Own is there while the amounts are translated, at Rate: a typed amount is divided by it.
	Own *GoalPageSums `json:"own,omitempty"`
}

// GoalPlanAsk asks how a thing could be saved for. Target and Amount are optional.
type GoalPlanAsk struct {
	Name   string `json:"name"`
	Price  Cents  `json:"price"`
	Target Date   `json:"target"`
	Amount Cents  `json:"amount"`
}

// GoalOption is one way to save: an amount each period and where it leads.
type GoalOption struct {
	Kind    GoalPresetKind `json:"kind"` // empty for the one worked out from a given amount or date
	Amount  Cents          `json:"amount"`
	Periods int            `json:"periods"`
	Finish  Date           `json:"finish"`
}

// GoalSuggestion answers a GoalPlanAsk.
type GoalSuggestion struct {
	Currency Currency     `json:"currency"`
	Category int64        `json:"category"` // guessed from the name, 0 for no clear guess
	Every    Length       `json:"every"`
	First    Date         `json:"first"`  // the first day saving could start
	Budget   *Cents       `json:"budget"` // as GoalsPage.Budget
	Room     Cents        `json:"room"`
	Extra    Cents        `json:"extra"`
	BuyNow   bool         `json:"buyNow"` // Extra covers the price
	Options  []GoalOption `json:"options"`
}

// The Currency of the inputs below is the code the amounts were typed in: should they be read as another by now, it
// is ErrChanged and nothing changes. Empty takes them as they come.

// NewGoal adds a goal. A Category of 0 is guessed from the name, and no Owners means whoever adds it.
type NewGoal struct {
	GoalDetails
	Saving   Cents  `json:"saving"` // each period from the next one, 0 for none
	First    Cents  `json:"first"`  // put in at once from Extra
	Currency string `json:"currency"`
	Token    string `json:"token"`
}

// GoalEdit changes a goal's details, unless they are no longer as Was.
type GoalEdit struct {
	GoalDetails
	Was GoalDetails `json:"was"`
	// WasSaved is GoalRow's Saved as the Was of the inputs below, in the budget's currency. It is compared only where
	// the new price gives money back.
	WasSaved *Cents `json:"wasSaved,omitempty"`
	Currency string `json:"currency"`
	Token    string `json:"token"`
}

// The Was of the inputs below is what the person was shown when they chose, its amounts in the budget's currency: a
// row's Own, or the row's own figures without one. Should it be otherwise by now, it is ErrChanged and nothing
// changes, unless the goal already stands as asked, as it does for a retry. Without one nothing is compared.

// GoalSavingWas is GoalRow's Target, Saving and Resume.
type GoalSavingWas struct {
	Target Date  `json:"target"`
	Saving Cents `json:"saving"`
	Resume Cents `json:"resume"`
}

// GoalSavingInput starts, changes, pauses and resumes saving, from the next period. A nil field stays.
type GoalSavingInput struct {
	Was    *GoalSavingWas `json:"was"`
	Amount *Cents         `json:"amount"` // 0 turns it off
	Target *Date          `json:"target"` // empty clears it
	Paused *bool          `json:"paused"`
	// Currency is of Amount.
	Currency string `json:"currency"`
	Token    string `json:"token"`
}

// GoalBoughtWas is GoalRow's State, of which only whether it was bought counts, and Purchase.
type GoalBoughtWas struct {
	State    GoalState `json:"state"`
	Purchase string    `json:"purchase"`
}

// GoalBoughtInput marks a goal bought, or gives one already bought another purchase or none.
type GoalBoughtInput struct {
	Purchase string         `json:"purchase"` // Purchase.ID, empty for none
	Was      *GoalBoughtWas `json:"was"`
	Token    string         `json:"token"`
}

// GoalRemovedWas is GoalRow's Saved, what the person was told goes back to Extra.
type GoalRemovedWas struct {
	Saved Cents `json:"saved"`
}

// GoalRemoval takes a goal away, whatever it holds without a Was.
type GoalRemoval struct {
	Was   *GoalRemovedWas `json:"was"`
	Token string          `json:"token"`
}

// GoalMoneyKind is what a person asks to do with a goal's money.
type GoalMoneyKind string

const (
	AskPutIn    GoalMoneyKind = "put-in"
	AskLeftover GoalMoneyKind = "leftover"
	AskTakeOut  GoalMoneyKind = "take-out"
)

// GoalMoneyInput moves money by hand. Amount is above 0 whichever way it goes.
type GoalMoneyInput struct {
	Kind     GoalMoneyKind `json:"kind"`
	Amount   Cents         `json:"amount"`
	Currency string        `json:"currency"`
	Token    string        `json:"token"`
}

// GoalChange is a goal before and after an action: Before is nil for one added, After for one removed.
type GoalChange struct {
	*GoalTry          // of an action sent with a token, also where it is refused
	Before   *GoalRow `json:"before"`
	After    *GoalRow `json:"after"`
	// Back is what a change of price returned to Extra, being more than the goal now costs, in the person's currency.
	Back Cents `json:"back,omitempty"`
}
