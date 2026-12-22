package mcp

import (
	"context"
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rossetv/budget/internal/model"
)

// maxExclusions is how many transactions one call may switch.
const maxExclusions = 50

func (t *tools) excludeWrites(s *sdk.Server) {
	write(s, "set_exclusions", fmt.Sprintf("Leave transactions out of the figures, or count them again, up to %d in one call, each by its id from a list. For each, excluded true leaves it out of every total and false counts it again; get its kind, as and locked from a list first. The matched budget top-up (topUp true, locked top-up) and a transaction in another currency (locked currency) cannot be switched: each of those fails on its own with why. Each transaction goes through on its own: the answer lists the ones changed, the ones already as asked, and the ones that failed with why (one this person cannot see is reported as not found). Naming one twice refuses the whole call.", maxExclusions)+shared, false, t.setExclusions)
}

type exclusionChange struct {
	ID       string `json:"id" jsonschema:"the transaction's id, from a list"`
	Excluded bool   `json:"excluded" jsonschema:"true to leave it out of the figures, false to count it"`
}

type exclusionChanges struct {
	Changes []exclusionChange `json:"changes" jsonschema:"the transactions and whether each is to be left out"`
}

type exclusionsChanged struct {
	Changed   []string         `json:"changed"`
	Unchanged []string         `json:"unchanged"`
	Failed    []failedPurchase `json:"failed"`
}

func (t *tools) setExclusions(ctx context.Context, in exclusionChanges) (any, string, error) {
	if len(in.Changes) == 0 {
		return nil, "", badInput{"changes", "give at least one change."}
	}
	if len(in.Changes) > maxExclusions {
		return nil, "", tooMany{fmt.Sprintf("At most %d transactions can be changed in one call, and nothing was changed: send them in groups.", maxExclusions)}
	}
	ids := make([]string, len(in.Changes))
	seen := map[string]bool{}
	for i, c := range in.Changes {
		if len(c.ID) == 0 || len(c.ID) > 200 {
			return nil, "", badInput{"changes", "each change needs the id of a transaction."}
		}
		if seen[c.ID] {
			return nil, "", badInput{"changes", "each transaction can be named only once in a call, and nothing was changed."}
		}
		seen[c.ID] = true
		ids[i] = c.ID
	}
	found, err := t.lookup(ctx, ids)
	if err != nil {
		return nil, "", err
	}
	out := exclusionsChanged{Changed: []string{}, Unchanged: []string{}, Failed: []failedPurchase{}}
	for i, c := range in.Changes {
		if found[i].Found == nil {
			out.Failed = append(out.Failed, failedPurchase{c.ID, "No such transaction."})
			continue
		}
		cur := found[i].Found.Purchase
		if cur.Private {
			out.Failed = append(out.Failed, failedPurchase{c.ID, "This account does not count in the shared budget, so there is nothing to leave it out of."})
			continue
		}
		switch cur.Locked {
		case model.LockedTopUp:
			out.Failed = append(out.Failed, failedPurchase{c.ID, "This sets the budget. Set the budget by hand to exclude it."})
			continue
		case model.LockedCurrency:
			out.Failed = append(out.Failed, failedPurchase{c.ID, "In another currency, so it can't be added to the totals."})
			continue
		}
		if cur.Excluded == c.Excluded {
			out.Unchanged = append(out.Unchanged, c.ID)
			continue
		}
		if err := t.store.SetExcluded(ctx, c.ID, c.Excluded); err != nil {
			out.Failed = append(out.Failed, failedPurchase{c.ID, t.whyFailed(ctx, err)})
			continue
		}
		out.Changed = append(out.Changed, c.ID)
	}
	return out, fmt.Sprintf("Changed %s, %d already as asked, %d failed.", plural(len(out.Changed), "transaction"), len(out.Unchanged), len(out.Failed)), nil
}
