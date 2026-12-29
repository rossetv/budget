package view

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestALimitEndsWithThePeriodItsLastDayFallsIn(t *testing.T) {
	t.Parallel()
	var daily []model.Entry
	ids := map[model.Date]string{}
	for day := model.Date("2026-01-01"); day <= "2027-05-05"; day = day.AddDays(1) {
		daily = append(daily, bought(day, "1111", 100))
	}
	h, _ := oneAccount(t, "2027-05-05T12:00:00Z", 0, daily...)
	for _, p := range h.purchases(h.alex).Purchases {
		ids[p.Date] = p.ID
	}

	for _, c := range []struct {
		name   string
		budget *model.Rhythm // a week from Monday without one
		limit  model.LookBack
		now    string
		since  model.Date
	}{
		{"this week on its last day", nil, model.LookBackPeriod, "2027-05-02T12:00:00Z", "2027-04-26"},
		{"this week on its first day", nil, model.LookBackPeriod, "2027-05-03T12:00:00Z", "2027-05-03"},
		{"a month back is a Sunday", nil, model.LookBackMonth, "2027-05-04T12:00:00Z", "2027-03-29"},
		{"a month back is a Monday", nil, model.LookBackMonth, "2027-05-05T12:00:00Z", "2027-04-05"},
		{"a month over the new year", nil, model.LookBackMonth, "2027-01-15T12:00:00Z", "2026-12-14"},
		{"a month that has no such day", nil, model.LookBackMonth, "2027-03-31T12:00:00Z", "2027-02-22"},
		{"three months over the new year", nil, model.LookBackQuarter, "2027-01-31T12:00:00Z", "2026-10-26"},
		{"a year", nil, model.LookBackYear, "2027-05-04T12:00:00Z", "2026-05-04"},
		{"Monday has begun here and not in UTC, the day after the clocks go forward", nil, model.LookBackPeriod, "2027-03-28T23:30:00Z", "2027-03-29"},
		{"still Sunday when the clocks have gone back", nil, model.LookBackPeriod, "2026-10-25T23:30:00Z", "2026-10-19"},
		{"today only", &model.Rhythm{Every: model.Daily}, model.LookBackPeriod, "2027-05-04T23:30:00Z", "2027-05-05"},
		{"a month of days", &model.Rhythm{Every: model.Daily}, model.LookBackMonth, "2027-05-04T12:00:00Z", "2027-04-04"},
		{"this month only", &model.Rhythm{Every: model.Monthly, Day: 25}, model.LookBackPeriod, "2027-05-04T12:00:00Z", "2027-04-25"},
		{"a month of months starting on the 25th", &model.Rhythm{Every: model.Monthly, Day: 25}, model.LookBackMonth, "2027-05-04T12:00:00Z", "2027-03-25"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h, _ := oneAccount(t, c.now, 0, daily...)
			if c.budget != nil {
				h.setBudget(*c.budget)
			}
			h.limit(h.sam, c.limit)
			last := h.period(h.sam, h.period(h.sam, 0).Oldest)
			if last.Period.First != c.since || len(last.Period.Days) == 0 || !last.Limited {
				t.Errorf("the last period starts on %s with %d days, limited %v; want %s", last.Period.First, len(last.Period.Days), last.Limited, c.since)
			}
			_, err := h.Period(t.Context(), h.sam, last.Oldest+1)
			h.refused(c.since, err)

			list := h.purchases(h.sam)
			if first := list.Purchases[len(list.Purchases)-1].Date; first != c.since || list.Since != c.since {
				t.Errorf("purchases go back to %s and say %s, want %s", first, list.Since, c.since)
			}
			if one, err := h.Purchase(t.Context(), h.sam, ids[c.since]); err != nil || len(one.Purchases) != 1 || one.Purchases[0].ID != ids[c.since] {
				t.Errorf("the purchase of the first day gives %v, %v", one.Purchases, err)
			}
			_, err = h.Purchase(t.Context(), h.sam, ids[c.since.AddDays(-1)])
			h.refused(c.since, err)
		})
	}

	if list, page := h.purchases(h.alex), h.period(h.alex, 0); len(list.Purchases) != len(daily) || list.Since != "" || page.Limited {
		t.Errorf("without a limit: %d of %d purchases, since %q, limited %v", len(list.Purchases), len(daily), list.Since, page.Limited)
	}
	if _, err := h.Period(t.Context(), h.alex, h.period(h.alex, 0).Oldest+1); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("past the oldest period stored: %v", err)
	}
}

func TestALimitPastEverythingStoredShowsAllOfItAndIsStillSaid(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-05T12:00:00Z", 0, bought("2027-04-21", "1111", 100))
	h.limit(h.sam, model.LookBackYear)
	page := h.period(h.sam, 0)
	if page.Oldest != 2 || !page.Limited || h.purchases(h.sam).Since != "2026-05-04" {
		t.Errorf("%d periods back, limited %v, since %s", page.Oldest, page.Limited, h.purchases(h.sam).Since)
	}
	for ago := 3; ago < 60; ago += 20 {
		if _, err := h.Period(t.Context(), h.sam, ago); !errors.Is(err, model.ErrNotFound) {
			t.Errorf("%d back, within the year and before anything stored: %v", ago, err)
		}
	}
}

// everyAnswer calls every public method that takes a person, also those added later, with everything a caller
// could pass, and gives what comes back under the call that gave it. The admin's own settings take no person:
// the look-back cuts the figures, not the list of what the household has.
func everyAnswer(t *testing.T, h *home, p model.Person, ids []string, skip ...string) map[string]string {
	t.Helper()
	v := h.View
	answers := map[string]string{}
	var call func(name string, method reflect.Value, args []reflect.Value)
	call = func(name string, method reflect.Value, args []reflect.Value) {
		if len(args) < method.Type().NumIn() {
			var values []any
			// New for each save, and the same in both households, as an answer names it.
			token := func() string { return fmt.Sprintf("look-back-save-%d-%d", len(answers), len(values)) }
			switch want := method.Type().In(len(args)); want {
			case reflect.TypeFor[context.Context]():
				values = []any{t.Context()}
			case reflect.TypeFor[model.Person]():
				values = []any{p}
			case reflect.TypeFor[int]():
				for ago := -1; ago < 20; ago++ {
					values = append(values, ago)
				}
			case reflect.TypeFor[model.Date]():
				values = []any{model.Date(""), model.Date("2027-02-20"), model.Date("2027-04-20")}
			case reflect.TypeFor[string]():
				for _, id := range append(slices.Clone(ids), "corner grocer") {
					values = append(values, id)
				}
				values = append(values, "main", "savings", "corner") // the walked households' accounts, and words their payments match
			case reflect.TypeFor[model.InsightsRange]():
				values = []any{model.InsightsWeek, model.InsightsMonth}
			case reflect.TypeFor[model.InsightsSpan]():
				// Wholly before every limit, from before it to today, from each limit's first day, and within all of them.
				values = []any{model.InsightsSpan{First: "2027-02-20", Last: "2027-03-20"}}
				for _, first := range []model.Date{"2027-03-20", "2027-03-29", "2027-04-02", "2027-04-30", "2027-05-03"} {
					values = append(values, model.InsightsSpan{First: first, Last: "2027-05-05"})
				}
			case reflect.TypeFor[Filter]():
				values = []any{Filter{}, Filter{Uncategorised: true}, Filter{Merchant: "Corner Grocer"}, Filter{From: "2027-02-20"}}
			case reflect.TypeFor[int64]():
				values = []any{int64(0), int64(1)}
				// One of its own for each method, or one that marks bought or removes leaves the next only errors.
				if strings.Contains(name, "Goal") {
					values = []any{int64(0), h.ownGoal(p)}
				}
			case reflect.TypeFor[[]string]():
				values = []any{ids, []string{"unknown"}}
			case reflect.TypeFor[Grouping]():
				values = []any{ByCategory, ByMerchant, ByWeek, ByMonth, ByPeriod}
			case reflect.TypeFor[Range]():
				values = []any{Range{}, Range{From: "2027-02-20"}}
			case reflect.TypeFor[*Range]():
				values = []any{(*Range)(nil), &Range{From: "2027-02-20"}}
			case reflect.TypeFor[model.TrendBy]():
				values = []any{model.TrendWeek, model.TrendMonth}
			case reflect.TypeFor[model.SearchQuery]():
				values = []any{model.SearchQuery{}, model.SearchQuery{Text: "grocer", Min: true}}
			case reflect.TypeFor[model.RuleDraft]():
				values = []any{model.RuleDraft{}, model.RuleDraft{Contains: "grocer", Band: model.BandAny, Category: 1, Past: true}}
			case reflect.TypeFor[[]model.EntryKey]():
				values = []any{[]model.EntryKey{{Account: "main", Key: "unknown"}}}
			case reflect.TypeFor[model.PlanLine]():
				// Each of the person's own lines as a change that renames it, which asks what the bank says of it.
				month, err := v.Plan(t.Context(), p, p.ID)
				if err != nil {
					t.Fatal(err)
				}
				values = []any{model.PlanLine{}}
				for _, l := range month.Lines {
					values = append(values, model.PlanLine{ID: l.ID, Name: "Fitness", Amount: 3150})
				}
			case reflect.TypeFor[model.NewGoal]():
				trip := model.GoalDetails{Name: "Grocer trip", Price: 70000}
				// A household with no budget has no room to save in, so one goal asks for none.
				for _, in := range []model.NewGoal{{}, {GoalDetails: trip, Saving: 500, First: 100}, {GoalDetails: trip}} {
					in.Token = token()
					values = append(values, in)
				}
			case reflect.TypeFor[model.GoalEdit]():
				// Each goal as a change that renames it, which the check on what it was lets through.
				page, err := v.Goals(t.Context(), p)
				if err != nil {
					t.Fatal(err)
				}
				values = []any{model.GoalEdit{}}
				for _, g := range page.Goals {
					edit := model.GoalEdit{Was: g.GoalDetails, GoalDetails: g.GoalDetails}
					edit.Name = "Kayak"
					values = append(values, edit)
				}
			case reflect.TypeFor[model.GoalSavingInput]():
				amount, target, yes := model.Cents(1000), model.Date("2027-09-01"), true
				values = []any{model.GoalSavingInput{Amount: &amount}, model.GoalSavingInput{Target: &target}, model.GoalSavingInput{Paused: &yes}}
			case reflect.TypeFor[model.GoalBoughtInput]():
				values = []any{model.GoalBoughtInput{}}
				for _, id := range ids {
					values = append(values, model.GoalBoughtInput{Purchase: id})
				}
			case reflect.TypeFor[model.GoalRemoval]():
				values = []any{model.GoalRemoval{}, model.GoalRemoval{Was: &model.GoalRemovedWas{Saved: 1000}}, model.GoalRemoval{Was: &model.GoalRemovedWas{Saved: 1}}}
			case reflect.TypeFor[model.GoalMoneyInput]():
				// The large leftover goes first: an offer takes it only if it covers it, which tells two offers apart.
				for _, in := range []model.GoalMoneyInput{{Kind: model.AskPutIn, Amount: 100}, {Kind: model.AskLeftover, Amount: 20000},
					{Kind: model.AskLeftover, Amount: 100}, {Kind: model.AskTakeOut, Amount: 50}} {
					in.Token = token()
					values = append(values, in)
				}
			case reflect.TypeFor[model.LimitInput]():
				values = []any{model.LimitInput{Amount: 1000, Every: model.LimitMonth}}
			case reflect.TypeFor[model.GoalPlanAsk]():
				values = []any{model.GoalPlanAsk{Name: "Grocer trip", Price: 500000}}
			case reflect.TypeFor[model.AssetInput]():
				values = []any{model.AssetInput{Kind: model.AssetCash, Name: "Drawer", Currency: "EUR"}}
			case reflect.TypeFor[model.ShareMove]():
				values = []any{model.ShareMove{Kind: model.MoveBuy, Day: "2027-02-20", Units: 1}}
			case reflect.TypeFor[[]model.ShareMove]():
				values = []any{[]model.ShareMove{{Kind: model.MoveBuy, Day: "2027-02-20", Units: 1}}}
			case reflect.TypeFor[model.Units]():
				values = []any{model.Units(1)}
			case reflect.TypeFor[bool]():
				values = []any{true} // of a change, only ever tried
			case reflect.TypeFor[func(*model.ShareMove) error]():
				values = []any{func(m *model.ShareMove) error { m.Units = 1; return nil }}
			case reflect.TypeFor[func(*model.TypedCount) error]():
				values = []any{func(c *model.TypedCount) error { c.Units = 1; return nil }}
			case reflect.TypeFor[func(model.Entry) bool]():
				values = []any{func(model.Entry) bool { return true }}
			default:
				t.Fatalf("%s takes a %s: give it one here, so that this test covers it", name, want)
			}
			for _, value := range values {
				next, shown := name, value
				if l, isLine := value.(model.PlanLine); isLine {
					l.ID = ""
					shown = l
				}
				switch value.(type) {
				case model.GoalSavingInput, model.GoalRemoval:
					shown = asJSON(t, value) // they print as addresses, which differ between the households
				}
				if _, isContext := value.(context.Context); !isContext {
					next = fmt.Sprintf("%s %v", name, shown)
				}
				call(next, method, append(slices.Clone(args), reflect.ValueOf(value)))
			}
			return
		}
		var text string
		for _, out := range method.Call(args) {
			if err, isError := out.Interface().(error); isError {
				text += fmt.Sprintf("%T %v", err, err)
				continue
			}
			data, err := json.Marshal(out.Interface())
			if err != nil {
				t.Fatal(err)
			}
			text += string(data)
		}
		answers[name] = text
	}
	all := reflect.TypeOf(v)
	for i := range all.NumMethod() {
		m := all.Method(i)
		if slices.Contains(skip, m.Name) || !slices.Contains(slices.Collect(m.Type.Ins()), reflect.TypeFor[model.Person]()) {
			continue
		}
		call(m.Name, reflect.ValueOf(v).Method(i), nil)
		// An answer without an error ends in that error's null.
		succeeded := func(asked string) bool {
			return strings.HasPrefix(asked, m.Name+" ") && strings.HasSuffix(answers[asked], "null")
		}
		if strings.Contains(m.Name, "Goal") && !slices.ContainsFunc(slices.Collect(maps.Keys(answers)), succeeded) {
			t.Errorf("%s only answers %s with errors, which proves nothing of it", m.Name, p.Name)
		}
	}
	return answers
}

// ownGoal adds a goal of this person's with money in it, and gives its id.
func (h *home) ownGoal(p model.Person) int64 {
	h.t.Helper()
	id, err := h.store.ChangeGoals(h.t.Context(), func(model.Ledger, model.GoalLedger) (model.GoalWrites, error) {
		return model.GoalWrites{
			Add:   &model.Goal{GoalDetails: model.GoalDetails{Name: "Canoe", Price: 500000, Owners: []int64{p.ID}}, Currency: "EUR", Added: h.now},
			Moves: []model.GoalMove{{Day: "2027-05-04", Kind: model.MovePutIn, Amount: 1000}},
		}, nil
	})
	h.must(err)
	return id
}

var (
	dayPattern = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	// fromRegulars is left out of the period page when it is compared: these come from the regular payments.
	fromRegulars = regexp.MustCompile(`,"stillToCome":\{[^}]*\}|"pace":\{[^}]*\}`)
	// network is left out of who_am_i's ways when they are compared: a person's own card keeps its network from
	// before the look-back, by design.
	network = regexp.MustCompile(`"network":"[a-z]*"`)
	// lineID is a plan line's, made up anew in each household.
	lineID = regexp.MustCompile(`[A-Z2-7]{26}`)
)

// Two households differ only in what is older than the limit. Whoever has the limit must get the same from
// both, whatever they ask: neither an older entry nor a hint that there is one.
func TestNothingOlderThanTheLimitShowsInAnyAnswer(t *testing.T) {
	t.Parallel()
	rows := bankRows(t)
	moves := map[string]bool{}
	for _, trace := range rows.Traces {
		moves[trace.Reference] = true
	}
	all := append(rows.Entries, bought("2027-03-01", "9999", 700), bought("2027-03-02", "4444", 800))
	// Whether this bank names the accounts money goes to is learnt from all of its history, and decides which
	// transfers are direct debits. One recent transfer tells it to both households.
	named := model.Entry{Account: "main", Reference: "6bd9b000-named", Status: model.StatusBooked, Amount: 1200, Currency: "EUR",
		Kind: model.EntryTransfer, BookingDate: "2027-05-04", Creditor: model.Party{Name: "Jamie Fern", IBAN: "GB82WEST12345698765432"}}
	unmoved := append(slices.DeleteFunc(slices.Clone(all), func(e model.Entry) bool { return moves[e.Reference] }), named)

	for _, c := range []struct {
		name    string
		limit   model.LookBack
		since   model.Date
		entries []model.Entry
		budgets []model.BudgetItem // without any, the budget is the one found in the entries
	}{
		{"a month with a top-up", model.LookBackMonth, "2027-04-02", all, nil},
		{"a week with a top-up", model.LookBackPeriod, "2027-04-30", all, nil},
		// Here the second household has nothing at all from before the limit.
		{"a month without a top-up", model.LookBackMonth, "2027-03-29", unmoved, nil},
		{"a week without a top-up", model.LookBackPeriod, "2027-05-03", unmoved, nil},
		{"a week after the budget changed to the week", model.LookBackPeriod, "2027-04-30", unmoved,
			[]model.BudgetItem{monthlyFrom("", 310000), {First: "2027-04-30", Budget: model.Budget{Amount: 40000, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 5}}}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var kept []model.Entry
			for _, e := range c.entries {
				// The moves between the accounts stay in both, because the top-up is learnt from them.
				if e.BookingDate >= c.since || moves[e.Reference] {
					kept = append(kept, e)
				}
			}
			household := func(entries []model.Entry) (*home, int64) {
				h, conn := bankRowsAs(t, entries)
				if c.budgets != nil {
					h.budgets(c.budgets...)
				}
				h.must(h.store.SetViewers(t.Context(), h.alex, "savings", []int64{h.sam.ID}))
				h.limit(h.alex, c.limit)
				h.limit(h.sam, c.limit)
				h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{
					Pays: []model.WayOwner{{Way: model.Way{Kind: model.WayCard, Last4: "4444"}, Person: h.sam.ID}},
				}))
				// The bank rows pay a gym on both sides of each limit.
				h.planLines(h.sam, monthlyLine("Gym", "main", 5, 3150))
				h.goal(500000, 0, "2027-05-04", 1000)
				return h, conn
			}
			whole, conn := household(c.entries)
			cut, _ := household(kept)
			// The purchases on each side of the limit, and a sample of the older ones.
			ids := []string{"", "no such purchase"}
			stored := whole.purchases(whole.alex).Purchases
			for i, p := range stored {
				edge := i > 0 && (p.Date < c.since) != (stored[i-1].Date < c.since)
				if edge || p.Date < c.since && i%7 == 0 {
					ids = append(ids, stored[i-1].ID, p.ID)
				}
			}
			for _, p := range []model.Person{whole.alex, whole.sam} {
				var skip []string
				if p.Admin {
					// Profile lists every way of paying, as Settings does; both accounts are the admin's, whose own are whole.
					skip = []string{"Profile", "AccountEntries", "AccountSearch", "Search"}
				} else {
					// An older row on the account shared with Sam, in one household only.
					old := bought(c.since.AddDays(-1), "3333", 12321)
					old.Account = "savings"
					whole.read(conn, leftOut("savings", old))
				}
				want := everyAnswer(t, cut, p, ids, skip...)
				for asked, got := range everyAnswer(t, whole, p, ids, skip...) {
					if strings.HasPrefix(asked, "Regular") {
						// Regular payments are found in the whole history, so the answer may differ; it must name no day before the limit.
						for _, day := range dayPattern.FindAllString(got, -1) {
							if model.Date(day) < c.since {
								t.Errorf("%s names %s, before the limit: %.600s", asked, day, got)
							}
						}
						continue
					}
					got, want[asked] = lineID.ReplaceAllString(got, "ID"), lineID.ReplaceAllString(want[asked], "ID")
					got, want[asked] = fromRegulars.ReplaceAllString(got, ""), fromRegulars.ReplaceAllString(want[asked], "")
					if strings.HasPrefix(asked, "Me ") {
						got, want[asked] = network.ReplaceAllString(got, ""), network.ReplaceAllString(want[asked], "")
					}
					if got != want[asked] {
						t.Errorf("%s gives away something older:\n%.600s\nwithout it:\n%.600s", asked, got, want[asked])
					}
				}
			}
		})
	}
}

func TestTheStoreAndNotTheCallerSaysWhatAPersonMaySee(t *testing.T) {
	t.Parallel()
	h := withBankRows(t)
	claimed := h.sam
	claimed.Admin, claimed.LookBack = true, model.LookBackEverything
	if list := h.purchases(claimed); list.Since != "2027-04-02" {
		t.Errorf("a person said to be without a limit sees since %q", list.Since)
	}
	h.limit(h.sam, model.LookBackPeriod)
	if list := h.purchases(h.sam); list.Since != "2027-04-30" {
		t.Errorf("after the limit changed they see since %q", list.Since)
	}

	h.must(h.store.RemovePerson(t.Context(), h.sam.ID))
	_, period := h.Period(t.Context(), h.sam, 0)
	_, list := h.Purchases(t.Context(), h.sam, "", "")
	_, one := h.Purchase(t.Context(), h.sam, "")
	_, profile := h.Profile(t.Context(), h.sam)
	for _, err := range []error{period, list, one, profile} {
		if !errors.Is(err, ErrNobody) {
			t.Errorf("a removed person gets %v", err)
		}
	}
}

// The comparison of everything above leaves the pace out, as it draws on regular payments from the whole history.
// Where there are none, it too must be the same with and without what is older than the limit.
func TestThePaceShowsNothingOlderThanTheLimitWhereNothingIsRegular(t *testing.T) {
	t.Parallel()
	recent := []model.Entry{purchaseAt("2027-05-03", "Kestrel Market", "", 4200), purchaseAt("2027-05-04", "Ferryline", "", 1300)}
	older := []model.Entry{
		purchaseAt("2027-03-09", "Kestrel Market", "", 8100), purchaseAt("2027-04-14", "Ferryline", "", 950),
		purchaseAt("2027-04-30", "Harbour Books", "", 2600),
	}
	pace := func(entries []model.Entry) model.Pace {
		h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 100000, entries...)
		h.weeklyBudget(20000)
		h.limit(h.sam, model.LookBackPeriod) // from 3 May
		if page := h.regular(h.alex); len(page.Coming)+len(page.Later)+len(page.Stopped) != 0 {
			t.Fatalf("something here is regular: %+v", page)
		}
		got := h.period(h.sam, 0).Period.Now.Pace
		if got == nil {
			t.Fatal("no pace to compare")
		}
		return *got
	}
	if whole, cut := pace(append(older, recent...)), pace(recent); whole != cut {
		t.Errorf("the pace gives away something older: %+v, without it %+v", whole, cut)
	}
}

// pages reads what the site shows of the shared budget, and gives each answer under what was asked for.
func (h *home) pages(p model.Person) map[string]string {
	h.t.Helper()
	ctx, out := h.t.Context(), map[string]string{}
	add := func(asked string, answer any, err error) {
		out[asked] = fmt.Sprintf("%s %T %v", asJSON(h.t, answer), err, err)
	}
	for _, ago := range []int{0, 1, 2, 4, 5, 13, 14, 52, 53, 54, 70} {
		page, err := h.Period(ctx, p, ago)
		add(fmt.Sprint("period ", ago), page, err)
	}
	for _, by := range []model.TrendBy{model.TrendWeek, model.TrendMonth} {
		page, err := h.Trends(ctx, p, by, 0)
		add(fmt.Sprint("trends ", by), page, err)
	}
	for _, r := range []model.InsightsRange{model.InsightsWeek, model.InsightsMonth} {
		page, err := h.Insights(ctx, p, r)
		add(fmt.Sprint("insights ", r), page, err)
		categories, err := h.InsightsCategories(ctx, p, r)
		add(fmt.Sprint("categories ", r), categories, err)
		places, err := h.InsightsPlaces(ctx, p, r)
		add(fmt.Sprint("places ", r), places, err)
	}
	for _, day := range []model.Date{"2027-05-04", "2027-05-02", "2027-04-13", "2027-02-10", "2026-05-06", "2026-04-20"} {
		page, err := h.InsightsDay(ctx, p, day)
		add(fmt.Sprint("day ", day), page, err)
	}
	list, err := h.Purchases(ctx, p, "", "")
	add("purchases", list, err)
	one, err := h.Purchase(ctx, p, "no such purchase")
	add("purchase", one, err)
	limits, err := h.Limits(ctx, p)
	add("limits", limits, err)
	goals, err := h.Goals(ctx, p)
	add("goals", goals, err)
	for _, g := range goals.Goals {
		moves, err := h.GoalMoves(ctx, p, g.ID)
		add(fmt.Sprint("goal moves ", g.ID), moves, err)
	}
	from, err := h.GoalsVisibleFrom(ctx, p)
	add("goals from", from, err)
	profile, err := h.Profile(ctx, p)
	add("profile", profile, err)
	plan, err := h.SuggestGoalPlan(ctx, p, model.GoalPlanAsk{Name: "Kayak", Price: 5000000})
	add("goal plan", plan, err)
	own, err := h.AccountEntries(ctx, p, "own", "")
	add("own account", own, err)
	return out
}

// tellsNothing compares what a person sees of a household with what they see of the same one without older entries.
func tellsNothing(t *testing.T, whole, cut *home, p model.Person, when string) {
	t.Helper()
	want := cut.pages(p)
	for asked, got := range whole.pages(p) {
		if got != want[asked] {
			t.Errorf("%s: %s tells of something older:\n%.700s\nwithout it:\n%.700s", when, asked, got, want[asked])
		}
	}
}

// The history may begin well inside the limit. How far back the periods go, the refusals past them, the currency
// and what goals are offered must then be the same whether or not anything is stored before the limit.
func TestWhereTheHistoryBeginsInsideTheLimitNothingTellsOfAnOlderEntry(t *testing.T) {
	t.Parallel()
	for _, every := range []model.Rhythm{{Every: model.Weekly, Day: 1}, {Every: model.Monthly, Day: 1}} {
		for _, first := range []model.Date{"2027-05-03", "2027-04-20"} {
			t.Run(fmt.Sprint(every.Every, " from ", first), func(t *testing.T) {
				t.Parallel()
				rates := fakeRates{"2027-05-03": 500}
				if first == "2027-04-20" {
					rates = fakeRates{"2026-01-01": 440, "2026-04-11": 460, "2027-04-01": 480, "2027-05-02": 500}
				}
				household := func(older ...model.Entry) *home {
					h, _ := oneAccount(t, tuesday, 100000, append(older, bought(first, "2222", 1500), bought("2027-05-04", "2222", 900))...)
					h.budgets(model.BudgetItem{Budget: model.Budget{Amount: 40000, Currency: "EUR", Rhythm: every}})
					conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("own", "Sam's own", "IE29AIBK93115212341111"))
					h.must(h.store.GiveAccount(t.Context(), h.alex, "own", h.sam.ID))
					kept := bought("2026-04-10", "2222", 700)
					kept.Account = "own"
					h.read(conn, leftOut("own", kept))
					h.goal(500000, 0, "2027-05-04", 1000)
					h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{
						Pays: []model.WayOwner{{Way: model.Way{Kind: model.WayCard, Last4: "9999"}, Person: h.sam.ID}},
					}))
					h.currency(h.sam, "KZT")
					h.with(rates)
					return h
				}
				cut := household()
				whole := household(bought("2026-03-20", "9999", 700), bought("2026-04-21", "9999", 800))
				for _, track := range []model.Date{"", "2027-04-14", "2027-01-06"} {
					for _, limit := range []model.LookBack{model.LookBackPeriod, model.LookBackMonth, model.LookBackQuarter, model.LookBackYear} {
						for _, h := range []*home{cut, whole} {
							h.trackFrom(track)
							h.limit(h.sam, limit)
						}
						tellsNothing(t, whole, cut, cut.sam, fmt.Sprintf("a limit of %s, tracking from %q", limit, track))
					}
				}
			})
		}
	}
}

func TestALeftoverTellsNothingOlderWhereTheViewersDayIsBehindTheAdmins(t *testing.T) {
	t.Parallel()
	household := func(entries ...model.Entry) *home {
		h, _ := oneAccount(t, "2027-05-02T23:30:00Z", 100000, entries...) // Monday in Dublin, the admin's zone
		zone := "America/New_York"
		h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{TimeZone: &zone}))
		h.limit(h.sam, model.LookBackPeriod)
		h.weeklyBudget(20000)
		h.goal(500000, 0, "2027-05-02", 1000)
		return h
	}
	whole, cut := household(bought("2027-04-20", "1111", 700)), household()
	tellsNothing(t, whole, cut, cut.sam, "with no entry in sight")
}

func TestASavingFromAShortFirstPeriodTellsNothingOlder(t *testing.T) {
	t.Parallel()
	household := func(older ...model.Entry) *home {
		h, _ := oneAccount(t, "2027-04-12T12:00:00Z", 100000, append(older, bought("2027-03-20", "1111", 900))...)
		sundays := weeklyFrom("2027-03-13", 40000) // a Saturday, so the first period is that day alone
		sundays.Day = 7
		h.budgets(weeklyFrom("", 40000), sundays)
		h.goal(500000, 500, "2027-03-13", 1000)
		h.limit(h.sam, model.LookBackMonth)
		return h
	}
	whole, cut := household(bought("2027-02-20", "1111", 700)), household()
	tellsNothing(t, whole, cut, cut.sam, "from a Saturday")
	if got := cut.pages(cut.sam)["goal moves 1"]; !strings.Contains(got, `"day":"2027-03-13","kind":"saved"`) {
		t.Fatalf("no saving from the short period to compare: %s", got)
	}
}

func TestTheAdminsOwnLimitChangesNothingInSettings(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, tuesday, 100000, bought("2027-04-20", "1111", 500))
	h.budgets(weeklyFrom("", 40000), weeklyFrom("2027-05-03", 50000))
	h.currency(h.alex, "KZT")
	h.with(fakeRates{"2026-01-01": 440, "2027-04-20": 500})
	settings := func() string {
		s, err := h.Settings(t.Context())
		h.must(err)
		for i := range s.People {
			s.People[i].LookBack = ""
		}
		return asJSON(t, s)
	}
	want := settings()
	h.limit(h.alex, model.LookBackYear)
	if got := settings(); got != want {
		t.Errorf("with a limit:\n%s\nwithout:\n%s", got, want)
	}
}
