package view

import (
	"context"

	"github.com/rossetv/budget/internal/model"
)

// Me is the signed-in person's own details and the ways of paying given to them in Settings. Nothing of anyone else.
type Me struct {
	Person model.PersonDetail
	// Ways holds only the ways named for this person in Settings; a way nobody was given is not here, even for the admin.
	Ways []model.OwnedWay
}

// Me gives p's own details. A way of paying is listed only when Settings assigned it to p.
func (v *View) Me(ctx context.Context, p model.Person) (Me, error) {
	s, err := v.look(ctx, p)
	if err != nil {
		return Me{}, err
	}
	// As Profile does, so that a member sees no shop from before their look-back.
	spending := s.money.spending()
	if s.me.Admin {
		spending = s.money.everything()
	}
	ways, _ := s.ways(spending)
	mine := ways[:0:0]
	for _, w := range ways {
		if id, given := s.owners[w.Way]; given && id == s.me.ID {
			mine = append(mine, w)
		}
	}
	return Me{Person: detail(s.me), Ways: mine}, nil
}
