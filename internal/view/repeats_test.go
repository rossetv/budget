package view

import (
	"fmt"
	"slices"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// repeating is a payment on each of the days, to or from whom, under one reference apiece.
func repeating(account, whom string, amount model.Cents, in bool, days ...model.Date) []model.Entry {
	var out []model.Entry
	for _, day := range days {
		e := bought(day, "", amount)
		e.Account, e.Kind, e.Card, e.Credit = account, model.EntryTransfer, model.Card{}, in
		e.Creditor = model.Party{Name: whom}
		if in {
			e.Creditor, e.Debtor = model.Party{}, e.Creditor
		}
		e.Reference = fmt.Sprintf("%s-%s-%d-%s", account, whom, amount, day)
		out = append(out, e)
	}
	return out
}

var monthly = []model.Date{"2026-09-25", "2026-10-25", "2026-11-25"}

func (h *home) repeats(p model.Person) []model.Repeat {
	h.t.Helper()
	list, err := h.Repeats(h.t.Context(), p)
	h.must(err)
	return list
}

func (h *home) wantRepeats(p model.Person, want ...model.Repeat) {
	h.t.Helper()
	got := h.repeats(p)
	for i, r := range got {
		// Everything here is in the person's own currency.
		if r.AmountNow == nil || *r.AmountNow != r.Amount {
			h.t.Errorf("%s: %d now %v", r.Name, r.Amount, r.AmountNow)
		}
		got[i].AmountNow = nil
	}
	if !slices.Equal(got, want) {
		h.t.Errorf("%s is offered\n%+v\nwant\n%+v", p.Email, got, want)
	}
}

var (
	mainAccount = model.RepeatAccount{ID: "main", Name: "Main account"}
	ownAccount  = model.RepeatAccount{ID: "own", Name: "Own account"}
)

func twoAccounts(t *testing.T, main, own []model.Entry) *home {
	t.Helper()
	h := newHome(t, "2026-12-22T12:00:00Z")
	conn := h.approve(0, "Example Bank", h.now.AddDate(0, 0, 90),
		account("main", "Main account, Current, EUR, ending 5678", "IE29AIBK93115212345678"), account("own", "Own account", "IE29AIBK93115212340000"))
	h.count("main")
	h.read(conn, counted("main", 100, main...), counted("own", 100, own...))
	h.setUp()
	return h
}

// rent goes by transfer to the person's other account, so only the bank's text says what it is.
func rent() []model.Entry {
	out := repeating("main", holder, 90000, false, "2026-10-01", "2026-11-01", "2026-12-01")
	for i := range out {
		out[i].Creditor.IBAN = "IE29AIBK93115212340000"
		out[i].Text = []string{"Monthly  RENT"}
	}
	return out
}

func TestRepeatsAreOfferedMoneyInFirstThenTheLargest(t *testing.T) {
	t.Parallel()
	main := slices.Concat(
		rent(),
		repeating("main", "Example Employer", 250000, true, monthly...),
		repeating("main", "Sample Cleaner", 3000, false, "2026-12-03", "2026-12-10", "2026-12-17"),
		// Stopped: three missed cycles short of being forgotten, but no longer running.
		repeating("main", "Old Gym", 4000, false, "2026-08-05", "2026-09-05", "2026-10-05"),
	)
	pending := repeating("main", "Pending Club", 1000, false, monthly...)
	for i := range pending {
		pending[i].Status = model.StatusPending
	}
	h := twoAccounts(t, append(main, pending...), nil)

	h.wantRepeats(h.alex,
		model.Repeat{Name: "Example Employer", Incoming: true, Amount: 250000, Currency: "EUR", Account: mainAccount,
			Every: model.EveryMonth, Monthday: 25, Words: "example employer"},
		model.Repeat{Name: "Monthly  RENT", Title: "To Own account", Amount: 90000, Currency: "EUR", Account: mainAccount,
			Every: model.EveryMonth, Monthday: 1, Words: "monthly rent", Own: true},
		model.Repeat{Name: "Sample Cleaner", Amount: 3000, Currency: "EUR", Account: mainAccount,
			Every: model.EveryWeek, Weekday: 4, Words: "sample cleaner"},
	)
}

func TestRepeatsLeaveOutWhatALineCovers(t *testing.T) {
	t.Parallel()
	h := twoAccounts(t, slices.Concat(
		repeating("main", "Sample Power", 6000, false, monthly...),
		repeating("main", "Sample Power", 20000, false, "2026-09-10", "2026-10-10", "2026-11-10", "2026-12-10"),
		repeating("main", "Example Phone", 2000, false, monthly...),
	), nil)
	_, err := h.store.AddPlanLines(t.Context(), h.alex, []model.PlanLine{
		// Covers by its learned words; the other amount from the same shop is past double.
		{Name: "Heating", Amount: 6500, Currency: "EUR", Every: model.EveryMonth, Monthday: 2, Account: "main", Words: "sample power"},
		// Another rhythm covers nothing without the payment's words.
		{Name: "Example contract", Amount: 2000, Currency: "EUR", Every: model.EveryWeek, Weekday: 1, Account: "main"},
		// Nor does money the other way.
		{Name: "Phone", Incoming: true, Amount: 2000, Currency: "EUR", Every: model.EveryMonth, Monthday: 25, Account: "main", Words: "example phone"},
	})
	h.must(err)

	var got []model.Cents
	for _, r := range h.repeats(h.alex) {
		got = append(got, r.Amount)
	}
	if want := []model.Cents{20000, 2000}; !slices.Equal(got, want) {
		t.Errorf("offered %v, want %v", got, want)
	}
}

func TestRepeatsComeOnlyFromAccountsThePersonMaySee(t *testing.T) {
	t.Parallel()
	h := twoAccounts(t, nil, repeating("own", "Sample Cleaner", 3000, false, monthly...))
	line := model.Repeat{Name: "Sample Cleaner", Amount: 3000, Currency: "EUR", Account: ownAccount,
		Every: model.EveryMonth, Monthday: 25, Words: "sample cleaner"}

	h.wantRepeats(h.alex, line)
	h.wantRepeats(h.sam)

	h.must(h.store.SetViewers(t.Context(), h.alex, "own", []int64{h.sam.ID}))
	h.limit(h.sam, model.LookBackEverything)
	h.wantRepeats(h.sam, line)

	h.must(h.store.SetViewers(t.Context(), h.alex, "own", nil))
	h.wantRepeats(h.sam)
}

func TestRepeatsAreAnEmptyListWhenNothingRepeats(t *testing.T) {
	t.Parallel()
	h := twoAccounts(t, nil, nil)
	if got := asJSON(t, h.repeats(h.alex)); got != "[]" {
		t.Errorf("got %s", got)
	}
}

func TestRepeatsALineCoversOnePaymentTheBestMatchFirst(t *testing.T) {
	t.Parallel()
	all := slices.Concat(
		repeating("main", "Sample Choir", 2200, false, monthly...),
		repeating("main", "Sample Cinema", 1800, false, monthly...),
		repeating("main", "Sample Pool", 1500, false, monthly...),
		repeating("main", "Sample Phone", 1700, false, monthly...),
	)
	h := twoAccounts(t, all, nil)
	h.planLines(h.alex,
		model.PlanLine{Name: "Sample memberships", Amount: 1900, Currency: "EUR", Varies: true, Every: model.EveryMonth, Monthday: 25, Account: "main"},
		// Keeps its payee though it is now ticked off by hand, and yearly.
		model.PlanLine{Name: "Mobile", Amount: 20400, Currency: "EUR", Every: model.EveryYear, Start: "2027-01-01", ByHand: true, Words: "sample phone"},
	)
	var got []model.Cents
	for _, r := range h.repeats(h.alex) {
		got = append(got, r.Amount)
	}
	// All of the first three are near enough to 19.00 for a line that varies: the nearest is the line's.
	if want := []model.Cents{2200, 1500}; !slices.Equal(got, want) {
		t.Errorf("offered %v, want %v", got, want)
	}
}

func TestRepeatsPaidAtEveryMonthsEndAreOfferedForTheLastDay(t *testing.T) {
	t.Parallel()
	ends := []model.Date{"2026-09-30", "2026-10-31", "2026-11-30"}
	// Pay that comes twice a month: the payment in the middle is no part of the one at the end, of its own sum or of
	// the same one.
	middles := []model.Date{"2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15"}
	entries := repeating("main", "Sample Choir", 2200, false, ends...)
	entries = append(entries, repeating("main", "Example Employer", 60000, true, middles...)...)
	entries = append(entries, repeating("main", "Example Employer", 150000, true, ends...)...)
	entries = append(entries, repeating("main", "Sample Agency", 40000, true, append(middles, ends...)...)...)
	h := twoAccounts(t, entries, nil)
	var got []string
	for _, r := range h.repeats(h.alex) {
		got = append(got, fmt.Sprintf("%s %d", r.Name, r.Monthday))
	}
	slices.Sort(got)
	if want := []string{"Example Employer 15", "Example Employer 31", "Sample Agency 15", "Sample Agency 31", "Sample Choir 31"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestRepeatsComeInThePersonsCurrencyToo(t *testing.T) {
	t.Parallel()
	dollars := repeating("own", "Sample Club", 1000, false, monthly...)
	for i := range dollars {
		dollars[i].Currency = "USD"
	}
	h := twoAccounts(t, nil, dollars)
	h.with(dayRates{day: "2026-12-12"})
	// Dollars are 450/500 euros.
	if got := h.repeats(h.alex); len(got) != 1 || got[0].AmountNow == nil || *got[0].AmountNow != 900 || got[0].RateDay != "2026-12-12" {
		t.Errorf("got %+v", got)
	}
}

func TestRepeatsALineCoversItsPayeeHoweverItIsPaid(t *testing.T) {
	t.Parallel()
	halves := slices.Concat(
		repeating("main", "Sample Landlord", 50000, false, "2026-10-01", "2026-11-01", "2026-12-01"),
		repeating("main", "Sample Landlord", 50000, false, "2026-10-15", "2026-11-15", "2026-12-15"),
	)
	h := twoAccounts(t, slices.Concat(halves,
		// A bill that varies, billed well over its figure.
		repeating("main", "Sample Power", 7500, false, monthly...),
		repeating("main", "Example Fitness", 4200, false, monthly...),
		repeating("main", "Sample Choir", 3000, false, monthly...),
		// Too dear to be the line of its name.
		repeating("main", "Example Phone", 9000, false, monthly...),
		repeating("main", "Sample Club", 1000, false, monthly...),
	), nil)
	h.planLines(h.alex,
		model.PlanLine{Name: "Landlord", Amount: 100000, Currency: "EUR", Every: model.EveryMonth, Monthday: 1, Account: "main"},
		model.PlanLine{Name: "Power", Amount: 6000, Currency: "EUR", Varies: true, Every: model.EveryMonth, Monthday: 25, Account: "main"},
		model.PlanLine{Name: "Fitness", Amount: 4000, Currency: "EUR", Every: model.EveryWeek, Weekday: 1, Account: "own"},
		model.PlanLine{Name: "Choir", Amount: 3000, Currency: "EUR", Every: model.EveryMonth, Monthday: 25, ByHand: true},
		model.PlanLine{Name: "Phone", Amount: 4000, Currency: "EUR", Every: model.EveryMonth, Monthday: 25, Account: "main"},
		// Part of the other's name tells nothing apart.
		model.PlanLine{Name: "Sample memberships", Amount: 1000, Currency: "EUR", Every: model.EveryWeek, Weekday: 1, Account: "main"},
	)
	var got []model.Cents
	for _, r := range h.repeats(h.alex) {
		got = append(got, r.Amount)
	}
	if want := []model.Cents{9000, 1000}; !slices.Equal(got, want) {
		t.Errorf("offered %v, want %v", got, want)
	}
}

func TestRepeatsALineAMonthCoversAWeeklyPaymentThatMakesIt(t *testing.T) {
	t.Parallel()
	fridays := []model.Date{"2026-11-06", "2026-11-13", "2026-11-20", "2026-11-27", "2026-12-04", "2026-12-11", "2026-12-18"}
	h := twoAccounts(t, slices.Concat(
		repeating("main", "Sample Landlord", 25000, false, fridays...),
		repeating("main", "Sample Minder", 20000, false, fridays...),
		// Neither four nor five of these come to the line.
		repeating("main", "Sample Cleaner", 3000, false, fridays...),
	), nil)
	h.planLines(h.alex,
		model.PlanLine{Name: "Landlord", Amount: 100000, Currency: "EUR", Every: model.EveryMonth, Monthday: 1, Account: "main"},
		model.PlanLine{Name: "Minder", Amount: 100000, Currency: "EUR", Every: model.EveryMonth, Monthday: 1, Account: "main"},
		model.PlanLine{Name: "Cleaner", Amount: 10000, Currency: "EUR", Every: model.EveryMonth, Monthday: 1, Account: "main"},
	)
	var got []model.Cents
	for _, r := range h.repeats(h.alex) {
		got = append(got, r.Amount)
	}
	if want := []model.Cents{3000}; !slices.Equal(got, want) {
		t.Errorf("offered %v, want %v", got, want)
	}
}

func TestRepeatsALineCoversThePaymentOfItsAmountBeforeAWeeklyOne(t *testing.T) {
	t.Parallel()
	h := twoAccounts(t, slices.Concat(
		repeating("main", "Sample Landlord", 25000, false, "2026-11-06", "2026-11-13", "2026-11-20", "2026-11-27", "2026-12-04", "2026-12-11", "2026-12-18"),
		repeating("main", "Sample Landlord", 100000, false, "2026-09-01", "2026-10-01", "2026-11-01", "2026-12-01"),
	), nil)
	h.planLines(h.alex, model.PlanLine{Name: "Landlord", Amount: 100000, Currency: "EUR", Every: model.EveryMonth, Monthday: 1, Account: "main"})
	var got []model.Cents
	for _, r := range h.repeats(h.alex) {
		got = append(got, r.Amount)
	}
	if want := []model.Cents{25000}; !slices.Equal(got, want) {
		t.Errorf("offered %v, want %v", got, want)
	}
}

func TestRepeatsLeaveOutTheUnevenPartsThatALineTakes(t *testing.T) {
	t.Parallel()
	h := twoAccounts(t, slices.Concat(
		// The larger part was not paid often enough to be a repeat too.
		repeating("main", "Sample Lettings", 60000, false, "2026-11-01", "2026-12-01"),
		repeating("main", "Sample Lettings", 40000, false, "2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15"),
		repeating("main", "Sample Gym", 4000, false, "2026-09-10", "2026-10-10", "2026-11-10", "2026-12-10"),
	), nil)
	offered := func() (got []string) {
		for _, r := range h.repeats(h.alex) {
			got = append(got, r.Name)
		}
		return got
	}
	if got := offered(); !slices.Contains(got, "Sample Lettings") {
		t.Fatalf("with no plan, offered %v", got)
	}
	h.planLines(h.alex, model.PlanLine{Name: "Lettings", Amount: 100000, Currency: "EUR", Every: model.EveryMonth, Monthday: 1, Account: "main"})
	if got := offered(); !slices.Equal(got, []string{"Sample Gym"}) {
		t.Errorf("offered %v", got)
	}
}

// liked writes each repeat as its payee's words, amount and the line it looks like.
func (h *home) liked(p model.Person) []string {
	h.t.Helper()
	var out []string
	for _, r := range h.repeats(p) {
		out = append(out, fmt.Sprintf("%s %d like=%s", r.Words, r.Amount, r.Like))
	}
	slices.Sort(out)
	return out
}

func TestRepeatsSayWhichLineOnAnotherAccountMayBeThePayment(t *testing.T) {
	t.Parallel()
	h := twoAccounts(t, nil, slices.Concat(
		repeating("own", "Sample Store", 2999, false, "2026-09-28", "2026-10-28", "2026-11-28"),
		// Three days on, over the month's end.
		repeating("own", "Sample Water", 4000, false, "2026-10-02", "2026-11-02", "2026-12-02"),
		repeating("own", "Sample Far", 5000, false, "2026-10-05", "2026-11-05", "2026-12-05"),
		repeating("own", "Sample Near", 1500, false, "2026-10-11", "2026-11-11", "2026-12-11"),
		repeating("own", "Sample Nearer", 1500, false, "2026-10-10", "2026-11-10", "2026-12-10"),
		repeating("own", "Sample Week", 700, false, "2026-12-07", "2026-12-14", "2026-12-21"),
		repeating("own", "Sample Cent", 801, false, "2026-10-10", "2026-11-10", "2026-12-10"),
	))
	line := func(name string, amount model.Cents, day int) model.PlanLine {
		return model.PlanLine{Name: name, Amount: amount, Currency: "EUR", Every: model.EveryMonth, Monthday: day, Account: "main"}
	}
	_, err := h.store.AddPlanLines(t.Context(), h.alex, []model.PlanLine{
		line("Cloud space", 2999, 28), line("Utility", 4000, 30), line("Too far", 5000, 1), line("Box", 1500, 10), line("Penny", 800, 10),
		line("Monthly only", 700, 7),
		{Name: "Money in", Incoming: true, Amount: 801, Currency: "EUR", Every: model.EveryMonth, Monthday: 10, Account: "main"},
	})
	h.must(err)

	want := []string{
		"sample cent 801 like=",
		"sample far 5000 like=",
		"sample near 1500 like=",
		"sample nearer 1500 like=Box",
		"sample store 2999 like=Cloud space",
		"sample water 4000 like=Utility",
		"sample week 700 like=",
	}
	if got := h.liked(h.alex); !slices.Equal(got, want) {
		t.Errorf("offered %q, want %q", got, want)
	}
}

func TestRepeatsSayWhichLineInItsAccountAnotherAmountBelongsTo(t *testing.T) {
	t.Parallel()
	h := twoAccounts(t, slices.Concat(
		repeating("main", "Corner Market", 14000, false, monthly...),
		repeating("main", "Harbour Bakery", 9000, false, "2026-09-03", "2026-10-03", "2026-11-03", "2026-12-03"),
		// A second of the line's own amount may be a second subscription.
		repeating("main", "Sample Films", 1000, false, monthly...),
		repeating("main", "Sample Films", 1000, false, "2026-09-05", "2026-10-05", "2026-11-05", "2026-12-05"),
	), repeating("own", "Corner Market", 20000, false, monthly...))
	line := func(name string, amount model.Cents, day int) model.PlanLine {
		return model.PlanLine{Name: name, Amount: amount, Currency: "EUR", Every: model.EveryMonth, Monthday: day, Account: "main"}
	}
	_, err := h.store.AddPlanLines(t.Context(), h.alex, []model.PlanLine{
		line("Corner Market", 2500, 25), line("Harbour Bakery", 2000, 20), line("Sample Films", 1000, 25),
	})
	h.must(err)

	want := []string{
		"corner market 14000 like=Corner Market",
		"corner market 20000 like=",
		"harbour bakery 9000 like=Harbour Bakery",
		"sample films 1000 like=",
	}
	if got := h.liked(h.alex); !slices.Equal(got, want) {
		t.Errorf("offered %q, want %q", got, want)
	}
}

func TestRepeatsALineWithAPaymentOfItsOwnMakesNoOtherLookLikeIt(t *testing.T) {
	t.Parallel()
	h := twoAccounts(t, slices.Concat(
		repeating("main", "Sample Films", 1000, false, monthly...),
		repeating("main", "Corner Market", 2500, false, monthly...),
		repeating("main", "Corner Market", 14000, false, "2026-09-05", "2026-10-05", "2026-11-05", "2026-12-05"),
	), repeating("own", "Sample Gym", 1000, false, monthly...))
	line := func(name string, amount model.Cents, day int) model.PlanLine {
		return model.PlanLine{Name: name, Amount: amount, Currency: "EUR", Every: model.EveryMonth, Monthday: day, Account: "main"}
	}
	h.planLines(h.alex, line("Sample Films", 1000, 25), line("Corner Market", 2500, 25))
	want := []string{"corner market 14000 like=", "sample gym 1000 like="}
	if got := h.liked(h.alex); !slices.Equal(got, want) {
		t.Errorf("offered %q, want %q", got, want)
	}
}

func TestRepeatsAOneOffLineMakesNothingLookLikeItAndAYearlyOneItsOwnPayee(t *testing.T) {
	t.Parallel()
	h := twoAccounts(t, slices.Concat(
		repeating("main", "Corner Market", 14000, false, monthly...),
		repeating("main", "Harbour Bakery", 9000, false, monthly...),
		repeating("main", "Sample Films", 1000, false, monthly...),
	), repeating("own", "Harbour Bakery", 8000, false, monthly...))
	yearly := func(name string, amount model.Cents) model.PlanLine {
		return model.PlanLine{Name: name, Amount: amount, Currency: "EUR", Every: model.EveryYear, Start: "2027-03-01", Account: "main"}
	}
	h.planLines(h.alex,
		model.PlanLine{Name: "Corner Market", Amount: 2500, Currency: "EUR", Every: model.EveryOnce, Start: "2027-03-01", Account: "main"},
		yearly("Harbour Bakery", 108000),
		// Neither the amount nor the day makes another payee the yearly sum's.
		yearly("Cloud space", 1000))

	// The line stays offered, to be ticked by whoever knows it is another; another account's is left alone.
	want := []string{"corner market 14000 like=", "harbour bakery 8000 like=", "harbour bakery 9000 like=Harbour Bakery", "sample films 1000 like="}
	if got := h.liked(h.alex); !slices.Equal(got, want) {
		t.Errorf("offered %q, want %q", got, want)
	}
}

func TestRepeatsALineThatTakesPartsMakesNoOtherLookLikeIt(t *testing.T) {
	t.Parallel()
	h := twoAccounts(t, slices.Concat(
		repeating("main", "Sample Lettings", 60000, false, "2026-11-01", "2026-12-01"),
		repeating("main", "Sample Lettings", 40000, false, "2026-09-15", "2026-10-15", "2026-11-15", "2026-12-15"),
	), repeating("own", "Sample Store", 100000, false, "2026-10-01", "2026-11-01", "2026-12-01"))
	h.planLines(h.alex, model.PlanLine{Name: "Lettings", Amount: 100000, Currency: "EUR", Every: model.EveryMonth, Monthday: 1, Account: "main"})

	if got, want := h.liked(h.alex), []string{"sample store 100000 like="}; !slices.Equal(got, want) {
		t.Errorf("offered %q, want %q", got, want)
	}
}
