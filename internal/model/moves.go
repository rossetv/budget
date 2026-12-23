package model

// MoveKind says whether shares were bought or sold.
type MoveKind string

const (
	MoveBuy  MoveKind = "buy"
	MoveSell MoveKind = "sell"
)

// ShareMove is one purchase or one sale of shares, in the holding's currency.
type ShareMove struct {
	ID    string   `json:"id"`
	Kind  MoveKind `json:"kind"`
	Day   Date     `json:"day"`
	Units Units    `json:"units"`
	Price Micros   `json:"price"` // of one unit
	Fee   Cents    `json:"fee"`
}

// ShareLedger is all that says how many units of a holding there are: the count a person typed, and the moves.
type ShareLedger struct {
	Counted   Units
	CountedOn Date // the day Counted was true; empty when there is no typed count
	Moves     []ShareMove
}

// CheckMove gives the move, or a *FieldError. Whether its day is past, and whether the units it sells were
// there, are for the caller to check.
func CheckMove(m ShareMove) (ShareMove, error) {
	if m.Kind != MoveBuy && m.Kind != MoveSell {
		return m, bad("kind", "must be buy or sell")
	}
	if _, err := ParseDate(string(m.Day)); err != nil {
		return m, bad("day", "must be a day")
	}
	if m.Units <= 0 || m.Units > MaxFigure {
		return m, bad("units", "must be more than 0")
	}
	if m.Price < 0 || m.Price > MaxFigure {
		return m, bad("price", "must be 0 or more")
	}
	if m.Fee < 0 || m.Fee > MaxFigure {
		return m, bad("fee", "must be 0 or more")
	}
	return m, nil
}
