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
	// Every way is read from the whole history, so that a card used only before the look-back still has its network; a member gets from it only the identity of their own ways, no shop or day.
	ways, _ := s.ways(s.money.everything())
	mine := ways[:0:0]
	for _, w := range ways {
		if s.owner(w.Way) != s.me.ID {
			continue
		}
		if !s.me.Admin {
			w = model.OwnedWay{Way: w.Way, Network: w.Network, Shops: []string{}, Person: w.Person}
		}
		mine = append(mine, w)
	}
	return Me{Person: detail(s.me), Ways: mine}, nil
}
