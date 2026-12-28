package mcp

import (
	"context"
	"fmt"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

// noMerchantKey is the key of the place for purchases that name no merchant, as model.InsightsPlace has it.
const noMerchantKey = "NO-MERCHANT"

func (t *tools) insightReads(s *sdk.Server) {
	read(s, "spending_overview", "How the current week or calendar month is going, exactly as the app's Trends page shows it: use it, rather than get_budget, for \"how is my week going?\" or \"how is this month?\" (get_budget gives the balance and the budget's own period). range week is the budget's own week when the budget runs by the week, else Monday to Sunday. It gives spent, the budget of the whole range (every budget here is less what goals save from it), leftOver (the budget less what was spent; in the week of a weekly budget, and in a month that is itself the budget's period, it is what the home page says is left, never below zero and never more than the account holds beyond what is saved in goals, so it can be less than that difference, and when more was spent, over says by how much), the average per day (week) or per week (month), each day or week in buckets with its state (under, over, current, future, hidden or done), what was spent, its share of the budget and how far over it is (hidden: this person may not see all of it; done: finished, with no budget to measure it against), budgetLine (the budget of one such day or week today), the streak of weeks under budget (atLeast: it may be longer than weeks; best: an earlier run has ended and none this person may see was as long), and a recap of the last finished week, which has its own currency. With date it adds that day: its total, its share of the budget, what is left of that share (below zero when over) and its purchases.", t.overview)
	read(s, "spending_breakdown", "Where the money of the current week or calendar month went, ranked, exactly as the app's Trends page lists it: use it, rather than spending_totals (which is for any days you choose), for the week or month as the page has it. by category gives each category's amount, share of the money spent (from 0 to 1; null for a category that refunds left below zero: call that a refund), change (whole percent against compared, which is as many days at the start of the previous week or month: name those days; absent when there is nothing to compare with or those days had under a tenth as much), new (true when nothing of it was bought in those days) and trend (its amount in each of weeks, null where the week has not come, or is over and was cut by the tracking start; weeks leaves out those before this person may see anything, and part marks the one their look-back begins inside: say their look-back begins inside this week, so it may not be all of it). by place gives each place's amount, share (as a category's), visits (purchases that cost money) and trend. hidden says only part of the range is counted. For the purchases behind a row, call find_purchases with from and to set to first and last, excluded false, and the row's id as category_id (uncategorised true for id 0), its merchant as merchant, or no_merchant true for the place without a name; then leave out the rows whose as is income, which are money coming in and no part of the row.", t.breakdown)
}

// figureOf marks an amount of the page that is translated or holds only a share of a budget.
func figureOf(c model.Cents, cur model.Currency, exact bool) money {
	m := amount(c, cur)
	m.Approximate = !exact
	return m
}

func figure(a *model.InsightsAmount, cur model.Currency) *money {
	if a == nil {
		return nil
	}
	m := figureOf(a.Amount, cur, a.Exact)
	return &m
}

// pageRate is rateOf for an answer whose amounts have no inAccount.
func pageRate(line *model.RateLine) *rate {
	r := rateOf(line)
	if r != nil && r.fact != "" {
		r.Said = r.fact + " The translated amounts are marked approximate."
	}
	return r
}

func rateSaid(r *rate) string {
	if r == nil {
		return ""
	}
	return " " + r.Said
}

// lookBackWords is how a limited look-back is named to the person, and whether it is the current period only.
// A limit it does not know is the shortest, as the view has it.
func lookBackWords(l model.LookBack) (words string, currentOnly bool) {
	switch l {
	case model.LookBackEverything:
		return "", false
	case model.LookBackMonth:
		return "one month", false
	case model.LookBackQuarter:
		return "three months", false
	case model.LookBackYear:
		return "one year", false
	}
	return "the current period only", true
}

type overviewIn struct {
	Range string `json:"range" jsonschema:"week or month"`
	Date  string `json:"date,omitempty" jsonschema:"also give this day, YYYY-MM-DD, today or earlier"`
}

type bucket struct {
	First  model.Date        `json:"first"`
	Last   model.Date        `json:"last"`
	State  model.BucketState `json:"state"`
	Spent  *money            `json:"spent"`
	Budget *money            `json:"budget"`
	Over   *money            `json:"over"`
}

func bucketsOf(bs []model.InsightsBucket, cur model.Currency) []bucket {
	out := []bucket{}
	for _, b := range bs {
		out = append(out, bucket{First: b.First, Last: b.Last, State: b.State,
			Spent: figure(b.Spent, cur), Budget: figure(b.Budget, cur), Over: figure(b.Over, cur)})
	}
	return out
}

type streak struct {
	Weeks   int  `json:"weeks"`
	AtLeast bool `json:"atLeast"`
	Best    bool `json:"best"`
}

type recap struct {
	First    model.Date `json:"first"`
	Last     model.Date `json:"last"`
	Currency string     `json:"currency"`
	Spent    money      `json:"spent"`
	Budget   *money     `json:"budget"`
	LeftOver *money     `json:"leftOver"`
	Days     []bucket   `json:"days"`
}

type overviewDay struct {
	Date      model.Date    `json:"date"`
	Currency  string        `json:"currency"`
	Total     money         `json:"total"`
	Budget    *money        `json:"budget"` // the day's share; null without a budget
	Left      *money        `json:"left"`
	Rate      *rate         `json:"rate,omitempty"`
	Purchases []dayPurchase `json:"purchases"`
}

type dayPurchase struct {
	ID         string       `json:"id"`
	Time       string       `json:"time,omitempty"`
	Amount     money        `json:"amount"`
	CategoryID int64        `json:"categoryId"`
	Untrusted  dayNamesText `json:"untrusted"`
}

type dayNamesText struct {
	Name     string `json:"name"`
	Category string `json:"category"`
}

type overview struct {
	Range    model.InsightsRange `json:"range"`
	First    model.Date          `json:"first"`
	Last     model.Date          `json:"last"`
	Today    model.Date          `json:"today"`
	Currency string              `json:"currency"`
	Rate     *rate               `json:"rate,omitempty"`
	Spent    money               `json:"spent"`
	Budget   *money              `json:"budget"`
	LeftOver *money              `json:"leftOver"`
	Over     *money              `json:"over"`
	// Hidden says part of the range cannot be counted for this person, so there is only what was spent.
	Hidden  bool         `json:"hidden"`
	Average *money       `json:"average"`
	Unit    model.Length `json:"unit"` // what each bucket is, and what average is per
	// BudgetLine is the budget of one bucket today.
	BudgetLine *money       `json:"budgetLine"`
	Buckets    []bucket     `json:"buckets"`
	Streak     *streak      `json:"streak"`
	Recap      *recap       `json:"recap"`
	Day        *overviewDay `json:"day,omitempty"`
}

func rangeOf(s string) (model.InsightsRange, error) {
	if r := model.InsightsRange(s); r == model.InsightsWeek || r == model.InsightsMonth {
		return r, nil
	}
	return "", badInput{"range", "range is week or month."}
}

func (t *tools) overview(ctx context.Context, in overviewIn) (any, string, error) {
	rng, err := rangeOf(in.Range)
	if err != nil {
		return nil, "", err
	}
	date, err := optionalDate("date", in.Date)
	if err != nil {
		return nil, "", err
	}
	page, err := t.view.Insights(ctx, t.me, rng)
	if err != nil {
		return nil, "", err
	}
	if page.Currency.Code == "" {
		return noFigures("buckets")
	}
	if date > page.Today {
		return nil, "", badInput{"date", "date is after today."}
	}
	cur, hero := page.Currency, page.Hero
	out := overview{Range: rng, First: page.Period.First, Last: page.Period.Last, Today: page.Today, Currency: cur.Code,
		Rate: pageRate(page.Rate), Spent: figureOf(hero.Spent.Amount, cur, hero.Spent.Exact), Budget: figure(hero.Budget, cur),
		LeftOver: figure(hero.LeftOver, cur), Over: figure(hero.Over, cur), Hidden: hero.Hidden, Average: figure(hero.Average, cur),
		Unit: page.Unit, BudgetLine: figure(page.Line, cur), Buckets: bucketsOf(page.Buckets, cur)}
	if s := page.Streak; s != nil {
		out.Streak = &streak{Weeks: s.Weeks, AtLeast: s.Edge, Best: s.Best}
	}
	if r := page.Recap; r != nil {
		out.Recap = &recap{First: r.First, Last: r.Last, Currency: r.Currency.Code,
			Spent: figureOf(r.Spent.Amount, r.Currency, r.Spent.Exact), Budget: figure(r.Budget, r.Currency),
			LeftOver: figure(r.LeftOver, r.Currency), Days: bucketsOf(r.Days, r.Currency)}
	}
	said := fmt.Sprintf("This %s, %s to %s: %s spent", rng, out.First, out.Last, out.Spent)
	if out.Budget != nil {
		said += fmt.Sprintf(" of a budget of %s, %s left over", out.Budget, out.LeftOver)
	}
	if out.Over != nil {
		said += fmt.Sprintf(", %s over budget", out.Over)
	}
	said += "."
	words, currentOnly := lookBackWords(t.me.LookBack)
	switch {
	case hero.Hidden:
		said += t.partly(rng, hero.LookBackHides) + ", so only what was spent is given."
	case out.Budget == nil:
		said += " There is no budget for all of this " + string(rng) + "."
	}
	switch {
	case currentOnly:
		said += " There is no streak or recap: this person can look back at " + words + "."
	case out.Streak != nil && out.Streak.AtLeast:
		said += fmt.Sprintf(" Under budget for at least %s in a row", plural(out.Streak.Weeks, "week"))
		if page.StreakByLookBack {
			said += "; this person can look back " + words
		}
		said += "."
	}
	if out.Recap != nil && out.Recap.Currency != out.Currency {
		said += " The recap is in " + out.Recap.Currency + ", as a day of that week has no exchange rate."
	}
	if date != "" {
		if out.Day, err = t.overviewDay(ctx, date); err != nil {
			return nil, "", err
		}
		said += fmt.Sprintf(" On %s, %s spent in %s.", date, out.Day.Total, plural(len(out.Day.Purchases), "purchase"))
	}
	return out, said + rateSaid(out.Rate), nil
}

// partly starts the sentence on a range counted only in part, naming the look-back only when it is why.
func (t *tools) partly(rng model.InsightsRange, lookBack bool) string {
	if lookBack {
		words, _ := lookBackWords(t.me.LookBack)
		return " Part of this " + string(rng) + " is hidden: this person can look back at " + words
	}
	return " Only part of this " + string(rng) + " can be counted"
}

func (t *tools) overviewDay(ctx context.Context, date model.Date) (*overviewDay, error) {
	d, err := t.view.InsightsDay(ctx, t.me, date)
	if err != nil {
		return nil, err
	}
	cur := d.Currency
	out := &overviewDay{Date: d.Date, Currency: cur.Code, Total: figureOf(d.Total, cur, d.Exact), Rate: pageRate(d.Rate), Purchases: []dayPurchase{}}
	if d.Budget != nil {
		budget, left := figureOf(*d.Budget, cur, d.BudgetExact), figureOf(*d.Left, cur, d.BudgetExact && d.Exact)
		out.Budget, out.Left = &budget, &left
	}
	for _, p := range d.Purchases {
		out.Purchases = append(out.Purchases, dayPurchase{ID: p.ID, Time: p.Time, Amount: figureOf(p.Amount, cur, d.Exact),
			CategoryID: p.CategoryID, Untrusted: dayNamesText{Name: shortened(p.Name), Category: shortened(p.Category)}})
	}
	return out, nil
}

type breakdownIn struct {
	Range string `json:"range" jsonschema:"week or month"`
	By    string `json:"by" jsonschema:"category or place"`
}

type rankedCategory struct {
	ID        int64        `json:"id"`
	Icon      string       `json:"icon"`
	Amount    money        `json:"amount"`
	Share     *float64     `json:"share"` // of the money spent, from 0 to 1; null for a refund
	Change    *int         `json:"change,omitempty"`
	New       bool         `json:"new,omitempty"`
	Trend     []*money     `json:"trend"`
	Untrusted categoryName `json:"untrusted"`
}

type rankedPlace struct {
	Amount     money     `json:"amount"`
	Share      *float64  `json:"share"`
	Visits     int       `json:"visits"`
	NoMerchant bool      `json:"noMerchant,omitempty"` // the purchases that name no merchant
	Trend      []*money  `json:"trend"`
	Untrusted  placeText `json:"untrusted"`
}

type placeText struct {
	Name     string `json:"name"`
	Merchant string `json:"merchant"` // what find_purchases takes as merchant; empty with noMerchant
}

type span struct {
	First model.Date `json:"first"`
	Last  model.Date `json:"last"`
	Part  bool       `json:"part,omitempty"` // the look-back begins inside this week
}

type breakdown struct {
	Range      model.InsightsRange `json:"range"`
	By         string              `json:"by"`
	First      model.Date          `json:"first"`
	Last       model.Date          `json:"last"`
	Currency   string              `json:"currency"`
	Rate       *rate               `json:"rate,omitempty"`
	Total      money               `json:"total"`
	All        int                 `json:"all"` // how many rows there are, not only those listed
	Hidden     bool                `json:"hidden"`
	Weeks      []span              `json:"weeks,omitempty"`
	Compared   *span               `json:"compared,omitempty"` // the earlier days change and new are against
	Categories []rankedCategory    `json:"categories,omitempty"`
	Places     []rankedPlace       `json:"places,omitempty"`
}

func (t *tools) breakdown(ctx context.Context, in breakdownIn) (any, string, error) {
	rng, err := rangeOf(in.Range)
	if err != nil {
		return nil, "", err
	}
	switch in.By {
	case "category":
		return t.byCategory(ctx, rng)
	case "place":
		return t.byPlace(ctx, rng)
	}
	return nil, "", badInput{"by", "by is category or place."}
}

func breakdownOf(rng model.InsightsRange, by string, p model.InsightsSpan, total model.Cents, cur model.Currency, exact bool, line *model.RateLine) breakdown {
	return breakdown{Range: rng, By: by, First: p.First, Last: p.Last, Currency: cur.Code, Rate: pageRate(line), Total: figureOf(total, cur, exact)}
}

func (b breakdown) said(listed int, noun string) string {
	said := fmt.Sprintf("This %s, %s to %s: %s in all, in %s.", b.Range, b.First, b.Last, b.Total, plural(b.All, noun))
	if listed < b.All {
		said += fmt.Sprintf(" The biggest %d are listed; the total is of all of them.", listed)
	}
	return said + rateSaid(b.Rate)
}

func (t *tools) byCategory(ctx context.Context, rng model.InsightsRange) (any, string, error) {
	page, err := t.view.InsightsCategories(ctx, t.me, rng)
	if err != nil {
		return nil, "", err
	}
	cur := page.Currency
	if cur.Code == "" {
		return noFigures("categories")
	}
	out := breakdownOf(rng, "category", page.Period, page.Total, cur, page.Exact, page.Rate)
	out.All, out.Hidden = len(page.Categories), page.Hidden
	out.Weeks = spansOf(page.Weeks)
	if c := page.Compared; c != nil {
		out.Compared = &span{First: c.First, Last: c.Last}
	}
	for _, c := range page.Categories[:min(out.All, maxRows)] {
		row := rankedCategory{ID: c.ID, Icon: c.Icon, Amount: figureOf(c.Amount, cur, page.Exact), Share: c.Share, Change: c.Change, New: c.New,
			Trend: trendOf(c.Trend, cur, page.Exact), Untrusted: categoryName{shortened(c.Name)}}
		out.Categories = append(out.Categories, row)
	}
	said := out.said(len(out.Categories), "category")
	if page.Hidden {
		said += t.partly(rng, page.LookBackHides) + "."
	}
	return out, said + t.noChange(page), nil
}

func spansOf(weeks []model.InsightsWeekSpan) []span {
	var out []span
	for _, w := range weeks {
		out = append(out, span{w.First, w.Last, w.Part})
	}
	return out
}

func trendOf(weekly []*model.Cents, cur model.Currency, exact bool) []*money {
	out := make([]*money, len(weekly))
	for i, v := range weekly {
		if v != nil {
			m := figureOf(*v, cur, exact)
			out[i] = &m
		}
	}
	return out
}

// noChange says what a change against the previous period needs, where the look-back may be why none is there. It
// does not say which of the two it is: that would turn on what is stored.
func (t *tools) noChange(page model.InsightsCategories) string {
	words, currentOnly := lookBackWords(t.me.LookBack)
	switch {
	case currentOnly:
		return " There is no change or weekly trend: this person can look back at " + words + "."
	case !page.ChangeByLookBack || len(page.Categories) == 0 ||
		slices.ContainsFunc(page.Categories, func(c model.InsightsCategoryRow) bool { return c.Change != nil }):
		return ""
	}
	last := "last " + string(page.Range)
	return " No category has a change against " + last + ": a change needs the same days of " + last +
		" to be all within what this person can see, with spending of that category in them. This person can look back " + words + "."
}

func (t *tools) byPlace(ctx context.Context, rng model.InsightsRange) (any, string, error) {
	page, err := t.view.InsightsPlaces(ctx, t.me, rng)
	if err != nil {
		return nil, "", err
	}
	cur := page.Currency
	if cur.Code == "" {
		return noFigures("places")
	}
	out := breakdownOf(rng, "place", page.Period, page.Total, cur, page.Exact, page.Rate)
	out.All, out.Hidden, out.Weeks = len(page.Places), page.Hidden, spansOf(page.Weeks)
	for _, p := range page.Places[:min(out.All, maxRows)] {
		row := rankedPlace{Amount: figureOf(p.Amount, cur, page.Exact), Share: p.Share, Visits: p.Visits,
			Trend: trendOf(p.Trend, cur, page.Exact), Untrusted: placeText{Name: shortened(p.Name), Merchant: shortened(p.Key)}}
		if p.Key == noMerchantKey {
			row.NoMerchant, row.Untrusted.Merchant = true, ""
		}
		out.Places = append(out.Places, row)
	}
	said := out.said(len(out.Places), "place")
	if page.Hidden {
		said += t.partly(rng, page.LookBackHides) + "."
	}
	if words, currentOnly := lookBackWords(t.me.LookBack); currentOnly {
		said += " There is no weekly trend: this person can look back at " + words + "."
	}
	return out, said, nil
}
