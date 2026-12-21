package rules

import (
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

// 4 March 2026 is a Wednesday.
const firstWednesday = model.Date("2026-03-04")

// usual is a household with a €450 top-up each Wednesday, the last one on 25 March 2026.
func usual(t *testing.T) *history {
	h := newHistory(t)
	h.weekly(firstWednesday, "07:10", 45000, 45000, 45000, 45000)
	return h
}

func TestSpendingUsesTheBudgetFirstAndThenExtra(t *testing.T) {
	cases := []struct {
		name                        string
		bought, back, balance, left model.Cents
	}{
		{"inside the budget", 9000, 0, 39500, 36000},
		{"past the budget", 47200, 0, 11800, 0},
		{"money moved out of the account", 9000, 0, 20000, 20000},
		{"money back counts against spending", 9000, 2000, 60000, 38000},
		{"an overdrawn account", 9000, 0, -1500, 0},
	}
	for _, c := range cases {
		h := usual(t)
		h.buy("2026-03-26 12:00", c.bought)
		h.add(h.clock("2026-03-27 09:00"), model.Entry{Kind: model.EntryCard, Credit: true, Amount: c.back})
		h.balance(c.balance)
		now := h.asOf("2026-03-27 12:00").Now()
		if now.Balance != c.balance || now.BudgetLeft != c.left || now.Extra != c.balance-c.left {
			t.Errorf("%s: left %d, extra %d, want left %d", c.name, now.BudgetLeft, now.Extra, c.left)
		}
	}
}

func TestSalaryPassingThroughChangesOnlyExtra(t *testing.T) {
	h := usual(t)
	h.buy("2026-03-26 12:00", 5000)
	h.balance(47000)
	before := h.asOf("2026-03-28 10:00").Now()
	h.paid("Larkspur Design Ltd", "2026-03-28 10:05", 210000)
	h.balance(257000)
	paid := h.asOf("2026-03-28 10:06").Now()
	out := h.add(h.clock("2026-03-28 10:09"), model.Entry{Kind: model.EntryTransfer, Amount: 190000, Text: []string{"To EUR Savings"}})
	h.Traces = append(h.Traces, model.Trace{Account: "savings", Key: "in", Credit: true, Amount: 190000, Currency: "EUR", Day: out.Day()})
	h.balance(67000)
	r := h.asOf("2026-03-28 10:10")
	moved := r.Now()
	if before.BudgetLeft != 40000 || paid.BudgetLeft != 40000 || moved.BudgetLeft != 40000 {
		t.Errorf("the budget went %d, %d, %d, want 40000 throughout", before.BudgetLeft, paid.BudgetLeft, moved.BudgetLeft)
	}
	if before.Extra != 7000 || paid.Extra != 217000 || moved.Extra != 27000 {
		t.Errorf("extra went %d, %d, %d", before.Extra, paid.Extra, moved.Extra)
	}
	if n := len(countedRows(r)); n != 1 {
		t.Errorf("%d purchases are listed, want 1", n)
	}
}

func TestAnEarlierPeriodSaysHowFarItsBudgetWasPassed(t *testing.T) {
	h := usual(t)
	h.buy("2026-03-24 12:00", 48100)
	h.buy("2026-03-25 12:00", 700)
	r := h.asOf("2026-03-26 12:00")
	if p := r.Period(1); p.Spent != 48100 || p.LeftOver == nil || *p.LeftOver != -3100 {
		t.Errorf("last week: spent %d, left over %v", p.Spent, p.LeftOver)
	}
	if p := r.Period(0); p.Spent != 700 || p.LeftOver != nil || r.Ago("2026-03-24") != 1 || r.Ago("2026-03-31") != 0 || r.Ago("2026-04-01") != -1 {
		t.Errorf("this week: spent %d, left over %v", p.Spent, p.LeftOver)
	}
}

func TestPeriodsKeepTheirDaysWhenTheClocksChange(t *testing.T) {
	for _, c := range []struct {
		name  string
		first model.Date // a Wednesday three weeks before the last one
		start model.Date // of the week that holds the change
	}{
		{"to summer time", "2026-03-11", "2026-03-25"},
		{"from summer time", "2026-10-07", "2026-10-21"},
	} {
		h := newHistory(t)
		h.weekly(c.first, "07:10", 45000, 45000, 45000, 45000)
		for i := range 7 {
			h.buy(string(c.start.AddDays(i))+" 13:00", 100)
		}
		h.buy(string(c.start.AddDays(7))+" 13:00", 1)
		r := h.asOf(string(c.start.AddDays(6)) + " 23:50")
		if p := r.Period(0); p.First != c.start || p.Last != c.start.AddDays(6) || p.Spent != 700 || p.Budget == nil {
			t.Errorf("%s: the week %s to %s spent %d", c.name, p.First, p.Last, p.Spent)
		}
		r = h.asOf(string(c.start.AddDays(7)) + " 00:10")
		if p := r.Period(1); r.Today() != c.start.AddDays(7) || p.First != c.start || p.Spent != 700 || r.Period(0).Spent != 1 {
			t.Errorf("%s: after midnight on %s, last week %s spent %d", c.name, r.Today(), p.First, p.Spent)
		}
	}
}

func TestTheRepeatedHourKeepsItsOrder(t *testing.T) {
	h := newHistory(t)
	summer := h.clock("2026-10-25 00:50").Add(time.Hour)
	winter := summer.Add(20 * time.Minute)
	card := model.Entry{Kind: model.EntryCard, Amount: 1}
	h.add(winter, card)
	h.add(summer, card)
	list := countedRows(h.asOf("2026-10-25 12:00"))
	if a, b := list[0].At.Format("15:04"), list[1].At.Format("15:04"); a != "01:10" || b != "01:50" {
		t.Errorf("newest first gives %s, %s, want 01:10, 01:50", a, b)
	}
}

func TestNothingStoredStillHasAWeekFromMondayAndNoBudget(t *testing.T) {
	h := newHistory(t)
	h.balance(5000)
	r := h.asOf("2026-03-26 12:00")
	p := r.Period(0)
	status := r.Budget()
	if r.Oldest() != 0 || p.First != "2026-03-23" || p.Budget != nil || p.TopUp || r.Now().Extra != 5000 || status.Amount != nil || status.Rhythm != model.DefaultRhythm || len(status.Transfers) != 0 {
		t.Errorf("oldest %d, period %+v, status %+v", r.Oldest(), p, status)
	}
}

func TestAccountsThatCountAreOneBalanceAndOneList(t *testing.T) {
	h := newHistory(t)
	h.Accounts = append(h.Accounts,
		model.Account{Hash: "joint", Connection: 2, Holder: "Alex Example", Name: "Joint", IBAN: "DE89370400440532013000", Currency: "EUR", State: model.AccountOpen, Counts: true, LastRead: h.Accounts[0].LastRead, BalanceRead: h.Accounts[0].LastRead, Balance: model.Balance{Amount: 30000, Booked: true}},
		model.Account{Hash: "ticked", Connection: 2, Currency: "EUR", State: model.AccountOpen, Counts: true, Balance: model.Balance{Amount: 99900}},
	)
	h.balance(20000)
	h.buy("2026-05-12 09:00", 1500)
	h.add(h.clock("2026-05-12 10:00"), model.Entry{Account: "joint", Kind: model.EntryCard, Amount: 2500, Card: model.Card{Last4: "2222"}})
	// From Main to the joint account, seen at both banks, a day apart.
	h.add(h.clock("2026-05-12 11:00"), model.Entry{Kind: model.EntryTransfer, Amount: 7000})
	h.add(h.clock("2026-05-13 08:00"), model.Entry{Account: "joint", Kind: model.EntryTransfer, Credit: true, Amount: 7000})
	h.pocketIn("savings", "2026-05-13 09:00", 4000)
	r := h.asOf("2026-05-13 12:00")
	now := r.Now()
	if now.Balance != 50000 || !now.Booked || r.Period(0).Spent != 4000 || len(countedRows(r)) != 2 {
		t.Errorf("balance %d booked %v, spent %d in %d purchases", now.Balance, now.Booked, r.Period(0).Spent, len(countedRows(r)))
	}
	if r.Budget().Looked {
		t.Error("the budget was looked for while an account that counts was still unread")
	}
	if moves := r.Keep().Moves; len(moves) != 4 {
		t.Errorf("moves %+v", moves)
	}
}

func TestSumsKeepToOneCurrency(t *testing.T) {
	h := newHistory(t)
	h.Accounts = append(h.Accounts, model.Account{Hash: "dollars", Currency: "USD", State: model.AccountOpen, LastRead: h.Accounts[0].LastRead, Balance: model.Balance{Amount: 70000}})
	h.balance(20000)
	h.buy("2026-05-12 09:00", 1500)
	h.add(h.clock("2026-05-12 10:00"), model.Entry{Kind: model.EntryCard, Amount: 9900, Currency: "USD"})
	r := h.asOf("2026-05-13 12:00")
	if r.Currency() != model.CurrencyOf("EUR") || r.Now().Balance != 20000 || r.Period(0).Spent != 1500 {
		t.Errorf("currency %v, balance %d, spent %d", r.Currency(), r.Now().Balance, r.Period(0).Spent)
	}
}

// Every entry is made together with what should become of it, so the check does not ask the code it tests.
func TestAnyHistoryAddsUp(t *testing.T) {
	for seed := range uint64(150) {
		g := rand.New(rand.NewPCG(seed, 1))
		h := newHistory(t)
		first := model.Date("2026-01-05").AddDays(g.IntN(300))
		weeks := 1 + g.IntN(16)
		last := first.AddDays(7*weeks - 1)
		amount := model.Cents(100 * (100 + g.IntN(600)))
		for i := range weeks {
			if g.IntN(8) == 0 {
				amount += 2500
			}
			// Most weeks are paid once, some twice and some not at all.
			for range []int{0, 1, 1, 1, 1, 1, 1, 2}[g.IntN(8)] {
				h.pocketIn("savings", string(first.AddDays(7*i))+" 07:10", amount)
			}
		}
		cost := map[string]model.Cents{}
		for range g.IntN(120) {
			at := h.clock(string(first.AddDays(g.IntN(7*weeks))) + " 12:00")
			size := model.Cents(g.IntN(20000))
			e, sign := model.Entry{Amount: size}, model.Cents(0)
			switch g.IntN(9) {
			case 0:
				e.Kind, e.Card.Last4, sign = model.EntryCard, "1111", 1
			case 1:
				e.Kind, e.Status, sign = model.EntryCard, model.StatusPending, 1
			case 2:
				e.Kind, e.Credit, sign = model.EntryCard, true, -1
			case 3:
				e.Kind, e.Creditor.Name, sign = model.EntryDebit, "Northlight Energy", 1
			case 4:
				e.Kind, e.Credit, e.Debtor.Name = model.EntryTransfer, true, "Jamie Example"
			case 5:
				e.Kind = model.EntryExchange
			case 6:
				e.Kind, e.Text = model.EntryTransfer, []string{"To EUR"}
			case 7:
				h.pocketIn("savings", at.Format("2006-01-02 15:04"), size)
				continue
			case 8:
				e.Kind, e.Status = model.EntryCard, "RJCT"
			}
			e = h.add(at, e)
			if sign != 0 && size != 0 {
				cost[e.Key] = sign * size
			}
		}
		h.balance(model.Cents(g.IntN(200000) - 20000))

		r := h.asOf(string(last) + " 20:00")
		g.Shuffle(len(h.Entries), func(i, j int) { h.Entries[i], h.Entries[j] = h.Entries[j], h.Entries[i] })
		g.Shuffle(len(h.Traces), func(i, j int) { h.Traces[i], h.Traces[j] = h.Traces[j], h.Traces[i] })
		again := h.asOf(string(last) + " 20:00")
		if !reflect.DeepEqual(countedRows(again), countedRows(r)) || !reflect.DeepEqual(again.periods, r.periods) || !reflect.DeepEqual(again.Budget(), r.Budget()) {
			t.Fatalf("seed %d: another order of the same entries gives another answer", seed)
		}
		listed := map[string]bool{}
		var spent, want model.Cents
		for ago := 0; ago <= r.Oldest(); ago++ {
			p := r.Period(ago)
			spent += p.Spent
			if ago > 0 && p.First != r.Period(ago-1).First.AddDays(-7) {
				t.Fatalf("seed %d: period %d starts on %s", seed, ago, p.First)
			}
		}
		for _, s := range countedRows(r) {
			if listed[s.Key] || s.Cost != cost[s.Key] || s.Cost == 0 {
				t.Fatalf("seed %d: %+v is listed twice or wrongly", seed, s)
			}
			listed[s.Key] = true
		}
		for _, c := range cost {
			want += c
		}
		if len(listed) != len(cost) || spent != want {
			t.Fatalf("seed %d: %d of %d purchases listed, spent %d of %d", seed, len(listed), len(cost), spent, want)
		}
		now := r.Now()
		if now.BudgetLeft+now.Extra != now.Balance || now.BudgetLeft < 0 || now.BudgetLeft > max(0, now.Balance) {
			t.Fatalf("seed %d: %d left and %d extra of %d", seed, now.BudgetLeft, now.Extra, now.Balance)
		}
	}
}
