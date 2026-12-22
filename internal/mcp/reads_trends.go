package mcp

import (
	"context"
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func (t *tools) trendReads(s *sdk.Server) {
	read(s, "spending_trends", "Counted spending by week (the last 8 periods) or month (the last 6), for all of it or one category: each period's total, soFar (the current one is not over), the line (the budget for all spending, otherwise the average of the finished periods; see lineKind), over (above the budget line), and the comparison with before, with the top three categories behind the change. same means less than one whole unit apart: say \"about the same\".", t.trends)
}

type trendsIn struct {
	By         string `json:"by" jsonschema:"week or month"`
	CategoryID int64  `json:"category_id,omitempty" jsonschema:"only this category, by its id from list_categories; leave out for all spending"`
}

type trendDiff struct {
	Category  int64        `json:"category"`
	Total     money        `json:"total"`
	Average   money        `json:"average"`
	Diff      money        `json:"diff"`
	Same      bool         `json:"same"`
	Untrusted categoryName `json:"untrusted"`
}

type trendBar struct {
	Label   string     `json:"label"`
	First   model.Date `json:"first"`
	Last    model.Date `json:"last"`
	Total   money      `json:"total"`
	SoFar   bool       `json:"soFar"`
	Over    bool       `json:"over"`
	Line    *money     `json:"line"`
	Compare struct {
		Against *money      `json:"against"`
		Diff    money       `json:"diff"`
		Same    bool        `json:"same"`
		Top     []trendDiff `json:"top"`
	} `json:"compare"`
}

type trendList struct {
	Currency string     `json:"currency"`
	By       string     `json:"by"`
	Category int64      `json:"category"`
	LineKind string     `json:"lineKind"` // budget or average
	Bars     []trendBar `json:"bars"`
}

func (t *tools) trends(ctx context.Context, in trendsIn) (any, string, error) {
	by := model.TrendBy(in.By)
	if by != model.TrendWeek && by != model.TrendMonth {
		return nil, "", badInput{"by", "by is week or month."}
	}
	if in.CategoryID < 0 {
		return nil, "", badInput{"category_id", "category_id is a category's id from list_categories."}
	}
	page, err := t.view.Trends(ctx, t.me, by, in.CategoryID)
	if err != nil {
		return nil, "", err
	}
	if page.Currency.Code == "" {
		return noFigures("bars")
	}
	cur := page.Currency
	opt := func(c *model.Cents) *money {
		if c == nil {
			return nil
		}
		m := amount(*c, cur)
		return &m
	}
	out := trendList{Currency: cur.Code, By: string(page.By), Category: page.Category, LineKind: string(page.Line), Bars: []trendBar{}}
	for _, b := range page.Bars {
		bar := trendBar{Label: shortened(b.Label), First: b.First, Last: b.Last, Total: amount(b.Total, cur), SoFar: b.SoFar, Over: b.Over, Line: opt(b.Line)}
		bar.Compare.Against, bar.Compare.Diff, bar.Compare.Same = opt(b.Compare.Against), amount(b.Compare.Diff, cur), b.Compare.Same
		bar.Compare.Top = []trendDiff{}
		for _, d := range b.Compare.Top {
			bar.Compare.Top = append(bar.Compare.Top, trendDiff{Category: d.Category, Total: amount(d.Total, cur),
				Average: amount(d.Before, cur), Diff: amount(d.Diff, cur), Same: d.Same, Untrusted: categoryName{shortened(d.Name)}})
		}
		out.Bars = append(out.Bars, bar)
	}
	return out, fmt.Sprintf("%s of spending by %s.", plural(len(out.Bars), "period"), by), nil
}
