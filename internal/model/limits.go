package model

// LimitEvery is how long a category limit runs: a week or a calendar month.
type LimitEvery string

const (
	LimitWeek  LimitEvery = "week"  // the budget's period when that is a week, else Monday to Sunday
	LimitMonth LimitEvery = "month" // a calendar month
)

// CategoryLimit is what the household allows itself to spend in one category, in the account's currency.
type CategoryLimit struct {
	Category int64      `json:"category"` // Category.ID, a spending one
	Amount   Cents      `json:"amount"`   // above 0
	Every    LimitEvery `json:"every"`
}

// LimitInput is a limit as it is asked for. Amount is in the person's currency, and Currency, when given, is
// the code it was typed in: should it be read as another by now, it is ErrChanged.
type LimitInput struct {
	Amount   Cents      `json:"amount"`
	Every    LimitEvery `json:"every"`
	Currency string     `json:"currency"`
}

// LimitState says how far a limit is used: ok under 80%, caution from 80% to 100%, over above 100%.
type LimitState string

const (
	LimitOK      LimitState = "ok"
	LimitCaution LimitState = "caution"
	LimitOver    LimitState = "over"
)

// LimitRow is a limit as the screen shows it, in the currency of its Limits.
type LimitRow struct {
	Category int64      `json:"category"`
	Name     string     `json:"name"`
	Icon     string     `json:"icon"`
	Every    LimitEvery `json:"every"`
	Limit    Cents      `json:"limit"`
	Spent    Cents      `json:"spent"`
	// Left is negative once over. It is null when the person's look-back cuts the window, as what they may
	// see of the spending does not say what is left.
	Left *Cents `json:"left"`
	// Pace is where an even spend would be by today, as a fraction of the limit from 0 to 1.
	Pace float64 `json:"pace"`
	// Forecast is the spend expected by the last day at the pace so far; Over says it will pass the limit.
	// Early says too few days of the window have passed to forecast: Forecast is then 0 and Over false.
	// Neither is given when Left is null.
	Forecast Cents `json:"forecast"`
	Over     bool  `json:"over"`
	Early    bool  `json:"early,omitempty"`
	// State is absent when Left is null, unless what the person sees is already over the limit.
	State LimitState `json:"state,omitempty"`
	// Since is set when the tracking start or a look-back cuts the window: spent counts only from that day.
	Since Date  `json:"since,omitempty"`
	First Date  `json:"first"` // the first day of the limit's window
	Last  Date  `json:"last"`  // and its last
	Usual Usual `json:"usual"`
	// Own is there while the amounts are translated: the same ones in the account's currency.
	Own *LimitSums `json:"own,omitempty"`
}

// Usual is what was spent in a window of each length on average, over up to the last three whole ones the
// person may see, in the currency of the Limits. Null with no such window or an average of nothing or less. It
// only offers a figure for a limit.
type Usual struct {
	Week  *Cents `json:"week"`
	Month *Cents `json:"month"`
}

// LimitSums are a row's amounts in the account's currency.
type LimitSums struct {
	Limit    Cents  `json:"limit"`
	Spent    Cents  `json:"spent"`
	Left     *Cents `json:"left"`
	Forecast Cents  `json:"forecast"`
}

// Limits answers GET /api/limits: every spending category, with its limit when it has one.
type Limits struct {
	Currency Currency   `json:"currency"` // of the amounts: the person's, or the account's with no rate
	Rate     *RateLine  `json:"rate"`     // null when there is nothing to translate
	Rows     []LimitRow `json:"rows"`     // those with a limit
	Unset    []Unset    `json:"unset"`    // spending categories with none
}

// Unset is a spending category with no limit, with what the household spent in it this calendar month.
type Unset struct {
	Category
	Spent Cents `json:"spent"`
	// Since is set as LimitRow.Since is.
	Since Date  `json:"since,omitempty"`
	Usual Usual `json:"usual"`
	// Own is there while the amounts are translated.
	Own *UnsetSums `json:"own,omitempty"`
}

// UnsetSums is an Unset's amount in the account's currency.
type UnsetSums struct {
	Spent Cents `json:"spent"`
}
