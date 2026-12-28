package view

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/rossetv/budget/internal/model"
)

const (
	topRows            = 4
	insightsTrendWeeks = 6 // the weeks of a trend under This week; under This month they are the month's own
	uncategorised      = "Uncategorised"
	uncategorisedIcon  = "tag"
	// noMerchantKey is the place of purchases that name no merchant. A merchant's key is lower case, so none is this.
	noMerchantKey = "NO-MERCHANT"
)

// insightsFrame is the stretch of days a range looks at, as one person may see them.
type insightsFrame struct {
	today  model.Date
	from   model.Date // the first day the person may see; empty without a limit
	period model.InsightsSpan
	sofar  model.InsightsSpan // the period up to today
	prev   model.InsightsSpan // the same number of days at the start of the previous equal period
	prevOK bool               // all of prev is in the history the person may see
	weeks  []model.InsightsSpan
}

func (g *glance) frame(r model.InsightsRange) insightsFrame {
	f := insightsFrame{today: g.today, from: g.from, period: g.span(r)}
	f.sofar = model.InsightsSpan{First: f.period.First, Last: f.today}
	before := f.period.First.AddDays(-1)
	var prev model.InsightsSpan
	if r == model.InsightsWeek {
		prev = g.week(before)
		f.weeks = []model.InsightsSpan{f.period}
		for len(f.weeks) < insightsTrendWeeks {
			f.weeks = append(f.weeks, g.week(f.weeks[len(f.weeks)-1].First.AddDays(-1)))
		}
		slices.Reverse(f.weeks)
	} else {
		prev = monthOf(before)
		f.weeks = g.weeksIn(f.period)
	}
	// A previous period that is shorter stops at its own last day.
	f.prev = model.InsightsSpan{First: prev.First, Last: min(prev.First.AddDays(f.period.First.DaysTo(f.today)), prev.Last)}
	if g.s.money.rules.Oldest() >= 0 {
		// A week cut short cannot be set beside more days than it had.
		cut := r == model.InsightsWeek && f.prev.First.DaysTo(f.prev.Last) < f.period.First.DaysTo(f.today)
		f.prevOK = !cut && f.prev.First >= max(f.from, g.s.money.history())
	}
	return f
}

func (f insightsFrame) earliest() model.Date {
	return min(f.sofar.First, f.prev.First, f.weeks[0].First)
}

func inSpan(w model.InsightsSpan, d model.Date) bool { return d >= w.First && d <= w.Last }

// insights is what a range reads: the purchases that count as spending from the first day any part needs,
// each translated at the rate of its own period. Its amounts are exact only in the account's own currency.
// The page is in one currency or the other as the overview is: by the rates of the days the overview needs. Days
// beyond those with no rate of their own have their purchases left in the account's cents and are not counted
// into a trend or a change.
type insights struct {
	*sight
	f         insightsFrame
	purchases []model.Purchase // newest first
	currency  model.Currency
	exact     bool
	spent     model.Cents // of the range so far, as the overview adds it up
	only      bool        // the person may see the current period only
	// hidden and lookBackHides are those of the overview's hero.
	hidden, lookBackHides bool
	rate                  *model.RateLine
	unrated               map[model.Date]bool // days of the history that have no rate while the amounts are translated
	// weekTotals is what each of the frame's weeks spent, where its rows were translated.
	weekTotals map[model.InsightsSpan]model.Cents
	// strip is the weeks a trend shows: those of the frame but its first gone ones.
	strip []model.InsightsWeekSpan
	gone  int
}

// weeks leaves out those before the person may see anything, and all of them for one who may see the current
// period only. Which is left out or in part goes by the look-back's own day: that of the oldest period in reach
// would tell what is stored.
func (in *insights) weeks() {
	var day model.Date
	if in.me.LookBack != model.LookBackEverything {
		day = firstDay(in.me.LookBack, in.f.today)
	}
	in.strip = []model.InsightsWeekSpan{}
	for _, w := range in.f.weeks {
		if in.only || w.Last < max(day, in.money.track) {
			in.gone++
			continue
		}
		in.strip = append(in.strip, model.InsightsWeekSpan{InsightsSpan: w, Part: w.First < day})
	}
}

// rated says that every day of a stretch has the rate its amounts were translated at.
func (in insights) rated(w model.InsightsSpan) bool {
	for d := w.First; d <= w.Last; d = d.AddDays(1) {
		if in.unrated[d] {
			return false
		}
	}
	return true
}

func (v *View) insights(ctx context.Context, p model.Person, r model.InsightsRange) (insights, error) {
	g, rate, err := v.glanceAt(ctx, p, r)
	if err != nil {
		return insights{}, err
	}
	return g.lists(ctx, r, rate)
}

func (g *glance) lists(ctx context.Context, r model.InsightsRange, rate *model.RateLine) (insights, error) {
	s, f := g.s, g.frame(r)
	in := insights{sight: s, f: f, purchases: []model.Purchase{}, currency: g.currency(rate), exact: !g.shown,
		rate: rate, unrated: map[model.Date]bool{}, weekTotals: map[model.InsightsSpan]model.Cents{}, only: s.currentOnly(),
		hidden: !g.visible(f.period.First), lookBackHides: g.lookBackHides(f.period)}
	// The overview's own sum, so that the hero and the lists' total are one figure: the amounts of single
	// purchases are each rounded after the rate, and they add up to a little more or less.
	spent, _ := g.tally(f.period.First, f.period.Last)
	in.spent = g.amount(spent).Amount
	if g.shown {
		for d := max(f.earliest(), f.from); d <= f.today; d = d.AddDays(1) {
			c, err := g.rateOf(ctx, d)
			if err != nil {
				return insights{}, err
			}
			in.unrated[d] = !c.active()
		}
	}
	in.weeks()
	if g.shown {
		for _, w := range f.weeks {
			if in.rated(w) {
				total, _ := g.tally(w.First, w.Last)
				in.weekTotals[w] = g.amount(total).Amount
			}
		}
	}
	for _, b := range s.money.spending() {
		if b.Day() < f.earliest() || !inSpending(b) {
			continue
		}
		p := s.purchase(b)
		if g.shown {
			c, err := g.rateOf(ctx, p.Date)
			if err != nil {
				return insights{}, err
			}
			p = c.purchase(p)
			p.Rate = c.line
		}
		in.purchases = append(in.purchases, p)
	}
	return in, nil
}

// tally is what one category or place took.
type tally struct {
	key, name string
	id        int64
	initial   string
	cats      map[int64]string // a place's categories, by id, and how many purchases are in each: see dominant
	count     map[int64]int
	cur, prev model.Cents
	sofar     model.Cents // cur without what is dated after today
	here      int         // purchases in the range
	before    int         // purchases in the days compared with
	visits    int
	weekly    []model.Cents
	mine      []model.Purchase   // those in the range
	inWeek    [][]model.Purchase // those of each of the frame's weeks
}

func (t *tally) add(f insightsFrame, p model.Purchase) {
	if inSpan(f.sofar, p.Date) {
		t.sofar += p.Amount
	}
	switch {
	case inSpan(f.period, p.Date):
		t.mine = append(t.mine, p)
		t.here++
		if p.Amount > 0 {
			t.visits++
		}
		t.count[p.CategoryID]++
		t.cats[p.CategoryID] = categoryName(p)
	case inSpan(f.prev, p.Date):
		t.prev += p.Amount
		t.before++
	}
	for i, w := range f.weeks {
		if inSpan(w, p.Date) {
			t.inWeek[i] = append(t.inWeek[i], p)
		}
	}
}

func categoryName(p model.Purchase) string {
	if p.CategoryID == 0 {
		return uncategorised
	}
	return p.Category
}

func initial(name string) string {
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return string(unicode.ToUpper(r))
		}
	}
	return "?"
}

// tallies adds the purchases up by what by names, those with something in the range, the largest first.
func (in insights) tallies(by func(model.Purchase) (key, name string)) []*tally {
	byKey := map[string]*tally{}
	var out []*tally
	for _, p := range in.purchases { // newest first: a place shows the name of its latest purchase
		key, name := by(p)
		t := byKey[key]
		if t == nil {
			t = &tally{key: key, name: name, id: p.CategoryID, initial: initial(name), cats: map[int64]string{},
				count: map[int64]int{}, weekly: make([]model.Cents, len(in.f.weeks)), inWeek: make([][]model.Purchase, len(in.f.weeks))}
			byKey[key] = t
			out = append(out, t)
		}
		t.add(in.f, p)
	}
	slices.SortFunc(out, func(a, b *tally) int {
		return cmp.Or(strings.Compare(a.name, b.name), strings.Compare(a.key, b.key))
	})
	// A week's rows add up as the list of that week's do, those with nothing in the range among them.
	for w, span := range in.f.weeks {
		rows := make([]*model.Cents, 0, len(out))
		var lone []*model.Cents
		for _, t := range out {
			t.weekly[w] = in.once(t.inWeek[w])
			if len(t.inWeek[w]) > 0 {
				rows = append(rows, &t.weekly[w])
			}
			if len(t.inWeek[w]) == 1 {
				lone = append(lone, &t.weekly[w])
			}
		}
		if total, ok := in.weekTotals[span]; ok {
			addUp(total, rows, lone...)
		}
	}
	out = slices.DeleteFunc(out, func(t *tally) bool { return t.here == 0 })
	for _, t := range out {
		t.cur = in.once(t.mine)
	}
	rows := make([]*model.Cents, len(out))
	var lone []*model.Cents
	for i, t := range out {
		rows[i] = &t.cur
		if t.here == 1 {
			lone = append(lone, &t.cur)
		}
	}
	addUp(in.spent, rows, lone...)
	slices.SortStableFunc(out, func(a, b *tally) int { return cmp.Compare(b.cur, a.cur) })
	for _, t := range out {
		if i := slices.Index(in.f.weeks, in.f.period); i >= 0 {
			t.weekly[i] = t.cur
		}
	}
	return out
}

func byCategory(p model.Purchase) (string, string) {
	return strconv.FormatInt(p.CategoryID, 10), categoryName(p)
}

// placeKey is what the purchases of one place share; those that name no merchant are one place of their own.
func placeKey(p model.Purchase) string {
	if key := model.MerchantKey(p.Merchant); key != "" {
		return key
	}
	return noMerchantKey
}

// byPlace names a place by its purchase, but for a move by the shop: its moves may go to different accounts.
func byPlace(p model.Purchase) (string, string) {
	if p.MoveName != "" {
		return placeKey(p), p.Merchant
	}
	return placeKey(p), p.Name
}

func (in insights) total() model.Cents { return in.spent }

// change is how many whole percent cur is above prev, half away from zero; none when prev did not spend, or
// spent under a tenth of cur, as a percentage of next to nothing says nothing.
func change(cur, prev model.Cents) *int {
	if prev <= 0 || prev*10 < cur {
		return nil
	}
	num, den := int64(cur-prev)*100, int64(prev)
	out := int((2*abs(num) + den) / (2 * den))
	if num < 0 {
		out = -out
	}
	return &out
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// spentOf is what the rows with money spent add up to, which the shares are of.
func spentOf(ts []*tally) (out model.Cents) {
	for _, t := range ts {
		out += max(t.cur, 0)
	}
	return out
}

func share(part, spent model.Cents) *float64 {
	if part < 0 {
		return nil
	}
	out := 0.0
	if spent > 0 {
		out = float64(part) / float64(spent)
	}
	return &out
}

// compared is the days a category's change is against, nil when they cannot be.
func (in insights) compared() *model.InsightsSpan {
	if in.only || !in.f.prevOK || !in.rated(in.f.prev) {
		return nil
	}
	return &in.f.prev
}

func (in insights) category(t *tally) model.InsightsCategory {
	c := model.InsightsCategory{ID: t.id, Name: t.name, Amount: t.cur, Icon: uncategorisedIcon}
	if t.id != 0 {
		c.Icon = in.categories[t.id].Icon
	}
	if in.compared() != nil {
		c.Change = change(t.sofar, t.prev)
		c.New = t.before == 0 && t.sofar > 0
	}
	return c
}

func (in insights) place(t *tally) model.InsightsPlace {
	return model.InsightsPlace{Key: t.key, Initial: t.initial, Name: t.name, Amount: t.cur, Visits: t.visits}
}

// top gives the four categories and the four places that took most in the range.
func (in insights) top() ([]model.InsightsCategory, []model.InsightsPlace) {
	categories, places := []model.InsightsCategory{}, []model.InsightsPlace{}
	for _, t := range head(in.tallies(byCategory)) {
		categories = append(categories, in.category(t))
	}
	for _, t := range head(in.tallies(byPlace)) {
		places = append(places, in.place(t))
	}
	return categories, places
}

func head(ts []*tally) []*tally { return ts[:min(len(ts), topRows)] }

// InsightsCategories gives every category of the range with its share, weekly trend and change.
func (v *View) InsightsCategories(ctx context.Context, p model.Person, r model.InsightsRange) (model.InsightsCategories, error) {
	in, err := v.insights(ctx, p, r)
	if err != nil {
		return model.InsightsCategories{}, err
	}
	total := in.total()
	out := model.InsightsCategories{Range: r, Period: in.f.period, Total: total, Currency: in.currency, Exact: in.exact, Rate: in.rate,
		Weeks: in.strip, Categories: []model.InsightsCategoryRow{}, Compared: in.compared(), Hidden: in.hidden, LookBackHides: in.lookBackHides,
		// The look-back's own first day, as for the streak; a tracking start inside the previous period cuts it anyway.
		ChangeByLookBack: p.LookBack != model.LookBackEverything && firstDay(p.LookBack, in.f.today) > in.f.prev.First &&
			in.money.track <= in.f.prev.First}
	rows := in.tallies(byCategory)
	spent := spentOf(rows)
	for _, t := range rows {
		out.Categories = append(out.Categories, model.InsightsCategoryRow{
			InsightsCategory: in.category(t), Share: share(t.cur, spent), Trend: in.trend(t.weekly)})
	}
	return out, nil
}

// trend is the amounts of the strip's weeks, out of those of all the frame's: nil for one that has not come,
// that is over and was cut by the tracking start, or that has no rate.
func (in insights) trend(weekly []model.Cents) []*model.Cents {
	out := make([]*model.Cents, len(in.strip))
	// Under a weekly budget the week the start cuts can begin on the start's own day. A Monday to Sunday week
	// from that day reaches past the period it cuts.
	r := in.money.rules
	cut := r.Frame(r.Oldest())
	short := cut.Every == model.Weekly && cut.First == in.money.track && cut.First.DaysTo(cut.Last)+1 < r.Length(r.Oldest())
	for i, w := range in.strip {
		if short && w.First == cut.First && w.Last <= cut.Last && w.Last < in.f.today {
			continue
		}
		if w.First >= in.money.track && w.First <= in.f.today && in.rated(w.InsightsSpan) {
			out[i] = &weekly[in.gone+i]
		}
	}
	return out
}

// InsightsPlaces gives every place of the range, ranked, the lead place first.
func (v *View) InsightsPlaces(ctx context.Context, p model.Person, r model.InsightsRange) (model.InsightsPlaces, error) {
	in, err := v.insights(ctx, p, r)
	if err != nil {
		return model.InsightsPlaces{}, err
	}
	total := in.total()
	out := model.InsightsPlaces{Range: r, Period: in.f.period, Total: total, Currency: in.currency, Exact: in.exact, Rate: in.rate,
		Places: []model.InsightsPlaceRow{}, Hidden: in.hidden, LookBackHides: in.lookBackHides, Weeks: in.strip}
	rows := in.tallies(byPlace)
	spent := spentOf(rows)
	for _, t := range rows {
		out.Places = append(out.Places, model.InsightsPlaceRow{InsightsPlace: in.place(t), Share: share(t.cur, spent), Trend: in.trend(t.weekly)})
	}
	return out, nil
}

func row(p model.Purchase) model.InsightsPurchase {
	return model.InsightsPurchase{ID: p.ID, Initial: initial(p.Name), Name: p.Name, Time: p.Time, Category: categoryName(p),
		CategoryID: p.CategoryID, Amount: p.Amount}
}

// group puts purchases, newest first, under their days.
func group(ps []model.Purchase) []model.InsightsDayGroup {
	days := []model.InsightsDayGroup{}
	for _, p := range ps {
		if n := len(days); n == 0 || days[n-1].Date != p.Date {
			days = append(days, model.InsightsDayGroup{Date: p.Date, Purchases: []model.InsightsPurchase{}})
		}
		d := &days[len(days)-1]
		d.Total += p.Amount
		d.Purchases = append(d.Purchases, row(p))
	}
	return days
}

// InsightsCategoryPurchases gives what a category took in the range, by day; ErrNotFound for one that does not exist.
func (v *View) InsightsCategoryPurchases(ctx context.Context, p model.Person, r model.InsightsRange, id int64) (model.InsightsPurchases, error) {
	in, err := v.insights(ctx, p, r)
	if err != nil {
		return model.InsightsPurchases{}, err
	}
	c, ok := in.categories[id]
	if id != 0 && !ok {
		return model.InsightsPurchases{}, model.ErrNotFound
	}
	out := in.sheet(r, "category", strconv.FormatInt(id, 10), byCategory)
	out.Name, out.Icon = uncategorised, uncategorisedIcon
	if id != 0 {
		out.Name, out.Icon = c.Name, c.Icon
	}
	return out, nil
}

// longestBar is more days than any bar of the trends holds: a month, or a budget period of one.
const longestBar = 62

// InsightsCategoryBetween gives what a category took on the days of one bar of the trends, by day. Days the person
// may not see are refused as InsightsDay refuses them.
func (v *View) InsightsCategoryBetween(ctx context.Context, p model.Person, days model.InsightsSpan, id int64) (model.InsightsPurchases, error) {
	if days.Last < days.First || days.First.DaysTo(days.Last) >= longestBar {
		return model.InsightsPurchases{}, &model.FieldError{Field: "last", Message: "Choose a week or a month."}
	}
	s, err := v.look(ctx, p)
	if err != nil {
		return model.InsightsPurchases{}, err
	}
	c, ok := s.categories[id]
	if id != 0 && !ok {
		return model.InsightsPurchases{}, model.ErrNotFound
	}
	// No bar starts after today, and the last days of the calendar cannot be walked.
	if days.First > s.money.rules.Today() {
		return model.InsightsPurchases{}, &model.FieldError{Field: "first", Message: "Choose a day up to today."}
	}
	if err := s.reaches(days.First); err != nil {
		return model.InsightsPurchases{}, err
	}
	g := s.glance()
	rate, err := g.translation(ctx, days)
	if err != nil {
		return model.InsightsPurchases{}, err
	}
	all := []model.Purchase{}
	byID := map[int64][]model.Purchase{}
	for _, b := range s.money.spending() {
		if !inSpan(days, b.Day()) || !inSpending(b) {
			continue
		}
		p := s.purchase(b)
		if g.shown {
			c, err := g.rateOf(ctx, p.Date)
			if err != nil {
				return model.InsightsPurchases{}, err
			}
			p = c.purchase(p)
			p.Rate = c.line
		}
		all = append(all, p)
		byID[p.CategoryID] = append(byID[p.CategoryID], p)
	}
	// Each category is rounded, and the remainder handed out among them all, as for the bar in the trends.
	ids := slices.SortedFunc(maps.Keys(byID), func(a, b int64) int {
		return cmp.Or(cmp.Compare(categoryName(byID[a][0]), categoryName(byID[b][0])), cmp.Compare(a, b))
	})
	totals := make([]model.Cents, len(ids))
	into := make([]*model.Cents, len(ids))
	var lone []*model.Cents
	for i, n := range ids {
		totals[i], into[i] = s.once(byID[n]), &totals[i]
		if len(byID[n]) == 1 {
			lone = append(lone, &totals[i])
		}
	}
	addUp(s.once(all), into, lone...)
	mine, visits := byID[id], 0
	for _, p := range mine {
		if p.Amount > 0 {
			visits++
		}
	}
	out := model.InsightsPurchases{Period: days, Kind: "category", Key: strconv.FormatInt(id, 10), Name: uncategorised, Icon: uncategorisedIcon,
		Visits: visits, Currency: g.currency(rate), Exact: !g.shown, Rate: rate, Weeks: []model.InsightsBar{}, Days: group(mine)}
	if i := slices.Index(ids, id); i >= 0 {
		out.Total = totals[i]
	}
	if id != 0 {
		out.Name, out.Icon = c.Name, c.Icon
	}
	return out, nil
}

// InsightsPlacePurchases gives what a place took in the range, by day; ErrNotFound when nothing was bought there.
func (v *View) InsightsPlacePurchases(ctx context.Context, p model.Person, r model.InsightsRange, key string) (model.InsightsPurchases, error) {
	in, err := v.insights(ctx, p, r)
	if err != nil {
		return model.InsightsPurchases{}, err
	}
	out := in.sheet(r, "place", key, byPlace)
	if len(out.Days) == 0 {
		return model.InsightsPurchases{}, model.ErrNotFound
	}
	for _, t := range in.tallies(byPlace) {
		if t.key == key {
			out.Name, out.Initial, out.Category = t.name, t.initial, dominant(t)
		}
	}
	return out, nil
}

// dominant is the category most of a place's purchases are in, the lower id when they tie.
func dominant(t *tally) string {
	best, bestID := -1, int64(0)
	for id, n := range t.count {
		if n > best || n == best && id < bestID {
			best, bestID = n, id
		}
	}
	return t.cats[bestID]
}

// sheet is what the purchases that by puts under key took, its figures those of the row in the full list.
func (in insights) sheet(r model.InsightsRange, kind, key string, by func(model.Purchase) (string, string)) model.InsightsPurchases {
	out := model.InsightsPurchases{Range: r, Period: in.f.period, Kind: kind, Key: key, Currency: in.currency, Exact: in.exact, Rate: in.rate}
	var mine []model.Purchase
	inWeek := make([][]model.Purchase, len(in.f.weeks))
	for _, p := range in.purchases {
		if k, _ := by(p); k != key {
			continue
		}
		for i, w := range in.f.weeks {
			if inSpan(w, p.Date) {
				inWeek[i] = append(inWeek[i], p)
			}
		}
		if inSpan(in.f.period, p.Date) {
			mine = append(mine, p)
			if p.Amount > 0 {
				out.Visits++
			}
		}
	}
	weekly := make([]model.Cents, len(in.f.weeks))
	for i := range weekly {
		weekly[i] = in.once(inWeek[i])
	}
	for _, t := range in.tallies(by) {
		if t.key == key {
			out.Total, weekly = t.cur, t.weekly
		}
	}
	out.Days = group(mine)
	out.Weeks = make([]model.InsightsBar, len(in.strip))
	for i, t := range in.trend(weekly) {
		out.Weeks[i] = model.InsightsBar{InsightsWeekSpan: in.strip[i], Amount: t}
	}
	return out
}

// reaches refuses a day the person may not see, as the week page refuses it.
func (s *sight) reaches(day model.Date) error {
	from := s.money.from()
	if day >= from {
		return nil
	}
	if s.money.track > s.money.since {
		return &model.NotTrackedError{From: s.money.track}
	}
	return &OutOfReachError{Since: from}
}

// InsightsDay gives one day's purchases, and how far it was from its share of the budget. A day the person may
// not see is refused as the week page refuses it, a day after the current week is ErrNotFound. A day with no period stored,
// before the oldest, is an empty day. The amounts are in the currency the week that holds the day has as an
// overview, which may not be that of the month's.
func (v *View) InsightsDay(ctx context.Context, p model.Person, day model.Date) (model.InsightsDay, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return model.InsightsDay{}, err
	}
	g := s.glance()
	// Days to come of this week are on the page, with what is already dated in them.
	if day > g.span(model.InsightsWeek).Last {
		return model.InsightsDay{}, model.ErrNotFound
	}
	if err := s.reaches(day); err != nil {
		return model.InsightsDay{}, err
	}
	// The day is in the currency its week has on the page.
	rate, err := g.translation(ctx, g.week(day))
	if err != nil {
		return model.InsightsDay{}, err
	}
	c, err := g.rateOf(ctx, day)
	if err != nil {
		return model.InsightsDay{}, err
	}
	// A day of a week that could not be translated stays in the account's currency.
	line := rate
	if g.shown && c.active() {
		line = c.line
	} else {
		g.shown, c = false, conv{}
	}
	out := model.InsightsDay{InsightsDayGroup: model.InsightsDayGroup{Date: day, Purchases: []model.InsightsPurchase{}},
		Currency: c.currency(s.money.rules.Currency()), Exact: !g.shown, Rate: line}
	for _, b := range s.money.spending() {
		if b.Day() == day && inSpending(b) {
			out.Purchases = append(out.Purchases, row(c.purchase(s.purchase(b))))
		}
	}
	spent, _ := g.tally(day, day)
	out.Total = g.amount(spent).Amount // as the overview's ring has it, not the rows rounded one by one
	if _, p := g.weekOf(day); p.budget != nil {
		share := p.share()
		f := &figure{prorated: p.days != 1}
		g.add(f, day, share) // the ring's share, rounded once after the rate
		a := g.amount(f)
		out.Budget, out.BudgetExact = &a.Amount, a.Exact
		left := a.Amount - out.Total
		out.Left = &left
	}
	return out, nil
}
