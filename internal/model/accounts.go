package model

import (
	"slices"
	"strings"
)

// AccountIcons are the drawings an account may choose from; the page has each one.
var AccountIcons = []string{
	"card", "bank", "piggy", "wallet", "cash", "house", "car", "plane", "cart", "bag", "bolt",
	"gift", "heart", "star", "paw", "fork", "cup", "bus", "book", "phone", "music",
}

// ValidAccountIcon says whether an account may use this drawing.
func ValidAccountIcon(icon string) bool { return slices.Contains(AccountIcons, icon) }

// IsCardLabel says whether name is what the card ending in last4 is called without one of its own: by its
// network, or as a card while the bank gives none.
func IsCardLabel(name, last4 string, entries []Entry) bool {
	return name == "Card "+last4 || slices.ContainsFunc(entries, func(e Entry) bool {
		n := e.Card.Network
		return e.Card.Last4 == last4 && n != "" && name == strings.ToUpper(n[:1])+n[1:]+" "+last4
	})
}
