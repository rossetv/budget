package view

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// planHome is Alex with a counted main account and a savings pot of their own, read on 20 April 2027.
func planHome(t *testing.T, entries ...model.Entry) *home {
	t.Helper()
	h := newHome(t, "2027-04-20T12:00:00Z")
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90),
		account("main", "Main account, Current, EUR, ending 5678", "IE29AIBK93115212345678"), account("pot", "Savings pot", "IE29AIBK93115212340000"))
	h.count("main")
	rows := map[string][]model.Entry{}
	for _, e := range entries {
		rows[e.Account] = append(rows[e.Account], e)
	}
	h.read(conn, counted("main", 100000, rows["main"]...), leftOut("pot", rows["pot"]...))
	h.setUp()
	return h
}

func paidOut(account, reference string, day model.Date, amount model.Cents, to model.Party, text ...string) model.Entry {
	return model.Entry{Account: account, Reference: reference, Status: model.StatusBooked, Amount: amount, Currency: "EUR",
		Kind: model.EntryTransfer, BookingDate: day, Creditor: to, Text: text}
}

func monthlyLine(name, account string, day int, amount model.Cents) model.PlanLine {
	return model.PlanLine{Name: name, Account: account, Amount: amount, Currency: "EUR", Every: model.EveryMonth, Monthday: day}
}

func (h *home) planLines(p model.Person, lines ...model.PlanLine) []string {
	h.t.Helper()
	ids, err := h.store.AddPlanLines(h.t.Context(), p, lines)
	h.must(err)
	return ids
}

func (h *home) planOf(p, of model.Person) model.PlanMonth {
	h.t.Helper()
	month, err := h.Plan(h.t.Context(), p, of.ID)
	h.must(err)
	return month
}

func TestPlanATransferToOnesOwnAccountTicksItsLine(t *testing.T) {
	t.Parallel()
	own := model.Party{Name: holder, IBAN: "IE29AIBK93115212340000"}
	h := planHome(t, paidOut("main", "1", "2027-04-02", 20000, own, "To savings"))
	h.planLines(h.alex, monthlyLine("Savings", "main", 1, 20000))
	got := h.planOf(h.alex, h.alex)
	line := got.Lines[0]
	if line.Status != "paid" || *line.Times[0].Day != "2027-04-02" || *line.Times[0].By != "bank" {
		t.Errorf("the line is %s: %+v", line.Status, line.Times)
	}
	if got.Out != 20000 || got.Paid != 20000 || got.Left != -20000 || got.Month != "2027-04" || got.Currency.Code != "EUR" || !got.Mine {
		t.Errorf("got %+v", got)
	}
	if line.Account == nil || *line.Account != (model.PlanAccount{ID: "main", Name: "Main account"}) {
		t.Errorf("the account is %+v", line.Account)
	}
}

func TestPlanAPendingPaymentTicksItsLine(t *testing.T) {
	t.Parallel()
	pending := paidOut("main", "1", "2027-04-25", 500, model.Party{Name: "Corner Gym"})
	pending.Status = model.StatusPending
	h := planHome(t, pending)
	h.planLines(h.alex, monthlyLine("Gym", "main", 25, 500), monthlyLine("Choir", "main", 24, 900))
	h.now = moment(t, "2027-04-28T12:00:00Z")
	lines := h.planOf(h.alex, h.alex).Lines
	if lines[0].Status != "paid" || *lines[0].Times[0].Day != "2027-04-25" {
		t.Errorf("the line with the hold is %+v", lines[0])
	}
	// The other has no payment, and its account has not been read since its day.
	if l := lines[1]; l.Status != "unknown" || l.NotReadSince == nil || *l.NotReadSince != "2027-04-20" {
		t.Errorf("the line with none is %+v", l)
	}
}

// Picked by hand, the later of two payments of one amount stays the one shown as paid.
func TestPlanThePickedPaymentOfTwoAlikeIsKept(t *testing.T) {
	t.Parallel()
	gym := model.Party{Name: "Corner Gym"}
	h := planHome(t, paidOut("main", "1", "2027-04-02", 3000, gym), paidOut("main", "2", "2027-04-19", 3000, gym))
	id := h.planLines(h.alex, monthlyLine("Gym", "main", 5, 3000))[0]
	paid, amount := true, model.Cents(3000)
	h.must(h.store.TickPlanLine(t.Context(), h.alex, id, "2027-04-05", &paid, &amount, "main", "2027-04-19"))
	if got := h.planOf(h.alex, h.alex).Lines[0].Times[0]; got.Day == nil || *got.Day != "2027-04-19" {
		t.Errorf("got %+v", got)
	}
}

func TestPlanALineLateInOnesOwnPlanIsGivenForTheAlert(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	// A line is late only for days since it was made, and the store stamps it with the real clock.
	h.now = time.Now().AddDate(0, 1, 0)
	ids := h.planLines(h.alex, monthlyLine("Rent", "", h.now.AddDate(0, 0, -7).Day(), 500))
	late, err := h.LatePlanLines(t.Context(), h.alex)
	h.must(err)
	if len(late) != 1 || late[0].Line != ids[0] || late[0].Name != "Rent" {
		t.Errorf("late: %+v", late)
	}
}

func TestPlanDaysAreInThePersonsTimeZone(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	zone := "Pacific/Auckland"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{TimeZone: &zone}))
	h.now = moment(t, "2027-04-30T20:00:00Z")
	if got := h.planOf(h.alex, h.alex); got.Today != "2027-05-01" || got.Month != "2027-05" {
		t.Errorf("today is %s in %s", got.Today, got.Month)
	}
}

func TestPlanPaymentsAreThoseOfTheLinesWindowAndBankKey(t *testing.T) {
	t.Parallel()
	// Neither money coming the other way nor a payment of nothing can be picked for money going out.
	refund := model.Entry{Account: "main", Reference: "4", Status: model.StatusBooked, Credit: true, Amount: 1234, Currency: "EUR",
		Kind: model.EntryTransfer, BookingDate: "2027-04-03", Debtor: model.Party{Name: "Power Co"}}
	h := planHome(t, refund, paidOut("main", "5", "2027-04-04", 0, model.Party{Name: "Power Co"}),
		paidOut("main", "1", "2027-03-05", 900, model.Party{Name: "Old  Power Co"}),
		paidOut("main", "2", "2027-04-03", 1234, model.Party{Name: "Power  CO"}, "ref 0042"),
		paidOut("pot", "3", "2027-04-03", 1234, model.Party{Name: "Power Co"}))
	ids := h.planLines(h.alex, monthlyLine("Heating", "main", 1, 9999))
	got, err := h.PlanPayments(t.Context(), h.alex, ids[0], "2027-04-01")
	h.must(err)
	if len(got) != 1 || got[0].Day != "2027-04-03" || got[0].Amount != 1234 || got[0].Name != "Power  CO" || got[0].Words != "power co" || got[0].ID == "" {
		t.Errorf("got %+v", got)
	}
	var field *model.FieldError
	if _, err := h.PlanPayments(t.Context(), h.alex, ids[0], "2027-04-02"); !errors.As(err, &field) || field.Field != "due" {
		t.Errorf("a day the line does not fall due gives %v", err)
	}
	if _, err := h.PlanPayments(t.Context(), h.sam, ids[0], "2027-04-01"); !errors.Is(err, model.ErrNotFound) {
		t.Errorf("someone else's line gives %v", err)
	}
}

func TestPlanPaymentsCarryTheNameGivenToThePayee(t *testing.T) {
	t.Parallel()
	h := planHome(t, paidOut("main", "1", "2027-04-03", 1234, model.Party{Name: "Power Co"}))
	ids := h.planLines(h.alex, monthlyLine("Heating", "main", 1, 9999))
	h.must(h.store.RenameMerchant(t.Context(), "Power Co", "Light bill"))
	got, err := h.PlanPayments(t.Context(), h.alex, ids[0], "2027-04-01")
	h.must(err)
	if len(got) != 1 || got[0].Name != "Light bill" {
		t.Errorf("got %+v", got)
	}
}

func TestPlanAViewerLearnsNothingOfAnAccountThatIsNotTheirsToSee(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	jamie, err := h.store.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.com", LookBack: model.LookBackEverything})
	h.must(err)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("theirs", "Jamie's own", "IE29AIBK93115212341111"))
	h.must(h.store.GiveAccount(t.Context(), h.alex, "theirs", jamie.ID))
	h.must(h.store.SetViewers(t.Context(), jamie, "theirs", []int64{h.alex.ID}))
	h.read(conn, leftOut("theirs", paidOut("theirs", "9", "2027-04-02", 700, model.Party{Name: "Corner Gym"})))
	pot := paidOut("pot", "8", "2027-04-03", 300, model.Party{Name: "Paper Shop"})
	h.read(1, leftOut("pot", pot))

	paid := true
	amount := model.Cents(700)
	ids := h.planLines(h.alex, monthlyLine("Gym", "theirs", 1, 650), monthlyLine("Paper", "pot", 1, 300))
	h.must(h.store.TickPlanLine(t.Context(), h.alex, ids[0], "2027-04-01", &paid, &amount, "theirs", "2027-04-02"))
	h.must(h.store.SetPlanViewers(t.Context(), h.alex, []int64{h.sam.ID}))

	mine := h.planOf(h.alex, h.alex)
	if mine.Lines[0].Status != "paid" || mine.Paid != 1000 {
		t.Fatalf("the maker sees %+v", mine)
	}
	got := h.planOf(h.sam, h.alex)
	day, byBank, counts, three := model.Date("2027-04-03"), "bank", model.Cents(650), model.Cents(300)
	line := func(id, name string, amount model.Cents) model.PlanMonthLine {
		return model.PlanMonthLine{ID: id, Name: name, Amount: amount, AmountNow: &amount, Currency: "EUR", Every: model.EveryMonth, Monthday: 1}
	}
	gym := line(ids[0], "Gym", 650)
	gym.CountsNow, gym.Status, gym.Times = &counts, "unknown", []model.PlanTime{{Due: "2027-04-01", State: "unknown"}}
	// The maker's own pot: its payment is used, its name is not given.
	paper := line(ids[1], "Paper", 300)
	paper.CountsNow, paper.Status = &three, "paid"
	paper.Times = []model.PlanTime{{Due: "2027-04-01", State: "paid", Day: &day, Amount: &three, AmountNow: &three, By: &byBank}}
	want := model.PlanMonth{Month: "2027-04", Today: "2027-04-20", Currency: mine.Currency, Owner: h.alex.ID,
		Left: -950, Out: 950, Paid: 300, ToPay: 650, LeftOut: []string{}, Lines: []model.PlanMonthLine{gym, paper}}
	if !reflect.DeepEqual(got, want) {
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		t.Errorf("Sam sees\n%s\nwant\n%s", g, w)
	}

	// The amount stays the third person's though they stop sharing and the line is taken off their account.
	h.must(h.store.SetViewers(t.Context(), jamie, "theirs", nil))
	moved := monthlyLine("Gym", "", 1, 650)
	moved.ID = ids[0]
	h.must(h.store.ChangePlanLine(t.Context(), h.alex, moved))
	if got := h.planOf(h.alex, h.alex).Lines[0].Times[0]; got.Amount == nil || *got.Amount != 700 {
		t.Errorf("the maker sees %+v", got)
	}
	after := h.planOf(h.sam, h.alex)
	if l := after.Lines[0]; l.Status != "unknown" || l.Times[0].State != "unknown" || l.Times[0].Amount != nil || after.Paid != 300 {
		t.Errorf("Sam sees %+v", after)
	}
}

func TestPlanAPaymentBeforeTheLookBackNeverMakesALineLate(t *testing.T) {
	t.Parallel()
	// Sam sees from Monday 19 April; that day's line could have been paid on the 17th.
	h := planHome(t, paidOut("main", "1", "2027-04-17", 700, model.Party{Name: "Corner Gym"}))
	h.now = moment(t, "2027-04-21T12:00:00Z")
	h.read(1, counted("main", 100000))
	h.setBudget(model.Rhythm{Every: model.Weekly, Day: 1})
	h.limit(h.sam, model.LookBackPeriod)
	h.planLines(h.sam, model.PlanLine{Name: "Gym", Account: "main", Amount: 700, Currency: "EUR", Every: model.EveryWeek, Weekday: 1})
	got := h.planOf(h.sam, h.sam).Lines[0]
	// The month's earlier weeks are unknown in any case; the 19th is the one the planner calls late.
	i := slices.IndexFunc(got.Times, func(x model.PlanTime) bool { return x.Due == "2027-04-19" })
	if got.Status != "unknown" || got.Times[i].State != "unknown" {
		t.Errorf("Sam's line is %+v", got)
	}
}

func TestPlanNotSharedIsAsOneThatDoesNotExist(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.planLines(h.alex, monthlyLine("Rent", "", 1, 700))
	for _, of := range []int64{h.alex.ID, 999} {
		if _, err := h.Plan(t.Context(), h.sam, of); !errors.Is(err, model.ErrNotFound) {
			t.Errorf("plan of %d gives %v", of, err)
		}
	}
}

func TestPlanOnesOwnSaysWhosePlansWereSharedWithOne(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.planLines(h.alex, monthlyLine("Rent", "", 1, 700))
	if got := h.planOf(h.sam, h.sam).Shared; got == nil || len(got) != 0 {
		t.Errorf("with nothing shared: %#v", got)
	}
	h.must(h.store.SetPlanViewers(t.Context(), h.alex, []int64{h.sam.ID}))
	if got := h.planOf(h.sam, h.sam).Shared; !slices.Equal(got, []int64{h.alex.ID}) {
		t.Errorf("Sam's own plan names %v", got)
	}
	if got := h.planOf(h.sam, h.alex).Shared; got != nil {
		t.Errorf("another's plan names %v", got)
	}
}

func TestPlanATimeSaidNotPaidIsMarkedAsByHandWhateverItsState(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	// A time ticked by hand is late only from the day the line was made.
	h.store.SetClock(func() time.Time { return time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) })
	ids := h.planLines(h.alex, model.PlanLine{Name: "Cleaner", Amount: 500, Currency: "EUR", Every: model.EveryWeek, Weekday: 1, ByHand: true})
	paid := false
	for _, due := range []model.Date{"2027-04-05", "2027-04-26"} {
		h.must(h.store.TickPlanLine(t.Context(), h.alex, ids[0], due, &paid, nil, "", ""))
	}
	var got []string
	for _, x := range h.planOf(h.alex, h.alex).Lines[0].Times {
		by := ""
		if x.By != nil {
			by = *x.By
		}
		got = append(got, string(x.Due)+" "+x.State+" "+by)
	}
	want := []string{"2027-04-05 late hand", "2027-04-12 late ", "2027-04-19 late ", "2027-04-26 due hand"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestPlanALineTooLargeForThePageIsLeftOutAndNamed(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	// Four or five weeks of it in a month are past what the page holds exactly.
	h.planLines(h.alex, model.PlanLine{Name: "Huge", Amount: model.MaxFigure / 2, Currency: "EUR", Every: model.EveryWeek, Weekday: 1},
		monthlyLine("Rent", "main", 5, 1000))
	got := h.planOf(h.alex, h.alex)
	if !slices.Equal(got.LeftOut, []string{"Huge"}) || got.Out != 1000 {
		t.Errorf("out %d, left out %v", got.Out, got.LeftOut)
	}
}

// sharePlan makes a member of Alex's plan of Sam, who from now sees back to Monday 19 April only.
func TestPlanAnOldExchangeRateIsNamedByTheMonthAndTheLineItConverts(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	abroad := monthlyLine("Dollars", "", 1, 300)
	abroad.Currency = "USD"
	h.planLines(h.alex, monthlyLine("Euros", "", 1, 300), abroad)
	for rates, want := range map[model.Date]model.Date{"2027-04-10": "2027-04-10", "2027-04-20": ""} {
		h.with(dayRates{day: rates})
		got := h.planOf(h.alex, h.alex)
		if got.RateDay != want || got.Lines[0].RateDay != "" || got.Lines[1].RateDay != want {
			t.Errorf("rates of %s: month %q, lines %q and %q", rates, got.RateDay, got.Lines[0].RateDay, got.Lines[1].RateDay)
		}
	}
}

func (h *home) sharePlan() {
	h.t.Helper()
	h.must(h.store.SetPlanViewers(h.t.Context(), h.alex, []int64{h.sam.ID}))
}

func TestPlanAViewersLookBackHoldsOnTheMakersOwnAccounts(t *testing.T) {
	t.Parallel()
	h := planHome(t, paidOut("pot", "1", "2027-04-02", 700, model.Party{Name: "Corner Gym"}))
	h.now = moment(t, "2027-04-21T12:00:00Z")
	h.read(1, leftOut("pot"))
	h.setBudget(model.Rhythm{Every: model.Weekly, Day: 1})
	h.limit(h.sam, model.LookBackPeriod)
	h.planLines(h.alex, monthlyLine("Gym", "pot", 1, 700))
	h.sharePlan()
	if got := h.planOf(h.alex, h.alex).Lines[0]; got.Status != "paid" {
		t.Fatalf("the maker sees %+v", got)
	}
	got := h.planOf(h.sam, h.alex).Lines[0]
	if got.Status != "unknown" || got.Times[0].Day != nil || got.Times[0].Amount != nil {
		t.Errorf("Sam sees %+v", got)
	}
}

func TestPlanAHiddenLineSaysNothingButWhenItFallsDue(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	jamie, err := h.store.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.com", LookBack: model.LookBackEverything})
	h.must(err)
	h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("theirs", "Jamie's own", "IE29AIBK93115212341111"))
	h.must(h.store.GiveAccount(t.Context(), h.alex, "theirs", jamie.ID))
	h.must(h.store.SetViewers(t.Context(), jamie, "theirs", []int64{h.alex.ID}))
	byHand := monthlyLine("Past", "theirs", 1, 500)
	byHand.ByHand = true
	h.planLines(h.alex, byHand, monthlyLine("Later", "theirs", 28, 500))
	h.sharePlan()
	got := h.planOf(h.sam, h.alex).Lines
	for i, want := range []string{"unknown", "due"} {
		if l := got[i]; l.Status != want || l.AccountGone || l.Account != nil {
			t.Errorf("%s is %+v, want %s", l.Name, l, want)
		}
	}
}

func TestPlanCurrenciesAreKeptApartAndConverted(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.with(dayRates{day: "2027-04-20"})
	many := account("many", "Travel account", "IE29AIBK93115212342222")
	many.Currency = "XXX"
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), many)
	dollars := paidOut("many", "1", "2027-04-01", 300, model.Party{Name: "Corner Gym"})
	dollars.Currency = "USD"
	h.read(conn, leftOut("many", dollars))
	line := func(name, account, currency string, amount model.Cents) model.PlanLine {
		l := monthlyLine(name, account, 1, amount)
		l.Currency = currency
		return l
	}
	h.planLines(h.alex, line("Euros", "many", "EUR", 300), line("Dollars", "many", "USD", 300), line("Francs", "", "CHF", 100))
	got := h.planOf(h.alex, h.alex)
	if got.Lines[0].Times[0].Day != nil || got.Lines[1].Status != "paid" {
		t.Errorf("the dollars went to %+v", got.Lines[:2])
	}
	// 3.00 dollars at 450/500 are 2.70 euros.
	if got.Out != 300+270 || !slices.Equal(got.LeftOut, []string{"Francs"}) || got.Lines[2].CountsNow != nil {
		t.Errorf("out %d, left out %v", got.Out, got.LeftOut)
	}
}

func TestPlanNoAlertForADayBeforeTheLineWasMade(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.store.SetClock(func() time.Time { return h.now })
	// The 13th is past on the 20th, and recent enough to be worth an alert had the line been there.
	h.planLines(h.alex, monthlyLine("Rent", "main", 13, 500))
	late, err := h.LatePlanLines(t.Context(), h.alex)
	h.must(err)
	if state := h.planOf(h.alex, h.alex).Lines[0].Status; state != "due" || len(late) != 0 {
		t.Errorf("the line is %s, alerted: %+v", state, late)
	}
}

// jamiesAccount is one of Jamie's own, read today, that Alex and Sam are ticked on.
func (h *home) jamiesAccount(entries ...model.Entry) model.Person {
	h.t.Helper()
	jamie, err := h.store.AddPerson(h.t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.com", LookBack: model.LookBackEverything})
	h.must(err)
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("theirs", "Jamie's own", "IE29AIBK93115212341111"))
	h.must(h.store.GiveAccount(h.t.Context(), h.alex, "theirs", jamie.ID))
	h.must(h.store.SetViewers(h.t.Context(), jamie, "theirs", []int64{h.alex.ID, h.sam.ID}))
	h.read(conn, leftOut("theirs", entries...))
	return jamie
}

func TestPlanAPickedPaymentFromBeforeTheViewersLookBackIsNotToldTheViewer(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.now = moment(t, "2027-04-21T12:00:00Z")
	h.jamiesAccount(paidOut("theirs", "1", "2027-04-02", 712, model.Party{Name: "Corner Gym"}))
	h.setBudget(model.Rhythm{Every: model.Weekly, Day: 1})
	h.limit(h.sam, model.LookBackPeriod)
	ids := h.planLines(h.alex, monthlyLine("Gym", "theirs", 1, 700), monthlyLine("Typed", "theirs", 2, 900))
	h.sharePlan()
	paid, picked, typed := true, model.Cents(712), model.Cents(900)
	h.must(h.store.TickPlanLine(t.Context(), h.alex, ids[0], "2027-04-01", &paid, &picked, "theirs", "2027-04-02"))
	h.must(h.store.TickPlanLine(t.Context(), h.alex, ids[1], "2027-04-02", &paid, &typed, "", ""))
	if got := h.planOf(h.alex, h.alex).Lines[0].Times[0]; got.Amount == nil || *got.Amount != 712 {
		t.Fatalf("the maker sees %+v", got)
	}
	got := h.planOf(h.sam, h.alex)
	if l := got.Lines[0]; l.Status != "unknown" || l.Times[0].Amount != nil || got.Paid != 900 {
		t.Errorf("Sam sees %+v, paid %d", l, got.Paid)
	}
	// What the maker typed is their own word, whichever account the line is on.
	if x := got.Lines[1].Times[0]; x.Amount == nil || *x.Amount != 900 {
		t.Errorf("Sam sees the typed amount as %+v", x)
	}
}

func TestPlanNamesDoNotTellThatAPayeesNumberIsSomeonesPrivateAccount(t *testing.T) {
	t.Parallel()
	doe := model.Party{Name: "J Doe", IBAN: "IE29AIBK93115212341111"}
	var rows []model.Entry
	for i, day := range []model.Date{"2027-02-03", "2027-03-03", "2027-04-03"} {
		rows = append(rows, paidOut("pot", string(rune('1'+i)), day, 1234, doe, "REF LINE"))
	}
	h := planHome(t, rows...)
	_, err := h.store.CreateRule(t.Context(), model.CategoryRule{Contains: "doe", Band: model.BandAny, Category: model.CategoryGroceries})
	h.must(err)
	ids := h.planLines(h.alex, monthlyLine("Rent", "pot", 1, 9999))
	named := func() (pick, words, repeat string, category int64) {
		payments, err := h.PlanPayments(t.Context(), h.alex, ids[0], "2027-04-01")
		h.must(err)
		repeats, err := h.Repeats(t.Context(), h.alex)
		h.must(err)
		statement, err := h.AccountEntries(t.Context(), h.alex, "pot", "")
		h.must(err)
		return payments[0].Name, payments[0].Words, repeats[0].Name, statement.Entries[0].CategoryID
	}
	// Jamie connects the account with that number and shows it to nobody.
	h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), account("theirs", "Jamie's own", "IE29AIBK93115212341111"))
	jamie, err := h.store.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.com", LookBack: model.LookBackEverything})
	h.must(err)
	h.must(h.store.GiveAccount(t.Context(), h.alex, "theirs", jamie.ID))
	pick, words, repeat, category := named()
	if pick != "J Doe" || words != "j doe" || repeat != "J Doe" || category != int64(model.CategoryGroceries) {
		t.Errorf("Alex sees %q, %q, %q, category %d", pick, words, repeat, category)
	}
}

func TestPlanAViewersCopyMatchesPaymentsAsTheMakersDoes(t *testing.T) {
	t.Parallel()
	payee := model.Party{Name: "J Doe", IBAN: "IE29AIBK93115212341111"}
	h := planHome(t, paidOut("pot", "1", "2027-04-02", 1234, payee, "REF LINE"))
	jamie := h.jamiesAccount()
	h.must(h.store.SetViewers(t.Context(), jamie, "theirs", []int64{h.alex.ID}))
	h.must(h.store.SetViewers(t.Context(), h.alex, "pot", []int64{h.sam.ID}))
	ids := h.planLines(h.alex, monthlyLine("Rent", "pot", 1, 1000))
	h.must(h.store.LearnWords(t.Context(), h.alex, ids[0], "ref line"))
	h.sharePlan()
	// Sam, who may not see Jamie's account, would name the payee by the statement and find no payment of these words.
	if got := h.planOf(h.sam, h.alex).Lines[0]; got.Status != "paid" {
		t.Errorf("Sam sees %+v", got)
	}
}

func TestPlanAPaidAmountKeepsItsWorthWhenTheLinesCurrencyChanges(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.with(dayRates{day: "2027-04-20"})
	line := monthlyLine("Gym", "", 5, 1000)
	line.ByHand = true
	id := h.planLines(h.alex, line)[0]
	paid, amount := true, model.Cents(1250)
	h.must(h.store.TickPlanLine(t.Context(), h.alex, id, "2027-04-05", &paid, &amount, "", ""))

	line.ID, line.Currency = id, "USD"
	h.must(h.store.ChangePlanLine(t.Context(), h.alex, line))
	got := h.planOf(h.alex, h.alex)
	// 12.50 euros at 450/500 are 13.89 dollars; the sums are still of the 12.50 euros.
	if time := got.Lines[0].Times[0]; *time.Amount != 1389 || *time.Over != 389 {
		t.Errorf("shown as %d, over %v", *time.Amount, time.Over)
	}
	if got.Paid != 1250 || got.Out != 1250 {
		t.Errorf("paid %d of %d", got.Paid, got.Out)
	}

	line.Currency = "CHF"
	h.must(h.store.ChangePlanLine(t.Context(), h.alex, line))
	got = h.planOf(h.alex, h.alex)
	// With no rate for francs the payment is still worth its euros, and there is nothing to show in francs.
	if time := got.Lines[0].Times[0]; time.Amount != nil || time.Over != nil || time.State != "paid" {
		t.Errorf("shown as %+v", time)
	}
	if got.Paid != 1250 || len(got.LeftOut) != 0 {
		t.Errorf("paid %d, left out %v", got.Paid, got.LeftOut)
	}
}

func TestPlanAPaymentThatTicksOffAnotherLineSaysSoAndIsListedLast(t *testing.T) {
	t.Parallel()
	h := planHome(t, paidOut("main", "1", "2027-04-02", 2400, model.Party{Name: "Sample Utility"}),
		paidOut("main", "2", "2027-04-09", 500, model.Party{Name: "Corner Shop"}))
	ids := h.planLines(h.alex, monthlyLine("Water", "main", 18, 2400), monthlyLine("Phone", "main", 8, 1700))
	got, err := h.PlanPayments(t.Context(), h.alex, ids[1], "2027-04-08")
	h.must(err)
	if len(got) != 2 || got[0].Day != "2027-04-09" || got[0].TicksOff != "" || got[1].TicksOff != "Water" {
		t.Errorf("got %+v", got)
	}
}

// change puts to in place of Alex's line with that id, as the page does.
func (h *home) change(id string, to model.PlanLine) {
	h.t.Helper()
	to.ID = id
	words, found, err := h.PlanFound(h.t.Context(), h.alex, to)
	h.must(err)
	to.Words = words
	h.must(h.store.ChangePlanLine(h.t.Context(), h.alex, to, found...))
}

// toldOf is each of a line's times this month: due, state, the payment's day and the amount.
func (h *home) toldOf(line int) (out []string) {
	h.t.Helper()
	for _, x := range h.planOf(h.alex, h.alex).Lines[line].Times {
		one := string(x.Due[5:]) + " " + x.State
		if x.Day != nil {
			one += " " + string((*x.Day)[5:])
		}
		if x.Amount != nil {
			one += " " + strconv.Itoa(int(*x.Amount))
		}
		out = append(out, one)
	}
	return out
}

func TestPlanAChangeTeachesOnlyThePaymentFoundByTheLinesName(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		payee string
		to    model.PlanLine
		words string
	}{
		"found by its amount alone":            {"Harbour Cafe", monthlyLine("Fitness", "main", 5, 2390), ""},
		"named so only from now on":            {"Harbour Cafe", monthlyLine("Harbour", "main", 5, 2390), ""},
		"found by its name, and renamed":       {"Corner Gym", monthlyLine("Fitness", "main", 5, 2390), "corner gym"},
		"found by its name, at another amount": {"Corner Gym", monthlyLine("Gym", "main", 5, 2600), "corner gym"},
		"found by its name, on another day":    {"Corner Gym", monthlyLine("Gym", "main", 9, 2390), ""},
	} {
		h := planHome(t, paidOut("main", "1", "2027-04-04", 2390, model.Party{Name: c.payee}))
		id := h.planLines(h.alex, monthlyLine("Gym", "main", 5, 2390))[0]
		h.change(id, c.to)
		stored, err := h.store.Plan(t.Context(), h.alex, h.alex.ID)
		h.must(err)
		if got := stored.Lines[0].Words; got != c.words {
			t.Errorf("%s: learned %q", name, got)
		}
		if got := h.planOf(h.alex, h.alex).Lines[0]; got.Status != "paid" || *got.Times[0].Day != "2027-04-04" {
			t.Errorf("%s: %+v", name, got.Times)
		}
		// Asked again once the payment is kept by a tick, the answer is no other.
		again := c.to
		again.ID, again.Name = id, "Something else"
		if words, _, err := h.PlanFound(t.Context(), h.alex, again); err != nil || c.payee == "Harbour Cafe" && c.to.Name == "Fitness" && words != "" {
			t.Errorf("%s: then %q, %v", name, words, err)
		}
	}
}

func TestPlanAChangedLineKeepsNoPaymentStillPending(t *testing.T) {
	t.Parallel()
	pay := func(reference string, amount model.Cents, status string) model.Entry {
		e := paidOut("main", reference, "2027-04-18", amount, model.Party{Name: "Corner Gym"})
		e.Status = status
		return e
	}
	for name, c := range map[string]struct {
		first       string
		then        []model.Entry
		gym, second []string
		words       string
	}{
		"the bank drops it": {model.StatusPending, nil, []string{"04-18 late"}, []string{"04-18 late"}, ""},
		"booked at another amount": {model.StatusPending, []model.Entry{pay("2", 2400, model.StatusBooked)},
			[]string{"04-18 paid 04-18 2400"}, []string{"04-18 late"}, ""},
		"booked before the change": {model.StatusBooked, nil, []string{"04-18 paid 04-18 2390"}, []string{"04-18 late"}, "corner gym"},
	} {
		h := planHome(t, pay("1", 2390, c.first))
		ids := h.planLines(h.alex, monthlyLine("Gym", "main", 18, 2390), monthlyLine("Swim", "main", 18, 2420))
		h.change(ids[0], monthlyLine("Fitness", "main", 18, 2390))
		stored, err := h.store.Plan(t.Context(), h.alex, h.alex.ID)
		h.must(err)
		if got := stored.Lines[0].Words; got != c.words {
			t.Errorf("%s: learned %q", name, got)
		}
		// A booked payment is kept even once the bank no longer lists it.
		h.read(1, counted("main", 100000, c.then...))
		if gym, second := h.toldOf(0), h.toldOf(1); !slices.Equal(gym, c.gym) || !slices.Equal(second, c.second) {
			t.Errorf("%s: %q and %q", name, gym, second)
		}
	}
}

func TestPlanARaisedAmountKeepsThisMonthsPaymentAndLooksForTheNewOneNext(t *testing.T) {
	t.Parallel()
	payee := model.Party{Name: "Sample Utility"}
	h := planHome(t, paidOut("main", "1", "2027-03-15", 3800, payee), paidOut("main", "2", "2027-04-15", 3800, payee))
	h.store.SetClock(func() time.Time { return h.now })
	h.now = moment(t, "2027-01-01T12:00:00Z")
	id := h.planLines(h.alex, monthlyLine("Phone", "main", 15, 3800))[0]
	h.now = moment(t, "2027-04-20T12:00:00Z")
	h.change(id, monthlyLine("Phone", "main", 15, 4000))
	if got := h.planOf(h.alex, h.alex); got.Paid != 3800 || got.Out != 3800 || got.Lines[0].Status != "paid" || len(got.Lines[0].LateBefore) != 0 {
		t.Errorf("got %+v", got)
	}
	if late, err := h.LatePlanLines(t.Context(), h.alex); err != nil || len(late) != 0 {
		t.Errorf("alerted of %+v, %v", late, err)
	}
	h.now = moment(t, "2027-05-20T12:00:00Z")
	h.read(1, counted("main", 100000, paidOut("main", "3", "2027-05-14", 3800, payee), paidOut("main", "4", "2027-05-15", 4000, payee)))
	if got := h.toldOf(0); !slices.Equal(got, []string{"05-15 paid 05-15 4000"}) {
		t.Errorf("the next month is %q", got)
	}
}

func TestPlanACorrectedAmountLeavesWhatIsLateLate(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.store.SetClock(func() time.Time { return h.now })
	h.now = moment(t, "2027-01-01T12:00:00Z")
	ids := h.planLines(h.alex, monthlyLine("Rent", "", 1, 90000), monthlyLine("Phone", "main", 1, 3800), monthlyLine("Water", "", 28, 900))
	h.now = moment(t, "2027-04-10T12:00:00Z")
	h.read(1, counted("main", 100000))
	h.change(ids[0], monthlyLine("Rent", "", 1, 95000))
	h.change(ids[1], monthlyLine("Phone", "main", 1, 4000))
	h.change(ids[2], monthlyLine("Water", "", 28, 950))
	got := h.planOf(h.alex, h.alex).Lines
	if got[0].Status != "late" || got[1].Status != "late" || len(got[2].LateBefore) != 1 || got[2].LateBefore[0].Due != "2027-03-28" {
		t.Errorf("got %+v", got)
	}
	if late, err := h.LatePlanLines(t.Context(), h.alex); err != nil || len(late) != 3 {
		t.Errorf("alerted of %+v, %v", late, err)
	}
}

func TestPlanAPendingPaymentIsNotOffered(t *testing.T) {
	t.Parallel()
	pending := paidOut("main", "1", "2027-04-18", 10000, model.Party{Name: "Corner Gym"})
	pending.Status = model.StatusPending
	h := planHome(t, pending, paidOut("main", "2", "2027-04-17", 8740, model.Party{Name: "Corner Shop"}))
	id := h.planLines(h.alex, monthlyLine("Choir", "main", 18, 5000))[0]
	got, err := h.PlanPayments(t.Context(), h.alex, id, "2027-04-18")
	h.must(err)
	if len(got) != 1 || got[0].Amount != 8740 {
		t.Errorf("offered %+v", got)
	}
}

func TestPlanAChangedDayTakesWhatWasPaidWithItAndIsNeverLateForThePast(t *testing.T) {
	t.Parallel()
	payee := model.Party{Name: "Example Lettings"}
	h := planHome(t, paidOut("main", "1", "2027-04-01", 90000, payee),
		paidOut("main", "2", "2027-04-02", 700, payee), paidOut("main", "3", "2027-04-09", 700, payee))
	h.store.SetClock(func() time.Time { return h.now })
	h.now = moment(t, "2027-01-01T12:00:00Z")
	weekly := model.PlanLine{Name: "Cleaner", Account: "main", Amount: 700, Currency: "EUR", Every: model.EveryWeek, Weekday: 5}
	ids := h.planLines(h.alex, monthlyLine("Home", "main", 1, 90000), weekly)
	// A Tuesday: the Friday before went unpaid.
	h.now = moment(t, "2027-04-20T12:00:00Z")
	was, late := h.toldOf(0), h.toldOf(1)
	if !slices.Equal(was, []string{"04-01 paid 04-01 90000"}) || late[2] != "04-16 late" {
		t.Fatalf("before: %q, %q", was, late)
	}
	for day, want := range map[int]string{15: "04-15 paid 04-01 90000", 28: "04-28 paid 04-01 90000"} {
		h.change(ids[0], monthlyLine("Home", "main", day, 90000))
		if got := h.toldOf(0); !slices.Equal(got, []string{want}) || h.planOf(h.alex, h.alex).Paid != 90000+1400 {
			t.Errorf("on the %d: %q", day, got)
		}
	}
	h.change(ids[0], monthlyLine("Home", "main", 1, 90000))
	if got := h.toldOf(0); !slices.Equal(got, was) {
		t.Errorf("back on the 1st: %q", got)
	}

	weekly.Weekday = 1
	h.change(ids[1], weekly)
	got := h.toldOf(1)
	paid := 0
	for _, x := range got {
		if strings.Contains(x, " late") {
			t.Errorf("late on its new day: %q", got)
		}
		if strings.Contains(x, " paid") {
			paid++
		}
	}
	if paid != 2 {
		t.Errorf("of two payments: %q", got)
	}
	if alerts, err := h.LatePlanLines(t.Context(), h.alex); err != nil || len(alerts) != 0 {
		t.Errorf("alerted of %+v, %v", alerts, err)
	}
}

func TestPlanAKeptPaymentTellsAViewerNoMoreThanTheBanksMatch(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.store.SetClock(func() time.Time { return h.now })
	jamie := h.jamiesAccount(paidOut("theirs", "1", "2027-04-02", 712, model.Party{Name: "Corner Gym"}))
	h.must(h.store.SetViewers(t.Context(), jamie, "theirs", []int64{h.alex.ID}))
	id := h.planLines(h.alex, monthlyLine("Gym", "theirs", 1, 700))[0]
	h.sharePlan()
	before := h.planOf(h.sam, h.alex)
	h.change(id, monthlyLine("Gym", "theirs", 1, 900))
	if got := h.toldOf(0); !slices.Equal(got, []string{"04-01 paid 04-02 712"}) {
		t.Fatalf("the maker sees %q", got)
	}
	after := h.planOf(h.sam, h.alex)
	if !reflect.DeepEqual(after.Lines[0].Times, before.Lines[0].Times) || after.Paid != 0 || after.Lines[0].Status != "unknown" {
		t.Errorf("Sam sees %+v", after)
	}
	// Off that account and on a day already past, it is not said to be still to pay either.
	h.change(id, monthlyLine("Gym", "", 3, 900))
	after = h.planOf(h.sam, h.alex)
	if x := after.Lines[0].Times[0]; x.State != "unknown" || x.Day != nil || x.Amount != nil || after.Paid != 0 {
		t.Errorf("then Sam sees %+v", after)
	}
}

// Payments and ticks of a one-off are read however old it is, so that a paid one is not shown as owed.
func TestPlanAOneOffPaidLongAgoIsNotShownAsOwed(t *testing.T) {
	t.Parallel()
	h := planHome(t, paidOut("main", "1", "2026-08-10", 700, model.Party{Name: "Sofa Shop"}))
	h.store.SetClock(func() time.Time { return h.now })
	once := func(name, account string, amount model.Cents) model.PlanLine {
		return model.PlanLine{Name: name, Account: account, Amount: amount, Currency: "EUR", Every: model.EveryOnce, Start: "2026-08-01"}
	}
	ids := h.planLines(h.alex, once("Sofa", "main", 700), once("Lamp", "", 300), once("Desk", "main", 900))
	paid := true
	h.must(h.store.TickPlanLine(t.Context(), h.alex, ids[1], "2026-08-31", &paid, nil, "", ""))
	lines := h.planOf(h.alex, h.alex).Lines
	for i, want := range []int{0, 0, 1} {
		if got := lines[i].LateBefore; len(got) != want {
			t.Errorf("%s: late before %+v", lines[i].Name, got)
		}
	}
	got, err := h.PlanPayments(t.Context(), h.alex, ids[2], "2026-08-31")
	h.must(err)
	if len(got) != 1 || got[0].TicksOff != "Sofa" {
		t.Errorf("the payments of that month: %+v", got)
	}
	// What paid it is kept through a change that the bank's match would not survive.
	dearer := once("Sofa", "main", 5000)
	h.change(ids[0], dearer)
	if got := h.planOf(h.alex, h.alex).Lines[0].LateBefore; len(got) != 0 {
		t.Errorf("after a change: %+v", got)
	}
}

// The page shows every amount in the looking person's currency, so each comes converted beside the bank's.
func TestPlanAmountsComeInThePersonsCurrencyToo(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.with(dayRates{day: "2027-04-10"})
	many := account("many", "Travel account", "IE29AIBK93115212342222")
	many.Currency = "XXX"
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), many)
	dollars := paidOut("many", "1", "2027-04-01", 1301, model.Party{Name: "Corner Gym"})
	dollars.Currency = "USD"
	h.read(conn, leftOut("many", dollars))
	line := func(name, account, currency string, amount model.Cents) model.PlanLine {
		l := monthlyLine(name, account, 1, amount)
		l.Currency = currency
		return l
	}
	later := line("Later", "", "USD", 1000)
	later.Every, later.Monthday, later.Start = model.EveryOnce, 0, "2027-09-01"
	membership := line("Gym", "many", "USD", 1000)
	membership.Varies = true
	ids := h.planLines(h.alex, membership, line("Choir", "", "USD", 1000), line("Francs", "", "CHF", 100), later)
	paid, amount := true, model.Cents(1250)
	// Said of the choir while its line was in euros, so these are euros.
	euros := line("Choir", "", "EUR", 1000)
	euros.ID = ids[1]
	h.must(h.store.ChangePlanLine(t.Context(), h.alex, euros))
	h.must(h.store.TickPlanLine(t.Context(), h.alex, ids[1], "2027-04-01", &paid, &amount, "", ""))
	back := line("Choir", "", "USD", 1000)
	back.ID = ids[1]
	h.must(h.store.ChangePlanLine(t.Context(), h.alex, back))

	got := h.planOf(h.alex, h.alex)
	is := func(c *model.Cents, want model.Cents) bool { return c != nil && *c == want }
	// Dollars are 450/500 euros: 10.00 are 9.00 and 13.01 are 11.71.
	gym := got.Lines[0]
	if !is(gym.AmountNow, 900) || !is(gym.Times[0].AmountNow, 1171) || !is(gym.Times[0].OverNow, 271) || !is(gym.CountsNow, 1171) {
		t.Errorf("gym: %+v %+v", gym, gym.Times[0])
	}
	// What was paid in euros is those euros, not by way of the line's dollars.
	if choir := got.Lines[1]; !is(choir.Times[0].AmountNow, 1250) || !is(choir.Times[0].OverNow, 350) {
		t.Errorf("choir: %+v", choir.Times[0])
	}
	if francs := got.Lines[2]; francs.AmountNow != nil {
		t.Errorf("francs: %d", *francs.AmountNow)
	}
	// A line that counts nothing this month still stands on the rate.
	if l := got.Lines[3]; !is(l.AmountNow, 900) || l.RateDay != "2027-04-10" {
		t.Errorf("later: %+v", l)
	}
	payments, err := h.PlanPayments(t.Context(), h.alex, ids[0], "2027-04-01")
	h.must(err)
	if len(payments) != 1 || !is(payments[0].AmountNow, 1171) {
		t.Errorf("payments: %+v", payments)
	}
}

// A viewer is told a past one-off is not paid, or cannot tell, so that it never looks paid to them.
func TestPlanAViewerIsGivenAPastOneOffThatIsNotKnownPaidAndNoOtherLateBefore(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.store.SetClock(func() time.Time { return h.now })
	h.jamiesAccount()
	once := func(name, account string) model.PlanLine {
		return model.PlanLine{Name: name, Account: account, Amount: 700, Currency: "EUR", Every: model.EveryOnce, Start: "2027-02-01", ByHand: account == ""}
	}
	rent := monthlyLine("Rent", "", 28, 500)
	ids := h.planLines(h.alex, once("Lamp", ""), once("Sofa", ""), once("Desk", "theirs"), rent)
	paid, amount := true, model.Cents(700)
	h.must(h.store.TickPlanLine(t.Context(), h.alex, ids[1], "2027-02-28", &paid, nil, "", ""))
	// Paid from an account that is not Sam's to know of, and the line taken off it since.
	h.must(h.store.TickPlanLine(t.Context(), h.alex, ids[2], "2027-02-28", &paid, &amount, "theirs", "2027-02-10"))
	moved := once("Desk", "")
	moved.ID = ids[2]
	h.must(h.store.ChangePlanLine(t.Context(), h.alex, moved))
	h.must(h.store.SetViewers(t.Context(), h.personNamed("Jamie"), "theirs", []int64{h.alex.ID}))
	h.sharePlan()

	h.now = moment(t, "2027-05-03T12:00:00Z")
	if mine := h.planOf(h.alex, h.alex).Lines; len(mine[3].LateBefore) != 1 {
		t.Fatalf("the maker's rent is not late before: %+v", mine[3])
	}
	lines := h.planOf(h.sam, h.alex).Lines
	for i, want := range []string{"late", "", "unknown", ""} {
		var got string
		if before := lines[i].LateBefore; len(before) == 1 {
			got = before[0].State
		}
		if got != want {
			t.Errorf("%s: %q, want %q", lines[i].Name, got, want)
		}
	}
}

func (h *home) personNamed(name string) model.Person {
	h.t.Helper()
	people, err := h.store.People(h.t.Context())
	h.must(err)
	return people[slices.IndexFunc(people, func(p model.Person) bool { return p.Name == name })]
}

// Another line's time two months before a one-off has its own payment, which has to be read for it not to take
// the one-off's.
func TestPlanAOneOffPaidByItsAmountStaysPaid(t *testing.T) {
	t.Parallel()
	bank := model.Party{Name: "Example Saver"}
	h := planHome(t, paidOut("main", "1", "2026-07-20", 10000, bank), paidOut("main", "2", "2026-08-10", 10000, bank),
		paidOut("main", "3", "2026-08-28", 10000, bank))
	once := model.PlanLine{Name: "Sofa", Account: "main", Amount: 10000, Currency: "EUR", Every: model.EveryOnce, Start: "2026-08-01"}
	h.planLines(h.alex, monthlyLine("Savings", "main", 28, 10000), once)
	if got := h.planOf(h.alex, h.alex).Lines[1].LateBefore; len(got) != 0 {
		t.Errorf("late before: %+v", got)
	}
}

func TestPlanAPaymentPickedLongAgoIsStillNotAOneOffs(t *testing.T) {
	t.Parallel()
	h := planHome(t, paidOut("main", "1", "2026-08-02", 90000, model.Party{Name: "Example Lettings"}))
	once := model.PlanLine{Name: "Sofa", Account: "main", Amount: 90000, Currency: "EUR", Every: model.EveryOnce, Start: "2026-08-01"}
	ids := h.planLines(h.alex, monthlyLine("Rent", "main", 1, 30000), once)
	paid, amount := true, model.Cents(90000)
	h.must(h.store.TickPlanLine(t.Context(), h.alex, ids[0], "2026-08-01", &paid, &amount, "main", "2026-08-02"))
	if got := h.planOf(h.alex, h.alex).Lines[1].LateBefore; len(got) != 1 || got[0].State != "late" {
		t.Errorf("late before: %+v", got)
	}
}

// What can no longer be told of a one-off would otherwise stay on the plan for good.
func TestPlanAOneOffFromBeforeWhatOnesOwnLookBackShowsLeavesThePlan(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.store.SetClock(func() time.Time { return h.now })
	jamie, err := h.store.AddPerson(t.Context(), model.NewPerson{Name: "Jamie", Email: "jamie@example.com", LookBack: model.LookBackMonth})
	h.must(err)
	once := model.PlanLine{Name: "Lamp", Account: "main", Amount: 700, Currency: "EUR", Every: model.EveryOnce, Start: "2027-01-01"}
	said := once
	said.Name = "Sofa"
	ids := h.planLines(jamie, once, said)
	paid := false
	h.must(h.store.TickPlanLine(t.Context(), jamie, ids[1], "2027-01-31", &paid, nil, "", ""))
	lines := h.planOf(jamie, jamie).Lines
	if got := lines[0].LateBefore; len(got) != 0 {
		t.Errorf("beyond the look-back: %+v", got)
	}
	// What the person said of it needs no account.
	if got := lines[1].LateBefore; len(got) != 1 || got[0].State != "late" {
		t.Errorf("said not paid: %+v", got)
	}
}

func TestPlanAnUnpaidOneOffStaysWhileItsMonthsEndIsStillSeen(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.store.SetClock(func() time.Time { return h.now })
	h.planLines(h.sam, model.PlanLine{Name: "Lamp", Account: "main", Amount: 700, Currency: "EUR", Every: model.EveryOnce, Start: "2027-04-01"})
	for _, c := range []struct {
		now  string
		kept int
	}{{"2027-05-03T12:00:00Z", 1}, {"2027-05-31T12:00:00Z", 1}, {"2027-06-30T12:00:00Z", 0}} {
		h.now = moment(t, c.now)
		h.read(1, counted("main", 100000))
		got := h.planOf(h.sam, h.sam).Lines[0].LateBefore
		if len(got) != c.kept || c.kept > 0 && got[0].State != "unknown" {
			t.Errorf("on %s: %+v", c.now[:10], got)
		}
	}
}

// Both payments are in the window of the August one-off and tick off a time that fell due before its month.
func TestPlanAPaymentToPickNamesAnEarlierTimeItTicksOff(t *testing.T) {
	t.Parallel()
	h := planHome(t, paidOut("main", "1", "2026-07-25", 50000, model.Party{Name: "Example Lettings"}),
		paidOut("main", "2", "2026-08-05", 10000, model.Party{Name: "Example Store"}))
	once := func(name string, start model.Date) model.PlanLine {
		return model.PlanLine{Name: name, Account: "main", Amount: 90000, Currency: "EUR", Every: model.EveryOnce, Start: start}
	}
	ids := h.planLines(h.alex, monthlyLine("Rent", "main", 25, 50000), once("Lamp", "2026-07-01"), once("Sofa", "2026-08-01"))
	paid, amount := true, model.Cents(10000)
	h.must(h.store.TickPlanLine(t.Context(), h.alex, ids[1], "2026-07-31", &paid, &amount, "main", "2026-08-05"))
	got, err := h.PlanPayments(t.Context(), h.alex, ids[2], "2026-08-31")
	h.must(err)
	named := map[model.Date]string{}
	for _, p := range got {
		named[p.Day] = p.TicksOff
		if p.Day == "2026-08-05" && (p.Holder == nil || p.Holder.Line != ids[1] || p.Holder.Due != "2026-07-31") {
			t.Errorf("holder: %+v", p.Holder)
		}
	}
	if len(got) != 2 || named["2026-07-25"] != "Rent" || named["2026-08-05"] != "Lamp" {
		t.Errorf("named: %v", named)
	}
}

func TestPlanAOneOffTickedByHandCanBeUntickedForTheRestOfTheMonth(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.store.SetClock(func() time.Time { return h.now })
	id := h.planLines(h.alex, model.PlanLine{Name: "Lamp", Amount: 700, Currency: "EUR", Every: model.EveryOnce, Start: "2027-01-01"})[0]
	h.sharePlan()
	tick := func(paid *bool) {
		h.must(h.store.TickPlanLine(t.Context(), h.alex, id, "2027-01-31", paid, nil, "", ""))
	}
	paid := true
	tick(&paid)
	month := h.planOf(h.alex, h.alex)
	if got := month.Lines[0]; len(got.LateBefore) != 0 || got.TickedBefore == nil || got.TickedBefore.Due != "2027-01-31" || got.TickedBefore.State != "paid" ||
		got.TickedBefore.By == nil || *got.TickedBefore.By != "hand" || month.Out != 0 || month.Paid != 0 {
		t.Errorf("ticked: %+v, out %d", got, month.Out)
	}
	if got := h.planOf(h.sam, h.alex).Lines[0]; len(got.LateBefore) != 0 || got.TickedBefore != nil {
		t.Errorf("the viewer's: %+v", got)
	}
	tick(nil)
	if got := h.planOf(h.alex, h.alex).Lines[0]; len(got.LateBefore) != 1 || got.LateBefore[0].State != "late" || got.TickedBefore != nil {
		t.Errorf("unticked: %+v", got)
	}
	tick(&paid)
	h.now = moment(t, "2027-05-02T12:00:00Z")
	if got := h.planOf(h.alex, h.alex).Lines[0]; len(got.LateBefore) != 0 || got.TickedBefore != nil {
		t.Errorf("the next month: %+v", got)
	}
}

func TestPlanAViewersUnknownOneOffLeavesThreeMonthsAfterItsMonth(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.jamiesAccount()
	once := func(name string, start model.Date) model.PlanLine {
		return model.PlanLine{Name: name, Account: "theirs", Amount: 700, Currency: "EUR", Every: model.EveryOnce, Start: start}
	}
	h.planLines(h.alex, once("Lamp", "2027-01-01"), once("Sofa", "2026-12-01"))
	h.must(h.store.SetViewers(t.Context(), h.personNamed("Jamie"), "theirs", []int64{h.alex.ID}))
	h.sharePlan()
	lines := h.planOf(h.sam, h.alex).Lines
	if got := lines[0].LateBefore; len(got) != 1 || got[0].State != "unknown" {
		t.Errorf("three months back: %+v", got)
	}
	if got := lines[1].LateBefore; len(got) != 0 {
		t.Errorf("four months back: %+v", got)
	}
	// The maker, who sees the account, still has it.
	if got := h.planOf(h.alex, h.alex).Lines[1].LateBefore; len(got) != 1 {
		t.Errorf("the maker's: %+v", got)
	}
}

func TestPlanNoDifferenceIsGivenThatRoundsToNothing(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.with(dayRates{day: "2027-04-20"})
	line := monthlyLine("Club", "", 5, 1005)
	line.Currency, line.ByHand = "USD", true
	id := h.planLines(h.alex, line)[0]
	paid, amount := true, model.Cents(1006)
	h.must(h.store.TickPlanLine(t.Context(), h.alex, id, "2027-04-05", &paid, &amount, "", ""))
	got := h.planOf(h.alex, h.alex).Lines[0].Times[0]
	if got.Over == nil || *got.AmountNow != 905 || got.OverNow != nil {
		t.Errorf("got %+v, over now %v", got, got.OverNow)
	}
}

func TestPlanAPaymentToPickSaysItsRateIsOld(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.with(dayRates{day: "2027-04-10"})
	many := account("many", "Travel account", "IE29AIBK93115212342222")
	many.Currency = "XXX"
	conn := h.approve(0, "Sample Bank", h.now.AddDate(0, 0, 90), many)
	dollars := paidOut("many", "1", "2027-04-01", 1000, model.Party{Name: "Corner Gym"})
	dollars.Currency = "USD"
	h.read(conn, leftOut("many", dollars))
	l := monthlyLine("Gym", "many", 1, 1000)
	l.Currency = "USD"
	id := h.planLines(h.alex, l)[0]
	got, err := h.PlanPayments(t.Context(), h.alex, id, "2027-04-01")
	h.must(err)
	if len(got) != 1 || got[0].RateDay != "2027-04-10" {
		t.Errorf("got %+v", got)
	}
}

func TestPlanAPaymentOfAPayeeNotYetKnownIsAskedOnlyOfTheMaker(t *testing.T) {
	t.Parallel()
	h := planHome(t, paidOut("main", "1", "2027-04-06", 5800, model.Party{Name: "Northwind"}),
		paidOut("pot", "2", "2027-04-06", 3900, model.Party{Name: "Bluebell Society"}))
	line := monthlyLine("Broadband", "main", 5, 5200)
	line.Varies = true
	id := h.planLines(h.alex, line)[0]
	private := monthlyLine("Allotment", "pot", 5, 3700)
	private.Varies = true
	h.planLines(h.alex, private)
	h.sharePlan()
	// Long enough past for an alert.
	h.now = moment(t, "2027-04-15T12:00:00Z")

	lines := h.planOf(h.alex, h.alex).Lines
	got := lines[0].Times[0]
	if got.State != "due" || got.Maybe == nil || got.Maybe.Name != "Northwind" || got.Maybe.Amount != 5800 || got.Maybe.Day != "2027-04-06" || got.Maybe.ID == "" {
		t.Errorf("the maker's: %+v %+v", got, got.Maybe)
	}
	if lines[1].Times[0].Maybe == nil {
		t.Errorf("on the maker's own account: %+v", lines[1].Times[0])
	}
	// A viewer cannot answer, and a name could tell them of an account of the maker's own.
	for _, line := range h.planOf(h.sam, h.alex).Lines {
		if got := line.Times[0]; got.Maybe != nil || got.State != "late" {
			t.Errorf("the viewer's: %+v %+v", got, got.Maybe)
		}
	}
	late, err := h.LatePlanLines(t.Context(), h.alex)
	h.must(err)
	if len(late) != 0 {
		t.Errorf("alerts: %+v", late)
	}

	// The page's No.
	no := false
	h.must(h.store.TickPlanLine(t.Context(), h.alex, id, "2027-04-05", &no, nil, "", ""))
	if got := h.planOf(h.alex, h.alex).Lines[0].Times[0]; got.State != "late" || got.Maybe != nil {
		t.Errorf("after no: %+v", got)
	}
	late, err = h.LatePlanLines(t.Context(), h.alex)
	h.must(err)
	if len(late) != 1 || late[0].Line != id {
		t.Errorf("alerts after no: %+v", late)
	}

	// Picking it is what the page's Yes does, after which the payee is known.
	amount, paid := model.Cents(5800), true
	h.must(h.store.TickPlanLine(t.Context(), h.alex, id, "2027-04-05", &paid, &amount, "main", "2027-04-06"))
	if got := h.planOf(h.alex, h.alex).Lines[0].Times[0]; got.State != "paid" || got.Maybe != nil {
		t.Errorf("after yes: %+v", got)
	}
}

func TestPlanARepeatingTimeOfLastMonthTickedByHandCanStillBeUnticked(t *testing.T) {
	t.Parallel()
	h := planHome(t)
	h.store.SetClock(func() time.Time { return h.now })
	h.now = moment(t, "2027-03-01T12:00:00Z")
	line := monthlyLine("Lessons", "", 28, 3000)
	line.ByHand = true
	id := h.planLines(h.alex, line)[0]
	h.sharePlan()
	h.now = moment(t, "2027-04-05T12:00:00Z")
	paid := true
	h.must(h.store.TickPlanLine(t.Context(), h.alex, id, "2027-03-28", &paid, nil, "", ""))
	month := h.planOf(h.alex, h.alex)
	if got := month.Lines[0]; len(got.LateBefore) != 0 || len(got.DoneBefore) != 1 || got.DoneBefore[0].Due != "2027-03-28" || got.DoneBefore[0].State != "paid" || month.Paid != 0 {
		t.Errorf("ticked: %+v, paid %d", got, month.Paid)
	}
	if got := h.planOf(h.sam, h.alex).Lines[0]; len(got.DoneBefore) != 0 {
		t.Errorf("the viewer's: %+v", got.DoneBefore)
	}
	// As long as a late one would have stayed.
	h.now = moment(t, "2027-04-12T12:00:00Z")
	if got := h.planOf(h.alex, h.alex).Lines[0].DoneBefore; len(got) != 0 {
		t.Errorf("15 days on: %+v", got)
	}
}

func TestPlanAfterNoTheBillIsStillPaidByTheRightPayment(t *testing.T) {
	t.Parallel()
	h := planHome(t, paidOut("main", "1", "2027-04-06", 5800, model.Party{Name: "Northwind"}),
		paidOut("main", "2", "2027-04-04", 4100, model.Party{Name: "Bluebell Society"}),
		paidOut("main", "3", "2027-04-12", 5200, model.Party{Name: "Example Broadband"}))
	line := monthlyLine("Broadband", "main", 5, 5200)
	line.Varies = true
	id := h.planLines(h.alex, line)[0]
	// The page's No keeps the day of the payment it refused.
	no := false
	h.must(h.store.TickPlanLine(t.Context(), h.alex, id, "2027-04-05", &no, nil, "", "2027-04-06"))
	month := h.planOf(h.alex, h.alex)
	got := month.Lines[0].Times[0]
	if got.State != "paid" || got.Amount == nil || *got.Amount != 5200 || got.By == nil || *got.By != "bank" || month.ToPay != 0 {
		t.Errorf("got %+v, to pay %d", got, month.ToPay)
	}
	late, err := h.LatePlanLines(t.Context(), h.alex)
	h.must(err)
	if len(late) != 0 {
		t.Errorf("alerts: %+v", late)
	}
	// One dated before the refused one can still be picked.
	payments, err := h.PlanPayments(t.Context(), h.alex, id, "2027-04-05")
	h.must(err)
	if !slices.ContainsFunc(payments, func(p model.PlanPayment) bool { return p.Day == "2027-04-04" }) {
		t.Errorf("to pick: %+v", payments)
	}
}

func TestPlanASecondPaymentAfterNoIsAskedAboutAsTheFirstWas(t *testing.T) {
	t.Parallel()
	h := planHome(t, paidOut("main", "1", "2027-04-06", 5800, model.Party{Name: "Northwind"}),
		paidOut("main", "2", "2027-04-12", 5600, model.Party{Name: "Bluebell Society"}))
	line := monthlyLine("Broadband", "main", 5, 5200)
	line.Varies = true
	id := h.planLines(h.alex, line)[0]
	no := false
	h.must(h.store.TickPlanLine(t.Context(), h.alex, id, "2027-04-05", &no, nil, "", "2027-04-06"))
	// Marked as by hand, the page would say it was not paid and ask nothing.
	if got := h.planOf(h.alex, h.alex).Lines[0].Times[0]; got.State != "due" || got.By != nil || got.Maybe == nil || got.Maybe.Day != "2027-04-12" {
		t.Errorf("got %+v %+v", got, got.Maybe)
	}
}

func TestPlanSaysWhatPartOfABillIsPaidAndWithWhat(t *testing.T) {
	t.Parallel()
	landlord := model.Party{Name: "Example Lettings"}
	h := planHome(t, paidOut("pot", "1", "2027-04-02", 50000, landlord), paidOut("pot", "2", "2027-04-19", 50000, landlord))
	rent := monthlyLine("Rent", "pot", 5, 100000)
	rent.Words = "example lettings"
	whole := monthlyLine("Loan", "pot", 5, 60000)
	h.planLines(h.alex, rent, whole)
	got := h.planOf(h.alex, h.alex)
	if at := got.Lines[0].Times[0]; at.State != "paid" || *at.Amount != 100000 || *at.Day != "2027-04-19" || at.Part == nil || len(at.Part.Payments) != 2 || at.Part.Payments[0].ID == "" {
		t.Fatalf("both halves: %+v %+v", at, at.Part)
	}

	h = planHome(t, paidOut("pot", "1", "2027-04-02", 50000, landlord))
	ids := h.planLines(h.alex, rent, whole)
	h.sharePlan()
	got = h.planOf(h.alex, h.alex)
	at := got.Lines[0].Times[0]
	if at.State != "late" || at.Amount != nil || at.Payment != "" || at.Part == nil || at.Part.Amount != 50000 || *at.Part.AmountNow != 50000 || at.Part.Payments[0].Day != "2027-04-02" {
		t.Fatalf("one half: %+v %+v", at, at.Part)
	}
	if got.Paid != 50000 || got.ToPay != 110000 || got.Left != -160000 {
		t.Errorf("paid %d, to pay %d, left %d", got.Paid, got.ToPay, got.Left)
	}
	// A viewer is told how much was paid and when, and no id of a payment.
	theirs := h.planOf(h.sam, h.alex).Lines[0].Times[0]
	if theirs.Part == nil || theirs.Part.Amount != 50000 || theirs.Part.Payments[0].ID != "" {
		t.Errorf("Sam sees %+v %+v", theirs, theirs.Part)
	}
	free, err := h.PlanPayments(t.Context(), h.alex, ids[1], "2027-04-05")
	h.must(err)
	if len(free) != 1 || free[0].TicksOff != "Rent" {
		t.Errorf("for another line: %+v", free)
	}
	rows, err := h.AccountEntries(t.Context(), h.alex, "pot", "")
	h.must(err)
	if len(rows.Entries) != 1 || rows.Entries[0].PlanLine != "Rent" {
		t.Errorf("its account: %+v", rows.Entries)
	}
	// A change of the line keeps no part as if it had been all of it.
	changed := rent
	changed.ID, changed.Amount = ids[0], 90000
	if _, ticks, err := h.PlanFound(t.Context(), h.alex, changed); err != nil || len(ticks) != 0 {
		t.Errorf("kept %+v, %v", ticks, err)
	}
	// What the maker said of the time may not be the viewer's to know, so a part would say something else.
	paid, amount := true, model.Cents(700)
	h.jamiesAccount()
	h.must(h.store.TickPlanLine(t.Context(), h.alex, ids[0], "2027-04-05", &paid, &amount, "theirs", "2027-04-02"))
	h.must(h.store.SetViewers(t.Context(), h.personNamed("Jamie"), "theirs", []int64{h.alex.ID}))
	month := h.planOf(h.sam, h.alex)
	if at := month.Lines[0].Times[0]; at.State != "unknown" || at.Part != nil || month.Paid != 0 {
		t.Errorf("Sam sees %+v %+v, paid %d", at, at.Part, month.Paid)
	}
}

func TestPlanAPaidTimeGivesItsPaymentToItsMakerAlone(t *testing.T) {
	t.Parallel()
	gym := model.Party{Name: "Corner Gym"}
	h := planHome(t, paidOut("pot", "1", "2027-04-02", 3000, gym), paidOut("pot", "2", "2027-04-02", 3000, gym))
	ids := h.planLines(h.alex, monthlyLine("Gym", "pot", 1, 3000))
	h.sharePlan()
	at := h.planOf(h.alex, h.alex).Lines[0].Times[0]
	payments, err := h.PlanPayments(t.Context(), h.alex, ids[0], "2027-04-01")
	h.must(err)
	if len(payments) != 2 || payments[0].ID == payments[1].ID || at.Payment != payments[0].ID && at.Payment != payments[1].ID {
		t.Errorf("paid with %q of %+v", at.Payment, payments)
	}
	if theirs := h.planOf(h.sam, h.alex).Lines[0].Times[0]; theirs.State != "paid" || theirs.Payment != "" {
		t.Errorf("Sam sees %+v", theirs)
	}
}

func TestPlanABillPaidInPartsStaysPaidWhenItsLineIsChanged(t *testing.T) {
	t.Parallel()
	landlord := model.Party{Name: "Example Lettings"}
	for name, amounts := range map[string][2]model.Cents{"halves": {50000, 50000}, "the most of it and the rest": {80000, 20000}} {
		h := planHome(t, paidOut("pot", "1", "2027-04-02", amounts[0], landlord), paidOut("pot", "2", "2027-04-06", amounts[1], landlord))
		h.store.SetClock(func() time.Time { return h.now })
		rent := monthlyLine("Lettings", "pot", 5, 100000)
		rent.ID = h.planLines(h.alex, rent)[0]
		changed := rent
		changed.Name, changed.Amount = "House", 105000
		words, ticks, err := h.PlanFound(t.Context(), h.alex, changed)
		h.must(err)
		changed.Words = words
		h.must(h.store.ChangePlanLine(t.Context(), h.alex, changed, ticks...))
		got := h.planOf(h.alex, h.alex)
		at := got.Lines[0].Times[0]
		if words != "example lettings" || at.State != "paid" || at.Amount == nil || *at.Amount != 100000 || got.Paid != 100000 {
			t.Errorf("%s: words %q, %+v, paid %d", name, words, at, got.Paid)
		}

		h.now = moment(t, "2027-05-08T12:00:00Z")
		h.read(1, leftOut("pot", paidOut("pot", "3", "2027-05-02", 52500, landlord), paidOut("pot", "4", "2027-05-06", 52500, landlord)))
		if next := h.planOf(h.alex, h.alex).Lines[0].Times[0]; next.State != "paid" || next.Part == nil || *next.Amount != 105000 {
			t.Errorf("%s, the next month: %+v", name, next)
		}
	}
}

func TestPlanAPartTeachesARenamedLineItsPayee(t *testing.T) {
	t.Parallel()
	h := planHome(t, paidOut("pot", "1", "2027-04-02", 50000, model.Party{Name: "Example Lettings"}))
	rent := monthlyLine("Lettings", "pot", 5, 100000)
	rent.ID, rent.Name = h.planLines(h.alex, rent)[0], "House"
	if words, ticks, err := h.PlanFound(t.Context(), h.alex, rent); err != nil || words != "example lettings" || len(ticks) != 0 {
		t.Errorf("words %q, ticks %+v, %v", words, ticks, err)
	}
}

func TestPlanMoneyTakenOutOfOnesOwnSavingsLeavesWhatWasSaved(t *testing.T) {
	t.Parallel()
	own := model.Party{Name: holder, IBAN: "IE29AIBK93115212340000"}
	back := paidOut("main", "3", "2027-04-10", 50000, model.Party{}, "From savings")
	back.Credit, back.Debtor = true, own
	h := planHome(t, paidOut("main", "1", "2027-03-05", 50000, own, "To savings"), paidOut("main", "2", "2027-04-05", 50000, own, "To savings"), back)
	h.planLines(h.alex, monthlyLine("Savings", "main", 5, 50000))
	h.sharePlan()
	for _, who := range []model.Person{h.alex, h.sam} {
		if got := h.planOf(who, h.alex); got.Lines[0].Status != "paid" || got.Paid != 50000 || got.ToPay != 0 {
			t.Errorf("%s sees %+v, to pay %d", who.Name, got.Lines[0].Times, got.ToPay)
		}
	}
}

func TestPlanMoneyTakenOutOfSavingsWithNoAccountNumbersLeavesWhatWasSaved(t *testing.T) {
	t.Parallel()
	const words = "Transfer sample pot"
	row := func(account, reference string, day model.Date, in bool) model.Entry {
		e := paidOut(account, reference, day, 50000, model.Party{}, words)
		e.Credit = in
		return e
	}
	// No line of the plan is in the pot, which only its owner may see.
	h := planHome(t, row("main", "1", "2027-03-05", false), row("pot", "2", "2027-03-05", true),
		row("main", "3", "2027-04-05", false), row("pot", "4", "2027-04-05", true),
		row("main", "5", "2027-04-10", true), row("pot", "6", "2027-04-10", false))
	h.planLines(h.alex, monthlyLine("Sample savings", "main", 5, 50000))
	h.sharePlan()
	for _, who := range []model.Person{h.alex, h.sam} {
		if got := h.planOf(who, h.alex); got.Lines[0].Status != "paid" || got.Paid != 50000 || got.ToPay != 0 {
			t.Errorf("%s sees %+v, to pay %d", who.Name, got.Lines[0].Times, got.ToPay)
		}
	}
}

func TestPlanMoneyBackFromAnotherPersonsAccountIsBack(t *testing.T) {
	t.Parallel()
	sams := model.Party{Name: "Sam Example", IBAN: "IE29AIBK93115212340000"}
	back := paidOut("main", "3", "2027-04-10", 50000, model.Party{}, "Sam groceries")
	back.Credit, back.Debtor = true, sams
	h := planHome(t, paidOut("main", "2", "2027-04-05", 50000, sams, "Sam groceries"), back)
	h.must(h.store.GiveAccount(t.Context(), h.alex, "pot", h.sam.ID))
	h.must(h.store.SetViewers(t.Context(), h.sam, "pot", []int64{h.alex.ID}))
	h.planLines(h.alex, monthlyLine("Sam", "main", 5, 50000))
	if got := h.planOf(h.alex, h.alex); got.Paid != 0 || got.ToPay != 50000 {
		t.Errorf("got %+v, to pay %d", got.Lines[0].Times, got.ToPay)
	}
}
