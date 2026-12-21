package mcp

import (
	"context"
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func (t *tools) limitReads(s *sdk.Server) {
	read(s, "list_category_limits", "The spending categories that have a limit, each with what was spent in its current week or month, the limit, what is left (negative once over), pace (how far through its period the limit is, 0 to 1, where an even pace would stand), forecast (what the period would end at, at this pace; null while it is too early to tell, which is the first two days of a month and the first day of a week, counted from when tracking starts, and then forecastNote says so), and state: ok, caution (80% or more) or over. Also unset: the spending categories with no limit.", t.limits)
}

type limitRow struct {
	Category  int64        `json:"category"`
	Every     string       `json:"every"`
	Limit     money        `json:"limit"`
	Spent     money        `json:"spent"`
	Left      money        `json:"left"`
	Pace      float64      `json:"pace"`
	Forecast  *money       `json:"forecast"`
	Note      string       `json:"forecastNote,omitempty"`
	State     string       `json:"state"`
	Ends      model.Date   `json:"ends"`
	Untrusted categoryName `json:"untrusted"`
}

type limitList struct {
	Currency string     `json:"currency"`
	Limits   []limitRow `json:"limits"`
	Unset    []unsetRow `json:"unset"`
}

type unsetRow struct {
	Category  int64        `json:"category"`
	Untrusted categoryName `json:"untrusted"`
}

func (t *tools) limits(ctx context.Context, _ struct{}) (any, string, error) {
	page, err := t.view.Limits(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	if page.Currency.Code == "" {
		return noFigures("limits")
	}
	cur := page.Currency
	out := limitList{Currency: cur.Code, Limits: []limitRow{}, Unset: []unsetRow{}}
	over := 0
	for _, r := range page.Rows {
		if r.State == model.LimitOver {
			over++
		}
		row := limitRow{Category: r.Category, Every: string(r.Every), Limit: amount(r.Limit, cur),
			Spent: amount(r.Spent, cur), Left: amount(r.Left, cur), Pace: r.Pace,
			State: string(r.State), Ends: r.Last, Untrusted: categoryName{shortened(r.Name)}}
		if r.Early {
			row.Note = "Too early to tell where this lands."
		} else {
			f := amount(r.Forecast, cur)
			row.Forecast = &f
		}
		out.Limits = append(out.Limits, row)
	}
	for _, c := range page.Unset {
		out.Unset = append(out.Unset, unsetRow{Category: c.ID, Untrusted: categoryName{shortened(c.Name)}})
	}
	said := fmt.Sprintf("%s with a limit, %d over; %s with none.", plural(len(out.Limits), "category"), over, plural(len(out.Unset), "category"))
	return out, said, nil
}
