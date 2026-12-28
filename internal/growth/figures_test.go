package growth

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

var eur = model.CurrencyOf("EUR")

const one = model.Units(1e8)

// units is n hundredths of a unit.
func units(hundredths int) model.Units { return model.Units(hundredths) * one / 100 }

// price is n cents.
func price(cents int) model.Micros { return model.Micros(cents) * 10_000 }

func buy(day model.Date, u model.Units, cents int, fee model.Cents) model.ShareMove {
	return model.ShareMove{ID: "b" + string(day), Kind: model.MoveBuy, Day: day, Units: u, Price: price(cents), Fee: fee}
}

func sell(day model.Date, u model.Units, cents int, fee model.Cents) model.ShareMove {
	return model.ShareMove{ID: "s" + string(day), Kind: model.MoveSell, Day: day, Units: u, Price: price(cents), Fee: fee}
}

func closes(pairs ...any) []Close {
	var out []Close
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, Close{model.Date(pairs[i].(string)), price(pairs[i+1].(int))})
	}
	return out
}

func work1(t *testing.T, in Input) Figures {
	t.Helper()
	f, err := Work(in)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// show writes a figure that may be absent.
func show[T any](p *T) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprint(*p)
}

func check(t *testing.T, what string, got, want any) {
	t.Helper()
	if g, w := fmt.Sprint(got), fmt.Sprint(want); g != w {
		t.Errorf("%s = %s, want %s", what, g, w)
	}
}

func held(t *testing.T, f Figures, total, dated, undated model.Units) {
	t.Helper()
	check(t, "held, dated, undated", []model.Units{f.Held, f.Dated, f.Undated}, []model.Units{total, dated, undated})
}

func periods(ps []Period) []string {
	var out []string
	for _, p := range ps {
		out = append(out, fmt.Sprintf("%s %s..%s %s %s", p.Key, p.From, p.To, show(p.Change), show(p.Money)))
	}
	return out
}

// monthly is a holding bought into every month of 2025, with 42 units typed in January 2026.
func monthly() Input {
	in := Input{
		Ledger:   model.ShareLedger{Counted: 42 * one, CountedOn: "2026-01-15"},
		Currency: eur,
		Closes:   closes("2024-12-31", 8000, "2025-12-31", 10000, "2026-01-30", 11000),
		Latest:   &Close{"2026-01-30", price(11000)},
		Today:    "2026-01-31",
	}
	for i := range 12 {
		u := 2 * one
		if i >= 8 {
			u = one
		}
		in.Ledger.Moves = append(in.Ledger.Moves, buy(model.Date(fmt.Sprintf("2025-%02d-05", i+1)), u, 9000, 100))
	}
	return in
}

func TestUnitsTypedBeforeAnyPurchaseAreUndatedAndKeepTheirWorth(t *testing.T) {
	in := monthly()
	in.Ledger.Moves = nil
	f := work1(t, in)
	held(t, f, 42*one, 0, 42*one)
	check(t, "worth, undated worth", show(f.Worth)+" "+show(f.UndatedWorth), "462000 462000")
	check(t, "growth, made", show(f.Growth)+" "+show(f.Made), "- -")
	check(t, "provisional", f.Provisional, true)
	check(t, "years", periods(f.Years), []string{
		"2026 2025-12-31..2026-01-30 1000 -",
		"2025 2024-12-31..2025-12-31 2500 -",
	})
}

func TestPurchasesBeforeTheCountComeOutOfTheUndatedUnits(t *testing.T) {
	f := work1(t, monthly())
	held(t, f, 42*one, 20*one, 22*one)
	// 20 units at 90.00 with 12 fees of 1.00.
	check(t, "paid, dated worth, grown, growth", fmt.Sprint(f.Paid, " ", show(f.DatedWorth), " ", show(f.Grown), " ", show(f.Growth)),
		"181200 220000 38800 2140")
	check(t, "undated worth", show(f.UndatedWorth), "242000")
	m := f.Moves[0]
	check(t, "first purchase", fmt.Sprint(m.InCount, m.Left, " ", show(m.Paid), " ", show(m.Worth), " ", show(m.Grown), " ", show(m.Growth), " ", show(m.Yearly)),
		"true 200000000 18100 22000 3900 2150 2000")
	check(t, "a later one is under a year old", show(f.Moves[1].Yearly), "-")
	for _, m := range f.Moves {
		if m.Growth == nil {
			t.Errorf("purchase of %s has no growth", m.Day)
		}
	}
}

func TestAPurchaseAfterTheCountAddsToTheTotal(t *testing.T) {
	in := monthly()
	in.Ledger.Moves = append(in.Ledger.Moves, buy("2026-02-02", units(180), 11000, 0))
	in.Today = "2026-02-03"
	f := work1(t, in)
	held(t, f, units(4380), units(2180), 22*one)
	check(t, "in count", f.Moves[12].InCount, false)
}

func TestASaleTakesTheOldestPurchases(t *testing.T) {
	in := monthly()
	in.Ledger.Moves = append(in.Ledger.Moves, sell("2026-01-20", 5*one, 11000, 300))
	f := work1(t, in)
	held(t, f, 37*one, 15*one, 22*one)
	var left []model.Units
	for _, m := range f.Moves[:4] {
		left = append(left, m.Left/one)
	}
	check(t, "left of the oldest four", left, []int{0, 0, 1, 2})
	// 550.00 less 3.00, less two lots of 181.00 and half a third.
	s := f.Moves[12]
	check(t, "made, on", show(s.Made)+" "+fmt.Sprint(s.MadeOn/one), "9450 5")
	check(t, "total made", show(f.Made), "9450")
	check(t, "paid for what is held", f.Paid, model.Cents(181200-45250))
}

func TestRemovingAPurchaseALaterSaleNeedsIsRefusedNamingTheSale(t *testing.T) {
	sale := sell("2026-03-01", 3*one, 100, 0)
	l := model.ShareLedger{Counted: 0, CountedOn: "2026-01-01", Moves: []model.ShareMove{buy("2026-02-01", 2*one, 100, 0), sale}}
	_, err := Work(Input{Ledger: l, Currency: eur, Today: "2026-04-01"})
	var short *ShortSaleError
	if !errors.As(err, &short) {
		t.Fatalf("err = %v", err)
	}
	check(t, "sale and held", fmt.Sprint(short.Sale.ID, short.Held/one), fmt.Sprint(sale.ID, 2))
	if _, _, err := Held(l, "2026-01-01"); !errors.As(err, &short) {
		t.Errorf("Held on a day before the sale: %v", err)
	}
}

func TestASaleBeforeTheCountLeavesTheTotal(t *testing.T) {
	l := model.ShareLedger{Counted: 42 * one, CountedOn: "2026-02-09", Moves: []model.ShareMove{
		buy("2025-12-01", 20*one, 100, 0), sell("2026-01-10", 5*one, 110, 0),
	}}
	f := work1(t, Input{Ledger: l, Currency: eur, Today: "2026-03-01"})
	held(t, f, 42*one, 15*one, 27*one)
	d, u, err := Held(l, "2025-12-31")
	if err != nil {
		t.Fatal(err)
	}
	check(t, "before the count day", []model.Units{d / one, u}, []int{20, 0})
}

func TestASaleBeforeTheCountNeedsNoPurchaseButHasNoMadeForTheRest(t *testing.T) {
	l := model.ShareLedger{Counted: 10 * one, CountedOn: "2026-02-09", Moves: []model.ShareMove{
		buy("2025-12-01", one, 100, 0), sell("2026-01-10", 3*one, 200, 30),
	}}
	f := work1(t, Input{Ledger: l, Currency: eur, Today: "2026-03-01"})
	held(t, f, 10*one, 0, 10*one)
	// A third of 6.00 less 0.30, less the 1.00 paid.
	check(t, "made, on", show(f.Moves[1].Made)+" "+fmt.Sprint(f.Moves[1].MadeOn/one), "90 1")
	l.CountedOn, l.Counted = "", 0
	if _, err := Work(Input{Ledger: l, Currency: eur, Today: "2026-03-01"}); err == nil {
		t.Error("with no typed count the uncovered sale was taken")
	}
}

func TestPartSalesShareOutAFeeWithoutLosingACent(t *testing.T) {
	l := model.ShareLedger{Moves: []model.ShareMove{
		buy("2026-01-01", 3*one, 100, 100),
		sell("2026-01-02", one, 200, 0), sell("2026-01-03", one, 200, 0), sell("2026-01-04", one, 200, 0),
	}}
	f := work1(t, Input{Ledger: l, Currency: eur, Today: "2026-02-01"})
	// Each made 66.67 cents and all of them 200.
	check(t, "each", []string{show(f.Moves[1].Made), show(f.Moves[2].Made), show(f.Moves[3].Made)}, []int{67, 67, 67})
	check(t, "all", show(f.Made), "200")
	check(t, "paid", f.Paid, 0)
	check(t, "a purchase all sold", fmt.Sprint(f.Moves[0].Left, " ", show(f.Moves[0].Paid), " ", show(f.Moves[0].Worth)), "0 0 -")
}

func TestEachPurchaseCostsWholeCentsSoThatEverySumAgrees(t *testing.T) {
	// Each comes to half a cent over 1.00, so unrounded the two would add up to a cent less than their rows.
	a, b := buy("2026-01-05", one/2, 201, 0), buy("2026-01-06", one/2, 201, 0)
	f := work1(t, Input{Ledger: model.ShareLedger{Counted: 3 * one, CountedOn: "2026-01-10", Moves: []model.ShareMove{a, b}},
		Currency: eur, Latest: &Close{"2026-01-30", price(333)}, Today: "2026-01-30",
		Closes: closes("2025-12-31", 250)})
	check(t, "rows and card", []model.Cents{*f.Moves[0].Paid, *f.Moves[1].Paid, f.Paid}, []model.Cents{101, 101, 202})
	check(t, "paid, grown and undated add up", f.Paid+*f.Grown+*f.UndatedWorth, *f.Worth)
}

func TestPeriodsGoFromTheCloseBeforeThem(t *testing.T) {
	in := Input{
		Ledger:   model.ShareLedger{Moves: []model.ShareMove{buy("2025-11-10", one, 1000, 0), sell("2025-11-20", one, 1300, 0)}},
		Currency: eur,
		// A year ago to the day has no close, so the last twelve months start at the one before it.
		Closes: closes("2024-12-24", 500, "2025-09-30", 700, "2025-10-15", 850, "2025-10-31", 1000, "2025-11-28", 1200, "2025-12-31", 1500),
		Today:  "2025-12-31",
	}
	f := work1(t, in)
	check(t, "years", periods(f.Years), []string{
		"last-12 2024-12-24..2025-12-31 20000 300",
		"2025 2024-12-24..2025-12-31 20000 300",
	})
	check(t, "months", periods(f.Months), []string{
		"2025-12 2025-11-28..2025-12-31 2500 -",
		"2025-11 2025-10-31..2025-11-28 2000 300",
		"2025-10 2025-09-30..2025-10-31 4290 -",
	})
}

// weekly is a close each seventh day from one day up to another.
func weekly(from, to model.Date) []Close {
	var out []Close
	for d := from; d <= to; d = d.AddDays(7) {
		out = append(out, Close{d, price(1000)})
	}
	return out
}

func keys(ps []Period) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Key)
	}
	return out
}

func TestAMonthWithNoCloseInItIsLeftOutThoughSomethingWasDoneInIt(t *testing.T) {
	in := Input{Currency: eur, Closes: closes("2026-01-30", 1000, "2026-02-27", 1100), Today: "2026-03-02"}
	in.Ledger.Moves = []model.ShareMove{buy("2026-03-02", one, 1150, 0)}
	check(t, "months", periods(work1(t, in).Months), []string{"2026-02 2026-01-30..2026-02-27 1000 -"})
}

func TestAPeriodTheSourceFellSilentInIsNotShownAsWhole(t *testing.T) {
	f := work1(t, Input{Currency: eur, Today: "2026-12-23", Closes: weekly("2025-09-05", "2026-11-06")})
	check(t, "months", keys(f.Months)[:2], []string{"2026-10", "2026-09"})
	check(t, "years", keys(f.Years), []string{"last-12", "2026"})
	check(t, "so far to", []model.Date{f.Years[0].To, f.Years[1].To}, []model.Date{"2026-11-06", "2026-11-06"})
}

func TestAPeriodNeedsACloseNearItsStartAndItsEnd(t *testing.T) {
	// Nothing between 20 March and 17 July 2026.
	in := Input{Currency: eur, Today: "2026-09-30",
		Closes: append(weekly("2025-07-18", "2026-03-20"), weekly("2026-07-17", "2026-09-25")...)}
	f := work1(t, in)
	// March lacks its last eleven days, April to June have no close and July starts from March's.
	check(t, "months", keys(f.Months)[:4], []string{"2026-09", "2026-08", "2026-02", "2026-01"})
	check(t, "years", keys(f.Years), []string{"last-12", "2026"})

	for first, want := range map[model.Date]int{"2025-09-20": 1, "2025-09-19": 0} {
		in.Closes = closes(string(first), 1000, "2026-09-25", 1100)
		n := 0
		for _, k := range keys(work1(t, in).Years) {
			if k == "last-12" {
				n++
			}
		}
		check(t, "last 12 months with a close "+string(first), n, want)
	}
}

func TestAYearWithNoCloseYetIsLeftOut(t *testing.T) {
	f := work1(t, Input{
		Ledger:   model.ShareLedger{Moves: []model.ShareMove{buy("2027-01-02", one, 900, 0)}},
		Currency: eur, Today: "2027-01-02", Closes: weekly("2025-12-26", "2026-12-25"),
	})
	check(t, "years", keys(f.Years), []string{"last-12", "2026"})
	check(t, "newest month", f.Months[0].Key, "2026-12")
}

func TestWithoutClosesOrAPriceTheFiguresAreAbsent(t *testing.T) {
	in := monthly()
	in.Closes = nil
	f := work1(t, in)
	check(t, "periods, line", fmt.Sprint(len(f.Years), len(f.Months), len(f.Line)), "0 0 0")
	check(t, "worth at the typed price", show(f.Worth), "462000")

	in = monthly()
	in.Latest = nil
	f = work1(t, in)
	check(t, "totals", show(f.Worth)+show(f.DatedWorth)+show(f.UndatedWorth)+show(f.Grown)+show(f.Growth), "-----")
	check(t, "a purchase", show(f.Moves[0].Worth)+show(f.Moves[0].Growth)+show(f.Moves[0].Yearly), "---")
	check(t, "paid", f.Paid, model.Cents(181200))
}

func TestTheLineHasEachCloseFromTheFirstPurchase(t *testing.T) {
	in := monthly()
	in.Latest = &Close{"2026-01-31", price(12000)}
	f := work1(t, in)
	check(t, "line", f.Line, []Point{
		{"2025-12-31", 200000, 181200}, {"2026-01-30", 220000, 181200}, {"2026-01-31", 240000, 181200},
	})
}

func TestTheLinesLastPointIsWhatIsHeldNow(t *testing.T) {
	in := monthly()
	in.Today = "2026-02-03"
	in.Ledger.Moves = append(in.Ledger.Moves, sell("2026-02-02", 5*one, 11000, 0), buy("2026-02-03", 3*one, 11000, 200))
	f := work1(t, in)
	check(t, "last point", f.Line[len(f.Line)-1], Point{"2026-02-03", *f.DatedWorth, f.Paid})
}

func TestAPercentageIsRoundedOnceToATenth(t *testing.T) {
	// Up 11.6487%, which rounded to hundredths and then to tenths would read 11.7.
	in := Input{
		Ledger:   model.ShareLedger{Moves: []model.ShareMove{buy("2025-03-02", one, 1_000_000, 0)}},
		Currency: eur,
		Closes:   closes("2025-12-31", 1_000_000, "2026-03-02", 1_116_487),
		Latest:   &Close{"2026-03-02", price(1_116_487)},
		Today:    "2026-03-02",
	}
	f := work1(t, in)
	m := f.Moves[0]
	check(t, "holding, purchase, yearly, year", []string{show(f.Growth), show(m.Growth), show(m.Yearly), show(f.Years[0].Change)},
		[]string{"1160", "1160", "1160", "1160"})
	for cents, want := range map[int]string{1_000_500: "10", 999_500: "-10", 1_000_499: "0"} {
		in.Latest = &Close{"2026-03-02", price(cents)}
		check(t, fmt.Sprint("growth at ", cents), show(work1(t, in).Growth), want)
	}
}

func TestACloseMoreThanFortyPercentFromTheOneBeforeIsAJump(t *testing.T) {
	in := Input{Currency: eur, Today: "2026-03-01", Closes: closes(
		"2026-01-01", 1000, "2026-01-02", 1400, "2026-01-03", 1961, "2026-01-04", 1177, "2026-01-05", 707,
	)}
	check(t, "jumps", work1(t, in).Jumps, []model.Date{"2026-01-03"})
	in.Latest = &Close{"2026-01-06", price(100)}
	check(t, "jumps with the latest price", work1(t, in).Jumps, []model.Date{"2026-01-03", "2026-01-06"})
}

func TestMoneyTooLargeToGiveIsAnError(t *testing.T) {
	m := buy("2026-01-01", model.MaxFigure, 100, 0)
	m.Price = model.MaxFigure
	_, err := Work(Input{Ledger: model.ShareLedger{Moves: []model.ShareMove{m}}, Currency: eur, Today: "2026-02-01"})
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("err = %v", err)
	}
}

func TestAYearBeforeTheTwentyNinthOfFebruaryIsTheTwentyEighth(t *testing.T) {
	check(t, "days", []model.Date{yearBefore("2028-02-29"), yearBefore("2028-03-01")}, []model.Date{"2027-02-28", "2027-03-01"})
}

func TestTheOrderOfTakingIsTheSameHoweverMovesAreEntered(t *testing.T) {
	a, b := buy("2026-01-01", one, 100, 0), buy("2026-01-01", one, 100, 5)
	a.ID, b.ID = "2", "1"
	got := inOrder([]model.ShareMove{b, a})
	if !slices.Equal(got, []model.ShareMove{a, b}) {
		t.Errorf("order = %v", got)
	}
}

func TestPurchasesPastTheCountAreNotInIt(t *testing.T) {
	l := model.ShareLedger{Counted: one, CountedOn: "2026-02-01", Moves: []model.ShareMove{buy("2026-01-01", 2*one, 100, 0)}}
	f := work1(t, Input{Ledger: l, Currency: eur, Today: "2026-03-01"})
	held(t, f, 2*one, 2*one, 0)
	check(t, "in count", f.Moves[0].InCount, false)
}

func TestTwinMovesAreTakenByTheirIDs(t *testing.T) {
	a, b := buy("2026-01-01", one, 100, 0), buy("2026-01-01", one, 100, 0)
	a.ID, b.ID = "1", "2"
	got := inOrder([]model.ShareMove{b, a})
	if !slices.Equal(got, []model.ShareMove{a, b}) {
		t.Errorf("order = %v", got)
	}
}

func TestUnitsGotForNothingHaveMoneyFromTheirFirstMonth(t *testing.T) {
	f := work1(t, Input{
		Ledger:   model.ShareLedger{Moves: []model.ShareMove{buy("2026-02-05", 10*one, 0, 0)}},
		Currency: eur,
		Closes:   closes("2025-12-31", 900, "2026-01-30", 1000, "2026-02-27", 1200, "2026-03-09", 1300),
		Today:    "2026-03-09",
	})
	check(t, "February", periods(f.Months)[1], "2026-02 2026-01-30..2026-02-27 2000 12000")
	check(t, "2026", periods(f.Years)[0], "2026 2025-12-31..2026-03-09 4440 13000")
}

func TestOnOneDayPurchasesComeBeforeSales(t *testing.T) {
	// The sale is the cheaper of the two, so that only the kind can put the purchase first.
	l := model.ShareLedger{Moves: []model.ShareMove{sell("2026-01-05", one, 90, 0), buy("2026-01-05", one, 100, 0)}}
	f := work1(t, Input{Ledger: l, Currency: eur, Today: "2026-02-01"})
	held(t, f, 0, 0, 0)
}

func TestACountOfNothingCoversNoSale(t *testing.T) {
	l := model.ShareLedger{CountedOn: "2026-02-01", Moves: []model.ShareMove{sell("2026-01-05", one, 100, 0)}}
	_, err := Work(Input{Ledger: l, Currency: eur, Today: "2026-03-01"})
	var short *ShortSaleError
	if !errors.As(err, &short) {
		t.Errorf("err = %v", err)
	}
}

func TestAMoveOnTheCountDayIsInTheCount(t *testing.T) {
	l := model.ShareLedger{Counted: one, CountedOn: "2026-02-01", Moves: []model.ShareMove{buy("2026-02-01", one, 100, 0)}}
	f := work1(t, Input{Ledger: l, Currency: eur, Today: "2026-03-01"})
	check(t, "in count", f.Moves[0].InCount, true)
}

func TestACountIsCoveredOnlyByPurchasesStillHeldAtTheEndOfItsDay(t *testing.T) {
	for _, c := range []struct {
		name    string
		counted model.Units
		moves   []model.ShareMove
		covered bool
	}{
		{"bought and sold after the count day", 10 * one,
			[]model.ShareMove{buy("2026-02-02", 10*one, 100, 0), sell("2026-02-03", 10*one, 100, 0)}, false},
		{"sold with no purchase", 42 * one, []model.ShareMove{sell("2026-02-02", 42*one, 100, 0)}, false},
		{"dated in full", 20 * one, []model.ShareMove{buy("2026-02-01", 20*one, 100, 0)}, true},
		{"dated in full, sold later", 20 * one,
			[]model.ShareMove{buy("2026-01-05", 20*one, 100, 0), sell("2026-02-02", 20*one, 100, 0)}, true},
		{"short by a broker's rounding", one, []model.ShareMove{buy("2026-01-05", one-rest+1, 100, 0)}, true},
		{"short by more", one, []model.ShareMove{buy("2026-01-05", one-rest, 100, 0)}, false},
		{"a count of nothing and no purchase", 0, nil, false},
	} {
		l := model.ShareLedger{Counted: c.counted, CountedOn: "2026-02-01", Moves: c.moves}
		check(t, c.name, work1(t, Input{Ledger: l, Currency: eur, Today: "2026-03-01"}).Covered, c.covered)
	}
}

func TestGrowthAYearShowsFromExactlyOneYearAfterThePurchase(t *testing.T) {
	f := work1(t, Input{
		Ledger:   model.ShareLedger{Moves: []model.ShareMove{buy("2025-03-01", one, 100, 0), buy("2025-03-02", one, 100, 0)}},
		Currency: eur,
		Latest:   &Close{"2026-03-01", price(110)},
		Today:    "2026-03-01",
	})
	check(t, "a year a year", []string{show(f.Moves[0].Yearly), show(f.Moves[1].Yearly)}, []string{"1000", "-"})
}

func TestTheNewerOfTheLastCloseAndTheLatestPriceWinsAndTheLatestOnOneDay(t *testing.T) {
	in := Input{
		Ledger:   model.ShareLedger{Counted: one, CountedOn: "2026-01-01"},
		Currency: eur,
		Closes:   closes("2026-01-30", 1000, "2026-02-02", 1200),
		Today:    "2026-02-02",
	}
	for day, want := range map[model.Date]string{"2026-02-01": "1200", "2026-02-02": "1100"} {
		in.Latest = &Close{day, price(1100)}
		check(t, "worth with the latest price of "+string(day), show(work1(t, in).Worth), want)
	}
}

func TestThirteenMonthsAreListedAndTheRunningOnesAreSoFar(t *testing.T) {
	in := Input{Currency: eur, Today: "2026-01-15", Closes: weekly("2024-11-29", "2026-01-15")}
	f := work1(t, in)
	var soFar []string
	for _, p := range append(slices.Clone(f.Months), f.Years...) {
		if p.SoFar {
			soFar = append(soFar, p.Key)
		}
	}
	check(t, "months", len(f.Months), 13)
	check(t, "first and last month", []string{f.Months[0].Key, f.Months[len(f.Months)-1].Key}, []string{"2026-01", "2025-01"})
	check(t, "so far", soFar, []string{"2026-01", "last-12", "2026"})
}

func TestTheLineStopsAtToday(t *testing.T) {
	f := work1(t, Input{
		Ledger:   model.ShareLedger{Moves: []model.ShareMove{buy("2026-01-01", one, 100, 0)}},
		Currency: eur,
		Closes:   closes("2026-01-02", 100, "2026-01-03", 110),
		Today:    "2026-01-02",
	})
	check(t, "line", f.Line, []Point{{"2026-01-02", 100, 100}})
}

func TestAMonthInWhichNoDatedUnitsWereHeldHasNoMoney(t *testing.T) {
	for name, l := range map[string]model.ShareLedger{
		"a sale of units with no date": {Counted: 5 * one, CountedOn: "2026-01-10", Moves: []model.ShareMove{sell("2026-02-05", one, 1100, 0)}},
		"all sold the day before it":   {Moves: []model.ShareMove{buy("2026-01-31", one, 1000, 0), sell("2026-01-31", one, 1100, 0)}},
	} {
		f := work1(t, Input{Ledger: l, Currency: eur, Today: "2026-03-09",
			Closes: closes("2025-12-31", 900, "2026-01-30", 1000, "2026-02-27", 1200, "2026-03-09", 1300)})
		check(t, name, periods(f.Months)[1], "2026-02 2026-01-30..2026-02-27 2000 -")
	}
}

// split is a fund bought at 100.00, split 10 for 1 on 2 February 2026, and bought again after.
func split() Input {
	return Input{
		Ledger:   model.ShareLedger{Moves: []model.ShareMove{buy("2025-01-06", one, 10000, 0), buy("2026-03-02", one, 1100, 0)}},
		Currency: eur,
		Closes: closes("2024-12-31", 9000, "2025-12-31", 11000, "2026-01-30", 12000, "2026-02-02", 1200,
			"2026-02-27", 1100, "2026-03-31", 1300),
		Latest: &Close{"2026-03-31", price(1300)},
		Today:  "2026-03-31",
	}
}

func TestNoGrowthOrGainIsGivenAcrossAJump(t *testing.T) {
	f := work1(t, split())
	check(t, "this year", periods(f.Years)[0], "2026 2025-12-31..2026-03-31 - -")
	check(t, "the year before the jump", periods(f.Years)[1], "2025 2024-12-31..2025-12-31 2220 1000")
	check(t, "months", periods(f.Months)[:3], []string{
		"2026-03 2026-02-27..2026-03-31 1820 400",
		"2026-02 2026-01-30..2026-02-27 - -",
		"2026-01 2025-12-31..2026-01-30 910 1000",
	})
	old, later := f.Moves[0], f.Moves[1]
	check(t, "bought before", []string{show(old.Paid), show(old.Worth), show(old.Grown), show(old.Growth), show(old.Yearly)},
		[]string{"10000", "1300", "-", "-", "-"})
	check(t, "bought after", []string{show(later.Grown), show(later.Growth)}, []string{"200", "1820"})
	check(t, "all", []string{show(f.Worth), fmt.Sprint(f.Paid), show(f.Grown), show(f.Growth)}, []string{"2600", "11100", "-", "-"})
}

func TestTheWholeGrowsAgainOnceNothingFromBeforeAJumpIsHeld(t *testing.T) {
	in := split()
	in.Ledger.Moves = append(in.Ledger.Moves, sell("2026-03-03", one, 1100, 0))
	f := work1(t, in)
	check(t, "grown", []string{show(f.Grown), show(f.Growth)}, []string{"200", "1820"})
}

func TestASaleAcrossAJumpHasNothingMadeAndNeitherHasTheTotal(t *testing.T) {
	in := split()
	in.Ledger.Moves = []model.ShareMove{
		buy("2025-01-06", 10*one, 10000, 0), sell("2025-06-02", one, 11000, 0), sell("2026-03-02", 9*one, 1000, 0),
		buy("2026-03-03", one, 1000, 0), sell("2026-03-04", one, 1200, 0),
	}
	f := work1(t, in)
	check(t, "made by each sale", []string{show(f.Moves[1].Made), show(f.Moves[2].Made), show(f.Moves[4].Made)},
		[]string{"1000", "-", "200"})
	check(t, "made in all", show(f.Made), "-")
}

func TestTheLineHasATradeAfterTheLastCloseAtItsOwnDay(t *testing.T) {
	in := monthly()
	in.Today = "2026-02-03"
	in.Ledger.Moves = append(in.Ledger.Moves, sell("2026-02-02", 5*one, 11000, 0), buy("2026-02-03", 3*one, 11000, 200))
	f := work1(t, in)
	// 20 units at the close; the sale takes the first purchases, the last one adds 332.00.
	check(t, "line", f.Line[len(f.Line)-3:], []Point{
		{"2026-01-30", 220000, 181200}, {"2026-02-02", 165000, 135950}, {"2026-02-03", 198000, 169150},
	})
}

func TestPaidStepsOnTheDayOfEachMove(t *testing.T) {
	in := Input{Currency: eur, Today: "2026-03-09", Ledger: model.ShareLedger{Moves: []model.ShareMove{
		sell("2026-02-05", one, 1500, 0), buy("2026-01-05", 2*one, 1000, 0), buy("2026-01-05", one, 1300, 0),
	}}}
	check(t, "steps", work1(t, in).Steps, []Step{{"2026-01-05", 3300}, {"2026-02-05", 2300}})
}

func TestThePeriodOfTheYearBeforeThe29thOfFebruaryBeginsAtThe28th(t *testing.T) {
	f := work1(t, Input{Currency: eur, Today: "2028-02-29",
		Closes: closes("2027-02-28", 1000, "2027-03-01", 1200, "2028-02-29", 1100)})
	check(t, "last 12 months", periods(f.Years)[0], "last-12 2027-02-28..2028-02-29 1000 -")
}
