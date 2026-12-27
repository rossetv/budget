package view

import (
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// subscription is one payment a month on the same day of each given month of 2027.
func subscription(name string, day string, amount model.Cents, months ...string) []model.Entry {
	var out []model.Entry
	for _, m := range months {
		out = append(out, purchaseAt(model.Date("2027-"+m+"-"+day), name, "", amount))
	}
	return out
}

// regularHome is read on Tuesday 4 May 2027, in a week with a budget of 200. StreamBox went from 11.99 to 13.99
// on 8 April and is due on the 8th; Cloudnest is 54 on the 6th; Old Gym stopped coming after March.
func regularHome(t *testing.T) *home {
	t.Helper()
	var rows []model.Entry
	rows = append(rows, subscription("StreamBox", "08", 1199, "01", "02", "03")...)
	rows = append(rows, subscription("StreamBox", "08", 1399, "04")...)
	rows = append(rows, subscription("Cloudnest", "06", 5400, "02", "03", "04")...)
	rows = append(rows, subscription("Old Gym", "12", 2500, "01", "02", "03")...)
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 100000, rows...)
	h.weeklyBudget(20000)
	return h
}

// weeklyBudget sets a budget by hand for weeks that begin on a Monday.
func (h *home) weeklyBudget(amount model.Cents) {
	h.t.Helper()
	h.must(h.store.ChangeBudgets(h.t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{{Budget: model.Budget{Amount: amount, Currency: "EUR", Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}}}, nil
	}))
}

func (h *home) regular(p model.Person) model.RegularPage {
	h.t.Helper()
	page, err := h.Regular(h.t.Context(), p)
	h.must(err)
	return page
}

func find(t *testing.T, list []model.RegularPayment, name string) model.RegularPayment {
	t.Helper()
	for _, p := range list {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("%s is not in %+v", name, list)
	return model.RegularPayment{}
}

func free(p model.RegularPage) model.Cents {
	if p.Free == nil {
		return -1 << 60
	}
	return *p.Free
}

func TestWithNoBudgetAllOfTheBalanceIsFreeButWhatIsToCome(t *testing.T) {
	t.Parallel()
	rows := subscription("StreamBox", "08", 1199, "01", "02", "03", "04")
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 100000, rows...)
	page := h.regular(h.alex)
	if free(page) != 100000-1199 || page.Left != nil || len(page.Coming) != 1 {
		t.Errorf("free %d, left %v, coming %d", free(page), page.Left, len(page.Coming))
	}
	if got := asJSON(t, page); !contains(got, `"left":null`) {
		t.Errorf("sent %s", got)
	}
}

func TestAFlagKeepsTheDayOfThePaymentThatRaisedItEvenWhereAMemberIsNotShownIt(t *testing.T) {
	t.Parallel()
	h := regularHome(t)
	h.limit(h.sam, model.LookBackPeriod) // from 3 May: nothing before it is shown
	page := h.regular(h.sam)
	gym := find(t, page.Stopped, "Old Gym")
	if gym.LastSeen != "" || gym.FlagDay != "2027-03-12" {
		t.Errorf("Old Gym: last seen %q, flag day %q", gym.LastSeen, gym.FlagDay)
	}
	if got := find(t, h.regular(h.alex).Coming, "StreamBox"); got.FlagDay != "2027-04-08" {
		t.Errorf("StreamBox flag day %q, want the day of the first payment at the new price", got.FlagDay)
	}
	if got := find(t, page.Coming, "Cloudnest"); got.FlagDay != "" {
		t.Errorf("a payment with no flag has flag day %q", got.FlagDay)
	}
	if contains(asJSON(t, gym), "FlagDay") || contains(asJSON(t, gym), "2027-03-12") {
		t.Error("the flag day is sent to the page")
	}
}

func TestWhatIsStillToComeTakesFromWhatIsFreeToSpend(t *testing.T) {
	t.Parallel()
	h := regularHome(t)
	page := h.regular(h.alex)
	stream := find(t, page.Coming, "StreamBox")
	if stream.Amount != 1399 || stream.Flag != model.RegularUp || stream.Previous == nil || *stream.Previous != 1199 ||
		stream.Next != "2027-05-08" || stream.Cadence != model.CadenceMonthly || stream.Day != 8 {
		t.Errorf("StreamBox: %+v", stream)
	}
	if page.ComingSum != 6799 || len(page.Coming) != 2 || free(page) != 100000-6799 {
		t.Errorf("still to come %d in %d, free %d", page.ComingSum, len(page.Coming), free(page))
	}
	if page.Left == nil || *page.Left != 20000 || page.Last != "2027-05-09" {
		t.Errorf("left %v, last day %s", page.Left, page.Last)
	}
	if got := h.period(h.alex, 0).Period.StillToCome; got == nil || *got != (model.StillToCome{Amount: 6799, By: "2027-05-09", Count: 2}) {
		t.Errorf("the period says %+v", got)
	}

	// Leaving Cloudnest out keeps it listed, faded, and takes it off both sums.
	h.must(h.store.SetLeftOut(t.Context(), find(t, page.Coming, "Cloudnest").Stream, true))
	page = h.regular(h.alex)
	if !find(t, page.Coming, "Cloudnest").LeftOut || page.ComingSum != 1399 || free(page) != 100000-1399 {
		t.Errorf("with Cloudnest left out: %d, free %d, %+v", page.ComingSum, free(page), page.Coming)
	}
	if got := h.period(h.alex, 0).Period.StillToCome; got == nil || got.Amount != 1399 || got.Count != 1 {
		t.Errorf("the period says %+v", got)
	}
}

func TestAStoppedPaymentIsListedAndNotCounted(t *testing.T) {
	t.Parallel()
	h := regularHome(t)
	page := h.regular(h.alex)
	gym := find(t, page.Stopped, "Old Gym")
	if gym.Flag != model.RegularStopped || gym.LastSeen != "2027-03-12" || gym.Next != "" {
		t.Errorf("Old Gym: %+v", gym)
	}
	for _, p := range append(page.Coming, page.Later...) {
		if p.Name == "Old Gym" {
			t.Errorf("Old Gym is also in %+v", p)
		}
	}
}

func TestEachWeeklyPaymentUpToTheEndOfALongerPeriodIsStillToCome(t *testing.T) {
	t.Parallel()
	var rows []model.Entry
	for _, d := range []model.Date{"2027-04-09", "2027-04-16", "2027-04-23", "2027-04-30"} {
		rows = append(rows, purchaseAt(d, "Pool", "", 800))
	}
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 100000, rows...)
	h.setBudget(model.Rhythm{Every: model.Monthly, Day: 1})
	page := h.regular(h.alex)
	pool := find(t, page.Coming, "Pool")
	if pool.Cadence != model.CadenceWeekly || pool.Day != 5 || pool.Next != "2027-05-07" {
		t.Errorf("Pool: %+v", pool)
	}
	if page.ComingSum != 4*800 { // the 7th, 14th, 21st and 28th
		t.Errorf("still to come %d", page.ComingSum)
	}
	if got := h.period(h.alex, 0).Period.StillToCome; got == nil || got.Count != 4 || got.By != "2027-05-31" {
		t.Errorf("the period says %+v", got)
	}
}

func TestThePeriodSaysNothingWhenNothingIsStillToCome(t *testing.T) {
	t.Parallel()
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 100000, purchaseAt("2027-05-03", "Kestrel Market", "", 500))
	if got := h.period(h.alex, 0).Period.StillToCome; got != nil {
		t.Errorf("got %+v", got)
	}
	if got := asJSON(t, h.period(h.alex, 0).Period); len(got) == 0 || contains(got, "stillToCome") {
		t.Errorf("sent %s", got)
	}
	h = regularHome(t)
	if got := h.period(h.alex, 1).Period.StillToCome; got != nil {
		t.Errorf("an earlier period says %+v", got)
	}
}

func contains(s, part string) bool {
	for i := 0; i+len(part) <= len(s); i++ {
		if s[i:i+len(part)] == part {
			return true
		}
	}
	return false
}

func TestAMemberSeesTheHouseholdsRegularPaymentsButNothingFromBeforeTheirLookBack(t *testing.T) {
	t.Parallel()
	h := regularHome(t)
	h.limit(h.sam, model.LookBackMonth) // from the week of 5 April

	page := h.regular(h.sam)
	stream := find(t, page.Coming, "StreamBox")
	if stream.Amount != 1399 || stream.Previous != nil || stream.Flag != model.RegularNone || stream.LastSeen != "2027-04-08" {
		t.Errorf("the price before the look-back shows: %+v", stream)
	}
	gym := find(t, page.Stopped, "Old Gym")
	if gym.LastSeen != "" || gym.Amount != 0 || gym.Flag != model.RegularStopped {
		t.Errorf("the gym shows what was paid before the look-back: %+v", gym)
	}
	if page.ComingSum != 6799 || free(page) != free(h.regular(h.alex)) {
		t.Errorf("still to come %d, free %d", page.ComingSum, free(page))
	}
	if find(t, h.regular(h.alex).Stopped, "Old Gym").LastSeen != "2027-03-12" {
		t.Error("the admin lost the gym's date")
	}

	// Last paid before the look-back, it is still the household's commitment: its next charge shows, the date it was
	// last paid does not.
	h.limit(h.sam, model.LookBackPeriod) // from 3 May
	cloud := find(t, h.regular(h.sam).Coming, "Cloudnest")
	if cloud.Amount != 5400 || cloud.LastSeen != "" || cloud.Next != "2027-05-06" {
		t.Errorf("Cloudnest: %+v", cloud)
	}
	if got := h.regular(h.sam); got.ComingSum != 6799 || free(got) != free(h.regular(h.alex)) {
		t.Errorf("hiding an amount changed what is still to come: %d, free %d", got.ComingSum, free(got))
	}
}

func TestAMemberIsNotShownAnOldPriceFromBeforeTheirLookBack(t *testing.T) {
	t.Parallel()
	// The price rose on 1 May; the payment before it came early, on 28 March, before the week of 29 March that
	// a month back starts from, though a month before the rise is 1 April.
	var rows []model.Entry
	rows = append(rows, subscription("StreamBox", "01", 1199, "02", "03")...)
	rows = append(rows, purchaseAt("2027-03-28", "StreamBox", "", 1199), purchaseAt("2027-05-01", "StreamBox", "", 1399))
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 100000, rows...)
	h.limit(h.sam, model.LookBackMonth)

	if got := find(t, h.regular(h.alex).Later, "StreamBox"); got.Previous == nil || *got.Previous != 1199 || got.Flag != model.RegularUp {
		t.Fatalf("the admin lost the old price: %+v", got)
	}
	got := find(t, h.regular(h.sam).Later, "StreamBox")
	if got.Previous != nil || got.Flag != model.RegularNone || got.Amount != 1399 {
		t.Errorf("the old price from 28 March shows: %+v", got)
	}
}

func TestAPaymentListedWithALaterDateInThePeriodIsNotStillToCome(t *testing.T) {
	t.Parallel()
	rows := subscription("Cloudnest", "06", 5400, "02", "03", "04", "05")
	h, _ := oneAccount(t, "2027-05-05T12:00:00Z", 100000, rows...)
	h.weeklyBudget(20000)
	page := h.regular(h.alex)
	if len(page.Coming) != 0 || page.ComingSum != 0 || *page.Left != 14600 || free(page) != 100000 {
		t.Errorf("coming %d (%d), left %d, free %d", len(page.Coming), page.ComingSum, *page.Left, free(page))
	}
}

func TestAPaymentThePersonExcludedIsPaidThoughItsMoneyCountsNowhere(t *testing.T) {
	t.Parallel()
	rows := subscription("Cloudnest", "04", 5400, "02", "03", "04", "05")
	h, _ := oneAccount(t, "2027-05-05T12:00:00Z", 100000, rows...)
	h.weeklyBudget(20000)
	for _, p := range h.purchases(h.alex).Purchases {
		if p.Date == "2027-05-04" {
			h.must(h.store.SetExcluded(t.Context(), p.ID, true))
		}
	}
	page := h.regular(h.alex)
	if len(page.Coming) != 0 || page.ComingSum != 0 || *page.Left != 20000 || free(page) != 100000 {
		t.Errorf("coming %d (%d), left %d, free %d", len(page.Coming), page.ComingSum, *page.Left, free(page))
	}
}

// billsHome is read on Tuesday 4 May 2027, in a week with a budget of 1,500: rent of 1,000 was paid on Monday,
// 20 was spent today, and power of 90 is due on Friday.
func billsHome(t *testing.T, balance model.Cents) *home {
	t.Helper()
	rows := subscription("Rent", "03", 100000, "02", "03", "04", "05")
	rows = append(rows, subscription("Power", "07", 9000, "02", "03", "04")...)
	rows = append(rows, purchaseAt("2027-05-04", "Corner Grocer", "", 2000))
	h, _ := oneAccount(t, "2027-05-04T12:00:00Z", balance, rows...)
	h.weeklyBudget(150000)
	return h
}

func TestThePaceCarriesForwardOnlyWhatIsNotARegularPaymentAndAddsTheOnesDue(t *testing.T) {
	t.Parallel()
	h := billsHome(t, 250000)
	// 20 in two days makes 50 in the five to come, and power makes 90.
	want := model.Pace{Kind: model.PaceLeft, Amount: 250000 - 14000}
	if got := h.period(h.alex, 0).Period.Now.Pace; got == nil || *got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestAPaymentLeftOutIsNotAddedToThePace(t *testing.T) {
	t.Parallel()
	h := billsHome(t, 250000)
	h.must(h.store.SetLeftOut(t.Context(), find(t, h.regular(h.alex).Coming, "Power").Stream, true))
	want := model.Pace{Kind: model.PaceLeft, Amount: 250000 - 5000}
	if got := h.period(h.alex, 0).Period.Now.Pace; got == nil || *got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestTheMoneyRunsOutOnTheDayTheDuePaymentTakesIt(t *testing.T) {
	t.Parallel()
	h := billsHome(t, 9500)
	want := model.Pace{Kind: model.PaceRunsOut, RunsOut: "2027-05-07", DaysBefore: 3, Amount: 14000 - 9500}
	if got := h.period(h.alex, 0).Period.Now.Pace; got == nil || *got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestRentPaidADayLateAtANewPriceIsNotStillToCome(t *testing.T) {
	t.Parallel()
	for _, rent := range []model.Cents{100000, 105000} {
		rows := subscription("Rent", "03", 100000, "02", "03", "04")
		rows = append(rows, purchaseAt("2027-05-04", "Rent", "", rent), purchaseAt("2027-05-04", "Corner Grocer", "", 2000))
		h, _ := oneAccount(t, "2027-05-04T12:00:00Z", 250000, rows...)
		h.weeklyBudget(150000)
		if got := h.regular(h.alex).ComingSum; got != 0 {
			t.Errorf("rent of %d: still to come %d", rent, got)
		}
		// 20 in two days makes 50 in the five to come.
		want := model.Pace{Kind: model.PaceLeft, Amount: 250000 - 5000}
		if got := h.period(h.alex, 0).Period.Now.Pace; got == nil || *got != want {
			t.Errorf("rent of %d: got %+v, want %+v", rent, got, want)
		}
	}
}

func TestOnePurchaseTakenByTwoRhythmsIsPaidOnce(t *testing.T) {
	t.Parallel()
	var rows []model.Entry
	// Mondays, Wednesdays and Fridays make a Monday and a Friday rhythm, and Wednesday is within reach of both.
	for _, monday := range []model.Date{"2027-04-05", "2027-04-12", "2027-04-19", "2027-04-26", "2027-05-03"} {
		for _, after := range []int{0, 2, 4} {
			rows = append(rows, purchaseAt(monday.AddDays(after), "Ferryline", "", 1200))
		}
	}
	h, _ := oneAccount(t, "2027-05-08T12:00:00Z", 100000, rows...)
	s, err := h.look(t.Context(), h.alex)
	h.must(err)
	c, err := s.conversion(t.Context(), "2027-05-08")
	h.must(err)
	page, _, bills, err := h.View.regular(t.Context(), s, c)
	h.must(err)
	if streams := len(page.Coming) + len(page.Later) + len(page.Stopped); streams != 2 || bills.Paid != 3600 {
		t.Errorf("%d streams paid %d this week, want 2 and 3600", streams, bills.Paid)
	}
}

func TestFreeToSpendCountsTheExtraAsThePageDoes(t *testing.T) {
	t.Parallel()
	// Still to come is 67.99 and the budget is 200.
	for _, c := range []struct {
		name    string
		balance model.Cents
		rate    float64
		want    model.Cents
	}{
		{name: "extra on top of the budget", balance: 100000, want: 100000 - 6799},
		{name: "a balance below zero", balance: -5000, want: -5000 - 6799},
		{name: "short of what is to come", balance: 1000, want: 1000 - 6799},
		{name: "another currency", balance: 100007, rate: 503.37},
		{name: "short in another currency", balance: -5003, rate: 503.37},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := regularHome(t)
			h.read(h.connection(),
				counted("main", c.balance))
			if c.rate != 0 {
				h.currency(h.alex, "KZT")
				h.with(fakeRates{"2027-05-04": c.rate})
			}
			page, period := h.regular(h.alex), h.period(h.alex, 0).Period
			if period.StillToCome == nil || period.Now.Extra == 0 && c.name != "short of what is to come" {
				t.Fatalf("the state is not made: %+v, still to come %v", period.Now, period.StillToCome)
			}
			// The sum the page makes of the period's answer.
			shown := period.Now.BudgetLeft + period.Now.Extra - period.StillToCome.Amount
			if free(page) != shown {
				t.Errorf("free %d, the page says %d", free(page), shown)
			}
			if c.rate == 0 && free(page) != c.want {
				t.Errorf("free %d, want %d", free(page), c.want)
			}
		})
	}
}

// connection is the one the household's bank is read through.
func (h *home) connection() int64 {
	h.t.Helper()
	l, err := h.store.Ledger(h.t.Context())
	h.must(err)
	return l.Connections[0].ID
}
