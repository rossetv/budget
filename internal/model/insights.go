package model

// InsightsAmount is an amount in the currency of the page. It is not exact when it was translated from the
// account's currency, holds only a share of a period's budget, or does not come out in whole cents: the page then
// shows it in whole units.
type InsightsAmount struct {
	Amount Cents `json:"amount"`
	Exact  bool  `json:"exact"`
}

// BucketState is how a day or a week of the range stands.
type BucketState string

const (
	BucketUnder   BucketState = "under"
	BucketOver    BucketState = "over"
	BucketCurrent BucketState = "current" // it holds today
	BucketFuture  BucketState = "future"
	BucketHidden  BucketState = "hidden" // the person may not see all of it
	BucketDone    BucketState = "done"   // finished, with no budget to measure it against
)

// InsightsBucket is one day, or one week of a month with only the days inside the month, both as a ring and as a bar.
// A hidden one carries no amount; a future one only its budget.
type InsightsBucket struct {
	InsightsSpan
	State  BucketState     `json:"state"`
	Spent  *InsightsAmount `json:"spent"`  // refunds taken off, so it can be below zero
	Budget *InsightsAmount `json:"budget"` // its own share of the budget; null where any of its days has none
	Over   *InsightsAmount `json:"over"`   // how much more than Budget was spent; null when not over
}

// InsightsStreak is the run of weeks under budget that ends with the last finished week.
type InsightsStreak struct {
	Weeks int `json:"weeks"`
	// Edge says the run has no over-budget week behind it and reached the start of what the person may count, so
	// it may be longer. Only a person with a look-back limit has it, whether or not anything older is stored.
	Edge bool `json:"edge"`
	// Best says an earlier run ended and no earlier run the person may see was as long. Never with Edge.
	Best bool `json:"best"`
}

// InsightsHero is the top of the page. For a week of a weekly budget, Spent, Budget and LeftOver are the week
// page's own: LeftOver is then its budget left, never below zero nor above the balance.
type InsightsHero struct {
	Spent  InsightsAmount  `json:"spent"`  // so far in the range, of the days the person may see
	Budget *InsightsAmount `json:"budget"` // of the whole range; null where any of its days has none, and when Hidden
	// LeftOver is Budget less Spent, below zero when over. Null without a budget, and when Hidden.
	LeftOver *InsightsAmount `json:"leftOver"`
	// Over is Spent less Budget when more was spent, else null.
	Over *InsightsAmount `json:"over"`
	// Hidden says part of the range is older than the person may see; the page then shows Spent.
	Hidden bool `json:"hidden"`
	// Since is the first day the person may see, only when Hidden.
	Since Date `json:"since,omitempty"`
	// LookBackHides says the look-back is why, rather than the tracking start.
	LookBackHides bool `json:"-"`
	// Average is spent per day so far (a week range) or per seven days (a month range); null before any day the
	// person may see has begun.
	Average *InsightsAmount `json:"average"`
}

// InsightsRecap is the last finished week.
type InsightsRecap struct {
	InsightsSpan
	// Currency is the page's, or the account's where a day of the week has no rate.
	Currency Currency         `json:"currency"`
	Spent    InsightsAmount   `json:"spent"`
	Budget   *InsightsAmount  `json:"budget"`
	LeftOver *InsightsAmount  `json:"leftOver"`
	Days     []InsightsBucket `json:"days"`
}

// Insights is the overview of a range: how it stands against the budget, day by day or week by week, and where
// the money went. Nothing in it is about any one person.
type Insights struct {
	Range    InsightsRange `json:"range"`
	Period   InsightsSpan  `json:"period"`
	Today    Date          `json:"today"`
	Currency Currency      `json:"currency"`
	Rate     *RateLine     `json:"rate"` // as PeriodPage.Rate
	Hero     InsightsHero  `json:"hero"`
	Unit     Length        `json:"unit"` // what each bucket is: a day or a week
	// Line is the regular budget of one bucket, today's share of it; null without a budget today.
	Line    *InsightsAmount  `json:"line"`
	Buckets []InsightsBucket `json:"buckets"`
	// Streak is null without a budget, and when the last finished week is not all the person may see.
	Streak *InsightsStreak `json:"streak"`
	Recap  *InsightsRecap  `json:"recap"` // null when the last finished week is not all the person may see
	Total  Cents           `json:"total"` // of everything spent in the range, refunds taken off
	Exact  bool            `json:"exact"` // false when the amounts were translated from the account's currency
	// Compared is the days each category's change and New are against: as many as the period has had so far, at
	// the start of the previous one. It is null where that is not all in the history the person may see, has no
	// exchange rate, or the person may see the current period only.
	Compared *InsightsSpan `json:"compared"`
	// The four that took most.
	Categories []InsightsCategory `json:"categories"`
	Places     []InsightsPlace    `json:"places"`
	// StreakByLookBack says that a streak with an edge ends at the look-back, not at the tracking start.
	StreakByLookBack bool `json:"-"`
}
