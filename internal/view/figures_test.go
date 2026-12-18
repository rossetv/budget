package view

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

func TestEveryWeekHasTheFiguresWorkedOutForTheMadeUpBank(t *testing.T) {
	t.Parallel()
	h := withBankRows(t)
	data, err := os.ReadFile(filepath.Join("..", "rules", "testdata", "weeks.tsv"))
	h.must(err)
	rows := strings.Split(strings.TrimSpace(string(data)), "\n")[1:]
	number := func(c *model.Cents) string {
		if c == nil {
			return "none"
		}
		return strconv.Itoa(int(*c))
	}
	if page := h.period(h.alex, 0); page.Oldest != len(rows)-1 || page.Currency != (model.Currency{Code: "EUR", Decimals: 2}) {
		t.Fatalf("%d periods back in %+v, want %d", page.Oldest, page.Currency, len(rows)-1)
	}
	for i, row := range rows {
		ago := len(rows) - 1 - i
		p := h.period(h.alex, ago).Period
		want := strings.Split(row, "\t")
		leftOver := p.LeftOver
		if ago == 0 {
			leftOver = &p.Now.BudgetLeft
		} else if p.Now != nil {
			t.Errorf("%d weeks back has a balance", ago)
		}
		if number(p.Budget) != want[0] || number(&p.Spent) != want[1] || number(leftOver) != want[2] || p.Every != model.Weekly {
			t.Errorf("%d weeks back: budget %s, spent %d, left %s, every %s; want %v", ago, number(p.Budget), p.Spent, number(leftOver), p.Every, want)
		}
		var total model.Cents
		for _, d := range p.Days {
			total += d.Total
		}
		if total != p.Spent {
			t.Errorf("%d weeks back: the days add up to %d of %d", ago, total, p.Spent)
		}
	}
	now := h.period(h.alex, 0).Period.Now
	if now.Balance != 56313 || now.Extra != 38580 || now.Pace == nil || *now.Pace != (model.Pace{Kind: model.PaceLeft, Amount: 48806}) {
		t.Errorf("now %+v, pace %+v", now, now.Pace)
	}
}
