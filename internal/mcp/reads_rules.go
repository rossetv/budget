package mcp

import (
	"context"
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func (t *tools) ruleReads(s *sdk.Server) {
	read(s, "list_category_rules", "The category rules in the order they are tried (the first match wins): each with its id, the text a purchase's name must contain, the amount band (any, under or over an amount; over includes the amount), the category it gives, and whether it also covers past purchases (past). Amounts are in this person's currency where there is a rate, with the account's own in inAccount when they differ. A rule never overrides a category a person picked.", t.categoryRules)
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
	page, err := t.view.Rules(ctx, t.me)
	if err != nil {
		return nil, "", err
	}
	rows := []ruleRow{}
	for i, r := range page.Rules {
		rows = append(rows, ruleRowOf(r, i+1, page))
	}
	out := map[string]any{"rules": rows}
	if page.Rate != nil {
		out["rate"] = rateOf(page.Rate)
	}
	return out, fmt.Sprintf("%s.", plural(len(rows), "category rule")), nil
}
