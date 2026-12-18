package rules

import (
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/rossetv/budget/internal/model"
)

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
		h.add(h.clock("2026-03-27 09:00"), model.Entry{Code: "CARD_REFUND", Credit: true, Amount: c.back})
		now := h.asOf("2026-03-27 12:00").Now(c.balance)
		if now.BudgetLeft != c.left || now.Extra != c.balance-c.left {
			t.Errorf("%s: left %d, extra %d, want left %d", c.name, now.BudgetLeft, now.Extra, c.left)
		}
	}
}

func TestSalaryPassingThroughChangesOnlyExtra(t *testing.T) {
	h := usual(t)
	h.buy("2026-03-26 12:00", 5000)
	before := h.asOf("2026-03-28 10:00").Now(47000)
	h.add(h.clock("2026-03-28 10:05"), model.Entry{Code: "TOPUP", Credit: true, Amount: 210000, Debtor: model.Party{Name: "Larkspur Design Ltd"}})
	paid := h.asOf("2026-03-28 10:06").Now(257000)
	h.add(h.clock("2026-03-28 10:09"), model.Entry{Code: "TRANSFER", Amount: 190000, Text: []string{"To EUR Savings"}})
	b := h.asOf("2026-03-28 10:10")
	moved := b.Now(67000)
	if before.BudgetLeft != 40000 || paid.BudgetLeft != 40000 || moved.BudgetLeft != 40000 {
		t.Errorf("the budget went %d, %d, %d, want 40000 throughout", before.BudgetLeft, paid.BudgetLeft, moved.BudgetLeft)
	}
	if before.Extra != 7000 || paid.Extra != 217000 || moved.Extra != 27000 {
		t.Errorf("extra went %d, %d, %d", before.Extra, paid.Extra, moved.Extra)
	}
	if n := len(b.Purchases()); n != 1 {
		t.Errorf("%d purchases are listed, want 1", n)
	}
}

func TestAnEarlierWeekSaysHowFarItsBudgetWasPassed(t *testing.T) {
	h := usual(t)
	h.buy("2026-03-24 12:00", 48100)
	h.buy("2026-03-25 12:00", 700)
	b := h.asOf("2026-03-26 12:00")
	if w := b.Week(1); w.Spent != 48100 || w.LeftOver == nil || *w.LeftOver != -3100 {
		t.Errorf("last week: spent %d, left over %v", w.Spent, w.LeftOver)
	}
	if w := b.Week(0); w.Spent != 700 || w.LeftOver != nil {
		t.Errorf("this week: spent %d, left over %v", w.Spent, w.LeftOver)
	}
}

func TestWeeksKeepTheirDaysWhenTheClocksChange(t *testing.T) {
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
		// The evening before the next week starts, and the morning it has.
		b := h.asOf(string(c.start.AddDays(6)) + " 23:50")
		if w := b.Week(0); w.Start != c.start || w.End != c.start.AddDays(6) || w.Spent != 700 || w.TopUp == nil {
			t.Errorf("%s: the week %s to %s spent %d", c.name, w.Start, w.End, w.Spent)
		}
		b = h.asOf(string(c.start.AddDays(7)) + " 00:10")
		if w := b.Week(1); b.Today() != c.start.AddDays(7) || w.Start != c.start || w.Spent != 700 || b.Week(0).Spent != 1 {
			t.Errorf("%s: after midnight on %s, last week %s spent %d", c.name, b.Today(), w.Start, w.Spent)
		}
	}
}

func TestTheRepeatedHourKeepsItsOrder(t *testing.T) {
	h := newHistory(t)
	summer := h.clock("2026-10-25 00:50").Add(time.Hour)
	winter := summer.Add(20 * time.Minute)
	card := model.Entry{Code: "CARD_PAYMENT", Amount: 1}
	h.add(winter, card)
	h.add(summer, card)
	list := h.asOf("2026-10-25 12:00").Purchases()
	if a, b := list[0].At.Format("15:04"), list[1].At.Format("15:04"); a != "01:10" || b != "01:50" {
		t.Errorf("newest first gives %s, %s, want 01:10, 01:50", a, b)
	}
}

func TestAnEmptyAccountHasAWeekAndNoBudget(t *testing.T) {
	b := newHistory(t).asOf("2026-03-26 12:00")
	w := b.Week(0)
	if b.Oldest() != 0 || w.Start != "2026-03-23" || w.TopUp != nil || w.Days == nil || b.Now(5000).Extra != 5000 {
		t.Errorf("oldest %d, week %+v", b.Oldest(), w)
	}
}

// Every entry is made together with what should become of it, so the check does not ask the code it tests.
func TestAnyHistoryAddsUp(t *testing.T) {
	for seed := range uint64(150) {
		r := rand.New(rand.NewPCG(seed, 1))
		h := newHistory(t)
		first := model.Date("2026-01-05").AddDays(r.IntN(300))
		weeks := 1 + r.IntN(16)
		last := first.AddDays(7*weeks - 1)
		amount := model.Cents(100 * (100 + r.IntN(600)))
		for i := range weeks {
			if r.IntN(8) == 0 {
				amount += 2500
			}
			// Most weeks are paid once, some twice and some not at all.
			for range []int{0, 1, 1, 1, 1, 1, 1, 2}[r.IntN(8)] {
				h.pocketIn("savings", string(first.AddDays(7*i))+" 07:10", amount)
			}
		}
		cost := map[string]model.Cents{}
		for range r.IntN(120) {
			at := h.clock(string(first.AddDays(r.IntN(7*weeks))) + " 12:00")
			size := model.Cents(r.IntN(20000))
			e, sign := model.Entry{Amount: size}, model.Cents(0)
			switch r.IntN(9) {
			case 0:
				e.Code, sign = "CARD_PAYMENT", 1
			case 1:
				e.Code, e.Card.Last4, e.Status, sign = "CARD_PAYMENT", "1111", "PDNG", 1
			case 2:
				e.Code, e.Credit, sign = "CARD_REFUND", true, -1
			case 3:
				e.Code, e.Creditor.Name, sign = "TRANSFER", "Northlight Energy", 1
			case 4:
				e.Code, e.Credit = "TOPUP", true
			case 5:
				e.Code = "EXCHANGE"
			case 6:
				e.Code, e.Text = "TRANSFER", []string{"To EUR"}
			case 7:
				h.pocketIn("savings", at.Format("2006-01-02 15:04"), size)
				continue
			case 8:
				e.Code, e.Status = "CARD_PAYMENT", "RJCT"
			}
			h.add(at, e)
			if sign != 0 && size != 0 {
				cost[h.Entries[len(h.Entries)-1].Reference] = sign * size
			}
		}

		b := h.asOf(string(last) + " 20:00")
		r.Shuffle(len(h.Entries), func(i, j int) { h.Entries[i], h.Entries[j] = h.Entries[j], h.Entries[i] })
		if again := h.asOf(string(last) + " 20:00"); !reflect.DeepEqual(again, b) {
			t.Fatalf("seed %d: another order of the same entries gives another answer", seed)
		}
		listed := map[string]bool{}
		var spent, want model.Cents
		for ago := 0; ago <= b.Oldest(); ago++ {
			w := b.Week(ago)
			spent += w.Spent
			var days model.Cents
			for _, d := range w.Days {
				days += d.Total
				for _, p := range d.Purchases {
					if listed[p.Reference] || p.Cost != cost[p.Reference] || p.Cost == 0 || p.BookingDate != d.Date {
						t.Fatalf("seed %d: %+v is listed twice or wrongly", seed, p)
					}
					listed[p.Reference] = true
				}
			}
			if days != w.Spent {
				t.Fatalf("seed %d: the days add up to %d, the week to %d", seed, days, w.Spent)
			}
		}
		for _, c := range cost {
			want += c
		}
		if len(listed) != len(cost) || spent != want {
			t.Fatalf("seed %d: %d of %d purchases listed, spent %d of %d", seed, len(listed), len(cost), spent, want)
		}
		balance := model.Cents(r.IntN(200000) - 20000)
		now := b.Now(balance)
		if now.BudgetLeft+now.Extra != balance || now.BudgetLeft < 0 || now.BudgetLeft > max(0, balance) {
			t.Fatalf("seed %d: %d left and %d extra of %d", seed, now.BudgetLeft, now.Extra, balance)
		}
	}
}
