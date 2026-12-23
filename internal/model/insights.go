package model

// InsightsAmount is an amount in the currency of the page. It is not exact when it was translated from the
// account's currency, or comes from a share of a budget that does not come out in whole cents: the page then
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

// InsightsStreak is the run of Monday to Sunday weeks under budget that ends with the last finished week.
type InsightsStreak struct {
	Weeks int `json:"weeks"`
	// Edge says the run has no over-budget week behind it and reached the start of what the person may count, so
	// it may be longer. Only a person with a look-back limit has it, whether or not anything older is stored.
	Edge bool `json:"edge"`
	// Best says an earlier run ended and no earlier run the person may see was as long. Never with Edge.
	Best bool `json:"best"`
}

// InsightsHero is the top of the page.
type InsightsHero struct {
	Spent  InsightsAmount  `json:"spent"`  // so far in the range, of the days the person may see
	Budget *InsightsAmount `json:"budget"` // of the whole range; null where any of its days has none, and when Hidden
	// LeftOver is Budget less Spent, below zero when over. Null without a budget, and when Hidden.
	LeftOver *InsightsAmount `json:"leftOver"`
	// Hidden says part of the range is older than the person may see; the page then shows Spent.
	Hidden bool `json:"hidden"`
	// Average is spent per day so far (a week range) or per seven days (a month range); null before any day the
	// person may see has begun.
	Average *InsightsAmount `json:"average"`
}

// InsightsRecap is the last finished Monday to Sunday week.
type InsightsRecap struct {
	InsightsSpan
	Spent    InsightsAmount   `json:"spent"`
	Budget   *InsightsAmount  `json:"budget"`
	LeftOver *InsightsAmount  `json:"leftOver"`
	Days     []InsightsBucket `json:"days"`
}

// Insights is the overview of a range: how it stands against the budget, day by day or week by week. Nothing in
// it is about any one person.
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
}
