package mcp

import (
	"encoding/json"
	"testing"

	"github.com/rossetv/budget/internal/model"
)

// stored is what a change to the budgets or the tracking start would alter, as the app keeps it.
func (h *home) stored() string {
	h.t.Helper()
	l, err := h.store.Ledger(h.t.Context())
	h.must(err)
	data, err := json.Marshal([]any{l.Budgets, l.Installation})
	h.must(err)
	return string(data)
}

func TestABudgetPreviewIsTheAppsOwnAndChangesNothing(t *testing.T) {
	t.Parallel()
	h, _ := houseWith(t)
	app, err := h.view.PreviewBudgets(t.Context(), model.BudgetEdit{Op: model.BudgetOpChange,
		Input: model.BudgetInput{Amount: 40000, Rhythm: model.Rhythm{Every: model.Weekly, Day: 1}}})
	h.must(err)
	if app.Changes == 0 || app.Span == nil {
		t.Fatalf("the change touches nothing, so it proves nothing: %+v", app)
	}
	before := h.stored()
	var out previewOut
	said, failed := call(t, h.claude("alex@example.com"), "preview_budget_change", map[string]any{"op": "change", "first": "beginning", "amount": "400"}, &out)
	if got := out.Budget; failed || got == nil || !got.WouldChange || got.Changes != app.Changes || got.Hidden != app.Hidden ||
		got.First != app.Span.From || got.Last != app.Span.To || got.Every != "weekly" || got.Day != 1 {
		t.Errorf("failed %v, preview %+v, the app's %+v (%s)", failed, out.Budget, app, said)
	}
	if after := h.stored(); after != before {
		t.Errorf("a preview changed what is stored:\n%s\n%s", before, after)
	}
	_, failed = call(t, h.claude("alex@example.com"), "preview_budget_change", map[string]any{"op": "change", "first": "beginning", "amount": "300"}, &out)
	if failed || out.Budget.WouldChange || out.Budget.Changes != 0 {
		t.Errorf("the same values: failed %v, preview %+v", failed, out.Budget)
	}
}

func TestATrackingPreviewSaysWhatWouldBeHiddenAndChangesNothing(t *testing.T) {
	t.Parallel()
	h, _ := houseWith(t)
	app, err := h.view.PreviewTracking(t.Context(), model.TrackingChange{From: "2027-05-04"})
	h.must(err)
	before := h.stored()
	var out previewOut
	said, failed := call(t, h.claude("alex@example.com"), "preview_budget_change", map[string]any{"op": "tracking", "from": "2027-05-04"}, &out)
	if got := out.Tracking; failed || got == nil || !got.WouldChange || app.Hidden == 0 || got.Then.Hidden != app.Hidden ||
		got.Then.From != "2027-05-04" || got.Now.From != "" || got.Now.Hidden != 0 {
		t.Errorf("failed %v, preview %+v, the app's %+v (%s)", failed, out.Tracking, app, said)
	}
	if after := h.stored(); after != before {
		t.Errorf("a preview changed what is stored:\n%s\n%s", before, after)
	}
}

func TestAPreviewRefusesBadInputAsTheChangeDoes(t *testing.T) {
	t.Parallel()
	h, _ := houseWith(t)
	alex := h.claude("alex@example.com")
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"change_budget", map[string]any{"op": "add", "first": "2027-06-01", "every": "weekly"}},
		{"change_budget", map[string]any{"op": "remove", "first": "beginning"}},
		{"change_budget", map[string]any{"op": "change", "first": "2027-01-01", "amount": "1"}},
		{"set_tracking_start", map[string]any{"from": "2027-05-06"}},
	} {
		args := map[string]any{}
		for k, v := range c.args {
			args[k] = v
		}
		if c.tool == "set_tracking_start" {
			args["op"] = "tracking"
		}
		var change, preview refusal
		_, changed := call(t, alex, c.tool, c.args, &change)
		_, previewed := call(t, alex, "preview_budget_change", args, &preview)
		if !changed || !previewed || preview != change {
			t.Errorf("%v: the change gives %+v, the preview %+v", c.args, change.Error, preview.Error)
		}
	}
	var bad refusal
	if _, failed := call(t, alex, "preview_budget_change", map[string]any{"op": "double"}, &bad); !failed || bad.Error.Field != "op" {
		t.Errorf("an op of neither kind: %+v", bad.Error)
	}
}

func TestAMemberIsRefusedAPreview(t *testing.T) {
	t.Parallel()
	h, _ := houseWith(t)
	sam := h.claude("sam@example.com")
	for _, args := range []map[string]any{
		{"op": "change", "first": "beginning", "amount": "400"},
		{"op": "tracking", "from": "2027-05-04"},
		{"op": "double"},
	} {
		var out refusal
		if _, failed := call(t, sam, "preview_budget_change", args, &out); !failed || out.Error.Code != ProblemAdminOnly {
			t.Errorf("%v: failed %v, problem %+v", args, failed, out.Error)
		}
	}
}
