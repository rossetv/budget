package view

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

// Me is the signed-in person's own details and the ways of paying given to them in Settings. Nothing of anyone else.
type Me struct {
	Person model.PersonDetail
	// Ways holds the ways the app counts as this person's: those given to them in Settings and, for the admin, every one nobody else has.
	Ways []model.OwnedWay
}

// Me gives p's own details. A way of paying is listed when the app counts it as p's.
func (v *View) Me(ctx context.Context, p model.Person) (Me, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return Me{}, err
	}
	// A card used only before the look-back still has its network, read from the whole history. A member's
	// own ways come as their identity and network alone; the admin's are those of the look-back, with no card from before it.
	all, _ := s.ways(s.money.everything())
	network := map[model.Way]string{}
	for _, w := range all {
		network[w.Way] = w.Network
	}
	ways := all
	if s.me.Admin {
		ways, _ = s.ways(s.money.spending())
	}
	mine := ways[:0:0]
	for _, w := range ways {
		if s.owner(w.Way) != s.me.ID {
			continue
		}
		if w.Network == "" {
			w.Network = network[w.Way]
		}
		if !s.me.Admin {
			w = model.OwnedWay{Way: w.Way, Network: w.Network, Shops: []string{}, Person: w.Person}
		}
		mine = append(mine, w)
	}
	return Me{Person: detail(s.me), Ways: mine}, nil
}
