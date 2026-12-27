package model

import "errors"

// ErrInsightsRange is for a range that is neither InsightsWeek nor InsightsMonth.
var ErrInsightsRange = errors.New("not a range of the insights page")

// InsightsRange is the stretch the insights page looks at: the current week (the budget period when the budget
// runs by the week, else Monday to Sunday) or the current calendar month.
type InsightsRange string

const (
	InsightsWeek  InsightsRange = "week"
	InsightsMonth InsightsRange = "month"
)

// InsightsSpan is a stretch of days, first and last included.
type InsightsSpan struct {
	First Date `json:"first"`
	Last  Date `json:"last"`
}

// InsightsWeekSpan is one week of a trend. Part says the person's look-back begins inside it.
type InsightsWeekSpan struct {
	InsightsSpan
	Part bool `json:"part,omitempty"`
}

// InsightsCategory is a category's spending in the range. Uncategorised has ID 0, name "Uncategorised" and the
// icon "tag". Refunds are netted, so Amount may be negative.
type InsightsCategory struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Icon   string `json:"icon"`
	Amount Cents  `json:"amount"`
	// Change is the whole percent the days so far differ by from the days the answer's Compared names. It is absent
	// where there is nothing compared, where those days' spending is nothing or under a tenth of this, and where New.
	Change *int `json:"change,omitempty"`
	// New says money was spent here so far and nothing was bought in the days compared with.
	New bool `json:"new,omitempty"`
}

// InsightsCategoryRow is a category of the full list.
type InsightsCategoryRow struct {
	InsightsCategory
	// Share is of what the categories with money spent add up to, from 0 to 1; null for one that refunds left below
	// zero, whose Amount says so.
	Share *float64 `json:"share"`
	// Trend is the amount of each of the list's weeks; null where the week has not come or the tracking start cuts it.
	Trend []*Cents `json:"trend"`
}

// InsightsPlace is a place, by the key all of its spellings share (MerchantKey). Purchases that name no merchant are
// one place with an empty name and the key "NO-MERCHANT".
type InsightsPlace struct {
	Key     string `json:"key"`
	Initial string `json:"initial"`
	Name    string `json:"name"`
	Amount  Cents  `json:"amount"`
	Visits  int    `json:"visits"` // purchases that cost money; a refund is not a visit
}

// InsightsPlaceRow is a place of the full list, the lead one first.
type InsightsPlaceRow struct {
	InsightsPlace
	Share *float64 `json:"share"` // as a category's
	// Trend is as a category's. The page does not list it, so it is not sent there.
	Trend []*Cents `json:"-"`
}

// InsightsCategories is every category of the range, the largest first.
type InsightsCategories struct {
	Range    InsightsRange `json:"range"`
	Period   InsightsSpan  `json:"period"`
	Total    Cents         `json:"total"`
	Currency Currency      `json:"currency"`
	Exact    bool          `json:"exact"`
	Rate     *RateLine     `json:"rate"`
	// Weeks is what each Trend value stands for. Weeks before the person may see anything are left out, and all of
	// them for a person who may see the current period only.
	Weeks      []InsightsWeekSpan    `json:"weeks"`
	Categories []InsightsCategoryRow `json:"categories"`
	Compared   *InsightsSpan         `json:"compared"` // as Insights.Compared
	// Hidden and LookBackHides are as in InsightsHero.
	Hidden        bool `json:"-"`
	LookBackHides bool `json:"-"`
	// ChangeByLookBack says the look-back begins after the previous period does, whatever is stored.
	ChangeByLookBack bool `json:"-"`
}

// InsightsPlaces is every place of the range, the largest first.
type InsightsPlaces struct {
	Range    InsightsRange      `json:"range"`
	Period   InsightsSpan       `json:"period"`
	Total    Cents              `json:"total"`
	Currency Currency           `json:"currency"`
	Exact    bool               `json:"exact"`
	Rate     *RateLine          `json:"rate"`
	Places   []InsightsPlaceRow `json:"places"`
	Weeks    []InsightsWeekSpan `json:"-"` // what each Trend value stands for
	// Hidden and LookBackHides are as in InsightsHero.
	Hidden        bool `json:"-"`
	LookBackHides bool `json:"-"`
}

// InsightsPurchase is one row of a purchases sheet. It never says who paid.
type InsightsPurchase struct {
	ID         string `json:"id"` // Purchase.ID
	Initial    string `json:"initial"`
	Name       string `json:"name"`
	Time       string `json:"time,omitempty"` // as 15:04; empty when the bank gives none
	Category   string `json:"category"`       // "Uncategorised" for none
	CategoryID int64  `json:"categoryId"`
	Amount     Cents  `json:"amount"`
}

// InsightsDayGroup is the purchases of one day, newest first.
type InsightsDayGroup struct {
	Date      Date               `json:"date"`
	Total     Cents              `json:"total"`
	Purchases []InsightsPurchase `json:"purchases"`
}

// InsightsBar is a week of a strip; Amount is null where the week has not come or the tracking start cuts it.
type InsightsBar struct {
	InsightsWeekSpan
	Amount *Cents `json:"amount"`
}

// InsightsPurchases is what a category or a place took in the range.
type InsightsPurchases struct {
	Range    InsightsRange      `json:"range"`
	Period   InsightsSpan       `json:"period"`
	Kind     string             `json:"kind"` // "category" or "place"
	Key      string             `json:"key"`  // the category's id or the place's key
	Name     string             `json:"name"`
	Icon     string             `json:"icon,omitempty"`     // a category's
	Initial  string             `json:"initial,omitempty"`  // a place's
	Category string             `json:"category,omitempty"` // the category most of a place's purchases are in
	Total    Cents              `json:"total"`
	Visits   int                `json:"visits"`
	Currency Currency           `json:"currency"`
	Exact    bool               `json:"exact"`
	Rate     *RateLine          `json:"rate"`
	Weeks    []InsightsBar      `json:"weeks"`
	Days     []InsightsDayGroup `json:"days"` // newest first
}

// InsightsDay is one day's purchases; with none spent, Purchases is empty.
type InsightsDay struct {
	InsightsDayGroup
	Currency Currency  `json:"currency"`
	Exact    bool      `json:"exact"`
	Rate     *RateLine `json:"rate"`
	// Budget is the day's share of the budget of the period it falls in, and Left what is left of it after
	// the day's purchases, below zero when over. Both are absent when the household has no budget then.
	Budget      *Cents `json:"budget,omitempty"`
	Left        *Cents `json:"left,omitempty"`
	BudgetExact bool   `json:"budgetExact"` // false when the share is a rounded division
}
