package model

// LimitEvery is how long a category limit runs: a week is the budget period, a month is a calendar month.
type LimitEvery string

const (
	LimitWeek  LimitEvery = "week"
	LimitMonth LimitEvery = "month"
)

// CategoryLimit is what the household allows itself to spend in one category, in the account's currency.
type CategoryLimit struct {
	Category int64      `json:"category"` // Category.ID, a spending one
	Amount   Cents      `json:"amount"`   // above 0
	Every    LimitEvery `json:"every"`
}

// LimitState says how far a limit is used: ok under 80%, caution from 80% to 100%, over above 100%.
type LimitState string

const (
	LimitOK      LimitState = "ok"
	LimitCaution LimitState = "caution"
	LimitOver    LimitState = "over"
)

// LimitRow is a limit as the screen shows it, in the account's currency.
type LimitRow struct {
	Category int64      `json:"category"`
	Name     string     `json:"name"`
	Icon     string     `json:"icon"`
	Every    LimitEvery `json:"every"`
	Limit    Cents      `json:"limit"`
	Spent    Cents      `json:"spent"`
	Left     Cents      `json:"left"` // negative once over
	// Pace is where an even spend would be by today, as a fraction of the limit from 0 to 1.
	Pace float64 `json:"pace"`
	// Forecast is the spend expected by the last day at the pace so far; Over says it will pass the limit.
	// Early says too few days of the window have passed to forecast: Forecast is then 0 and Over false.
	Forecast Cents      `json:"forecast"`
	Over     bool       `json:"over"`
	Early    bool       `json:"early,omitempty"`
	State    LimitState `json:"state"`
	// Since is set when a member's look-back cuts the period short: spent counts only from that day.
	Since Date `json:"since,omitempty"`
	Last  Date `json:"last"` // the last day of the limit's period
}

// Limits answers GET /api/limits: every spending category, with its limit when it has one.
type Limits struct {
	Currency Currency   `json:"currency"`
	Rows     []LimitRow `json:"rows"`  // those with a limit
	Unset    []Unset    `json:"unset"` // spending categories with none
}

// Unset is a spending category with no limit, with what the household spent in it this calendar month.
type Unset struct {
	Category
	Spent Cents `json:"spent"`
}
