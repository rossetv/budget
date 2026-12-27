package main

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/rossetv/budget/internal/devbank"
	"github.com/rossetv/budget/internal/model"
)

// severalDay is the day the households with several accounts stand on, unless the command line says another.
const severalDay = "2027-02-10"

// several says which of what a household with several accounts has.
type several struct {
	key, plan bool
	heating   model.Cents // February's
}

func severalAccounts(ctx context.Context, h *household) error {
	return h.several(ctx, several{key: true, plan: true, heating: 74_30})
}

func severalNoKey(ctx context.Context, h *household) error {
	return h.several(ctx, several{plan: true, heating: 74_30})
}

func severalNoPlan(ctx context.Context, h *household) error {
	return h.several(ctx, several{key: true, heating: 72_00})
}

func (h *household) several(ctx context.Context, what several) error {
	read := h.start.Add(-4 * time.Minute)
	if err := h.severalBanks(ctx, read, what.heating); err != nil {
		return err
	}
	admin, err := h.store.PersonByEmail(ctx, alex)
	if err != nil {
		return err
	}
	if err := h.keepByHand(ctx, admin, what.key, read); err != nil {
		return err
	}
	if !what.plan {
		return nil
	}
	return h.addPlan(ctx, admin)
}

// addPlan makes Alex's plan as of two months back: a line is not late for a day before it was made.
func (h *household) addPlan(ctx context.Context, admin model.Person) error {
	now := h.clock.now()
	h.clock.set(h.start.AddDate(0, -2, 0))
	_, err := h.store.AddPlanLines(ctx, admin, planLines())
	h.clock.set(now)
	return err
}

// severalStale is the household of several-accounts after a week in which the price source was down, one
// bank stopped answering and the access to the other ended.
func severalStale(ctx context.Context, h *household) error {
	read := h.start.AddDate(0, 0, -6)
	if err := h.severalBanks(ctx, read, 74_30); err != nil {
		return err
	}
	admin, err := h.store.PersonByEmail(ctx, alex)
	if err != nil {
		return err
	}
	// The last prices came a week ago.
	if err := h.keepByHand(ctx, admin, true, h.start.AddDate(0, 0, -7)); err != nil {
		return err
	}
	if err := h.addPlan(ctx, admin); err != nil {
		return err
	}
	h.noPrices.Store(true)
	h.clock.set(h.start)
	h.bank.GoDown(devbank.Example)
	h.bank.EndAccess(devbank.SampleBank)
	return h.read(ctx)
}

// severalBanks connects both banks as of the moment given, with the Main account counting, Sam ticked on the
// dollar savings and given an account.
func (h *household) severalBanks(ctx context.Context, at time.Time, heating model.Cents) error {
	h.clock.set(at)
	// The source would put its own rate of today in place of the one the figures are worked out with.
	h.noRates.Store(true)
	example, sample := devbank.Several(heating)
	// What was booked since is not there yet; the balances stay the ones the screens are to show.
	h.bank.Serve(example.Without(at, at.AddDate(1, 0, 0)))
	h.bank.Serve(sample.Without(at, at.AddDate(1, 0, 0)))
	approveSample := func(ctx context.Context) error { return h.approve(ctx, devbank.SampleBank) }
	if err := inTurn(ctx, h.moveIn, h.severalRates, h.approveExample, approveSample, h.countMain, h.settle); err != nil {
		return err
	}
	admin, err := h.store.PersonByEmail(ctx, alex)
	if err != nil {
		return err
	}
	member, err := h.store.PersonByEmail(ctx, sam)
	if err != nil {
		return err
	}
	if err := h.store.SetViewers(ctx, admin, devbank.Dollars, []int64{member.ID}); err != nil {
		return err
	}
	return h.store.GiveAccount(ctx, admin, devbank.SamsOwn, member.ID)
}

// severalRates keeps one made-up rate for every day of the last months: a euro is 1.08 dollars and 503.10 tenge.
func (h *household) severalRates(ctx context.Context) error {
	today := model.DateOf(h.start.In(devbank.Zone))
	for back := range 110 {
		day := model.DayRates{Day: today.AddDays(-back), PerUnit: map[string]float64{"EUR": 503.1, "USD": 503.1 / 1.08, "GBP": 593}}
		if err := h.store.SaveRates(ctx, day, false); err != nil {
			return err
		}
	}
	return nil
}

// keepByHand adds what Alex keeps by hand, some days before the round that last looked up prices, and leaves
// the clock at that moment. Without a key the fund has a typed price, and the share keeps the price it had.
func (h *household) keepByHand(ctx context.Context, admin model.Person, key bool, lookedUp time.Time) error {
	h.clock.set(lookedUp.AddDate(0, 0, -3))
	const units = 100_000_000
	fund := model.AssetInput{Kind: model.AssetShares, Name: "Example Bond Fund", Currency: "EUR", Counted: 42 * units}
	if key {
		fund.Symbol, fund.Exchange = "EXBF.AMS", "Amsterdam"
	} else {
		fund.Price = 138_200_000
	}
	ids := []string{}
	for _, in := range []model.AssetInput{
		fund,
		{Kind: model.AssetCash, Name: "Cash, US dollars", Currency: "USD", Amount: 300_00},
		{Kind: model.AssetCash, Name: "Cash, tenge", Currency: "KZT", Amount: 150_000_00},
		{Kind: model.AssetShares, Name: "Sample Energy Trust", Symbol: "SMEN.DEX", Exchange: "Frankfurt", Currency: "EUR", Counted: 10 * units},
	} {
		checked, err := h.view.CheckAsset(ctx, admin, in)
		if err != nil {
			return err
		}
		id, err := h.store.AddAsset(ctx, admin, checked)
		if err != nil {
			return err
		}
		ids = append(ids, id)
	}
	member, err := h.store.PersonByEmail(ctx, sam)
	if err != nil {
		return err
	}
	if err := h.store.SetAssetViewers(ctx, admin, ids[2], []int64{member.ID}); err != nil {
		return err
	}
	h.clock.set(lookedUp)
	if key {
		if err := h.store.SetPriceKey(ctx, model.PriceKey{Key: priceKey, State: model.KeyWorking, LookedUp: lookedUp}); err != nil {
			return err
		}
	}
	for _, l := range listed {
		if l.Symbol != "SMEN.DEX" && (l.Symbol != "EXBF.AMS" || !key) {
			continue
		}
		on := l.last
		if on == "" {
			on = workingDayBefore(model.DateOf(lookedUp.UTC()))
		}
		price, err := micros(l.close)
		if err != nil {
			return err
		}
		row := model.PriceRow{Listing: l.Listing, Price: price, Day: on, AskedAt: lookedUp, AnsweredAt: lookedUp}
		if err := h.store.SavePrice(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// micros reads a close of the pretend source, which has four decimals.
func micros(price string) (model.Micros, error) {
	n, err := strconv.ParseInt(strings.Replace(price, ".", "", 1), 10, 64)
	return model.Micros(n * 100), err
}

// planLines is Alex's plan, all of it paid from and into the pocket.
func planLines() []model.PlanLine {
	line := func(name string, amount model.Cents, section, group string) model.PlanLine {
		return model.PlanLine{Name: name, Amount: amount, Currency: "EUR", Section: section, Group: group, Account: devbank.Pocket}
	}
	monthly := func(name string, amount model.Cents, day int, section, group string) model.PlanLine {
		l := line(name, amount, section, group)
		l.Every, l.Monthday = model.EveryMonth, day
		return l
	}
	yearly := func(name string, amount model.Cents, first model.Date) model.PlanLine {
		l := line(name, amount, "Home", "Once a year")
		l.Every, l.Start = model.EveryYear, first
		return l
	}
	incoming := func(name string, amount model.Cents, day int) model.PlanLine {
		l := monthly(name, amount, day, "", "")
		l.Incoming = true
		return l
	}
	heating := monthly("Heating", 72_00, 6, "Home", "Utilities")
	heating.Varies = true
	permit := yearly("Parking permit", 60_00, "2027-04-01")
	permit.ByHand = true
	budget := line("Main account", 260_00, "Every day", "")
	budget.Every, budget.Weekday = model.EveryWeek, 5
	return []model.PlanLine{
		incoming("Salary", 3150_00, 25),
		incoming("Evening classes", 160_00, 4),
		monthly("Rent", 980_00, 1, "Home", ""),
		heating,
		monthly("Water", 24_00, 18, "Home", "Utilities"),
		monthly("Internet", 38_00, 22, "Home", "Utilities"),
		monthly("Phone", 17_00, 8, "Home", "Utilities"),
		yearly("Boiler service", 120_00, "2027-11-01"),
		permit,
		monthly("Tram pass", 56_00, 2, "Getting around", ""),
		budget,
		monthly("Choir", 22_00, 11, "Free time", "Memberships"),
		monthly("Film club", 9_00, 19, "Free time", "Memberships"),
	}
}
