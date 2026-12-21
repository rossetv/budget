package mcp

import (
	"context"
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func (t *tools) ruleReads(s *sdk.Server) {
	read(s, "list_category_rules", "The category rules in the order they are tried (the first match wins): each with its id, the text a purchase's name must contain, the amount band (any, under or over an amount; over includes the amount), the category it gives, and whether it also covers past purchases (past). A rule never overrides a category a person picked.", t.categoryRules)
}

type ruleRow struct {
	ID        int64  `json:"id"`
	Position  int    `json:"position"` // 1 is tried first
	Band      string `json:"band"`
	Amount    *money `json:"amount"`
	Category  int64  `json:"category"`
	Past      bool   `json:"past"`
	Untrusted struct {
		Contains string `json:"contains"`
		Category string `json:"category"`
	} `json:"untrusted"`
}

func (t *tools) categoryRules(ctx context.Context, _ struct{}) (any, string, error) {
	list, err := t.view.Rules(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	sum, err := t.view.CategorySummary(ctx, t.me, "", "")
	if err != nil {
		return nil, "", err
	}
	cur := sum.Currency
	cats := map[int64]string{}
	for _, c := range sum.Categories {
		cats[c.ID] = c.Name
	}
	rows := []ruleRow{}
	for i, r := range list {
		row := ruleRow{ID: r.ID, Position: i + 1, Band: string(r.Band), Category: r.Category, Past: r.Past}
		if r.Amount != nil && r.Band != model.BandAny {
			m := amount(*r.Amount, cur)
			row.Amount = &m
		}
		row.Untrusted.Contains, row.Untrusted.Category = shortened(r.Contains), shortened(cats[r.Category])
		rows = append(rows, row)
	}
	return map[string]any{"rules": rows}, fmt.Sprintf("%s.", plural(len(rows), "category rule")), nil
}
