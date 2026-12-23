package model

import (
	"errors"
	"testing"
)

func TestAMoveIsChecked(t *testing.T) {
	t.Parallel()
	buy := ShareMove{Kind: MoveBuy, Day: "2027-01-04", Units: 1, Price: 0}
	for _, c := range []struct {
		field string
		edit  func(*ShareMove)
	}{
		{"", func(*ShareMove) {}},
		{"", func(m *ShareMove) { m.Kind, m.Price, m.Fee = MoveSell, MaxFigure, MaxFigure }},
		{"kind", func(m *ShareMove) { m.Kind = "gift" }},
		{"day", func(m *ShareMove) { m.Day = "2027-02-30" }},
		{"day", func(m *ShareMove) { m.Day = "" }},
		{"units", func(m *ShareMove) { m.Units = 0 }},
		{"units", func(m *ShareMove) { m.Units = MaxFigure + 1 }},
		{"price", func(m *ShareMove) { m.Price = -1 }},
		{"price", func(m *ShareMove) { m.Price = MaxFigure + 1 }},
		{"fee", func(m *ShareMove) { m.Fee = -1 }},
		{"fee", func(m *ShareMove) { m.Fee = MaxFigure + 1 }},
	} {
		m := buy
		c.edit(&m)
		_, err := CheckMove(m)
		var f *FieldError
		got := ""
		if errors.As(err, &f) {
			got = f.Field
		}
		if got != c.field {
			t.Errorf("%+v: the field at fault is %q, want %q", m, got, c.field)
		}
	}
}
