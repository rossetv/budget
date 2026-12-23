package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
)

// severalStart is the moment the several- states are opened at by themselves.
var severalStart = time.Date(2027, time.February, 10, 12, 30, 0, 0, devbank.Zone)

func (s shown) person(email string) model.Person {
	s.t.Helper()
	i := slices.IndexFunc(s.people, func(p model.Person) bool { return p.Email == email })
	if i < 0 {
		s.t.Fatalf("%s is not there", email)
	}
	return s.people[i]
}

// balances are those of the accounts the person may see, by account.
func (s shown) balances(email string) map[string]model.Cents {
	s.t.Helper()
	seen, err := s.store.SeenAccounts(s.t.Context(), s.person(email))
	if err != nil {
		s.t.Fatal(err)
	}
	out := map[string]model.Cents{}
	for _, a := range seen {
		out[a.Hash] = a.Amount
	}
	return out
}

// owned are the things kept by hand that the person may see, by name, with their worth.
func (s shown) owned(email string) (map[string]model.Cents, model.AssetList) {
	s.t.Helper()
	list, err := s.h.view.Assets(s.t.Context(), s.person(email))
	if err != nil {
		s.t.Fatal(err)
	}
	out := map[string]model.Cents{}
	for _, a := range list.Assets {
		if a.Worth != nil {
			out[a.Name] = *a.Worth
		}
	}
	return out, list
}

// month is Alex's plan as the app gives it.
func (s shown) month() model.PlanMonth {
	s.t.Helper()
	admin := s.person(alex)
	month, err := s.h.view.Plan(s.t.Context(), admin, admin.ID)
	if err != nil {
		s.t.Fatal(err)
	}
	return month
}

// statuses say each line's state this month, and how many of its times are paid.
func (s shown) statuses() (map[string]string, model.PlanMonth) {
	s.t.Helper()
	month := s.month()
	out := map[string]string{}
	for _, l := range month.Lines {
		name, paid := l.Name, 0
		for _, t := range l.Times {
			if t.State == "paid" {
				paid++
			}
		}
		out[name] = l.Status
		if paid > 0 {
			out[name] += " " + strings.Repeat("x", paid)
		}
	}
	return out, month
}

func (s shown) accounts() {
	s.t.Helper()
	want := map[string]model.Cents{
		devbank.Main: 342_80, devbank.Pocket: 2140_60, devbank.Current: 212_40, devbank.Savings: 6200_00,
		devbank.Dollars: 0, devbank.CreditCard: 0,
	}
	if got := s.balances(alex); !maps.Equal(got, want) {
		s.t.Errorf("Alex sees %v", got)
	}
	if got, want := s.balances(sam), (map[string]model.Cents{devbank.Main: 342_80, devbank.Dollars: 0, devbank.SamsOwn: 0}); !maps.Equal(got, want) {
		s.t.Errorf("Sam sees %v", got)
	}
	if got, want := s.balances(jamie), (map[string]model.Cents{devbank.Main: 342_80}); !maps.Equal(got, want) {
		s.t.Errorf("Jamie sees %v", got)
	}
}

// holdings checks the answer of the accounts page, and that the holdings are older than the round of the
// day, which begins at 06:00 UTC and answered the prices.
func (s shown) holdings() {
	s.t.Helper()
	admin := s.person(alex)
	page, err := s.h.view.Accounts(s.t.Context(), admin)
	if err != nil {
		s.t.Fatal(err)
	}
	prices := map[string]model.Micros{}
	for _, a := range page.Assets {
		if a.Price != nil {
			prices[a.Name] = *a.Price
		}
	}
	if want := (map[string]model.Micros{"Example Bond Fund": 138_200_000, "Sample Energy Trust": 20_000_000}); !maps.Equal(prices, want) || page.Total != 15476_13 {
		s.t.Errorf("the page prices %v, %d in all", prices, page.Total)
	}
	stored, err := s.store.Assets(s.t.Context(), admin)
	if err != nil {
		s.t.Fatal(err)
	}
	round := time.Date(2027, time.February, 10, 6, 0, 0, 0, time.UTC)
	for _, a := range stored {
		s.is(a.Name+" was added before the round", a.Created.Before(round))
		s.is(a.Name+"'s price was answered in it", a.Quote == nil || a.Quote.AnsweredAt.After(round))
	}
}

func showsSeveral(s shown) {
	s.t.Helper()
	s.accounts()
	s.holdings()
	s.is("Alex's account alone counts", s.account(devbank.Main).Counts && !s.account(devbank.Pocket).Counts)
	b := s.rules.Budget()
	s.is("the shared budget is the 260 of every Friday", b.Matched && b.Looked && b.Amount != nil && *b.Amount == 260_00 && b.Rhythm == model.Rhythm{Every: model.Weekly, Day: 5})

	worth, list := s.owned(alex)
	want := map[string]model.Cents{"Example Bond Fund": 5804_40, "Cash, US dollars": 277_78, "Cash, tenge": 298_15, "Sample Energy Trust": 200_00}
	if !maps.Equal(worth, want) || list.Total != 6580_33 {
		s.t.Errorf("Alex keeps %v, %d in all", worth, list.Total)
	}
	for _, a := range list.Assets {
		switch a.Name {
		case "Example Bond Fund":
			s.is("the fund is at 138.20, not old", a.Price != nil && *a.Price == 138_200_000 && !a.Old && (a.Typed || a.PriceDay == "2027-02-09"))
		case "Sample Energy Trust":
			s.is("the share's price is old", a.PriceDay == "2027-01-29" && a.Old)
		}
	}
	if theirs, _ := s.owned(sam); !maps.Equal(theirs, map[string]model.Cents{"Cash, tenge": 298_15}) {
		s.t.Errorf("Sam sees %v", theirs)
	}
}

func showsSeveralPlanned(s shown) {
	s.t.Helper()
	showsSeveral(s)
	s.is("there is a key", s.h.prices.On(s.t.Context()))
	got, month := s.statuses()
	want := map[string]string{
		"Salary": "due", "Evening classes": "paid x", "Rent": "paid x", "Heating": "paid x", "Water": "due", "Internet": "due",
		"Phone": "late", "Boiler service": "aside", "Parking permit": "aside", "Tram pass": "paid x", "Main account": "due x",
		"Choir": "due", "Film club": "due",
	}
	if !maps.Equal(got, want) {
		s.t.Errorf("the plan says %v", got)
	}
	if month.Left != 1034_70 || month.In != 3310_00 || month.Out != 2275_30 || month.Paid != 1370_30 || month.ToArrive != 3150_00 {
		s.t.Errorf("the month comes to %+v", month)
	}
}

func showsSeveralNoKey(s shown) {
	s.t.Helper()
	showsSeveral(s)
	s.is("there is no key", !s.h.prices.On(s.t.Context()))
	_, list := s.owned(alex)
	s.is("the fund has a typed price", slices.ContainsFunc(list.Assets, func(a model.AssetRow) bool {
		return a.Name == "Example Bond Fund" && a.Symbol == "" && a.Price != nil && *a.Price == 138_200_000
	}))
}

func showsSeveralNoPlan(s shown) {
	s.t.Helper()
	showsSeveral(s)
	s.is("there is no plan", len(s.month().Lines) == 0)
	found, err := s.h.view.Repeats(s.t.Context(), s.person(alex))
	if err != nil {
		s.t.Fatal(err)
	}
	var got []string
	for _, r := range found {
		s.is(r.Name+" is paid from the pocket", r.Account.ID == devbank.Pocket)
		day := r.Monthday
		if r.Every == model.EveryWeek {
			day = r.Weekday
		}
		got = append(got, fmt.Sprintf("%s %d %s %d", r.Name, r.Amount, r.Every, day))
	}
	want := []string{
		"Example Employer 315000 month 25", "Evening classes 16000 month 4", "Example Lettings 98000 month 1",
		"Heating 7200 month 6", "Water 2400 month 18", "Internet 3800 month 22", "Tram pass 5600 month 2",
		"To Main account 26000 week 5", "Choir 2200 month 11", "Film club 900 month 19",
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		s.t.Errorf("what repeats is %q", got)
	}
}

func showsSeveralStale(s shown) {
	s.t.Helper()
	ctx := s.t.Context()
	sample := s.connection(devbank.SampleBank)
	s.is("Sample Bank is to be connected again", !sample.Connected(s.start))
	example := s.connection(devbank.Example)
	s.is("Example Bank is connected and does not answer", example.Connected(s.start) && example.LastTry.After(s.account(devbank.Pocket).LastRead))
	s.about("the pocket's last read", s.account(devbank.Pocket).LastRead, s.start.AddDate(0, 0, -6))
	_, list := s.owned(alex)
	for _, a := range list.Assets {
		if a.Name == "Example Bond Fund" {
			s.is("the fund keeps a week's old price, marked", a.PriceDay == "2027-02-02" && a.Old)
		}
	}
	_, err := s.h.prices.Search(ctx, "EXB")
	s.is("the price source is down", errors.Is(err, model.ErrPriceSource))
	got, _ := s.statuses()
	s.is("the plan cannot tell of the phone", got["Phone"] == "unknown")
}

func TestThePretendPriceSourceAnswersTheAppsOwnPriceServiceAndRefusesAnotherKey(t *testing.T) {
	t.Parallel()
	h := open(t, severalStart)
	ctx := t.Context()
	if _, err := h.prices.SetKey(ctx, "another"); !errors.Is(err, model.ErrKeyRefused) {
		t.Fatalf("another key gives %v", err)
	}
	if _, err := h.prices.SetKey(ctx, "example"); err != nil {
		t.Fatal(err)
	}
	found, err := h.prices.Search(ctx, "exb")
	if err != nil || len(found) != 3 {
		t.Fatalf("a search for exb gives %+v, %v", found, err)
	}
	q, err := h.prices.Price(ctx, "EXBF.AMS")
	if err != nil || q != (model.Quote{Price: 138_200_000, Currency: "EUR", Day: "2027-02-09"}) {
		t.Errorf("the fund is %+v, %v", q, err)
	}
}

// The household's day is behind the machine's here, as the several- states' is once their day is past.
func TestWhatIsAddedInAHouseholdIsStampedByItsClock(t *testing.T) {
	t.Parallel()
	start := time.Date(2020, time.February, 10, 12, 30, 0, 0, devbank.Zone)
	h := open(t, start)
	ctx := t.Context()
	if err := h.alone(ctx); err != nil {
		t.Fatal(err)
	}
	admin, err := h.store.PersonByEmail(ctx, alex)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.store.SetPriceKey(ctx, model.PriceKey{Key: priceKey, State: model.KeyWorking}); err != nil {
		t.Fatal(err)
	}
	share := model.AssetInput{Kind: model.AssetShares, Name: "Example Bond Fund", Symbol: "EXBF.AMS", Currency: "EUR", Counted: 100_000_000, SetOn: "2020-02-10"}
	if _, err := h.store.AddAsset(ctx, admin, share); err != nil {
		t.Fatal(err)
	}
	line := model.PlanLine{Name: "Rent", Amount: 980_00, Currency: "EUR", Every: model.EveryMonth, Monthday: 1}
	if _, err := h.store.AddPlanLines(ctx, admin, []model.PlanLine{line}); err != nil {
		t.Fatal(err)
	}
	plan, err := h.store.Plan(ctx, admin, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := model.DateOf(plan.Lines[0].Created.In(devbank.Zone)); got != "2020-02-10" {
		t.Errorf("the line was made on %s", got)
	}

	// The loop looks at once, and next a minute on.
	looking, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); h.prices.Run(looking) }()
	defer func() { stop(); <-done }()
	for range 200 {
		assets, err := h.store.Assets(ctx, admin)
		if err != nil {
			t.Fatal(err)
		}
		if q := assets[0].Quote; q != nil && q.Day == "2020-02-07" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("the share has no price")
}

// The set-up moves the household's clock, and a request signed before a move back is turned down.
func TestNoBankIsStillBeingReadWhenAHouseholdWithSeveralAccountsIsSetUp(t *testing.T) {
	t.Parallel()
	h := open(t, severalStart)
	_, sample := devbank.Several(0)
	h.bank.Serve(sample)
	h.bank.SlowDown(devbank.SampleBank, 50*time.Millisecond)
	if err := severalAccounts(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	for _, a := range look(t, h).Accounts {
		if a.BalanceRead.IsZero() {
			t.Errorf("%s was not read yet", a.Name)
		}
	}
}

func TestTheRateSourceLeavesTheTotalOfAHouseholdWithSeveralAccountsAsItWas(t *testing.T) {
	t.Parallel()
	h := open(t, severalStart)
	if err := severalAccounts(t.Context(), h); err != nil {
		t.Fatal(err)
	}
	ratesRun(t, h, 2) // today is asked for first, and kept before the next day is
	s := look(t, h)
	page, err := h.view.Accounts(t.Context(), s.person(alex))
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 15476_13 {
		t.Errorf("the accounts come to %d", page.Total)
	}
}

func TestASeveralStateStandsOnItsOwnDayUnlessAnotherIsGiven(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args []string
		day  model.Date
	}{
		{[]string{"-state", "several-stale"}, "2027-02-10"},
		{[]string{"-state", "several-stale", "-day", "2027-03-01"}, "2027-03-01"},
	} {
		if o, err := parse(tc.args, t.Output()); err != nil || model.DateOf(o.start) != tc.day {
			t.Errorf("%q starts at %s (%v)", tc.args, o.start, err)
		}
	}
}
