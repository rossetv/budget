package mcp

import (
	"context"
	"fmt"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func (t *tools) trendReads(s *sdk.Server) {
	read(s, "spending_trends", "Counted spending by week (the last 8 budget periods, which are weeks only when the budget runs by the week: with a monthly budget each is a whole budget month, from its start day, and with a daily one a day) or month (the last 6 calendar months), for all of it or one category: each period's total, soFar (the current one is not over), the line (the budget less what goals saved from it for all spending, otherwise the average of the other whole, finished periods, the one compared against; see lineKind), over (above the budget line), and the comparison with before, with the top three categories behind the change. same means less than one whole unit apart: say \"about the same\". An amount marked approximate is translated, or is a month's budget worked out from shares of the budget's periods: say about.", t.trends)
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
	// The page of the month says whether there is a rate.
	month, err := t.view.Insights(ctx, t.me, model.InsightsMonth)
	if err != nil {
		return nil, "", err
	}
	translated := month.Rate != nil && cur.Code == month.Rate.To.Code
	figure := func(c model.Cents) money { return figureOf(c, cur, !translated) }
	opt := func(c *model.Cents) *money {
		if c == nil {
			return nil
		}
		m := figure(*c)
		return &m
	}
	out := trendList{Currency: cur.Code, By: string(page.By), Category: page.Category, LineKind: string(page.Line), Bars: []trendBar{}}
	for _, b := range page.Bars {
		bar := trendBar{Label: shortened(b.Label), First: b.First, Last: b.Last, Total: figure(b.Total), SoFar: b.SoFar, Over: b.Over, Line: opt(b.Line)}
		bar.Compare.Against, bar.Compare.Diff, bar.Compare.Same = opt(b.Compare.Against), figure(b.Compare.Diff), b.Compare.Same
		if b.LineShared && bar.Line != nil {
			bar.Line.Approximate, bar.Compare.Against.Approximate, bar.Compare.Diff.Approximate = true, true, true
		}
		bar.Compare.Top = []trendDiff{}
		for _, d := range b.Compare.Top {
			bar.Compare.Top = append(bar.Compare.Top, trendDiff{Category: d.Category, Total: figure(d.Total),
				Average: figure(d.Before), Diff: figure(d.Diff), Same: d.Same, Untrusted: categoryName{shortened(d.Name)}})
		}
		out.Bars = append(out.Bars, bar)
	}
	said := barsSaid(by, page.Bars)
	// Said whatever is stored: a shorter history must not be what gives a limit away.
	switch words, currentOnly := lookBackWords(t.me.LookBack); {
	case currentOnly:
		said += " This person can look back at " + words + "."
	case words != "":
		said += " This person can look back " + words + "."
	}
	return out, said, nil
}

// barsSaid counts the bars by what they are: a week bar is a budget period, whatever its rhythm.
func barsSaid(by model.TrendBy, bars []model.TrendBar) string {
	if by == model.TrendMonth {
		if len(bars) == 0 {
			return "No whole calendar month of spending to show."
		}
		return plural(len(bars), "calendar month") + " of spending."
	}
	if len(bars) == 0 {
		return "No budget period of spending to show."
	}
	said := plural(len(bars), "budget period") + " of spending"
	if slices.ContainsFunc(bars, func(b model.TrendBar) bool { return b.Every != bars[0].Every }) {
		return said + ", not all of one length."
	}
	return fmt.Sprintf("%s, each a %s.", said, bars[0].Every)
}
