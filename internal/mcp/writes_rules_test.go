package mcp

import (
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
