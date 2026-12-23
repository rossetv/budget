package model

import "slices"

// AccountIcons are the drawings an account may choose from; the page has each one.
var AccountIcons = []string{
	"card", "bank", "piggy", "wallet", "cash", "house", "car", "plane", "cart", "bag", "bolt",
	"gift", "heart", "star", "paw", "fork", "cup", "bus", "book", "phone", "music",
}

// ValidAccountIcon says whether an account may use this drawing.
func ValidAccountIcon(icon string) bool { return slices.Contains(AccountIcons, icon) }
