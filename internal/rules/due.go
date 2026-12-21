package rules

import (
	"slices"

	"github.com/rossetv/budget/internal/model"
)

// markTopUps sets the transfer that brought each period's budget apart in the list: counted as money in, and
// never left out while the budget is matched, whatever a person chose before it was recognised. A period is
// matched by its own budget, so past periods keep theirs.
func (r *Rules) markTopUps() {
	type key = [2]string
	rows := map[key]int{}
	for i, s := range r.all {
		rows[key{s.Account, s.Key}] = i
	}
	type known struct {
		topUps []topUp
		ok     bool
	}
	items := map[int]known{}
	for _, p := range r.whole {
		if p.item == noItem || !r.items[p.item].Matched {
			continue
		}
		k, seen := items[p.item]
		if !seen {
			_, k.topUps, k.ok = r.followed(r.items[p.item])
			items[p.item] = k
		}
		if !k.ok {
			continue
		}
		for _, t := range k.topUps {
			i, found := rows[key{t.account, t.key}]
			if !found || t.slot < p.First || t.slot > p.Last {
				continue
			}
			s := &r.all[i]
			s.TopUp, s.Kind, s.As = true, model.KindPlain, model.FlowIncome
			s.Excluded, s.ExcludedBy, s.Locked = false, model.ExcludedNone, model.LockedTopUp
		}
	}
}

// expected is the top-up the matched budget waits for in the current period, when the bank does not show it yet.
func (r *Rules) expected() *model.Expected {
	if !r.matched || r.stream == nil || len(r.topUps) == 0 {
		return nil
	}
	cur := r.periods[len(r.periods)-1]
	if slices.ContainsFunc(r.topUps, func(t topUp) bool { return t.slot >= cur.First && t.slot <= cur.Last }) {
		return nil
	}
	on := startOf(r.stream.Rhythm, r.today)
	if on < r.items[r.itemOn(r.today)].First {
		return nil
	}
	return &model.Expected{Amount: r.topUps[len(r.topUps)-1].amount, On: string(on), Late: r.today > on}
}
