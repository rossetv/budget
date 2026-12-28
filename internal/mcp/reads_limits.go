package mcp

import (
	"context"
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func (t *tools) limitReads(s *sdk.Server) {
	read(s, "list_category_limits", "The spending categories that have a limit, each with what was spent in its current week or month (starts to ends; a week is the budget's period when the budget runs by the week, else Monday to Sunday), the limit, what is left (negative once over), pace (how far through its period the limit is, 0 to 1, where an even pace would stand), forecast (what the period would end at, at this pace; null while it is too early to tell, which is the first two days of a month and the first day of a week, counted from when tracking starts, and then forecastNote says so), and state: ok, caution (80% or more) or over. since is the day spent is counted from when that is after starts. Where this person's look-back cuts the period, left and forecast are null and state is given only when what they see is already over. Amounts are in this person's currency where there is a rate, with the account's own in inAccount when they differ. usual is the average spent in up to the last three whole weeks and months this person may see, each null when there is nothing to go by. Also unset: the spending categories with no limit, each with what was spent this calendar month (since as above) and its usual.", t.limits)
}

type limitRow struct {
	Category  int64        `json:"category"`
	Every     string       `json:"every"`
	Limit     money        `json:"limit"`
	Spent     money        `json:"spent"`
	Left      *money       `json:"left"`
	Pace      float64      `json:"pace"`
	Forecast  *money       `json:"forecast"`
	Note      string       `json:"forecastNote,omitempty"`
	State     string       `json:"state,omitempty"`
	Starts    model.Date   `json:"starts"`
	Ends      model.Date   `json:"ends"`
	Since     model.Date   `json:"since,omitempty"`
	Usual     usual        `json:"usual"`
	Untrusted categoryName `json:"untrusted"`
}

// usual is a category's model.Usual as money.
type usual struct {
	Week  *money `json:"week"`
	Month *money `json:"month"`
}

func usualOf(u model.Usual, cur model.Currency) usual {
	return usual{Week: moneyOf(u.Week, cur), Month: moneyOf(u.Month, cur)}
}

type limitList struct {
	Currency string     `json:"currency"`
	Rate     *rate      `json:"rate,omitempty"`
	Limits   []limitRow `json:"limits"`
	Unset    []unsetRow `json:"unset"`
}

type unsetRow struct {
	Category  int64        `json:"category"`
	Spent     money        `json:"spent"`
	Since     model.Date   `json:"since,omitempty"`
	Usual     usual        `json:"usual"`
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
	out := limitList{Currency: cur.Code, Rate: rateOf(page.Rate), Limits: []limitRow{}, Unset: []unsetRow{}}
	over := 0
	for _, r := range page.Rows {
		if r.State == model.LimitOver {
			over++
		}
		own := r.Own
		var limit, spent, left, forecast *model.Cents
		if own != nil {
			limit, spent, left, forecast = &own.Limit, &own.Spent, own.Left, &own.Forecast
		}
		from := accountCurrency(page.Rate)
		row := limitRow{Category: r.Category, Every: string(r.Every), Limit: both(r.Limit, cur, limit, from),
			Spent: both(r.Spent, cur, spent, from), Pace: r.Pace, State: string(r.State), Starts: r.First, Ends: r.Last,
			Since: r.Since, Usual: usualOf(r.Usual, cur), Untrusted: categoryName{shortened(r.Name)}}
		switch {
		case r.Left == nil:
		case r.Early:
			row.Note = "Too early to tell where this lands."
		default:
			f := both(r.Forecast, cur, forecast, from)
			row.Forecast = &f
		}
		if r.Left != nil {
			m := both(*r.Left, cur, left, from)
			row.Left = &m
		}
		out.Limits = append(out.Limits, row)
	}
	for _, c := range page.Unset {
		var spent *model.Cents
		if c.Own != nil {
			spent = &c.Own.Spent
		}
		out.Unset = append(out.Unset, unsetRow{Category: c.ID, Spent: both(c.Spent, cur, spent, accountCurrency(page.Rate)),
			Since: c.Since, Usual: usualOf(c.Usual, cur), Untrusted: categoryName{shortened(c.Name)}})
	}
	said := fmt.Sprintf("%s with a limit, %d over; %s with none.", plural(len(out.Limits), "category"), over, plural(len(out.Unset), "category"))
	return out, said, nil
}

// accountCurrency is the currency amounts were translated from, none when they were not.
func accountCurrency(line *model.RateLine) model.Currency {
	if line == nil {
		return model.Currency{}
	}
	return line.From
}
