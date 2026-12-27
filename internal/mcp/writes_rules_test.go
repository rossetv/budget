package mcp

import (
	"fmt"
	"strings"
	"testing"
)

func TestARulePreviewSaysWhenItCountsOnlyWhatThePersonCanSee(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	cat := h.newCategory("Ruled")
	args := map[string]any{"contains": "winter", "band": "any", "category": cat}
	var admin, member struct {
		Limited bool `json:"limited"`
	}
	call(t, h.claude(h.alex.Email), "preview_category_rule", args, &admin)
	call(t, h.claude(h.sam.Email), "preview_category_rule", args, &member)
	if admin.Limited || !member.Limited {
		t.Errorf("limited: admin %v, member %v", admin.Limited, member.Limited)
	}
}

func TestCreatingARuleWarnsThatDeletingItDoesNotUndoPastChanges(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	res, err := h.claude(h.alex.Email).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		if tool.Name == "create_category_rule" {
			if !strings.Contains(tool.Description, "does not undo") || !strings.Contains(tool.Description, "preview_category_rule first") {
				t.Errorf("the description does not say past changes stay: %s", tool.Description)
			}
			return
		}
	}
	t.Fatal("no create_category_rule tool")
}

func TestADoubledRuleIsRefusedByTheOtherRulesID(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	cat := h.newCategory("Ruled")
	s := h.claude(h.alex.Email)
	rule := func(contains string) map[string]any {
		return map[string]any{"contains": contains, "band": "any", "category": cat}
	}
	var made [3]struct {
		Rule struct {
			ID int64 `json:"id"`
		} `json:"rule"`
	}
	for i, contains := range []string{"one", "two", "three"} {
		call(t, s, "create_category_rule", rule(contains), &made[i])
	}
	// With the first gone, the third is second in the list and keeps its id.
	call(t, s, "delete_category_rule", map[string]any{"id": made[0].Rule.ID}, &struct{}{})

	var no refusal
	call(t, s, "create_category_rule", rule("three"), &no)
	if want := fmt.Sprintf("id %d ", made[2].Rule.ID); !strings.Contains(no.Error.Message, want) {
		t.Errorf("want the other rule named by %q: %s", want, no.Error.Message)
	}
}
