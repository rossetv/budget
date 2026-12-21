package model

// TrendBy is the length of a bar in the trends.
type TrendBy string

const (
	TrendWeek  TrendBy = "week"
	TrendMonth TrendBy = "month"
)

// TrendBar is the spending of one week or month.
type TrendBar struct {
	Label string `json:"label"`
	First Date   `json:"first"`
	Last  Date   `json:"last"`
	Total Cents  `json:"total"`
	// SoFar says the period is not over; Over says the total passed the budget line.
	SoFar bool `json:"soFar"`
	Over  bool `json:"over"`
}

// TrendLineKind is what the line across the bars is.
type TrendLineKind string

const (
	LineBudget  TrendLineKind = "budget"
	LineAverage TrendLineKind = "average"
)

// TrendLine is drawn across the bars. Value is the budget of each period, or the average of finished ones.
type TrendLine struct {
	Kind  TrendLineKind `json:"kind"`
	Value Cents         `json:"value"`
}

// TrendDiff is how one category moved from the period before.
type TrendDiff struct {
	Category int64  `json:"category"`
	Name     string `json:"name"`
	Total    Cents  `json:"total"`
	Before   Cents  `json:"before"`
	Diff     Cents  `json:"diff"` // Total less Before
}

// TrendCompare sets the selected period against the one before it.
type TrendCompare struct {
	Index int         `json:"index"` // into Bars
	Total Cents       `json:"total"`
	Diff  Cents       `json:"diff"`
	Top   []TrendDiff `json:"top"` // the three categories that moved most
}

// Trends answers GET /api/trends.
type Trends struct {
	Currency Currency      `json:"currency"`
	By       TrendBy       `json:"by"`
	Category int64         `json:"category"` // 0 for all
	Bars     []TrendBar    `json:"bars"`     // oldest first
	Line     *TrendLine    `json:"line"`     // null when there is no budget and no finished period
	Compare  *TrendCompare `json:"compare"`  // null for a single bar
}
