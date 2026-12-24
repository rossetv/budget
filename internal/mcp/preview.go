package mcp

import (
	"context"
	"fmt"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

func (t *tools) previewReads(s *sdk.Server) {
	read(s, "preview_budget_change", "Admin only. What a change to the budget, or to the day tracking starts, would do, without making it: nothing is changed. "+
		"Use it for any \"what would happen if\" about them, and before change_budget or set_tracking_start. "+
		"op is add, change or remove, with the other fields as change_budget takes them, or tracking, with from as set_tracking_start takes it. "+
		"For a budget it gives how many periods already made would change, the first and last day they span, how many of them are before the tracking start "+
		"(hidden), and, as far as they apply, when the new periods would begin and when the budget would run until. "+
		"Where goals save, goals gives the first period they can save from: its budget, what they would take of it (never more than all of it) and what is left to spend (spendable). "+
		"For tracking it gives the start now and as it would be, each with how many purchases it hides.", t.preview)
}

type previewIn struct {
	budgetIn
	Op   string  `json:"op" jsonschema:"add, change or remove, as change_budget takes it, or tracking for the day tracking starts"`
	From *string `json:"from,omitempty" jsonschema:"op tracking only: the first day tracked, YYYY-MM-DD and not after today; an empty string tracks everything"`
}

type previewOut struct {
	Budget   *budgetPreview   `json:"budget,omitempty"`
	Tracking *trackingPreview `json:"tracking,omitempty"`
}

type budgetPreview struct {
	WouldChange bool       `json:"wouldChange"` // false when the budget already has those values
	Changes     int        `json:"changes"`     // periods already made
	First       model.Date `json:"first"`       // the first day of those, empty when there are none
	Last        model.Date `json:"last"`
	Hidden      int        `json:"hidden"`  // those of them before the tracking start
	Periods     string     `json:"periods"` // daily, weekly or monthly, as those that change are; empty when mixed or none
	Every       string     `json:"every"`   // how the budget's own periods come; empty for a removal
	Day         int        `json:"day"`
	Before      model.Date `json:"before"` // the day the budget before it ends
	Until       model.Date `json:"until"`  // the day it ends; empty while it runs on
	Opens       model.Date `json:"opens"`  // matched: the first day of its first full period, after a short one
	Goals       *goalsTake `json:"goals,omitempty"`
}

// goalsTake is what goals would take of one period of the budget, the first they can save from.
type goalsTake struct {
	First     model.Date `json:"first"`
	Last      model.Date `json:"last"`
	Budget    money      `json:"budget"`
	Saving    money      `json:"saving"`
	Spendable money      `json:"spendable"`
}

type trackingPreview struct {
	WouldChange bool          `json:"wouldChange"`
	Now         trackingState `json:"now"`
	Then        trackingState `json:"then"`
}

func (t *tools) preview(ctx context.Context, in previewIn) (any, string, error) {
	if err := t.adminOnly(); err != nil {
		return nil, "", err
	}
	if in.Op == "tracking" {
		b := in.budgetIn
		for _, f := range []struct {
			name  string
			given bool
		}{{"first", b.First != ""}, {"new_first", b.NewFirst != ""}, {"amount", b.Amount != nil}, {"every", b.Every != ""},
			{"day", b.Day != 0}, {"matched", b.Matched}, {"pick", b.Pick != ""}} {
			if f.given {
				return nil, "", badInput{f.name, f.name + " is for op add, change or remove; op tracking takes only from."}
			}
		}
		return t.previewTracking(ctx, in.From)
	}
	if !slices.Contains([]string{"add", "change", "remove"}, in.Op) {
		return nil, "", badInput{"op", "op is add, change, remove or tracking."}
	}
	if in.From != nil {
		return nil, "", badInput{"from", "from is for op tracking only; give a budget's day as first, or as new_first to move it."}
	}
	in.budgetIn.Op = in.Op
	w, err := t.budgetWould(ctx, in.budgetIn)
	if err != nil {
		return nil, "", err
	}
	if w.same {
		return previewOut{Budget: &budgetPreview{}}, "That budget already has those values, so nothing would change.", nil
	}
	o := w.outlook
	out := &budgetPreview{WouldChange: true, Changes: o.Changes, Hidden: o.Hidden, Periods: everyNames[o.Length],
		Every: everyNames[o.Every], Day: o.Day, Before: o.Before, Until: o.Until, Opens: o.Opens}
	said := "No period already made would change."
	if o.Span != nil {
		out.First, out.Last = o.Span.From, o.Span.To
		said = fmt.Sprintf("Periods already made that would change: %d, from %s to %s", o.Changes, out.First, out.Last)
		if o.Hidden > 0 {
			said += fmt.Sprintf(", %d of them before the tracking start", o.Hidden)
		}
		said += "."
	}
	if g := o.Goals; g != nil {
		of := func(c model.Cents) money { return amount(c, w.currency) }
		out.Goals = &goalsTake{First: g.First, Last: g.Last, Budget: of(g.Budget), Saving: of(g.Saving), Spendable: of(g.Budget - g.Saving)}
		left := out.Goals.Spendable.String()
		if g.Saving == g.Budget {
			left = "nothing"
		}
		said += fmt.Sprintf(" From %s goals would save %s of a budget of %s, which leaves %s to spend.", g.First, out.Goals.Saving, out.Goals.Budget, left)
	}
	return previewOut{Budget: out}, said + " This is a preview: nothing has been changed.", nil
}

func (t *tools) previewTracking(ctx context.Context, from *string) (any, string, error) {
	w, err := t.trackingWould(ctx, from)
	if err != nil {
		return nil, "", err
	}
	out := previewOut{Tracking: &trackingPreview{WouldChange: w.Changed, Now: w.Before, Then: w.After}}
	said := "Everything would be shown."
	switch {
	case !w.Changed:
		said = "Tracking already starts that way, so nothing would change."
	case w.After.From != "":
		said = fmt.Sprintf("From %s, %s would be hidden (now %d). Nothing would be deleted.", w.After.From, plural(w.After.Hidden, "purchase"), w.Before.Hidden)
	}
	return out, said + " This is a preview: nothing has been changed.", nil
}
