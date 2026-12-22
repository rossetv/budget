package store

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// planners has the admin Alex, and Sam and Jamie, beside Main, which counts, and Holidays, which is Alex's alone.
func planners(t *testing.T) (s *Store, connection int64, alex, sam, jamie model.Person) {
	t.Helper()
	s, connection = connected(t)
	alex = get[model.Person](t)(s.Claim(t.Context(), "alex@example.test"))
	sam = get[model.Person](t)(s.AddPerson(t.Context(), model.NewPerson{Name: "Sam", Email: "sam@example.test"}))
	jamie = get[model.Person](t)(s.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.test"}))
	return s, connection, alex, sam, jamie
}

func rent() model.PlanLine {
	return model.PlanLine{Name: "Rent", Amount: 115000, Currency: "USD", Every: model.EveryMonth, Monthday: 5, Section: "Home", Group: "Utilities"}
}

func addLine(t *testing.T, s *Store, p model.Person, l model.PlanLine) string {
	t.Helper()
	return get[[]string](t)(s.AddPlanLines(t.Context(), p, []model.PlanLine{l}))[0]
}

func planOf(t *testing.T, s *Store, p model.Person, of int64) model.PersonPlan {
	t.Helper()
	return get[model.PersonPlan](t)(s.Plan(t.Context(), p, of))
}

func TestAPlanKeepsItsLinesTicksAndLearnedWords(t *testing.T) {
	t.Parallel()
	s, _, alex, _, _ := planners(t)
	salary := model.PlanLine{Incoming: true, Name: "Salary", Amount: 300000, Currency: "EUR", Varies: true, Every: model.EveryWeek, Weekday: 5}
	once := model.PlanLine{Name: "Sofa", Amount: 500, Currency: "EUR", Every: model.EveryOnce, Start: "2026-05-01", Section: "Free time", ByHand: true}
	ids := get[[]string](t)(s.AddPlanLines(t.Context(), alex, []model.PlanLine{rent(), salary, once}))
	yes, amount := true, model.Cents(115200)
	// Ticked again, a time takes what is said the second time, the payment's account and day with it.
	must(t, s.TickPlanLine(t.Context(), alex, ids[0], "2026-03-05", &yes, nil, "", ""))
	must(t, s.TickPlanLine(t.Context(), alex, ids[0], "2026-03-05", &yes, &amount, "hash-main", "2026-03-04"))
	must(t, s.TickPlanLine(t.Context(), alex, ids[0], "2026-02-05", &yes, &amount, "hash-main", "2026-02-04"))
	must(t, s.TickPlanLine(t.Context(), alex, ids[0], "2026-02-05", &yes, nil, "", ""))
	must(t, s.TickPlanLine(t.Context(), alex, ids[0], "2026-04-05", &yes, nil, "", ""))
	must(t, s.TickPlanLine(t.Context(), alex, ids[0], "2026-04-05", nil, nil, "", ""))
	must(t, s.LearnWords(t.Context(), alex, ids[0], "EXAMPLE LETTINGS"))

	edited := rent()
	// The line leaves the currency its ticks were made in.
	edited.ID, edited.Name, edited.Currency = ids[0], "Flat", "JPY"
	must(t, s.ChangePlanLine(t.Context(), alex, edited))
	must(t, s.RemovePlanLine(t.Context(), alex, ids[2]))

	got := planOf(t, s, alex, alex.ID)
	for i := range got.Lines {
		if got.Lines[i].Created.IsZero() {
			t.Fatal("a line has no time of making")
		}
		got.Lines[i].Created = model.PlanLine{}.Created
	}
	edited.Words = "EXAMPLE LETTINGS"
	salary.ID = ids[1]
	equal(t, got.Lines, []model.PlanLine{edited, salary})
	equal(t, got.Ticks, []model.PlanTick{
		{Line: ids[0], Due: "2026-02-05", Paid: true},
		{Line: ids[0], Due: "2026-03-05", Paid: true, Amount: &amount, Currency: "USD", Account: "hash-main", Day: "2026-03-04"},
	})
	equal(t, get[[]int64](t)(s.PlanOwners(t.Context())), []int64{alex.ID})
}

func TestAPlanRefusesALineThatCannotBe(t *testing.T) {
	t.Parallel()
	s, _, alex, _, _ := planners(t)
	for name, spoil := range map[string]func(*model.PlanLine){
		"no name":                func(l *model.PlanLine) { l.Name = "  " },
		"a long name":            func(l *model.PlanLine) { l.Name = strings.Repeat("é", 61) },
		"a long section":         func(l *model.PlanLine) { l.Section = strings.Repeat("a", 61) },
		"no amount":              func(l *model.PlanLine) { l.Amount = 0 },
		"too large an amount":    func(l *model.PlanLine) { l.Amount = model.MaxFigure + 1 },
		"a long group":           func(l *model.PlanLine) { l.Group = strings.Repeat("a", 61) },
		"a start long ago":       func(l *model.PlanLine) { l.Every, l.Monthday, l.Start = model.EveryThreeMonths, 0, "0001-01-01" },
		"a start far ahead":      func(l *model.PlanLine) { l.Every, l.Monthday, l.Start = model.EveryOnce, 0, "2100-01-01" },
		"no currency":            func(l *model.PlanLine) { l.Currency = "" },
		"a group on its own":     func(l *model.PlanLine) { l.Section = "" },
		"an unknown rhythm":      func(l *model.PlanLine) { l.Every = "day" },
		"a month without a day":  func(l *model.PlanLine) { l.Monthday = 0 },
		"a month with a weekday": func(l *model.PlanLine) { l.Weekday = 1 },
		"a week without a day":   func(l *model.PlanLine) { l.Every, l.Monthday = model.EveryWeek, 0 },
		"two weeks from no day":  func(l *model.PlanLine) { l.Every, l.Monthday = model.EveryTwoWeeks, 0 },
		"four weeks from no day": func(l *model.PlanLine) { l.Every, l.Monthday, l.Start = model.EveryFourWeeks, 0, "2026-02-30" },
		"a year from mid-month":  func(l *model.PlanLine) { l.Every, l.Monthday, l.Start = model.EveryYear, 0, "2026-03-02" },
		"a quarter with a day":   func(l *model.PlanLine) { l.Every, l.Start = model.EveryThreeMonths, "2026-03-01" },
	} {
		bad := rent()
		spoil(&bad)
		if _, err := s.AddPlanLines(t.Context(), alex, []model.PlanLine{rent(), bad}); err == nil {
			t.Errorf("%s was taken", name)
		} else {
			wantErr(t, err, model.ErrBadLine)
		}
	}
	equal(t, len(planOf(t, s, alex, alex.ID).Lines), 0)

	id := addLine(t, s, alex, rent())
	yes, no, nothing, one := true, false, model.Cents(0), model.Cents(1)
	wantErr(t, s.TickPlanLine(t.Context(), alex, id, "soon", &yes, nil, "", ""), model.ErrBadLine)
	wantErr(t, s.TickPlanLine(t.Context(), alex, id, "2026-03-05", &yes, &nothing, "", ""), model.ErrBadLine)
	wantErr(t, s.TickPlanLine(t.Context(), alex, id, "2026-03-05", &no, &one, "", ""), model.ErrBadLine)
	over := model.Cents(model.MaxFigure + 1)
	wantErr(t, s.TickPlanLine(t.Context(), alex, id, "2026-03-05", &yes, &over, "", ""), model.ErrBadLine)
}

func TestAPlanHoldsTwoHundredLines(t *testing.T) {
	t.Parallel()
	s, _, alex, sam, _ := planners(t)
	lines := make([]model.PlanLine, 199)
	for i := range lines {
		lines[i] = rent()
		lines[i].Name = strconv.Itoa(i)
	}
	get[[]string](t)(s.AddPlanLines(t.Context(), alex, lines))
	_, err := s.AddPlanLines(t.Context(), alex, lines[:2])
	wantErr(t, err, model.ErrPlanFull)
	addLine(t, s, alex, rent())
	_, err = s.AddPlanLines(t.Context(), alex, lines[:1])
	wantErr(t, err, model.ErrPlanFull)
	addLine(t, s, sam, rent())
}

func TestAPlanLineNamesOnlyAnAccountItsMakerMaySee(t *testing.T) {
	t.Parallel()
	s, connection, alex, sam, _ := planners(t)
	on := func(account string) model.PlanLine {
		l := rent()
		l.Account = account
		return l
	}
	// Holidays is private to the admin: for Sam it is as unknown as one that was never there.
	for _, account := range []string{savings, "no-such-account"} {
		_, err := s.AddPlanLines(t.Context(), sam, []model.PlanLine{on(account)})
		equal(t, err, model.ErrNotFound)
	}
	id := addLine(t, s, sam, rent())
	for _, account := range []string{savings, "no-such-account"} {
		l := on(account)
		l.ID = id
		equal(t, s.ChangePlanLine(t.Context(), sam, l), model.ErrNotFound)
	}
	addLine(t, s, sam, on(main))
	equal(t, planOf(t, s, sam, sam.ID).Lines[1].Currency, "EUR")

	hidden := addLine(t, s, alex, on(savings))
	must(t, s.Disconnect(t.Context(), connection, nothingKept))
	kept := planOf(t, s, alex, alex.ID).Lines[0]
	equal(t, kept.Account, savings)
	edit := on(savings)
	edit.ID, edit.Name = hidden, "Flat"
	must(t, s.ChangePlanLine(t.Context(), alex, edit))
	// A page that can't see the account names none, and says to keep it.
	edit.Account, edit.KeepAccount = "", true
	must(t, s.ChangePlanLine(t.Context(), alex, edit))
	kept = planOf(t, s, alex, alex.ID).Lines[0]
	equal(t, []string{kept.Name, kept.Account, kept.Currency}, []string{"Flat", savings, "EUR"})
}

func TestOnlyTheMakerChangesAPlanAndOnlyTheTickedReadIt(t *testing.T) {
	t.Parallel()
	s, _, alex, sam, jamie := planners(t)
	id := addLine(t, s, sam, rent())
	yes := true
	must(t, s.TickPlanLine(t.Context(), sam, id, "2026-03-05", &yes, nil, "", ""))
	must(t, s.LearnWords(t.Context(), sam, id, "EXAMPLE LETTINGS"))
	wantErr(t, s.SetPlanViewers(t.Context(), sam, []int64{sam.ID}), model.ErrNotFound)
	wantErr(t, s.SetPlanViewers(t.Context(), sam, []int64{jamie.ID, 999}), model.ErrNotFound)
	must(t, s.SetPlanViewers(t.Context(), sam, []int64{jamie.ID, jamie.ID}))
	before := planOf(t, s, sam, sam.ID)
	equal(t, before.Viewers, []int64{jamie.ID})
	seen := planOf(t, s, jamie, sam.ID)
	equal(t, []any{seen.Lines, seen.Ticks, seen.Viewers}, []any{before.Lines, before.Ticks, []int64(nil)})

	// Alex, the admin, is not ticked: neither an admin nor a viewer may change anything.
	for _, of := range []int64{sam.ID, 999} {
		_, err := s.Plan(t.Context(), alex, of)
		equal(t, err, model.ErrNotFound)
	}
	for _, other := range []model.Person{alex, jamie} {
		for _, line := range []string{id, "no-such-line"} {
			changed := rent()
			changed.ID, changed.Name = line, "Mine"
			equal(t, s.ChangePlanLine(t.Context(), other, changed), model.ErrNotFound)
			changed.Name = ""
			equal(t, s.ChangePlanLine(t.Context(), other, changed), model.ErrNotFound)
			equal(t, s.RemovePlanLine(t.Context(), other, line), model.ErrNotFound)
			equal(t, s.TickPlanLine(t.Context(), other, line, "2026-03-05", nil, nil, "", ""), model.ErrNotFound)
			equal(t, s.LearnWords(t.Context(), other, line, "MINE"), model.ErrNotFound)
		}
		must(t, s.SetPlanViewers(t.Context(), other, nil))
	}
	equal(t, planOf(t, s, sam, sam.ID), before)

	must(t, s.SetPlanViewers(t.Context(), sam, nil))
	_, err := s.Plan(t.Context(), jamie, sam.ID)
	equal(t, err, model.ErrNotFound)
}

func TestRemovingAPersonTakesTheirPlanAndTheirPlaceAsAViewer(t *testing.T) {
	t.Parallel()
	s, _, alex, sam, jamie := planners(t)
	id := addLine(t, s, sam, rent())
	yes := true
	must(t, s.TickPlanLine(t.Context(), sam, id, "2026-03-05", &yes, nil, "", ""))
	must(t, s.SetPlanViewers(t.Context(), sam, []int64{jamie.ID}))
	addLine(t, s, alex, rent())
	must(t, s.SetPlanViewers(t.Context(), alex, []int64{sam.ID, jamie.ID}))

	must(t, s.RemovePerson(t.Context(), sam.ID))

	equal(t, get[[]int64](t)(s.PlanOwners(t.Context())), []int64{alex.ID})
	equal(t, rows(t, s.db, `SELECT line FROM plan_ticks`), "")
	viewers := planOf(t, s, alex, alex.ID).Viewers
	if !slices.Equal(viewers, []int64{jamie.ID}) || rows(t, s.db, `SELECT count(*) FROM plan_viewers`) != "1\n" {
		t.Fatalf("viewers left: %v", viewers)
	}
}

func TestPlanSharedWithAPersonIsToldOfOnlyWhileTickedAndNotEmpty(t *testing.T) {
	t.Parallel()
	s, _, alex, sam, jamie := planners(t)
	shared := func(p model.Person) []int64 {
		t.Helper()
		owners, err := s.SharedPlans(t.Context(), p)
		if err != nil {
			t.Fatal(err)
		}
		return owners
	}
	addLine(t, s, alex, rent())
	for _, maker := range []model.Person{alex, jamie} {
		if err := s.SetPlanViewers(t.Context(), maker, []int64{sam.ID}); err != nil {
			t.Fatal(err)
		}
	}
	// Jamie's plan has no line yet.
	if got := shared(sam); !slices.Equal(got, []int64{alex.ID}) {
		t.Errorf("Sam is told of %v", got)
	}
	if got := shared(jamie); len(got) != 0 {
		t.Errorf("Jamie, ticked on none, is told of %v", got)
	}
	if err := s.SetPlanViewers(t.Context(), alex, []int64{}); err != nil {
		t.Fatal(err)
	}
	if got := shared(sam); len(got) != 0 {
		t.Errorf("after unticking Sam is told of %v", got)
	}
}

func TestAPlanLineThatHasGrownOldCanStillBeChanged(t *testing.T) {
	t.Parallel()
	s, _, alex, _, _ := planners(t)
	l := rent()
	l.Every, l.Monthday, l.Start = model.EveryYear, 0, "2026-03-01"
	l.ID = addLine(t, s, alex, l)
	// As it is once enough years have passed.
	_, err := s.db.ExecContext(t.Context(), `UPDATE plan_lines SET start = '2001-03-01'`)
	must(t, err)
	l.Name, l.Start = "Renamed", "2001-03-01"
	must(t, s.ChangePlanLine(t.Context(), alex, l))
	l.Start = "2001-04-01"
	wantErr(t, s.ChangePlanLine(t.Context(), alex, l), model.ErrBadLine)
}

func TestAPlanLineIsChangedOnlyWithWhenItFallsDueAndWhereItIsLookedFor(t *testing.T) {
	t.Parallel()
	s, _, alex, _, _ := planners(t)
	made := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	now := made
	s.SetClock(func() time.Time { return now })
	line := rent()
	line.ID = addLine(t, s, alex, line)
	line.Account = ""
	must(t, s.ChangePlanLine(t.Context(), alex, line))
	// In this order: each change starts from the line the one before left.
	for _, c := range []struct {
		name   string
		change func(*model.PlanLine)
		moves  bool
	}{
		{"name, section and group", func(l *model.PlanLine) { l.Name, l.Section, l.Group = "Flat", "Elsewhere", "" }, false},
		{"amount and currency", func(l *model.PlanLine) { l.Amount, l.Currency = l.Amount+1, "JPY" }, false},
		{"by hand", func(l *model.PlanLine) { l.ByHand = true }, true},
		{"day", func(l *model.PlanLine) { l.Monthday = 15 }, true},
		{"rhythm", func(l *model.PlanLine) { l.Every, l.Monthday, l.Start = model.EveryOnce, 0, "2026-05-01" }, true},
		{"start", func(l *model.PlanLine) { l.Start = "2026-06-01" }, true},
		{"account", func(l *model.PlanLine) { l.Account = "hash-main" }, true},
	} {
		before := planOf(t, s, alex, alex.ID).Lines[0].Changed
		now = now.Add(24 * time.Hour)
		c.change(&line)
		must(t, s.ChangePlanLine(t.Context(), alex, line))
		after := planOf(t, s, alex, alex.ID).Lines[0]
		if after.Changed.Equal(now) != c.moves || !c.moves && !after.Changed.Equal(before) || !after.Created.Equal(made) {
			t.Errorf("%s: changed went from %v to %v, made %v", c.name, before, after.Changed, after.Created)
		}
	}
}

func TestTakingATickBackGivesTheLineTheWordsItHad(t *testing.T) {
	t.Parallel()
	s, _, alex, _, _ := planners(t)
	id := addLine(t, s, alex, rent())
	yes := true
	pick := func(due model.Date, words string) {
		must(t, s.TickPlanLine(t.Context(), alex, id, due, &yes, nil, "", ""))
		must(t, s.LearnWords(t.Context(), alex, id, words, due))
	}
	takeBack := func(due model.Date) { must(t, s.TickPlanLine(t.Context(), alex, id, due, nil, nil, "", "")) }
	words := func() string { return planOf(t, s, alex, alex.ID).Lines[0].Words }
	must(t, s.LearnWords(t.Context(), alex, id, "lettings"))

	pick("2026-03-05", "choir")
	pick("2026-03-05", "cinema") // picked again: the tick replaced takes its words with it
	takeBack("2026-03-05")
	if got := words(); got != "lettings" {
		t.Errorf("after one time, %q", got)
	}
	// An earlier pick taken back leaves what a later one taught, which then gives back what stood before both.
	pick("2026-03-05", "choir")
	pick("2026-04-05", "cinema")
	takeBack("2026-03-05")
	if got := words(); got != "cinema" {
		t.Errorf("with the later pick standing, %q", got)
	}
	takeBack("2026-04-05")
	if got := words(); got != "lettings" {
		t.Errorf("after both, %q", got)
	}
}

func TestAChangedLineTakesTheTicksOfTheLastTwoMonthsToItsNewDays(t *testing.T) {
	t.Parallel()
	s, _, alex, _, _ := planners(t)
	s.SetClock(func() time.Time { return time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC) })
	weekly := model.PlanLine{Name: "Cleaner", Amount: 500, Currency: "EUR", Every: model.EveryWeek, Weekday: 1}
	monthly := rent()
	gym := model.PlanLine{Name: "Gym", Amount: 700, Currency: "EUR", Every: model.EveryWeek, Weekday: 2}
	window := model.PlanLine{Name: "Window cleaner", Amount: 900, Currency: "EUR", Every: model.EveryTwoWeeks, Start: "2026-03-03"}
	ids := get[[]string](t)(s.AddPlanLines(t.Context(), alex, []model.PlanLine{monthly, weekly, gym, window}))
	yes := true
	// January is out of reach. February's Mondays are four, as its Fridays are; March has five and four.
	for _, due := range []model.Date{"2026-01-05", "2026-02-05", "2026-03-05"} {
		must(t, s.TickPlanLine(t.Context(), alex, ids[0], due, &yes, nil, "", ""))
	}
	for _, due := range []model.Date{"2026-02-09", "2026-03-16", "2026-03-23", "2026-03-30"} {
		must(t, s.TickPlanLine(t.Context(), alex, ids[1], due, &yes, nil, "", ""))
	}
	must(t, s.TickPlanLine(t.Context(), alex, ids[2], "2026-03-24", &yes, nil, "", ""))
	// The fortnight of the 31st has no Friday left in March once the 17th's has the 20th.
	for _, due := range []model.Date{"2026-03-17", "2026-03-31"} {
		must(t, s.TickPlanLine(t.Context(), alex, ids[3], due, &yes, nil, "", ""))
	}
	monthly.ID, monthly.Monthday = ids[0], 6
	weekly.ID, weekly.Weekday = ids[1], 5
	gym.ID, gym.Weekday = ids[2], 5
	window.ID, window.Start = ids[3], "2026-03-06"
	for _, l := range []model.PlanLine{monthly, weekly, gym, window} {
		must(t, s.ChangePlanLine(t.Context(), alex, l))
	}
	var got []string
	for _, tick := range planOf(t, s, alex, alex.ID).Ticks {
		got = append(got, string(tick.Due))
	}
	equal(t, got, []string{"2026-01-05", "2026-02-06", "2026-03-06", "2026-02-13", "2026-03-13", "2026-03-20", "2026-03-27",
		"2026-03-27", "2026-03-06", "2026-03-20"})
	// Only the days asked for are read.
	equal(t, len(get[model.PersonPlan](t)(s.Plan(t.Context(), alex, alex.ID, "2026-03-01")).Ticks), 7)
}

func TestATickWithNoDayToGoToWaitsForTheLineToBeChangedBack(t *testing.T) {
	t.Parallel()
	s, _, alex, _, _ := planners(t)
	s.SetClock(func() time.Time { return time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC) })
	line := model.PlanLine{Name: "Cleaner", Amount: 500, Currency: "EUR", Every: model.EveryWeek, Weekday: 1}
	line.ID = addLine(t, s, alex, line)
	yes := true
	mondays := []string{"2026-03-02", "2026-03-09", "2026-03-16", "2026-03-23", "2026-03-30"}
	for _, due := range mondays {
		must(t, s.TickPlanLine(t.Context(), alex, line.ID, model.Date(due), &yes, nil, "", ""))
	}
	ticked := func(changed model.PlanLine) []string {
		must(t, s.ChangePlanLine(t.Context(), alex, changed))
		var out []string
		for _, tick := range planOf(t, s, alex, alex.ID).Ticks {
			out = append(out, string(tick.Due))
		}
		return out
	}
	// Five Mondays, four Fridays: one tick stays on its Monday.
	fridays := line
	fridays.Weekday = 5
	equal(t, ticked(fridays), []string{"2026-03-06", "2026-03-13", "2026-03-20", "2026-03-27", "2026-03-30"})
	equal(t, ticked(line), mondays)
	// A year's line due in another month has no day in this one.
	yearly := line
	yearly.Every, yearly.Weekday, yearly.Start = model.EveryYear, 0, "2027-01-01"
	equal(t, ticked(yearly), mondays)
	equal(t, ticked(line), mondays)
}

func TestAChangedLineKeepsWhatTheBankFoundWhereItStillLooks(t *testing.T) {
	t.Parallel()
	s, _, alex, _, _ := planners(t)
	s.SetClock(func() time.Time { return time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC) })
	amount := model.Cents(3800)
	for _, c := range []struct {
		name   string
		change func(*model.PlanLine)
		want   []model.Date
	}{
		{"section", func(l *model.PlanLine) { l.Section, l.Group = "Elsewhere", "" }, nil},
		{"name", func(l *model.PlanLine) { l.Name = "Flat" }, []model.Date{"2026-02-05", "2026-03-05", "2026-04-05"}},
		{"amount", func(l *model.PlanLine) { l.Amount++ }, []model.Date{"2026-02-05", "2026-03-05", "2026-04-05"}},
		{"varies", func(l *model.PlanLine) { l.Varies = true }, []model.Date{"2026-02-05", "2026-03-05", "2026-04-05"}},
		{"day", func(l *model.PlanLine) { l.Monthday = 15 }, []model.Date{"2026-02-15", "2026-03-15", "2026-04-15"}},
		{"direction", func(l *model.PlanLine) { l.Incoming, l.Section, l.Group = true, "", "" }, nil},
		{"account", func(l *model.PlanLine) { l.Account = savings }, nil},
		{"nothing kept of a refused one", func(l *model.PlanLine) { l.Monthday = 0 }, nil},
	} {
		l := rent()
		l.Account = main
		l.ID = addLine(t, s, alex, l)
		var found []model.PlanTick
		for _, due := range []model.Date{"2026-02-05", "2026-03-05", "2026-04-05"} {
			found = append(found, model.PlanTick{Due: due, Amount: &amount, Currency: "EUR", Account: main, Day: due})
		}
		c.change(&l)
		if err := s.ChangePlanLine(t.Context(), alex, l, found...); (err != nil) != (l.Monthday == 0) {
			t.Errorf("%s: %v", c.name, err)
		}
		var got []model.Date
		for _, tick := range planOf(t, s, alex, alex.ID).Ticks {
			if !tick.Paid || *tick.Amount != amount || tick.Account != main {
				t.Errorf("%s: kept %+v", c.name, tick)
			}
			got = append(got, tick.Due)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: kept %v", c.name, got)
		}
		must(t, s.RemovePlanLine(t.Context(), alex, l.ID))
	}
}

func TestATickMovedToAnotherWeekGoesBackToItsOwn(t *testing.T) {
	t.Parallel()
	s, _, alex, _, _ := planners(t)
	s.SetClock(func() time.Time { return time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC) })
	line := model.PlanLine{Name: "Cleaner", Amount: 500, Currency: "EUR", Every: model.EveryWeek, Weekday: 1}
	line.ID = addLine(t, s, alex, line)
	yes := true
	must(t, s.TickPlanLine(t.Context(), alex, line.ID, "2026-03-30", &yes, nil, "", ""))
	on := func(weekday int) model.Date {
		l := line
		l.Weekday = weekday
		must(t, s.ChangePlanLine(t.Context(), alex, l))
		return planOf(t, s, alex, alex.ID).Ticks[0].Due
	}
	// The Friday of its week is in April.
	equal(t, []model.Date{on(5), on(2), on(5), on(1)}, []model.Date{"2026-03-27", "2026-03-31", "2026-03-27", "2026-03-30"})
	// Said again of the Friday, it is that Friday's.
	on(5)
	must(t, s.TickPlanLine(t.Context(), alex, line.ID, "2026-03-27", &yes, nil, "", ""))
	equal(t, on(1), "2026-03-23")
}
