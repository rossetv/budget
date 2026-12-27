package model

// TrendBy is the length of a bar in the trends.
type TrendBy string

const (
	TrendWeek  TrendBy = "week"
	TrendMonth TrendBy = "month"
)

// TrendBar is the spending of one week or month, with how it compares.
type TrendBar struct {
	Label string `json:"label"`
	First Date   `json:"first"`
	Last  Date   `json:"last"`
	Total Cents  `json:"total"`
	// SoFar says the period is not over; Over says the total passed Line.
	SoFar bool `json:"soFar"`
	Over  bool `json:"over"`
	// Line is the budget of the period (or its monthly equivalent), or for one category what Compare.Against is:
	// the average of the other whole, finished periods shown, so it differs from bar to bar. Null when there is none.
	Line *Cents `json:"line"`
	// LineShared says a budget line holds a share of a period's budget, or does not come out in whole cents.
	LineShared bool `json:"-"`
	// Every is the rhythm of the budget period a week bar stands for; empty for a month.
	Every   Length       `json:"-"`
	Compare TrendCompare `json:"compare"`
}

// TrendLineKind is what the line across the bars is.
type TrendLineKind string

const (
	LineBudget  TrendLineKind = "budget"
	LineAverage TrendLineKind = "average"
)

// TrendDiff is how one category stands against its average over the other whole, finished periods.
type TrendDiff struct {
	Category int64  `json:"category"`
	Name     string `json:"name"`
	Total    Cents  `json:"total"`
	Before   Cents  `json:"before"` // the average
	Diff     Cents  `json:"diff"`   // Total less Before
	Same     bool   `json:"same"`   // less than one whole unit apart
}

// TrendCompare sets one period against the budget (all spending) or the average of the other whole, finished
// periods (one category). Against is null when there is nothing to set it against.
type TrendCompare struct {
	Total   Cents       `json:"total"`
	Against *Cents      `json:"against"`
	Diff    Cents       `json:"diff"` // Total less Against
	Same    bool        `json:"same"` // less than one whole unit apart
	Top     []TrendDiff `json:"top"`  // the three largest categories of the period; none for one category
}

// TrendCategory is a spending category with spending in the range shown.
type TrendCategory struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Trends answers GET /api/trends.
type Trends struct {
	Currency   Currency        `json:"currency"`
	By         TrendBy         `json:"by"`
	Category   int64           `json:"category"` // 0 for all
	Line       TrendLineKind   `json:"line"`     // what each bar's Line is
	Bars       []TrendBar      `json:"bars"`     // oldest first
	Categories []TrendCategory `json:"categories"`
}
