package mcp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/access"
	"github.com/rossetv/budget/internal/model"
	"github.com/rossetv/budget/internal/rules"
	"github.com/rossetv/budget/internal/view"
)

// fiveHundred gives 500 tenge to the euro, from a day over three days old.
type fiveHundred struct{}

func (fiveHundred) Wake() {}
func (fiveHundred) Rate(_ context.Context, from, to string, _ model.Date) (model.Rate, error) {
	if from != "EUR" || to != "KZT" {
		return model.Rate{}, model.ErrNoRate
	}
	return model.Rate{Value: 500, Day: "2027-05-01"}, nil
}

// served starts the tools again over a view with the given options, for the same household.
func (h *home) served(opts ...view.Option) {
	h.t.Helper()
	v := view.New(h.store, func() time.Time { return noon }, opts...)
	srv := httptest.NewServer(New(v, h.find, Changes{}, access.New(team, audiences), slog.New(slog.NewTextHandler(h.log, nil))))
	h.t.Cleanup(srv.Close)
	h.url = srv.URL
}

func TestClaudeGetsBothAmountsTheRateAndItsDay(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	code := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Currency: &code}))
	h.served(view.WithFX(fiveHundred{}))

	var f figures
	said, failed := call(t, h.claude("sam@example.com"), "get_budget", nil, &f)
	if failed || f.Balance == nil || f.Balance.Currency != "KZT" || f.Balance.Amount != "250000" ||
		f.Balance.InAccount == nil || f.Balance.InAccount.Currency != "EUR" || f.Balance.InAccount.Amount != "500.00" {
		t.Fatalf("balance %+v", f.Balance)
	}
	if f.Rate == nil || f.Rate.Rate != 500 || f.Rate.Day != "2027-05-01" || f.Rate.From != "EUR" || f.Rate.To != "KZT" {
		t.Errorf("rate %+v", f.Rate)
	}
	if !strings.Contains(said, "500 KZT") || !strings.Contains(said, "2027-05-01") {
		t.Errorf("the sentence leaves out the rate or its day: %s", said)
	}

	var list purchases
	call(t, h.claude("sam@example.com"), "list_purchases", map[string]any{"from": "2027-05-03"}, &list)
	grocer := list.Purchases[len(list.Purchases)-1]
	if grocer.Amount.Amount != "9995" || grocer.Amount.InAccount == nil || grocer.Amount.InAccount.Amount != "19.99" || grocer.Rate == nil || grocer.Rate.Rate != 500 {
		t.Errorf("the purchase %+v rate %+v", grocer.Amount, grocer.Rate)
	}
	if list.Total == nil || list.Total.InAccount == nil || list.Total.InAccount.Currency != "EUR" {
		t.Errorf("total %+v", list.Total)
	}

	var admin figures
	call(t, h.claude("alex@example.com"), "get_budget", nil, &admin)
	if admin.Balance.Currency != "EUR" || admin.Balance.InAccount != nil || admin.Rate != nil {
		t.Errorf("Alex, who chose nothing, got %+v and %+v", admin.Balance, admin.Rate)
	}
}

func TestAnAnswerForSomeoneWhoChoseNothingHasNothingNew(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.served(view.WithFX(fiveHundred{}))
	for tool, args := range map[string]map[string]any{"get_budget": nil, "get_period": nil, "list_purchases": {"from": "2027-05-03"}} {
		var raw json.RawMessage
		call(t, h.claude("sam@example.com"), tool, args, &raw)
		for _, word := range []string{"inAccount", `"rate"`, "trackingBegan"} {
			if strings.Contains(string(raw), word) {
				t.Errorf("%s holds %s for a person with nothing chosen", tool, word)
			}
		}
	}
}

func TestClaudeIsNeverGivenWhatTrackingLeavesOut(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	alex := h.claude("alex@example.com")
	var december purchases
	call(t, alex, "list_purchases", map[string]any{"from": "2026-12-01", "to": "2026-12-31"}, &december)
	old := december.Purchases[0].ID
	h.must(h.store.UpdateInstallation(t.Context(), func(i *model.Installation) { i.TrackFrom = "2027-05-03" }))

	var all purchases
	said, _ := call(t, alex, "list_purchases", map[string]any{"from": "2026-01-01"}, &all)
	for _, p := range all.Purchases {
		if p.Date < "2027-05-03" {
			t.Errorf("a purchase of %s is given", p.Date)
		}
	}
	if all.VisibleFrom != "2027-05-03" || !strings.Contains(said, "Tracking began on 2027-05-03") {
		t.Errorf("from %q: %s", all.VisibleFrom, said)
	}
	var f figures
	call(t, alex, "get_budget", nil, &f)
	if f.TrackFrom != "2027-05-03" || !f.Reach.Limited {
		t.Errorf("tracking began %q, limited %v", f.TrackFrom, f.Reach.Limited)
	}
	var r refusal
	for tool, args := range map[string]map[string]any{
		"get_period":     {"ago": 5},
		"list_purchases": {"from": "2026-12-01", "to": "2026-12-31"},
	} {
		if _, failed := call(t, alex, tool, args, &r); !failed || r.Error.Code != model.ProblemOutOfReach || r.Error.VisibleFrom != "2027-05-03" ||
			!strings.Contains(r.Error.Message, "Tracking began") {
			t.Errorf("%s: %+v", tool, r)
		}
	}
	// Its account is Alex's, so the account page shows it to Alex, and so does Claude. It stays out of the
	// budget's lists, and nothing about it can be changed.
	var own onePurchase
	if _, failed := call(t, alex, "get_purchase", map[string]any{"id": old}, &own); failed || own.Purchase.ID != old || own.Purchase.Private {
		t.Errorf("the owner of the account gets %+v", own.Purchase)
	}
	var noted refusal
	if _, failed := call(t, alex, "set_purchase_note", map[string]any{"purchase_id": old, "note": "mine"}, &noted); !failed || noted.Error.Code != model.ProblemNotFound {
		t.Errorf("a note on a purchase the budget leaves out: %+v", noted)
	}

	everything := model.LookBackEverything
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{LookBack: &everything}))
	sam := h.claude("sam@example.com")
	var hidden, never refusal
	call(t, sam, "get_purchase", map[string]any{"id": old}, &hidden)
	call(t, sam, "get_purchase", map[string]any{"id": "no-such-purchase"}, &never)
	if hidden != never || hidden.Error.Code != model.ProblemOutOfReach {
		t.Errorf("a hidden purchase %+v can be told from none %+v", hidden, never)
	}
}

// alsoRead adds entries to what the household has read.
func (h *home) alsoRead(entries ...model.Entry) {
	h.t.Helper()
	h.readWith(50000, entries...)
}

func (h *home) readWith(balance model.Cents, entries ...model.Entry) {
	h.t.Helper()
	l, err := h.store.Ledger(h.t.Context())
	h.must(err)
	h.must(noKeys(h.store.SaveRead(h.t.Context(), model.Read{Connection: l.Connections[0].ID, At: noon.Add(-time.Minute), Accounts: []model.AccountRead{{
		Account: "main", Ticks: l.Accounts[0].Ticks, State: model.AccountOpen, Balance: model.Balance{Amount: balance}, Entries: entries,
	}}})))
}

func (h *home) chooseTenge() {
	h.t.Helper()
	code := "KZT"
	h.must(h.store.ChangePerson(h.t.Context(), h.sam.ID, model.PersonChange{Currency: &code}))
	h.served(view.WithFX(fiveHundred{}))
}

func pairOf(t *testing.T, what string, m *money, amount, inAccount string) {
	t.Helper()
	if m == nil || m.Currency != "KZT" || m.Amount != amount || m.InAccount == nil || m.InAccount.Currency != "EUR" || m.InAccount.Amount != inAccount {
		t.Errorf("%s is %+v, want KZT %s beside EUR %s", what, m, amount, inAccount)
	}
}

func TestEachAmountOfAnOverspentWeekWithMoneyBackHasItsOwnAccountAmountBeside(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	refund := bought("2027-04-29", "1111", 3000)
	refund.Credit, refund.Creditor, refund.Debtor = true, model.Party{}, model.Party{Name: "Corner Grocer"}
	h.alsoRead(bought("2027-04-28", "1111", 50000), refund)
	h.chooseTenge()
	sam := h.claude("sam@example.com")

	var f figures
	call(t, sam, "get_period", map[string]any{"ago": 1}, &f)
	pairOf(t, "spent", f.Spent, "660000", "1320.00")
	pairOf(t, "budget", f.Budget, "150000", "300.00")
	pairOf(t, "left over", f.LeftOver, "-510000", "-1020.00")
	if len(f.Days) != 3 {
		t.Fatalf("days %+v", f.Days)
	}
	pairOf(t, "the rent's day", &f.Days[0].Total, "425000", "850.00")
	pairOf(t, "refund's day", &f.Days[1].Total, "-15000", "-30.00")
	pairOf(t, "the purchase's day", &f.Days[2].Total, "250000", "500.00")
	if back := f.Days[1].Purchases[0]; !back.Refund {
		t.Errorf("not a refund: %+v", back)
	} else {
		pairOf(t, "refund", &back.Amount, "-15000", "-30.00")
		var one struct{}
		if said, _ := call(t, sam, "get_purchase", map[string]any{"id": back.ID}, &one); !strings.Contains(said, "Refund of KZT 15000 (EUR 30.00 in the account)") {
			t.Errorf("the sentence of the refund is %q", said)
		}
	}

	var list purchases
	call(t, sam, "list_purchases", map[string]any{"from": "2027-04-26", "to": "2027-05-02"}, &list)
	pairOf(t, "the list's total", list.Total, "660000", "1320.00")
}

func TestTheBudgetLeftAndTheExtraEachHaveTheirOwnAccountAmountBeside(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	edit := model.BudgetEdit{Op: model.BudgetOpChange, Input: model.BudgetInput{Amount: 150000, Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}}
	h.must(h.store.ChangeBudgets(t.Context(), func(l model.Ledger) (model.BudgetPlan, error) {
		return rules.New(l, noon).Plan(edit)
	}))
	h.chooseTenge()
	var f figures
	call(t, h.claude("sam@example.com"), "get_budget", nil, &f)
	pairOf(t, "balance", &f.Balance.money, "250000", "500.00")
	pairOf(t, "budget left", f.BudgetLeft, "225130", "450.26")
	pairOf(t, "extra", f.Extra, "24870", "49.74")
}

func TestWithNoRateTheListSaysNothingWasTranslated(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	code := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Currency: &code}))
	h.served()
	var list purchases
	said, _ := call(t, h.claude("sam@example.com"), "list_purchases", map[string]any{"from": "2027-05-03"}, &list)
	if strings.Contains(said, "is translated at") || !strings.Contains(said, "not translated") {
		t.Errorf("said: %s", said)
	}
}

func TestAnOriginalWorkedOutIsMarkedApproximateAndAStatedOneIsNot(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	for d := model.Date("2027-05-01"); d <= "2027-05-04"; d = d.AddDays(1) {
		h.must(h.store.SaveRates(t.Context(), model.DayRates{Day: d, PerUnit: map[string]float64{"EUR": 502, "USD": 469, "GBP": 590}}, false))
	}
	worked := shop(bought("2027-05-04", "1111", 378), "Worked Out Shop")
	worked.Exchange = &model.Exchange{Currency: "EUR", Rate: "503.40"}
	stated := shop(bought("2027-05-04", "1111", 1700), "Stated Shop")
	stated.Exchange = &model.Exchange{Currency: "EUR", Rate: "0.85", InstructedCurrency: "USD", InstructedAmount: "20.00"}
	h.alsoRead(worked, stated)
	h.served()
	var list purchases
	call(t, h.claude("alex@example.com"), "list_purchases", map[string]any{"from": "2027-05-04", "to": "2027-05-04"}, &list)
	seen := map[string]*original{}
	for _, p := range list.Purchases {
		seen[p.Untrusted.Shop] = p.Original
	}
	if o := seen["Worked Out Shop"]; o == nil || o.Amount != "1900.00" || !o.Approximate {
		t.Errorf("the worked-out original is %+v", o)
	}
	if o := seen["Stated Shop"]; o == nil || o.Amount != "20.00" || o.Approximate {
		t.Errorf("the stated original is %+v", o)
	}
}

func TestTheInstructionsTellClaudeToSayAboutForAnApproximateOriginal(t *testing.T) {
	t.Parallel()
	if !strings.Contains(instructions, `"approximate"`) || !strings.Contains(instructions, `say "about"`) {
		t.Error("the instructions do not cover an approximate original")
	}
}

// rateFromMay has a rate only for days in May: the period of an earlier purchase has none.
type rateFromMay struct{ fiveHundred }

func (r rateFromMay) Rate(ctx context.Context, from, to string, day model.Date) (model.Rate, error) {
	if day < "2027-05-01" {
		return model.Rate{}, model.ErrNoRate
	}
	return r.fiveHundred.Rate(ctx, from, to, day)
}

func TestAnAmountFilterIsReadInTheCurrencyTheListFallsBackTo(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	code := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Currency: &code}))
	h.served(view.WithFX(rateFromMay{}))

	// December has no rate, so the whole list stays in euros: "20" is 20 euros, not 20 tenge.
	var page foundAnswer
	call(t, h.claude("alex@example.com"), "find_purchases", map[string]any{"from": "2026-12-01", "to": "2027-05-05", "max": "20"}, &page)
	if !slices.Equal(page.names(), []string{"Corner Grocer"}) {
		t.Errorf("a max of 20 euros finds %v", page.names())
	}
}

func TestAComparisonWithAnUnratedSpanKeepsEverythingInTheAccountAndSaysNoTranslationHappened(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	code := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Currency: &code}))
	h.served(view.WithFX(rateFromMay{}))

	// May has a rate and December does not, so both spans stay in euros: no rate, no pair, no claim of translation.
	var out totals
	said, failed := call(t, h.claude("alex@example.com"), "spending_totals",
		map[string]any{"group_by": "month", "from": "2027-05-01", "compare_from": "2026-12-01", "compare_to": "2026-12-31"}, &out)
	if failed || out.Currency != "EUR" || out.Other == nil {
		t.Fatalf("failed %v, currency %q, compare %+v", failed, out.Currency, out.Other)
	}
	if out.Rate != nil || out.Total.InAccount != nil || strings.Contains(said, "Amounts are translated") || !strings.Contains(said, "not translated") {
		t.Errorf("rate %+v, total %+v, said %q", out.Rate, out.Total, said)
	}
}

// rateByMonth gives 400 tenge to the euro before May and 500 from then on, so two spans have two rates.
type rateByMonth struct{ fiveHundred }

func (r rateByMonth) Rate(ctx context.Context, from, to string, day model.Date) (model.Rate, error) {
	rt, err := r.fiveHundred.Rate(ctx, from, to, day)
	if day < "2027-05-01" {
		rt.Value = 400
	}
	return rt, err
}

func TestTheAccountTotalOfAComparisonCoversTheFirstSpanAloneAndTheAnswerSaysSo(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.alsoRead(bought("2027-04-20", "1111", 7000))
	code := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.sam.ID, model.PersonChange{Currency: &code}))
	h.served(view.WithFX(rateByMonth{}))
	sam := h.claude("sam@example.com")

	var list purchases
	call(t, sam, "list_purchases", map[string]any{"from": "2027-05-01"}, &list)
	var out totals
	said, failed := call(t, sam, "spending_totals", map[string]any{"group_by": "month", "from": "2027-05-01",
		"compare_from": "2027-04-01", "compare_to": "2027-04-30"}, &out)
	if failed || out.Other == nil || out.Other.Count == 0 || list.Total == nil || list.Total.InAccount == nil {
		t.Fatalf("failed %v, compare %+v, list total %+v", failed, out.Other, list.Total)
	}
	if out.Total.InAccount == nil || out.Total.InAccount.Amount != list.Total.InAccount.Amount {
		t.Errorf("the account total is %+v, the first span alone is %+v", out.Total.InAccount, list.Total.InAccount)
	}
	if !strings.Contains(said, "first span") {
		t.Errorf("the sentence does not say the account total is of the first span only: %s", said)
	}
}

func TestAnEmptyFirstSpanWithATranslatedComparisonStillGivesTheRate(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.chooseTenge()

	var out totals
	said, failed := call(t, h.claude("sam@example.com"), "spending_totals", map[string]any{"group_by": "month",
		"from": "2027-04-10", "to": "2027-04-20", "compare_from": "2027-05-01"}, &out)
	if failed || out.Other == nil || out.Other.Count == 0 || out.Count != 0 {
		t.Fatalf("failed %v, count %d, compare %+v", failed, out.Count, out.Other)
	}
	if out.Rate == nil || out.Rate.Rate != 500 || !strings.Contains(said, "500 KZT") {
		t.Errorf("the converted figures have no rate: %+v, %s", out.Rate, said)
	}
}

func TestOnlyAnAnswerWhoseAmountsHaveAnAccountAmountSaysSo(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.chooseTenge()
	sam := h.claude("sam@example.com")

	var f figures
	call(t, sam, "get_budget", nil, &f)
	if f.Rate == nil || !strings.Contains(f.Rate.Said, "inAccount") {
		t.Errorf("a budget's amounts each have the account's own, but its rate says %+v", f.Rate)
	}
	var out totals
	call(t, sam, "spending_totals", map[string]any{"group_by": "category", "from": "2027-05-01"}, &out)
	if out.Rate == nil || strings.Contains(out.Rate.Said, "Each amount") {
		t.Errorf("a group has no account amount, but the rate says %+v", out.Rate)
	}
	var cats categories
	call(t, sam, "list_categories", map[string]any{"from": "2027-05-01"}, &cats)
	if cats.Rate == nil || strings.Contains(cats.Rate.Said, "Each amount") {
		t.Errorf("a category has no account amount, but the rate says %+v", cats.Rate)
	}
}

func TestClaudeGetsAnEarlierBudgetInThePersonsCurrencyAsItDoesThePresentOne(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	week := model.Rhythm{Every: model.Weekly, Day: 1}
	h.must(h.store.ChangeBudgets(t.Context(), func(model.Ledger) (model.BudgetPlan, error) {
		return model.BudgetPlan{Budgets: []model.BudgetItem{
			{Budget: model.Budget{Amount: 40000, Currency: "EUR", Rhythm: week}},
			{First: "2027-05-03", Budget: model.Budget{Amount: 30000, Currency: "EUR", Rhythm: week}},
		}}, nil
	}))
	code := "KZT"
	h.must(h.store.ChangePerson(t.Context(), h.alex.ID, model.PersonChange{Currency: &code}))
	h.served(view.WithFX(fiveHundred{}))
	var f figures
	call(t, h.claude("alex@example.com"), "get_budget", nil, &f)
	if len(f.Budgets) != 2 {
		t.Fatalf("budgets %+v", f.Budgets)
	}
	pairOf(t, "the present budget", f.Budgets[0].Amount, "150000", "300.00")
	earlier := f.Budgets[1].Amount
	pairOf(t, "the earlier budget", earlier, "200000", "400.00")
	if !earlier.Approximate {
		t.Errorf("an amount at a past rate is about: %+v", earlier)
	}
}
