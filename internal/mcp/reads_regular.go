package mcp

import (
	"context"
	"fmt"
	"strconv"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func (t *tools) regularReads(s *sdk.Server) {
	read(s, "list_regular_payments", "The regular payments found in the spending: each with its stream id, name, cadence (weekly or monthly), day (the weekday, or the day of the month), next expected date, usual amount, flag (up or down with previous, the price before; stopped when not seen when due), directDebit, leftOut, and times: how often a coming one falls in this period, given where that is more than once, each counted in its total. Split into coming (still to come this period, with their total), later, and stopped, with free: what is free to spend once the coming ones are paid, which is what is left of the budget and the extra less their total, below 0 by what is short, also with no budget or one not yet arrived, and null while there is no balance. Left-out payments are listed but in no total.", t.regular)
}

type regularPayment struct {
	Stream      string     `json:"stream"`
	Cadence     string     `json:"cadence"`
	Day         string     `json:"day"`
	Next        model.Date `json:"next,omitempty"`
	LastSeen    model.Date `json:"lastSeen"`
	Amount      money      `json:"amount"`
	Times       int        `json:"times,omitempty"` // how often it falls in the period, where more than once
	Flag        string     `json:"flag"`            // none, up, down or stopped
	Previous    *money     `json:"previous,omitempty"`
	DirectDebit bool       `json:"directDebit"`
	LeftOut     bool       `json:"leftOut"`
	Untrusted   struct {
		Name string `json:"name"`
	} `json:"untrusted"`
}

type regularList struct {
	Currency    string           `json:"currency"`
	Coming      []regularPayment `json:"coming"`
	ComingTotal money            `json:"comingTotal"`
	Later       []regularPayment `json:"later"`
	LaterTotal  money            `json:"laterTotal"`
	Stopped     []regularPayment `json:"stopped"`
	Free        *money           `json:"free"` // null with no balance
}

func (t *tools) regular(ctx context.Context, _ struct{}) (any, string, error) {
	page, err := t.view.Regular(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	if page.Currency.Code == "" {
		return noFigures("coming")
	}
	cur := page.Currency
	conv := func(list []model.RegularPayment) []regularPayment {
		out := make([]regularPayment, 0, len(list))
		for _, p := range list {
			r := regularPayment{Stream: p.Stream, Cadence: string(p.Cadence), Day: dayOfPayment(p), Next: p.Next, LastSeen: p.LastSeen,
				Amount: amount(p.Amount, cur), Flag: string(p.Flag), DirectDebit: p.DirectDebit, LeftOut: p.LeftOut}
			if p.Previous != nil {
				m := amount(*p.Previous, cur)
				r.Previous = &m
			}
			r.Untrusted.Name = shortened(p.Name)
			out = append(out, r)
		}
		return out
	}
	out := regularList{Currency: cur.Code, Coming: conv(page.Coming), ComingTotal: amount(page.ComingSum, cur),
		Later: conv(page.Later), LaterTotal: amount(page.LaterSum, cur), Stopped: conv(page.Stopped)}
	// Only a weekly one still to come can fall more than once; the total counts each time.
	for i, p := range page.Coming {
		if p.Cadence == model.CadenceWeekly && !p.LeftOut {
			if n := p.Next.DaysTo(page.Last)/7 + 1; n > 1 {
				out.Coming[i].Times = n
			}
		}
	}
	counted := 0 // those whose money is in the total
	for _, r := range out.Coming {
		if !r.LeftOut {
			counted++
		}
	}
	said := fmt.Sprintf("%s still to come this period, %s in all.", plural(counted, "regular payment"), out.ComingTotal)
	if page.Free != nil {
		free := amount(*page.Free, cur)
		out.Free = &free
		rest := fmt.Sprintf("%s to spend", free)
		if *page.Free < 0 {
			rest = fmt.Sprintf("short by %s", amount(-*page.Free, cur))
		}
		said = fmt.Sprintf("%s still to come this period, %s in all; %s once they are paid.",
			plural(counted, "regular payment"), out.ComingTotal, rest)
	}
	return out, said, nil
}

// dayOfPayment is the weekday's name for a weekly payment, the day of the month for a monthly one.
func dayOfPayment(p model.RegularPayment) string {
	if p.Cadence == model.CadenceWeekly {
		return time.Weekday(p.Day).String()
	}
	return strconv.Itoa(p.Day)
}
